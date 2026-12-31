#!/usr/bin/env bash
# リリースする。タグを push すると、GitHub Actions（release.yml）がビルドして公開する。
#   scripts/release.sh v0.1.0
set -euo pipefail
cd "$(dirname "$0")/.."

die() {
  echo "エラー: $*" >&2
  exit 1
}

version="${1:-}"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] ||
  die "バージョンを v0.1.0 の形で指定してください（試験版は v0.1.0-rc1）"

[ "$(git branch --show-current)" = main ] || die "main ブランチで実行してください"
[ -z "$(git status --porcelain)" ] || die "コミットしていない変更があります"
git fetch --quiet --tags origin main
commit=$(git rev-parse HEAD)
[ "$commit" = "$(git rev-parse FETCH_HEAD)" ] || die "origin/main と一致していません"
[ -z "$(git tag --list "$version")" ] || die "タグ $version はすでにあります"

echo "確認しています（gofmt・vet・test・race・全 OS のビルド）..."
logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
[ -z "$(gofmt -l .)" ] || die "gofmt が必要なファイルがあります"
go vet ./... >"$logs/vet" 2>&1 & vet=$!
go test ./... -count=1 >"$logs/test" 2>&1 & test=$!
go test -race ./... -count=1 >"$logs/race" 2>&1 & race=$!
scripts/build-release.sh "$version" >"$logs/build" 2>&1 & build=$!
failed=""
wait $vet || failed="$failed vet"
wait $test || failed="$failed test"
wait $race || failed="$failed race"
wait $build || failed="$failed build"
for name in $failed; do
  echo "---- $name" >&2
  cat "$logs/$name" >&2
done
[ -z "$failed" ] || die "確認に失敗しました:$failed"

# 確認の間に別の作業で変わっていたら、確かめた内容と公開する内容が食い違う
[ "$(git rev-parse HEAD)" = "$commit" ] && [ -z "$(git status --porcelain)" ] ||
  die "確認している間に作業ツリーが変わりました。やり直してください"

git log --oneline -1 "$commit"
read -r -p "このコミットを $version として公開しますか？ (y/N) " answer
[ "$answer" = y ] || die "中止しました"
git tag -a "$version" -m "$version" "$commit"
# push に失敗したらタグを残さず、やり直せるようにする
if ! git push origin "refs/tags/$version"; then
  git tag -d "$version"
  die "タグを push できませんでした"
fi
echo "公開処理の状況: https://github.com/kujirahand/kt-browser/actions/workflows/release.yml"
