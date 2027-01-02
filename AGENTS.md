# AGENTS.md

このリポジトリで作業するコーディングエージェント向けの説明です。
利用者向けの使い方・キー操作・制限は `README-ja.md`（英語版は `README.md`）にあります。

## 概要

KTB（kt-browser）は、Go 製の端末用テキストブラウザです。Python 版
（<https://github.com/kujirahand/tui-browser-python>）を段階的に Go で作り直しています。

段階1（取得・表示・リンク移動・履歴・検索・コマンド）、段階2（フォーム）、段階3（Cookie）、段階4（画像・本文抽出・表の整形）、
段階5（多言語表示）は、すべて実装済みです。
全体計画は Issue #1 にあります。

## コマンド

Go 1.27.5 以降が必要です（下限は `go.mod` で固定）。

```sh
go build -o ktb .                 # ビルド（just build）
go run . https://example.com      # 起動（just run URL）。端末が必要
go test ./...                     # 全テスト（just test）
go test ./internal/core -run TestReview53   # 一部だけ実行
```

PR と main への push では、CI（`.github/workflows/ci.yml`）が次の4つと `govulncheck ./...` を
実行し、macOS・Linux・Windows でインストーラーも試します。コミット前に、次をすべて手元でも実行してください。

```sh
gofmt -l .                        # 出力がないこと
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
```

依存を変えたときは `govulncheck ./...` も実行します。画面や入力を変えたときは、
端末で起動・リンク移動・終了を確かめます。

## 構成

