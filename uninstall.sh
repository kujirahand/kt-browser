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

# 次の2つは install.sh と同じ処理

# remove_block 設定ファイル: 目印で囲んだ部分のうち、$dir のものだけを消す（別の場所にも入れていることがある）。
# 戻り値は、消したら 0、該当がなければ 1、目印の対応が崩れていれば 2、書き込めなければ 3。
# 崩れているときは、利用者の設定を巻き込まないよう何も変えない。
# mv ではなく cat で書き戻すのは、dotfiles へのシンボリックリンクと権限を保つため。
remove_block() {
  result=0
  KTB_DIR="'$dir'" awk -v b="$MARK_BEGIN" -v e="$MARK_END" '
    $0 == b { if (inside) exit; inside = 1; held = $0; next }
    inside && $0 == e {
      inside = 0
      if (index(held, ENVIRON["KTB_DIR"])) removed = 1
      else print held "\n" $0
      next
    }
    inside { held = held "\n" $0; next }
    { print }
    END { exit inside ? 2 : (removed ? 0 : 1) }' "$1" >"$tmp/rc" || result=$?
  [ "$result" = 0 ] || return "$result"
  # 書き戻す途中で止まっても設定を失わないよう、終わるまで控えを隣に置く。
  # 前回の控えが残っていれば唯一の無事な内容かもしれないので、毎回別の名前にする
  backup=$(mktemp "$1.kt-browser-backup.XXXXXX") || return 3
  cp -p "$1" "$backup" || return 3
  if cat "$tmp/rc" >"$1"; then
    rm -f "$backup"
    return 0
  fi
  if cmp -s "$1" "$backup"; then
    rm -f "$backup"
  else
    say "注意: $1 の書き込みに失敗しました。元の内容は $backup にあります。"
  fi
  return 3
}

# .zshenv の中で export せずに設定した ZDOTDIR は sh から見えないので、zsh 自身に聞く
zsh_dir() {
  # shellcheck disable=SC2016 # zsh に展開させる
  d=$(zsh -c 'print -r -- "${ZDOTDIR:-$HOME}"' </dev/null 2>/dev/null | tail -n 1) || true
  case "$d" in
    /*) printf '%s\n' "$d" ;;
    *) printf '%s\n' "${ZDOTDIR:-$HOME}" ;;
  esac
}

main() {
  dir="${KTB_INSTALL_DIR:-${HOME:?HOME が設定されていません}/.local/bin}"
  case "$dir" in
    /*) ;;
    *)
      say "エラー: KTB_INSTALL_DIR は絶対パスで指定してください" >&2
      exit 1
      ;;
  esac
  dir="${dir%/}"
  bin="$dir/$CMD"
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
  last=""
  for rc in "$(zsh_dir)/.zshrc" "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile" \
    "$HOME/.bash_login" "$HOME/.profile" "$fish"; do
    # ZDOTDIR がなければ .zshrc は同じものが2回続く
    if [ ! -f "$rc" ] || [ "$rc" = "$last" ]; then continue; fi
    last="$rc"
    result=0
    remove_block "$rc" || result=$?
    case "$result" in
      0) say "$rc から PATH の設定を削除しました。" ;;
      3) say "注意: $rc に書き込めないため、kt-browser の設定が残っています。" ;;
      2) say "注意: $rc の kt-browser の設定は形が変わっているため、手で削除してください。" ;;
    esac
  done
  # fish 用のファイルはインストーラーが作ったものなので、空になったら消す
  if [ -f "$fish" ] && [ ! -s "$fish" ]; then rm -f "$fish"; fi

  found=$(command -v "$CMD" 2>/dev/null || true)
  if [ -n "$found" ] && [ "$found" != "$bin" ]; then
    say "注意: 別の場所に $CMD が残っています: $found"
  fi
}

main
