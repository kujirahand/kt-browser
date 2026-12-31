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

japanese=""

# 文言は「日本語」「英語」の組で渡す
say() {
  if [ -n "$japanese" ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi
}
die() {
  say "エラー: $1" "Error: $2" >&2
  exit 1
}

# detect_language は本体（internal/i18n/detect.go）と同じ順に環境変数を調べ、日本語なら日本語、
# ほかの言語なら英語を選ぶ。本体が中国語や韓国語で表示するときも英語にする
detect_language() {
  locale='([A-Za-z]{2,3})([_-][A-Za-z0-9]+)*(\.[A-Za-z0-9_-]+)?(@[A-Za-z0-9_-]+)?'
  found=$({
    printf '%s\n' "${LANGUAGE:-}" | tr ':' '\n'
    printf '%s\n' "${LC_ALL:-}" "${LC_MESSAGES:-}" "${LANG:-}"
    # LC_ALL=C などがあれば、LC_CTYPE は効かない
    [ -n "${LC_ALL:-}" ] || printf '%s\n' "${LC_CTYPE:-}"
  } | LC_ALL=C sed -n -E "s/^[[:space:]]*${locale}[[:space:]]*\$/\\1/p" | tr '[:upper:]' '[:lower:]' |
    sed -n -E '/^(en|ja|zh|ko)$/p' | sed -n 1p)
  [ "$found" != ja ] || japanese=1
}

detect_target() {
  os=$(uname -s)
  arch=$(uname -m)
  case "$os" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    MINGW* | MSYS* | CYGWIN*) die "Windows では PowerShell 用の install.ps1 を使ってください" "On Windows, use install.ps1 in PowerShell" ;;
    *) die "対応していない OS です: $os" "Unsupported OS: $os" ;;
  esac
  case "$arch" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *)
      die "対応していない CPU です: ${arch}（Go があれば go install github.com/$REPO@latest で入れられます）" \
        "Unsupported CPU: $arch (if you have Go, you can run: go install github.com/$REPO@latest)"
      ;;
  esac
  # Rosetta で動くシェルは Apple シリコンでも x86_64 と答える
  if [ "$os/$arch" = darwin/amd64 ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
    arch=arm64
  fi
}

# resolve_version は、取得中に新しい版が公開されても配布ファイルと checksums.txt の版が
# 食い違わないよう、最初に1回だけタグを確定する
resolve_version() {
  [ -z "${KTB_DOWNLOAD_BASE:-}" ] || return 0
  command -v curl >/dev/null 2>&1 || die "curl が必要です" "curl is required"
  version="${KTB_VERSION:-}"
  if [ -z "$version" ]; then
    latest="https://github.com/$REPO/releases/latest"
    final=$(curl --proto '=https' --tlsv1.2 -fsSLI --retry 3 -o /dev/null -w '%{url_effective}' "$latest") ||
      die "最新のバージョンを確認できませんでした: $latest" "Could not determine the latest version: $latest"
    case "$final" in
      "https://github.com/$REPO/releases/tag/"*)
        version=${final#"https://github.com/$REPO/releases/tag/"}
        version=${version%%[/?#]*}
        ;;
    esac
    [ -n "$version" ] ||
      die "公開されているリリースが見つかりません: $latest" "No published release found: $latest"
  fi
}

# fetch 名前 保存先
fetch() {
  if [ -n "${KTB_DOWNLOAD_BASE:-}" ]; then
    cp "$KTB_DOWNLOAD_BASE/$1" "$2" || die "$1 がありません" "$1 not found"
    return
  fi
  url="https://github.com/$REPO/releases/download/$version/$1"
  curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$2" "$url" ||
    die "ダウンロードできませんでした: $url" "Download failed: $url"
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    die "SHA-256 を計算するコマンド（sha256sum か shasum）が必要です" "sha256sum or shasum is required"
  fi
}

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
    say "注意: $1 の書き込みに失敗しました。元の内容は $backup にあります。" \
      "Warning: could not write $1. Its original contents are in $backup."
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

add_to_path() {
  case ":$PATH:" in *":$dir:"*) return ;; esac
  if [ "${KTB_NO_MODIFY_PATH:-}" = 1 ]; then
    say "$dir を PATH に追加してください。" "Add $dir to your PATH."
    return
  fi
  # 設定ファイルには単一引用符で囲んで書くので、それを破る文字を含む場所は扱わない
  case "$dir" in
    *[\'\\]*)
      say "$dir を PATH に追加してください（特殊な文字を含むため自動では追加しません）。" \
        "Add $dir to your PATH (not added automatically because it contains special characters)."
      return
      ;;
  esac

  # 複数の設定ファイルから読まれても、PATH に重ねて追加しない
  line="case \":\$PATH:\" in *:'$dir':*) ;; *) export PATH='$dir':\"\$PATH\" ;; esac"
  case "$(basename "${SHELL:-sh}")" in
    zsh) write_rc "$(zsh_dir)/.zshrc" ;;
    bash)
      # 通常の端末は .bashrc を、ログインシェル（SSH や macOS の端末）は次のうち最初にあるものを読む。
      # .bash_profile を新しく作ると既存の .profile が読まれなくなるので、いまあるものに書く
      write_rc "$HOME/.bashrc"
      for login in "$HOME/.bash_profile" "$HOME/.bash_login" "$HOME/.profile"; do
        [ ! -e "$login" ] || break
      done
      write_rc "$login"
      ;;
    fish)
      line="set -gx PATH '$dir' \$PATH"
      write_rc "${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/kt-browser.fish"
      ;;
    *) write_rc "$HOME/.profile" ;;
  esac
}

