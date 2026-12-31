# kt-browser のインストーラー（Windows）
#
#   irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.ps1 | iex
#
# 環境変数:
#   KTB_VERSION         入れるバージョン（例: v0.1.0）。省略すると最新版
#   KTB_INSTALL_DIR     入れる場所。省略すると %LOCALAPPDATA%\Programs\kt-browser
#   KTB_NO_MODIFY_PATH  1 にすると PATH を変更しない
#   KTB_DOWNLOAD_BASE   配布ファイルを置いたローカルのディレクトリ（動作確認用）
#
# iex は利用者のセッションで直接動く。設定を残さないよう全体を & { } で囲み、
# 端末ごと閉じてしまう exit は使わず throw で中止する。
& {
    $ErrorActionPreference = 'Stop'
    # Windows PowerShell 5.1 は進捗を表示するとダウンロードが極端に遅くなる
    $ProgressPreference = 'SilentlyContinue'
    # 5.1 の既定では TLS 1.2 が無効なことがある
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $repo = 'kujirahand/kt-browser'

    # 32ビットの PowerShell では、本来の CPU は PROCESSOR_ARCHITEW6432 に入る
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "対応していない CPU です: $cpu" }
    }
    $asset = "kt-browser_windows_$arch.zip"
    $dir = if ($env:KTB_INSTALL_DIR) { $env:KTB_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\kt-browser' }
    if (-not [IO.Path]::IsPathRooted($dir) -or $dir.Contains(';')) {
        throw 'KTB_INSTALL_DIR は ; を含まない絶対パスで指定してください'
    }
    $dir = $dir.TrimEnd('\')
    $exe = Join-Path $dir 'kt-browser.exe'

    function Get-Asset($name, $out) {
        if ($env:KTB_DOWNLOAD_BASE) {
            Copy-Item -LiteralPath (Join-Path $env:KTB_DOWNLOAD_BASE $name) -Destination $out
            return
        }
        $url = if ($env:KTB_VERSION) {
            "https://github.com/$repo/releases/download/$($env:KTB_VERSION)/$name"
        } else {
            "https://github.com/$repo/releases/latest/download/$name"
        }
        try {
            Invoke-WebRequest -Uri $url -OutFile $out -UseBasicParsing
        } catch {
            throw "ダウンロードできませんでした: $url ($($_.Exception.Message))"
        }
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("kt-browser-" + [Guid]::NewGuid().ToString('N'))
    $new = Join-Path $dir "kt-browser.$PID.new.exe"
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "$asset を取得しています..."
        $zip = Join-Path $tmp $asset
        $sums = Join-Path $tmp 'checksums.txt'
        Get-Asset $asset $zip
        Get-Asset 'checksums.txt' $sums
        $want = Get-Content -LiteralPath $sums | ForEach-Object {
            $f = $_ -split '\s+'
            if ($f[1] -eq $asset) { $f[0] }
        }
        if (-not $want) { throw "checksums.txt に $asset がありません" }
        if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $want) {
            throw 'チェックサムが一致しません。インストールを中止しました'
        }
        Expand-Archive -LiteralPath $zip -DestinationPath $tmp

        # 入れる場所で動作を確かめてから置き換える。失敗しても前の版が残る
        New-Item -ItemType Directory -Path $dir -Force | Out-Null
        Copy-Item -LiteralPath (Join-Path $tmp 'kt-browser.exe') -Destination $new
        # チェックサムを確かめたこのファイルに限り、「インターネットから取得」の印を外す
        Unblock-File -LiteralPath $new
        $installed = & $new --version
        if ($LASTEXITCODE -ne 0) { throw '取得したバイナリを実行できません' }
        try {
            Move-Item -LiteralPath $new -Destination $exe -Force
        } catch {
            throw "$exe を置き換えられません。kt-browser を終了してからやり直してください"
        }
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $new -Force -ErrorAction SilentlyContinue
    }
    Write-Host "$installed を $exe にインストールしました。"

    if ($env:KTB_NO_MODIFY_PATH -eq '1') {
        Write-Host "必要なら $dir を PATH に追加してください。"
        return
    }
    # [Environment]::GetEnvironmentVariable は %USERPROFILE% などを展開してしまい、
    # 書き戻すと利用者の設定が変わるので、レジストリの値をそのまま扱う
    $path = [string](Get-Item 'HKCU:\Environment').GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    if (($path -split ';') -notcontains $dir) {
        $value = if ($path) { "$dir;$path" } else { $dir }
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $value -Type ExpandString
        # ユーザー環境変数を .NET で触ると、起動中のエクスプローラーなどに変更が通知される
        [Environment]::SetEnvironmentVariable('KTB_PATH_NOTIFY', $null, 'User')
        Write-Host 'PATH に追加しました。'
    }
    if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$dir;$env:Path" }
}
