#!/bin/sh
# kt-browser のインストーラー（macOS / Linux）
#
#   curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | sh
#
# 環境変数:
#   KTB_VERSION         入れるバージョン（例: v0.1.0）。省略すると最新版
#   KTB_INSTALL_DIR     入れる場所。省略すると ~/.local/bin
#   KTB_NO_MODIFY_PATH  1 にするとシェルの設定ファイルを変更しない
#   KTB_DOWNLOAD_BASE   配布ファイルを置いたローカルのディレクトリ（動作確認用）
set -eu

REPO="kujirahand/kt-browser"
CMD="kt-browser"
MARK_BEGIN="# >>> kt-browser >>>"
MARK_END="# <<< kt-browser <<<"

say() { printf '%s\n' "$*"; }
die() {
  printf 'エラー: %s\n' "$*" >&2
  exit 1
}

detect_target() {
  os=$(uname -s)
  arch=$(uname -m)
  case "$os" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    MINGW* | MSYS* | CYGWIN*) die "Windows では PowerShell 用の install.ps1 を使ってください" ;;
    *) die "対応していない OS です: $os" ;;
  esac
  case "$arch" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "対応していない CPU です: $arch（Go があれば go install github.com/$REPO@latest で入れられます）" ;;
  esac
  # Rosetta で動くシェルは Apple シリコンでも x86_64 と答える
  if [ "$os/$arch" = darwin/amd64 ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
    arch=arm64
  fi
}

# fetch 名前 保存先
fetch() {
  if [ -n "${KTB_DOWNLOAD_BASE:-}" ]; then
    cp "$KTB_DOWNLOAD_BASE/$1" "$2" || die "$1 がありません"
    return
  fi
  command -v curl >/dev/null 2>&1 || die "curl が必要です"
  if [ -n "${KTB_VERSION:-}" ]; then
    url="https://github.com/$REPO/releases/download/$KTB_VERSION/$1"
  else
    url="https://github.com/$REPO/releases/latest/download/$1"
  fi
  curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$2" "$url" || die "ダウンロードできませんでした: $url"
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    die "SHA-256 を計算するコマンド（sha256sum か shasum）が必要です"
  fi
}

# 目印で囲んだ部分だけを消す。終わりの目印がなければ、利用者の設定を巻き込まないよう何も消さない。
# mv ではなく cat で書き戻すのは、dotfiles へのシンボリックリンクと権限を保つため。
remove_block() {
  awk -v b="$MARK_BEGIN" -v e="$MARK_END" '
    !inside && $0 == b { inside = 1; held = $0; next }
    inside && $0 == e { inside = 0; next }
    inside { held = held "\n" $0; next }
    { print }
    END { if (inside) print held }' "$1" >"$tmp/rc"
  cat "$tmp/rc" >"$1"
}

add_to_path() {
  case ":$PATH:" in *":$dir:"*) return ;; esac
  if [ "${KTB_NO_MODIFY_PATH:-}" = 1 ]; then
    say "$dir を PATH に追加してください。"
    return
  fi
  # 設定ファイルには単一引用符で囲んで書くので、それを破る文字を含む場所は扱わない
  case "$dir" in
    *[\'\\]*)
      say "$dir を PATH に追加してください（特殊な文字を含むため自動では追加しません）。"
      return
      ;;
  esac

  line="export PATH='$dir':\"\$PATH\""
  case "$(basename "${SHELL:-sh}")" in
    zsh) rc="${ZDOTDIR:-$HOME}/.zshrc" ;;
    bash)
      rc="$HOME/.bashrc"
      if [ "$os" = darwin ]; then
        # macOS の端末はログインシェルを開く。.bash_profile を新しく作ると
        # 既存の .profile が読まれなくなるので、いまあるものに書く
        for rc in "$HOME/.bash_profile" "$HOME/.bash_login" "$HOME/.profile"; do
          [ ! -e "$rc" ] || break
        done
      fi
      ;;
    fish)
      rc="${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/kt-browser.fish"
      line="set -gx PATH '$dir' \$PATH"
      ;;
    *) rc="$HOME/.profile" ;;
  esac

  mkdir -p "$(dirname "$rc")"
  if [ -f "$rc" ]; then
    remove_block "$rc"
    # 最後の行に改行がないと、目印がその行につながってしまう
    if [ -n "$(tail -c 1 "$rc")" ]; then echo >>"$rc"; fi
  fi
  printf '%s\n%s\n%s\n' "$MARK_BEGIN" "$line" "$MARK_END" >>"$rc"
  say "$rc に PATH の設定を追加しました。新しい端末を開くと有効になります。"
}

# 途中までしか届かなかったスクリプトを実行しないよう、全体を関数にして最後に呼ぶ
main() {
  detect_target
  dir="${KTB_INSTALL_DIR:-${HOME:?HOME が設定されていません}/.local/bin}"
  case "$dir" in
    *:*) die "KTB_INSTALL_DIR に : は使えません" ;;
    /*) ;;
    *) die "KTB_INSTALL_DIR は絶対パスで指定してください" ;;
  esac

  new=""
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"; [ -z "$new" ] || rm -f "$new"' EXIT
  trap 'exit 1' HUP INT TERM

  asset="${CMD}_${os}_${arch}.tar.gz"
  say "$asset を取得しています..."
  fetch "$asset" "$tmp/$asset"
  fetch checksums.txt "$tmp/checksums.txt"
  want=$(awk -v n="$asset" '$2 == n { print $1 }' "$tmp/checksums.txt")
  [ -n "$want" ] || die "checksums.txt に $asset がありません"
  [ "$(sha256_of "$tmp/$asset")" = "$want" ] || die "チェックサムが一致しません。インストールを中止しました"
  tar -xzf "$tmp/$asset" -C "$tmp" "$CMD"

  mkdir -p "$dir" || die "$dir を作れません"
  # 入れる場所で動作を確かめてから置き換える。失敗しても前の版が残る
  new="$dir/.$CMD.$$"
  cp "$tmp/$CMD" "$new" || die "$dir に書き込めません"
  chmod 755 "$new"
  if [ "$os" = darwin ]; then
    # チェックサムを確かめたこのファイルに限り、Gatekeeper の隔離属性を外す
    xattr -d com.apple.quarantine "$new" 2>/dev/null || true
  fi
  installed=$("$new" --version) || die "取得したバイナリを実行できません"
  mv -f "$new" "$dir/$CMD"
  new=""

  say "$installed を $dir/$CMD にインストールしました。"
  add_to_path
  found=$(command -v "$CMD" 2>/dev/null || true)
  if [ -n "$found" ] && [ "$found" != "$dir/$CMD" ]; then
    say "注意: 別の $CMD が先に見つかります: $found"
  fi
}

main
