#!/bin/sh
# install.sh と scripts/uninstall.sh を、dist/ の配布ファイルと一時的な HOME で試す。通信はしない。
# 先に scripts/build-release.sh を実行しておく。
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export KTB_DOWNLOAD_BASE="$root/dist"
unset KTB_INSTALL_DIR KTB_VERSION KTB_NO_MODIFY_PATH ZDOTDIR XDG_CONFIG_HOME
unset LANGUAGE LC_ALL LC_MESSAGES LC_CTYPE
export LANG=ja_JP.UTF-8

fail() {
  echo "失敗: $*" >&2
  exit 1
}

for shell in zsh bash fish sh; do
  export HOME="$work/home $shell" SHELL="/bin/$shell"
  bin="$HOME/.local/bin/kt-browser"
  mkdir -p "$HOME/dotfiles"
  # 最後に改行のない設定ファイルと、シンボリックリンクの設定ファイル
  printf 'export A=1' >"$HOME/dotfiles/rc"
  for rc in .zshrc .bashrc .bash_profile .profile; do ln -s dotfiles/rc "$HOME/$rc"; done

  sh "$root/install.sh"
  "$bin" --version | grep -q '^kt-browser ' || fail "$shell: --version"
  sh "$root/install.sh" # 2回実行しても設定は1つだけ
  marks=$(cat "$HOME/dotfiles/rc" "$HOME/.config/fish/conf.d/kt-browser.fish" 2>/dev/null | grep -c '>>> kt-browser >>>')
  [ "$marks" = 1 ] || fail "$shell: PATH の設定が $marks 個ある"
  [ -L "$HOME/.zshrc" ] || fail "$shell: シンボリックリンクが壊れた"
  if [ "$shell" != fish ]; then
    # shellcheck disable=SC1091 # 実行時に作る設定ファイル
    found=$(. "$HOME/dotfiles/rc" && command -v kt-browser)
    [ "$found" = "$bin" ] || fail "$shell: PATH から見つからない"
  fi

  sh "$root/scripts/uninstall.sh"
  [ ! -e "$bin" ] || fail "$shell: バイナリが残っている"
  [ ! -e "$HOME/.config/fish/conf.d/kt-browser.fish" ] || fail "$shell: fish の設定が残っている"
  [ "$(cat "$HOME/dotfiles/rc")" = "export A=1" ] || fail "$shell: 設定ファイルが元に戻っていない"
done

# 実際に bash を起動して、ログインシェルでも通常の端末でも見つかることを確かめる
if command -v bash >/dev/null 2>&1; then
  for login in .bash_profile .bash_login .profile; do
    export HOME="$work/bash$login" SHELL=/bin/bash
    mkdir -p "$HOME"
    echo 'export A=1' >"$HOME/$login"
    sh "$root/install.sh"
    for flag in -lc -ic; do
      found=$(bash $flag 'command -v kt-browser' 2>/dev/null) || true
      [ "$found" = "$HOME/.local/bin/kt-browser" ] || fail "bash $flag ($login): PATH から見つからない"
    done
    sh "$root/scripts/uninstall.sh"
    [ "$(cat "$HOME/$login")" = "export A=1" ] || fail "$login: 元に戻っていない"
  done
fi

# 2か所に入れたとき、片方を消してももう片方の設定は残る
export HOME="$work/two" SHELL=/bin/sh
mkdir -p "$HOME"
sh "$root/install.sh"
KTB_INSTALL_DIR="$HOME/other" sh "$root/install.sh"
KTB_INSTALL_DIR="$HOME/other" sh "$root/scripts/uninstall.sh"
grep -q "'$HOME/.local/bin'" "$HOME/.profile" || fail "別の場所の設定を消した"
if grep -q "$HOME/other" "$HOME/.profile"; then fail "設定が残っている"; fi

