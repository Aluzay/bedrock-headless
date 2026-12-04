package play

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type apkPart struct {
	url  string
	size int64
}

func Download(ctx context.Context, c Creds, code int, dir string, progress func(done, total int64)) error {
	a, err := newAPI(ctx, c)
	if err != nil {
		return err
	}
	r, err := a.call(ctx, "GET", fmt.Sprintf("delivery?doc=%s&ot=1&vc=%d&fdcf=1&fdcf=2", minecraft, code), nil, false)
	if err != nil {
		return err
	}
	dd := r.get(1, 21, 2)
	if dd.str(3) == "" {
		return fmt.Errorf("google play has no download of Minecraft %d for this account: it must own Minecraft, and beta versions need the beta program", code)
	}
	cookie := dd.get(5)
	parts := []apkPart{{dd.str(3), int64(dd.num(1))}}
	for _, s := range dd.all(15) {
		parts = append(parts, apkPart{s.str(5), int64(s.num(2))})
	}
	var total, done int64
	for _, p := range parts {
		total += p.size
	}
	if progress == nil {
		progress = func(int64, int64) {}
	}

	dir = filepath.Clean(dir)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "."+filepath.Base(dir)+".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "out")
	for i, p := range parts {
		apk := filepath.Join(tmp, fmt.Sprintf("%d.apk", i))
		err := fetch(ctx, p.url, cookie.str(1)+"="+cookie.str(2), apk, func(n int64) {
			done += n
			progress(done, total)
		})
		if err != nil {
			return err
		}
		if err := extract(apk, out, i == 0); err != nil {
			return err
		}
		os.Remove(apk)
	}
	if _, err := os.Stat(filepath.Join(out, "lib", deviceABI, "libminecraftpe.so")); err != nil {
		return errors.New("the downloaded apks have no lib/" + deviceABI + "/libminecraftpe.so")
	}
	old := filepath.Join(tmp, "old")
	if err := os.Rename(dir, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(out, dir); err != nil {
		os.Rename(old, dir)
		return err
	}
	return nil
}

func fetch(ctx context.Context, url, cookie, path string, add func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "AndroidDownloadManager/"+deviceRelease+" (Linux; U; Android "+deviceRelease+"; "+deviceModel+" Build/"+deviceBuildID+")")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("downloading an apk failed with status %d", resp.StatusCode)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.TeeReader(resp.Body, counter(add)))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

type counter func(int64)

func (c counter) Write(p []byte) (int, error) {
	c(int64(len(p)))
	return len(p), nil
}

func extract(apk, out string, base bool) error {
	z, err := zip.OpenReader(apk)
	if err != nil {
		return fmt.Errorf("bad apk: %w", err)
	}
	defer z.Close()
	for _, f := range z.File {
		name := keep(f.Name, base)
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe path in apk: %q", f.Name)
		}
		if err := extractFile(f, filepath.Join(out, filepath.FromSlash(name))); err != nil {
			return err
		}
	}
	return nil
}

func keep(name string, base bool) string {
	switch {
	case strings.HasPrefix(name, "assets/"), strings.HasPrefix(name, "lib/") && len(name) > 4:
		return name
	case strings.HasPrefix(name, "res/raw/") && len(name) > 8:
		return "assets/" + name[8:]
	case name == "res/drawable-xxxhdpi-v4/icon.png":
		return "assets/icon.png"
	case base && name == "AndroidManifest.xml":
		return name
	}
	return ""
}

func extractFile(f *zip.File, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}
