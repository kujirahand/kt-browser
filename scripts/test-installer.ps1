# install.ps1 と uninstall.ps1 を dist/ の配布ファイルで試す。PowerShell 7（pwsh）で実行する。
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

$before = Get-UserPath
try {
    # 展開されずに残ることを確かめるため、変数を含む項目を足しておく
    $base = "%USERPROFILE%\ktb-test;$before".TrimEnd(';')
    Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $base -Type ExpandString
    foreach ($shell in 'powershell', 'pwsh') {
        foreach ($i in 1, 2) {
            # 入れた直後のセッションから、名前だけで起動できること
            if ((Invoke-Script $shell 'install.ps1' 'kt-browser --version; exit $LASTEXITCODE') -ne 0) { throw "${shell}: インストールに失敗" }
        }
        if ((Get-UserPath) -ne "$env:KTB_INSTALL_DIR;$base") { throw "${shell}: PATH が正しくない: $(Get-UserPath)" }
        if ((Invoke-Script $shell 'uninstall.ps1') -ne 0) { throw "${shell}: アンインストールに失敗" }
        if (Test-Path -LiteralPath $env:KTB_INSTALL_DIR) { throw "${shell}: フォルダーが残っている" }
        if ((Get-UserPath) -ne $base) { throw "${shell}: PATH が元に戻っていない: $(Get-UserPath)" }

        # 利用者が先に追加していた PATH の項目は消さない
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value "$env:KTB_INSTALL_DIR;$base" -Type ExpandString
        if ((Invoke-Script $shell 'install.ps1') -ne 0) { throw "${shell}: インストールに失敗" }
        if ((Invoke-Script $shell 'uninstall.ps1') -ne 0) { throw "${shell}: アンインストールに失敗" }
        if ((Get-UserPath) -ne "$env:KTB_INSTALL_DIR;$base") { throw "${shell}: 利用者の PATH を消した" }
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $base -Type ExpandString
        if (Test-Path 'HKCU:\Software\kt-browser') { throw "${shell}: 記録が残っている" }

        # 現在の場所に依存するパスと、同じ名前のフォルダーは拒否する
        $good = $env:KTB_INSTALL_DIR
        foreach ($bad in 'C:tools', '\tools', 'tools') {
            $env:KTB_INSTALL_DIR = $bad
            if ((Invoke-Script $shell 'install.ps1') -eq 0) { throw "${shell}: $bad を受け付けた" }
        }
        $env:KTB_INSTALL_DIR = $good
        New-Item -ItemType Directory -Path $exe -Force | Out-Null
        if ((Invoke-Script $shell 'install.ps1') -eq 0) { throw "${shell}: フォルダーの中に入れた" }
        if ((Invoke-Script $shell 'uninstall.ps1') -ne 0 -or -not (Test-Path -LiteralPath $exe)) { throw "${shell}: 利用者のフォルダーを消した" }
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
    }
} finally {
    Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $before -Type ExpandString
}
Write-Host 'インストーラーのテスト: OK'
exit 0
