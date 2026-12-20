package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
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
func pickExe(root string) (string, error) {
	var file [32768]uint16
	filter := syscall.StringToUTF16("EXE (*.exe)|*.exe|")
	for i, v := range filter {
		if v == '|' {
			filter[i] = 0
		}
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
	}{Owner: owner.Load(), Filter: &filter[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), Dir: wide(root), Title: wide("Выбери EXE игры внутри выбранной папки"), Flags: 0x80000 | 0x1000 | 0x800 | 8}
	f.Size = uint32(unsafe.Sizeof(f))
	ok, _, _ := windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&f)))
	if ok == 0 {
		return "", canceled
	}
	return windows.UTF16ToString(file[:]), nil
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
