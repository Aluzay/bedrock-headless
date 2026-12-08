package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/RestartFU/bedrock-headless/internal/play"
)

const usage = `bedrock-headless runs Minecraft Bedrock off-screen for agents.

  bedrock-headless login google        sign in with the Google account that owns the game
  bedrock-headless download [VERSION]  download the game (default: the newest)
  bedrock-headless account add NAME    add a Microsoft (Xbox) account with a device code
  bedrock-headless account list
  bedrock-headless account use NAME    sign in as NAME on the next launch
  bedrock-headless account remove NAME
  bedrock-headless mcp                 serve the MCP tools on stdin/stdout
  bedrock-headless doctor              report platform and client availability (no login)

Everything lives in one directory: --dir, $BEDROCK_HEADLESS_DIR or ~/.config/bedrock-headless.
Copy it to move to another machine.
`

func main() {
	// The game client runs us to get the Google login for the license check.
	if slices.Contains(os.Args, "--request-google-credentials") {
		os.Exit(printGoogleCredentials())
	}
	args := os.Args[1:]
	dir := homeDir()
	if len(args) >= 2 && args[0] == "--dir" {
		dir, args = args[1], args[2:]
	} else if len(args) >= 1 && strings.HasPrefix(args[0], "--dir=") {
		dir, args = strings.TrimPrefix(args[0], "--dir="), args[1:]
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(usage)
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fail(err)
	}
	cfg, err := loadConfig(abs)
	if err != nil {
		fail(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch {
	case args[0] == "doctor" && len(args) == 1:
		err = doctor(cfg, os.Stdout)
	case args[0] == "login" && len(args) == 2 && args[1] == "google":
		err = loginGoogle(ctx, cfg)
	case args[0] == "download" && len(args) <= 2:
		version := cfg.version
		if len(args) == 2 {
			version = args[1]
		}
		err = download(ctx, cfg, version)
	case args[0] == "account":
		err = account(ctx, cfg, args[1:])
	case args[0] == "mcp" && len(args) == 1:
		err = serveMCP(ctx, cfg, os.Stdin, os.Stdout)
	default:
		err = errors.New("unknown command; run bedrock-headless --help")
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "bedrock-headless:", err)
	os.Exit(1)
}

func googleFile(cfg *config) string { return cfg.path("google.json") }

func loadGoogle(cfg *config) (play.Creds, error) {
	var c play.Creds
	b, err := os.ReadFile(googleFile(cfg))
	if os.IsNotExist(err) {
		return c, errors.New("not signed in to Google; run: bedrock-headless login google")
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

func saveGoogle(cfg *config, c play.Creds) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeSecret(googleFile(cfg), b)
}

func writeSecret(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func printGoogleCredentials() int {
	cfg, err := loadConfig(homeDir())
	if err == nil {
		var c play.Creds
		if c, err = loadGoogle(cfg); err == nil {
			fmt.Fprintf(os.Stderr, "CRED=%s:%s\n", c.Email, c.Token)
			return 0
		}
	}
	fmt.Fprintln(os.Stderr, "bedrock-headless:", err)
	return 1
}

func loginGoogle(ctx context.Context, cfg *config) error {
	fmt.Fprintf(os.Stderr, `1. Open %s in a browser and sign in with the Google account that owns Minecraft.
2. After "I agree", open the browser's developer tools, Application (or Storage) > Cookies,
   and copy the value of the oauth_token cookie (it starts with oauth2_4/).
`, play.SignInURL)
	email := prompt("Email: ")
	token := prompt("oauth_token: ")
	c, err := play.Login(ctx, email, token)
	if err != nil {
		return err
	}
	if c, err = play.Checkin(ctx, c); err != nil {
		return err
	}
	if err := saveGoogle(cfg, c); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Signed in as", c.Email)
	return nil
}

func prompt(label string) string {
	fmt.Fprint(os.Stderr, label)
	var line []byte
	buf := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buf)
		if n == 0 || err != nil || buf[0] == '\n' {
			break
		}
		line = append(line, buf[0])
	}
	return strings.TrimSpace(string(line))
}
