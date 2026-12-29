package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/rahmankhanjohn/failover-budget-go/internal/failover"
)

const (
	hostDefault     = "yourapp.example.com"
	resolverDefault = "auto"
)

func main() {
	probeInterval := flag.Float64("probe-interval", failover.ProbeIntervalDefault, "health probe interval in seconds")
	fallThreshold := flag.Int("fall-threshold", failover.FallThresholdDefault, "consecutive probe failures before demote")
	ttl := flag.Int("ttl", failover.TTLDefault, "DNS TTL in seconds, worst case remaining")
	cachePropagation := flag.Float64("cache-propagation", failover.CacheDefault, "resolver/client cache propagation beyond TTL, seconds")
	target := flag.Float64("target", failover.TargetDefault, "recovery target in seconds")
	jsonOut := flag.Bool("json", false, "machine-readable JSON output")
	csvOut := flag.Bool("csv", false, "machine-readable CSV budget output")
	report := flag.Bool("report", false, "one paste-ready line for a runbook or ticket")
	measureCache := flag.String("measure-cache", "", "measure the real cache hold of HOST and exit")
	resolver := flag.String("resolver", resolverDefault, "resolver IP or comma-separated list (auto uses system DNS)")
	sampleInterval := flag.Float64("sample-interval", 3.0, "seconds between probes during measurement")
	maxSeconds := flag.Float64("max-seconds", 120.0, "give up measuring after this long")
	flag.Parse()
	if *csvOut && (*jsonOut || *report || *measureCache != "") {
		fmt.Fprintln(os.Stderr, "--csv cannot be combined with --json, --report or --measure-cache")
		os.Exit(2)
	}

	if *measureCache != "" {
		resolvers := failover.ResolverList(*resolver)
		m, err := failover.MeasureCacheHold(*measureCache, resolvers, time.Duration(*sampleInterval)*time.Second, time.Duration(*maxSeconds)*time.Second)
		if err != nil {
			fmt.Fprintf(os.Stderr, "measurement failed: %v\n", err)
			os.Exit(2)
		}
		if *jsonOut {
			b, err := json.MarshalIndent(m, "", "  ")
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to marshal measurement: %v\n", err)
				os.Exit(2)
			}
			fmt.Println(string(b))
		} else {
			fmt.Println(renderMeasurement(*m))
		}
		if !*report {
			os.Exit(0)
		}
	}

	if *probeInterval <= 0 || *fallThreshold < 1 {
		fmt.Fprintln(os.Stderr, "probe interval must be > 0 and fall threshold >= 1")
		os.Exit(2)
	}
	if *ttl < 0 || *cachePropagation < 0 {
		fmt.Fprintln(os.Stderr, "ttl and cache-propagation must be >= 0")
		os.Exit(2)
	}

	result := failover.ComputeBudget(*probeInterval, *fallThreshold, float64(*ttl), *cachePropagation)
	result.TargetSeconds = *target
	result.Verdict = failover.Verdict(result.UserVisibleRecoverySeconds, *target)

	if *csvOut {
		if err := failover.WriteBudgetCSV(os.Stdout, result); err != nil {
			fmt.Fprintf(os.Stderr, "failed to write CSV: %v\n", err)
			os.Exit(2)
		}
	} else if *report {
		fmt.Println(failover.ReportLine(result, *probeInterval, *fallThreshold, *target))
	} else if *jsonOut {
		b, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to marshal result: %v\n", err)
			os.Exit(2)
		}
		fmt.Println(string(b))
	} else {
		fmt.Println(render(result, *probeInterval, *fallThreshold, *target))
	}

	if result.Verdict == "WITHIN_TARGET" {
		os.Exit(0)
	}
	os.Exit(1)
}

