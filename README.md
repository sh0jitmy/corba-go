# corba-go

[![Go Reference](https://pkg.go.dev/badge/github.com/sh0jitmy/corba-go.svg)](https://pkg.go.dev/badge/github.com/sh0jitmy/corba-go)
[![Tests](https://github.com/sh0jitmy/corba-go/actions/workflows/tests.yml/badge.svg)](https://github.com/sh0jitmy/corba-go/actions/workflows/tests.yml)
[![omniORB Interop](https://github.com/sh0jitmy/corba-go/actions/workflows/interop.yml/badge.svg)](https://github.com/sh0jitmy/corba-go/actions/workflows/interop.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/sh0jitmy/corba-go)](https://goreportcard.com/report/github.com/sh0jitmy/corba-go)

*Read this in other languages: [日本語 (Japanese)](README_ja.md)*

A native Go implementation of CORBA middleware. `corba-go` provides a pure-Go Object Request Broker (ORB), an OMG IDL compiler (`idlc`), standard CORBA services (`CosNaming`, `CosEvent`), a dynamic REST-to-CORBA gateway, OpenTelemetry observability, and continuous bidirectional interoperability verification against C++ **omniORB 4.3**.

## Features

- **IDL Compiler (`idlc`)**: Compiles OMG IDL into formatted Go interfaces, client stubs, and server skeletons.
  - Supported IDL constructs: `struct`, `exception`, `typedef`, `sequence`, `enum`, `union`, primitive types (`short`, `unsigned short`, `long`, `unsigned long`, `long long`, `unsigned long long`, `float`, `double`, `octet`, `string`, `boolean`), `Object`, `any`, and `//` / `/* */` comments.
  - Generates three cleanly separated files: `*_types.go`, `*_stub.go`, and `*_skel.go`.
- **ORB Core**:
  - CDR (Common Data Representation) marshaling/unmarshaling with strict byte alignment and bounds checking.
  - GIOP 1.2 & IIOP (Internet Inter-ORB Protocol) support including 8-byte body alignment, `LocateRequest`, `CloseConnection`, `_non_existent`, `SystemException` replies, object-key routing (`iiop.Router`), message size limits, timeouts, and graceful shutdown (`Shutdown(ctx)`).
  - OMG CDR encapsulation compliant IOR (Interoperable Object Reference) encoding/decoding verified with `catior` and `omniORB`.
- **Naming Service (`CosNaming`)**: Thread-safe in-memory name-to-IOR binding and resolution supporting `NameComponent.Kind`, structured logging, and OpenTelemetry metrics.
- **Event Service (`CosEvent`)**: Push-model event channel that broadcasts `cdr.Any` events to registered `PushConsumer` IOR endpoints over IIOP.
- **REST-CORBA Gateway**: Dynamic JSON-to-CORBA HTTP proxy utilizing runtime IDL parsing (DII-like mechanism).
- **OpenTelemetry Observability**: Built-in distributed tracing, Prometheus `/metrics`, OTLP HTTP export, `/healthz` & `/readyz` probes, optional `/debug/pprof/` (including Go 1.27 `goroutineleak`), and ready-to-use OTel Collector & alerting rule templates. See [docs/observability.md](docs/observability.md).

## Requirements

- **Go 1.27.5+**
- **Make**
- **Docker** (optional, for running the local C++ omniORB interoperability container)

## Directory Structure

```text
corba-go/
├── cmd/                          # Command-line entry points
│   ├── idlc/                     # OMG IDL compiler
│   ├── naming-service/           # Standalone CosNaming service
│   ├── event-service/            # Standalone CosEvent service
│   └── rest-gateway/             # Dynamic REST-to-CORBA proxy gateway
├── internal/
│   └── servicehost/              # Shared IIOP + OTel service bootstrap & graceful shutdown
├── orb/                          # Core ORB protocols & observability
│   ├── cdr/                      # CDR encoder/decoder + Any type
│   ├── giop/                     # GIOP 1.2 headers, requests, replies, SystemException
│   ├── iiop/                     # IIOP client/server, Router, options & Observer hooks
│   ├── iop/                      # IOR / IIOPProfile encoding/decoding
│   └── telemetry/                # OpenTelemetry TracerProvider, MeterProvider, admin HTTP
├── idlc/                         # IDL compiler internals (lexer, parser, AST, generator)
├── services/                     # Standard CORBA service implementations
│   ├── naming/                   # CosNaming (IDL + server + generated code)
│   └── event/                    # CosEvent (IDL + server + generated code)
├── e2e/                          # Pure-Go E2E tests & omniORB Docker E2E runner
├── interop/
│   └── omniorb/                  # Bidirectional C++ omniORB 4.3 / omniNames test suite
├── deploy/
│   └── observability/            # OTel Collector config & Prometheus alerting rules
├── docs/                         # Detailed English & Japanese documentation
└── examples/                     # Usage examples
```

## Quick Start (Makefile)

```bash
# Build the IDL compiler (idlc) and CORBA services
make build

# Generate Go code from IDL files
make generate

# Run unit & E2E tests with race detector
make test
make e2e

# Run fuzz smoke tests (CDR, GIOP, IOR, IDL parser)
make fuzz

# Run bidirectional C++ omniORB & omniNames E2E suite in Docker
make interop

# Start Naming Service (:2809) or Event Service (:2810)
make run-naming
make run-event
```

## Manual Usage

### 1. Compiling IDL

`idlc` generates three formatted Go files from an IDL definition:

```bash
go build -o bin/idlc ./cmd/idlc/
./bin/idlc -pkg mypkg -out ./gen MyService.idl
# Output: gen/MyService_types.go, gen/MyService_stub.go, gen/MyService_skel.go
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-pkg` | Lowercase IDL module name | Go package name for generated code |
| `-out` | `.` | Output directory (created automatically if missing) |

### 2. Running Services (with OpenTelemetry)

```bash
# Start Naming Service (IIOP :2809, admin/metrics 127.0.0.1:9090)
./bin/naming-service -port 2809 -metrics-addr 127.0.0.1:9090

# Start Event Service (IIOP :2810, admin/metrics 127.0.0.1:9091)
./bin/event-service -port 2810 -metrics-addr 127.0.0.1:9091
```

Both services support `-host`, `-ior-host`, `-ior-file`, `-metrics-addr`, `-otlp-endpoint` (or `OTEL_EXPORTER_OTLP_ENDPOINT`), `-otlp-insecure`, and `-enable-pprof`. See [docs/observability.md](docs/observability.md) for details.

### 3. IOR Utility

```go
import "github.com/sh0jitmy/corba-go/orb/iop"

// Create an OMG CDR-compliant IOR
ior := iop.NewIOR("IDL:MyModule/MyInterface:1.0", "localhost", 2809, []byte("MyObject"))
iorStr := ior.StringifyIOR()

// Parse an IOR string
parsed, _ := iop.ParseIOR(iorStr)
profile, _ := iop.ParseIIOPProfile(parsed.Profiles[0].ProfileData)
fmt.Printf("Host: %s, Port: %d, ObjectKey: %s\n", profile.Host, profile.Port, string(profile.ObjectKey))
```

### 4. REST-CORBA Gateway

```bash
go build -o bin/rest-gateway ./cmd/rest-gateway/
./bin/rest-gateway -idl ./examples/basic_test/test.idl -port 8080

curl -X POST http://localhost:8080/api/invoke \
  -H "Content-Type: application/json" \
  -d '{
    "target_name": [{"id": "Math", "kind": "Service"}],
    "interface": "Math",
    "method": "Add",
    "args": [10, 20]
  }'
```

## Examples

### Naming Service Example

```bash
# Terminal 1: Start Naming Service
./bin/naming-service

# Terminal 2: Register a CORBA server
cd examples/naming_test
go run server_main.go test_types.go test_stub.go test_skel.go

# Terminal 3: Resolve and invoke
cd examples/naming_test/client
go run client_main.go test_types.go test_stub.go test_skel.go
```

### Event Service Example

```bash
# Terminal 1: Start Event Service
./bin/event-service

# Terminal 2: Register a consumer
cd examples/event_test/consumer
go run consumer_main.go

# Terminal 3: Push events from a supplier
cd examples/event_test/supplier
go run supplier_main.go
```

## Documentation

- **Observability & Alerting Guide**: [docs/observability.md](docs/observability.md) ([日本語](docs/observability_ja.md))
- **Contributing Guide**: [CONTRIBUTING.md](CONTRIBUTING.md) ([日本語](CONTRIBUTING_ja.md))
- **Project Story & Walkthrough**: [TECH_ARTICLE.md](TECH_ARTICLE.md) ([日本語](TECH_ARTICLE_ja.md))

## License

This project is licensed under the [Apache 2.0 License](LICENSE).
