# Contributing to corba-go

*Read this in other languages: [日本語 (Japanese)](CONTRIBUTING_ja.md)*

Thank you for your interest in contributing to `corba-go`! Following these guidelines helps keep the codebase consistent, secure, and easy to review.

---

## Development Environment

- **Go**: 1.27.5 or later (check with `go version`)
- **Make**: Used for builds, tests, linting, and code generation
- **Git**: Commits should include a DCO sign-off (`git commit -s`)
- **Docker** *(optional)*: Required only to run the local C++ omniORB interoperability suite (`make interop`)

---

## Building

```bash
# Clone the repository
git clone https://github.com/sh0jitmy/corba-go.git
cd corba-go

# Install development tools (golangci-lint v2, govulncheck, actionlint, etc.)
make tools

# Build idlc, naming-service, and event-service into bin/
make build
```

- Run `make generate` after modifying `.idl` files to regenerate Go stubs and skeletons.
- Run `make clean` to remove build artifacts in `bin/`.

---

## Testing, Fuzzing, and Static Analysis

```bash
# Run all unit & E2E tests with race detector
make test

# Run NamingService & EventService E2E tests
make e2e

# Run fuzz smoke tests (CDR, GIOP, IOR, IDL parser)
make fuzz

# Run static analysis (must report 0 issues)
make lint

# Run vulnerability scan
make vulncheck

# Run C++ omniORB & omniNames Docker interoperability suite (requires Docker)
make interop
```

- All packages must pass `go test -race ./...` and `golangci-lint run ./...` with **0 issues** before opening a PR.
- Security vulnerabilities reported by `govulncheck ./...` must be resolved.

---

## Contribution Workflow

1. Check existing issues or open a new **Issue** describing the feature or bug.
2. Create a topic branch from `main`:
   ```bash
   git checkout -b feat/your-feature
   ```
3. Implement your changes along with unit or E2E tests.
4. Commit with a Conventional Commits message and DCO sign-off:
   ```bash
   git commit -s -m "feat: add your awesome feature"
   ```
5. Push your branch and open a **Pull Request** against `main`.
6. Ensure both GitHub Actions workflows (`Tests` and `omniORB Interop`) pass.

---

## Coding Standards

- **Formatting**: Format all Go files with `gofmt -s -w .` (enforced by CI).
- **Naming**: Follow idiomatic Go conventions; exported symbols must have clear godoc comments.
- **Error Handling**: Wrap errors with `%w` (`fmt.Errorf("context: %w", err)`). Never ignore `Close()` or I/O errors silently without explicit intent.
- **Concurrency & Safety**: Avoid data races (`-race`), guard message allocations with size limits, and ensure goroutines exit cleanly on shutdown.
- **Observability**: Use `log/slog` for structured logging and keep OpenTelemetry metric labels low-cardinality.

---

## Reporting Bugs

- Search existing Issues first to avoid duplicates.
- Include your OS, Go version, reproduction steps, expected behavior, and actual behavior (plus minimal IDL / Go snippets when applicable).

---

## Updating Documentation

- When changing CLI flags, behavior, or architecture, update both English and Japanese documentation (`README.md` / `README_ja.md`, `docs/*.md` / `docs/*_ja.md`).

---

## License

`corba-go` is licensed under the **Apache 2.0 License**. By contributing, you agree that your contributions will be licensed under the same terms.
