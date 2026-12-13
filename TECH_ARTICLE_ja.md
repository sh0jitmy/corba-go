# Go で CORBA を実装してみた

*他言語で読む: [English](TECH_ARTICLE.md)*

---

## きっかけ

- **プロトコル開発が大好き**
  私自身がプロトコル開発が大好きで、特に低レイヤーのプロトコルの設計・実装を行っていきたいと思っていました。実務ではなかなか機会が少ないため、個人プロジェクトとして低レイヤープロトコルをゼロから実装することにしました。
- **レガシーなものを新しい技術でリメイクしたい**
  CORBA をはじめとするレガシー技術は今も多くの産業基盤に根付いており、簡単にはリプレイスできません。そうした環境での開発体験・運用監視・セキュリティを少しでも改善したいと考えています。

---

## コンセプト

Go 言語（Pure Go）でネイティブな CORBA ミドルウェアを構築しています。

| 項目 | 内容 |
| :--- | :--- |
| **対象** | モダンな Go 実装が少ない **CORBA (GIOP 1.2 / IIOP / CDR / IOR)** |
| **相互運用性** | C++ **omniORB 4.3**（`omniidl`, `catior`, `omniNames`）との双方向インオペテストを CI で継続検証 |
| **脆弱性対策 & 品質** | Go 1.27.5+ への追従、`govulncheck`、Fuzz テスト、`golangci-lint v2` による品質担保 |
| **オブザーバビリティ** | **OpenTelemetry** によるトレース・メトリクス・`log/slog` 構造化ログ・アラートルール標準対応 |
| **マルチプラットフォーム** | Pure Go 実装のため CGO 不要で Linux / macOS / Windows すべてでビルド・実行可能 |

---

## インストールから実行までの流れ

### 1. 必要環境

- **Go 1.27.5+**（`go version` で確認）
- **Make**
- **Git**

### 2. リポジトリの取得

```bash
git clone https://github.com/sh0jitmy/corba-go.git
cd corba-go
```

### 3. ビルド

```bash
make build
```

`bin/idlc`、`bin/naming-service`、`bin/event-service` が生成されます。

### 4. IDL のコンパイル

```bash
./bin/idlc -pkg mypkg -out ./gen path/to/example.idl
```

`idlc` は OMG IDL をパースし、`gofmt` 済みの 3 ファイルを生成します：
- `example_types.go`（型定義・CDR `Encode`/`Decode`・インターフェース）
- `example_stub.go`（IIOP クライアントスタブ）
- `example_skel.go`（IIOP サーバスケルトン）

### 5. サービスの起動

#### Naming Service（名前解決）
```bash
# デフォルトポート :2809（OTel /metrics・/healthz は 127.0.0.1:9090）で起動
./bin/naming-service
```

#### Event Service（Push モデルイベント配信）
```bash
# デフォルトポート :2810（OTel /metrics・/healthz は 127.0.0.1:9091）で起動
./bin/event-service
```

> **Tip**: `make run-naming` / `make run-event` でも起動できます。

### 6. E2E テストの実行

```bash
# Pure Go E2E テスト（NamingService・EventService 実 Push 配信・両サービス連携）
make e2e

# C++ omniORB 4.3 & omniNames との双方向 E2E テスト（Docker 必要）
make interop
```

---

## 結び

`corba-go` は、**Go 言語のシンプルさ・パフォーマンス・モダンなオブザーバビリティ**を活かしつつ、**レガシー CORBA との実運用レベルの相互運用性と継続的なセキュリティ対策**を両立させることを目指しています。
