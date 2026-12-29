# Проверка ПК: собирает состояние железа и Windows в один HTML-отчёт.
# Запуск: «Проверка ПК.cmd» рядом со скриптом или кнопка в «Игровой полке».
# Ничего не меняет в системе. Для SMART и температуры CPU нужны права администратора.
param([string]$Out, [string]$Lhm, [switch]$FromShelf, [switch]$NoAdmin)
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
$here = Split-Path -Parent $PSCommandPath
if (-not $Out) { $Out = Join-Path $here 'Отчёты' }
if (-not $Lhm) { $Lhm = Join-Path $here 'Диагностика\LibreHardwareMonitor' }
$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin -and -not $NoAdmin -and -not $FromShelf) {
    try {
        Start-Process powershell -Verb RunAs -ErrorAction Stop -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "`"$PSCommandPath`"", '-Out', "`"$Out`"", '-Lhm', "`"$Lhm`"")
        exit
    } catch { Write-Host 'Запускаю без прав администратора: SMART и температура CPU будут недоступны.' }
}
Write-Host 'Собираю данные о ПК, это займёт до минуты…'
$null = New-Item -ItemType Directory -Force -Path $Out

function HtmlText($s) { [Net.WebUtility]::HtmlEncode([string]$s) }
function Size($b) {
    $b = [double]$b
    if ($b -ge 1TB) { '{0:N2} ТБ' -f ($b / 1TB) } elseif ($b -ge 1GB) { '{0:N1} ГБ' -f ($b / 1GB) } else { '{0:N0} МБ' -f ($b / 1MB) }
}
$flags = New-Object System.Collections.Generic.List[object]
function Flag($level, $text) { $flags.Add([pscustomobject]@{ L = $level; T = $text }) }
$sections = New-Object System.Collections.Generic.List[string]
function Section($title, $html) { $sections.Add("<section><h2>$(HtmlText $title)</h2>$html</section>") }
function Note($text) { "<p class=""muted"">$(HtmlText $text)</p>" }
# Cell text starting with "!!" is marked red, with "!" yellow.
function Cell($v) {
    $s = [string]$v
    if ($s.StartsWith('!!')) { "<td class=""bad"">$(HtmlText $s.Substring(2))</td>" }
    elseif ($s.StartsWith('!')) { "<td class=""warn"">$(HtmlText $s.Substring(1))</td>" }
    else { "<td>$(HtmlText $s)</td>" }
}
function Table($rows) {
    $rows = @($rows | Where-Object { $_ })
    if (-not $rows.Count) { return (Note 'Нет данных.') }
    $keys = @($rows[0].Keys)
    $h = '<table><tr>' + (($keys | ForEach-Object { "<th>$(HtmlText $_)</th>" }) -join '') + '</tr>'
    foreach ($r in $rows) { $h += '<tr>' + (($keys | ForEach-Object { Cell $r[$_] }) -join '') + '</tr>' }
    $h + '</table>'
}
function KV($map) {
    $h = '<table class="kv">'
    foreach ($k in $map.Keys) { $h += "<tr><th>$(HtmlText $k)</th>$(Cell $map[$k])</tr>" }
    $h + '</table>'
}

