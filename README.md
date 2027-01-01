# Failover Budget (Go)

[![Go Version](https://img.shields.io/github/go-mod/go-version/rahmankhanjohn/failover-budget-go)](https://github.com/rahmankhanjohn/failover-budget-go)
[![License](https://img.shields.io/github/license/rahmankhanjohn/failover-budget-go)](LICENSE)
[![Release](https://img.shields.io/github/v/release/rahmankhanjohn/failover-budget-go)](https://github.com/rahmankhanjohn/failover-budget-go/releases)
[![Build](https://img.shields.io/github/actions/workflow/status/rahmankhanjohn/failover-budget-go/ci.yml)](https://github.com/rahmankhanjohn/failover-budget-go/actions)

A Go port of the [failover-budget](https://github.com/rahmankhanjohn/failover-budget) tool — calculates what DNS/GSLB failover recovery actually costs in user-visible seconds.

> 📖 **Companion guide**: [DNS Failover Budget — Measuring Real User-Visible Failover Recovery](https://github.com/rahmankhanjohn/sovereign-cloud-guides/blob/main/dns-failover-budget.md) — the written walkthrough of the budget model, the cache-hold measurement method, and the quarterly drill checklist.

## Why this exists

When a service fails over, users don't experience the appliance's decision time — they experience probe detection + remaining TTL + cache propagation. Most teams only measure the first term. This tool measures all three, so you know your real recovery time before an incident happens.

Inspired by the same "build from your own problem" philosophy as the original Python tool — built because someone was getting paged at 3 AM and needed to know the real number.

## How it works

```
visible_recovery = probe_detection + remaining_ttl + cache_propagation

  probe_detection   = probe_interval × fall_threshold (when the LB notices)
  remaining_ttl     = worst case, failure right after a resolver cached
  cache_propagation = resolver and client caches beyond TTL expiry
```

It also includes a minimal DNS client (UDP, no dependencies) to measure the real cache hold time of your resolver — because public resolvers are anycast and edges hold answers independently.

## Installation

```bash
go install github.com/rahmankhanjohn/failover-budget-go/cmd/failover-budget@latest
```

## Usage

```bash
# Calculate failover budget
failover-budget --probe-interval 5 --fall-threshold 3 --ttl 300 --cache-propagation 60 --target 60

# JSON output for scripting
failover-budget --json --probe-interval 5 --fall-threshold 3 --ttl 300 --cache-propagation 60 --target 60

# CSV budget output (header and one result row)
failover-budget --csv --probe-interval 5 --fall-threshold 3 --ttl 300 --cache-propagation 60 --target 60

# One-line report for a ticket or runbook
failover-budget --report --probe-interval 5 --fall-threshold 3 --ttl 300 --cache-propagation 60 --target 60

# Measure real DNS cache hold time
failover-budget --measure-cache yourapp.example.com --resolver 8.8.8.8

# Exit code 0 if within target, 1 if over
```

`--csv` cannot be combined with `--json`, `--report` or `--measure-cache`.
It uses the same budget fields and exit status as JSON output.

## Build

```bash
go build -o failover-budget ./cmd/failover-budget/
```

## Test

```bash
go test ./...
```

## Metallb Integration

The `internal/metallb` package provides a Prometheus metrics endpoint for measuring
actual failover latency. Deploy alongside MetalLB to track user-visible recovery:

```bash
go run github.com/rahmankhanjohn/failover-budget-go/cmd/metallb-latency-gauge@latest &
```

Metrics exposed:
- `metallb_failover_duration_seconds` – last observed failover time
- `metallb_failover_count_total` – cumulative failover count
- `metallb_failover_avg_duration_seconds` – rolling average

Scrape with Prometheus:
```yaml
scrape_configs:
  - job_name: 'metallb-failover'
    static_configs:
      - targets: ['metallb-latency-gauge:8080']
```

Compare against your target (Article 41):
```
# Alert when average failover > 60s
alert: MetallbFailoverTooSlow
expr: metallb_failover_avg_duration_seconds > 60
for: 5m
```

## License

MIT License
