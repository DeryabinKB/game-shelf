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

var address = "127.0.0.1:17834"

type binding struct {
	Root, EXE, SSD string
	OnSSD          bool
	Files          []download
	Store          string `json:",omitempty"` // steam, gog, epic or folder: where the scan found it
	Epic           string `json:",omitempty"`
	Saves          string `json:",omitempty"` // save folder on this PC
	ModDir         string `json:",omitempty"` // folder the game loads mods from
	Folder         string `json:",omitempty"` // the game's folder name inside every vault
	AutoBackup     bool   `json:",omitempty"`
	Played         int64  `json:",omitempty"` // seconds, counted for EXE launches
	LastPlayed     int64  `json:",omitempty"`
}

func (g binding) active() string {
	if g.OnSSD && g.SSD != "" {
		return g.SSD
	}
	return g.Root
}

type library map[string]binding
type launcher struct {
	dir     string
	mu      sync.Mutex
	found   []found
	spots   []saveSpot
	spotFor string
}
type pair struct {
	ID    string
	Index int
}
type command struct {
	Op, ID, Steam, URL, Name, Backup string
	Index                            int
	Pairs                            []pair
}
type reply struct {
	Message string     `json:"message"`
	Found   []found    `json:"found,omitempty"`
	Info    *gameInfo  `json:"info,omitempty"`
	Spots   []saveSpot `json:"spots,omitempty"`
	Kit     *kitInfo   `json:"kit,omitempty"`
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
func (a *launcher) settings() settings {
	var s settings
	data, e := os.ReadFile(filepath.Join(a.dir, "settings.json"))
	if e == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}
func (a *launcher) save(db library) error { return a.write("library.json", db) }
func (a *launcher) write(name string, v any) error {
	data, e := json.MarshalIndent(v, "", "  ")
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
	return os.Rename(f.Name(), filepath.Join(a.dir, name))
}
func (a *launcher) run(ctx context.Context, in command, db library, report progress) (reply, error) {
	r, e := a.exec(ctx, in, db, report)
	if e != nil {
		return reply{}, e
	}
	return r, nil
}

func (a *launcher) exec(ctx context.Context, in command, db library, report progress) (reply, error) {
	var r reply
	if len(in.Name) > 300 {
		return r, errors.New("Слишком длинное название.")
	}
	st := a.settings()
	switch in.Op {
	case "list":
		return r, nil
	case "scan", "scanfolder":
		var list []found
		if in.Op == "scan" {
			list = scanStores(ctx, report)
		} else {
			dir, e := pickFolder("Выбери папку с играми, например D:\\Games. Каждая вложенная папка — отдельная игра.")
			if e != nil {
				return r, e
			}
			report("Ищу игры в "+dir, 0, 0)
			list = dedupe(scanFolder(ctx, dir))
		}
		if e := ctx.Err(); e != nil {
			return r, e
		}
		a.found, r.Found = list, list
		r.Message = fmt.Sprintf("Найдено игр — %d.", len(list))
		if len(list) == 0 {
			r.Message = "Игры не найдены."
		}
		return r, nil
	case "adopt":
		n := 0
		for _, p := range in.Pairs {
			if !validID.MatchString(p.ID) || p.Index < 0 || p.Index >= len(a.found) {
				continue
			}
			f := a.found[p.Index]
			if physical(f.Root) != nil {
				continue
			}
			g := db[p.ID]
			g.Root, g.EXE, g.SSD, g.OnSSD, g.Store, g.Epic = f.Root, f.EXE, "", false, f.Store, f.Epic
			if _, e := gamePath(g.Root, g.EXE); e != nil {
				g.EXE = ""
			}
			db[p.ID] = g
			n++
		}
		r.Message = fmt.Sprintf("Привязано игр — %d.", n)
		return r, a.save(db)
	case "vaultadd":
		dir, e := pickFolder("Выбери папку для хранилища, например E:\\GameShelf на внешнем диске. Внутри появятся папки игр с модами и сохранениями.")
		if e != nil {
			return r, e
		}
		for _, v := range st.Vaults {
			if strings.EqualFold(v, dir) {
				return r, errors.New("Это хранилище уже добавлено.")
			}
		}
		st.Vaults = append(st.Vaults, dir)
		r.Message = "Хранилище добавлено: " + dir
		return r, a.write("settings.json", st)
	case "vaultremove", "vaultmain", "openvault":
		if in.Index < 0 || in.Index >= len(st.Vaults) {
			return r, errors.New("Хранилище не найдено.")
		}
		v := st.Vaults[in.Index]
		if in.Op == "openvault" {
			if e := vaultReady(v); e != nil {
				return r, e
			}
			return r, openFolder(v)
		}
		st.Vaults = append(st.Vaults[:in.Index], st.Vaults[in.Index+1:]...)
		if in.Op == "vaultmain" {
			st.Vaults = append([]string{v}, st.Vaults...)
			r.Message = "Основное хранилище: " + v
		} else {
			r.Message = "Хранилище убрано из списка. Файлы остались на диске."
		}
		return r, a.write("settings.json", st)
	case "kitinfo":
		k := collectKit(a, st)
		r.Kit = &k
		return r, nil
	case "kit", "kitupdate":
		var ids []string
		if g, ok := map[string]string{"@lib": libDir, "@prog": progDir, "@tool": toolDir}[in.Backup]; ok {
			ids = kitGroup(g)
		} else if in.Backup != "" {
			it, ok := kitByID(in.Backup)
			if !ok || it.URL == "" && it.GitHub == "" {
				return r, errors.New("Программа не найдена.")
			}
			ids = []string{it.ID}
		}
		msg, e := kitDownload(ctx, a, st, ids, in.Op == "kitupdate", report)
		r.Message = msg
		return r, e
	case "kitinstall":
		// Missing installers are fetched first, so one button is enough.
		msg, e := kitDownload(ctx, a, st, kitGroup(libDir), false, report)
		if e != nil {
			return r, e
		}
		r.Message = strings.SplitN(msg, " Папка:", 2)[0] + " Установщик открыт в отдельном окне: подтверди запуск от администратора и дождись надписи «Готово»."
		return r, kitInstall(ctx, st)
	case "kitown":
		msg, e := kitOwn(ctx, st, report)
		r.Message = msg
		return r, e
	case "kitcopy":
		msg, e := kitCopy(ctx, a, st, in, report)
		r.Message = msg
		return r, e
	case "check":
		file, e := runCheck(ctx, a, st, in.Index != 1, report)
		r.Message = "Отчёт готов и открыт в браузере: " + file
		return r, e
	case "openreport":
		return r, openReport(a, st, in.Backup, in.Index)
	case "openkit":
		if e := vaultReady(st.main()); e != nil {
			return r, e
		}
		dir := filepath.Join(st.main(), kitDir)
		if in.Backup == "@own" {
			dir = filepath.Join(dir, ownDir)
			if e := writeScripts(filepath.Dir(dir)); e != nil {
				return r, e
			}
		} else if in.Backup != "" {
			it, ok := kitByID(in.Backup)
			if !ok || it.target(dir) == "" {
				return r, errors.New("Программа не найдена.")
			}
			dir = it.target(dir)
			if it.Unpack == "" {
				dir = filepath.Dir(dir)
			}
		}
		if _, e := os.Stat(dir); e != nil {
			return r, errors.New("Папка ещё не создана. Сначала скачай набор.")
		}
		return r, openFolder(dir)
	case "openreports":
		dirs := reportDirs(a, st)
		d := dirs[1]
		if dirs[0] != "" {
			d = dirs[0]
		}
		if e := os.MkdirAll(d, 0755); e != nil {
			return r, e
		}
		return r, openFolder(d)
	case "backupall":
		vault, e := a.target(st, in)
		if e != nil {
			return r, e
		}
		done, failed := 0, []string{}
		for id, g := range db {
			if g.Saves == "" {
				continue
			}
			if e := ctx.Err(); e != nil {
				return r, e
			}
			if g.Folder == "" {
				g.Folder = id
			}
			base, e := gameVault(vault, &g, command{ID: id})
			if e == nil {
				_, e = backupSaves(ctx, base, &g, "", report)
			}
			if e != nil {
				failed = append(failed, g.Folder)
				continue
			}
			db[id] = g
			done++
		}
		r.Message = fmt.Sprintf("Скопированы сохранения игр — %d. Место: %s.", done, vault)
		if len(failed) > 0 {
			r.Message += " Не удалось: " + strings.Join(failed, ", ") + "."
		}
		return r, a.save(db)
	}
	if !validID.MatchString(in.ID) {
		return r, errors.New("Неизвестный номер игры.")
	}
	g := db[in.ID]
	var message string
	switch in.Op {
	case "steam":
		if !validSteam.MatchString(in.Steam) {
			return r, errors.New("Некорректный AppID.")
		}
		r.Message = "Запрос передан Steam."
		return r, openSteam(in.Steam)
	case "bind":
		dir, e := pickFolder("Выбери папку одной игры. Будет скопировано всё её содержимое.")
		if e != nil {
			return r, e
		}
		exe, e := pickGame(dir)
		if e != nil {
			return r, e
		}
		g.Root, g.EXE, g.SSD, g.OnSSD, g.Store, g.Epic = dir, exe, "", false, "", ""
		message = "Игра привязана к этому ПК."
	case "unbind":
		g.Root, g.EXE, g.SSD, g.OnSSD, g.Store, g.Epic = "", "", "", false, "", ""
		message = "Привязка снята. Файлы остались на диске."
	case "original", "ssd":
		g.OnSSD = in.Op == "ssd"
		if g.OnSSD && g.SSD == "" {
			return r, errors.New("Копия ещё не создана.")
		}
		if _, e := gamePath(g.active(), g.EXE); e != nil {
			return r, e
		}
		message = "Выбрана папка запуска."
	case "launch":
		if !g.OnSSD && g.Store == "steam" && validSteam.MatchString(in.Steam) {
			message = "Запрос передан Steam."
			if e := openSteam(in.Steam); e != nil {
				return r, e
			}
		} else if !g.OnSSD && g.Store == "epic" && g.Epic != "" {
			message = "Запрос передан Epic Games."
			if e := openEpic(g.Epic); e != nil {
				return r, e
			}
		} else {
			exe, e := gamePath(g.active(), g.EXE)
			if e != nil {
				return r, e
			}
			wait, e := launchTracked(exe)
			if e != nil {
				return r, errors.New("Не удалось запустить игру.")
			}
			go a.watch(in.ID, wait)
			message = "Игра запущена."
		}
		g.LastPlayed = time.Now().Unix()
	case "openroot":
		if g.active() == "" || physical(g.active()) != nil {
			return r, errors.New("Папка игры недоступна.")
		}
		return r, openFolder(g.active())
	case "copy":
		if _, e := gamePath(g.Root, g.EXE); e != nil {
			return r, e
		}
		parent, e := pickFolder("Выбери папку на SSD, например D:\\Games. В ней появится отдельная папка игры.")
		if e != nil {
			return r, e
		}
		dest, e := copyGame(ctx, g.Root, parent, report, confirm)
		if e != nil {
			return r, e
		}
		if _, e = gamePath(dest, g.EXE); e != nil {
			return r, e
		}
		g.SSD, g.OnSSD = dest, true
		message = "Копия проверена. Запуск переключён на SSD. Исходная папка сохранена."
	case "fetch", "update", "unpack", "folder", "forget":
		var e error
		message, e = manageFile(ctx, in, &g, report, st)
		if e != nil {
			return r, e
		}
		if in.Op == "folder" {
			r.Message = message
			return r, nil
		}
	case "info":
		info := collectInfo(ctx, st, g, in, steamRoot())
		r.Info = &info
		return r, nil
	case "findsaves":
		report("Ищу сохранения", 0, 0)
		a.spots, a.spotFor = findSaves(ctx, in.Name, in.Steam, g.Root, userPlaces()), in.ID
		r.Spots = a.spots
		r.Message = fmt.Sprintf("Найдено мест — %d.", len(a.spots))
		if len(a.spots) == 0 {
			r.Message = "Сохранения не найдены. Укажи папку вручную."
		}
		return r, nil
	case "usesave", "picksaves":
		if in.Op == "usesave" {
			if a.spotFor != in.ID || in.Index < 0 || in.Index >= len(a.spots) {
				return r, errors.New("Список устарел. Найди сохранения ещё раз.")
			}
			g.Saves = a.spots[in.Index].Path
		} else {
			dir, e := pickFolder("Выбери папку с сохранениями игры.")
			if e != nil {
				return r, e
			}
			g.Saves = dir
		}
		if g.Folder == "" {
			g.Folder = folderName(in.Name, in.ID)
		}
		message = "Папка сохранений: " + g.Saves
	case "forgetsaves":
		g.Saves, g.AutoBackup = "", false
		message = "Папка сохранений убрана. Файлы остались на месте."
	case "autobackup":
		if g.Saves == "" {
			return r, errors.New("Сначала укажи папку сохранений.")
		}
		g.AutoBackup = !g.AutoBackup
		message = map[bool]string{true: "Копия сохранений будет создаваться после каждой игры дольше 2 минут.", false: "Автокопия выключена."}[g.AutoBackup]
	case "opensaves":
		if g.Saves == "" || physical(g.Saves) != nil {
			return r, errors.New("Папка сохранений недоступна.")
		}
		return r, openFolder(g.Saves)
	case "backup":
		vault, e := a.target(st, in)
		if e != nil {
			return r, e
		}
		base, e := gameVault(vault, &g, in)
		if e != nil {
			return r, e
		}
		name, e := backupSaves(ctx, base, &g, "", report)
		if e != nil {
			return r, e
		}
		message = "Копия " + name + " сохранена в " + filepath.Join(base, savesDir)
	case "restore":
		if in.Index < 0 || in.Index >= len(st.Vaults) {
			return r, errors.New("Хранилище не найдено.")
		}
		base, e := gameVault(st.Vaults[in.Index], &g, in)
		if e != nil {
			return r, e
		}
		if e = restoreSaves(ctx, base, &g, in.Backup, report, confirm); e != nil {
			return r, e
		}
		message = "Сохранения восстановлены из копии " + in.Backup + "."
	case "openbackups":
		if in.Index < 0 || in.Index >= len(st.Vaults) {
			return r, errors.New("Хранилище не найдено.")
		}
		base, e := gameVault(st.Vaults[in.Index], &g, in)
		if e != nil {
			return r, e
		}
		dir := filepath.Join(base, savesDir)
		if e = os.MkdirAll(dir, 0755); e != nil {
			return r, e
		}
		if e = openFolder(dir); e != nil {
			return r, e
		}
		message = "Папка открыта."
	case "addmods", "addmodfolder", "openmods", "workshop":
		base, e := gameVault(st.main(), &g, in)
		if e != nil {
			return r, e
		}
		dir := filepath.Join(base, modsDir)
		if e = os.MkdirAll(dir, 0755); e != nil {
			return r, e
		}
		switch in.Op {
		case "openmods":
			if e = openFolder(dir); e != nil {
				return r, e
			}
			message = "Папка открыта."
		case "addmods":
			files, e := pickFiles("Выбери файлы модов. Они будут скопированы в хранилище.")
			if e != nil {
				return r, e
			}
			n, e := copyFiles(ctx, files, dir, report)
			if e != nil {
				return r, e
			}
			message = fmt.Sprintf("В хранилище добавлено файлов — %d.", n)
		case "addmodfolder":
			src, e := pickFolder("Выбери папку мода. Она будет скопирована в хранилище.")
			if e != nil {
				return r, e
			}
			dest := filepath.Join(dir, uniqueName(dir, filepath.Base(src)))
			if e = copyTree(ctx, src, dest, report, nil); e != nil {
				return r, e
			}
			message = "Папка мода сохранена: " + dest
		case "workshop":
			if !validSteam.MatchString(in.Steam) {
				return r, errors.New("У игры нет Steam AppID.")
			}
			n := 0
			for _, lib := range steamLibraries(steamRoot()) {
				src := filepath.Join(lib, "steamapps", "workshop", "content", in.Steam)
				if _, e := os.Stat(src); e != nil {
					continue
				}
				dest := filepath.Join(dir, uniqueName(dir, "Workshop "+time.Now().Format("2006-01-02")))
				if e := copyTree(ctx, src, dest, report, nil); e != nil {
					return r, e
				}
				n++
			}
			if n == 0 {
				return r, errors.New("Моды Workshop этой игры на ПК не найдены.")
			}
			message = "Моды Workshop скопированы в хранилище. Папки названы по ID из Steam."
		}
	case "moddir":
		dir, e := pickFolder("Выбери папку, из которой игра загружает моды, например Mods.")
		if e != nil {
			return r, e
		}
		g.ModDir = dir
		message = "Папка модов игры: " + dir
	case "opengamemods":
		if g.ModDir == "" || physical(g.ModDir) != nil {
			return r, errors.New("Папка модов игры недоступна.")
		}
		return r, openFolder(g.ModDir)
	case "install":
		base, e := gameVault(st.main(), &g, in)
		if e != nil {
			return r, e
		}
		dest, e := installMod(ctx, base, in.Backup, g.ModDir, report, confirm)
		if e != nil {
			return r, e
		}
		message = "Мод установлен: " + dest
	default:
		return r, errors.New("Неизвестное действие.")
	}
	db[in.ID] = g
	if e := a.save(db); e != nil {
		return r, fmt.Errorf("Не удалось записать настройки ПК. %w", e)
	}
	r.Message = message
	return r, nil
}

// target is the vault chosen for a save copy: one of the list, or a new
// folder picked now (Index -1), which is then added to the list.
func (a *launcher) target(st settings, in command) (string, error) {
	if in.Index >= 0 && in.Index < len(st.Vaults) {
		return st.Vaults[in.Index], vaultReady(st.Vaults[in.Index])
	}
	dir, e := pickFolder("Куда скопировать сохранения? Выбери папку, например на внешнем диске. Она появится в списке хранилищ.")
	if e != nil {
		return "", e
	}
	for _, v := range st.Vaults {
		if strings.EqualFold(v, dir) {
			return v, nil
		}
	}
	st.Vaults = append(st.Vaults, dir)
	return dir, a.write("settings.json", st)
}

// watch waits for a game started from its EXE, adds the play time and, when
// enabled, copies its saves to every connected vault.
func (a *launcher) watch(id string, wait func()) {
	start := time.Now()
	wait()
	ran := time.Since(start)
	if ran < 2*time.Minute {
		return // a launcher that handed over to another process, or a crash
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	db, e := a.load()
	if e != nil {
		return
	}
	g, ok := db[id]
	if !ok {
		return
	}
	g.Played += int64(ran.Seconds())
	g.LastPlayed = time.Now().Unix()
	if g.AutoBackup && g.Saves != "" {
		for _, v := range a.settings().Vaults {
			if base, e := gameVault(v, &g, command{ID: id}); e == nil {
				_, _ = backupSaves(context.Background(), base, &g, "auto", func(string, int64, int64) {})
			}
		}
	}
	db[id] = g
	_ = a.save(db)
}
func (a *launcher) api(w http.ResponseWriter, r *http.Request) {
	if !a.mu.TryLock() {
		http.Error(w, "Дождись завершения текущего действия.", 409)
		return
	}
	defer a.mu.Unlock()
	var in command
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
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
	res, e := a.run(ctx, in, db, emit)
	if e != nil {
		enc.Encode(map[string]string{"error": e.Error()})
		return
	}
	enc.Encode(map[string]any{"end": true, "message": res.Message, "state": db, "vaults": a.settings().Vaults, "found": res.Found, "info": res.Info, "spots": res.Spots, "kit": res.Kit})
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
