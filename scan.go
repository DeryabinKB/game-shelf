package main

// Game discovery. Every path here is read from the local disk or registry,
// kept on the Go side and handed to the UI only for display. The UI picks
// results by index, so it never sends a path back.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type found struct {
	Name, Store, Steam, Root, EXE, Epic string
}

// Valve KeyValues (libraryfolders.vdf, appmanifest_*.acf).
type kv map[string]any

var errKV = errors.New("Не удалось прочитать файл Steam.")

type kvParser struct {
	s string
	i int
}

func parseKV(src string) (kv, error) {
	if len(src) > 16<<20 {
		return nil, errKV
	}
	p := &kvParser{s: src}
	return p.block(0)
}
func (p *kvParser) next() (string, byte) {
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == 0xEF || c == 0xBB || c == 0xBF:
			p.i++
		case c == '/' && p.i+1 < len(p.s) && p.s[p.i+1] == '/':
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		case c == '{' || c == '}':
			p.i++
			return "", c
		case c == '"':
			p.i++
			var b strings.Builder
			for p.i < len(p.s) {
				c = p.s[p.i]
				if c == '\\' && p.i+1 < len(p.s) {
					switch n := p.s[p.i+1]; n {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(n)
					}
					p.i += 2
					continue
				}
				p.i++
				if c == '"' {
					return b.String(), '"'
				}
				b.WriteByte(c)
			}
			return "", 'x'
		default:
			start := p.i
			for p.i < len(p.s) && !strings.ContainsRune(" \t\r\n{}\"", rune(p.s[p.i])) {
				p.i++
			}
			return p.s[start:p.i], '"'
		}
	}
	return "", 0
}
func (p *kvParser) block(depth int) (kv, error) {
	if depth > 32 {
		return nil, errKV
	}
	out := kv{}
	for {
		key, k := p.next()
		switch k {
		case 0:
			if depth > 0 {
				return nil, errKV
			}
			return out, nil
		case '}':
			if depth == 0 {
				return nil, errKV
			}
			return out, nil
		case '"':
		default:
			return nil, errKV
		}
		val, v := p.next()
		switch v {
		case '"':
			out[strings.ToLower(key)] = val
		case '{':
			sub, e := p.block(depth + 1)
			if e != nil {
				return nil, e
			}
			out[strings.ToLower(key)] = sub
		default:
			return nil, errKV
		}
	}
}
func readKV(path string) kv {
	data, e := os.ReadFile(path)
	if e != nil {
		return nil
	}
	root, e := parseKV(string(data))
	if e != nil {
		return nil
	}
	return root
}
func (k kv) sub(name string) kv { v, _ := k[name].(kv); return v }
func (k kv) str(name string) string {
	v, _ := k[name].(string)
	return v
}

// steamLibraries lists every library folder known to the Steam client.
func steamLibraries(steam string) []string {
	if steam == "" {
		return nil
	}
	libs := []string{filepath.Clean(steam)}
	for _, v := range readKV(filepath.Join(steam, "steamapps", "libraryfolders.vdf")).sub("libraryfolders") {
		if lib, ok := v.(kv); ok && lib.str("path") != "" {
			libs = append(libs, filepath.Clean(lib.str("path")))
		}
	}
	var out []string
	for _, l := range libs {
		dup := false
		for _, o := range out {
			dup = dup || strings.EqualFold(o, l)
		}
		if !dup {
			out = append(out, l)
		}
	}
	return out
}

var steamTools = regexp.MustCompile(`(?i)proton|steam linux runtime|steamworks|redistributable|steamvr|dedicated server|soundtrack`)
var skipApps = map[string]bool{"228980": true, "1070560": true, "1391110": true, "1628350": true, "1493710": true, "1826330": true, "2180100": true, "961940": true}

func steamGames(ctx context.Context, steam string) []found {
	var out []found
	for _, lib := range steamLibraries(steam) {
		manifests, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, m := range manifests {
			if ctx.Err() != nil {
				return out
			}
			app := readKV(m).sub("appstate")
			id, name, dir := app.str("appid"), strings.TrimSpace(app.str("name")), app.str("installdir")
			flags, _ := strconv.Atoi(app.str("stateflags"))
			if !validSteam.MatchString(id) || skipApps[id] || name == "" || steamTools.MatchString(name) || flags&4 == 0 || !filepath.IsLocal(dir) {
				continue
			}
			root := filepath.Join(lib, "steamapps", "common", dir)
			if info, e := os.Stat(root); e != nil || !info.IsDir() {
				continue
			}
			out = append(out, found{Name: name, Store: "steam", Steam: id, Root: root, EXE: findExe(ctx, root, name)})
		}
	}
	return out
}