# --- Система ---
$os = Get-CimInstance Win32_OperatingSystem
$cs = Get-CimInstance Win32_ComputerSystem
$bb = Get-CimInstance Win32_BaseBoard
$bios = Get-CimInstance Win32_BIOS
$nt = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
$battery = @(Get-CimInstance Win32_Battery)
$laptop = $battery.Count -gt 0
$up = (Get-Date) - $os.LastBootUpTime
$fixes = Get-HotFix | Where-Object { $_.InstalledOn }
$lastFix = $fixes | Where-Object { $_.Description -eq 'Security Update' } | Sort-Object InstalledOn -Descending | Select-Object -First 1
if (-not $lastFix) { $lastFix = $fixes | Sort-Object InstalledOn -Descending | Select-Object -First 1 }
$fixText = if ($lastFix) { $lastFix.InstalledOn.ToString('dd.MM.yyyy') + " ($($lastFix.HotFixID))" } else { 'нет данных' }
if ($lastFix -and ((Get-Date) - $lastFix.InstalledOn).Days -gt 90) { $fixText = '!' + $fixText; Flag warn "Последнее обновление безопасности Windows установлено $($lastFix.InstalledOn.ToString('dd.MM.yyyy')). Проверь Центр обновления." }
$scheme = (powercfg /getactivescheme) -replace '^.*\((.*)\).*$', '$1'
$upText = '{0} д {1} ч' -f [int][math]::Floor($up.TotalDays), $up.Hours
if ($up.TotalDays -gt 14) { $upText = '!' + $upText; Flag warn ('Без перезагрузки {0} дней: обновления и драйверы могут ждать перезапуска.' -f [int]$up.TotalDays) }
Section 'Система' (KV ([ordered]@{
    'Компьютер'           = "$env:COMPUTERNAME · $(if ($laptop) { 'ноутбук' } else { 'настольный ПК' })"
    'Windows'             = "$($os.Caption) $($nt.DisplayVersion), сборка $($os.BuildNumber).$($nt.UBR)"
    'Установлена'         = $os.InstallDate.ToString('dd.MM.yyyy')
    'Обновление безопасности' = $fixText
    'Работает без перезагрузки' = $upText
    'Материнская плата'   = "$($bb.Manufacturer) $($bb.Product)".Trim()
    'Модель'              = "$($cs.Manufacturer) $($cs.Model)".Trim()
    'BIOS'                = "$($bios.SMBIOSBIOSVersion) от $($bios.ReleaseDate.ToString('dd.MM.yyyy'))"
    'Схема питания'       = $scheme
    'Права отчёта'        = $(if ($admin) { 'администратор' } else { '!обычный пользователь: часть данных недоступна' })
}))

# --- Процессор ---
$cpu = @(Get-CimInstance Win32_Processor)
Section 'Процессор' (Table ($cpu | ForEach-Object { [ordered]@{
    'Модель'      = $_.Name.Trim()
    'Ядер/потоков' = "$($_.NumberOfCores) / $($_.NumberOfLogicalProcessors)"
    'Частота'     = "$($_.CurrentClockSpeed) из $($_.MaxClockSpeed) МГц"
    'Загрузка'    = "$($_.LoadPercentage)%"
    'Виртуализация' = $(if ($_.VirtualizationFirmwareEnabled) { 'включена' } else { 'выключена' })
} }))

# --- Память ---
$total = [double]$cs.TotalPhysicalMemory
$free = [double]$os.FreePhysicalMemory * 1KB
$used = [math]::Round(100 * (1 - $free / $total))
$mods = @(Get-CimInstance Win32_PhysicalMemory)
# Windows reports the JEDEC speed; kits rated for XMP/EXPO show it in the part number.
function Rated($m) {
    $pn = [string]$m.PartNumber
    if ($pn -match '^KF\d?(\d{3})C') { return [int]$Matches[1] * 10 }
    if ($pn -match '(?<!\d)(2133|2400|2666|2933|3000|3200|3600|3733|4000|4400|4800|5200|5600|6000|6200|6400|6600|6800|7000|7200|7600|8000|8400)(?!\d)') { return [int]$Matches[1] }
    [int]$m.Speed
}
$memHtml = (KV ([ordered]@{ 'Всего' = (Size $total); 'Занято сейчас' = $(if ($used -ge 85) { "!$used%" } else { "$used%" }); 'Планок' = $mods.Count })) +
    (Table ($mods | ForEach-Object {
        $rated = Rated $_
        $slow = $_.ConfiguredClockSpeed -and $rated -and $_.ConfiguredClockSpeed -lt $rated
        [ordered]@{
            'Слот'         = $_.DeviceLocator
            'Объём'        = (Size $_.Capacity)
            'Работает на'  = $(if ($slow) { "!$($_.ConfiguredClockSpeed) МГц" } else { "$($_.ConfiguredClockSpeed) МГц" })
            'Паспорт'      = "$rated МГц"
            'Производитель' = "$($_.Manufacturer) $($_.PartNumber)".Trim()
        } }))