| パス | 役割 |
| --- | --- |
| `main.go` | 引数の解析と起動。終了コードは正常 0、実行時エラー 1、引数の誤り 2 |
| `internal/i18n/` | 画面の文言の翻訳（`messages.go`）と、表示する言語の判定（`detect.go`） |
| `internal/core/` | UI にも通信にも依存しない処理 |
| `internal/core/url.go` | 入力から URL・検索 URL への変換、URL の検証、認証情報の検出 |
| `internal/core/search.go` | 設定した検索先（`[search]`）の選択と、語句を入れた URL の作成 |
| `internal/core/input.go` | 利用者の入力を「通す・確認する・拒否する」に分ける `ResolveInput` |
| `internal/core/render.go` | HTML から `Page`（行とリンク）への変換、折り返し、各種上限 |
| `internal/core/content.go` | 「本文のみ」で表示する範囲の選択 |
| `internal/core/table.go` | 表の整形（列をそろえる、`列名: 値`、配置用の表の判定） |
| `internal/core/fallback.go` | HTML パーサーが失敗したとき（入れ子が512段超など）の、トークナイザーによる簡易描画 |
| `internal/core/css.go` | `<style>` と `style` 属性からの、背景画像の読み取り（簡易的な CSS の解析） |
| `internal/core/stylesheet.go` | 取得すべき CSS（`<link>`）の一覧と、`display: none` で隠れた背景画像の判定 |
| `internal/core/media.go` | CSS の `@media` の条件の判定 |
| `internal/core/ruby.go` | ルビを「漢字(かんじ)」の形にする処理（通常・簡易描画と Markdown） |
| `internal/core/form.go` | フォームの読み取り、欄の表示、送信内容の組み立て |
| `internal/core/command.go` | `:open` などのコマンドの解析 |
| `internal/core/bookmark.go` | 設定ファイル（TOML）の `[bookmark]` の読み取りと書き換え |
| `internal/core/find.go` | ページ内検索。折り返した行をつなげて探す |
| `internal/core/heading.go` | 表示した行から、見出しの一覧を作る |
| `internal/core/selection.go` | 選択範囲の文字の取り出し |
| `internal/core/anchor.go` | ページ内リンク（`#...`）の移動先の行 |
| `internal/core/history.go` | 戻る・進むの履歴 |
| `internal/core/visits.go` | 閲覧履歴（`:history`）の読み書きの形式・検索と、記録してよい URL の判定 |
| `internal/core/json.go` | JSON の字下げ |
| `internal/core/feed.go` | RSS・Atom の読み取り |
| `internal/core/refresh.go` | meta refresh の `content` の解析 |
| `internal/core/width.go` | 文字の表示幅 |
| `internal/app/app.go` | tcell による画面・キー・マウス処理、パスワードの伏字 |
| `internal/app/bookmarks.go` | ブックマークの追加・削除・一覧と保存 |
| `internal/app/visits.go` | 閲覧履歴の記録・保存・一覧。戻る・進むの履歴（`core/history.go`）とは別のもの |
| `internal/app/watch.go` | ページの自動更新（`:watch`）。タイマーはイベントループを起こすだけで、更新は `checkWatch` が行う |
| `internal/app/loading.go` | 読み込みの待機と中止、その間に届いた操作の扱い、タイトルバーのアニメーション |
| `internal/app/styles.go` | ページの CSS の取得。画像を表示するときだけ、描画の前に行う |
| `internal/app/commands.go` | コマンドの表（一覧・補完・`:help` で共有）と、`:` の入力中の一覧と `Tab` での補完 |
| `internal/app/theme.go` | 配色のプリセットと、設定ファイルの色の重ね方（色の値の読み取りと `:theme` は `color.go`） |
| `internal/app/find.go` | ページ内検索の候補の移動と強調 |
| `internal/app/selection.go` | キーとマウスでの選択 |
| `internal/app/browser.go` | OS の既定のブラウザで開く（`browser_*.go` は OS ごとの起動の設定） |
| `internal/app/linkinfo.go` | 開く前のリンクの URL の表示（ポインターを置いたときと `:url`） |
| `internal/app/clipboard.go` | クリップボードへのコピー（OS のコマンドと OSC 52） |
| `internal/app/paste.go` | 貼り付けの受け取りと、入力欄への挿入 |
| `internal/app/feed.go` | JSON・フィードの種類の判定と、フィードから記事一覧の HTML への変換 |
| `internal/app/savepage.go` | 表示中のページのファイルへの保存（`:save-md`・`:save-text`） |
| `internal/app/dump.go` | 端末を開かずに、ページのテキストとリンクの一覧を書き出す `--dump` |
| `internal/app/start.go` | URL を指定せずに起動したときの画面（`docs/FrontPage*.md`）の部品と、埋め込んだ README の表示 |
| `internal/app/frontpage.go` | 設定ファイルの `FrontPage` の読み取りと、起動直後のページの選択 |
| `internal/core/tomarkdown.go` | HTML から Markdown への変換（`:save-md`）。表示と同じ範囲・リンクの検査を使う |
| `internal/core/markdown.go` | README と起動画面の Markdown から HTML への変換。`{{$searchbox}}` などの変数の置き換え |
| `internal/app/fetch.go` | HTTP 取得、文字コード変換、リダイレクトと meta refresh の追従、送信関門、画像の取得 |
| `internal/app/httpconfig.go` | 設定ファイルの `[http]`（プロキシ・タイムアウト・Accept-Language・User-Agent）の反映 |
| `internal/app/history.go` | 入力欄の `↑` `↓` で呼び出す履歴。認証情報を含みうる入力は覚えない |
| `internal/app/toc.go` | 前後の見出しへの移動と、目次（`:toc`） |
| `internal/app/anchor.go` | ページ内リンクの移動 |
| `internal/app/form.go` | フォームの欄の操作と送信 |
| `internal/app/upload.go` | 送信するファイルの選択と、`multipart/form-data` の本文の組み立て |
| `internal/app/editor.go` | textarea の編集画面（折り返し、カーソル移動、切り取り、元に戻す） |
| `internal/app/editor_vim.go` | 編集画面の Vim 風の操作（モード、演算子と移動、`:` の命令）と、nano 風との切り替え |
| `internal/app/source.go` | ソース（HTML と、整形前の JSON・XML）の表示（`:source`）。編集画面を読み取り専用で使う |
| `internal/app/cookies.go` | Cookie の受け取り・送信・保存（`lock_*.go` は保存ファイルのロック） |
| `internal/app/cache.go` | ページと画像の HTTP キャッシュ（メモリ・ディスク・条件付きリクエスト） |
| `internal/app/image.go` | 画像の復号・縮小・復号済みキャッシュと、裏での並行取得 |
| `internal/app/termimage.go` | 端末の画像対応の判定、kitty 方式と Sixel の出力 |
| `internal/app/probe_*.go` | 端末への問い合わせ（OS ごと） |
| `internal/app/imageview.go` | 画像の番号（`:image-show`）と、選んだ画像の拡大・保存 |
| `internal/app/pageimages.go` | 画像の配置、本文の行と画面の行の変換、画像の描画と消去 |
| `install.sh` `scripts/uninstall.sh` | macOS / Linux 用のインストーラーとアンインストーラー（POSIX sh） |
| `install.ps1` `scripts/uninstall.ps1` | Windows 用（PowerShell 5.1 と 7 の両方で動かす） |
| `scripts/build-release.sh` | 全 OS の配布ファイルと `checksums.txt` を `dist/` に作る |
| `scripts/release.sh` | リリース前の確認とタグの push |
| `internal/testenv/` | テストの実行環境の判定（`-race` かどうか）。テストからだけ使う |
| `tests/main_test.go` | ビルドしたバイナリを起動して、引数・終了コード・出力を確かめるテスト |
| `tests/test-installer.*` | `dist/` を使ったインストーラーのテスト |

