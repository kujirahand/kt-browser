# kt-browser のアンインストーラー（Windows）
#
#   irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/uninstall.ps1 | iex
#
# KTB_INSTALL_DIR を指定してインストールした場合は、同じ値を指定する。
& {
    $ErrorActionPreference = 'Stop'
    $dir = if ($env:KTB_INSTALL_DIR) { $env:KTB_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\kt-browser' }
    # C:tools や \tools は現在の場所によって指す先が変わるので受け付けない
    if ($dir -notmatch '^([A-Za-z]:[\\/]|[\\/]{2}[^\\/])' -or $dir.Contains(';')) {
        throw 'KTB_INSTALL_DIR は C:\tools のような、; を含まない絶対パスで指定してください'
    }
    $dir = [IO.Path]::GetFullPath($dir).TrimEnd('\')
    if ($dir.EndsWith(':')) { $dir += '\' }
    $exe = Join-Path $dir 'kt-browser.exe'

    if (Test-Path -LiteralPath $exe -PathType Leaf) {
        try {
            Remove-Item -LiteralPath $exe -Force
        } catch {
            throw "$exe を削除できません。kt-browser を終了してからやり直してください"
        }
        Write-Host "$exe を削除しました。"
    } else {
        Write-Host "$exe はありません。"
    }

    # ほかのファイルがある場所は利用者が使っているので、フォルダーも PATH も残す
    if ((Test-Path -LiteralPath $dir) -and (Get-ChildItem -LiteralPath $dir -Force | Select-Object -First 1)) {
        Write-Host "$dir にはほかのファイルがあるため、フォルダーと PATH の設定を残しました。"
        return
    }
    if (Test-Path -LiteralPath $dir) { Remove-Item -LiteralPath $dir -Force }

    # インストーラーが追加した項目だけを消す
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\kt-browser\PathAdded', $true)
    if (-not $key) { return }
    $added = $key.GetValue($dir)
    $key.DeleteValue($dir, $false)
    $left = $key.ValueCount
    $key.Close()
    if ($left -eq 0) { Remove-Item -LiteralPath 'HKCU:\Software\kt-browser' -Recurse -Force }
    if (-not $added) { return }

    $path = [string](Get-Item 'HKCU:\Environment').GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    $entries = $path -split ';'
    if ($entries -contains $dir) {
        $value = ($entries | Where-Object { $_ -ne $dir }) -join ';'
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $value -Type ExpandString
        [Environment]::SetEnvironmentVariable('KTB_PATH_NOTIFY', $null, 'User')
        Write-Host 'PATH の設定を削除しました。'
    }
    $env:Path = ($env:Path -split ';' | Where-Object { $_ -ne $dir }) -join ';'
}
