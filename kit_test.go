package main

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKitFetch(t *testing.T) {
	dir := t.TempDir()
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	f, _ := w.Create("Tool/tool.exe")
	f.Write([]byte("tool"))
	check(t, w.Close())
	version, calls := "1", 0
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		final, _ := url.Parse("https://mirror.example.com/project/tool_v" + version + ".zip")
		r2 := r.Clone(r.Context())
		r2.URL = final
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(z.Bytes())), ContentLength: int64(z.Len()), Request: r2}, nil
	})}
	it := kitItem{ID: "t", Group: toolDir, Title: "Tool", URL: "https://example.com/latest", Unpack: "Tool"}
	e1, changed, e := kitFetch(context.Background(), c, it, dir, kitEntry{}, silent)
	check(t, e)
	if !changed || read(t, filepath.Join(dir, toolDir, "Tool", "tool.exe")) != "tool" || e1.Name != "tool_v1.zip" {
		t.Fatalf("%+v", e1)
	}
	e2, changed, e := kitFetch(context.Background(), c, it, dir, e1, silent)
	check(t, e)
	if changed || e2 != e1 {
		t.Fatal("same version downloaded again")
	}
	version = "2"
	_, changed, e = kitFetch(context.Background(), c, it, dir, e1, silent)
	check(t, e)
	if !changed {
		t.Fatal("update missed")
	}
	left, _ := filepath.Glob(filepath.Join(dir, toolDir, ".shelf-*"))
	if len(left) != 0 || calls != 3 {
		t.Fatal(left, calls)
	}
	fixed := kitItem{ID: "f", Group: libDir, Title: "Lib", URL: "https://example.com/x", File: "lib.exe"}
	_, _, e = kitFetch(context.Background(), c, fixed, dir, kitEntry{}, silent)
	check(t, e)
	if _, e := os.Stat(filepath.Join(dir, libDir, "lib.exe")); e != nil {
		t.Fatal(e)
	}
}

func TestKitScripts(t *testing.T) {
	dir := t.TempDir()
	check(t, writeScripts(dir))
	install := read(t, filepath.Join(dir, libDir, "install.ps1"))
	if !strings.HasPrefix(install, "\ufeff") || !strings.HasPrefix(read(t, filepath.Join(dir, "check.ps1")), "\ufeff") {
		t.Fatal("BOM")
	}
	for _, it := range kitItems {
		if it.Group == libDir && it.File != "" && !strings.Contains(install, "'"+it.File+"'") {
			t.Fatal(it.ID)
		}
		if it.Group != "Ссылки" && it.URL == "" && it.GitHub == "" && it.Kind != "dism" {
			t.Fatal("no source", it.ID)
		}
	}
}