依存の向きは `main` → `app` → `core` です。`i18n` はどこからも使えますが、`i18n` から他のパッケージは使いません。
`core` から `app`・tcell・`net/http` を使わないでください。

ページを開く流れ:

1. `core.ResolveInput`（内部で `NormalizeInput` を使う）が入力を URL か検索 URL（既定は DuckDuckGo Lite）に変換する。
   認証情報か曖昧なら `App.visit` が確認し、`y` のときだけ先へ進む
2. `Fetcher.Fetch` が取得し、UTF-8 に変換した `Result` を返す
3. `renderResult` が `Page` を作る。HTML は `core.RenderPage`、プレーンテキストは `app.textPage` を使う。JSON とフィードは
   ここで整形する（`Result.Body` とキャッシュは元のまま）。解析できなければ、元の文字を `textPage` で表示する
4. `App.draw` が描画する

`App` は `Result` を保持し、画面幅や表示モードが変わると再取得せずに描き直します。
取得は別の goroutine で動き、UI は `App.await` で終わるのを待ちます。待つ間に受け付けるのは、中止（`Esc`）・終了（`Ctrl+Q`）・
画面の大きさの変更だけです。ほかの操作は `App.queued` にため、読み込みの後に実行します（POST の間のものは捨てます）。
`fetchFunc` は中止した後も動き続けることがあるので、`App` の状態を読み書きしないでください。送信の承認も、取得を始める前に確かめます。

## 守ること

### 認証情報を漏らさない

`user:password@host` とその変形（パーセントエンコード、全角の `：` `＠`、空白や `/` を含む
パスワードなど）を、検索サービスや閲覧先に送らず、画面にも出さないための仕組みが3か所あります。

- **入力ガード:** `NormalizeInput` と `containsDecodedCredentials`（`url.go`）。
  ページ内の相対リンクも `render.go` の `resolve` で検査する
- **送信関門:** `requestTrackingTransport.RoundTrip`（`fetch.go`）。
  リダイレクト先を含むすべてのリクエストのパスとクエリを検査する
- **伏字:** `displayURL`、`redactURLPasswords`、`redactAuthorities`（`app.go`）。
  URL やエラーを画面に出すときは必ず通す

例外として、`https://user:password@host/` のように URL の正規の位置に明示的に入力された
認証情報は、そのサイトへの Basic 認証として使います。リダイレクト先には引き継ぎません。

判定はヒューリスティクスで、条件を1つ変えると別の入力が壊れやすい部分です。変更するときは:

- 遮断すべき例と通すべき例の**両方**を回帰テストに加える。`Help:Contents` のような通常の URL や、
  時刻・ポート番号・メールアドレスを含む検索語を拒否しないことも確かめる
- 入力ガードと送信関門の判定が食い違わないようにする
- 入力の長さに対して線形時間を保つ。コロンや `@` ごとに文字列全体を走査し直さない

URL のパス・クエリ・フラグメントの検査は、入力ガード・相対リンク・送信関門とも `core.CheckURLCredentials` を使います。

#### 曖昧な入力の確認（Issue #2）

形だけでは見分けられない入力は、`ResolveInput` が `Confirm` を立て、画面で `(y/N)` を確認します。

- **拒否:** 1語だけで `user:secret@host` の形になるもの、`/user:sec?ret@host` のように認証文脈の語で始まるもの
- **確認:** 空白を含むもの、URL の部品をまたぐもの、`bob::secret @intranet`（`std::vector @ cppreference` と同じ形）
- **そのまま通す:** 上のどちらでもないもの。レビューの回帰テストで通すと決めた例は、確認も出さない

守ること:

- 利用者の入力は `NormalizeInput` ではなく `ResolveInput`（検索になりうる入力は、検索先の設定を使う `App.search.resolve`）に渡す。`NormalizeInput` は `::` などの曖昧な形を黙って通す
- 確認の既定は「送信しない」。確認の文言に入力の内容を出さない。確認を表示できない画面では送信しない
- 承認は、利用者の操作（入力・再読込・戻る・進む）による、その URL への最初の要求だけに効かせる
  （`Fetcher.FetchApproved`）。リンクから開くときや、リダイレクト・meta refresh の先には、同じ URL でも引き継がない
