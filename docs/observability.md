# Observability & Alerting Guide (OpenTelemetry)

*Read this in other languages: [日本語 (Japanese)](observability_ja.md)*

`corba-go` provides built-in OpenTelemetry instrumentation (`orb/telemetry`) for CORBA IIOP servers, clients, `naming-service`, and `event-service`.

---

## Architecture

- **`orb/iiop.Observer`**: Lightweight hook interface in `orb/iiop` keeping the core protocol decoupled from telemetry backends.
- **`orb/telemetry.Provider`**: Manages OpenTelemetry `TracerProvider` and `MeterProvider` with both:
  - **Prometheus pull exporter** on `/metrics` (localhost-bound by default).
  - **OTLP HTTP push exporter** for traces and metrics when `-otlp-endpoint` or `OTEL_EXPORTER_OTLP_ENDPOINT` is configured.
- **Structured Logging (`log/slog`)**: Outputs JSON logs with `trace_id` (falling back to Go 1.27 `uuid.NewV7()` correlation IDs when unsampled).

---

## Admin HTTP Endpoints

When `-metrics-addr` is set (default `127.0.0.1:9090` for `naming-service`, `127.0.0.1:9091` for `event-service`):

| Endpoint | Description |
| :--- | :--- |
| `/metrics` | OpenTelemetry metrics exposed in Prometheus text format |
| `/healthz` | Liveness probe returning JSON (`{"status":"ok",...}`) via Go 1.27 `encoding/json/v2` |
| `/readyz` | Readiness probe (`200 OK` when ready, `503 Service Unavailable` during shutdown) |
| `/debug/pprof/` | Go runtime profiles including Go 1.27 `goroutineleak` (only when `-enable-pprof` is enabled) |

> **Security Note**: Keep `-metrics-addr` bound to `127.0.0.1` or a private internal network, especially when `-enable-pprof` is enabled.

---

## Exported Metrics

### IIOP Layer (Low-Cardinality Labels)

| Metric Name (OTel / Prometheus) | Type | Labels | Description |
| :--- | :--- | :--- | :--- |
| `corba.iiop.requests` (`corba_iiop_requests_total`) | Counter | `role`, `service`, `operation`, `reply_status` | Total IIOP requests processed |
| `corba.iiop.request.duration` (`corba_iiop_request_duration_seconds`) | Histogram | `role`, `service`, `operation`, `reply_status` | Request latency in seconds (supports P95/P99 via `histogram_quantile`) |
| `corba.iiop.errors` (`corba_iiop_errors_total`) | Counter | `role`, `reason` | Errors by reason (`header`, `decode`, `handler`, `size_limit`, `write`, `system_exception`, etc.) |
| `corba.iiop.connections.active` (`corba_iiop_connections_active`) | UpDownCounter | `role` | Current active IIOP TCP connections |
| `corba.iiop.bytes.received` (`corba_iiop_bytes_received_bytes_total`) | Counter | `role` | Total GIOP bytes received |
| `corba.iiop.bytes.sent` (`corba_iiop_bytes_sent_bytes_total`) | Counter | `role` | Total GIOP bytes sent |

### CORBA Services

| Metric Name | Type | Description |
| :--- | :--- | :--- |
| `corba.naming.bindings` | UpDownCounter | Current number of bound names in `CosNaming` |
| `corba.naming.operations` | Counter (`operation`, `result`) | Total `CosNaming` operations (`ok` / `error`) |
| `corba.event.consumers` | UpDownCounter | Current number of connected `PushConsumer` endpoints |
| `corba.event.published` | Counter | Total events published through `EventChannel` |
| `corba.event.delivery.failures` | Counter | Failed IIOP deliveries to push consumers |

---

## OTel Collector & Alerting Rules

Ready-to-use deployment templates live under `deploy/observability/`:

- **[deploy/observability/otel-collector-config.yaml](../deploy/observability/otel-collector-config.yaml)**: Receives OTLP HTTP (`:4318`) / gRPC (`:4317`) from `corba-go` services and exports Prometheus metrics on `:8889`.
- **[deploy/observability/corba-alert-rules.yaml](../deploy/observability/corba-alert-rules.yaml)**: Alerting rules compatible with Prometheus / Alertmanager / VictoriaMetrics / Grafana Mimir:
  - `CorbaIIOPHighErrorRate` (> 5% error rate for 5m)
  - `CorbaIIOPHighP99Latency` (P99 > 500ms for 5m)
  - `CorbaIIOPOversizedOrMalformedMessages` (GIOP protocol / size-limit error spike)
  - `CorbaIIOPActiveConnectionsHigh` (> 500 concurrent IIOP connections)
  - `CorbaEventDeliveryFailures` (CosEvent consumer push failures)
  - `CorbaServiceDown` (scrape target down)

### Example: Exporting to an OTel Collector

```bash
./bin/naming-service \
  -port 2809 \
  -metrics-addr 127.0.0.1:9090 \
  -otlp-endpoint http://127.0.0.1:4318 \
  -otlp-insecure=true
```
