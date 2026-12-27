package failover

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"time"
)

// DNSQuery builds a DNS query packet for the given host. The transaction ID
// comes from crypto/rand: a predictable TXID makes spoofed responses cheap to
// forge, and queryOne matches responses against it.
func DNSQuery(host string) (uint16, []byte, error) {
	var idBytes [2]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return 0, nil, fmt.Errorf("failed to generate transaction ID: %w", err)
	}
	qid := binary.BigEndian.Uint16(idBytes[:])
	header := make([]byte, 12)
	binary.BigEndian.PutUint16(header[0:2], qid)    // ID
	binary.BigEndian.PutUint16(header[2:4], 0x0100) // Flags: recursion desired
	binary.BigEndian.PutUint16(header[4:6], 1)      // QDCOUNT
	binary.BigEndian.PutUint16(header[6:8], 0)      // ANCOUNT
	binary.BigEndian.PutUint16(header[8:10], 0)     // NSCOUNT
	binary.BigEndian.PutUint16(header[10:12], 0)    // ARCOUNT

	qname := encodeDNSName(host)
	qtype := make([]byte, 4)
	binary.BigEndian.PutUint16(qtype[0:2], 1) // Type A
	binary.BigEndian.PutUint16(qtype[2:4], 1) // Class IN

	return qid, append(append(header, qname...), qtype...), nil
}

func encodeDNSName(host string) []byte {
	var result []byte
	for _, label := range splitLabels(host) {
		result = append(result, byte(len(label)))
		result = append(result, label...)
	}
	result = append(result, 0)
	return result
}

func splitLabels(host string) []string {
	host = trimSuffix(host, ".")
	var labels []string
	start := 0
	for i := 0; i < len(host); i++ {
		if host[i] == '.' {
			labels = append(labels, host[start:i])
			start = i + 1
		}
	}
	labels = append(labels, host[start:])
	return labels
}

func trimSuffix(s, suffix string) string {
	if len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix {
		return s[:len(s)-len(suffix)]
	}
	return s
}

// skipName skips a DNS name in the response data starting at offset.
func skipName(data []byte, off int) (int, error) {
	for off < len(data) {
		length := int(data[off])
		if length == 0 {
			return off + 1, nil
		}
		if length&0xC0 == 0xC0 {
			return off + 2, nil
		}
		off += 1 + length
	}
	return off, fmt.Errorf("malformed DNS name")
}

// ParseAnswerTTLs extracts A/AAAA TTL values from a DNS response.
func ParseAnswerTTLs(data []byte) ([]uint32, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("response too short")
	}
	flags := binary.BigEndian.Uint16(data[2:4])
	if flags&0x8000 == 0 {
		return nil, fmt.Errorf("response is not a DNS reply")
	}
	qdcount := int(binary.BigEndian.Uint16(data[4:6]))
	ancount := int(binary.BigEndian.Uint16(data[6:8]))

	off := 12
	for i := 0; i < qdcount; i++ {
		var err error
		off, err = skipName(data, off)
		if err != nil {
			return nil, err
		}
		off += 4 // qtype + qclass
	}

	var ttls []uint32
	for i := 0; i < ancount; i++ {
		if off+10 > len(data) {
			break
		}
		off, err := skipName(data, off)
		if err != nil {
			return nil, err
		}
		if off+10 > len(data) {
			break
		}
		rtype := binary.BigEndian.Uint16(data[off : off+2])
		rclass := binary.BigEndian.Uint16(data[off+2 : off+4])
		ttl := binary.BigEndian.Uint32(data[off+4 : off+8])
		rdlen := int(binary.BigEndian.Uint16(data[off+8 : off+10]))
		off += 10 + rdlen

		if (rtype == 1 || rtype == 28) && rclass == 1 {
			ttls = append(ttls, ttl)
		}
	}
	return ttls, nil
}

// QueryTTL queries a resolver for the lowest A/AAAA TTL.
func QueryTTL(host string, resolvers []string, timeout time.Duration) (uint32, string, error) {
	var lastErr error
	for _, address := range resolvers {
		ttl, used, err := queryOne(host, address, timeout)
		if err != nil {
			lastErr = err
			continue
		}
		return ttl, used, nil
	}
	if lastErr != nil {
		return 0, "", lastErr
	}
	return 0, "", fmt.Errorf("no resolver answered")
}

