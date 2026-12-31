#!/bin/sh
# kt-browser のアンインストーラー（macOS / Linux）
#
#   curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/uninstall.sh | sh
#
# KTB_INSTALL_DIR を指定してインストールした場合は、同じ値を指定する。
set -eu

CMD="kt-browser"
MARK_BEGIN="# >>> kt-browser >>>"
MARK_END="# <<< kt-browser <<<"

say() { printf '%s\n' "$*"; }

# install.sh の remove_block と同じ処理
remove_block() {
  awk -v b="$MARK_BEGIN" -v e="$MARK_END" '
    !inside && $0 == b { inside = 1; held = $0; next }
    inside && $0 == e { inside = 0; next }
    inside { held = held "\n" $0; next }
    { print }
    END { if (inside) print held }' "$1" >"$tmp/rc"
  cat "$tmp/rc" >"$1"
}

main() {
  bin="${KTB_INSTALL_DIR:-${HOME:?HOME が設定されていません}/.local/bin}/$CMD"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' HUP INT TERM

  if [ -f "$bin" ] || [ -L "$bin" ]; then
    rm -f "$bin"
    say "$bin を削除しました。"
  else
    say "$bin はありません。"
  fi

  # インストール後にシェルを変えていても残らないよう、書き込む可能性のあるファイルをすべて調べる
  fish="${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/kt-browser.fish"
  for rc in "${ZDOTDIR:-$HOME}/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile" \
    "$HOME/.bash_login" "$HOME/.profile" "$fish"; do
    if [ -f "$rc" ] && grep -qxF "$MARK_BEGIN" "$rc"; then
      remove_block "$rc"
      if grep -qxF "$MARK_BEGIN" "$rc"; then
        say "注意: $rc の kt-browser の設定は形が変わっているため、手で削除してください。"
      else
        say "$rc から PATH の設定を削除しました。"
      fi
    fi
  done
  # fish 用のファイルはインストーラーが作ったものなので、空になったら消す
  if [ -f "$fish" ] && [ ! -s "$fish" ]; then rm -f "$fish"; fi

  found=$(command -v "$CMD" 2>/dev/null || true)
  if [ -n "$found" ] && [ "$found" != "$bin" ]; then
    say "注意: 別の場所に $CMD が残っています: $found"
  fi
}

main
