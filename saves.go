package main

// The vault is one folder chosen by the user, for example on an external
// drive. Each game gets <vault>\<game>\Моды and <vault>\<game>\Сохранения.

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const savesDir, modsDir = "Сохранения", "Моды"

// Vaults[0] is the main vault: mods are kept there. Save copies can go to
// any vault, and the panel lists copies from every connected one.
type settings struct{ Vaults []string }

func (s settings) main() string {
	if len(s.Vaults) == 0 {
		return ""
	}
	return s.Vaults[0]
}

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$`)
var backupName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}(_auto|_before)?$`)

func folderName(name, id string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	s = strings.TrimRight(s, ". ")
	if s == "" || reserved.MatchString(s) || !filepath.IsLocal(s) {
		return id
	}
	return s
}
func vaultReady(vault string) error {
	if vault == "" {
		return errors.New("Сначала добавь хранилище: папку на внешнем диске или на ПК.")
	}
	if physical(vault) != nil {
		return fmt.Errorf("Хранилище %s недоступно. Подключи диск или выбери другое.", vault)
	}
	return nil
}

// gameVault returns the game's folder in a vault and fixes its name in the
// binding, so renaming the game later does not split its files.
func gameVault(vault string, g *binding, in command) (string, error) {
	if e := vaultReady(vault); e != nil {
		return "", e
	}
	if g.Folder == "" || !filepath.IsLocal(g.Folder) || strings.ContainsAny(g.Folder, `\/`) {
		g.Folder = folderName(in.Name, in.ID)
	}
	return filepath.Join(vault, g.Folder), nil
}

type stat struct {
	Size  int64
	Files int
	Mod   int64
}

func dirStat(ctx context.Context, root string) (stat, error) {
	var s stat
	n := 0
	e := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if n++; n > 200000 || ctx.Err() != nil {
			return filepath.SkipAll
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		s.Size += info.Size()
		s.Files++
		s.Mod = max(s.Mod, info.ModTime().Unix())
		return nil
	})
	return s, e
}

type savePlaces struct{ Documents, SavedGames, Roaming, Local, LocalLow, Home, Steam string }
type saveSpot struct {
	Path  string
	Known bool
	stat
}

// Paths checked by hand for popular games. Others are found by folder name.
var knownSaves = map[string][][2]string{
	"413150":  {{"roaming", `StardewValley\Saves`}},
	"294100":  {{"locallow", `Ludeon Studios\RimWorld by Ludeon Studios\Saves`}},
	"105600":  {{"documents", `My Games\Terraria`}},
	"1281930": {{"documents", `My Games\Terraria\tModLoader`}},
	"427520":  {{"roaming", `Factorio\saves`}},
	"108600":  {{"home", `Zomboid\Saves`}},
	"489830":  {{"documents", `My Games\Skyrim Special Edition\Saves`}},
	"72850":   {{"documents", `My Games\Skyrim\Saves`}},
	"377160":  {{"documents", `My Games\Fallout4\Saves`}},
	"22380":   {{"documents", `My Games\FalloutNV\Saves`}},
	"367520":  {{"locallow", `Team Cherry\Hollow Knight`}},
	"892970":  {{"locallow", `IronGate\Valheim`}},
	"646570":  {{"root", `saves`}},
	"1145360": {{"documents", `Saved Games\Hades`}},
	"262060":  {{"documents", `Darkest`}},
	"219150":  {{"local", `HotlineMiami`}},
	"239140":  {{"documents", `My Games\Dying Light`}},
	"304930":  {{"locallow", `Klei\Oxygen Not Included\save_files`}},
	"457140":  {{"documents", `Klei\OxygenNotIncluded\save_files`}},
	"322330":  {{"documents", `Klei\DoNotStarveTogether`}},
	"440900":  {{"roaming", `Conan Exiles`}},
	"1086940": {{"local", `Larian Studios\Baldur's Gate 3\PlayerProfiles`}},
	"261550":  {{"documents", `Mount and Blade II Bannerlord\Game Saves`}},
	"1888160": {{"roaming", `ArmoredCore6`}},
	"2161700": {{"roaming", `SEGA\P3R`}},
	"374320":  {{"roaming", `DarkSoulsIII`}},
	"1245620": {{"roaming", `EldenRing`}},
	"1174180": {{"documents", `Rockstar Games\Red Dead Redemption 2\Profiles`}},
	"292030":  {{"documents", `The Witcher 3\gamesaves`}},
	"1091500": {{"savedgames", `CD Projekt Red\Cyberpunk 2077`}},
}
var saveChild = regexp.MustCompile(`(?i)^(saves?|savegames?|saved ?games?|save_files|savedata|profiles?|players|worlds)$`)