- リダイレクト先に `Referer` を渡さない。フラグメントや承認した URL が別のサイトに漏れるため
- ページ内のリンク `/bob:sec?r=et@host` は、確認せずに開ける。`/wiki/Special:Search?search=alice@example.com` と
  同じ形で見分けられず、リンクの文字列は利用者の秘密ではなくページが用意したものなので、仕様とする

#### フォームの送信

- 送信内容は `core.BuildFormRequest` で作る。パスワード欄のあるフォームを GET や、https のページから http へ送らない判定もここにある。
  http のページから http へ送るときは、暗号化されないことを確認する（`Insecure`）
- 利用者が欄に入れた文字は、アドレス欄と同じ基準（`SuspiciousText`）で確認する。ページが用意した値とパスワード欄は対象にしない
- 欄の値や `:fill` の値を、状態欄やエラーに出さない。GET で送信した後の URL は、通常の URL と同じく伏字を通して表示する
- POST を利用者の意図より多く送らない。送信中に溜まった操作は `discardInput` で捨て、再読込は GET にする。
  307 と 308 は、同じオリジンの中だけ HTTP の仕様どおり送り直す
- 送信するファイルは、利用者がファイルの欄で選んだものだけにする（`FieldValue.File`）。ページの `value` や、ほかの欄の文字を場所として使わない。
  フォルダーの場所は、サーバーにもエラーにも出さない
- 欄は `FieldRef`（文書全体での位置）で指す。画面の番号は表示の範囲で変わるので、値の保存には使わない

#### Cookie

- Cookie は送信関門（`requestTrackingTransport.RoundTrip`）で、要求ごとに付けて受け取る。`http.Client` の `Jar` は使わない。
  要求の種類（別サイトからの POST、画像）で扱いを変えるため。条件は `cookieRule.allow` にまとめる
- 値はログイン情報なので、画面・エラーに出さない
- `NewFetcher` の Jar はメモリ上だけで、保存ファイルを使うのは `Run` だけ（`--dump` も使わない）。テストから利用者の Cookie を読み書きしない
- 保存ファイルは Python 版の ktb と共用する。期限のない Cookie の期限は、`0` ではなく空にする（Python 版は `0` を期限切れとみなす）

#### キャッシュ

- ディスクに書くのは、公開の応答だけ。Cookie・認証を使った応答、`private` の応答、`FetchApproved` で取得した URL は、メモリにだけ置く。
  Cookie の値は、索引にもそのまま使わない（`cookieScopeKey` でハッシュにする）
- キャッシュから返すときも `checkFetchURL` を通す。送信の承認がない URL を、キャッシュにあるからといって表示しない
- リダイレクトや meta refresh で別の URL に移った応答は保存しない。期限や ETag が元の URL のものではないため
- 保存できない応答を受け取ったら、同じ URL の古い応答を消す（`httpCache.store`）
- POST の後は、メモリに読み込んでいないディスク上のものも含めて、送信先のページのキャッシュを消す
- `Accept-Language` が違う応答は使わない（`cacheEntry.Lang`）
- `NewFetcher` と `newApp` はディスクを使わない。保存先を使うのは `Run` だけ。テストから利用者のキャッシュを読み書きしない

### 信頼できない HTML に備える

- 本文サイズ・行数・セル数・リンク数・URL 長・処理量には上限がある（`render.go` 冒頭の定数と
  `fetch.go` の `Default*`）。新しい処理も上限の内側に収める
- 深い入れ子でスタックを使い切らないよう、木の走査は反復で行うか `maxDepth` で制限する
- `maxDepth`（512段）を超えた部分は表示しない。`<div>` などの閉じ忘れが512個以上たまり、以降の本文が
  消える場合も同じ。速度を優先して決めた仕様なので、不具合として直さない（Issue #11）
- 番号ラベルが画面に出ないリンクは登録しない。見えないリンクを番号で開けないようにするため
- ページ由来の制御文字を端末に出さない。文字は `rowWriter` を通して描く。画像の位置を示す `U+10EEEE` も置き換える
- ページの CSS は、背景画像を隠すかどうかの判定だけに使う。`display: none` で文字やリンクを隠さない。JavaScript で開く部分の本文が
  読めなくなるため。取得は画像と同じ `Fetcher.fetchPart` を使い、送信関門を通す
