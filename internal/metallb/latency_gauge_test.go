package metallb

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewLatencyGauge(t *testing.T) {
	g := NewLatencyGauge()
	if g == nil {
		t.Fatal("expected non-nil LatencyGauge")
	}
	// LastUpdate is set to time.Now() in NewLatencyGauge, so it should not be zero
	if g.LastUpdate.IsZero() {
		t.Error("expected LastUpdate to be set")
	}
}

func TestRecordFailover(t *testing.T) {
	g := NewLatencyGauge()

	durations := []time.Duration{
		5 * time.Second,
		10 * time.Second,
		3 * time.Second,
	}

	for _, d := range durations {
		g.RecordFailover(d)
	}

	g.mu.RLock()
	if g.FailoverCount != 3 {
		t.Errorf("expected FailoverCount=3, got %d", g.FailoverCount)
	}
	if g.LastRecordedFailover != 3*time.Second {
		t.Errorf("expected LastRecordedFailover=3s, got %v", g.LastRecordedFailover)
	}
	if g.TotalLatencySeconds != 18.0 {
		t.Errorf("expected TotalLatencySeconds=18.0, got %f", g.TotalLatencySeconds)
	}
	g.mu.RUnlock()
}

func TestServeMetrics(t *testing.T) {
	g := NewLatencyGauge()
	g.RecordFailover(5 * time.Second)

	req := httptest.NewRequest("GET", "/metrics", nil)
	rec := httptest.NewRecorder()

	g.ServeMetrics(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "metallb_failover_duration_seconds") {
		t.Error("expected metallb_failover_duration_seconds metric")
	}
	if !strings.Contains(body, "metallb_failover_count_total") {
		t.Error("expected metallb_failover_count_total metric")
	}
}

func TestServeMetricsContentType(t *testing.T) {
	g := NewLatencyGauge()

	req := httptest.NewRequest("GET", "/metrics", nil)
	rec := httptest.NewRecorder()

	g.ServeMetrics(rec, req)

	contentType := rec.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/plain") {
		t.Errorf("expected Content-Type text/plain, got %s", contentType)
	}
}

func TestParseFailoverEvent(t *testing.T) {
	tests := []struct {
		name        string
		jsonInput   string
		expectError bool
		expected    FailoverEvent
	}{
		{
			name: "valid JSON",
			jsonInput: `{
				"timestamp": "2024-01-15T10:00:00Z",
				"from_ip": "10.0.0.1",
				"to_ip": "10.0.0.2",
				"latency_seconds": 5.5,
				"reason": "node failure"
			}`,
			expectError: false,
			expected: FailoverEvent{
				FromIP:         "10.0.0.1",
				ToIP:           "10.0.0.2",
				LatencySeconds: 5.5,
				Reason:         "node failure",
			},
		},
		{
			name:        "invalid JSON",
			jsonInput:   `{invalid}`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := ParseFailoverEvent([]byte(tt.jsonInput))
			if tt.expectError {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if event.FromIP != tt.expected.FromIP {
				t.Errorf("expected FromIP=%s, got %s", tt.expected.FromIP, event.FromIP)
			}
			if event.LatencySeconds != tt.expected.LatencySeconds {
				t.Errorf("expected LatencySeconds=%f, got %f", tt.expected.LatencySeconds, event.LatencySeconds)
			}
		})
	}
}

func TestFailoverEventJSONRoundTrip(t *testing.T) {
	original := FailoverEvent{
		Timestamp:      time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC),
		FromIP:         "192.168.1.1",
		ToIP:           "192.168.1.2",
		LatencySeconds: 7.25,
		Reason:         "link failure",
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	parsed, err := ParseFailoverEvent(data)
	if err != nil {
		t.Fatalf("failed to parse: %v", err)
	}

	if parsed.FromIP != original.FromIP {
		t.Errorf("round-trip failed: expected %s, got %s", original.FromIP, parsed.FromIP)
	}
	if parsed.LatencySeconds != original.LatencySeconds {
		t.Errorf("round-trip failed: expected %f, got %f", original.LatencySeconds, parsed.LatencySeconds)
	}
}