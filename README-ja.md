# kt-browser (KTB)

[English](README.md)

KTB は Go で書かれた、端末で動く小さなテキストブラウザです。
ページを取得して HTML を折り返したテキストとして表示し、リンクには番号を付けます。
キーボードとマウスで操作できます。URL に見えない入力は DuckDuckGo Lite で検索します。

現在は **段階1**（ページの閲覧とリンクの移動）です。対応する端末では[画像](#画像)も表示します。
フォーム・Cookie・i18n は未実装です（[段階計画](#段階計画) を参照）。

## インストール

macOS / Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | sh
```

Windows（PowerShell）:

```powershell
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.ps1 | iex
```

[最新のリリース](https://github.com/kujirahand/kt-browser/releases/latest)から OS と CPU（amd64 / arm64）に合う
バイナリを取得し、`kt-browser` という名前のコマンドとして入れます。管理者権限は使いません。
もう一度実行すると最新版に更新します。

```sh
kt-browser https://example.com
```

- 入れる場所は、macOS / Linux では `~/.local/bin`、Windows では `%LOCALAPPDATA%\Programs\kt-browser` です。
- その場所が PATH になければ追加します。macOS / Linux では `.zshrc` などのシェルの設定ファイルに、
  Windows ではユーザーの環境変数に書き込みます。
- 古い Windows PowerShell 5.1 で `irm` が接続エラーになるときは、先に次を実行してください（アンインストールも同じ）。
  `[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12`
- 取得したファイルは、SHA-256 のチェックサムが一致したときだけ入れます。
- バイナリには開発元の署名がありません。ダウンロードしたファイルの起動を OS が止めないよう、インストーラーは
  `kt-browser` のファイルに限って、macOS の隔離属性と Windows の「インターネットから取得」の印を外します。
  OS 全体のセキュリティ設定は変えません。

環境変数で動作を変えられます。

| 環境変数 | 内容 |
| --- | --- |
| `KTB_VERSION` | 入れるバージョン（例: `v0.1.0`） |
| `KTB_INSTALL_DIR` | 入れる場所（絶対パス） |
| `KTB_NO_MODIFY_PATH` | `1` にすると PATH を変更しない |

例: `curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | KTB_VERSION=v0.1.0 sh`

### アンインストール

macOS / Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/uninstall.sh | sh
```

Windows（PowerShell）:

```powershell
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/uninstall.ps1 | iex
```

コマンドと、インストーラーが追加した PATH の設定を削除します。`KTB_INSTALL_DIR` を指定して入れた場合は、
アンインストールのときも同じ値を指定してください。

## ビルドと起動

Go 1.27.5 以降が必要です（標準ライブラリのセキュリティ修正済みツールチェーンでビルドするため、go.mod で下限を固定しています）。

```sh
go mod tidy          # 初回のみ（go.sum を埋めるため）
go build -o ktb .
./ktb https://example.com
```

[just](https://github.com/casey/just) を使う場合:

```sh
just build                      # go build -o ktb .
just test                       # go test ./...
just run https://example.com    # go run . https://example.com
```

使い方（インストーラーで入れた場合のコマンド名は `kt-browser`）:

```text
ktb [オプション] [URL または検索語句]

  -no-images, --no-images   画像を OFF にして起動する（取得もしない）
  -version, --version       バージョンを表示する
  -h, --help                ヘルプを表示する
```

URL を省略すると URL 入力モードで起動します。端末が必要で、端末がない環境では
エラーメッセージを表示して終了コード 1 で終了します。

## 画面

```text
タイトル | https://example.com/            <- 上部バー
...本文。リンクは [01]リンク のように表示... <- 本文
[●] 再読込  [←] 戻る  [→] 進む  [i] URL/検索語句入力  [:] コマンド  [q] 終了 [本文のみ] 状態
```

下部バーのボタンと本文中のリンクはマウスでクリックできます。下部バーの
`[本文のみ]` / `[ページ全体]` をクリックすると表示モードを切り替えます。

## キー操作

| キー | 動作 |
| --- | --- |
| `Ctrl+Q`、`q` | 終了 |
| `Ctrl+L`、`i` | URL / 検索語句の入力 |
| `Ctrl+P`、`←` | 戻る |
| `Ctrl+N`、`→` | 進む |
| `Ctrl+R` | 再読込 |
| `Ctrl+T` | 本文のみ / ページ全体の切り替え |
| `Ctrl+G`、`Ctrl+I` | 画像の ON / OFF の切り替え |
| `Esc` | 入力を取り消して本文に戻る |
| `k` / `j`、`↑` / `↓` | 1行スクロール |
| `h` / `l`、`PageUp` / `PageDown` | 1画面スクロール |
| `Home` / `End` | ページの先頭 / 末尾 |
| 数字2桁（例: `0` `7`） | リンク `[07]` へ移動（1桁目の後に数字以外のキーで取り消し） |
| `:` または `：` | コマンドモード |
| マウスホイール | スクロール |

URL / コマンド入力中は、`Enter` で確定、`Esc` で取り消し、`←` `→` `Home` `End`
（`Ctrl+A` / `Ctrl+E`）でカーソル移動、`Backspace` / `Delete` で削除、`Ctrl+U` で
行を消去します。

## 認証情報の送信確認

入力に `ユーザー名:パスワード@ホスト` のような認証情報が含まれていないかを、検索サービスや接続先に送る前に調べます。

- 空白のない `lookup user:secret@example.com` のように明らかなものは、エラーにして送りません。
- `bob: my secret @example.com` や `std::vector @ cppreference` のように、見分けられないものは
  「認証情報を含む可能性があります。…へ送信しますか？ (y/N)」と確認します。
  `y` で送信し、それ以外のキーでは送信しません（`Ctrl+Q` は終了）。
- 一度認めた URL は、終了するまで再読込や「戻る」「進む」で聞き直しません。リダイレクト先には適用しません。

`https://user:password@host/` の形で入力した認証情報は、そのサイトへの Basic 認証に使います。
ページ内のリンクは確認の対象外で、認証情報らしいものは開けません。

## コマンド

`:` に続けてコマンドを入力し `Enter` を押します。先頭の `:` は省略できます。

| コマンド | 動作 |
| --- | --- |
| `:back` | 戻る |
| `:forward` | 進む |
| `:reload` | 再読込 |
| `:toggle` | 本文のみ / ページ全体の切り替え |
| `:open URL`、`:o URL` | URL を開く（または検索する） |
| `:番号`（例: `:12`、`:123`） | その番号のリンクへ移動 |
| `:q`、`:quit` | 終了 |

## 画像

画像の表示に対応した端末では、`[画像: 説明]` の下に画像を表示します。対応しているかどうかは
起動時に自動で判定し、次のどちらかの方式を使います。

- kitty の画像プロトコルの Unicode プレースホルダー（kitty、Ghostty）
- Sixel（Sixel に対応していると応答する端末）

対応していない端末では文字だけを表示し、画像は取得しません。

- PNG、JPEG、GIF（最初の1コマだけ）、WebP に対応しています。
- 画像は1ページにつき50枚まで、裏で取得します。5MB または2500万画素を超える画像と、
  縦か横が32ピクセル未満の画像は表示しません。
- 画面の幅（最大200桁）と高さ20行に収まるよう縮小します。表の中の画像は、表の下に表示します。
- ページを開くと、画像が置かれているサイトにも接続します。`Ctrl+G` か `--no-images` で OFF にできます。
  OFF の間は、下部バーに `[画像OFF]` と表示します。
- 画像の URL に含まれる認証情報は送りません。認証情報らしいものを含む URL の画像は取得しません。
- tmux の中では、tmux が Sixel に対応している場合だけ表示します。tmux を動かしている端末も
  Sixel に対応している必要があります。

## 段階計画

| 段階 | 内容 | 状態 |
| --- | --- | --- |
| 1 | ページの取得と表示、リンク、履歴、コマンド | **実装済み** |
| 2 | フォーム | 未実装 |
| 3 | Cookie | 未実装 |
| 4 | 画像 | **実装済み** |
| 4 | 本文抽出の高度化、表の整形 | 未実装 |
| 5 | i18n | 未実装 |

## 制限

- 対応する URL は `http` と `https` のみです。
- 対応する形式は HTML（`text/html`、`application/xhtml+xml`）とプレーンテキスト
  （`text/plain`）のみです。それ以外の Content-Type はエラーになります。
- ページ本文（gzip等の展開後・文字コード変換前、および変換後）が 5MB を超えるとエラーになります。
- 本文は `Content-Type` の `charset`（なければ BOM や HTML 内の `<meta charset>`）に従って
  UTF-8 に変換します（Shift_JIS・EUC-JP などに対応）。
- JavaScript は実行しません。`<meta http-equiv="refresh">` は最大5回まで追従します
  （`<template>` 内のものは無視します）。
- ページ内アンカー（`#...`）への移動はまだ対応していません。
- `<pre>` の長い行は折り返しません。横スクロールには未対応のため、画面の右端で切れます。
- ページの取得（リダイレクト・meta refresh の追従を含む）は全体で15秒でタイムアウトします。取得後の描画はこの時間に含みませんが、固定のサイズ上限で制限されます。
  読み込み中はキー操作を受け付けません。
- 非常に大きなページは 100,000 行で打ち切ります。リンク番号は先頭の 10,000 件まで振ります。
- 要素の入れ子が 512 段を超える HTML は、テキストだけの簡易表示になります。リンクと画像は使えず、
  深すぎる部分の内容は表示しません。

## ライセンス

[MIT](LICENSE)