func findSaves(ctx context.Context, name, steam, root string, p savePlaces) []saveSpot {
	var paths []string
	known := map[string]bool{}
	add := func(path string, k bool) {
		if path == "" {
			return
		}
		if info, e := os.Stat(path); e != nil || !info.IsDir() {
			return
		}
		key := strings.ToLower(filepath.Clean(path))
		if k {
			known[key] = true
		}
		for _, x := range paths {
			if strings.ToLower(x) == key {
				return
			}
		}
		paths = append(paths, filepath.Clean(path))
	}
	base := map[string]string{"documents": p.Documents, "savedgames": p.SavedGames, "roaming": p.Roaming, "local": p.Local, "locallow": p.LocalLow, "home": p.Home, "root": root}
	for _, k := range knownSaves[steam] {
		if b := base[k[0]]; b != "" {
			add(filepath.Join(b, k[1]), true)
		}
	}
	if p.Steam != "" && validSteam.MatchString(steam) {
		users, _ := filepath.Glob(filepath.Join(p.Steam, "userdata", "*", steam, "remote"))
		for _, u := range users {
			add(u, false)
		}
	}
	key, alt := norm(name), norm(strings.ReplaceAll(name, "&", " and "))
	if len([]rune(key)) >= 3 {
		parents := []string{p.Documents, filepath.Join(p.Documents, "My Games"), filepath.Join(p.Documents, "Saved Games"), p.SavedGames, p.Roaming, p.Local, p.Home}
		if p.LocalLow != "" {
			parents = append(parents, p.LocalLow)
			if companies, e := os.ReadDir(p.LocalLow); e == nil {
				for _, c := range companies {
					if c.IsDir() {
						parents = append(parents, filepath.Join(p.LocalLow, c.Name()))
					}
				}
			}
		}
		for _, parent := range parents {
			if parent == "" || ctx.Err() != nil {
				continue
			}
			entries, e := os.ReadDir(parent)
			if e != nil {
				continue
			}
			for _, x := range entries {
				n := norm(x.Name())
				if !x.IsDir() || len(n) < 3 {
					continue
				}
				if !nameMatch(n, key) && !nameMatch(n, alt) {
					continue
				}
				dir := filepath.Join(parent, x.Name())
				if kids, e := os.ReadDir(dir); e == nil {
					for _, kid := range kids {
						if kid.IsDir() && saveChild.MatchString(kid.Name()) {
							add(filepath.Join(dir, kid.Name()), false)
						}
					}
				}
				add(filepath.Join(dir, "Saved", "SaveGames"), false)
				add(dir, false)
			}
		}
	}
	if root != "" {
		if kids, e := os.ReadDir(root); e == nil {
			for _, kid := range kids {
				if kid.IsDir() && saveChild.MatchString(kid.Name()) {
					add(filepath.Join(root, kid.Name()), false)
				}
			}
		}
	}
	var out []saveSpot
	for _, path := range paths {
		if physical(path) != nil {
			continue
		}
		s, e := dirStat(ctx, path)
		if e != nil || s.Files == 0 {
			continue
		}
		out = append(out, saveSpot{Path: path, Known: known[strings.ToLower(path)], stat: s})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Known != b.Known {
			return a.Known
		}
		sa, sb := strings.Contains(strings.ToLower(filepath.Base(a.Path)), "save"), strings.Contains(strings.ToLower(filepath.Base(b.Path)), "save")
		if sa != sb {
			return sa
		}
		return a.Mod > b.Mod
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

func nameMatch(dir, game string) bool {
	return dir == game || len(dir) >= 5 && strings.Contains(game, dir) || len(game) >= 5 && strings.Contains(dir, game)
}

func backupSaves(ctx context.Context, base string, g *binding, kind string, report progress) (string, error) {
	if g.Saves == "" {
		return "", errors.New("Укажи папку сохранений.")
	}
	if physical(g.Saves) != nil {
		return "", errors.New("Папка сохранений недоступна: " + g.Saves)
	}
	if s, e := dirStat(ctx, g.Saves); e != nil || s.Files == 0 {
		return "", errors.New("В папке сохранений нет файлов.")
	}
	dir := filepath.Join(base, savesDir)
	if e := os.MkdirAll(dir, 0755); e != nil {
		return "", e
	}
	name := time.Now().Format("2006-01-02_150405")
	if kind != "" {
		name += "_" + kind
	}
	dest := filepath.Join(dir, name)
	if e := copyTree(ctx, g.Saves, dest, report, nil); e != nil {
		return "", e
	}
	if kind == "auto" {
		pruneAuto(dir, 10)
	}
	return name, nil
}
func pruneAuto(dir string, keep int) {
	entries, _ := os.ReadDir(dir)
	var auto []string
	for _, x := range entries {
		if x.IsDir() && backupName.MatchString(x.Name()) && strings.HasSuffix(x.Name(), "_auto") {
			auto = append(auto, x.Name())
		}
	}
	sort.Strings(auto)
	for len(auto) > keep {
		os.RemoveAll(filepath.Join(dir, auto[0]))
		auto = auto[1:]
	}
}

type backup struct {
	Name string
	stat
}

func listBackups(ctx context.Context, base string) []backup {
	entries, _ := os.ReadDir(filepath.Join(base, savesDir))
	var out []backup
	for _, x := range entries {
		if !x.IsDir() || !backupName.MatchString(x.Name()) {
			continue
		}
		s, _ := dirStat(ctx, filepath.Join(base, savesDir, x.Name()))
		out = append(out, backup{x.Name(), s})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

func restoreSaves(ctx context.Context, base string, g *binding, name string, report progress, ask func(string) bool) error {
	if !backupName.MatchString(name) {
		return errors.New("Копия не найдена.")
	}
	if g.Saves == "" || physical(filepath.Dir(g.Saves)) != nil {
		return errors.New("Папка сохранений недоступна.")
	}
	src := filepath.Join(base, savesDir, name)
	if info, e := os.Stat(src); e != nil || !info.IsDir() || physical(src) != nil {
		return errors.New("Копия не найдена в хранилище.")
	}
	_, e := os.Stat(g.Saves)
	exists := e == nil
	if !ask("Закрой игру.\n\nВосстановить копию " + name + "\nв " + g.Saves + "?\n\nТекущие сохранения сначала будут скопированы в хранилище с пометкой «before».") {
		return canceled
	}
	if exists {
		if _, e := backupSaves(ctx, base, g, "before", report); e != nil && !strings.Contains(e.Error(), "нет файлов") {
			return e
		}
	}
	stamp := time.Now().Format("150405")
	fresh, old := g.Saves+".shelf-new-"+stamp, g.Saves+".shelf-old-"+stamp
	if e := copyTree(ctx, src, fresh, report, nil); e != nil {
		return e
	}
	if exists {
		if e := os.Rename(g.Saves, old); e != nil {
			os.RemoveAll(fresh)
			return errors.New("Не удалось заменить папку сохранений. Закрой игру и повтори.")
		}
	}
	if e := os.Rename(fresh, g.Saves); e != nil {
		if exists {
			os.Rename(old, g.Saves)
		}
		os.RemoveAll(fresh)
		return e
	}
	if exists {
		os.RemoveAll(old)
	}
	return nil
}

type item struct {
	Name string
	Dir  bool
	Size int64
	Mod  int64
}

func listItems(ctx context.Context, dir string, deep bool) []item {
	entries, e := os.ReadDir(dir)
	if e != nil {
		return nil
	}
	var out []item
	for _, x := range entries {
		if strings.HasPrefix(x.Name(), ".shelf-") || len(out) >= 300 {
			continue
		}
		it := item{Name: x.Name(), Dir: x.IsDir()}
		if info, e := x.Info(); e == nil {
			it.Size, it.Mod = info.Size(), info.ModTime().Unix()
		}
		if it.Dir {
			it.Size = 0
			if deep {
				s, _ := dirStat(ctx, filepath.Join(dir, x.Name()))
				it.Size, it.Mod = s.Size, max(it.Mod, s.Mod)
			}
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

type vaultInfo struct {
	Path    string
	Err     string
	Backups []backup
}
type gameInfo struct {
	Vaults   []vaultInfo
	Saves    *stat
	Mods     []item
	ModsDir  string
	GameMods []item
	Workshop int
}

func collectInfo(ctx context.Context, s settings, g binding, in command, steam string) gameInfo {
	var info gameInfo
	if g.Saves != "" && physical(g.Saves) == nil {
		if st, e := dirStat(ctx, g.Saves); e == nil {
			info.Saves = &st
		}
	}
	if g.ModDir != "" && physical(g.ModDir) == nil {
		info.GameMods = listItems(ctx, g.ModDir, false)
	}
	if validSteam.MatchString(in.Steam) {
		for _, lib := range steamLibraries(steam) {
			if entries, e := os.ReadDir(filepath.Join(lib, "steamapps", "workshop", "content", in.Steam)); e == nil {
				info.Workshop += len(entries)
			}
		}
	}
	for i, v := range s.Vaults {
		vi := vaultInfo{Path: v}
		base, e := gameVault(v, &g, in)
		if e != nil {
			vi.Err = "Не подключено"
		} else {
			vi.Backups = listBackups(ctx, base)
			if i == 0 {
				info.ModsDir = filepath.Join(base, modsDir)
				info.Mods = listItems(ctx, info.ModsDir, true)
			}
		}
		info.Vaults = append(info.Vaults, vi)
	}
	return info
}

// uniqueName returns name, or "name (2).ext" when taken.
func uniqueName(dir, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		if _, e := os.Lstat(filepath.Join(dir, n)); os.IsNotExist(e) {
			return n
		}
	}
}

// copyFiles stores picked files in dir, verifying each copy by SHA-256.
func copyFiles(ctx context.Context, files []string, dir string, report progress) (int, error) {
	if e := os.MkdirAll(dir, 0755); e != nil {
		return 0, e
	}
	var total int64
	for _, f := range files {
		info, e := os.Stat(f)
		if e != nil || !info.Mode().IsRegular() || physical(f) != nil {
			return 0, errors.New("Файл недоступен: " + f)
		}
		total += info.Size()
	}
	if e := space(dir, total); e != nil {
		return 0, e
	}
	c := &counter{ctx: ctx, total: 2 * total, phase: "Копирую в хранилище", report: report}
	for i, f := range files {
		dst := filepath.Join(dir, uniqueName(dir, filepath.Base(f)))
		if e := copyOne(f, dst, c); e != nil {
			os.Remove(dst)
			return i, e
		}
	}
	return len(files), nil
}
func copyOne(src, dst string, c *counter) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	info, e := in.Stat()
	if e != nil {
		return e
	}
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	h := sha256.New()
	_, e = io.Copy(io.MultiWriter(out, h, c), in)
	if ce := out.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	check, e := os.Open(dst)
	if e != nil {
		return e
	}
	defer check.Close()
	got := sha256.New()
	if _, e = io.Copy(io.MultiWriter(got, c), check); e != nil {
		return e
	}
	if !equalHash(h.Sum(nil), got.Sum(nil)) {
		return errors.New("Ошибка проверки копии " + filepath.Base(src))
	}
	_ = copyOrigin(src, dst) // exFAT vaults cannot keep the download mark
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// installMod puts a stored mod into the game's mod folder: a folder is copied,
// a ZIP is unpacked. A ZIP with one top folder keeps that folder's name.
func installMod(ctx context.Context, base, name, modDir string, report progress, ask func(string) bool) (string, error) {
	if !filepath.IsLocal(name) || strings.ContainsAny(name, `\/:`) {
		return "", errors.New("Мод не найден.")
	}
	if modDir == "" || physical(modDir) != nil {
		return "", errors.New("Укажи папку модов игры.")
	}
	src := filepath.Join(base, modsDir, name)
	info, e := os.Stat(src)
	if e != nil || physical(src) != nil {
		return "", errors.New("Мод не найден в хранилище.")
	}
	if info.IsDir() {
		dest := filepath.Join(modDir, name)
		if _, e := os.Lstat(dest); !os.IsNotExist(e) {
			return "", errors.New("В папке модов уже есть " + name + ". Удали или переименуй старую версию.")
		}
		if !ask("Скопировать " + name + " в " + modDir + "?") {
			return "", canceled
		}
		return dest, copyTree(ctx, src, dest, report, nil)
	}
	if !strings.EqualFold(filepath.Ext(name), ".zip") {
		return "", errors.New("Автоматически ставятся только ZIP и папки. Остальные архивы распакуй вручную.")
	}
	z, e := zip.OpenReader(src)
	if e != nil {
		return "", errors.New("Не удалось открыть ZIP.")
	}
	defer z.Close()
	top := ""
	for _, f := range z.File {
		first, _, _ := strings.Cut(strings.TrimPrefix(f.Name, "./"), "/")
		if top == "" {
			top = first
		}
		if first != top || first == strings.TrimSuffix(f.Name, "/") && !f.FileInfo().IsDir() {
			top = "\x00"
			break
		}
	}
	target := strings.TrimSuffix(name, filepath.Ext(name))
	single := top != "\x00" && top != ""
	if single {
		target = top
	}
	dest := filepath.Join(modDir, target)
	if !filepath.IsLocal(target) || strings.ContainsAny(target, `\:`) {
		return "", errors.New("В ZIP есть небезопасный путь.")
	}
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return "", errors.New("В папке модов уже есть " + target + ". Удали или переименуй старую версию.")
	}
	stage, e := extractZip(ctx, &z.Reader, modDir, false, report, func(size int64) bool {
		return ask("Распаковать " + name + " в " + dest + "?\nОбъём " + sizeText(size) + ".")
	})
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(stage)
	from := stage
	if single {
		from = filepath.Join(stage, top)
	}
	if e = os.Rename(from, dest); e != nil {
		return "", e
	}
	return dest, nil
}