# .zshenv の中だけで設定した ZDOTDIR に従う
if command -v zsh >/dev/null 2>&1; then
  export HOME="$work/zdotdir" SHELL=/bin/zsh
  mkdir -p "$HOME/z"
  echo "ZDOTDIR='$HOME/z'" >"$HOME/.zshenv"
  sh "$root/install.sh"
  found=$(zsh -ic 'command -v kt-browser' </dev/null 2>/dev/null) || true
  [ "$found" = "$HOME/.local/bin/kt-browser" ] || fail "ZDOTDIR: PATH から見つからない"
  sh "$root/scripts/uninstall.sh"
  [ ! -s "$HOME/z/.zshrc" ] || fail "ZDOTDIR: 設定が残っている"
fi

# 相対パスは、入れるときも消すときも拒否する
export HOME="$work/relative"
mkdir -p "$HOME/tools"
echo mine >"$HOME/tools/kt-browser"
for name in install.sh scripts/uninstall.sh; do
  if (cd "$HOME" && KTB_INSTALL_DIR=tools sh "$root/$name"); then fail "$name: 相対パスを受け付けた"; fi
done
[ "$(cat "$HOME/tools/kt-browser")" = mine ] || fail "別のファイルを消した"

if KTB_INSTALL_DIR=/ sh "$root/install.sh"; then fail "/ を受け付けた"; fi

# 書き込めない設定ファイルを、変更したことにしない（root は書き込めるので試せない）
if [ "$(id -u)" != 0 ]; then
  export HOME="$work/readonly" SHELL=/bin/sh
  mkdir -p "$HOME"
  sh "$root/install.sh"
  chmod 400 "$HOME/.profile"
  # grep -q は途中で読むのをやめ、書き込めなくなったスクリプトが後片付けの前に止まることがある
  sh "$root/install.sh" | grep '書き込めません' >/dev/null || fail "書き込めないことを知らせない"
  sh "$root/scripts/uninstall.sh" | grep '設定が残っています' >/dev/null || fail "書き込めないことを知らせない"
fi
[ -z "$(find "$work" -name '.kt-browser.*' -o -name '*-backup.*')" ] || fail "一時ファイルが残っている"

# 言語の判定。どの環境でも、入れてから消すまでの文言が1つの言語にそろうこと
language() { # 期待する言語 環境変数...
  want=$1
  shift
  export HOME="$work/lang" SHELL=/bin/sh
  mkdir -p "$HOME"
  # PATH を絞るのは、利用者が入れている kt-browser への注意を出さないため。パスの日本語は翻訳漏れではないので除く
  mkdir -p "$work/emptycurl"
  printf '#!/bin/sh\nexit 1\n' >"$work/emptycurl/curl"
  chmod 755 "$work/emptycurl/curl"
  out=$({
    for name in install scripts/uninstall scripts/uninstall; do env -u LANG PATH=/usr/bin:/bin "$@" sh "$root/$name.sh"; done
    for name in install scripts/uninstall; do env -u LANG "$@" KTB_INSTALL_DIR=tools sh "$root/$name.sh" 2>&1 || true; done
    env -u LANG -u KTB_DOWNLOAD_BASE PATH="$work/emptycurl:/usr/bin:/bin" "$@" sh "$root/install.sh" 2>&1 || true
  } | sed "s|$work||g")
  if [ "$want" = ja ]; then
    if printf '%s\n' "$out" | LC_ALL=C grep -qv '[^ -~]'; then fail "日本語になっていない（$*）: $out"; fi
  elif printf '%s\n' "$out" | LC_ALL=C grep -q '[^ -~]'; then
    fail "英語になっていない（$*）: $out"
  fi
}
language en LANG=
language en LANG=C.UTF-8
language en LANG=en_US.UTF-8 LC_CTYPE=ja_JP.UTF-8
language en LANG=ja_JP.UTF-8 LC_ALL=en_US.UTF-8
language en LANG=zh_CN.UTF-8
language en LANG=jam_JM.UTF-8
language en LC_ALL=C LC_CTYPE=ja_JP.UTF-8
language ja LANG=ja_JP.UTF-8
language ja LANG=ja
language ja LANGUAGE=fr:ja:en LANG=en_US.UTF-8
language en LANGUAGE=ko:ja:en LANG=ja_JP.UTF-8
language ja LANGUAGE=' ja_JP.UTF-8' LANG=en_US.UTF-8
language en LANGUAGE=ja- LANG=en_US.UTF-8
language ja LC_CTYPE=ja_JP.UTF-8

