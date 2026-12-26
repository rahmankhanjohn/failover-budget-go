package failover

import (
	"testing"
)

func TestComputeBudget(t *testing.T) {
	tests := []struct {
		name          string
		probeInterval float64
		fallThreshold int
		remainingTTL  float64
		cacheProp     float64
		wantProbe     float64
		wantRemaining float64
		wantCache     float64
		wantTotal     float64
	}{
		{
			name:          "standard",
			probeInterval: 5,
			fallThreshold: 3,
			remainingTTL:  300,
			cacheProp:     60,
			wantProbe:     15,
			wantRemaining: 300,
			wantCache:     60,
			wantTotal:     375,
		},
		{
			name:          "zero values",
			probeInterval: 0,
			fallThreshold: 0,
			remainingTTL:  0,
			cacheProp:     0,
			wantProbe:     0,
			wantRemaining: 0,
			wantCache:     0,
			wantTotal:     0,
		},
		{
			name:          "large ttl",
			probeInterval: 10,
			fallThreshold: 5,
			remainingTTL:  86400,
			cacheProp:     300,
			wantProbe:     50,
			wantRemaining: 86400,
			wantCache:     300,
			wantTotal:     86750,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ComputeBudget(tt.probeInterval, tt.fallThreshold, tt.remainingTTL, tt.cacheProp)

			if result.ProbeDetectionSeconds != tt.wantProbe {
				t.Errorf("ProbeDetectionSeconds = %v, want %v", result.ProbeDetectionSeconds, tt.wantProbe)
			}
			if result.RemainingTTLSeconds != tt.wantRemaining {
				t.Errorf("RemainingTTLSeconds = %v, want %v", result.RemainingTTLSeconds, tt.wantRemaining)
			}
			if result.CachePropagationSeconds != tt.wantCache {
				t.Errorf("CachePropagationSeconds = %v, want %v", result.CachePropagationSeconds, tt.wantCache)
			}
			if result.UserVisibleRecoverySeconds != tt.wantTotal {
				t.Errorf("UserVisibleRecoverySeconds = %v, want %v", result.UserVisibleRecoverySeconds, tt.wantTotal)
			}
		})
	}
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		name        string
		total       float64
		target      float64
		wantVerdict string
	}{
		{"within target", 50, 60, "WITHIN_TARGET"},
		{"exactly at target", 60, 60, "WITHIN_TARGET"},
		{"over target", 70, 60, "OVER_TARGET"},
		{"zero target", 0, 0, "WITHIN_TARGET"},
		{"negative total", -10, 60, "WITHIN_TARGET"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Verdict(tt.total, tt.target)
			if got != tt.wantVerdict {
				t.Errorf("Verdict(%v, %v) = %v, want %v", tt.total, tt.target, got, tt.wantVerdict)
			}
		})
	}
}

func TestHuman(t *testing.T) {
	tests := []struct {
		seconds float64
		want    string
	}{
		{0, "0s"},
		{30, "30s"},
		{45.7, "46s"},
		{90, "1m 30s"},
		{3661, "1h 1m"},
		{3600, "1h 0m"},
		{125, "2m 5s"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := Human(tt.seconds)
			if got != tt.want {
				t.Errorf("Human(%v) = %v, want %v", tt.seconds, got, tt.want)
			}
		})
	}
}

func TestIsPrivate(t *testing.T) {
	tests := []struct {
		address string
		want    bool
	}{
		{"10.0.0.1", true},
		{"10.255.255.255", true},
		{"172.16.0.1", true},
		{"172.31.255.255", true},
		{"172.15.0.1", false},
		{"172.32.0.1", false},
		{"192.168.1.1", true},
		{"127.0.0.1", true},
		{"169.254.1.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"not.an.ip", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			got := IsPrivate(tt.address)
			if got != tt.want {
				t.Errorf("IsPrivate(%q) = %v, want %v", tt.address, got, tt.want)
			}
		})
	}
}