- 画像は、寸法を読んで画素数の上限を確かめてから復号する。取得は `Fetcher.FetchImage` を使い、
  送信関門を通す。ページへの送信の承認（`FetchApproved`）は画像に引き継がない

### 本文の選択と表

- `<main>` がないとき、`<article>` だけには絞り込まない（Python 版と違う）。記事一覧など、外にも本文があるページが多いため
- 表は列幅を決めるまでセルをためるので、ためる量を `maxTableCells` で抑える。超えた行からは1行ずつ出力する
- 同じ文字を2か所に出すとき（`列名: 値` の列名、縦に結合したセル）は `plainRuns` を通す。リンク番号が2か所に出ると、
  番号が画面に出たかどうかの判定が崩れる
- 簡易描画は表の列をそろえない。通常の描画と比べるテストでは `RenderOptions.plainTables` を使う

### 画像と画面の行

画像は本文の行の間に挟んで表示するので、`App.scroll` や画面の位置から本文の行を求めるときは
`rowAt` と `rowOfLine` を使います。`page.Lines` の添字として直接使わないでください。
本文のページ送りには、前の画面の行を残す `pageStep` を使います。

画像の番号（`Line.Images`）は、リンクや欄の番号と同じく、コピー・検索・本文の文字数に含めません。番号を付けた描画は表示中の
ページだけのもので、`pageSnap` には残しません。

ページと画像の取得は別の goroutine で動きます。`App` の状態と端末への出力は、UI のイベントループからだけ扱います。

### 表示幅

桁の計算には `core.RuneWidth` か `core.DisplayWidth` を使います。`len` や文字数で代用すると、
全角文字や結合文字でリンクのクリック位置がずれます。

### 配色

描画には `App.theme` のスタイルを使います。`tcell.StyleDefault` や `styleText` などを直接使うと、テーマの背景が抜けます。
プリセットを変えたら、`theme_test.go` が確かめるコントラスト比（4.5以上）と見分けやすさを保ってください。

### ブックマークと設定ファイル

- 設定ファイル（`i18n.ConfigPath`）は利用者が編集するもの。TOML として組み立て直さず、`[bookmark]` の行の足し引きと、
  `:theme` で選んだ `[color]` の `theme` の書き換えだけをする。読み取れない形なら書き換えない
- 認証情報を含む可能性がある URL は保存しない（`savableURL`）。送信を承認した URL も、保存までは承認されていない
- `newApp` のブックマークはメモリ上だけで、設定ファイルを使うのは `Run` と、`[http]` の通信の設定だけを読む `Dump` だけ。テストから利用者の設定を読み書きしない

### 通信の設定

- プロキシの指定を読み取れないときは、直接つながずにエラーにする（`failTransport`）。接続元を隠すために使っている人がいるため
- プロキシの URL はパスワードを含みうる。画面にもエラーにも出さない

### 閲覧履歴

- 自動で残るので、ブックマークより広く除く（`recordableURL`、`core.RecordableURL`）。送信を承認した URL は転送先も、POST の結果も記録しない
- 一覧や検索欄の操作では通信しない。検索の語句も、どこにも送らない
- 読めない行があるファイルは、別の種類のファイルかもしれないので書き換えない
- `save_history` を読み取れないときは、ファイルに残さない
- 読書位置（`Visit.Position`）は履歴にあるページだけに保存し、ページがなければ加えない。記録しない URL の位置を残さず、
  `:clear-history` の後に復活させないため。別のページへ移る処理を加えたら `leavePage` を呼ぶ
- 終了時のページ（`--continue` で開く）は `Visit.Last` で示す。これも履歴にあるページだけに付け、新しいページを記録したら消す
- `newApp` の閲覧履歴はメモリ上だけで、保存ファイルを使うのは `Run` だけ。テストから利用者の履歴を読み書きしない

### ページ内検索

折り返した行は `Line.Wrapped` で続きと分かるようにし、省いた空白は `WrapSpace`、行頭の字下げは `Indent` に入れます。
行を折り返す処理を加えたら、これらも設定してください（語の途中で折り返す日本語が見つからなくなるため）。
`<pre>` の続きの行に付ける `↳` も `Indent` に入れます。

### 選択とコピー

- コピーする文字は `core.SelectedText` で作る。ページ由来の制御文字を除くので、貼り付けた先で命令が動かない
- 本文のリンクと欄は、ボタンを押したときではなく、動かさずに離したときに操作する。リンクの文字からもドラッグを始められるようにするため
- `newApp` は端末のコピー機能だけを使い、OS のコマンドを使うのは `Run` だけ。テストから利用者のクリップボードを変えない。
  既定のブラウザの起動（`App.browser`）も同じ

