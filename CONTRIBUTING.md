# Contributing to Failover Budget (Go)

Thank you for considering contributing to Failover Budget Go! This is a Go port of the failover-budget tool that calculates real user-visible DNS failover recovery time.

## Getting Started

1. Fork the repository
2. Clone your fork: `git clone https://github.com/your-username/failover-budget-go.git`
3. Create a branch: `git checkout -b feature/your-feature-name`
4. Make your changes
5. Run tests: `go test ./...`
6. Run vet: `go vet ./...`
7. Run gofmt: `gofmt -l .` (should return no output)
8. Commit with a descriptive message
9. Push to your fork: `git push origin feature/your-feature-name`
10. Open a pull request

## Development Guidelines

- Write tests for all new functionality, especially for `ComputeBudget`, `Verdict`, `Suggestions`, and `ReportLine`
- Test edge cases: zero values, very large TTLs, over-target scenarios
- Follow Go best practices and idioms
- Keep functions small and focused
- Add comments for exported types and functions
- Update the README if you change CLI flags or behavior
- All commits must include DCO sign-off (`Signed-off-by`)

## Testing DNS Features

The `MeasureCacheHold` function performs real DNS queries. These tests may be slow and depend on network availability. Consider marking them with `//go:build integration` if they require external DNS servers.

## Submitting a Pull Request

- Ensure CI passes on your branch
- Reference any related issues in the PR description
- Keep PRs focused on a single concern
- Be responsive to review feedback

## Code of Conduct

This project follows the CNCF Code of Conduct. Be respectful and inclusive in all interactions.

## License

By contributing, you agree that your contributions will be licensed under the Apache License 2.0.
