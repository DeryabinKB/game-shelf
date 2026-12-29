package main

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Direct URLs are user-provided. Never forward cookies, credentials, proxy
// settings or requests to loopback/private endpoints, including on redirects.
type download struct {
	URL, Path, Hash, ETag, Modified string
	Size                            int64
}

func validSource(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && (u.Port() == "" || u.Port() == "443") && !strings.Contains(u.Host, "%") && len(s) <= 4096
}
func publicIP(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.Zone() != "" {
		return false
	}
	for _, prefix := range []string{"100.64.0.0/10", "198.18.0.0/15", "192.0.0.0/24", "192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32", "2002::/16", "64:ff9b::/96", "64:ff9b:1::/48"} {
		if netip.MustParsePrefix(prefix).Contains(a) {
			return false
		}
	}
	return true
}
func dialPublic(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil || port != "443" {
		return nil, errors.New("invalid host")
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil {
		return nil, e
	}
	dialer := net.Dialer{Timeout: 12 * time.Second}
	for _, ip := range ips {
		if !publicIP(ip) {
			continue
		}
		conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if e == nil {
			return conn, nil
		}
	}
	return nil, errors.New("unavailable host")
}

var client = &http.Client{
	Transport: &http.Transport{DialContext: dialPublic, DisableCompression: true, ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 15 * time.Second, IdleConnTimeout: 30 * time.Second},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 7 || !validSource(req.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	},
	Timeout: 6 * time.Hour,
}

func filename(res *http.Response, magic []byte) (string, error) {
	_, attrs, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	name := attrs["filename"]
	if name == "" {
		name = path.Base(res.Request.URL.Path)
	}
	typ := strings.ToLower(http.DetectContentType(magic))
	if strings.Contains(typ, "html") || strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
		return "", errors.New("Открылась веб-страница. Нужна прямая ссылка на файл, без авторизации.")
	}
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:*?\"<>|") || len(name) > 190 || strings.HasPrefix(name, ".") || strings.HasSuffix(name, " ") {
		return "", errors.New("Недопустимое имя файла.")
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".zip", ".7z", ".rar", ".exe", ".msi", ".bin", ".gz", ".xz", ".bz2", ".tar", ".osz", ".osk", ".tmod", ".jar", ".mrpack":
	default:
		if strings.HasPrefix(string(magic), "PK\x03\x04") {
			name += ".zip"
		} else {
			return "", errors.New("Нужна прямая ссылка на архив, установщик или файл мода.")
		}
	}
	return name, nil
}
func intact(ctx context.Context, d download, report progress) bool {
	if physical(d.Path) != nil {
		return false
	}
	info, err := os.Stat(d.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != d.Size {
		return false
	}
	f, err := os.Open(d.Path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(h, &counter{ctx: ctx, phase: "Сверяю скачанный файл", total: d.Size, report: report}), f)
	return err == nil && n == d.Size && fmt.Sprintf("%x", h.Sum(nil)) == d.Hash
}
func fetch(ctx context.Context, c *http.Client, src, base string, prev download, report progress) (download, bool, error) {
	if !validSource(src) {
		return download{}, false, errors.New("Нужна публичная прямая ссылка HTTPS.")
	}
	if e := physical(base); e != nil {
		return download{}, false, e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", src, nil)
	if e != nil {
		return download{}, false, errors.New("Неверная ссылка.")
	}
	same := prev.URL == src && intact(ctx, prev, report)
	if e = ctx.Err(); e != nil {
		return download{}, false, e
	}
	if same && prev.ETag != "" {
		req.Header.Set("If-None-Match", prev.ETag)
	} else if same && prev.Modified != "" {
		req.Header.Set("If-Modified-Since", prev.Modified)
	}
	report("Проверяю источник", 0, 0)
	res, e := c.Do(req)
	if e != nil {
		return download{}, false, errors.New("Не удалось получить файл. Проверь доступ к источнику и ссылку.")
	}
	defer res.Body.Close()
	if res.StatusCode == 304 && same {
		return prev, false, nil
	}
	if res.StatusCode != 200 {
		return download{}, false, fmt.Errorf("Источник вернул HTTP %d. Проверь ссылку в браузере.", res.StatusCode)
	}
	body := bufio.NewReader(res.Body)
	header, _ := body.Peek(512)
	name, e := filename(res, header)
	if e != nil {
		return download{}, false, e
	}
	if len(header) == 0 {
		return download{}, false, errors.New("Получен пустой файл.")
	}
	if e = space(base, max(0, res.ContentLength)); e != nil {
		return download{}, false, e
	}
	free, e := freeBytes(base)
	if e != nil || free < 32<<20 {
		return download{}, false, errors.New("Недостаточно места.")
	}
	limit := int64(free) - (32 << 20)
	dir, e := os.MkdirTemp(base, "GameShelf-"+time.Now().Format("2006-01-02")+"-")
	if e != nil {
		return download{}, false, e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	tmp := filepath.Join(dir, ".download.part")
	out, e := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return download{}, false, e
	}
	hash := sha256.New()
	count := &counter{ctx: ctx, phase: "Скачиваю файл", total: res.ContentLength, report: report}
	n, e := io.Copy(io.MultiWriter(out, hash, count), io.LimitReader(body, limit+1))
	closeErr := out.Close()
	if e != nil || closeErr != nil || n > limit || res.ContentLength >= 0 && n != res.ContentLength {
		return download{}, false, errors.New("Загрузка прервалась. Проверь сеть и свободное место.")
	}
	if e = ctx.Err(); e != nil {
		return download{}, false, e
	}
	dest := filepath.Join(dir, name)
	result := download{URL: src, Path: dest, Hash: fmt.Sprintf("%x", hash.Sum(nil)), Size: n, ETag: res.Header.Get("ETag"), Modified: res.Header.Get("Last-Modified")}
	if same && result.Hash == prev.Hash {
		result.Path = prev.Path
		return result, false, nil
	}
	if e = internetOrigin(tmp); e != nil {
		return download{}, false, e
	}
	if e = os.Rename(tmp, dest); e != nil {
		return download{}, false, e
	}
	keep = true
	return result, true, nil
}
func unzip(ctx context.Context, d download, parent string, report progress, ask func(string) bool) (string, error) {
	if e := physical(parent); e != nil {
		return "", e
	}
	if e := physical(d.Path); e != nil {
		return "", e
	}
	f, e := os.Open(d.Path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(h, &counter{ctx: ctx, phase: "Проверяю ZIP", total: d.Size, report: report}), f)
	if e != nil || n != d.Size || fmt.Sprintf("%x", h.Sum(nil)) != d.Hash {
		return "", errors.New("Файл изменился после загрузки. Скачай его заново.")
	}
	z, e := zip.NewReader(f, n)
	if e != nil {
		return "", errors.New("Не удалось открыть ZIP.")
	}
	stage, e := extractZip(ctx, z, parent, true, report, func(total int64) bool {
		return ask("Распаковать " + filepath.Base(d.Path) + " в новую папку внутри " + parent + "?\nОбъём " + sizeText(total) + ". Старые файлы не изменятся. Запускай программы только из доверенных источников.")
	})
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(stage)
	dest := filepath.Join(parent, "GameShelf-"+d.Hash[:8]+"-"+strings.TrimPrefix(filepath.Base(stage), ".shelf-unpack-"))
	if e = os.Rename(stage, dest); e != nil {
		return "", e
	}
	return dest, nil
}

// zipName decodes names of old Windows archives, which are stored in the
// DOS code page (CP866 for Russian) rather than UTF-8.
func zipName(item *zip.File) string {
	if utf8.ValidString(item.Name) {
		return item.Name
	}
	var b strings.Builder
	for _, c := range []byte(item.Name) {
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c <= 0xAF:
			b.WriteRune(rune(0x410 + int(c) - 0x80)) // А–Я, а–п
		case c >= 0xE0 && c <= 0xEF:
			b.WriteRune(rune(0x440 + int(c) - 0xE0)) // р–я
		case c == 0xF0:
			b.WriteRune('Ё')
		case c == 0xF1:
			b.WriteRune('ё')
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// extractZip checks every entry, then unpacks the archive into a new hidden
// folder inside parent and returns it. The caller moves or removes it.
func extractZip(ctx context.Context, z *zip.Reader, parent string, mark bool, report progress, ask func(int64) bool) (string, error) {
	if len(z.File) > 200000 {
		return "", errors.New("В архиве слишком много файлов.")
	}
	var total int64
	for _, item := range z.File {
		p := strings.TrimSuffix(zipName(item), "/")
		if !fs.ValidPath(p) || p == "." || !filepath.IsLocal(p) || strings.ContainsAny(p, ":\\") || (!item.Mode().IsRegular() && !item.FileInfo().IsDir()) {
			return "", errors.New("В ZIP есть небезопасный путь или символьная ссылка.")
		}
		if _, e := filepath.Localize(p); e != nil {
			return "", e
		}
		if item.UncompressedSize64 > 1<<40 || total+int64(item.UncompressedSize64) > 1<<40 {
			return "", errors.New("Архив слишком большой.")
		}
		total += int64(item.UncompressedSize64)
	}
	if e := space(parent, total); e != nil {
		return "", e
	}
	if !ask(total) {
		return "", canceled
	}
	stage, e := os.MkdirTemp(parent, ".shelf-unpack-")
	if e != nil {
		return "", e
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(stage)
		}
	}()
	root, e := os.OpenRoot(stage)
	if e != nil {
		return "", e
	}
	defer root.Close()
	c := &counter{ctx: ctx, phase: "Распаковываю ZIP", total: total, report: report}
	for _, item := range z.File {
		if e = ctx.Err(); e != nil {
			return "", e
		}
		rel, _ := filepath.Localize(strings.TrimSuffix(zipName(item), "/"))
		if item.FileInfo().IsDir() {
			if e = root.MkdirAll(rel, 0755); e != nil {
				return "", e
			}
			continue
		}
		if e = root.MkdirAll(filepath.Dir(rel), 0755); e != nil {
			return "", e
		}
		in, e := item.Open()
		if e != nil {
			return "", e
		}
		out, e := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			in.Close()
			return "", e
		}
		n, e := io.Copy(io.MultiWriter(out, c), io.LimitReader(in, int64(item.UncompressedSize64)+1))
		in.Close()
		ce := out.Close()
		if e != nil || ce != nil || n != int64(item.UncompressedSize64) {
			return "", errors.New("Повреждён ZIP или недостаточно места.")
		}
		if mark {
			if e = internetOrigin(filepath.Join(stage, rel)); e != nil {
				return "", e
			}
		}
	}
	root.Close()
	if e = ctx.Err(); e != nil {
		return "", e
	}
	ok = true
	return stage, nil
}
func manageFile(ctx context.Context, in command, g *binding, report progress, st settings) (string, error) {
	idx := in.Index
	if in.Op == "fetch" {
		idx = -1
		for i, f := range g.Files {
			if f.URL == in.URL {
				idx = i
				break
			}
		}
	} else if idx < 0 || idx >= len(g.Files) {
		return "", errors.New("Файл не найден.")
	}
	var prev download
	if idx >= 0 {
		prev = g.Files[idx]
	}
	switch in.Op {
	case "forget":
		g.Files = append(g.Files[:idx], g.Files[idx+1:]...)
		return "Запись убрана. Файл сохранён.", nil
	case "folder":
		dir := filepath.Dir(prev.Path)
		if e := physical(dir); e != nil {
			return "", e
		}
		return "Папка открыта.", openFolder(dir)
	case "unpack":
		parent, e := pickFolder("Куда распаковать ZIP? Будет создана новая папка.")
		if e != nil {
			return "", e
		}
		dest, e := unzip(ctx, prev, parent, report, confirm)
		if e != nil {
			return "", e
		}
		if ctx.Err() == nil && confirm("ZIP распакован в "+dest+".\n\nЕсли это готовая к запуску игра, можно выбрать её EXE. Текущая привязка будет заменена, файлы и старые сохранения останутся на месте. Для мода или установщика нажми «Нет».\n\nВыбрать EXE и переключить запуск?") {
			exe, err := pickGame(dest)
			if err == nil && ctx.Err() == nil {
				g.Root, g.EXE, g.SSD, g.OnSSD = dest, exe, "", false
				return "Запуск переключён на распакованную игру. " + filepath.Join(dest, exe), nil
			}
			if err != nil && !errors.Is(err, canceled) {
				return "ZIP распакован. Привязка сохранена без изменений. " + err.Error() + " " + dest, nil
			}
		}
		_ = openFolder(dest)
		return "ZIP распакован. Запуск остался без изменений. " + dest, nil
	}
	src, dir := in.URL, ""
	if idx < 0 {
		if !validSource(src) {
			return "", errors.New("Укажи прямую ссылку HTTPS.")
		}
		// With a connected main vault, downloads go to <vault>\<game>\Моды.
		if base, e := gameVault(st.main(), g, in); e == nil {
			dir = filepath.Join(base, modsDir)
			if e = os.MkdirAll(dir, 0755); e != nil {
				return "", e
			}
		} else {
			dir, e = pickFolder("Куда сохранить загрузку? Выбери папку для файлов этой игры.")
			if e != nil {
				return "", e
			}
		}
	} else {
		src = prev.URL
		dir = filepath.Dir(filepath.Dir(prev.Path))
	}
	file, changed, e := fetch(ctx, client, src, dir, prev, report)
	if e != nil {
		return "", e
	}
	if idx < 0 {
		g.Files = append(g.Files, file)
	} else {
		g.Files[idx] = file
	}
	if !changed {
		return "Файл не изменился.", nil
	}
	if idx >= 0 {
		return "Обновление скачано отдельно. Предыдущая версия сохранена.", nil
	}
	return "Файл скачан. Проверь источник перед запуском.", nil
}