if ($used -ge 85) { Flag warn "Память занята на $used%." }
$slowMod = @($mods | Where-Object { $_.ConfiguredClockSpeed -and $_.ConfiguredClockSpeed -lt (Rated $_) }) | Select-Object -First 1
if ($slowMod) { Flag warn "Память рассчитана на $(Rated $slowMod) МГц, а работает на $($slowMod.ConfiguredClockSpeed) МГц. Включи XMP/EXPO в BIOS." }
if ($mods.Count -eq 1 -and -not $laptop) { Flag warn 'Установлена одна планка памяти: одноканальный режим снижает FPS. Лучше две одинаковые.' }
Section 'Память' $memHtml

# --- Видеокарты ---
$vram = @{}
Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}' | ForEach-Object {
    $p = Get-ItemProperty $_.PSPath
    if ($p.DriverDesc -and $p.'HardwareInformation.qwMemorySize') { $vram[$p.DriverDesc] = [double]$p.'HardwareInformation.qwMemorySize' }
}
$gpus = @(Get-CimInstance Win32_VideoController | Where-Object { $_.Name -notmatch 'Basic|Remote|Virtual|Parsec|Meta' })
$gpuHtml = Table ($gpus | ForEach-Object {
    $age = if ($_.DriverDate) { ((Get-Date) - $_.DriverDate).Days } else { 0 }
    if ($age -gt 365) { Flag warn "Драйверу $($_.Name) больше года." }
    [ordered]@{
        'Видеокарта' = $_.Name
        'Память'     = $(if ($vram[$_.Name]) { Size $vram[$_.Name] } else { Size $_.AdapterRAM })
        'Драйвер'    = $(if ($age -gt 365) { "!$($_.DriverVersion) от $($_.DriverDate.ToString('dd.MM.yyyy'))" } else { "$($_.DriverVersion) от $($_.DriverDate.ToString('dd.MM.yyyy'))" })
        'Экран'      = $(if ($_.CurrentHorizontalResolution) { "$($_.CurrentHorizontalResolution)×$($_.CurrentVerticalResolution), $($_.CurrentRefreshRate) Гц" } else { '' })
    } })
$smi = Get-Command nvidia-smi -ErrorAction SilentlyContinue
if ($smi) {
    $q = & $smi.Source --query-gpu=name,temperature.gpu,fan.speed,power.draw,power.limit,utilization.gpu,clocks.gr,pstate,driver_version --format=csv,noheader,nounits 2>$null
    $gpuHtml += '<h3>NVIDIA сейчас</h3>' + (Table (@($q) | Where-Object { $_ } | ForEach-Object {
        $v = $_ -split ',\s*'
        if ([int]$v[1] -ge 85) { Flag warn "Видеокарта $($v[0]) греется до $($v[1]) °C." }
        [ordered]@{ 'Видеокарта' = $v[0]; 'Температура' = $(if ([int]$v[1] -ge 85) { "!$($v[1]) °C" } else { "$($v[1]) °C" }); 'Вентилятор' = "$($v[2])%"; 'Питание' = "$($v[3]) из $($v[4]) Вт"; 'Загрузка' = "$($v[5])%"; 'Частота' = "$($v[6]) МГц"; 'Режим' = $v[7]; 'Драйвер' = $v[8] }
    }))
}
Section 'Видеокарты' $gpuHtml

