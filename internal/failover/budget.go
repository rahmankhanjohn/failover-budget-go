package failover

import (
	"fmt"
	"sort"
)

// Defaults match the Python failover-budget tool.
const (
	ProbeIntervalDefault = 5.0
	FallThresholdDefault = 3
	TTLDefault           = 300
	CacheDefault         = 60
	TargetDefault        = 60
)

// PlainTerms describes each budget term in plain words.
var PlainTerms = map[string]string{
	"probe": "how long until the load balancer notices",
	"ttl":   "how long clients keep the old address",
	"cache": "the part nobody measures",
}

// PublicResolvers are well-known public DNS resolvers used as fallbacks.
var PublicResolvers = map[string]bool{
	"8.8.8.8":         true,
	"8.8.4.4":         true,
	"1.1.1.1":         true,
	"1.0.0.1":         true,
	"9.9.9.9":         true,
	"149.112.112.112": true,
	"208.67.222.222":  true,
	"208.67.220.220":  true,
}

// BudgetResult is the result of a failover budget computation.
type BudgetResult struct {
	ProbeDetectionSeconds      float64 `json:"probe_detection_seconds"`
	RemainingTTLSeconds        float64 `json:"remaining_ttl_seconds"`
	CachePropagationSeconds    float64 `json:"cache_propagation_seconds"`
	UserVisibleRecoverySeconds float64 `json:"user_visible_recovery_seconds"`
	TargetSeconds              float64 `json:"target_seconds"`
	Verdict                    string  `json:"verdict"`
}

// ComputeBudget calculates the failover budget from probe interval,
// fail threshold, TTL, and cache propagation.
func ComputeBudget(probeInterval float64, fallThreshold int, remainingTTL, cachePropagation float64) BudgetResult {
	probeDetection := probeInterval * float64(fallThreshold)
	total := probeDetection + remainingTTL + cachePropagation
	return BudgetResult{
		ProbeDetectionSeconds:      probeDetection,
		RemainingTTLSeconds:        remainingTTL,
		CachePropagationSeconds:    cachePropagation,
		UserVisibleRecoverySeconds: total,
	}
}

// Verdict returns WITHIN_TARGET or OVER_TARGET based on total vs target.
func Verdict(totalSeconds, targetSeconds float64) string {
	if totalSeconds <= targetSeconds {
		return "WITHIN_TARGET"
	}
	return "OVER_TARGET"
}

// Human formats seconds as a human-readable string.
func Human(seconds float64) string {
	s := int(seconds + 0.5)
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	mins, secs := divmod(s, 60)
	if mins < 60 {
		return fmt.Sprintf("%dm %ds", mins, secs)
	}
	hours, mins := divmod(mins, 60)
	return fmt.Sprintf("%dh %dm", hours, mins)
}

func divmod(a, b int) (int, int) {
	return a / b, a % b
}

// IsPrivate reports whether an IPv4 address is in a private/local range.
func IsPrivate(address string) bool {
	parts := splitIP(address)
	if len(parts) != 4 {
		return false
	}
	a, b, _, d := parts[0], parts[1], parts[2], parts[3]
	_ = d
	return (a == 10 ||
		(a == 172 && 16 <= b && b <= 31) ||
		(a == 192 && b == 168) ||
		a == 127 ||
		(a == 169 && b == 254))
}

func splitIP(address string) []int {
	var parts []int
	for _, p := range split(address, ".") {
		if len(p) == 0 {
			return nil
		}
		var n int
		for _, c := range p {
			if c < '0' || c > '9' {
				return nil
			}
			n = n*10 + int(c-'0')
			if n > 255 {
				return nil
			}
		}
		parts = append(parts, n)
	}
	return parts
}

func split(s, sep string) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i:i+1] == sep {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}

