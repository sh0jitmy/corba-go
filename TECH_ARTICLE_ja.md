# GoでCORBAを実装してみた

---

## 🎯 きっかけ

- **プロトコル開発が大好き** 
私自身がプロトコル開発が大好きで、特に低レイヤーのプロトコルの開発、実装をしてきたいと思っていました。
しかし、現職では開発の機会がすくないため、個人としてプロトコル開発を行いたいと考えています。
- **レガシーなものを新しい技術でリメイクしたい** 
レガシーなものがまだまだ多くの産業基盤に根付いて、簡単にリプレイスできない状況がまだまだあります。
レガシー技術を使わざるを得ない場合の開発体験を少しでもよくしたいと考えています。
---

## 💡 コンセプト
今回は、Go言語で CORBA を実装するプロジェクトを作ってみました。

| 項目 | 内容 |
|------|------|
| **対象** | Go での実装経験があり、かつ他言語実装が少ない **CORBA** |
| **脆弱性対策** | 定期的なアップデートとテストで、過去実装に埋もれがちな脆弱性を排除 |
| **マルチプラットフォーム** | Pure Go で書かれたので、Windows / macOS / Linux すべてでビルド・実行可能 |

---

## 🚀 内容 – インストールから実行までの流れ

以下は `README_ja.md` に記載された **クイックスタート** と **手動実行手順** を、初心者向けにステップ別に整理したものです。

### 1️⃣ 必要環境

- **Go 1.26+**（`go version` で確認）
- **Make**（macOS ならデフォルトでインストール済み）
- 任意で **Git**（リポジトリのクローンに使用）

### 2️⃣ リポジトリの取得

```bash
# SSH キーが設定されている場合
git clone git@github.com:sh0jitmy/corba-go.git
# または HTTPS
# git clone https://github.com/sh0jitmy/corba-go.git
cd corba-go
```

### 3️⃣ ビルド（Makefile が提供）

```bash
# IDL コンパイラと全サービスのビルド
make build
```

- `make build` は `cmd/idlc/main.go`、`cmd/naming-service/main.go`、`cmd/event-service/main.go` をそれぞれ **`bin/`** ディレクトリにビルドします。
- ビルドが成功すれば `bin/idlc`、`bin/naming-service`、`bin/event-service` が生成されます。

### 4️⃣ IDL のコンパイル（手動実行例）

```bash
# IDL コンパイラのビルド（上記 make で済むが、手動でも可）
go build -o bin/idlc cmd/idlc/main.go

# 任意の IDL ファイルから Go コード生成
./bin/idlc -pkg mypkg path/to/example.idl
```

- 生成されたコードは **`pkg/mypkg`** 配下に Go のインタフェース、クライアントスタブ、サーバスケルトンが出力されます。
- 生成コードはそのまま `go build` できるので、既存プロジェクトにインポート可能です。

### 5️⃣ サービスの起動

#### Naming Service（名前解決）
```bash
# デフォルトポート :2809 で起動
go run cmd/naming-service/main.go
```

#### Event Service（イベントブロードキャスト）
```bash
# デフォルトポート :2810 で起動
go run cmd/event-service/main.go
```

> **Tip**: `make run-naming` / `make run-event` でも同様に起動できます。

### 6️⃣ 実装例の実行

```bash
# 例: 生成されたクライアントスタブを使って ORB にリクエスト
go run ./examples/hello_client/main.go
```

- これで **IDL → Go コード → 実行** までのフルサイクルが確認できます。

---

## 📌 結び

corba-go は、**Go 言語のシンプルさとパフォーマンス** を活かしつつ、**レガシー CORBA** の互換性と **継続的なセキュリティ対策** を両立させたプロジェクトです。