func queryOne(host, address string, timeout time.Duration) (uint32, string, error) {
	var network string
	if containsColon(address) {
		network = "udp6"
	} else {
		network = "udp4"
	}

	addr, err := net.ResolveUDPAddr(network, address+":53")
	if err != nil {
		return 0, "", err
	}

	conn, err := net.DialUDP(network, nil, addr)
	if err != nil {
		return 0, "", err
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(timeout))

	qid, packet, err := DNSQuery(host)
	if err != nil {
		return 0, "", err
	}
	if _, err := conn.Write(packet); err != nil {
		return 0, "", err
	}

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return 0, "", err
	}

	// A DNS response must carry the transaction ID of our query; anything
	// else is a stale or spoofed datagram and must be rejected.
	if n < 2 || binary.BigEndian.Uint16(buf[:2]) != qid {
		return 0, "", fmt.Errorf("response transaction ID mismatch from %s", address)
	}

	ttls, err := ParseAnswerTTLs(buf[:n])
	if err != nil {
		return 0, "", err
	}
	if len(ttls) == 0 {
		return 0, "", fmt.Errorf("no A or AAAA answer from %s", address)
	}

	// Return the lowest TTL
	minTTL := ttls[0]
	for _, t := range ttls[1:] {
		if t < minTTL {
			minTTL = t
		}
	}
	return minTTL, address, nil
}

func containsColon(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return true
		}
	}
	return false
}

// CacheHoldMeasurement measures how long a resolver holds a DNS answer.
type CacheHoldMeasurement struct {
	Host             string   `json:"host"`
	Resolver         string   `json:"resolver"`
	AuthoritativeTTL uint32   `json:"authoritative_ttl"`
	HoldSeconds      *float64 `json:"hold_seconds,omitempty"`
	Samples          int      `json:"samples"`
	Anycast          bool     `json:"anycast"`
	Reliable         bool     `json:"reliable"`
	Note             string   `json:"note,omitempty"`
}

// MeasureCacheHold observes how long a resolver holds an answer for host.
func MeasureCacheHold(host string, resolvers []string, sampleInterval, maxSeconds time.Duration) (*CacheHoldMeasurement, error) {
	if len(resolvers) == 0 {
		return nil, fmt.Errorf("no resolvers provided")
	}

	start := time.Now()
	firstTTL, used, err := QueryTTL(host, resolvers, 4*time.Second)
	if err != nil {
		return nil, fmt.Errorf("initial query failed: %w", err)
	}

	if firstTTL == 0 {
		return &CacheHoldMeasurement{
			Host:             host,
			Resolver:         used,
			AuthoritativeTTL: 0,
			Samples:          1,
			Anycast:          isPublicResolver(used),
			Reliable:         false,
			Note:             "resolver returned TTL 0, this record is not being cached here",
		}, nil
	}

	samples := 1
	previous := float64(firstTTL)
	elapsed := time.Since(start).Seconds()
	hold := elapsed

	deadline := time.Now().Add(maxSeconds)
	for time.Now().Before(deadline) {
		time.Sleep(sampleInterval)
		elapsed = time.Since(start).Seconds()
		ttl, _, err := QueryTTL(host, []string{used}, 4*time.Second)
		if err != nil {
			break
		}
		samples++

		if float64(ttl) > previous {
			if float64(ttl) >= float64(firstTTL)*0.95 {
				hold = elapsed
				break
			}
		} else {
			previous = float64(ttl)
		}
	}

	reliable := hold >= float64(firstTTL)*0.9
	note := "cache entry expired and was re-fetched"
	if !reliable {
		note = fmt.Sprintf("suspicious reset at %.0fs, below declared TTL of %d. Likely an anycast edge change.", hold, firstTTL)
	}

	propagation := 0.0
	if hold > float64(firstTTL) {
		propagation = hold - float64(firstTTL)
	}

	m := &CacheHoldMeasurement{
		Host:             host,
		Resolver:         used,
		AuthoritativeTTL: firstTTL,
		HoldSeconds:      &hold,
		Samples:          samples,
		Anycast:          isPublicResolver(used),
		Reliable:         reliable,
		Note:             note,
	}
	if propagation > 0 {
		// Note: we don't add propagation to the struct to keep it simple
		_ = propagation
	}
	return m, nil
}

func isPublicResolver(resolver string) bool {
	return PublicResolvers[resolver]
}
