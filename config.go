package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type config struct {
	dir     string
	gameDir string
	playDir string
	client  string
	version string
	account string
	width   int
	height  int
	fpsCap  int
}

func homeDir() string {
	if d := os.Getenv("BEDROCK_HEADLESS_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "bedrock-headless")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "bedrock-headless")
}

func loadConfig(dir string) (*config, error) {
	c := &config{dir: dir, gameDir: dir, client: "mcpelauncher-client", width: 640, height: 360, fpsCap: 5}
	kv, err := readTOML(filepath.Join(dir, "config.toml"))
	if err != nil {
		return nil, err
	}
	env := func(key string) string { return os.Getenv("BEDROCK_HEADLESS_" + strings.ToUpper(key)) }
	for _, key := range []string{"client", "game_dir", "play_dir", "version", "account", "width", "height", "fps_cap"} {
		v, ok := kv[key]
		if e := env(key); e != "" {
			v, ok = e, true
		}
		if !ok {
			continue
		}
		switch key {
		case "client":
			c.client = v
		case "game_dir":
			c.gameDir = v
		case "play_dir":
			c.playDir = v
		case "version":
			c.version = v
		case "account":
			c.account = v
		default:
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("config %s: %q is not a number", key, v)
			}
			*map[string]*int{"width": &c.width, "height": &c.height, "fps_cap": &c.fpsCap}[key] = n
		}
	}
	if !filepath.IsAbs(c.gameDir) {
		c.gameDir = filepath.Join(dir, c.gameDir)
	}
	if c.playDir == "" {
		c.playDir = c.game("data")
	} else if !filepath.IsAbs(c.playDir) {
		c.playDir = filepath.Join(dir, c.playDir)
	}
	return c, nil
}

func (c *config) path(parts ...string) string {
	return filepath.Join(append([]string{c.dir}, parts...)...)
}

func (c *config) game(parts ...string) string {
	return filepath.Join(append([]string{c.gameDir}, parts...)...)
}

// readTOML reads flat `key = value` lines; that is all the config needs.
func readTOML(path string) (map[string]string, error) {
	kv := map[string]string{}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return kv, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		line := strings.TrimSpace(s.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected key = value", path, n)
		}
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, `"`) {
			if v, err = strconv.Unquote(v); err != nil {
				return nil, fmt.Errorf("%s:%d: bad string", path, n)
			}
		} else if i := strings.Index(v, "#"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		kv[strings.TrimSpace(k)] = v
	}
	return kv, s.Err()
}

// setTOML sets one string key in the config file and keeps the other lines.
func setTOML(path, key, value string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	line := key + " = " + strconv.Quote(value)
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	found := false
	for i, l := range lines {
		if k, _, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == key {
			lines[i], found = line, true
		}
	}
	if !found {
		lines = append(lines, line)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}