// Suggestions returns actionable suggestions for reducing recovery time,
// largest impact first.
func Suggestions(result BudgetResult, probeInterval float64, fallThreshold int, targetSeconds float64) []string {
	total := result.UserVisibleRecoverySeconds
	probe := result.ProbeDetectionSeconds
	ttl := result.RemainingTTLSeconds
	cache := result.CachePropagationSeconds

	var suggestions []string

	// TTL is the dominant term: show the payoff of shortening it
	if ttl > total*0.5 && ttl > 30 {
		for _, newTTL := range []float64{60, 30} {
			if newTTL < ttl {
				newTotal := probe + newTTL + cache
				suggestions = append(suggestions, fmt.Sprintf(
					"Address memory is %d%% of the budget. Cutting it from %ds to %ds drops recovery to %s. Trade-off: more DNS query load.",
					int(ttl/total*100), int(ttl), int(newTTL), Human(newTotal)))
				break
			}
		}
	}

	// Probe detection is a large share: tune it
	if probe > total*0.15 && probe > 30 {
		newProbe := probeInterval * 2
		newTotal := newProbe + ttl + cache
		suggestions = append(suggestions, fmt.Sprintf(
			"Detection is %d%% of the budget. Probe %.0fs, fall %d, rise %d would cut it to %s. Trade-off: slower detection of real failures.",
			int(probe/total*100), probeInterval, 2, 2, Human(newTotal)))
	}

	// Cache propagation is large: measure it
	if cache > total*0.2 {
		suggestions = append(suggestions, fmt.Sprintf(
			"Cache holdover is %d%% of the budget. Measure the real cache hold to replace the guess with a number.",
			int(cache/total*100)))
	}

	// Over target by a lot: architecture change
	if total > targetSeconds*5 {
		suggestions = append(suggestions, fmt.Sprintf(
			"Recovery is %.0fx your target. Shorter TTLs buy time. If the target stays below %s, you need Anycast for the TTL term.",
			total/targetSeconds, Human(targetSeconds)))
	}

	// Within target: test it
	if total <= targetSeconds {
		suggestions = append(suggestions,
			"Budget headroom exists. Test it with a real drill before you trust it. A number you have not drilled is a wish.")
	}

	// If nothing triggered, at least one
	if len(suggestions) == 0 {
		suggestions = append(suggestions,
			"Run the drill once a quarter. The number you have not measured is the one that hides in the incident report.")
	}

	sort.Strings(suggestions)
	return suggestions
}

// ReportLine returns a single paste-ready line for a runbook or ticket.
func ReportLine(result BudgetResult, probeInterval float64, fallThreshold int, targetSeconds float64) string {
	total := result.UserVisibleRecoverySeconds
	verdict := Verdict(total, targetSeconds)
	verdictText := "within target"
	if verdict == "OVER_TARGET" {
		verdictText = fmt.Sprintf("over target by %s", Human(total-targetSeconds))
	}

	parts := []string{
		fmt.Sprintf("Failover budget: %s user-visible recovery against a %s target (%s).",
			Human(total), Human(targetSeconds), verdictText),
		fmt.Sprintf("Breakdown: probe %s, address memory %s, cache holdover %s.",
			Human(result.ProbeDetectionSeconds),
			Human(result.RemainingTTLSeconds),
			Human(result.CachePropagationSeconds)),
	}

	suggestions := Suggestions(result, probeInterval, fallThreshold, targetSeconds)
	if len(suggestions) > 0 {
		parts = append(parts, fmt.Sprintf("Top suggestion: %s", suggestions[0]))
	}

	return fmt.Sprintf("%s %s", parts[0], parts[1]) + (func() string {
		if len(parts) > 2 {
			return " " + parts[2]
		}
		return ""
	})()
}

// ResolverList returns the resolver list from a spec string.
func ResolverList(spec string) []string {
	if spec != "" && spec != "auto" {
		var result []string
		for _, r := range splitComma(spec) {
			if trimmed := trimSpace(r); trimmed != "" {
				result = append(result, trimmed)
			}
		}
		return result
	}
	return discoverResolvers()
}

func splitComma(s string) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}

func trimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}

func discoverResolvers() []string {
	var result []string
	for r := range PublicResolvers {
		result = append(result, r)
	}
	return result
}
