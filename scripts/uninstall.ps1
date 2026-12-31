# kt-browser のアンインストーラー（Windows）
#
#   irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/scripts/uninstall.ps1 | iex
#
# KTB_INSTALL_DIR を指定してインストールした場合は、同じ値を指定する。
& {
    $ErrorActionPreference = 'Stop'

    # 本体（internal/i18n/detect.go）と同じ順に、環境変数と Windows の表示言語を調べ、日本語なら日本語、
    # ほかの言語なら英語を選ぶ。本体が中国語や韓国語で表示するときも英語にする
    $languages = @("$env:LANGUAGE" -split ':') + $env:LC_ALL + $env:LC_MESSAGES + $env:LANG
    if (-not $env:LC_ALL) { $languages += $env:LC_CTYPE } # LC_ALL=C などがあれば、LC_CTYPE は効かない
    $desktop = Get-ItemProperty 'HKCU:\Control Panel\Desktop' -ErrorAction SilentlyContinue
    if ($desktop) { $languages += $desktop.PreferredUILanguages } # 優先順の一覧。設定していなければない
    $languages += (Get-UICulture).Name
    $locale = '^\s*(en|ja|zh|ko)([_-][A-Za-z0-9]+)*(\.[A-Za-z0-9_-]+)?(@[A-Za-z0-9_-]+)?\s*$'
    $japanese = "$($languages -match $locale | Select-Object -First 1)".Trim() -like 'ja*'
    function Get-Text($ja, $en) { if ($japanese) { $ja } else { $en } }

    $dir = if ($env:KTB_INSTALL_DIR) { $env:KTB_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\kt-browser' }
    # C:tools や \tools は現在の場所によって指す先が変わるので受け付けない
    if ($dir -notmatch '^([A-Za-z]:[\\/]|[\\/]{2}[^\\/])' -or $dir.Contains(';')) {
        throw (Get-Text 'KTB_INSTALL_DIR は C:\tools のような、; を含まない絶対パスで指定してください' `
            'KTB_INSTALL_DIR must be an absolute path without a semicolon, such as C:\tools')
    }
    $dir = [IO.Path]::GetFullPath($dir).TrimEnd('\')
    if ($dir.EndsWith(':')) { $dir += '\' }
    $exe = Join-Path $dir 'kt-browser.exe'

    if (Test-Path -LiteralPath $exe -PathType Leaf) {
        try {
            Remove-Item -LiteralPath $exe -Force
        } catch {
            throw (Get-Text "$exe を削除できません。kt-browser を終了してからやり直してください" `
                "Cannot remove $exe. Quit kt-browser and try again")
        }
        Write-Host (Get-Text "$exe を削除しました。" "Removed $exe.")
    } else {
        Write-Host (Get-Text "$exe はありません。" "$exe does not exist.")
    }

    # ほかのファイルがある場所は利用者が使っているので、フォルダーは残す
    if ((Test-Path -LiteralPath $dir) -and -not (Get-ChildItem -LiteralPath $dir -Force | Select-Object -First 1)) {
        Remove-Item -LiteralPath $dir -Force
    }

    # インストーラーが追加した項目だけを消す
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\kt-browser\PathAdded', $true)
    if (-not $key) { return }
    $added = $key.GetValue($dir)
    $key.DeleteValue($dir, $false)
    $left = $key.ValueCount
    $key.Close()
    if ($left -eq 0) { Remove-Item -LiteralPath 'HKCU:\Software\kt-browser' -Recurse -Force }
    if (-not $added) { return }

    $envKey = Get-Item 'HKCU:\Environment'
    $path = [string]$envKey.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    $entries = $path -split ';'
    if ($entries -contains $dir) {
        $value = ($entries | Where-Object { $_ -ne $dir }) -join ';'
        Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $value -Type ($envKey.GetValueKind('Path'))
        [Environment]::SetEnvironmentVariable('KTB_PATH_NOTIFY', $null, 'User')
        Write-Host (Get-Text 'PATH の設定を削除しました。' 'Removed the PATH setting.')
    }
    $env:Path = ($env:Path -split ';' | Where-Object { $_ -ne $dir }) -join ';'
}
