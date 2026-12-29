package main

// The PC kit: game runtimes, diagnostic tools and the PC check, gathered in
// <main vault>\_Набор для ПК so it also works from an external drive on
// another computer without the shelf. Every URL here is fixed in the
// program; the UI only names items by ID.

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed kit/check.ps1 kit/install.ps1
var kitFS embed.FS

const kitDir, libDir, progDir, toolDir, ownDir, reportDir = "_Набор для ПК", "Библиотеки", "Программы", "Диагностика", "Свои программы", "Отчёты"

type kitItem struct {
	ID, Group, Title, Note string
	URL, GitHub, Asset     string `json:"-"` // a fixed URL, or the latest GitHub release asset matching the Asset pattern
	Find                   string `json:"-"` // pattern for the newest file on Page; its group 1 fills $1 in URL
	File                   string `json:"-"` // fixed file name for runtimes, used by install.ps1
	Unpack                 string `json:"-"` // ZIP tools are unpacked into this folder
	Kind, Args             string `json:"-"` // how install.ps1 runs it
	Page                   string
	Browser                bool `json:"-"` // the host refuses clients that do not look like a browser
}

var kitItems = []kitItem{
	{ID: "vc2005x86", Group: libDir, Title: "Visual C++ 2005 x86", URL: "https://download.microsoft.com/download/8/B/4/8B42259F-5D70-43F4-AC2E-4B208FD8D66A/vcredist_x86.EXE", File: "vcredist_2005_x86.exe", Kind: "exe", Args: "/q"},
	{ID: "vc2005x64", Group: libDir, Title: "Visual C++ 2005 x64", URL: "https://download.microsoft.com/download/8/B/4/8B42259F-5D70-43F4-AC2E-4B208FD8D66A/vcredist_x64.EXE", File: "vcredist_2005_x64.exe", Kind: "exe", Args: "/q"},
	{ID: "vc2008x86", Group: libDir, Title: "Visual C++ 2008 x86", URL: "https://download.microsoft.com/download/5/D/8/5D8C65CB-C849-4025-8E95-C3966CAFD8AE/vcredist_x86.exe", File: "vcredist_2008_x86.exe", Kind: "exe", Args: "/q"},
	{ID: "vc2008x64", Group: libDir, Title: "Visual C++ 2008 x64", URL: "https://download.microsoft.com/download/5/D/8/5D8C65CB-C849-4025-8E95-C3966CAFD8AE/vcredist_x64.exe", File: "vcredist_2008_x64.exe", Kind: "exe", Args: "/q"},
	{ID: "vc2010x86", Group: libDir, Title: "Visual C++ 2010 x86", URL: "https://download.microsoft.com/download/1/6/5/165255E7-1014-4D0A-B094-B6A430A6BFFC/vcredist_x86.exe", File: "vcredist_2010_x86.exe", Kind: "exe", Args: "/q /norestart"},
	{ID: "vc2010x64", Group: libDir, Title: "Visual C++ 2010 x64", URL: "https://download.microsoft.com/download/1/6/5/165255E7-1014-4D0A-B094-B6A430A6BFFC/vcredist_x64.exe", File: "vcredist_2010_x64.exe", Kind: "exe", Args: "/q /norestart"},
	{ID: "vc2012x86", Group: libDir, Title: "Visual C++ 2012 x86", URL: "https://download.microsoft.com/download/1/6/B/16B06F60-3B20-4FF2-B699-5E9B7962F9AE/VSU_4/vcredist_x86.exe", File: "vcredist_2012_x86.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "vc2012x64", Group: libDir, Title: "Visual C++ 2012 x64", URL: "https://download.microsoft.com/download/1/6/B/16B06F60-3B20-4FF2-B699-5E9B7962F9AE/VSU_4/vcredist_x64.exe", File: "vcredist_2012_x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "vc2013x86", Group: libDir, Title: "Visual C++ 2013 x86", URL: "https://aka.ms/highdpimfc2013x86enu", File: "vcredist_2013_x86.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "vc2013x64", Group: libDir, Title: "Visual C++ 2013 x64", URL: "https://aka.ms/highdpimfc2013x64enu", File: "vcredist_2013_x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "vc2015x86", Group: libDir, Title: "Visual C++ 2015–2022 x86", URL: "https://aka.ms/vs/17/release/vc_redist.x86.exe", File: "vc_redist_2015-2022_x86.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "vc2015x64", Group: libDir, Title: "Visual C++ 2015–2022 x64", Note: "Нужен почти всем современным играм.", URL: "https://aka.ms/vs/17/release/vc_redist.x64.exe", File: "vc_redist_2015-2022_x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "dx2010", Group: libDir, Title: "DirectX 9–11 (июнь 2010)", Note: "Старые библиотеки d3dx9, xinput1_3 и XAudio для игр до 2015 года.", URL: "https://download.microsoft.com/download/8/4/A/84A35BF1-DAFE-4AE8-82AF-AD2AE20B6B14/directx_Jun2010_redist.exe", File: "directx_Jun2010_redist.exe", Kind: "dx"},
	{ID: "netfx3", Group: libDir, Title: ".NET Framework 3.5", Note: "Компонент Windows. Без интернета берётся из образа Windows: положи папку sources\\sxs из ISO той же версии Windows в Библиотеки\\NetFx3 или вставь установочную флешку.", Kind: "dism", Args: "/Online /Enable-Feature /FeatureName:NetFx3 /All /NoRestart /Quiet"},
	{ID: "ndp481", Group: libDir, Title: ".NET Framework 4.8.1", URL: "https://go.microsoft.com/fwlink/?linkid=2203305", File: "ndp481.exe", Kind: "exe", Args: "/q /norestart"},
	{ID: "dotnet6", Group: libDir, Title: ".NET 6 Desktop Runtime x64", Note: "Нужен некоторым лаунчерам и модам (например, tModLoader старых версий).", URL: "https://aka.ms/dotnet/6.0/windowsdesktop-runtime-win-x64.exe", File: "dotnet6-desktop-x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "dotnet8", Group: libDir, Title: ".NET 8 Desktop Runtime x64", URL: "https://aka.ms/dotnet/8.0/windowsdesktop-runtime-win-x64.exe", File: "dotnet8-desktop-x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "dotnet8x86", Group: libDir, Title: ".NET 8 Desktop Runtime x86", URL: "https://aka.ms/dotnet/8.0/windowsdesktop-runtime-win-x86.exe", File: "dotnet8-desktop-x86.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "dotnet9", Group: libDir, Title: ".NET 9 Desktop Runtime x64", URL: "https://aka.ms/dotnet/9.0/windowsdesktop-runtime-win-x64.exe", File: "dotnet9-desktop-x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "dotnet10", Group: libDir, Title: ".NET 10 Desktop Runtime x64", URL: "https://aka.ms/dotnet/10.0/windowsdesktop-runtime-win-x64.exe", File: "dotnet10-desktop-x64.exe", Kind: "exe", Args: "/install /quiet /norestart"},
	{ID: "xna40", Group: libDir, Title: "XNA Framework 4.0", Note: "Terraria, Stardew Valley старых версий и другие игры на XNA.", URL: "https://download.microsoft.com/download/A/C/2/AC2C903B-E6E8-42C2-9FD7-BEBAC362A930/xnafx40_redist.msi", File: "xnafx40_redist.msi", Kind: "msi"},
	{ID: "openal", Group: libDir, Title: "OpenAL", Note: "Звук в части старых игр.", URL: "https://www.openal.org/downloads/oalinst.zip", File: "oalinst.zip", Kind: "zipexe", Args: "/s"},
	{ID: "webview2", Group: libDir, Title: "WebView2 Runtime", Note: "Нужен самой полке и многим лаунчерам. В Windows 11 уже есть.", URL: "https://go.microsoft.com/fwlink/p/?LinkId=2124703", File: "MicrosoftEdgeWebview2Setup.exe", Kind: "exe", Args: "/silent /install"},
	{ID: "physx", Group: libDir, Title: "PhysX Legacy", Note: "Старые игры с PhysX: Mirror's Edge, Batman: Arkham Asylum, Mafia II.", URL: "https://us.download.nvidia.com/Windows/9.13.0604/PhysX-9.13.0604-SystemSoftware-Legacy.msi", File: "PhysX-Legacy.msi", Kind: "msi"},

	{ID: "7zip", Group: progDir, Title: "7-Zip", Note: "Распаковка и проверка архивов модов и игр.", GitHub: "ip7z/7zip", Asset: `7z\d+-x64\.exe`, File: "7-Zip x64.exe", Page: "https://www.7-zip.org/"},
	{ID: "mo2", Group: progDir, Title: "Mod Organizer 2", Note: "Профили модов, в том числе для Skyrim и Fallout.", GitHub: "ModOrganizer2/modorganizer", Asset: `Mod\.Organizer-[\d.]+\.exe`, File: "Mod Organizer 2 Setup.exe", Page: "https://github.com/ModOrganizer2/modorganizer"},
	{ID: "vortex", Group: progDir, Title: "Vortex", Note: "Менеджер Nexus Mods. Скачанные архивы модов тоже сохрани.", GitHub: "Nexus-Mods/Vortex", Asset: `vortex-setup-[\d.]+\.exe`, File: "Vortex Setup.exe", Page: "https://www.nexusmods.com/site/mods/1"},
	{ID: "prism", Group: progDir, Title: "Prism Launcher", Note: "Раздельные сборки Minecraft Java.", GitHub: "PrismLauncher/PrismLauncher", Asset: `PrismLauncher-Windows-MSVC-Setup-[\d.]+\.exe`, File: "Prism Launcher Setup.exe", Page: "https://prismlauncher.org/"},
	{ID: "r2modman", Group: progDir, Title: "r2modman", Note: "Профили модов игр с Thunderstore.", GitHub: "ebkr/r2modmanPlus", Asset: `r2modman-Setup-[\d.]+\.exe`, File: "r2modman Setup.exe", Page: "https://r2modman.com/"},
	{ID: "java21", Group: progDir, Title: "Java 21 (Temurin)", Note: "Minecraft 1.20.5 и новее, современные серверы и модпаки.", GitHub: "adoptium/temurin21-binaries", Asset: `OpenJDK21U-jre_x64_windows_hotspot_[\w.]+\.msi`, File: "Java 21 Temurin.msi", Page: "https://adoptium.net/"},
	{ID: "java8", Group: progDir, Title: "Java 8 (Temurin)", Note: "Minecraft 1.16 и старше, старые модпаки на Forge.", GitHub: "adoptium/temurin8-binaries", Asset: `OpenJDK8U-jre_x64_windows_hotspot_\w+\.msi`, File: "Java 8 Temurin.msi", Page: "https://adoptium.net/"},

	{ID: "hwinfo", Group: toolDir, Title: "HWiNFO", Note: "Всё о железе и все датчики: температуры, вентиляторы, напряжения. Режим Sensors.", URL: "https://sourceforge.net/projects/hwinfo/files/latest/download", Unpack: "HWiNFO", Page: "https://www.hwinfo.com/"},
	{ID: "lhm", Group: toolDir, Title: "LibreHardwareMonitor", Note: "Датчики в реальном времени. Отчёт «Проверка ПК» берёт температуры через него.", GitHub: "LibreHardwareMonitor/LibreHardwareMonitor", Asset: `LibreHardwareMonitor\.zip`, Unpack: "LibreHardwareMonitor", Page: "https://github.com/LibreHardwareMonitor/LibreHardwareMonitor"},
	{ID: "pawnio", Group: toolDir, Title: "PawnIO", Note: "Драйвер для чтения температуры CPU и вентиляторов платы в LibreHardwareMonitor. Установи один раз.", GitHub: "namazso/PawnIO.Setup", Asset: `PawnIO_setup\.exe`, File: "PawnIO_setup.exe", Page: "https://pawnio.eu/"},
	{ID: "cdi", Group: toolDir, Title: "CrystalDiskInfo", Note: "Здоровье дисков по SMART: износ SSD, переназначенные сектора HDD.", URL: "https://sourceforge.net/projects/crystaldiskinfo/files/latest/download", Unpack: "CrystalDiskInfo", Page: "https://crystalmark.info/en/software/crystaldiskinfo/"},
	{ID: "cdm", Group: toolDir, Title: "CrystalDiskMark", Note: "Скорость дисков. Сравни с заявленной.", URL: "https://sourceforge.net/projects/crystaldiskmark/files/latest/download", Unpack: "CrystalDiskMark", Page: "https://crystalmark.info/en/software/crystaldiskmark/"},
	{ID: "occt", Group: toolDir, Title: "OCCT", Note: "Стресс-тест CPU, памяти, видеокарты и блока питания с графиками температур.", URL: "https://www.ocbase.com/download/edition:Personal/os:Windows", File: "OCCT.exe", Page: "https://www.ocbase.com/"},
	{ID: "bsv", Group: toolDir, Title: "BlueScreenView", Note: "Разбор синих экранов: какой драйвер упал.", URL: "https://www.nirsoft.net/utils/bluescreenview-x64.zip", Unpack: "BlueScreenView", Page: "https://www.nirsoft.net/utils/blue_screen_view.html"},
	{ID: "autoruns", Group: toolDir, Title: "Autoruns", Note: "Всё, что запускается вместе с Windows: программы, службы, задачи.", URL: "https://download.sysinternals.com/files/Autoruns.zip", Unpack: "Autoruns", Page: "https://learn.microsoft.com/sysinternals/downloads/autoruns"},
	{ID: "victoria", Group: toolDir, Title: "Victoria", Note: "Проверка поверхности HDD и SMART, медленные и битые сектора.", URL: "https://hdd.by/Victoria/Victoria537.zip", Unpack: "Victoria", Browser: true, Page: "https://hdd.by/victoria/"},
	{ID: "cpuz", Group: toolDir, Title: "CPU-Z", Note: "Процессор, память и тайминги.", Page: "https://www.cpuid.com/softwares/cpu-z.html", Find: `/downloads/cpu-z/(cpu-z_[\d.]+-en\.zip)`, URL: "https://download.cpuid.com/cpu-z/$1", Unpack: "CPU-Z"},
	{ID: "hwmonitor", Group: toolDir, Title: "HWMonitor", Note: "Простой монитор температур и напряжений.", Page: "https://www.cpuid.com/softwares/hwmonitor.html", Find: `/downloads/hwmonitor/(hwmonitor_[\d.]+\.zip)`, URL: "https://download.cpuid.com/hwmonitor/$1", Unpack: "HWMonitor"},
	{ID: "prime95", Group: toolDir, Title: "Prime95", Note: "Стресс-тест процессора: «Torture test» → Small FFTs греет сильнее всего. Ошибки пишет в results.txt.", Page: "https://www.mersenne.org/download/", Find: `download\.mersenne\.ca/gimps/(v\d+/[\d.]+/p95v\d+b\d+\.win64\.zip)`, URL: "https://www.mersenne.org/download/software/$1", Unpack: "Prime95"},
	{ID: "furmark", Group: toolDir, Title: "FurMark", Note: "Прогрев видеокарты. На ноутбуке с двумя видеокартами выбирай дискретную. Внутри есть GPU-Z.", Page: "https://www.geeks3d.com/furmark/downloads/", Find: `/dl/show/(\d+)`, URL: "https://www.geeks3d.com/dl/get/$1", Unpack: "FurMark", Browser: true},
	{ID: "smartmontools", Group: toolDir, Title: "smartmontools", Note: "smartctl: полный SMART и журналы ошибок дисков, в том числе внешних USB. Самотест: smartctl -t short.", GitHub: "smartmontools/smartmontools", Asset: `smartmontools-[\d.]+\.win32-setup\.exe`, File: "smartmontools setup.exe", Page: "https://www.smartmontools.org/"},

	{ID: "gpuz", Group: "Ссылки", Title: "GPU-Z", Note: "Видеокарта: шина, память, датчики. Сайт выдаёт файл только через браузер.", Page: "https://www.techpowerup.com/gpuz/"},
	{ID: "memtest86", Group: "Ссылки", Title: "MemTest86", Note: "Проверка памяти с загрузочной флешки. Сайт выдаёт файл только через браузер.", Page: "https://www.memtest86.com/"},
}

func kitByID(id string) (kitItem, bool) {
	for _, it := range kitItems {
		if it.ID == id {
			return it, true
		}
	}
	return kitItem{}, false
}

// What was downloaded, kept in kit.json inside the kit folder.
type kitEntry struct {
	Source, Name, Hash, ETag, Modified string
	Size, Date                         int64
}
type kitManifest map[string]kitEntry

func readManifest(dir string) kitManifest {
	m := kitManifest{}
	if data, e := os.ReadFile(filepath.Join(dir, "kit.json")); e == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}
func writeManifest(dir string, m kitManifest) error {
	data, e := json.MarshalIndent(m, "", "  ")
	if e != nil {
		return e
	}
	tmp := filepath.Join(dir, ".kit.json.tmp")
	if e = os.WriteFile(tmp, data, 0644); e != nil {
		return e
	}
	return os.Rename(tmp, filepath.Join(dir, "kit.json"))
}

// target is where an item lives once downloaded.
func (it kitItem) target(dir string) string {
	if it.Unpack != "" {
		return filepath.Join(dir, it.Group, it.Unpack)
	}
	if it.File != "" {
		return filepath.Join(dir, it.Group, it.File)
	}
	return ""
}

func githubAsset(ctx context.Context, c *http.Client, repo, asset string) (string, error) {
	want := regexp.MustCompile("^(?:" + asset + ")$")
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, e := c.Do(req)
	if e != nil {
		return "", errors.New("GitHub недоступен.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("GitHub вернул HTTP %d.", res.StatusCode)
	}
	var rel struct {
		Assets []struct {
			Name string
			URL  string `json:"browser_download_url"`
		}
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&rel); e != nil {
		return "", e
	}
	for _, a := range rel.Assets {
		if want.MatchString(a.Name) && strings.HasPrefix(a.URL, "https://github.com/"+repo+"/releases/download/") && validSource(a.URL) {
			return a.URL, nil
		}
	}
	return "", errors.New("В последнем выпуске нет нужного файла.")
}

// pageFile finds the newest file named on the program's own page; the
// first match is the current version on every page used here.
func pageFile(ctx context.Context, c *http.Client, it kitItem) (string, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", it.Page, nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("User-Agent", browserAgent)
	res, e := c.Do(req)
	if e != nil {
		return "", errors.New(it.Title + ": сайт недоступен.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("%s: сайт вернул HTTP %d.", it.Title, res.StatusCode)
	}
	page, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if e != nil {
		return "", e
	}
	m := regexp.MustCompile(it.Find).FindSubmatch(page)
	if m == nil {
		return "", errors.New(it.Title + ": на сайте не нашлась ссылка на файл.")
	}
	return strings.Replace(it.URL, "$1", string(m[1]), 1), nil
}

const browserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64)"

var kitName = regexp.MustCompile(`^[\pL\pN ._()+-]{1,120}$`)

// kitFetch downloads one item unless the source still points at the same
// file. The final URL of a redirect names the version on every host used
// here, so an unchanged URL means an unchanged file.
func kitFetch(ctx context.Context, c *http.Client, it kitItem, dir string, prev kitEntry, report progress) (kitEntry, bool, error) {
	src, resolved := it.URL, it.GitHub != "" || it.Find != ""
	if it.GitHub != "" {
		u, e := githubAsset(ctx, c, it.GitHub, it.Asset)
		if e != nil {
			return prev, false, e
		}
		src = u
	} else if it.Find != "" {
		u, e := pageFile(ctx, c, it)
		if e != nil {
			return prev, false, e
		}
		src = u
	}
	target := it.target(dir)
	_, statErr := os.Stat(target)
	have := statErr == nil && prev.Source != ""
	if have && resolved && prev.Source == src {
		return prev, false, nil
	}
	req, e := http.NewRequestWithContext(ctx, "GET", src, nil)
	if e != nil {
		return prev, false, e
	}
	if it.Browser {
		req.Header.Set("User-Agent", browserAgent)
	}
	if have && prev.ETag != "" {
		req.Header.Set("If-None-Match", prev.ETag)
	} else if have && prev.Modified != "" {
		req.Header.Set("If-Modified-Since", prev.Modified)
	}
	report("Проверяю "+it.Title, 0, 0)
	res, e := c.Do(req)
	if e != nil {
		return prev, false, errors.New(it.Title + ": источник недоступен.")
	}
	defer res.Body.Close()
	final := res.Request.URL.Path // mirrors differ by host, the path names the version
	if have && (res.StatusCode == 304 || prev.Source == final) {
		return prev, false, nil
	}
	if res.StatusCode != 200 {
		return prev, false, fmt.Errorf("%s: источник вернул HTTP %d.", it.Title, res.StatusCode)
	}
	body := bufio.NewReader(res.Body)
	head, _ := body.Peek(512)
	name, e := filename(res, head)
	if e != nil {
		return prev, false, fmt.Errorf("%s: %s", it.Title, e.Error())
	}
	if it.File != "" {
		name = it.File
	}
	if !kitName.MatchString(name) {
		return prev, false, errors.New(it.Title + ": недопустимое имя файла.")
	}
	group := filepath.Join(dir, it.Group)
	if e = os.MkdirAll(group, 0755); e != nil {
		return prev, false, e
	}
	if e = space(group, max(0, res.ContentLength)); e != nil {
		return prev, false, e
	}
	part, e := os.CreateTemp(group, ".shelf-kit-*.part")
	if e != nil {
		return prev, false, e
	}
	defer os.Remove(part.Name())
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(part, h, &counter{ctx: ctx, phase: "Скачиваю " + it.Title, total: res.ContentLength, report: report}), io.LimitReader(body, 4<<30))
	if ce := part.Close(); e == nil {
		e = ce
	}
	if e != nil || res.ContentLength >= 0 && n != res.ContentLength || n == 0 {
		return prev, false, errors.New(it.Title + ": загрузка прервалась.")
	}
	entry := kitEntry{Source: final, Name: name, Hash: fmt.Sprintf("%x", h.Sum(nil)), ETag: res.Header.Get("ETag"), Modified: res.Header.Get("Last-Modified"), Size: n, Date: time.Now().Unix()}
	if resolved {
		entry.Source = src
	}
	_ = internetOrigin(part.Name()) // exFAT has no place for the mark
	if it.Unpack == "" {
		os.Remove(target)
		return entry, true, os.Rename(part.Name(), target)
	}
	z, e := zip.OpenReader(part.Name())
	if e != nil {
		return prev, false, errors.New(it.Title + ": архив повреждён.")
	}
	stage, e := extractZip(ctx, &z.Reader, group, false, report, func(int64) bool { return true })
	z.Close()
	if e != nil {
		return prev, false, e
	}
	defer os.RemoveAll(stage)
	// Archives with a single top folder are moved up one level.
	from := stage
	if entries, _ := os.ReadDir(stage); len(entries) == 1 && entries[0].IsDir() {
		from = filepath.Join(stage, entries[0].Name())
	}
	old := target + ".shelf-old"
	os.RemoveAll(old)
	if _, e := os.Stat(target); e == nil {
		if e = os.Rename(target, old); e != nil {
			return prev, false, errors.New(it.Title + ": закрой программу и повтори обновление.")
		}
	}
	if e = os.Rename(from, target); e != nil {
		os.Rename(old, target)
		return prev, false, e
	}
	os.RemoveAll(old)
	return entry, true, nil
}

// writeScripts puts the launchers next to the downloads. Scripts are UTF-8
// with BOM, which Windows PowerShell 5.1 needs for Cyrillic text.
func writeScripts(dir string) error {
	check, _ := kitFS.ReadFile("kit/check.ps1")
	install, _ := kitFS.ReadFile("kit/install.ps1")
	var lines []string
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	for _, it := range kitItems {
		if it.Group == libDir && it.Kind != "" {
			lines = append(lines, "    @("+quote(it.Title)+", "+quote(it.File)+", "+quote(it.Kind)+", "+quote(it.Args)+")")
		}
	}
	install = []byte(strings.Replace(string(install), "#ITEMS#", strings.Join(lines, ",\r\n"), 1))
	files := map[string][]byte{
		filepath.Join(dir, "check.ps1"):                            check,
		filepath.Join(dir, "Проверка ПК.cmd"):                      []byte("@echo off\r\npowershell -NoProfile -ExecutionPolicy Bypass -File \"%~dp0check.ps1\"\r\n"),
		filepath.Join(dir, libDir, "install.ps1"):                  install,
		filepath.Join(dir, libDir, "NetFx3", "Сюда папку sxs.txt"): []byte("\xef\xbb\xbfДля установки .NET Framework 3.5 без интернета скопируй сюда содержимое папки sources\\sxs\r\nиз образа (ISO) той же версии Windows, что стоит на компьютере.\r\nХватит одного файла microsoft-windows-netfx3-ondemand-package~...~amd64~~.cab.\r\nБез этой папки установщик возьмёт файлы с установочной флешки Windows или из интернета.\r\n"),
		filepath.Join(dir, ownDir, "Сюда свои установщики.txt"):    []byte("\xef\xbb\xbfСюда клади свои установщики и переносные программы: они переедут вместе с набором\r\nна внешний диск и будут видны в полке на вкладке «Для ПК».\r\n"),
		filepath.Join(dir, libDir, "Установить всё.cmd"):           []byte("@echo off\r\npowershell -NoProfile -ExecutionPolicy Bypass -File \"%~dp0install.ps1\"\r\n"),
	}
	for p, data := range files {
		if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			return e
		}
		if e := os.WriteFile(p, data, 0644); e != nil {
			return e
		}
	}
	return nil
}

type kitState struct {
	ID   string
	Have bool
	Name string
	Size int64
	Date int64
}
type reportFile struct {
	Name string
	Dir  int
	Mod  int64
	Size int64
}
type ownItem struct {
	Name string
	Dir  bool
	Size int64
}
type kitInfo struct {
	Own     []ownItem
	Dir     string
	DirErr  string
	Items   []kitItem
	State   []kitState
	Reports []reportFile
}

func reportDirs(a *launcher, st settings) []string {
	dirs := []string{"", filepath.Join(a.dir, reportDir)}
	if vaultReady(st.main()) == nil {
		dirs[0] = filepath.Join(st.main(), kitDir, reportDir)
	}
	return dirs
}
func listReports(dirs []string) []reportFile {
	var out []reportFile
	for i, d := range dirs {
		if d == "" {
			continue
		}
		entries, _ := os.ReadDir(d)
		for _, x := range entries {
			if x.IsDir() || !strings.EqualFold(filepath.Ext(x.Name()), ".html") {
				continue
			}
			if info, e := x.Info(); e == nil {
				out = append(out, reportFile{x.Name(), i, info.ModTime().Unix(), info.Size()})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mod > out[j].Mod })
	return out
}

func collectKit(a *launcher, st settings) kitInfo {
	info := kitInfo{Items: kitItems}
	if e := vaultReady(st.main()); e != nil {
		info.DirErr = e.Error()
	} else {
		info.Dir = filepath.Join(st.main(), kitDir)
		m := readManifest(info.Dir)
		for _, it := range kitItems {
			s := kitState{ID: it.ID}
			if t := it.target(info.Dir); t != "" {
				if _, e := os.Stat(t); e == nil {
					s.Have = true
					p := m[it.ID]
					s.Name, s.Size, s.Date = p.Name, p.Size, p.Date
				}
			}
			info.State = append(info.State, s)
		}
		entries, _ := os.ReadDir(filepath.Join(info.Dir, ownDir))
		for _, d := range entries {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "Сюда свои установщики.txt" {
				continue
			}
			o := ownItem{Name: d.Name(), Dir: d.IsDir()}
			if o.Dir {
				st, _ := dirStat(context.Background(), filepath.Join(info.Dir, ownDir, d.Name()))
				o.Size = st.Size
			} else if fi, e := d.Info(); e == nil {
				o.Size = fi.Size()
			}
			info.Own = append(info.Own, o)
		}
	}
	info.Reports = listReports(reportDirs(a, st))
	return info
}

// kitDownload fetches the given items, or every downloadable one.
func kitDownload(ctx context.Context, a *launcher, st settings, ids []string, update bool, report progress) (string, error) {
	if e := vaultReady(st.main()); e != nil {
		return "", e
	}
	dir := filepath.Join(st.main(), kitDir)
	if e := os.MkdirAll(dir, 0755); e != nil {
		return "", e
	}
	if e := writeScripts(dir); e != nil {
		return "", e
	}
	// Leftovers of a download cut short by closing the shelf.
	for _, g := range []string{libDir, progDir, toolDir} {
		parts, _ := filepath.Glob(filepath.Join(dir, g, ".shelf-kit-*.part"))
		for _, p := range parts {
			os.Remove(p)
		}
	}
	m := readManifest(dir)
	var todo []kitItem
	for _, it := range kitItems {
		if it.URL == "" && it.GitHub == "" {
			continue
		}
		if len(ids) > 0 && !contains1(ids, it.ID) {
			continue
		}
		if _, e := os.Stat(it.target(dir)); e == nil && !update && len(ids) != 1 {
			continue
		}
		todo = append(todo, it)
	}
	got, same, failed := 0, 0, []string{}
	for i, it := range todo {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		step := func(s string, n, t int64) { report(fmt.Sprintf("%d/%d · %s", i+1, len(todo), s), n, t) }
		entry, changed, e := kitFetch(ctx, client, it, dir, m[it.ID], step)
		if e != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			failed = append(failed, it.Title)
			continue
		}
		m[it.ID] = entry
		if changed {
			got++
		} else {
			same++
		}
		_ = writeManifest(dir, m)
	}
	msg := fmt.Sprintf("Скачано — %d, без изменений — %d.", got, same)
	if len(todo) == 0 {
		msg = "Всё уже скачано. Для новых версий нажми «Проверить обновления»."
	}
	if len(failed) > 0 {
		msg += " Не удалось: " + strings.Join(failed, ", ") + "."
	}
	return msg + " Папка: " + dir, nil
}

// kitGroup lists the downloadable items of one group.
func kitGroup(group string) []string {
	var ids []string
	for _, it := range kitItems {
		if it.Group == group && (it.URL != "" || it.GitHub != "") {
			ids = append(ids, it.ID)
		}
	}
	return ids
}
func contains1(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// runCheck runs check.ps1, waits for it and returns the new report.
func runCheck(ctx context.Context, a *launcher, st settings, admin bool, report progress) (string, error) {
	dirs := reportDirs(a, st)
	out, script, lhm := dirs[1], filepath.Join(a.dir, "check.ps1"), ""
	if dirs[0] != "" {
		kit := filepath.Join(st.main(), kitDir)
		if e := writeScripts(kit); e == nil {
			out, script, lhm = dirs[0], filepath.Join(kit, "check.ps1"), filepath.Join(kit, toolDir, "LibreHardwareMonitor")
		}
	}
	if out == dirs[1] {
		data, _ := kitFS.ReadFile("kit/check.ps1")
		if e := os.WriteFile(script, data, 0644); e != nil {
			return "", e
		}
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		return "", e
	}
	args := `-NoProfile -ExecutionPolicy Bypass -File "` + script + `" -Out "` + out + `" -FromShelf`
	if lhm != "" {
		args += ` -Lhm "` + lhm + `"`
	}
	if !admin {
		args += " -NoAdmin"
	}
	report(map[bool]string{true: "Подтверди запуск от администратора и подожди до минуты…", false: "Собираю данные, это займёт до минуты…"}[admin], 0, 0)
	start := time.Now().Add(-2 * time.Second)
	if e := runPowerShell(ctx, args, admin, true); e != nil {
		return "", e
	}
	var newest string
	var when time.Time
	entries, _ := os.ReadDir(out)
	for _, x := range entries {
		info, e := x.Info()
		if e == nil && !x.IsDir() && strings.HasSuffix(x.Name(), ".html") && !strings.Contains(x.Name(), "батарея") && info.ModTime().After(start) && info.ModTime().After(when) {
			newest, when = filepath.Join(out, x.Name()), info.ModTime()
		}
	}
	if newest == "" {
		return "", errors.New("Отчёт не создан. Запусти «Проверка ПК.cmd» в папке набора вручную, чтобы увидеть ошибку.")
	}
	_ = openFolder(newest)
	return newest, nil
}

func openReport(a *launcher, st settings, name string, dir int) error {
	dirs := reportDirs(a, st)
	if dir < 0 || dir >= len(dirs) || dirs[dir] == "" || !kitName.MatchString(name) || !strings.EqualFold(path.Ext(name), ".html") {
		return errors.New("Отчёт не найден.")
	}
	p := filepath.Join(dirs[dir], name)
	if _, e := os.Stat(p); e != nil {
		return errors.New("Отчёт не найден.")
	}
	return openFolder(p)
}

func kitInstall(ctx context.Context, st settings) error {
	if e := vaultReady(st.main()); e != nil {
		return e
	}
	dir := filepath.Join(st.main(), kitDir)
	if e := writeScripts(dir); e != nil {
		return e
	}
	return runPowerShell(ctx, `-NoProfile -ExecutionPolicy Bypass -File "`+filepath.Join(dir, libDir, "install.ps1")+`"`, true, false)
}

// kitOwn copies a folder of the user's own installers into the kit.
func kitOwn(ctx context.Context, st settings, report progress) (string, error) {
	if e := vaultReady(st.main()); e != nil {
		return "", e
	}
	src, e := pickFolder("Выбери папку со своими установщиками. Она будет скопирована в набор, оригинал останется на месте.")
	if e != nil {
		return "", e
	}
	dir := filepath.Join(st.main(), kitDir)
	if e = writeScripts(dir); e != nil {
		return "", e
	}
	dest := filepath.Join(dir, ownDir, filepath.Base(src))
	if e = copyTree(ctx, src, dest, report, nil); e != nil {
		return "", e
	}
	return "Скопировано в " + dest + ". Оригинал можно удалить, если он больше не нужен.", nil
}

// kitCopy copies the whole kit, own programs and reports included, to another vault.
func kitCopy(ctx context.Context, a *launcher, st settings, in command, report progress) (string, error) {
	if e := vaultReady(st.main()); e != nil {
		return "", e
	}
	src := filepath.Join(st.main(), kitDir)
	if _, e := os.Stat(src); e != nil {
		return "", errors.New("Набор ещё не собран.")
	}
	vault, e := a.target(st, in)
	if e != nil {
		return "", e
	}
	if strings.EqualFold(filepath.Clean(vault), filepath.Clean(st.main())) {
		return "", errors.New("Это основное хранилище, набор уже в нём.")
	}
	dest := filepath.Join(vault, kitDir)
	if _, e := os.Stat(dest); e == nil {
		return "", errors.New("В " + vault + " набор уже есть. Сделай это хранилище основным или удали там папку «" + kitDir + "».")
	}
	if e = copyTree(ctx, src, dest, report, nil); e != nil {
		return "", e
	}
	return "Набор скопирован в " + dest + ". Сделай это хранилище основным в «Хранилищах», чтобы набор и загрузки брались оттуда.", nil
}
