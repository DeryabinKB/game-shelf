// The Windows launcher serves only the embedded UI, on loopback. Paths and
// executable names come from native pickers, never from HTTP or a catalog.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed index.html app.js pc.js style.css workshop.js art.js catalog.js icon.svg manifest.webmanifest NOTICE.txt
var assets embed.FS

const address = "127.0.0.1:17834"

type binding struct {
	Root, EXE, SSD string
	OnSSD          bool
	Files          []download
}

func (g binding) active() string {
	if g.OnSSD && g.SSD != "" {
		return g.SSD
	}
	return g.Root
}

type library map[string]binding
type launcher struct {
	dir string
	mu  sync.Mutex
}
type command struct {
	Op, ID, Steam, URL string
	Index              int
}
type progress func(string, int64, int64)

var validID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")
var validSteam = regexp.MustCompile("^[1-9][0-9]{0,11}$")
var canceled = errors.New("Действие отменено.")

func (a *launcher) load() (library, error) {
	var db library
	data, e := os.ReadFile(filepath.Join(a.dir, "library.json"))
	if errors.Is(e, os.ErrNotExist) {
		return library{}, nil
	}
	if e != nil || json.Unmarshal(data, &db) != nil || db == nil {
		return nil, errors.New("Не удалось прочитать library.json. Данные не перезаписаны.")
	}
	return db, nil
}
func (a *launcher) save(db library) error {
	data, e := json.MarshalIndent(db, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(a.dir, "shelf-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(a.dir, "library.json"))
}
func (a *launcher) run(ctx context.Context, in command, db library, report progress) (string, error) {
	if in.Op == "list" {
		return "", nil
	}
	if !validID.MatchString(in.ID) {
		return "", errors.New("Неизвестный номер игры.")
	}
	g := db[in.ID]
	var message string
	switch in.Op {
	case "steam":
		if !validSteam.MatchString(in.Steam) {
			return "", errors.New("Некорректный AppID.")
		}
		return "Запрос передан Steam.", openSteam(in.Steam)
	case "bind":
		dir, e := pickFolder("Выбери папку одной игры. Будет скопировано всё её содержимое.")
		if e != nil {
			return "", e
		}
		exe, e := pickGame(dir)
		if e != nil {
			return "", e
		}
		g.Root, g.EXE, g.SSD, g.OnSSD = dir, exe, "", false
		message = "Игра привязана к этому ПК."
	case "unbind":
		g.Root, g.EXE, g.SSD, g.OnSSD = "", "", "", false
		message = "Привязка снята. Файлы остались на диске."
	case "original", "ssd":
		g.OnSSD = in.Op == "ssd"
		if g.OnSSD && g.SSD == "" {
			return "", errors.New("Копия ещё не создана.")
		}
		if _, e := gamePath(g.active(), g.EXE); e != nil {
			return "", e
		}
		message = "Выбрана папка запуска."
	case "launch":
		exe, e := gamePath(g.active(), g.EXE)
		if e != nil {
			return "", e
		}
		return "Игра запущена.", launchGame(exe)
	case "copy":
		if _, e := gamePath(g.Root, g.EXE); e != nil {
			return "", e
		}
		parent, e := pickFolder("Выбери папку на SSD, например D:\\Games. В ней появится отдельная папка игры.")
		if e != nil {
			return "", e
		}
		dest, e := copyGame(ctx, g.Root, parent, report, confirm)
		if e != nil {
			return "", e
		}
		if _, e = gamePath(dest, g.EXE); e != nil {
			return "", e
		}
		g.SSD, g.OnSSD = dest, true
		message = "Копия проверена. Запуск переключён на SSD. Исходная папка сохранена."
	case "fetch", "update", "unpack", "folder", "forget":
		var e error
		message, e = manageFile(ctx, in, &g, report)
		if e != nil {
			return "", e
		}
		if in.Op == "folder" {
			return message, nil
		}
	default:
		return "", errors.New("Неизвестное действие.")
	}
	db[in.ID] = g
	if e := a.save(db); e != nil {
		return "", fmt.Errorf("Не удалось записать настройки ПК. %w", e)
	}
	return message, nil
}
func (a *launcher) api(w http.ResponseWriter, r *http.Request) {
	if !a.mu.TryLock() {
		http.Error(w, "Дождись завершения текущего действия.", 409)
		return
	}
	defer a.mu.Unlock()
	var in command
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "Некорректный запрос.", 400)
		return
	}
	db, e := a.load()
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	var last time.Time
	var phase string
	emit := func(step string, n, total int64) {
		if phase == step && time.Since(last) < 160*time.Millisecond {
			return
		}
		last = time.Now()
		phase = step
		if enc.Encode(map[string]any{"step": step, "n": n, "total": total}) != nil {
			cancel()
			return
		}
		_ = http.NewResponseController(w).Flush()
	}
	msg, e := a.run(ctx, in, db, emit)
	if e != nil {
		enc.Encode(map[string]string{"error": e.Error()})
		return
	}
	enc.Encode(map[string]any{"end": true, "message": msg, "state": db})
}
func (a *launcher) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; frame-src 'none'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
	if r.Host != address {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.URL.Path == "/pc" {
		if r.Method != "POST" || r.Header.Get("Origin") != "http://"+address || r.Header.Get("X-Game-Shelf") != "1" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Forbidden", 403)
			return
		}
		a.api(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	b, e := assets.ReadFile(name)
	if r.Method != "GET" || e != nil {
		http.NotFound(w, r)
		return
	}
	if name == "index.html" {
		b = []byte(strings.Replace(string(b), "<html lang=\"ru\">", "<html lang=\"ru\" data-desktop>", 1))
	}
	w.Header().Set("Content-Type", map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8", ".svg": "image/svg+xml", ".txt": "text/plain; charset=utf-8", ".webmanifest": "application/manifest+json"}[filepath.Ext(name)])
	w.Write(b)
}
func start() error {
	base, e := os.UserCacheDir()
	if e != nil {
		return e
	}
	a := &launcher{dir: filepath.Join(base, "GameShelf")}
	if e = os.MkdirAll(a.dir, 0700); e != nil {
		return e
	}
	ln, e := net.Listen("tcp4", address)
	if e != nil {
		return errors.New("Полка уже открыта или порт 17834 занят.")
	}
	server := http.Server{Handler: http.HandlerFunc(a.serve), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	go server.Serve(ln)
	err := showWindow(a.dir, "http://"+address+"/")
	// Abort requests on exit, then let an active copy remove its staging folder.
	server.Close()
	a.mu.Lock()
	a.mu.Unlock()
	return err
}
func main() {
	if e := start(); e != nil {
		notify(e.Error())
	}
}
