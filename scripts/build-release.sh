#!/usr/bin/env bash
# 配布用のバイナリを dist/ に作る。
#   scripts/build-release.sh v0.1.0                 全 OS 分
#   scripts/build-release.sh v0.1.0 linux/amd64     一部だけ
set -euo pipefail
cd "$(dirname "$0")/.."

version="${1:?使い方: scripts/build-release.sh バージョン [OS/CPU ...]}"
shift
if [ $# -eq 0 ]; then
  set -- darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64
fi

rm -rf dist
mkdir dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# バイナリに含まれるライブラリの多くは、配布物に著作権表示を付けることを条件にしている。
# 依存は OS ごとに違うので、対象ごとに集める
licenses() {
  echo "kt-browser に含まれるソフトウェアのライセンス"
  printf '\n==== Go ====\n\n'
  cat "$(go env GOROOT)/LICENSE"
  go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' . |
    sort -u | while IFS='|' read -r path ver dir; do
      printf '\n==== %s %s ====\n\n' "$path" "$ver"
      # LICENSE がなければ cat が失敗し、表示を欠いたまま配布せずに止まる
      cat "$dir"/LICENSE*
      for notice in "$dir"/NOTICE*; do
        [ ! -f "$notice" ] || cat "$notice"
      done
    done
}

for target in "$@"; do
  os=${target%/*}
  arch=${target#*/}
  name="kt-browser_${os}_${arch}"
  bin=kt-browser
  [ "$os" != windows ] || bin=kt-browser.exe
  out="$work/$name"
  mkdir "$out"
  echo "ビルド: $target"
  export GOOS="$os" GOARCH="$arch" CGO_ENABLED=0
  go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out/$bin" .
  licenses >"$out/THIRD_PARTY_LICENSES.txt"
  cp LICENSE README.md README-ja.md "$out/"
  if [ "$os" != windows ]; then
    # COPYFILE_DISABLE は、macOS の tar が拡張属性を ._ ファイルとして混ぜないようにする指定。
    # インストーラーは kt-browser だけを名前で取り出すので、名前の先頭に ./ を付けない
    (cd "$out" && COPYFILE_DISABLE=1 tar -czf "$work/$name.tar.gz" -- *)
    mv "$work/$name.tar.gz" dist/
  elif command -v zip >/dev/null 2>&1; then
    (cd "$out" && zip -q "$work/$name.zip" -- *)
    mv "$work/$name.zip" dist/
  else
    # Windows の Git Bash には zip がない（CI のランナーには 7z がある）
    (cd "$out" && 7z a -tzip "../$name.zip" . >/dev/null)
    mv "$work/$name.zip" dist/
  fi
done

cd dist
if command -v sha256sum >/dev/null 2>&1; then
  # Windows の sha256sum はバイナリの印として名前に * を付けるので取り除く
  sha256sum kt-browser_* | sed 's/ \*/  /' >checksums.txt
else
  shasum -a 256 kt-browser_* >checksums.txt
fi
cat checksums.txt
