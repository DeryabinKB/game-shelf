package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func silent(string, int64, int64) {}
func accept(string) bool          { return true }
func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	check(t, err)
	return string(b)
}
func fixture(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	src, ssd, rel := filepath.Join(dir, "Моя игра"), filepath.Join(dir, "SSD"), filepath.Join("bin", "Игра.EXE")
	check(t, os.MkdirAll(filepath.Dir(filepath.Join(src, rel)), 0700))
	check(t, os.MkdirAll(filepath.Join(src, "пусто"), 0700))
	check(t, os.MkdirAll(ssd, 0700))
	check(t, os.WriteFile(filepath.Join(src, rel), []byte("test game"), 0600))
	return src, ssd, rel
}
func TestCopyAndSwitch(t *testing.T) {
	src, ssd, rel := fixture(t)
	ctx := context.Background()
	var n, total int64
	copyDir, e := copyGame(ctx, src, ssd, func(_ string, b, m int64) {
		if m > 0 {
			n, total = b, m
		}
	}, accept)
	check(t, e)
	if n != 18 || total != n {
		t.Fatal(n, total)
	}
	for _, dir := range []string{src, copyDir} {
		if read(t, filepath.Join(dir, rel)) != "test game" {
			t.Fatal(dir)
		}
		_, err := os.Stat(filepath.Join(dir, "пусто"))
		check(t, err)
	}
	if _, err := copyGame(ctx, src, ssd, silent, accept); err == nil {
		t.Fatal("overwritten")
	}
	a := launcher{dir: t.TempDir()}
	db := library{"game": {Root: src, SSD: copyDir, EXE: rel, OnSSD: true}}
	for _, op := range []string{"original", "ssd", "unbind"} {
		_, e = a.run(ctx, command{ID: "game", Op: op}, db, silent)
		check(t, e)
		db, e = a.load()
		check(t, e)
		if db["game"].active() != map[string]string{"original": src, "ssd": copyDir, "unbind": ""}[op] {
			t.Fatal(op)
		}
	}
	if read(t, filepath.Join(copyDir, rel)) != "test game" {
		t.Fatal("removed game")
	}
}
func TestCopyFailures(t *testing.T) {
	src, ssd, rel := fixture(t)
	for _, p := range []string{filepath.Join("..", "other.exe"), filepath.Join(src, rel), "script.cmd", "missing.exe", "test:part.exe"} {
		if _, err := gamePath(src, p); err == nil {
			t.Fatal(p)
		}
	}
	ctx := context.Background()
	if _, err := copyGame(ctx, src, filepath.Dir(filepath.Join(src, rel)), silent, accept); err == nil {
		t.Fatal("nested")
	}
	if _, err := copyGame(ctx, src, ssd, silent, func(string) bool { return false }); err == nil {
		t.Fatal("declined")
	}
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := copyGame(c, src, ssd, func(_ string, n, total int64) {
		if n > 0 {
			cancel()
		}
	}, accept); err == nil {
		t.Fatal("canceled")
	}
	if _, err := copyGame(ctx, src, ssd, silent, func(string) bool {
		check(t, os.WriteFile(filepath.Join(src, rel), []byte("game updated"), 0600))
		return true
	}); err == nil {
		t.Fatal("changed file")
	}
	files, err := os.ReadDir(ssd)
	check(t, err)
	if len(files) != 0 {
		t.Fatal("partial copy")
	}
	if os.Symlink(src, filepath.Join(src, "loop")) == nil {
		if _, err := copyGame(ctx, src, ssd, silent, accept); err == nil {
			t.Fatal("link")
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func TestDownloads(t *testing.T) {
	for _, s := range []string{"http://example.org/a", "https://user:pass@example.org", "file:///example", "https://example.org:8080"} {
		if validSource(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.1", "100.65.0.1", "::ffff:192.168.10.1", "::1", "fc00::1"} {
		if publicIP(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
	body := "hello"
	dir := t.TempDir()
	etag, conditional := "v1", false
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		code := 200
		if r.Header.Get("If-None-Match") != "" && r.Header.Get("If-None-Match") == etag {
			code = 304
			conditional = true
		}
		h := http.Header{}
		h.Set("ETag", etag)
		return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r}, nil
	})}
	get := func(prev download) (download, bool) {
		d, newFile, err := fetch(context.Background(), client, "https://example.com/a.zip", dir, prev, silent)
		check(t, err)
		return d, newFile
	}
	a, ok := get(download{})
	if !ok || read(t, a.Path) != body {
		t.Fatal("new file")
	}
	b, ok := get(a)
	if ok || !conditional || b != a {
		t.Fatal("conditional download")
	}
	etag = ""
	b, ok = get(a)
	if ok || b.Path != a.Path {
		t.Fatal("unchanged hash")
	}
	body = "world"
	c, ok := get(b)
	if !ok || c.Path == b.Path || read(t, c.Path) != "world" || read(t, a.Path) != "hello" {
		t.Fatal("update")
	}
	check(t, os.WriteFile(c.Path, []byte("WRONG"), 0600))
	d, ok := get(c)
	if !ok || read(t, d.Path) != body {
		t.Fatal("corrupt file")
	}
	body = "<!doctype html><title>Error</title>"
	if _, _, err := fetch(context.Background(), client, "https://example.com/a.zip", dir, d, silent); err == nil {
		t.Fatal("accepted HTML")
	}
}
func TestZip(t *testing.T) {
	for _, name := range []string{"Game/bin/file.exe", "../evil.exe", "/absolute.exe", "c:/evil", "a\\..\\b"} {
		dir := t.TempDir()
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, e := w.Create(name)
		check(t, e)
		_, e = io.WriteString(f, "test")
		check(t, e)
		check(t, w.Close())
		d := download{Hash: fmt.Sprintf("%x", sha256.Sum256(b.Bytes())), Path: filepath.Join(dir, "game.zip"), Size: int64(b.Len())}
		check(t, os.WriteFile(d.Path, b.Bytes(), 0600))
		dest, e := unzip(context.Background(), d, dir, silent, accept)
		if name == "Game/bin/file.exe" {
			check(t, e)
			if read(t, filepath.Join(dest, name)) != "test" {
				t.Fatal("unzip")
			}
			d.Hash = "invalid"
			if _, err := unzip(context.Background(), d, dir, silent, accept); err == nil {
				t.Fatal("modified file")
			}
		} else if e == nil {
			t.Fatal(name)
		}
	}
}
func TestAPI(t *testing.T) {
	a := launcher{dir: t.TempDir()}
	for _, v := range []struct {
		origin, path string
		code         int
	}{
		{"https://example.com", `{"op":"list"}`, 403}, {"http://" + address, `{"op":"launch","exe":"anything.exe"}`, 400}, {"http://" + address, `{"op":"list"}`, 200},
	} {
		req := httptest.NewRequest("POST", "http://"+address+"/pc", strings.NewReader(v.path))
		req.Header.Set("Origin", v.origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Game-Shelf", "1")
		w := httptest.NewRecorder()
		a.serve(w, req)
		if w.Code != v.code || v.code == 200 && !json.Valid(w.Body.Bytes()) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
