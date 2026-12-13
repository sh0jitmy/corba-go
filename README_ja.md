# corba-go

[![Go Reference](https://pkg.go.dev/badge/github.com/sh0jitmy/corba-go.svg)](https://pkg.go.dev/badge/github.com/sh0jitmy/corba-go)
[![Tests](https://github.com/sh0jitmy/corba-go/actions/workflows/tests.yml/badge.svg)](https://github.com/sh0jitmy/corba-go/actions/workflows/tests.yml)
[![omniORB Interop](https://github.com/sh0jitmy/corba-go/actions/workflows/interop.yml/badge.svg)](https://github.com/sh0jitmy/corba-go/actions/workflows/interop.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/sh0jitmy/corba-go)](https://goreportcard.com/report/github.com/sh0jitmy/corba-go)

*他言語で読む: [English](README.md)*

Go 言語によるネイティブな CORBA ミドルウェア実装です。Pure Go で構築されたオブジェクト・リクエスト・ブローカー（ORB）、OMG IDL コンパイラ（`idlc`）、標準 CORBA サービス（`CosNaming`, `CosEvent`）、動的 REST-CORBA ゲートウェイ、OpenTelemetry オブザーバビリティ、および C++ **omniORB 4.3** との双方向相互運用テストを備えています。

## 主な機能

- **IDL コンパイラ (`idlc`)**: OMG IDL をフォーマット済みの Go インターフェース、クライアントスタブ、サーバスケルトンへコンパイルします。
  - 対応 IDL 構文: `struct`, `exception`, `typedef`, `sequence`, `enum`, `union`, 基本型（`short`, `unsigned short`, `long`, `unsigned long`, `long long`, `unsigned long long`, `float`, `double`, `octet`, `string`, `boolean`）, `Object`, `any`, `//`・`/* */` コメント。
  - 出力は 3 ファイルに分離: `*_types.go`（型定義）、`*_stub.go`（クライアントスタブ）、`*_skel.go`（サーバスケルトン）。
- **ORB コア**:
  - 厳密なバイトアライメントと境界チェックを備えた CDR（Common Data Representation）シリアライズ／デシリアライズ。
  - GIOP 1.2 / IIOP（8バイトボディ絶対アライメント、`LocateRequest`、`CloseConnection`、`_non_existent`、`SystemException` 応答、`iiop.Router`、最大メッセージサイズ制限、タイムアウト、Graceful Shutdown）。
  - `catior` / `omniORB` で検証済みの OMG CDR カプセル化準拠 IOR（Interoperable Object Reference）エンコード／デコード。
- **ネーミングサービス (`CosNaming`)**: `NameComponent.Kind` を区別したスレッドセーフな名前登録・解決、構造化ログ、OpenTelemetry メトリクスに対応。
- **イベントサービス (`CosEvent`)**: IOR 登録された `PushConsumer` へ IIOP 経由で `cdr.Any` イベントを実配信する Push モデルイベントチャネル。
- **REST-CORBA ゲートウェイ**: 実行時に IDL を解釈し、JSON の HTTP リクエストを動的に CORBA (IIOP) 通信へ変換する DII プロキシ。
- **OpenTelemetry オブザーバビリティ**: 分散トレース、Prometheus `/metrics`、OTLP HTTP エクスポート、`/healthz`・`/readyz`、オプションの `/debug/pprof/`（Go 1.27 `goroutineleak` 対応）、および OTel Collector / アラートルールテンプレートを同梱。詳細は [docs/observability_ja.md](docs/observability_ja.md) を参照してください。

## 動作要件

- **Go 1.27.5 以上**
- **Make**
- **Docker**（ローカルで C++ omniORB インオペテストを実行する場合のみ）

## ディレクトリ構成

```text
corba-go/
├── cmd/                          # 各種実行バイナリのメインコード
│   ├── idlc/                     # OMG IDL コンパイラ
│   ├── naming-service/           # ネーミングサービス
│   ├── event-service/            # イベントサービス
│   └── rest-gateway/             # 動的 REST-CORBA プロキシサーバ
├── internal/
│   └── servicehost/              # IIOP + OTel サービス共通起動・Graceful Shutdown 基盤
├── orb/                          # ORB プロトコルコア & オブザーバビリティ
│   ├── cdr/                      # CDR エンコーダ/デコーダ + Any 型
│   ├── giop/                     # GIOP 1.2 ヘッダ・リクエスト・リプライ・SystemException
│   ├── iiop/                     # IIOP クライアント/サーバ、Router、Observer フック
│   ├── iop/                      # IOR / IIOPProfile エンコード/デコード
│   └── telemetry/                # OpenTelemetry TracerProvider, MeterProvider, 管理 HTTP
├── idlc/                         # IDL コンパイラ内部（字句解析・構文解析・AST・コード生成）
├── services/                     # 標準 CORBA サービスの実装パッケージ
│   ├── naming/                   # CosNaming（IDL + サーバ実装 + 生成コード）
│   └── event/                    # CosEvent（IDL + サーバ実装 + 生成コード）
├── e2e/                          # Pure Go E2E テスト & omniORB Docker E2E ランナー
├── interop/
│   └── omniorb/                  # C++ omniORB 4.3 / omniNames 双方向インオペスイート
├── deploy/
│   └── observability/            # OTel Collector 設定 & Prometheus アラートルール
├── docs/                         # 英語・日本語詳細ドキュメント
└── examples/                     # 使用例
```

## クイックスタート (Makefile)

```bash
# IDL コンパイラ (idlc) および CORBA サービスのビルド
make build

# IDL ファイルから Go コードを生成
make generate

# 単体テスト・E2E テスト実行 (-race 付き)
make test
make e2e

# Fuzz スモークテスト実行 (CDR, GIOP, IOR, IDL パーサ)
make fuzz

# Docker 上で C++ omniORB & omniNames 双方向 E2E テストを実行
make interop

# ネーミングサービス (:2809) / イベントサービス (:2810) の起動
make run-naming
make run-event
```

## 手動での実行方法

### 1. IDL のコンパイル

`idlc` は各 IDL 定義からフォーマット済みの 3 ファイルを生成します：

```bash
go build -o bin/idlc ./cmd/idlc/
./bin/idlc -pkg mypkg -out ./gen MyService.idl
# 出力: gen/MyService_types.go, gen/MyService_stub.go, gen/MyService_skel.go
```

| フラグ | デフォルト | 説明 |
| :--- | :--- | :--- |
| `-pkg` | IDL モジュール名の小文字 | 生成コードの Go パッケージ名 |
| `-out` | `.` | 生成ファイルの出力先ディレクトリ（未作成なら自動作成） |

### 2. サービスの起動（OpenTelemetry 対応）

```bash
# ネーミングサービス (IIOP :2809, 管理/メトリクス 127.0.0.1:9090)
./bin/naming-service -port 2809 -metrics-addr 127.0.0.1:9090

# イベントサービス (IIOP :2810, 管理/メトリクス 127.0.0.1:9091)
./bin/event-service -port 2810 -metrics-addr 127.0.0.1:9091
```

両サービスとも `-host`, `-ior-host`, `-ior-file`, `-metrics-addr`, `-otlp-endpoint`（または環境変数 `OTEL_EXPORTER_OTLP_ENDPOINT`）, `-otlp-insecure`, `-enable-pprof` オプションに対応しています。詳細は [docs/observability_ja.md](docs/observability_ja.md) を参照してください。

### 3. IOR ユーティリティ

```go
import "github.com/sh0jitmy/corba-go/orb/iop"

// OMG CDR 準拠の IOR 作成
ior := iop.NewIOR("IDL:MyModule/MyInterface:1.0", "localhost", 2809, []byte("MyObject"))
iorStr := ior.StringifyIOR()

// IOR 文字列の解析
parsed, _ := iop.ParseIOR(iorStr)
profile, _ := iop.ParseIIOPProfile(parsed.Profiles[0].ProfileData)
fmt.Printf("Host: %s, Port: %d, ObjectKey: %s\n", profile.Host, profile.Port, string(profile.ObjectKey))
```

### 4. REST-CORBA ゲートウェイ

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

## サンプルコード

### ネーミングサービステスト

```bash
# ターミナル1: ネーミングサービスを起動
./bin/naming-service

# ターミナル2: サーバを起動してネーミングサービスに登録
cd examples/naming_test
go run server_main.go test_types.go test_stub.go test_skel.go

# ターミナル3: 名前を解決してオペレーションを呼び出し
cd examples/naming_test/client
go run client_main.go test_types.go test_stub.go test_skel.go
```

### イベントサービステスト

```bash
# ターミナル1: イベントサービスを起動
./bin/event-service

# ターミナル2: コンシューマを登録
cd examples/event_test/consumer
go run consumer_main.go

# ターミナル3: サプライヤからイベントを Push
cd examples/event_test/supplier
go run supplier_main.go
```

## ドキュメント

- **オブザーバビリティ & アラートガイド**: [docs/observability_ja.md](docs/observability_ja.md) ([English](docs/observability.md))
- **コントリビューションガイド**: [CONTRIBUTING_ja.md](CONTRIBUTING_ja.md) ([English](CONTRIBUTING.md))
- **技術解説記事**: [TECH_ARTICLE_ja.md](TECH_ARTICLE_ja.md) ([English](TECH_ARTICLE.md))

## ライセンス

このプロジェクトは [Apache 2.0 License](LICENSE) で公開されています。
