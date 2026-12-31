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
    # C:tools や \tools は現在の場所によって指す先が変わるので受け付けない
    if ($dir -notmatch '^([A-Za-z]:[\\/]|[\\/]{2}[^\\/])' -or $dir.Contains(';')) {
        throw 'KTB_INSTALL_DIR は C:\tools のような、; を含まない絶対パスで指定してください'
    }
    $dir = [IO.Path]::GetFullPath($dir).TrimEnd('\')
    if ($dir.EndsWith(':')) { $dir += '\' }
    $exe = Join-Path $dir 'kt-browser.exe'

    # Move-Item はフォルダーの中へ移動して成功してしまう
    if (Test-Path -LiteralPath $exe -PathType Container) {
        throw "$exe というフォルダーがあるため、インストールできません"
    }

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
    $new = Join-Path $dir ("kt-browser." + [Guid]::NewGuid().ToString('N') + '.exe')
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

    # 新しい端末では、全ユーザー用の PATH がユーザーの PATH より先に調べられる
    foreach ($entry in [Environment]::GetEnvironmentVariable('Path', 'Machine') -split ';') {
        if (-not $entry) { continue }
        $other = $entry.TrimEnd('\') + '\kt-browser.exe'
        if ($other -ne $exe -and (Test-Path -LiteralPath $other)) {
            Write-Host "注意: 新しい端末では、別の kt-browser が先に見つかります: $other"
        }
    }

    if ($env:KTB_NO_MODIFY_PATH -eq '1') {
        Write-Host "必要なら $dir を PATH に追加してください。"
        return
    }
    # [Environment]::GetEnvironmentVariable は %USERPROFILE% などを展開してしまい、
    # 書き戻すと利用者の設定が変わるので、レジストリの値をそのまま扱う
    $envKey = Get-Item 'HKCU:\Environment'
    $path = [string]$envKey.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    # 値の種類を変えると %...% を展開するかどうかが変わるので、元の種類のまま書く
    $kind = if ($envKey.GetValueNames() -contains 'Path') { $envKey.GetValueKind('Path') } else { 'ExpandString' }
    if (($path -split ';') -notcontains $dir) {
        $value = if ($path) { "$dir;$path" } else { $dir }
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $value -Type $kind
        # 利用者が自分で追加した項目をアンインストールで消さないよう、追加したことを記録する
        $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Software\kt-browser\PathAdded')
        $key.SetValue($dir, 1)
        $key.Close()
        # ユーザー環境変数を .NET で触ると、起動中のエクスプローラーなどに変更が通知される
        [Environment]::SetEnvironmentVariable('KTB_PATH_NOTIFY', $null, 'User')
        Write-Host 'PATH に追加しました。'
    }
    if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$dir;$env:Path" }
}
