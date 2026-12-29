package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(path), 0700))
	check(t, os.WriteFile(path, []byte(data), 0600))
}

func TestSteamLibrary(t *testing.T) {
	ctx := context.Background()
	main, extra := t.TempDir(), t.TempDir()
	write(t, filepath.Join(main, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+strings.ReplaceAll(main, `\`, `\\`)+`" }
	// comment
	"1" { "path" "`+strings.ReplaceAll(extra, `\`, `\\`)+`" "apps" { "413150" "1" } }
}`)
	write(t, filepath.Join(extra, "steamapps", "appmanifest_413150.acf"), `"AppState" { "appid" "413150" "name" "Stardew Valley" "installdir" "Stardew Valley" "StateFlags" "4" }`)
	write(t, filepath.Join(extra, "steamapps", "appmanifest_228980.acf"), `"AppState" { "appid" "228980" "name" "Steamworks Common Redistributables" "installdir" "Steamworks Shared" "StateFlags" "4" }`)
	write(t, filepath.Join(extra, "steamapps", "appmanifest_1.acf"), `"AppState" { "appid" "1" "name" "Half" "installdir" "..\\evil" "StateFlags" "4" }`)
	game := filepath.Join(extra, "steamapps", "common", "Stardew Valley")
	write(t, filepath.Join(game, "Stardew Valley.exe"), "x")
	write(t, filepath.Join(game, "unins000.exe"), "x")
	write(t, filepath.Join(game, "_CommonRedist", "vcredist.exe"), "x")
	write(t, filepath.Join(extra, "steamapps", "common", "Steamworks Shared", "a.exe"), "x")
	list := steamGames(ctx, main)
	if len(list) != 1 || list[0].Steam != "413150" || list[0].Root != game || list[0].EXE != "Stardew Valley.exe" {
		t.Fatalf("%+v", list)
	}
	if _, e := parseKV(`"a" { "b" "c"`); e == nil {
		t.Fatal("unterminated")
	}
}

func TestFindExeAndFolder(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Hollow.Knight.v1.5.78", "hollow_knight.exe"), strings.Repeat("x", 100))
	write(t, filepath.Join(dir, "Hollow.Knight.v1.5.78", "UnityCrashHandler64.exe"), strings.Repeat("x", 9000))
	write(t, filepath.Join(dir, "Unreal Game", "Unreal Game.exe"), "x")
	write(t, filepath.Join(dir, "Unreal Game", "UnrealGame", "Binaries", "Win64", "UnrealGame-Win64-Shipping.exe"), "x")
	write(t, filepath.Join(dir, "GOG Thing", "goggame-1.info"), `{"name":"Real Name","playTasks":[{"isPrimary":true,"type":"FileTask","path":"bin/run.exe"}]}`)
	write(t, filepath.Join(dir, "GOG Thing", "bin", "run.exe"), "x")
	write(t, filepath.Join(dir, "GOG Thing", "steam_appid.txt"), "12345\n")
	write(t, filepath.Join(dir, "Docs", "readme.txt"), "x")
	list := dedupe(scanFolder(ctx, dir))
	got := map[string]found{}
	for _, f := range list {
		got[f.Name] = f
	}
	if len(list) != 3 || got["Hollow Knight"].EXE != "hollow_knight.exe" || got["Unreal Game"].EXE != "Unreal Game.exe" {
		t.Fatalf("%+v", list)
	}
	if g := got["Real Name"]; g.Store != "gog" || g.EXE != filepath.Join("bin", "run.exe") || g.Steam != "12345" {
		t.Fatalf("%+v", g)
	}
	one := scanFolder(ctx, filepath.Join(dir, "Unreal Game"))
	if len(one) != 1 || one[0].Name != "Unreal Game" {
		t.Fatalf("%+v", one)
	}
}

func TestEpic(t *testing.T) {
	dir, game := t.TempDir(), t.TempDir()
	write(t, filepath.Join(game, "Bin", "Game.exe"), "x")
	write(t, filepath.Join(dir, "a.item"), `{"DisplayName":"Epic Game","InstallLocation":"`+strings.ReplaceAll(game, `\`, `\\`)+`","LaunchExecutable":"Bin/Game.exe","AppName":"Fennel","AppCategories":["public","games"]}`)
	write(t, filepath.Join(dir, "b.item"), `{"DisplayName":"DLC","InstallLocation":"`+strings.ReplaceAll(game, `\`, `\\`)+`","AppName":"X","MainGameAppName":"Fennel"}`)
	list := epicGames(context.Background(), dir)
	if len(list) != 1 || list[0].Epic != "Fennel" || list[0].EXE != filepath.Join("Bin", "Game.exe") {
		t.Fatalf("%+v", list)
	}
}

func TestSavesBackupRestore(t *testing.T) {
	ctx := context.Background()
	home, vault := t.TempDir(), t.TempDir()
	saves := filepath.Join(home, "Roaming", "StardewValley", "Saves")
	write(t, filepath.Join(saves, "Farm_1", "Farm_1"), "day 1")
	write(t, filepath.Join(home, "LocalLow", "Team Cherry", "Hollow Knight", "user1.dat"), "hk")
	places := savePlaces{Roaming: filepath.Join(home, "Roaming"), LocalLow: filepath.Join(home, "LocalLow")}
	spots := findSaves(ctx, "Stardew Valley", "413150", "", places)
	if len(spots) == 0 || spots[0].Path != saves || !spots[0].Known {
		t.Fatalf("%+v", spots)
	}
	if s := findSaves(ctx, "Hollow Knight", "", "", places); len(s) != 1 || filepath.Base(s[0].Path) != "Hollow Knight" {
		t.Fatalf("%+v", s)
	}
	if folderName(`Ruins: CON?`, "id") != "Ruins CON" || folderName("con", "id") != "id" || folderName(" .. ", "id") != "id" {
		t.Fatal("folder name")
	}
	g := binding{Saves: saves}
	base, e := gameVault(vault, &g, command{ID: "x", Name: "Stardew Valley"})
	check(t, e)
	if g.Folder != "Stardew Valley" {
		t.Fatal(g.Folder)
	}
	name, e := backupSaves(ctx, base, &g, "", silent)
	check(t, e)
	write(t, filepath.Join(saves, "Farm_1", "Farm_1"), "day 2 broken")
	write(t, filepath.Join(saves, "new.tmp"), "x")
	check(t, restoreSaves(ctx, base, &g, name, silent, accept))
	if read(t, filepath.Join(saves, "Farm_1", "Farm_1")) != "day 1" {
		t.Fatal("restore")
	}
	if _, e := os.Stat(filepath.Join(saves, "new.tmp")); e == nil {
		t.Fatal("stale file")
	}
	list := listBackups(ctx, base)
	if len(list) != 2 || !strings.HasSuffix(list[0].Name, "_before") || list[1].Name != name {
		t.Fatalf("%+v", list)
	}
	if restoreSaves(ctx, base, &g, `..\x`, silent, accept) == nil {
		t.Fatal("bad name")
	}
	leftovers, _ := filepath.Glob(saves + ".shelf-*")
	if len(leftovers) != 0 {
		t.Fatal(leftovers)
	}
	dir := filepath.Join(base, savesDir)
	for _, n := range []string{"2020-01-01_000001_auto", "2020-01-01_000002_auto", "2020-01-01_000003_auto"} {
		check(t, os.Mkdir(filepath.Join(dir, n), 0700))
	}
	pruneAuto(dir, 2)
	if _, e := os.Stat(filepath.Join(dir, "2020-01-01_000001_auto")); e == nil {
		t.Fatal("prune")
	}
	if _, e := os.Stat(filepath.Join(dir, name)); e != nil {
		t.Fatal("manual copy pruned")
	}
}

func TestModsVault(t *testing.T) {
	ctx := context.Background()
	src, base, mods := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "Cool Mod.zip"), "")
	f, e := os.Create(filepath.Join(src, "Cool Mod.zip"))
	check(t, e)
	z := zip.NewWriter(f)
	w, _ := z.Create("CoolMod/manifest.json")
	w.Write([]byte("{}"))
	check(t, z.Close())
	check(t, f.Close())
	n, e := copyFiles(ctx, []string{filepath.Join(src, "Cool Mod.zip"), filepath.Join(src, "Cool Mod.zip")}, filepath.Join(base, modsDir), silent)
	check(t, e)
	items := listItems(ctx, filepath.Join(base, modsDir), true)
	if n != 2 || len(items) != 2 || items[0].Name != "Cool Mod (2).zip" {
		t.Fatalf("%+v", items)
	}
	dest, e := installMod(ctx, base, "Cool Mod.zip", mods, silent, accept)
	check(t, e)
	if dest != filepath.Join(mods, "CoolMod") || read(t, filepath.Join(dest, "manifest.json")) != "{}" {
		t.Fatal(dest)
	}
	if _, e := installMod(ctx, base, "Cool Mod.zip", mods, silent, accept); e == nil {
		t.Fatal("overwrote mod")
	}
	if _, e := installMod(ctx, base, `..\Cool Mod.zip`, mods, silent, accept); e == nil {
		t.Fatal("path")
	}
	left, _ := filepath.Glob(filepath.Join(mods, ".shelf-*"))
	if len(left) != 0 {
		t.Fatal(left)
	}
}

func TestAdopt(t *testing.T) {
	src, _, rel := fixture(t)
	a := launcher{dir: t.TempDir(), found: []found{{Name: "Моя игра", Store: "folder", Root: src, EXE: rel}, {Name: "Без EXE", Store: "steam", Root: src, EXE: "missing.exe"}}}
	db := library{}
	_, e := a.run(context.Background(), command{Op: "adopt", Pairs: []pair{{"g1", 0}, {"g2", 1}, {"../x", 0}, {"g3", 9}}}, db, silent)
	check(t, e)
	db, e = a.load()
	check(t, e)
	if len(db) != 2 || db["g1"].EXE != rel || db["g2"].EXE != "" || db["g2"].Store != "steam" {
		t.Fatalf("%+v", db)
	}
}

func TestZipNameCP866(t *testing.T) {
	// "Справка/файл.txt" in CP866, as old Windows archivers store it.
	f := &zip.File{FileHeader: zip.FileHeader{Name: "\x91\xaf\xe0\xa0\xa2\xaa\xa0/\xe4\xa0\xa9\xab.txt"}}
	if got := zipName(f); got != "Справка/файл.txt" {
		t.Fatalf("got %q", got)
	}
	f.Name = "ok/имя.txt"
	if zipName(f) != "ok/имя.txt" {
		t.Fatal("UTF-8 name changed")
	}
}
