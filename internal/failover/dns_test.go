package failover

import (
	"encoding/binary"
	"testing"
)

func TestDNSQueryWellFormed(t *testing.T) {
	qid, packet, err := DNSQuery("example.com")
	if err != nil {
		t.Fatalf("DNSQuery returned error: %v", err)
	}
	if len(packet) < 17 { // 12 byte header + name + 4 byte question trailer
		t.Fatalf("expected well-formed query packet, got %d bytes", len(packet))
	}
	if got := binary.BigEndian.Uint16(packet[0:2]); got != qid {
		t.Errorf("expected packet ID %d, got %d", qid, got)
	}
	if packet[2] != 0x01 { // flags high byte: recursion desired, QR clear
		t.Errorf("expected query flags 0x0100, got 0x%02x%02x", packet[2], packet[3])
	}
}

func TestDNSQueryTransactionIDsDiffer(t *testing.T) {
	seen := make(map[uint16]bool)
	for i := 0; i < 8; i++ {
		qid, _, err := DNSQuery("example.com")
		if err != nil {
			t.Fatalf("DNSQuery returned error: %v", err)
		}
		seen[qid] = true
	}
	if len(seen) < 2 {
		t.Error("expected transaction IDs to vary across queries (crypto/rand)")
	}
}

func TestParseAnswerTTLsRejectsQueryPacket(t *testing.T) {
	// A query packet (QR bit clear) is not a response and must be rejected.
	_, query, err := DNSQuery("example.com")
	if err != nil {
		t.Fatalf("DNSQuery returned error: %v", err)
	}
	if _, err := ParseAnswerTTLs(query); err == nil {
		t.Error("expected error when parsing a query packet as a response")
	}
}

func TestParseAnswerTTLsTooShort(t *testing.T) {
	if _, err := ParseAnswerTTLs([]byte{0, 1, 2}); err == nil {
		t.Error("expected error for a truncated response")
	}
}