# --- Диски ---
$disks = @(Get-PhysicalDisk | Where-Object { $_.BusType -notmatch 'Virtual' -and $_.FriendlyName -notmatch 'Virtual' } | Sort-Object { [int]$_.DeviceId })
$diskHtml = Table ($disks | ForEach-Object {
    $r = $_ | Get-StorageReliabilityCounter
    $health = [string]$_.HealthStatus
    if ($health -and $health -ne 'Healthy') { Flag bad "Диск $($_.FriendlyName): состояние $health. Сделай копию данных и проверь в CrystalDiskInfo." ; $health = "!!$health" }
    $errs = [int]$r.ReadErrorsUncorrected + [int]$r.WriteErrorsUncorrected
    if ($errs -gt 0) { Flag bad "Диск $($_.FriendlyName): неисправимых ошибок чтения/записи — $errs." }
    $hot = if ($_.MediaType -eq 'HDD') { 50 } else { 65 }
    if ($r.Temperature -ge $hot) { Flag warn "Диск $($_.FriendlyName) греется до $($r.Temperature) °C." }
    if ($r.Wear -ge 80) { Flag warn "SSD $($_.FriendlyName) изношен на $($r.Wear)%." }
    [ordered]@{
        'Диск'        = $_.FriendlyName
        'Тип'         = "$($_.MediaType) · $($_.BusType)"
        'Объём'       = (Size $_.Size)
        'Состояние'   = $health
        'Температура' = $(if ($null -ne $r.Temperature -and $r.Temperature -gt 0) { $(if ($r.Temperature -ge $hot) { '!' } else { '' }) + "$($r.Temperature) °C" + $(if ($r.TemperatureMax -gt 0) { " (макс. $($r.TemperatureMax))" } else { '' }) } else { '' })
        'Износ'       = $(if ($null -ne $r.Wear) { $(if ($r.Wear -ge 80) { '!' } else { '' }) + "$($r.Wear)%" } else { '' })
        'Наработка'   = $(if ($r.PowerOnHours) { "$($r.PowerOnHours) ч" } else { '' })
        'Ошибки'      = $(if ($null -ne $r.ReadErrorsUncorrected) { $(if ($errs) { "!!$errs" } else { '0' }) } else { '' })
    } })
if (-not $admin) { $diskHtml += Note 'Температура, износ и ошибки дисков видны только с правами администратора. Подробный SMART покажет CrystalDiskInfo.' }
$vols = @(Get-Volume | Where-Object { $_.DriveLetter -and $_.Size -gt 0 } | Sort-Object DriveLetter)
$diskHtml += '<h3>Разделы</h3>' + (Table ($vols | ForEach-Object {
    $pct = [math]::Round(100 * $_.SizeRemaining / $_.Size)
    $mark = if ($pct -lt 5) { '!!' } elseif ($pct -lt 10) { '!' } else { '' }
    if ($pct -lt 10) { Flag $(if ($pct -lt 5) { 'bad' } else { 'warn' }) "На диске $($_.DriveLetter): свободно $pct%." }
    [ordered]@{ 'Диск' = "$($_.DriveLetter):"; 'Метка' = $_.FileSystemLabel; 'Файловая система' = $_.FileSystem; 'Объём' = (Size $_.Size); 'Свободно' = "$mark$(Size $_.SizeRemaining) ($pct%)" }
}))
Section 'Диски' $diskHtml

