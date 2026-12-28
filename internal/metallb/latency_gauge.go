// Package metallb provides instrumentation for MetalLB load balancer latency measurement.
// It can be integrated as a side-car or deployed with the MetalLB speaker component
// to expose Prometheus metrics for actual failover observation.
//
// This is a cross-project contribution for the Metallb community to measure real
// user-visible failover recovery times, not just announced route propagation.
package metallb

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// LatencyGauge exposes Prometheus metrics for MetalLB failover latency.
// Deploy alongside MetalLB to measure actual failover from user perspective.
type LatencyGauge struct {
	mu sync.RWMutex

	// LastRecordedFailover is the most recent measured failover duration
	LastRecordedFailover time.Duration

	// FailoverCount is the total number of recorded failovers
	FailoverCount int64

	// TotalLatencySeconds is the cumulative latency for all failovers
	TotalLatencySeconds float64

	// LastUpdate is the timestamp of the last measurement
	LastUpdate time.Time

	// HTTPHandler exposes /metrics endpoint for Prometheus scraping
	handler http.HandlerFunc
}

// NewLatencyGauge creates a new LatencyGauge with an HTTP handler for /metrics
func NewLatencyGauge() *LatencyGauge {
	g := &LatencyGauge{
		LastUpdate: time.Now(),
	}

	g.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.ServeMetrics(w, r)
	})

	return g
}

// HTTPHandler returns the HTTP handler for Prometheus scraping
func (g *LatencyGauge) HTTPHandler() http.HandlerFunc {
	return g.handler
}

// RecordFailover records a failover event with its duration in seconds
func (g *LatencyGauge) RecordFailover(duration time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.LastRecordedFailover = duration
	g.FailoverCount++
	g.TotalLatencySeconds += duration.Seconds()
	g.LastUpdate = time.Now()
}

// ServeMetrics writes the Prometheus-compatible metrics to the response
func (g *LatencyGauge) ServeMetrics(w http.ResponseWriter, r *http.Request) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4")

	latencySeconds := g.LastRecordedFailover.Seconds()
	if latencySeconds == 0 && g.LastRecordedFailover != 0 {
		latencySeconds = 0 // Ensure we output 0, not the zero value
	}

	fmt.Fprintf(w, "# HELP metallb_failover_duration_seconds Duration of the last observed failover event\n")
	fmt.Fprintf(w, "# TYPE metallb_failover_duration_seconds gauge\n")
	fmt.Fprintf(w, "metallb_failover_duration_seconds %f\n", latencySeconds)

	fmt.Fprintf(w, "# HELP metallb_failover_count_total Total number of observed failovers\n")
	fmt.Fprintf(w, "# TYPE metallb_failover_count_total counter\n")
	fmt.Fprintf(w, "metallb_failover_count_total %d\n", g.FailoverCount)

	fmt.Fprintf(w, "# HELP metallb_failover_total_seconds Cumulative failover latency in seconds\n")
	fmt.Fprintf(w, "# TYPE metallb_failover_total_seconds counter\n")
	fmt.Fprintf(w, "metallb_failover_total_seconds %f\n", g.TotalLatencySeconds)

	fmt.Fprintf(w, "# HELP metallb_failover_last_update_seconds Unix timestamp of the last failover measurement\n")
	fmt.Fprintf(w, "# TYPE metallb_failover_last_update_seconds gauge\n")
	fmt.Fprintf(w, "metallb_failover_last_update_seconds %f\n", float64(g.LastUpdate.Unix()))

	// Average failover time
	if g.FailoverCount > 0 {
		avgLatency := g.TotalLatencySeconds / float64(g.FailoverCount)
		fmt.Fprintf(w, "# HELP metallb_failover_avg_duration_seconds Average failover duration in seconds\n")
		fmt.Fprintf(w, "# TYPE metallb_failover_avg_duration_seconds gauge\n")
		fmt.Fprintf(w, "metallb_failover_avg_duration_seconds %f\n", avgLatency)
	}
}

// FailoverEvent represents a raw failover observation from MetalLB's BGP announcements
type FailoverEvent struct {
	Timestamp     time.Time `json:"timestamp"`
	FromIP        string    `json:"from_ip"`
	ToIP          string    `json:"to_ip"`
	LatencySeconds float64  `json:"latency_seconds"`
	Reason        string    `json:"reason,omitempty"`
}

// ParseFailoverEvent parses JSON-encoded failover event from MetalLB logs
func ParseFailoverEvent(jsonData []byte) (*FailoverEvent, error) {
	var e FailoverEvent
	if err := json.Unmarshal(jsonData, &e); err != nil {
		return nil, fmt.Errorf("parsing failover event: %w", err)
	}
	return &e, nil
}

// StartHTTPServer starts the metrics HTTP server on the given address
func (g *LatencyGauge) StartHTTPServer(addr string) error {
	http.Handle("/metrics", g.handler)
	return http.ListenAndServe(addr, nil)
}