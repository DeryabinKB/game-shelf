//go:build !windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func notify(s string)                   { fmt.Fprintln(os.Stderr, s) }
func confirm(string) bool               { return false }
func showWindow(dir, url string) error  { fmt.Println(url); select {} }
func pickFolder(string) (string, error) { return "", canceled }
func pickExe(string) (string, error)    { return "", canceled }
func freeBytes(dir string) (uint64, error) {
	var s syscall.Statfs_t
	e := syscall.Statfs(dir, &s)
	return s.Bavail * uint64(s.Bsize), e
}
func linkLike(p string) bool               { f, e := os.Lstat(p); return e != nil || f.Mode()&os.ModeSymlink != 0 }
func localDir(dir string) bool             { return filepath.IsAbs(dir) }
func openSteam(string) error               { return canceled }
func openFolder(string) error              { return canceled }
func launchGame(string) error              { return canceled }
func copyOrigin(string, string) error      { return nil }
func internetOrigin(string) error          { return nil }
func openEpic(string) error                { return canceled }
func launchTracked(string) (func(), error) { return nil, canceled }
func pickFiles(string) ([]string, error)   { return nil, canceled }
func steamRoot() string                    { return "" }
func gogGames(context.Context) []found     { return nil }
func userPlaces() savePlaces {
	h, _ := os.UserHomeDir()
	return savePlaces{Home: h}
}
func runPowerShell(context.Context, string, bool, bool) error { return canceled }
