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