func render(result failover.BudgetResult, probeInterval float64, fallThreshold int, targetSeconds float64) string {
	total := result.UserVisibleRecoverySeconds
	lines := []string{
		"Failover budget",
		"==================================================================",
	}
	rows := []struct {
		name  string
		note  string
		value float64
		plain string
	}{
		{"Detection", fmt.Sprintf("%.0fs interval x %d failures", probeInterval, fallThreshold), result.ProbeDetectionSeconds, failover.PlainTerms["probe"]},
		{"Address memory", "worst case, just after a cache fill", result.RemainingTTLSeconds, failover.PlainTerms["ttl"]},
		{"Cache holdover", "resolvers and clients beyond TTL", result.CachePropagationSeconds, failover.PlainTerms["cache"]},
	}
	for _, row := range rows {
		pct := 0.0
		if total > 0 {
			pct = row.value / total * 100
		}
		lines = append(lines, fmt.Sprintf("  %-20s %9s  %5.1f%%   %s", row.name, failover.Human(row.value), pct, row.plain))
		lines = append(lines, fmt.Sprintf("  %-40s%s", "", ""))
	}
	lines = append(lines, "--------------------------------------------------------------")
	lines = append(lines, fmt.Sprintf("  %-20s %9s   target %s", "User-visible recovery", failover.Human(total), failover.Human(targetSeconds)))
	if result.Verdict == "WITHIN_TARGET" {
		lines = append(lines, fmt.Sprintf("  Result: WITHIN TARGET (%s of budget left)", failover.Human(targetSeconds-total)))
	} else {
		lines = append(lines, fmt.Sprintf("  Result: OVER TARGET by %s", failover.Human(total-targetSeconds)))
	}
	lines = append(lines, "")
	annualMinutes := 525.6
	if total > 0 {
		incidents := int(annualMinutes * 60 / total)
		lines = append(lines, fmt.Sprintf("  At 99.9%% availability (525.6 min/year) this budget allows %d failovers a year.", incidents))
	}
	lines = append(lines, "")
	suggestions := failover.Suggestions(result, probeInterval, fallThreshold, targetSeconds)
	if len(suggestions) > 0 {
		lines = append(lines, "  What to change (largest lever first)")
		for _, s := range suggestions {
			lines = append(lines, fmt.Sprintf("  - %s", s))
		}
		lines = append(lines, "")
	}
	lines = append(lines, "Console timestamps measure the appliance decision.")
	lines = append(lines, "This measures what users experience.")
	return formatLines(lines)
}

func renderMeasurement(m failover.CacheHoldMeasurement) string {
	lines := []string{
		"Cache hold measurement",
		"==================================================================",
		fmt.Sprintf("  Target        %s", m.Host),
		fmt.Sprintf("  Resolver      %s", m.Resolver),
		fmt.Sprintf("  Declared TTL  %d seconds", m.AuthoritativeTTL),
	}
	if m.HoldSeconds == nil {
		lines = append(lines, fmt.Sprintf("  Observed hold  at least %d seconds", m.AuthoritativeTTL))
		lines = append(lines, "  Reliable      yes, this is a lower bound")
	} else {
		lines = append(lines, fmt.Sprintf("  Observed hold  %s", failover.Human(*m.HoldSeconds)))
		if m.Reliable {
			lines = append(lines, "  Reliable      yes, observed hold >= declared TTL")
		} else {
			lines = append(lines, "  Reliable      NO, observed hold is below the declared TTL")
			lines = append(lines, "                this is an anycast artefact, not a real expiry")
		}
	}
	lines = append(lines, fmt.Sprintf("  Samples       %d", m.Samples))
	lines = append(lines, fmt.Sprintf("  Note          %s", m.Note))
	if m.Anycast {
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("  WARNING       %s is an anycast public resolver.", m.Resolver))
		lines = append(lines, "                Edges hold answers independently, so the observed")
		lines = append(lines, "                hold can be short. Measure against the resolver")
		lines = append(lines, "                your users really use.")
	}
	lines = append(lines, "")
	lines = append(lines, "Run this from the network whose users you care about.")
	lines = append(lines, "Your resolver is not their resolver.")
	return formatLines(lines)
}

func formatLines(lines []string) string {
	result := ""
	for i, line := range lines {
		result += line
		if i < len(lines)-1 {
			result += "\n"
		}
	}
	return result
}
