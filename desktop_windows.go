package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user  = windows.NewLazySystemDLL("user32.dll")
	shell = windows.NewLazySystemDLL("shell32.dll")
	ole   = windows.NewLazySystemDLL("ole32.dll")
	owner atomic.Uintptr
)

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func box(message string, flags uintptr) uintptr {
	t, c := wide(message), wide("Игровая полка")
	result, _, _ := user.NewProc("MessageBoxW").Call(owner.Load(), uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags|0x10000)
	runtime.KeepAlive(t)
	runtime.KeepAlive(c)
	return result
}
func confirm(s string) bool { return box(s, 0x24|0x100) == 6 }
func notify(s string)       { box(s, 0x10) }
func showWindow(dir, url string) error {
	if v, e := webviewloader.GetInstalledVersion(); e != nil || v == "" {
		return errors.New("Установи Microsoft Edge WebView2 Runtime и заново открой приложение.")
	}
	user.NewProc("SetProcessDPIAware").Call()
	w, _, _ := user.NewProc("GetSystemMetrics").Call(0)
	h, _, _ := user.NewProc("GetSystemMetrics").Call(1)
	view := webview.NewWithOptions(webview.WebViewOptions{DataPath: filepath.Join(dir, "WebView2"), AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: "Игровая полка", Width: min(1230, uint(w)*9/10), Height: min(840, uint(h)*9/10), Center: true}})
	if view == nil {
		return errors.New("Не удалось открыть WebView2.")
	}
	owner.Store(uintptr(view.Window()))
	view.SetSize(540, 430, webview.HintMin)
	view.Navigate(url)
	view.Run()
	return nil
}
func pickFolder(title string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if hr > 1 {
		return "", errors.New("Не удалось открыть выбор папки.")
	}
	defer ole.NewProc("CoUninitialize").Call()
	var name, path [260]uint16
	info := struct {
		Owner, Root     uintptr
		Name, Title     *uint16
		Flags           uint32
		Callback, Param uintptr
		Image           int32
	}{Owner: owner.Load(), Name: &name[0], Title: wide(title), Flags: 0x51}
	pid, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if pid == 0 {
		return "", canceled
	}
	defer ole.NewProc("CoTaskMemFree").Call(pid)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pid, uintptr(unsafe.Pointer(&path[0])))
	if ok == 0 {
		return "", errors.New("Выбери обычную локальную папку.")
	}
	root := windows.UTF16ToString(path[:])
	if !localDir(root) {
		return "", errors.New("Выбери папку на локальном диске.")
	}
	return root, nil
}
func openDialog(root, title, filterSpec string, multi bool) ([]string, error) {
	file := make([]uint16, 65536)
	filter := syscall.StringToUTF16(filterSpec)
	for i, v := range filter {
		if v == '|' {
			filter[i] = 0
		}
	}
	flags := uint32(0x80000 | 0x1000 | 0x800 | 8)
	if multi {
		flags |= 0x200
	}
	var dir *uint16
	if root != "" {
		dir = wide(root)
	}
	f := struct {
		Size                           uint32
		Owner, Instance                uintptr
		Filter, Custom                 *uint16
		MaxCustom, FilterIndex         uint32
		File                           *uint16
		MaxFile                        uint32
		FileTitle                      *uint16
		MaxFileTitle                   uint32
		Dir, Title                     *uint16
		Flags                          uint32
		Offset, Extension              uint16
		DefaultExt                     *uint16
		Data, Hook, Template, Reserved uintptr
		DWReserved, FlagsEx            uint32
	}{Owner: owner.Load(), Filter: &filter[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), Dir: dir, Title: wide(title), Flags: flags}
	f.Size = uint32(unsafe.Sizeof(f))
	ok, _, _ := windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&f)))
	if ok == 0 {
		return nil, canceled
	}
	// Multi-select returns the folder, then each name, separated by NUL.
	var parts []string
	for start, i := 0, 0; i < len(file); i++ {
		if file[i] == 0 {
			if i == start {
				break
			}
			parts = append(parts, windows.UTF16ToString(file[start:i]))
			start = i + 1
		}
	}
	if len(parts) <= 1 {
		return parts, nil
	}
	out := make([]string, 0, len(parts)-1)
	for _, n := range parts[1:] {
		out = append(out, filepath.Join(parts[0], n))
	}
	return out, nil
}
func pickExe(root string) (string, error) {
	files, e := openDialog(root, "Выбери EXE игры внутри выбранной папки", "EXE (*.exe)|*.exe|", false)
	if e != nil || len(files) == 0 {
		return "", canceled
	}
	return files[0], nil
}
func pickFiles(title string) ([]string, error) {
	return openDialog("", title, "Архивы и моды|*.zip;*.7z;*.rar;*.jar;*.tmod;*.pak;*.esp;*.esm;*.esl;*.mrpack;*.dll|Все файлы|*.*|", true)
}
func freeBytes(dir string) (uint64, error) {
	var n uint64
	e := windows.GetDiskFreeSpaceEx(wide(dir), &n, nil, nil)
	return n, e
}
func linkLike(path string) bool {
	info, e := os.Lstat(path)
	if e != nil {
		return true
	}
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func localDir(dir string) bool {
	if !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		return false
	}
	typ := windows.GetDriveType(wide(filepath.VolumeName(dir) + "\\"))
	return typ == windows.DRIVE_FIXED || typ == windows.DRIVE_REMOVABLE
}
func shellOpen(target, dir string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if hr <= 1 {
		defer ole.NewProc("CoUninitialize").Call()
	}
	var cwd *uint16
	if dir != "" {
		cwd = wide(dir)
	}
	return windows.ShellExecute(windows.Handle(owner.Load()), wide("open"), wide(target), nil, cwd, 1)
}
func openSteam(id string) error {
	if e := shellOpen("steam://run/"+id, ""); e != nil {
		return errors.New("Не удалось открыть Steam. Проверь, установлен ли клиент.")
	}
	return nil
}
func openFolder(path string) error { return shellOpen(path, "") }
func launchGame(path string) error { return shellOpen(path, filepath.Dir(path)) }
func openEpic(app string) error {
	if !validEpic.MatchString(app) {
		return errors.New("Некорректный идентификатор Epic.")
	}
	if e := shellOpen("com.epicgames.launcher://apps/"+app+"?action=launch&silent=true", ""); e != nil {
		return errors.New("Не удалось открыть Epic Games Launcher.")
	}
	return nil
}