var validEpic = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

func epicGames(ctx context.Context, dir string) []found {
	var out []found
	items, _ := filepath.Glob(filepath.Join(dir, "*.item"))
	for _, p := range items {
		if ctx.Err() != nil {
			return out
		}
		data, e := os.ReadFile(p)
		if e != nil || len(data) > 4<<20 {
			continue
		}
		var m struct {
			DisplayName, InstallLocation, LaunchExecutable, AppName, MainGameAppName string
			BIsIncompleteInstall                                                     bool
			AppCategories                                                            []string
		}
		if json.Unmarshal(data, &m) != nil || m.BIsIncompleteInstall || m.DisplayName == "" || m.InstallLocation == "" {
			continue
		}
		if m.MainGameAppName != "" && m.MainGameAppName != m.AppName {
			continue
		}
		game := len(m.AppCategories) == 0
		for _, c := range m.AppCategories {
			game = game || c == "games"
		}
		if !game {
			continue
		}
		root := filepath.Clean(m.InstallLocation)
		if info, e := os.Stat(root); e != nil || !info.IsDir() {
			continue
		}
		exe := filepath.Clean(filepath.FromSlash(m.LaunchExecutable))
		if !filepath.IsLocal(exe) || !strings.EqualFold(filepath.Ext(exe), ".exe") {
			exe = findExe(ctx, root, m.DisplayName)
		}
		epic := ""
		if validEpic.MatchString(m.AppName) {
			epic = m.AppName
		}
		out = append(out, found{Name: m.DisplayName, Store: "epic", Root: root, EXE: exe, Epic: epic})
	}
	return out
}

// GOG installers leave goggame-<id>.info with the title and primary EXE.
func gogInfo(dir string) (string, string) {
	infos, _ := filepath.Glob(filepath.Join(dir, "goggame-*.info"))
	for _, p := range infos {
		data, e := os.ReadFile(p)
		if e != nil || len(data) > 1<<20 {
			continue
		}
		var m struct {
			Name      string
			PlayTasks []struct {
				IsPrimary  bool
				Type, Path string
			}
		}
		if json.Unmarshal(data, &m) != nil || m.Name == "" {
			continue
		}
		for _, t := range m.PlayTasks {
			exe := filepath.Clean(filepath.FromSlash(t.Path))
			if t.IsPrimary && t.Type == "FileTask" && filepath.IsLocal(exe) && strings.EqualFold(filepath.Ext(exe), ".exe") {
				return m.Name, exe
			}
		}
		return m.Name, ""
	}
	return "", ""
}

