# install.ps1 と scripts/uninstall.ps1 を dist/ の配布ファイルで試す。PowerShell 7（pwsh）で実行する。
# 先に scripts/build-release.sh を実行しておく。ユーザーの PATH を一時的に変更し、最後に元へ戻す。
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$env:KTB_DOWNLOAD_BASE = Join-Path $root 'dist'
$env:KTB_INSTALL_DIR = Join-Path ([IO.Path]::GetTempPath()) "ktb test $PID"
$exe = Join-Path $env:KTB_INSTALL_DIR 'kt-browser.exe'

function Get-UserPath { [string](Get-Item 'HKCU:\Environment').GetValue('Path', '', 'DoNotExpandEnvironmentNames') }

# 配布時と同じく iex で実行する。確かめたいことは同じセッションの後ろに続ける
function Invoke-Script($shell, $name, $after = '') {
    $file = Join-Path $root $name
    & $shell -NoProfile -Command "[IO.File]::ReadAllText('$file') | iex; $after" | Out-Host
    return $LASTEXITCODE
}

# 名前だけで起動でき、それがいま入れたものであること
$check = '$ErrorActionPreference = "Stop"; if ((Get-Command kt-browser).Source -ne "$env:KTB_INSTALL_DIR\kt-browser.exe") { exit 1 }; kt-browser --version; exit $LASTEXITCODE'
$before = Get-UserPath
# ユーザーの PATH がないアカウントもある
$hadPath = (Get-Item 'HKCU:\Environment').GetValueNames() -contains 'Path'
$beforeKind = if ($hadPath) { (Get-Item 'HKCU:\Environment').GetValueKind('Path') }
$languageNames = 'LANGUAGE', 'LC_ALL', 'LC_MESSAGES', 'LANG', 'LC_CTYPE'
foreach ($name in $languageNames) { [Environment]::SetEnvironmentVariable($name, $null) }
try {
    # 展開されずに残ることを確かめるため、変数を含む項目を足しておく
    $base = "%USERPROFILE%\ktb-test;$before".TrimEnd(';')
    Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $base -Type ExpandString
    foreach ($shell in 'powershell', 'pwsh') {
        foreach ($i in 1, 2) {
            # 入れた直後のセッションから、名前だけで起動できること
            if ((Invoke-Script $shell 'install.ps1' $check) -ne 0) { throw "${shell}: インストールに失敗" }
        }
        if ((Get-UserPath) -ne "$env:KTB_INSTALL_DIR;$base") { throw "${shell}: PATH が正しくない: $(Get-UserPath)" }
        if ((Invoke-Script $shell 'scripts/uninstall.ps1') -ne 0) { throw "${shell}: アンインストールに失敗" }
        if (Test-Path -LiteralPath $env:KTB_INSTALL_DIR) { throw "${shell}: フォルダーが残っている" }
        if ((Get-UserPath) -ne $base) { throw "${shell}: PATH が元に戻っていない: $(Get-UserPath)" }

        # 利用者が先に追加していた PATH の項目は消さない
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value "$env:KTB_INSTALL_DIR;$base" -Type ExpandString
        if ((Invoke-Script $shell 'install.ps1') -ne 0) { throw "${shell}: インストールに失敗" }
        if ((Invoke-Script $shell 'scripts/uninstall.ps1') -ne 0) { throw "${shell}: アンインストールに失敗" }
        if ((Get-UserPath) -ne "$env:KTB_INSTALL_DIR;$base") { throw "${shell}: 利用者の PATH を消した" }
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $base -Type ExpandString
        if (Test-Path 'HKCU:\Software\kt-browser') { throw "${shell}: 記録が残っている" }

        # 値の種類（REG_SZ）を変えない。ほかのファイルがあるフォルダーは残し、PATH の項目だけ消す
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $base -Type String
        if ((Invoke-Script $shell 'install.ps1') -ne 0) { throw "${shell}: インストールに失敗" }
        if ((Get-Item 'HKCU:\Environment').GetValueKind('Path') -ne 'String') { throw "${shell}: インストールで PATH の種類が変わった" }
        $other = Join-Path $env:KTB_INSTALL_DIR 'other.txt'
        Set-Content -LiteralPath $other -Value 'x'
        if ((Invoke-Script $shell 'scripts/uninstall.ps1') -ne 0) { throw "${shell}: アンインストールに失敗" }
        if ((Get-Item 'HKCU:\Environment').GetValueKind('Path') -ne 'String') { throw "${shell}: アンインストールで PATH の種類が変わった" }
        if (-not (Test-Path -LiteralPath $other)) { throw "${shell}: 利用者のファイルを消した" }
        if ((Get-UserPath) -ne $base) { throw "${shell}: 共有フォルダーの PATH が残っている" }
        Remove-Item -LiteralPath $env:KTB_INSTALL_DIR -Recurse -Force
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $base -Type ExpandString

        # 文言が、環境変数で選んだ言語になること（英語は ASCII だけ）
        foreach ($case in @('en', 'LANG', 'en_US.UTF-8'), @('en', 'LC_ALL', 'en'), @('ja', 'LANG', 'ja_JP.UTF-8'), @('ja', 'LANGUAGE', 'fr:ja:en'), @('en', 'LANGUAGE', 'ko:ja')) {
            [Environment]::SetEnvironmentVariable($case[1], $case[2])
            $texts = foreach ($name in 'install.ps1', 'scripts/uninstall.ps1') {
                # 出力の文字コードは PowerShell の版と端末で違うので、文字の番号で受け取る
                $file = Join-Path $root $name
                $codes = & $shell -NoProfile -Command "`$t = (& { [IO.File]::ReadAllText('$file') | iex } 6>&1) -join ' '; (`$t.ToCharArray() | ForEach-Object { [int]`$_ }) -join ' '"
                if ($LASTEXITCODE -ne 0) { throw "${shell}: $name に失敗（$case）" }
                # パスの日本語は翻訳漏れではないので除く
                (-join ("$codes" -split ' ' | ForEach-Object { [char][int]$_ })).Replace($env:KTB_INSTALL_DIR, '')
            }
            [Environment]::SetEnvironmentVariable($case[1], $null)
            $expected = if ($case[0] -eq 'ja') { 'インストールしました', '削除しました' } else { 'Installed ', 'Removed ' }
            foreach ($i in 0, 1) {
                if (-not $texts[$i].Contains($expected[$i])) { throw "${shell}: 言語が違う（$case）: $($texts[$i])" }
                if ($case[0] -eq 'en' -and $texts[$i] -match '[^\x00-\x7F]') { throw "${shell}: 英語でない文言がある: $($texts[$i])" }
            }
        }

        # 現在の場所に依存するパスと、同じ名前のフォルダーは拒否する
        $good = $env:KTB_INSTALL_DIR
        foreach ($bad in 'C:tools', '\tools', 'tools') {
            $env:KTB_INSTALL_DIR = $bad
            if ((Invoke-Script $shell 'install.ps1') -eq 0) { throw "${shell}: $bad を受け付けた" }
        }
        $env:KTB_INSTALL_DIR = $good
        New-Item -ItemType Directory -Path $exe -Force | Out-Null
        if ((Invoke-Script $shell 'install.ps1') -eq 0) { throw "${shell}: フォルダーの中に入れた" }
        if ((Invoke-Script $shell 'scripts/uninstall.ps1') -ne 0 -or -not (Test-Path -LiteralPath $exe)) { throw "${shell}: 利用者のフォルダーを消した" }
        Remove-Item -LiteralPath $env:KTB_INSTALL_DIR -Recurse -Force

        # 改ざんされた配布ファイルは入れない
        $good = $env:KTB_DOWNLOAD_BASE
        $env:KTB_DOWNLOAD_BASE = Join-Path ([IO.Path]::GetTempPath()) "ktb-bad-$PID"
        try {
            Copy-Item $good $env:KTB_DOWNLOAD_BASE -Recurse
            Get-ChildItem $env:KTB_DOWNLOAD_BASE -Filter *.zip | ForEach-Object { Add-Content -LiteralPath $_.FullName -Value 'x' }
            if ((Invoke-Script $shell 'install.ps1') -eq 0 -or (Test-Path -LiteralPath $exe)) { throw "${shell}: 改ざんを検出できない" }
        } finally {
            Remove-Item $env:KTB_DOWNLOAD_BASE -Recurse -Force
            $env:KTB_DOWNLOAD_BASE = $good
        }

        # 取得中に新しい版が公開されても、最初に確定したタグで配布ファイルと checksums.txt の両方を取る
        $good = $env:KTB_DOWNLOAD_BASE
        $v1 = Join-Path ([IO.Path]::GetTempPath()) "ktb-v1-$PID"
        $v2 = Join-Path ([IO.Path]::GetTempPath()) "ktb-v2-$PID"
        $runner = Join-Path ([IO.Path]::GetTempPath()) "ktb-race-$PID.ps1"
        $tcp = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
        $tcp.Start()
        $port = ([Net.IPEndPoint]$tcp.LocalEndpoint).Port
        $tcp.Stop()
        $listener = [Net.HttpListener]::new()
        $listener.Prefixes.Add("http://127.0.0.1:$port/")
        $listener.Start()
        $serverJob = [PowerShell]::Create().AddScript({
            param($listener, $v1, $v2)
            $published = $false
            while ($listener.IsListening) {
                try { $ctx = $listener.GetContext() } catch { break }
                $req = $ctx.Request
                $res = $ctx.Response
                $path = $req.Url.AbsolutePath
                if ($path -eq '/kujirahand/kt-browser/releases/latest') {
                    $tag = if ($published) { 'v0.2.0' } else { $published = $true; 'v0.1.0' }
                    $res.StatusCode = 302
                    $res.RedirectLocation = "http://127.0.0.1:$($req.Url.Port)/kujirahand/kt-browser/releases/tag/$tag"
                } elseif ($path -match '^/kujirahand/kt-browser/releases/download/(v0\.[12]\.0)/([^/]+)$') {
                    $folder = if ($Matches[1] -eq 'v0.1.0') { $v1 } else { $v2 }
                    $file = Join-Path $folder $Matches[2]
                    if (Test-Path -LiteralPath $file) {
                        $bytes = [IO.File]::ReadAllBytes($file)
                        $res.ContentLength64 = $bytes.Length
                        $res.OutputStream.Write($bytes, 0, $bytes.Length)
                    } else {
                        $res.StatusCode = 404
                    }
                } else {
                    $res.StatusCode = 404
                }
                $res.Close()
            }
        }).AddArgument($listener).AddArgument($v1).AddArgument($v2)
        $null = $serverJob.BeginInvoke()
        try {
            Copy-Item $good $v1 -Recurse
            Copy-Item $good $v2 -Recurse
            Get-ChildItem $v2 -Filter *.zip | ForEach-Object {
                Add-Content -LiteralPath $_.FullName -Value 'x'
                $h = (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
                "$h  $($_.Name)"
            } | Set-Content -LiteralPath (Join-Path $v2 'checksums.txt')
            $env:KTB_DOWNLOAD_BASE = $null
            $file = Join-Path $root 'install.ps1'
            $code = [IO.File]::ReadAllText($file).Replace('https://github.com', "http://127.0.0.1:$port").Replace("'github.com'", "'127.0.0.1'")
            [IO.File]::WriteAllText($runner, $code, [Text.UTF8Encoding]::new($false))
            & $shell -NoProfile -Command "[IO.File]::ReadAllText('$runner') | iex" | Out-Host
            if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $exe)) { throw "${shell}: 公開中の競合でインストールに失敗" }
            if ((Invoke-Script $shell 'scripts/uninstall.ps1') -ne 0) { throw "${shell}: 競合テスト後のアンインストールに失敗" }
        } finally {
            $listener.Stop()
            $listener.Close()
            $serverJob.Dispose()
            $env:KTB_DOWNLOAD_BASE = $good
            Remove-Item $v1, $v2, $runner -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
} finally {
    if ($hadPath) {
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $before -Type $beforeKind
    } else {
        Remove-ItemProperty 'HKCU:\Environment' -Name Path
    }
}
Write-Host 'インストーラーのテスト: OK'
exit 0
