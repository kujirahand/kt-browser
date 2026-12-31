# KTB のビルド・テスト・起動

# バイナリ ktb をビルドする
build:
    go build -o ktb .

# 全テストを実行する
test:
    go test ./...

# 起動する（例: just run https://example.com）
run *args:
    go run . {{args}}

# 配布用のバイナリを dist/ に作る（例: just dist v0.1.0）
dist version *targets:
    scripts/build-release.sh {{version}} {{targets}}

# リリースする（例: just release v0.1.0）
release version:
    scripts/release.sh {{version}}
