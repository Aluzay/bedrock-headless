package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RestartFU/bedrock-headless/internal/play"
)

const updatesMod = "https://github.com/minecraft-linux/mcpelauncher-updates/releases/latest/download/mcpelauncher-updates-x86_64-release.zip"

func download(ctx context.Context, cfg *config, version string) error {
	c, err := loadGoogle(cfg)
	if err != nil {
		return err
	}
	if c.AndroidID == "" {
		if c, err = play.Checkin(ctx, c); err != nil {
			return err
		}
		if err := saveGoogle(cfg, c); err != nil {
			return err
		}
	}
	var code int
	if version == "" {
		version, code, err = play.Latest(ctx, c)
	} else {
		code, err = play.CodeFor(ctx, version)
	}
	if err != nil {
		return err
	}
	dir := cfg.game("versions", version)
	if _, err := os.Stat(filepath.Join(dir, "lib", "x86_64", "libminecraftpe.so")); err == nil {
		fmt.Fprintln(os.Stderr, version, "is already downloaded")
	} else {
		fmt.Fprintf(os.Stderr, "Downloading Minecraft %s (%d)\n", version, code)
		last := int64(-1)
		err := play.Download(ctx, c, code, dir, func(done, total int64) {
			if total > 0 && done*10/total != last {
				last = done * 10 / total
				fmt.Fprintf(os.Stderr, "  %d%%\n", last*10)
			}
		})
		if err != nil {
			return err
		}
	}
	if newerOrEqual(version, "1.21.121") {
		if err := downloadMod(ctx, cfg.game("mods", "mcpelauncher-updates", version, "x86_64")); err != nil {
			return fmt.Errorf("mcpelauncher-updates mod: %w", err)
		}
	}
	fmt.Fprintln(os.Stderr, "Ready:", version)
	return nil
}

// downloadMod fetches the mod that newer game versions need to pass Google Play's license check.
func downloadMod(ctx context.Context, dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "libmcpelauncher-updates.so")); err == nil {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", updatesMod, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("GET %s: %s", updatesMod, res.Status)
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	tmp := dir + ".tmp"
	os.RemoveAll(tmp)
	for _, f := range zr.File {
		name := filepath.Clean(f.Name)
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue
		}
		if err := extractFile(f, filepath.Join(tmp, name)); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(tmp, "libmcpelauncher-updates.so")); err != nil {
		return fmt.Errorf("unexpected archive layout: %w", err)
	}
	return os.Rename(tmp, dir)
}

func extractFile(f *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

func newerOrEqual(a, b string) bool {
	return compareVersions(a, b) >= 0
}

func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func installedVersions(cfg *config) []string {
	entries, _ := os.ReadDir(cfg.game("versions"))
	var out []string
	for _, e := range entries {
		if _, err := os.Stat(cfg.game("versions", e.Name(), "lib", "x86_64", "libminecraftpe.so")); err == nil {
			out = append(out, e.Name())
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && compareVersions(out[j], out[j-1]) > 0; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