# --- Датчики через LibreHardwareMonitor ---
$lib = Join-Path $Lhm 'LibreHardwareMonitorLib.dll'
if (Test-Path $lib) {
    try {
        Get-ChildItem $Lhm -Filter *.dll | Unblock-File
        Add-Type -Path $lib -ErrorAction Stop
        $pc = New-Object LibreHardwareMonitor.Hardware.Computer
        $pc.IsCpuEnabled = $true; $pc.IsGpuEnabled = $true; $pc.IsMotherboardEnabled = $true; $pc.IsStorageEnabled = $true; $pc.IsControllerEnabled = $true; $pc.IsMemoryEnabled = $true; $pc.IsBatteryEnabled = $true
        $pc.Open()
        $rows = @(); $cpuTemp = $false
        foreach ($hw in $pc.Hardware) {
            $hw.Update(); foreach ($sub in $hw.SubHardware) { $sub.Update() }
            $all = @($hw.Sensors) + @($hw.SubHardware | ForEach-Object { $_.Sensors })
            foreach ($s in $all) {
                if ($null -eq $s.Value) { continue }
                $t = [string]$s.SensorType
                if ($hw.Name -eq 'Virtual Memory') { continue }
                $keep = $t -in 'Temperature', 'Fan' -or ($t -eq 'Power' -and $s.Name -match 'Package|Total|GPU Package|Board') -or ($t -eq 'Load' -and $s.Name -match '^(CPU Total|GPU Core|Memory)$')
                if (-not $keep) { continue }
                $v = [double]$s.Value
                if ($v -eq 0 -and $t -in 'Temperature', 'Power') { continue }
                if ($t -eq 'Temperature' -and $s.Name -match 'Warning|Critical|Limit|Resolution') { continue }
                $kind = [string]$hw.HardwareType
                $mark = ''
                if ($t -eq 'Temperature' -and $v -gt 0) {
                    if ($kind -eq 'Cpu') { $cpuTemp = $true; if ($v -ge 90) { $mark = '!!' } elseif ($v -ge 80) { $mark = '!' } }
                    elseif ($kind -like 'Gpu*' -and $s.Name -match 'Core|Hot ?Spot') { if ($v -ge 90) { $mark = '!!' } elseif ($v -ge 83) { $mark = '!' } }
                    elseif ($kind -like 'Gpu*' -and $s.Name -match 'Memory') { if ($v -ge 100) { $mark = '!' } }
                    elseif ($kind -eq 'Storage') { if ($v -ge 70) { $mark = '!' } }
                    if ($mark) { Flag $(if ($mark -eq '!!') { 'bad' } else { 'warn' }) "$($hw.Name): $($s.Name) — $([math]::Round($v)) °C." }
                }
                $unit = @{ Temperature = ' °C'; Fan = ' об/мин'; Power = ' Вт'; Load = '%' }[$t]
                $name = @{ Temperature = 'Температура'; Fan = 'Вентилятор'; Power = 'Питание'; Load = 'Загрузка' }[$t]
                $rows += [ordered]@{ 'Устройство' = $hw.Name; 'Датчик' = $s.Name; 'Тип' = $name; 'Сейчас' = "$mark$([math]::Round($v, 1))$unit"; 'Макс. за замер' = $(if ($null -ne $s.Max) { "$([math]::Round([double]$s.Max, 1))$unit" } else { '' }) }
            }
        }
        $pc.Close()
        $sensorHtml = Table $rows
        if (-not $cpuTemp) { $sensorHtml += Note 'Температура процессора и вентиляторы платы недоступны: нужны права администратора и драйвер PawnIO (установщик есть в папке «Диагностика»). Либо открой HWiNFO → Sensors.' ; Flag info 'Температура CPU не прочитана: запусти от администратора и установи PawnIO из набора.' }
        Section 'Датчики: температуры, вентиляторы, питание' ($sensorHtml + (Note 'Это замер в простое. Для проверки под нагрузкой запусти OCCT или игру и смотри HWiNFO → Sensors.'))
    } catch { Section 'Датчики' (Note "LibreHardwareMonitor не загрузился: $($_.Exception.Message). Открой HWiNFO → Sensors.") }
} else {
    Section 'Датчики' (Note 'LibreHardwareMonitor не найден рядом со скриптом. Скачай набор в «Игровой полке» или открой HWiNFO → Sensors.')
}

# --- Батарея ---
if ($laptop) {
    $xml = Join-Path $env:TEMP 'gameshelf-battery.xml'
    $null = powercfg /batteryreport /xml /output "$xml" 2>&1
    $batHtml = ''
    try {
        [xml]$b = Get-Content $xml -Raw -Encoding UTF8
        $batHtml = Table (@($b.BatteryReport.Batteries.Battery) | ForEach-Object {
            $design = [double]$_.DesignCapacity; $full = [double]$_.FullChargeCapacity
            $hp = if ($design) { [math]::Round(100 * $full / $design) } else { 0 }
            $mark = if ($hp -lt 50) { '!!' } elseif ($hp -lt 70) { '!' } else { '' }
            if ($mark) { Flag $(if ($hp -lt 50) { 'bad' } else { 'warn' }) "Батарея держит $hp% от новой ёмкости." }
            [ordered]@{ 'Батарея' = "$($_.Manufacturer) $($_.Id)".Trim(); 'Ёмкость сейчас' = "$mark$hp% ($([math]::Round($full / 1000, 1)) из $([math]::Round($design / 1000, 1)) Вт·ч)"; 'Циклов заряда' = $_.CycleCount; 'Химия' = $_.Chemistry }
        })
    } catch { $batHtml = Note 'Не удалось прочитать отчёт о батарее.' }
    $full = Join-Path $Out ("$env:COMPUTERNAME батарея $(Get-Date -Format 'yyyy-MM-dd').html")
    $null = powercfg /batteryreport /output "$full" 2>&1
    Section 'Батарея' ($batHtml + (Note "Подробный отчёт Windows о батарее: $(Split-Path -Leaf $full)"))
    Remove-Item $xml -Force
}

