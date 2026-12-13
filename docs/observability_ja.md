# オブザーバビリティ & アラートガイド (OpenTelemetry)

*他言語で読む: [English](observability.md)*

`corba-go` は、CORBA IIOP サーバ／クライアントおよび `naming-service`・`event-service` 向けの OpenTelemetry 計装（`orb/telemetry`）を標準搭載しています。

---

## アーキテクチャ

- **`orb/iiop.Observer`**: `orb/iiop` コアを特定の監視バックエンドへ密結合させないための軽量フックインターフェース。
- **`orb/telemetry.Provider`**: OpenTelemetry の `TracerProvider` および `MeterProvider` を管理し、以下の両方をサポートします：
  - **Prometheus Pull エクスポータ**: `/metrics` エンドポイント（デフォルトで localhost バインド）。
  - **OTLP HTTP Push エクスポータ**: `-otlp-endpoint` または環境変数 `OTEL_EXPORTER_OTLP_ENDPOINT` 指定時にトレース・メトリクスを自動送信。
- **構造化ログ (`log/slog`)**: JSON 形式でログを出力し、トレースの `trace_id`（未サンプリング時は Go 1.27 標準の `uuid.NewV7()` 相関 ID）を付与します。

---

## 管理用 HTTP エンドポイント

`-metrics-addr` 指定時（デフォルト: `naming-service` は `127.0.0.1:9090`、`event-service` は `127.0.0.1:9091`）に以下を公開します：

| エンドポイント | 説明 |
| :--- | :--- |
| `/metrics` | OpenTelemetry メトリクスの Prometheus 形式出力 |
| `/healthz` | Liveness プローブ（Go 1.27 `encoding/json/v2` で `{"status":"ok",...}` を返却） |
| `/readyz` | Readiness プローブ（稼働時は `200 OK`、停止処理中は `503 Service Unavailable`） |
| `/debug/pprof/` | Go 1.27 `goroutineleak` を含む各種プロファイル（`-enable-pprof` 有効時のみ） |

> **セキュリティ注意**: 特に `-enable-pprof` を有効化する場合、`-metrics-addr` は `127.0.0.1` または保護された内部ネットワークに限定してバインドしてください。

---

## 出力メトリクス一覧

### IIOP レイヤ（低カーディナリティ設計）

| メトリクス名（OTel / Prometheus） | 種別 | ラベル | 説明 |
| :--- | :--- | :--- | :--- |
| `corba.iiop.requests` (`corba_iiop_requests_total`) | Counter | `role`, `service`, `operation`, `reply_status` | IIOP リクエスト総数 |
| `corba.iiop.request.duration` (`corba_iiop_request_duration_seconds`) | Histogram | `role`, `service`, `operation`, `reply_status` | リクエスト処理時間（秒、`histogram_quantile` で P95/P99 算出可） |
| `corba.iiop.errors` (`corba_iiop_errors_total`) | Counter | `role`, `reason` | 理由別エラー数（`header`, `decode`, `handler`, `size_limit`, `write`, `system_exception` 等） |
| `corba.iiop.connections.active` (`corba_iiop_connections_active`) | UpDownCounter | `role` | 現在の同時 IIOP TCP 接続数 |
| `corba.iiop.bytes.received` (`corba_iiop_bytes_received_bytes_total`) | Counter | `role` | 受信 GIOP バイト総数 |
| `corba.iiop.bytes.sent` (`corba_iiop_bytes_sent_bytes_total`) | Counter | `role` | 送信 GIOP バイト総数 |

### CORBA サービス固有

| メトリクス名 | 種別 | 説明 |
| :--- | :--- | :--- |
| `corba.naming.bindings` | UpDownCounter | `CosNaming` の現在のバインディング数 |
| `corba.naming.operations` | Counter (`operation`, `result`) | `CosNaming` 操作回数（`ok` / `error`） |
| `corba.event.consumers` | UpDownCounter | 接続中 `PushConsumer` 数 |
| `corba.event.published` | Counter | `EventChannel` で配信されたイベント総数 |
| `corba.event.delivery.failures` | Counter | Push コンシューマへの IIOP 配信失敗回数 |

---

## OTel Collector 連携 & アラートルール

`deploy/observability/` 配下にそのまま使える設定テンプレートを同梱しています：

- **[deploy/observability/otel-collector-config.yaml](../deploy/observability/otel-collector-config.yaml)**: OTLP HTTP (`:4318`) / gRPC (`:4317`) を受信し、`:8889` で Prometheus メトリクスを公開する OTel Collector 設定。
- **[deploy/observability/corba-alert-rules.yaml](../deploy/observability/corba-alert-rules.yaml)**: Prometheus / Alertmanager / VictoriaMetrics / Grafana Mimir 互換のアラートルール：
  - `CorbaIIOPHighErrorRate`（5 分間エラー率 5% 超）
  - `CorbaIIOPHighP99Latency`（5 分間 P99 レイテンシ 500ms 超）
  - `CorbaIIOPOversizedOrMalformedMessages`（GIOP プロトコル・サイズ超過エラー急増）
  - `CorbaIIOPActiveConnectionsHigh`（同時 IIOP 接続数 500 超）
  - `CorbaEventDeliveryFailures`（CosEvent コンシューマ配信失敗検知）
  - `CorbaServiceDown`（サービスダウン検知）

### OTel Collector へ送信する起動例

```bash
./bin/naming-service \
  -port 2809 \
  -metrics-addr 127.0.0.1:9090 \
  -otlp-endpoint http://127.0.0.1:4318 \
  -otlp-insecure=true
```