### 貼り付け

貼り付けた文字は、終了の知らせが届くまでためてから入力欄に入れます。キー操作・送信・確認への承認として扱わないでください。
イベントを読み捨てる処理では、貼り付けの開始と終了だけは見落とさないようにします（残りがキー操作として働くため）。

### textarea の編集画面

- 書きかけの文章を黙って失わない。やめるときは `closeEditor` を通して確認する。画面が縮んでも編集を続け、共通のキーは働かせない
- 上限を超える入力は、途中で切らずに、まったく入れない
- キーの割り当てに `Ctrl+M`（Enter）・`Ctrl+I`（Tab）・`Ctrl+H`（Backspace）を使わない。端末では区別できない
- 文章の変更は `replaceEditor` を通す。元に戻すための記録が残る
- `:source` は同じ画面を `editor.readOnly` で使う。キーは `handleSourceKey` に並べたものだけを働かせ、編集用の処理に渡さない
- 確定は欄に入れるだけで、送信しない。確定のキーは、幅が狭くても必ず画面の下に出す

### インストーラーとリリース

`scripts/release.sh v0.1.0`（`just release v0.1.0`）がタグを push すると、`.github/workflows/release.yml` が
ビルドして GitHub Releases に公開します。インストーラーは main ブランチのものが直接使われるので、
main に入れた変更は次のリリースを待たずに利用者へ届きます。
公開の手順と、失敗したときの対処は `docs/release-ja.md` にあります。

- 配布ファイルの名前（`kt-browser_OS_CPU.tar.gz`、Windows は `.zip`）を変えない。インストーラーが名前で取得する
- チェックサムを確かめる前のファイルを実行しない。隔離属性などを外すのも、入れるファイルだけにする
- 文言は日本語と英語の組で渡す（`say "…" "…"`、`Get-Text "…" "…"`）。言語を決める順は `detect.go` とそろえる
- `*.ps1` に BOM を付けない（`irm | iex` で失敗する）。`exit` は利用者の端末を閉じるので使わない
- 変更したら、次で確かめる（Windows は `pwsh tests/test-installer.ps1`）

```sh
scripts/build-release.sh v0.0.0-dev && sh tests/test-installer.sh
```

## テスト

- ルートにはテストを置かない。コマンド全体のテストとインストーラーのテストは `tests/` に置く。
  `internal/` の単体テストは、非公開の関数を使うので、Go の決まりどおり対象と同じフォルダーに置く
- 外部サイトに接続しない。通信は `httptest.NewServer` か差し替えた `RoundTripper` で試す
- 画面は `tcell.SimulationScreen` を使う（`app_test.go` の `newTestApp`）
- `*_reviewNN_test.go` は、レビュー NN 回目の指摘に対する回帰テスト。通すために削除したり
  条件を緩めたりしない
- 処理時間の上限を確かめるテストがある。失敗したら、上限を延ばす前に計算量の悪化を疑う
- 処理時間の上限を確かめるテストは、最初に `testenv.SkipTimingUnderRace(t)` を呼ぶ。`-race` は何倍も遅く、CI の速さ次第で
  失敗するため。上限は通常の `go test` で確かめる

## 書き方

- コメント・コミットメッセージは日本語
- 画面の文言とエラーメッセージは、日本語の原文を `i18n.T`・`i18n.Errorf`・`i18n.Error` に文字列リテラルで渡し、`messages.go` に
  英語・中国語・韓国語の訳を加える。文をつなげて作らず、`%s` を含む1つの文にする（語順が言語で変わるため）。
  訳の漏れと `%s` などの食い違いは `internal/i18n` のテストで見つかる
- パッケージ変数のエラーは `i18n.Error` を使う。`errors.New(i18n.T(…))` では、言語を決める前に訳してしまう
- 言語を決めるのは `main` だけ。テストは原文の日本語のまま動く
- コメントには、処理の内容より「なぜそうするか」と具体的な入力例を書く
- 依存は最小限にし、標準ライブラリを優先する
- キー操作・コマンド・制限を変えたら、`README.md` と `README-ja.md` の両方を更新する

## 日本語と英語のドキュメントの完全同期

- README-ja.md(日本語)を更新したら、README.md(英語)も更新します。その逆も同じです。
- docs/*.md も同じです、docs/hoge.md(英語)を更新したら、docs/hoge-ja.md(日本語)も更新します。