# 同じ名前のディレクトリがあれば中止する
export HOME="$work/dir"
mkdir -p "$HOME/.local/bin/kt-browser"
if sh "$root/install.sh"; then fail "ディレクトリの中に入れた"; fi

# 改ざんされた配布ファイルは入れず、前の版を残す
export HOME="$work/tampered"
mkdir -p "$HOME/.local/bin" "$work/bad"
echo old >"$HOME/.local/bin/kt-browser"
cp dist/* "$work/bad/"
for f in "$work"/bad/*.tar.gz; do echo x >>"$f"; done
if KTB_DOWNLOAD_BASE="$work/bad" sh "$root/install.sh"; then fail "改ざんを検出できない"; fi
[ "$(cat "$HOME/.local/bin/kt-browser")" = old ] || fail "前の版が残っていない"

# 終わりの目印がない設定ファイルでは、入れ直してから消しても、後ろの行を消さない
export SHELL=/bin/zsh
printf '# >>> kt-browser >>>\nexport B=2\n' >"$HOME/.zshrc"
sh "$root/install.sh"
sh "$root/scripts/uninstall.sh"
grep -q 'B=2' "$HOME/.zshrc" || fail "利用者の設定を消した"

# 取得中に新しい版が公開されても、最初に確定したタグで配布ファイルと checksums.txt の両方を取る
mkdir -p "$work/v1" "$work/v2" "$work/curlbin"
cp dist/* "$work/v1/"
cp dist/* "$work/v2/"
for f in "$work"/v2/*.tar.gz; do echo x >>"$f"; done
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$work/v2" && sha256sum kt-browser_* | sed 's/ \*/  /' >checksums.txt)
else
  (cd "$work/v2" && shasum -a 256 kt-browser_* >checksums.txt)
fi
cat >"$work/curlbin/curl" <<'EOF'
#!/bin/sh
out="" write="" url=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    -w) write=$2; shift 2 ;;
    -*) shift ;;
    *) url=$1; shift ;;
  esac
done
case "$url" in
  */releases/latest)
    # 1回目の確認では v0.1.0 を返し、その直後に v0.2.0 が公開された状態を再現する
    tag=v0.1.0
    [ ! -f "$FAKE_STATE" ] || tag=v0.2.0
    : >"$FAKE_STATE"
    [ "$write" != '%{url_effective}' ] || printf 'https://github.com/kujirahand/kt-browser/releases/tag/%s' "$tag"
    ;;
  */releases/download/v0.1.0/*) cp "$FAKE_V1/${url##*/}" "$out" ;;
  */releases/download/v0.2.0/*) cp "$FAKE_V2/${url##*/}" "$out" ;;
  *) exit 1 ;;
esac
EOF
chmod 755 "$work/curlbin/curl"
export HOME="$work/race"
mkdir -p "$HOME"
env -u KTB_DOWNLOAD_BASE PATH="$work/curlbin:$PATH" \
  FAKE_STATE="$work/published" FAKE_V1="$work/v1" FAKE_V2="$work/v2" \
  sh "$root/install.sh" || fail "公開中の競合でインストールに失敗した"
"$HOME/.local/bin/kt-browser" --version | grep -q '^kt-browser ' || fail "競合時の --version"
if env -u KTB_DOWNLOAD_BASE KTB_VERSION=v0.9.9 PATH="$work/curlbin:$PATH" \
  FAKE_STATE="$work/published" FAKE_V1="$work/v1" FAKE_V2="$work/v2" \
  sh "$root/install.sh" 2>/dev/null; then
  fail "存在しないバージョンを受け付けた"
fi

# 存在しない場所へのリダイレクト（未公開）は拒否する
cat >"$work/curlbin/curl" <<'EOF'
#!/bin/sh
printf 'https://github.com/kujirahand/kt-browser/releases'
EOF
if env -u KTB_DOWNLOAD_BASE PATH="$work/curlbin:$PATH" sh "$root/install.sh" 2>/dev/null; then
  fail "タグのない URL を受け付けた"
fi

echo "インストーラーのテスト: OK"