# --- Журнал за 30 дней ---
$since = (Get-Date).AddDays(-30)
function Events($log, $provider, $ids) {
    $f = @{ LogName = $log; StartTime = $since }
    if ($provider) { $f.ProviderName = $provider }
    if ($ids) { $f.Id = $ids }
    @(Get-WinEvent -FilterHashtable $f -ErrorAction SilentlyContinue)
}
$checks = @(
    @{ T = 'Синие экраны (BSOD)'; L = 'bad'; E = { Events 'System' 'Microsoft-Windows-WER-SystemErrorReporting' 1001 }; Hint = 'Разбор — BlueScreenView в папке «Диагностика».' },
    @{ T = 'Аппаратные ошибки WHEA'; L = 'bad'; E = { Events 'System' 'Microsoft-Windows-WHEA-Logger' $null | Where-Object { $_.Level -le 3 } }; Hint = 'Часто это разгон, андервольт, нестабильная память или PCIe.' },
    @{ T = 'Внезапные выключения'; L = 'warn'; E = { Events 'System' 'Microsoft-Windows-Kernel-Power' 41 }; Hint = 'Выключение без завершения работы: питание, перегрев, зависание.' },
    @{ T = 'Ошибки дисков'; L = 'bad'; E = { @(Events 'System' 'disk' @(7, 11, 51, 153)) + @(Events 'System' 'Ntfs' @(55, 98)) + @(Events 'System' 'stornvme' @(11)) + @(Events 'System' 'storahci' @(129)) }; Hint = 'Проверь SMART в CrystalDiskInfo, кабели SATA и запусти chkdsk для указанного диска (например chkdsk D: /scan).' },
    @{ T = 'Сбросы видеодрайвера'; L = 'warn'; E = { @(Events 'System' 'Display' 4101) + @(Events 'System' 'nvlddmkm' @(13, 14, 153)) + @(Events 'System' 'amdkmdag' $null | Where-Object { $_.Level -le 2 }) }; Hint = 'Драйвер видеокарты перезапускался: драйвер, разгон или питание.' }
)
$evRows = foreach ($c in $checks) {
    $list = @(& $c.E | Where-Object { $_ } | Sort-Object TimeCreated -Descending)
    if ($list.Count) { Flag $c.L "$($c.T) за 30 дней: $($list.Count). $($c.Hint)" }
    [ordered]@{
        'Событие'   = $c.T
        'За 30 дней' = $(if ($list.Count) { $(if ($c.L -eq 'bad') { '!!' } else { '!' }) + $list.Count } else { '0' })
        'Последнее' = $(if ($list.Count) { $list[0].TimeCreated.ToString('dd.MM.yyyy HH:mm') } else { '' })
        'Подробно'  = $(if ($list.Count) { ($list[0].Message -split "`n")[0].Trim() } else { '' })
    }
}
$apps = @(Events 'Application' 'Application Error' 1000 | ForEach-Object { $_.Properties[0].Value } | Group-Object | Sort-Object Count -Descending | Select-Object -First 8)
Section 'Стабильность за 30 дней' ((Table $evRows) + '<h3>Чаще всего вылетали программы</h3>' + (Table ($apps | ForEach-Object { [ordered]@{ 'Программа' = $_.Name; 'Вылетов' = $_.Count } })))