func TestSuggestions(t *testing.T) {
	result := BudgetResult{
		ProbeDetectionSeconds:      15,
		RemainingTTLSeconds:        300,
		CachePropagationSeconds:    60,
		UserVisibleRecoverySeconds: 375,
	}

	suggestions := Suggestions(result, 5, 3, 60)
	if len(suggestions) == 0 {
		t.Error("expected at least one suggestion")
	}

	// TTL dominates: should suggest cutting TTL
	ttlMentioned := false
	for _, s := range suggestions {
		if contains(s, "TTL") {
			ttlMentioned = true
		}
	}
	if !ttlMentioned {
		t.Error("expected suggestion mentioning TTL")
	}
}

func TestSuggestionsWithinTarget(t *testing.T) {
	result := BudgetResult{
		ProbeDetectionSeconds:      10,
		RemainingTTLSeconds:        20,
		CachePropagationSeconds:    10,
		UserVisibleRecoverySeconds: 40,
	}

	suggestions := Suggestions(result, 5, 2, 60)
	if len(suggestions) == 0 {
		t.Error("expected at least one suggestion")
	}

	// Within target should suggest testing
	testMentioned := false
	for _, s := range suggestions {
		if contains(s, "drill") {
			testMentioned = true
		}
	}
	if !testMentioned {
		t.Error("expected suggestion mentioning drill/test")
	}
}

func TestSuggestionsOverTarget(t *testing.T) {
	result := BudgetResult{
		ProbeDetectionSeconds:      600,
		RemainingTTLSeconds:        3600,
		CachePropagationSeconds:    300,
		UserVisibleRecoverySeconds: 4500,
	}

	suggestions := Suggestions(result, 30, 20, 600)
	if len(suggestions) == 0 {
		t.Error("expected at least one suggestion")
	}

	// Way over target should suggest Anycast
	anycastMentioned := false
	for _, s := range suggestions {
		if contains(s, "Anycast") {
			anycastMentioned = true
		}
	}
	if !anycastMentioned {
		t.Error("expected suggestion mentioning Anycast")
	}
}

func TestReportLine(t *testing.T) {
	result := BudgetResult{
		ProbeDetectionSeconds:      15,
		RemainingTTLSeconds:        300,
		CachePropagationSeconds:    60,
		UserVisibleRecoverySeconds: 375,
	}

	line := ReportLine(result, 5, 3, 600)
	if line == "" {
		t.Error("expected non-empty report line")
	}
	if !contains(line, "Failover budget") {
		t.Error("expected 'Failover budget' in report line")
	}
	if !contains(line, "within target") {
		t.Error("expected 'within target' in report line")
	}
}

func TestReportLineOverTarget(t *testing.T) {
	result := BudgetResult{
		ProbeDetectionSeconds:      600,
		RemainingTTLSeconds:        3600,
		CachePropagationSeconds:    300,
		UserVisibleRecoverySeconds: 4500,
	}

	line := ReportLine(result, 30, 20, 600)
	if line == "" {
		t.Error("expected non-empty report line")
	}
	if !contains(line, "over target") {
		t.Error("expected 'over target' in report line")
	}
}

func TestPublicResolvers(t *testing.T) {
	if len(PublicResolvers) == 0 {
		t.Error("expected PublicResolvers to be non-empty")
	}
	if !PublicResolvers["8.8.8.8"] {
		t.Error("expected 8.8.8.8 to be a public resolver")
	}
	if !PublicResolvers["1.1.1.1"] {
		t.Error("expected 1.1.1.1 to be a public resolver")
	}
}

func TestPlainTerms(t *testing.T) {
	if PlainTerms["probe"] == "" {
		t.Error("expected probe plain term")
	}
	if PlainTerms["ttl"] == "" {
		t.Error("expected ttl plain term")
	}
	if PlainTerms["cache"] == "" {
		t.Error("expected cache plain term")
	}
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
