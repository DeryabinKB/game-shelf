package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func contains(root, path string) bool {
	rel, e := filepath.Rel(root, path)
	return e == nil && filepath.IsLocal(rel)
}
func physical(path string) error {
	if !localDir(path) {
		return errors.New("Используй локальный диск.")
	}
	for {
		if linkLike(path) {
			return fmt.Errorf("Путь недоступен или содержит ссылку: %s", path)
		}
		up := filepath.Dir(path)
		if up == path {
			break
		}
		path = up
	}
	return nil
}
func pickGame(root string) (string, error) {
	if filepath.Dir(root) == root {
		return "", errors.New("Укажи папку игры, а не весь диск.")
	}
	path, e := pickExe(root)
	if e != nil {
		return "", e
	}
	rel, e := filepath.Rel(root, path)
	if e != nil {
		return "", e
	}
	_, e = gamePath(root, rel)
	return rel, e
}
func gamePath(root, rel string) (string, error) {
	if root == "" || !filepath.IsLocal(rel) || !strings.EqualFold(filepath.Ext(rel), ".exe") || strings.Contains(rel, ":") {
		return "", errors.New("Укажи EXE внутри папки игры.")
	}
	full := filepath.Join(root, rel)
	if e := physical(full); e != nil {
		return "", e
	}
	f, e := os.Stat(full)
	if e != nil || !f.Mode().IsRegular() {
		return "", errors.New("EXE недоступен. Выбери игру заново.")
	}
	return full, nil
}

type fileEntry struct {
	rel   string
	size  int64
	mtime time.Time
	dir   bool
}

func scanFiles(ctx context.Context, src string) ([]fileEntry, int64, error) {
	var entries []fileEntry
	var size int64
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 || linkLike(path) {
			return fmt.Errorf("В папке обнаружена ссылка или точка соединения: %s", path)
		}
		if path == src {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("Нестандартный файл: %s", path)
		}
		rel, e := filepath.Rel(src, path)
		if e != nil {
			return e
		}
		// NTFS may touch a folder's time after its last write; only files are compared by time.
		entry := fileEntry{rel, info.Size(), info.ModTime(), d.IsDir()}
		if entry.dir {
			entry.size, entry.mtime = 0, time.Time{}
		}
		entries = append(entries, entry)
		if !d.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return entries, size, err
}
func sizeText(n int64) string { return fmt.Sprintf("%.2f ГиБ", float64(n)/(1<<30)) }
func space(dir string, n int64) error {
	free, e := freeBytes(dir)
	if e != nil {
		return errors.New("Не удалось узнать свободное место на диске.")
	}
	if n < 0 || uint64(n)+(32<<20) > free {
		return fmt.Errorf("Нужно %s и запас 32 МиБ. Свободно %s.", sizeText(n), sizeText(int64(free)))
	}
	return nil
}

type counter struct {
	ctx         context.Context
	done, total int64
	phase       string
	report      progress
}

func (c *counter) Write(p []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	c.done += int64(len(p))
	c.report(c.phase, c.done, c.total)
	return len(p), nil
}
func copyChecked(root *os.Root, src, stage string, entry fileEntry, c *counter, strict bool) error {
	current := filepath.Join(src, entry.rel)
	if linkLike(current) {
		return errors.New("Состав папки изменился. Повтори копирование.")
	}
	path := filepath.Join(stage, entry.rel)
	if entry.dir {
		return os.Mkdir(path, 0755)
	}
	in, e := root.Open(entry.rel)
	if e != nil {
		return e
	}
	defer in.Close()
	dst, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(dst, hash, c), io.LimitReader(in, entry.size+1))
	closeErr := dst.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	srcInfo, e := in.Stat()
	if e != nil || n != entry.size || !srcInfo.ModTime().Equal(entry.mtime) {
		return errors.New("Файл изменился. Закрой игру и повтори.")
	}
	check, e := os.Open(path)
	if e != nil {
		return e
	}
	defer check.Close()
	got := sha256.New()
	if _, e = io.Copy(io.MultiWriter(got, c), check); e != nil {
		return e
	}
	if !equalHash(hash.Sum(nil), got.Sum(nil)) {
		return fmt.Errorf("Ошибка проверки копии %s", entry.rel)
	}
	// Vault drives may be exFAT, which has no place for the download mark.
	if e = copyOrigin(current, path); e != nil && strict {
		return e
	}
	return os.Chtimes(path, entry.mtime, entry.mtime)
}
func equalHash(a, b []byte) bool { return string(a) == string(b) }
func copyGame(ctx context.Context, src, parent string, report progress, ask func(string) bool) (string, error) {
	if filepath.Dir(src) == src {
		return "", errors.New("Нельзя копировать весь диск.")
	}
	if e := physical(src); e != nil {
		return "", e
	}
	if e := physical(parent); e != nil {
		return "", e
	}
	dest := filepath.Join(parent, filepath.Base(src))
	if contains(src, parent) || contains(src, dest) {
		return "", errors.New("Нельзя копировать игру внутрь её папки.")
	}
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return "", errors.New("Папка с таким именем уже есть. Укажи другое место.")
	}
	return dest, copyTree(ctx, src, dest, report, func(size int64) bool {
		return ask("Закрой игру перед копированием.\n\nИз " + src + "\nВ " + dest + "\nОбъём " + sizeText(size) + "\n\nОригинал останется на месте. После проверки запуск переключится на копию. Продолжить?")
	})
}

// copyTree copies src to the new folder dest through a hidden staging folder,
// verifying every file. ask, when set, confirms the size first. Game copies
// (ask set) keep download marks strictly; vault copies may drop them.
func copyTree(ctx context.Context, src, dest string, report progress, ask func(int64) bool) error {
	parent := filepath.Dir(dest)
	if filepath.Dir(src) == src {
		return errors.New("Нельзя копировать весь диск.")
	}
	if e := physical(src); e != nil {
		return e
	}
	if e := physical(parent); e != nil {
		return e
	}
	if contains(src, dest) || contains(dest, src) || strings.EqualFold(filepath.Clean(src), filepath.Clean(dest)) {
		return errors.New("Нельзя копировать папку внутрь самой себя.")
	}
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return errors.New("Папка с таким именем уже есть. Укажи другое место.")
	}
	report("Считаю объём", 0, 0)
	entries, size, e := scanFiles(ctx, src)
	if e != nil {
		return e
	}
	if e = space(parent, size); e != nil {
		return e
	}
	if ask != nil && !ask(size) {
		return canceled
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	stage, e := os.MkdirTemp(parent, ".shelf-copy-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	root, e := os.OpenRoot(src)
	if e != nil {
		return e
	}
	defer root.Close()
	c := &counter{ctx: ctx, total: 2 * size, phase: "Копирую и сверяю SHA-256", report: report}
	for _, item := range entries {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = copyChecked(root, src, stage, item, c, ask != nil); e != nil {
			return e
		}
	}
	report("Сверяю состав папки", 0, 0)
	after, _, e := scanFiles(ctx, src)
	if e != nil {
		return e
	}
	if len(after) != len(entries) {
		return errors.New("Список файлов изменился. Повтори копирование.")
	}
	for i, x := range after {
		if x != entries[i] {
			return errors.New("Папка изменилась во время копирования. Закрой игру и попробуй ещё раз.")
		}
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	root.Close()
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return errors.New("Место назначения уже занято.")
	}
	return os.Rename(stage, dest)
}