// runPowerShell starts Windows PowerShell, elevated when admin is set, and
// optionally waits up to 10 minutes for it to finish.
func runPowerShell(ctx context.Context, args string, admin, wait bool) error {
	verb, show := "open", int32(1)
	if admin {
		verb = "runas"
	}
	if wait {
		show = 7 // minimized, without taking focus
	}
	info := struct {
		Size, Mask              uint32
		Hwnd                    uintptr
		Verb, File, Params, Dir *uint16
		Show                    int32
		InstApp, IDList         uintptr
		Class                   *uint16
		KeyClass                uintptr
		HotKey                  uint32
		IconOrMonitor           uintptr
		Process                 windows.Handle
	}{Mask: 0x40 | 0x100, Hwnd: owner.Load(), Verb: wide(verb), File: wide("powershell.exe"), Params: wide(args), Show: show}
	info.Size = uint32(unsafe.Sizeof(info))
	runtime.LockOSThread()
	ok, _, err := shell.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	runtime.UnlockOSThread()
	if ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("Запуск от администратора отменён.")
		}
		return errors.New("Не удалось запустить PowerShell.")
	}
	if info.Process == 0 {
		return nil
	}
	defer windows.CloseHandle(info.Process)
	if !wait {
		return nil
	}
	for i := 0; i < 1200; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ev, _ := windows.WaitForSingleObject(info.Process, 500); ev == windows.WAIT_OBJECT_0 {
			return nil
		}
	}
	return errors.New("Проверка идёт слишком долго.")
}

// launchTracked starts the EXE and returns a function that waits for it.
func launchTracked(path string) (func(), error) {
	info := struct {
		Size, Mask              uint32
		Hwnd                    uintptr
		Verb, File, Params, Dir *uint16
		Show                    int32
		InstApp, IDList         uintptr
		Class                   *uint16
		KeyClass                uintptr
		HotKey                  uint32
		IconOrMonitor           uintptr
		Process                 windows.Handle
	}{Mask: 0x40 | 0x100, Hwnd: owner.Load(), Verb: wide("open"), File: wide(path), Dir: wide(filepath.Dir(path)), Show: 1}
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, err := shell.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return nil, err
	}
	if info.Process == 0 {
		return func() {}, nil
	}
	return func() {
		windows.WaitForSingleObject(info.Process, windows.INFINITE)
		windows.CloseHandle(info.Process)
	}, nil
}
func steamRoot() string {
	k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if e != nil {
		return ""
	}
	defer k.Close()
	p, _, e := k.GetStringValue("SteamPath")
	if e != nil || p == "" {
		return ""
	}
	return filepath.Clean(filepath.FromSlash(p))
}
func gogGames(ctx context.Context) []found {
	var out []found
	for _, path := range []string{`SOFTWARE\WOW6432Node\GOG.com\Games`, `SOFTWARE\GOG.com\Games`} {
		k, e := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if e != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			if ctx.Err() != nil {
				return out
			}
			g, e := registry.OpenKey(registry.LOCAL_MACHINE, path+`\`+n, registry.QUERY_VALUE)
			if e != nil {
				continue
			}
			get := func(v string) string { s, _, _ := g.GetStringValue(v); return s }
			name, root, exe, dep := get("gameName"), filepath.Clean(get("path")), get("exe"), get("dependsOn")
			g.Close()
			if name == "" || dep != "" || root == "." {
				continue
			}
			if info, e := os.Stat(root); e != nil || !info.IsDir() {
				continue
			}
			rel, e := filepath.Rel(root, filepath.Clean(exe))
			if e != nil || !filepath.IsLocal(rel) || !strings.EqualFold(filepath.Ext(rel), ".exe") {
				rel = findExe(ctx, root, name)
			}
			out = append(out, found{Name: name, Store: "gog", Root: root, EXE: rel})
		}
	}
	return out
}
func userPlaces() savePlaces {
	get := func(id *windows.KNOWNFOLDERID) string { p, _ := windows.KnownFolderPath(id, 0); return p }
	return savePlaces{Documents: get(windows.FOLDERID_Documents), SavedGames: get(windows.FOLDERID_SavedGames), Roaming: get(windows.FOLDERID_RoamingAppData),
		Local: get(windows.FOLDERID_LocalAppData), LocalLow: get(windows.FOLDERID_LocalAppDataLow), Home: get(windows.FOLDERID_Profile), Steam: steamRoot()}
}
func copyOrigin(src, dst string) error {
	data, e := os.ReadFile(src + ":Zone.Identifier")
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	return os.WriteFile(dst+":Zone.Identifier", data, 0600)
}
func internetOrigin(path string) error {
	if e := os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0600); e != nil {
		return errors.New("Для загруженных файлов выбери диск NTFS с поддержкой меток Windows.")
	}
	return nil
}