# write_rc 設定ファイル: $line を目印で囲んで書く
write_rc() {
  mkdir -p "$(dirname "$1")"
  if [ -f "$1" ]; then
    result=0
    remove_block "$1" || result=$?
    # 終わりの目印がない古い設定に追記すると、アンインストールのときに
    # 新しい目印までの間にある利用者の設定も消えてしまう
    if [ "$result" = 2 ]; then
      say "注意: $1 の kt-browser の設定は形が変わっているため、変更しませんでした。" \
        "Warning: the kt-browser settings in $1 have been edited, so the file was left unchanged."
      say "  「${MARK_BEGIN}」の行を削除して、$dir を PATH に追加してください。" \
        "  Delete the line \"$MARK_BEGIN\" and add $dir to your PATH."
      return
    fi
    if [ "$result" = 3 ] || [ ! -w "$1" ]; then
      say "注意: $1 に書き込めません。$dir を PATH に追加してください。" \
        "Warning: cannot write to $1. Add $dir to your PATH."
      return
    fi
    # 最後の行に改行がないと、目印がその行につながってしまう
    if [ -n "$(tail -c 1 "$1")" ]; then echo >>"$1"; fi
  fi
  printf '%s\n%s\n%s\n' "$MARK_BEGIN" "$line" "$MARK_END" >>"$1"
  say "$1 に PATH の設定を追加しました。新しい端末を開くと有効になります。" \
    "Added the PATH setting to $1. It takes effect in new terminals."
}

# 途中までしか届かなかったスクリプトを実行しないよう、全体を関数にして最後に呼ぶ
main() {
  detect_language
  detect_target
  [ -n "${KTB_INSTALL_DIR:-}${HOME:-}" ] || die "HOME が設定されていません" "HOME is not set"
  dir="${KTB_INSTALL_DIR:-${HOME:-}/.local/bin}"
  case "$dir" in
    *:*) die "KTB_INSTALL_DIR に : は使えません" "KTB_INSTALL_DIR cannot contain a colon (:)" ;;
    /*) ;;
    *) die "KTB_INSTALL_DIR は絶対パスで指定してください" "KTB_INSTALL_DIR must be an absolute path" ;;
  esac
  dir="${dir%/}"
  # 空のままだと、PATH に空の項目（現在のディレクトリ）が入ってしまう
  [ -n "$dir" ] || die "KTB_INSTALL_DIR に / は使えません" "KTB_INSTALL_DIR cannot be /"

  # mv はディレクトリの中へ移動して成功してしまう
  [ ! -d "$dir/$CMD" ] ||
    die "$dir/$CMD というディレクトリがあるため、インストールできません" "Cannot install: $dir/$CMD is a directory"

  newdir=""
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"; [ -z "$newdir" ] || rm -rf "$newdir"' EXIT
  trap 'exit 1' HUP INT TERM

  resolve_version
  asset="${CMD}_${os}_${arch}.tar.gz"
  say "$asset を取得しています..." "Downloading $asset..."
  fetch "$asset" "$tmp/$asset"
  fetch checksums.txt "$tmp/checksums.txt"
  want=$(awk -v n="$asset" '$2 == n { print $1 }' "$tmp/checksums.txt")
  [ -n "$want" ] || die "checksums.txt に $asset がありません" "$asset is not listed in checksums.txt"
  [ "$(sha256_of "$tmp/$asset")" = "$want" ] ||
    die "チェックサムが一致しません。インストールを中止しました" "Checksum mismatch. Installation canceled"
  tar -xzf "$tmp/$asset" -C "$tmp" "$CMD"

  mkdir -p "$dir" || die "$dir を作れません" "Cannot create $dir"
  # 入れる場所で動作を確かめてから置き換える。失敗しても前の版が残る
  # 共有の場所でも、ほかの利用者のファイルと入れ替わらないよう専用のディレクトリを作る
  newdir=$(mktemp -d "$dir/.$CMD.XXXXXX") || die "$dir に書き込めません" "Cannot write to $dir"
  new="$newdir/$CMD"
  cp "$tmp/$CMD" "$new" || die "$dir に書き込めません" "Cannot write to $dir"
  chmod 755 "$new"
  if [ "$os" = darwin ]; then
    # チェックサムを確かめたこのファイルに限り、Gatekeeper の隔離属性を外す
    xattr -d com.apple.quarantine "$new" 2>/dev/null || true
  fi
  installed=$("$new" --version) || die "取得したバイナリを実行できません" "The downloaded binary does not run"
  mv -f "$new" "$dir/$CMD"

  say "$installed を $dir/$CMD にインストールしました。" "Installed $installed to $dir/$CMD."
  add_to_path
  found=$(command -v "$CMD" 2>/dev/null || true)
  if [ -n "$found" ] && [ "$found" != "$dir/$CMD" ]; then
    say "注意: 別の $CMD が先に見つかります: $found" \
      "Warning: another $CMD comes first in your PATH: $found"
  fi
}

main