var junkFolder = regexp.MustCompile(`(?i)^(\$recycle\.bin|system volume information|windows|program files.*|programdata|users|steamapps|steam|epic games|gog galaxy|common|downloads?|temp|tmp|_?commonredist|redist|directx|vcredist)$`)
var tagNoise = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|\{[^}]*\}`)
var versionNoise = regexp.MustCompile(`(?i)[ ._-]+(v|ver|build|b)?[ ._]?\d+([._]\d+)+.*$|[ ._-]+(gog|repack|portable|multi\d*|eng|rus|x64|x86|win(64|32)?)\b.*$`)

func cleanTitle(dir string) string {
	s := tagNoise.ReplaceAllString(dir, " ")
	s = versionNoise.ReplaceAllString(s, "")
	if !strings.Contains(s, " ") {
		s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	}
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return dir
	}
	return s
}
func steamAppID(dir string) string {
	data, e := os.ReadFile(filepath.Join(dir, "steam_appid.txt"))
	if e != nil || len(data) > 64 {
		return ""
	}
	id := strings.TrimSpace(string(data))
	if validSteam.MatchString(id) {
		return id
	}
	return ""
}

// scanFolder treats the folder itself, or each of its subfolders, as one game.
func scanFolder(ctx context.Context, dir string) []found {
	look := func(path string) (found, bool) {
		name, exe := gogInfo(path)
		store := "folder"
		if name != "" {
			store = "gog"
		} else {
			name = cleanTitle(filepath.Base(path))
		}
		if exe == "" {
			exe = findExe(ctx, path, name)
		}
		if exe == "" {
			return found{}, false
		}
		return found{Name: name, Store: store, Steam: steamAppID(path), Root: path, EXE: exe}, true
	}
	var out []found
	entries, e := os.ReadDir(dir)
	if e != nil {
		return nil
	}
	top := false
	for _, x := range entries {
		top = top || !x.IsDir() && strings.EqualFold(filepath.Ext(x.Name()), ".exe")
	}
	if top {
		if f, ok := look(dir); ok {
			return []found{f}
		}
	}
	for _, x := range entries {
		if ctx.Err() != nil {
			break
		}
		if !x.IsDir() || strings.HasPrefix(x.Name(), ".") || junkFolder.MatchString(x.Name()) || linkLike(filepath.Join(dir, x.Name())) {
			continue
		}
		if f, ok := look(filepath.Join(dir, x.Name())); ok {
			out = append(out, f)
		}
	}
	return out
}

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(s, "ё", "е")) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var exeSkip = regexp.MustCompile(`(?i)unins|setup|install|crash|report|redist|dxsetup|directx|dotnet|prereq|easyanticheat|battleye|cefprocess|cefsharp|helper|updat|patch|^7z|python|unitycrash|^config|server|editor|benchmark|touchup|activation|uploader|notification|overlay|vc_|vcruntime|dxwebsetup|oalinst|physx|register|cleanup|modmanager|^ue\d?prereq`)
var dirSkip = regexp.MustCompile(`(?i)^(_?commonredist|redist|redistributables?|directx|vcredist|dotnet|support|__installer|_?installers?|prereqs?|ue\d?prereqs?|easyanticheat|battleye|tools|sdk|docs?|manual|extras|soundtrack|ost|mono|monobleedingedge|jre|java|python|crashreport\w*|thirdparty|binaries\\thirdparty)$`)

// findExe picks the most likely game executable: near the top, named after
// the game, and not an installer, crash reporter or redistributable.
func findExe(ctx context.Context, root, name string) string {
	type cand struct {
		rel   string
		score int
		size  int64
	}
	key := norm(name)
	var best []cand
	seen := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil || ctx.Err() != nil {
			return filepath.SkipDir
		}
		if seen++; seen > 20000 {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(root, path)
		depth := strings.Count(rel, string(filepath.Separator))
		if d.IsDir() {
			if path != root && (depth >= 3 || dirSkip.MatchString(d.Name()) || d.Type()&fs.ModeSymlink != 0) {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		if !strings.EqualFold(filepath.Ext(d.Name()), ".exe") || !d.Type().IsRegular() || exeSkip.MatchString(base) {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		n, score := norm(base), -depth*4
		switch {
		case key != "" && n == key:
			score += 30
		case len(n) >= 3 && key != "" && (strings.Contains(key, n) || strings.Contains(n, key)):
			score += 20
		case strings.Contains(n, "launcher"):
			score += 4
		}
		if strings.Contains(strings.ToLower(base), "shipping") || strings.Contains(strings.ToLower(base), "win64") {
			score += 3
		}
		if info.Size() > 1<<20 {
			score += 4
		}
		best = append(best, cand{rel, score, info.Size()})
		return nil
	})
	if len(best) == 0 {
		return ""
	}
	sort.Slice(best, func(i, j int) bool {
		if best[i].score != best[j].score {
			return best[i].score > best[j].score
		}
		return best[i].size > best[j].size
	})
	return best[0].rel
}

func dedupe(list []found) []found {
	var out []found
	seen := map[string]bool{}
	for _, f := range list {
		k := strings.ToLower(filepath.Clean(f.Root))
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func scanStores(ctx context.Context, report progress) []found {
	report("Ищу игры Steam", 0, 0)
	list := steamGames(ctx, steamRoot())
	report("Ищу игры GOG Galaxy", 0, 0)
	list = append(list, gogGames(ctx)...)
	report("Ищу игры Epic Games", 0, 0)
	list = append(list, epicGames(ctx, filepath.Join(os.Getenv("ProgramData"), "Epic", "EpicGamesLauncher", "Data", "Manifests"))...)
	return dedupe(list)
}
