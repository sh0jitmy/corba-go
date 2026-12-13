# Implementing CORBA from Scratch in Go

*Read this in other languages: [日本語 (Japanese)](TECH_ARTICLE_ja.md)*

---

## Motivation

- **Passion for Low-Level Protocol Engineering**
  Implementing wire protocols from scratch—bit layouts, byte alignment, framing, and cross-implementation interoperability—is deeply rewarding. Building a CORBA ORB in Go is a great way to practice protocol engineering end-to-end.
- **Modernizing Legacy Infrastructure**
  CORBA still underpins critical industrial, telecom, and embedded systems that cannot be replaced overnight. Bringing modern Go ergonomics, continuous security scanning, and OpenTelemetry observability to CORBA improves the developer experience around legacy systems.

---

## Concept

`corba-go` implements a native CORBA middleware stack in pure Go.

| Aspect | Approach |
| :--- | :--- |
| **Target** | **CORBA (GIOP 1.2 / IIOP / CDR / IOR)**—a classic distributed object protocol with few modern Go implementations |
| **Interoperability** | Verified continuously in CI against C++ **omniORB 4.3** (`omniidl`, `catior`, `omniNames`) |
| **Security & Reliability** | Regular Go toolchain upgrades (`Go 1.27.5+`), `govulncheck`, fuzz testing, and `golangci-lint v2` |
| **Observability** | First-class **OpenTelemetry** traces, Prometheus `/metrics`, OTLP export, and structured `log/slog` logging |
| **Portability** | Pure Go—builds and runs on Linux, macOS, and Windows without CGO |

---

## Step-by-Step Walkthrough

### 1. Prerequisites

- **Go 1.27.5+** (verify with `go version`)
- **Make**
- **Git**

### 2. Clone the Repository

```bash
git clone https://github.com/sh0jitmy/corba-go.git
cd corba-go
```

### 3. Build the Compiler and Services

```bash
make build
```

This builds `bin/idlc`, `bin/naming-service`, and `bin/event-service`.

### 4. Compile an OMG IDL File

```bash
./bin/idlc -pkg mypkg -out ./gen path/to/example.idl
```

`idlc` parses OMG IDL (including `struct`, `enum`, `union`, `sequence`, `exception`, `typedef`, `any`, and `interface`) and outputs three `gofmt`-formatted Go files:
- `example_types.go` — Go types, CDR `Encode`/`Decode` methods, and interface definitions
- `example_stub.go` — IIOP client stub
- `example_skel.go` — IIOP server skeleton

### 5. Start CORBA Services

#### Naming Service (`CosNaming`)
```bash
# Listens for IIOP on :2809 and exposes OTel /metrics & /healthz on 127.0.0.1:9090
./bin/naming-service
```

#### Event Service (`CosEvent`)
```bash
# Listens for IIOP on :2810 and exposes OTel /metrics & /healthz on 127.0.0.1:9091
./bin/event-service
```

> **Tip**: You can also run `make run-naming` and `make run-event`.

### 6. Run the End-to-End Tests

```bash
# Pure-Go E2E tests (NamingService, EventService Push delivery, and combined discovery flow)
make e2e

# Full bidirectional C++ omniORB 4.3 & omniNames E2E suite (requires Docker)
make interop
```

---

## Conclusion

`corba-go` combines the **simplicity, safety, and observability of modern Go** with **real wire-level CORBA interoperability**, making it easier to test, bridge, and maintain CORBA-based systems today.
