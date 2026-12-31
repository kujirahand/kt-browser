# 新しいバージョンの公開方法

[English](release.md)

`scripts/release.sh` でタグを push すると、GitHub Actions がバイナリをビルドし、
[GitHub Releases](https://github.com/kujirahand/kt-browser/releases) に公開します。
公開すると、インストーラーがその版を最新版として取得するようになります。

## 手順

### 1. 変更を main に入れる

公開する変更をすべて main にマージし、CI が通っていることを確かめます。その後、手元を最新にします。

```sh
git switch main
git pull --ff-only
```

### 2. バージョンを決める

`v0.1.0` の形で指定します。先頭の `v` が必要です。

| 変更の内容 | 例 |
| --- | --- |
| 不具合の修正だけ | `v0.1.0` → `v0.1.1` |
| 機能の追加や、使い方が変わる変更 | `v0.1.0` → `v0.2.0` |
| 正式版の前に試す版 | `v0.2.0-rc1` |

バージョンはビルド時にタグから埋め込むので、ソースコードの書き換えは不要です。

### 3. 公開する

```sh
scripts/release.sh v0.1.1     # または just release v0.1.1
```

スクリプトは次のことを確かめます。1つでも満たさなければ、タグを作らずに止まります。

- main ブランチにいて、コミットしていない変更がなく、`origin/main` と一致している
- 同じ名前のタグがまだない
- gofmt、vet、test、race と、全 OS のビルドが通る

最後に、公開するコミットを表示して確認します。`y` と答えるとタグを push します。それ以外では中止します。

### 4. 公開を確かめる

タグの push から公開まで、3分ほどかかります。状況は
[Actions の Release](https://github.com/kujirahand/kt-browser/actions/workflows/release.yml) で確認できます。

公開されたら、リリースに次の7個のファイルがあることを確かめます。

- `kt-browser_darwin_amd64.tar.gz`、`kt-browser_darwin_arm64.tar.gz`
- `kt-browser_linux_amd64.tar.gz`、`kt-browser_linux_arm64.tar.gz`
- `kt-browser_windows_amd64.zip`、`kt-browser_windows_arm64.zip`
- `checksums.txt`

続けて、[README の手順](../README-ja.md#インストール)でインストールし、バージョンを確かめます。

```sh
kt-browser --version
```

### 5. リリースノートを直す（必要なら）

リリースノートは、マージした PR の一覧から自動で作られます。GitHub のリリースのページで編集できます。

## 試験版で確かめる

インストーラーやビルドの方法を変えたときは、先に試験版を公開すると安全です。
`-rc1` のように `-` の付いたバージョンは「Pre-release」として公開され、最新版にはなりません。

```sh
scripts/release.sh v0.2.0-rc1
```

試験版を入れるには、バージョンを指定します。

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | KTB_VERSION=v0.2.0-rc1 sh
```

```powershell
# Windows（PowerShell）
$env:KTB_VERSION = 'v0.2.0-rc1'
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.ps1 | iex
Remove-Item Env:KTB_VERSION
```

## うまくいかないとき

**`release.sh` が確認で止まった:** タグはまだありません。表示された原因を直し、もう一度実行します。

**GitHub Actions が失敗した:** タグは push 済みですが、リリースは公開されていません。

- 通信エラーなど一時的な原因なら、Actions の画面から失敗したジョブを再実行します。
  リリースのページに下書き（Draft）が残っていれば、先に削除します。
- コードの修正が必要なら、main で直してから次のバージョンで公開します。

**公開した版に問題があった:** Pre-release に変えると、最新版は1つ前の正式版に戻ります。
その後、直したものを次のバージョンで公開します。

```sh
gh release edit v0.1.1 --prerelease
```

公開したタグは、付け替えたり使い回したりしません。同じバージョンなのに中身の違うバイナリができてしまうためです。

## 注意

`install.sh`、`install.ps1`、`scripts/uninstall.sh`、`scripts/uninstall.ps1` は、リリースではなく main ブランチのものが直接使われます。
変更は、main に入れた時点で利用者に届きます。

公開せずに配布ファイルだけを作るには、次を実行します。`dist/` に出力します。

```sh
scripts/build-release.sh v0.0.0-dev     # または just dist v0.0.0-dev
```