# --- Устройства ---
$bad = @(Get-PnpDevice -PresentOnly | Where-Object { $_.Status -in 'Error', 'Degraded', 'Unknown' })
if ($bad.Count) { Flag warn "Устройств с ошибками или без драйвера: $($bad.Count)." }
Section 'Устройства с ошибками' (Table ($bad | ForEach-Object { [ordered]@{ 'Устройство' = $(if ($_.FriendlyName) { $_.FriendlyName } else { $_.InstanceId }); 'Класс' = $_.Class; 'Состояние' = "!$($_.Status)"; 'Код' = $_.Problem } }))

# --- Автозагрузка ---
$start = @(Get-CimInstance Win32_StartupCommand | Sort-Object Name)
Section "Автозагрузка · $($start.Count)" ((Table ($start | ForEach-Object { [ordered]@{ 'Программа' = $_.Name; 'Откуда' = $_.Location; 'Команда' = $(if ($_.Command.Length -gt 110) { $_.Command.Substring(0, 110) + '…' } else { $_.Command }) } })) + (Note 'Полный список, включая службы и задачи, — Autoruns в папке «Диагностика».'))

# --- Итог и файл ---
$order = @{ bad = 0; warn = 1; info = 2 }
$sum = if ($flags.Count) {
    '<ul class="sum">' + (($flags | Sort-Object { $order[$_.L] } | ForEach-Object { "<li class=""$($_.L)"">$(HtmlText $_.T)</li>" }) -join '') + '</ul>'
} else { '<p class="okbig">Явных проблем не найдено.</p>' }
$stamp = Get-Date
$title = "Проверка ПК · $env:COMPUTERNAME · $($stamp.ToString('dd.MM.yyyy HH:mm'))"
$css = 'body{font:15px/1.45 "Segoe UI",system-ui,sans-serif;background:#f5f5f1;color:#17263d;max-width:1100px;margin:auto;padding:24px}h1{font-size:28px;margin:0 0 4px}h2{font-size:20px;margin:0 0 10px}h3{font-size:16px;margin:16px 0 6px}section{background:#fff;border:1px solid #dce0e5;border-radius:14px;padding:16px 18px;margin:14px 0;overflow-x:auto}table{border-collapse:collapse;width:100%;font-size:14px}th,td{text-align:left;padding:6px 10px;border-top:1px solid #e6e9ec;vertical-align:top}th{color:#5c6a7c;font-weight:600}.kv th{width:240px}td.warn{background:#fff3df;color:#643713;font-weight:600}td.bad{background:#fde5e1;color:#8c2316;font-weight:700}.muted{color:#5c6a7c;font-size:13px}.sum{padding-left:0;list-style:none}.sum li{padding:8px 12px;border-radius:9px;margin:6px 0}.sum .bad{background:#fde5e1;color:#8c2316}.sum .warn{background:#fff3df;color:#643713}.sum .info{background:#eaf1fb;color:#1b467b}.okbig{background:#e3f4e8;color:#1d6b3a;padding:10px 14px;border-radius:10px;font-weight:600}'
$html = "<!doctype html><html lang=""ru""><head><meta charset=""utf-8""><meta name=""viewport"" content=""width=device-width,initial-scale=1""><title>$(HtmlText $title)</title><style>$css</style></head><body><small class=""muted"">ИГРОВАЯ ПОЛКА · ПРОВЕРКА ПК</small><h1>$(HtmlText $env:COMPUTERNAME)</h1><p class=""muted"">$(HtmlText $stamp.ToString('dd.MM.yyyy HH:mm')) · $(HtmlText $(if ($admin) { 'с правами администратора' } else { 'без прав администратора' }))</p><section><h2>Итог</h2>$sum</section>$($sections -join '')</body></html>"
$file = Join-Path $Out ("$env:COMPUTERNAME $($stamp.ToString('yyyy-MM-dd HHmm')).html")
[IO.File]::WriteAllText($file, $html, (New-Object System.Text.UTF8Encoding $true))
Write-Host "Отчёт: $file"
if (-not $FromShelf) { Start-Process $file }
