# Устанавливает библиотеки для игр из этой папки без интернета: Visual C++, DirectX, .NET, XNA, OpenAL, PhysX.
# Запуск: «Установить всё.cmd». Уже установленные версии пропускаются самими установщиками.
$ErrorActionPreference = 'Continue'
$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) {
    try { Start-Process powershell -Verb RunAs -ErrorAction Stop -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "`"$PSCommandPath`""); exit }
    catch { Write-Host 'Нужны права администратора. Установка отменена.'; Read-Host 'Enter — закрыть'; exit 1 }
}
$dir = Split-Path -Parent $PSCommandPath
$log = Join-Path $dir 'установка.log'
$tmp = Join-Path $env:TEMP 'gameshelf-kit'
$null = New-Item -ItemType Directory -Force -Path $tmp
Add-Content $log "`r`n=== $(Get-Date -Format 'dd.MM.yyyy HH:mm') · $env:COMPUTERNAME ===" -Encoding UTF8
$reboot = $false
function Result($title, $code) {
    $text = switch ($code) {
        0 { 'готово' } 3010 { $script:reboot = $true; 'готово, нужна перезагрузка' } 1641 { $script:reboot = $true; 'готово, нужна перезагрузка' }
        1638 { 'уже стоит такая или более новая версия' } 1602 { 'отменено' } 5100 { 'не подходит для этой системы' }
        102 { 'уже установлено' } default { "код $code" }
    }
    Write-Host ("   {0}" -f $text) -ForegroundColor $(if ($code -in 0, 3010, 1641, 1638, 102) { 'Green' } else { 'Yellow' })
    Add-Content $log "$title — $text" -Encoding UTF8
}
function Run($title, $file, $argList) {
    Write-Host "→ $title"
    try { $p = Start-Process -FilePath $file -ArgumentList $argList -Wait -PassThru -ErrorAction Stop; Result $title $p.ExitCode }
    catch { Write-Host "   ошибка: $($_.Exception.Message)" -ForegroundColor Red; Add-Content $log "$title — ошибка: $($_.Exception.Message)" -Encoding UTF8 }
}
# Kind: exe, msi, dx (DirectX extractor), zipexe (EXE inside ZIP), dism (Windows feature).
$items = @(
#ITEMS#
)
$i = 0
foreach ($it in $items) {
    $i++
    $title, $file, $kind, $argList = $it
    $title = "[$i/$($items.Count)] $title"
    $path = if ($file) { Join-Path $dir $file } else { '' }
    if ($file -and -not (Test-Path -LiteralPath $path)) { Write-Host "— $title`: файла нет, пропускаю" -ForegroundColor DarkGray; Add-Content $log "$title — файла нет, пропущено" -Encoding UTF8; continue }
    switch ($kind) {
        'exe' { Run $title $path $argList }
        'msi' { Run $title 'msiexec.exe' "/i `"$path`" /qn /norestart" }
        'dx' {
            $out = Join-Path $tmp 'directx'
            Remove-Item $out -Recurse -Force -ErrorAction SilentlyContinue
            Start-Process -FilePath $path -ArgumentList "/Q /T:`"$out`"" -Wait
            Run $title (Join-Path $out 'DXSETUP.exe') '/silent'
        }
        'zipexe' {
            $out = Join-Path $tmp ([IO.Path]::GetFileNameWithoutExtension($file))
            Remove-Item $out -Recurse -Force -ErrorAction SilentlyContinue
            Expand-Archive -Path $path -DestinationPath $out -Force
            $exe = Get-ChildItem $out -Recurse -Filter *.exe | Select-Object -First 1
            if ($exe) { Run $title $exe.FullName $argList } else { Write-Host "   в архиве нет EXE" }
        }
        'dism' {
            # Offline source: kit folder NetFx3, else sources\sxs of a Windows USB stick or mounted ISO.
            $src = $null
            foreach ($d in @((Join-Path $dir 'NetFx3')) + @(Get-PSDrive -PSProvider FileSystem | ForEach-Object { Join-Path $_.Root 'sources\sxs' })) {
                if ((Test-Path -LiteralPath $d) -and (Get-ChildItem -LiteralPath $d -Filter '*netfx3*' -ErrorAction SilentlyContinue | Select-Object -First 1)) { $src = $d; break }
            }
            $a = $argList
            if ($src) { $a += " /Source:`"$src`" /LimitAccess"; Write-Host "→ $title (файлы из $src, несколько минут)" }
            else { Write-Host "→ $title (файлов из образа Windows нет — нужен интернет, несколько минут)" }
            $p = Start-Process -FilePath 'dism.exe' -ArgumentList $a -Wait -PassThru -WindowStyle Hidden
            if ($src -and $p.ExitCode -notin 0, 3010) {
                Write-Host '   файлы не подошли к этой версии Windows, пробую через интернет'
                $p = Start-Process -FilePath 'dism.exe' -ArgumentList $argList -Wait -PassThru -WindowStyle Hidden
            }
            Result $title $p.ExitCode
        }
    }
}
Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
Write-Host ''
Write-Host "Журнал: $log"
if ($reboot) { Write-Host 'Для завершения установки перезагрузи компьютер.' -ForegroundColor Yellow }
Read-Host 'Готово. Enter — закрыть'
