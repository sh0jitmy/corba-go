# CONTRIBUTING - corba-go

*他言語で読む: [English](CONTRIBUTING.md)*

このリポジトリへのコントリビューションを歓迎します！
以下のガイドラインに沿っていただくことで、コードベースの一貫性と品質を保ち、スムーズにレビューを行うことができます。

---

## 開発環境

- **Go**: 1.27.5 以上（`go version` で確認）
- **Make**: ビルド・テスト・Lint・コード生成に利用します
- **Git**: コミット時は DCO 署名（`git commit -s`）を付与してください
- **Docker** *（任意）*: ローカルで C++ omniORB インオペテスト（`make interop`）を実行する場合に必要です

---

## ビルド手順

```bash
# リポジトリのクローン
git clone https://github.com/sh0jitmy/corba-go.git
cd corba-go

# 開発ツール群のインストール（golangci-lint v2, govulncheck, actionlint 等）
make tools

# 全体のビルド（bin/ 配下へ idlc, naming-service, event-service を出力）
make build
```

- `.idl` ファイルを変更した場合は `make generate` で Go コードを再生成してください。
- 必要に応じて `make clean` で生成物を削除できます。

---

## テスト・Fuzzing・静的解析

```bash
# 全単体テスト & E2E テストの実行（-race 付き）
make test

# NamingService / EventService 接続性 E2E テスト
make e2e

# Fuzz スモークテスト（CDR, GIOP, IOR, IDL パーサ）
make fuzz

# 静的解析（0 issues 必須）
make lint

# 脆弱性チェック
make vulncheck

# C++ omniORB & omniNames 双方向 E2E テスト（Docker 必要）
make interop
```

- PR 作成前に、すべてのパッケージで `go test -race ./...` および `golangci-lint run ./...`（**0 issues**）が通過することを確認してください。
- `govulncheck ./...` で検出された脆弱性は必ず解消してください。

---

## コントリビューションの流れ

1. 既存の Issue を確認するか、新しく **Issue** を作成して実装内容やバグ詳細を共有してください。
2. `main` から作業用トピックブランチを作成します：
   ```bash
   git checkout -b feat/your-feature
   ```
3. 変更と合わせて単体テスト・E2E テストを実装してください。
4. Conventional Commits 形式＋DCO 署名付きでコミットします：
   ```bash
   git commit -s -m "feat: add your awesome feature"
   ```
5. ブランチを Push し、`main` 向けに **Pull Request** を作成します。
6. GitHub Actions（`Tests` および `omniORB Interop`）がすべて通過することを確認してください。

---

## コーディングスタイル

- **フォーマット**: `gofmt -s -w .` を必ず通過させてください。
- **命名規則**: Go の慣例に従い、エクスポートするシンボルには godoc コメントを付与してください。
- **エラーハンドリング**: `fmt.Errorf("msg: %w", err)` でラップして上位へ伝搬させてください。
- **並行処理と安全性**: `-race` でデータレースが出ないこと、メッセージサイズ上限や Graceful Shutdown でリソースリークが起きないことを担保してください。
- **オブザーバビリティ**: 構造化ログには `log/slog` を使用し、OpenTelemetry メトリクスのラベルは低カーディナリティを維持してください。

---

## バグ報告

- 重複を避けるため、まず既存の Issue を検索してください。
- OS、Go バージョン、再現手順、期待結果、実際の結果（可能であれば最小の IDL / Go コード）を明記してください。

---

## ドキュメントの更新

- CLI フラグ・挙動・設計を変更した場合は、英語版・日本語版双方のドキュメント（`README.md` / `README_ja.md`、`docs/*.md` / `docs/*_ja.md`）を同期更新してください。

---

## ライセンス

このプロジェクトは **Apache 2.0 License** の下で提供されています。コントリビューションも同じライセンスで公開されます。
