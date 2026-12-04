package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Minecraft for Android's Microsoft client id, the one the game's own sign-in (XAL) uses.
const msaClient = "0000000048183522"
const msaScope = "service::user.auth.xboxlive.com::MBI_SSL"

// XAL keeps its state in files named after a hash of a fixed key. These two hold the signed-in
// user and their Microsoft refresh token; the game rebuilds every other file from them.
const (
	xalDefaultUser = "1734634999945796391"
	xalMsaCache    = "6871133069198340218"
)

var accountName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func account(ctx context.Context, cfg *config, args []string) error {
	if len(args) == 1 && args[0] == "list" {
		return listAccounts(cfg)
	}
	if len(args) != 2 || !accountName.MatchString(args[1]) {
		return errors.New("usage: bedrock-headless account add|use|remove NAME (letters, digits, . _ -)")
	}
	name := args[1]
	dir := cfg.path("accounts", name)
	switch args[0] {
	case "add":
		if _, err := os.Stat(dir); err == nil {
			return fmt.Errorf("account %s already exists", name)
		}
		if err := addAccount(ctx, dir); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Added %s. Run: bedrock-headless account use %s\n", name, name)
		return nil
	case "use":
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("no account %s; see bedrock-headless account list", name)
		}
		return setTOML(cfg.path("config.toml"), "account", name)
	case "remove":
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("no account %s", name)
		}
		if cfg.account == name {
			if err := setTOML(cfg.path("config.toml"), "account", ""); err != nil {
				return err
			}
		}
		return os.RemoveAll(dir)
	}
	return errors.New("usage: bedrock-headless account add|list|use|remove")
}

func listAccounts(cfg *config) error {
	entries, err := os.ReadDir(cfg.path("accounts"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		mark := " "
		if e.Name() == cfg.account {
			mark = "*"
		}
		fmt.Println(mark, e.Name())
	}
	if len(entries) == 0 {
		fmt.Fprintln(os.Stderr, "No accounts. Add one with: bedrock-headless account add NAME")
	}
	return nil
}

func addAccount(ctx context.Context, dir string) error {
	var code struct {
		UserCode        string `json:"user_code"`
		DeviceCode      string `json:"device_code"`
		VerificationURI string `json:"verification_uri"`
		Interval        int    `json:"interval"`
		ExpiresIn       int    `json:"expires_in"`
	}
	err := postForm(ctx, "https://login.live.com/oauth20_connect.srf", url.Values{
		"client_id": {msaClient}, "scope": {msaScope}, "response_type": {"device_code"},
	}, &code)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Open %s and enter the code %s\n", code.VerificationURI, code.UserCode)
	interval := time.Duration(max(code.Interval, 1)) * time.Second
	deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		var tok struct {
			RefreshToken string `json:"refresh_token"`
			AccessToken  string `json:"access_token"`
			UserID       string `json:"user_id"`
			Error        string `json:"error"`
		}
		err := postForm(ctx, "https://login.live.com/oauth20_token.srf", url.Values{
			"client_id": {msaClient}, "device_code": {code.DeviceCode},
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &tok)
		if err != nil {
			return err
		}
		switch tok.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
			continue
		case "":
			if err := writeXal(filepath.Join(dir, "xal"), strings.ToLower(tok.UserID), tok.RefreshToken); err != nil {
				return err
			}
			xuid, err := xboxUserID(ctx, tok.AccessToken)
			if err != nil {
				return fmt.Errorf("signed in, but cannot read the Xbox user id: %w", err)
			}
			return mergeOptions(filepath.Join(dir, "options.txt"), map[string]string{"game_haseverloggedintoxbl": "1", "last_xuid": xuid})
		default:
			return fmt.Errorf("Microsoft sign-in failed: %s", tok.Error)
		}
	}
	return errors.New("the code expired; run account add again")
}

func writeXal(dir, userID, refreshToken string) error {
	if userID == "" || refreshToken == "" {
		return errors.New("Microsoft returned no user id or refresh token")
	}
	user, _ := json.Marshal(map[string]string{"default": userID})
	cache, _ := json.Marshal(map[string]any{"user_id": userID, "refresh_token": refreshToken, "foci": "", "access_tokens": []any{}})
	if err := writeSecret(filepath.Join(dir, xalMsaCache), cache); err != nil {
		return err
	}
	return writeSecret(filepath.Join(dir, xalDefaultUser), user)
}

// xboxUserID trades a Microsoft access token for the Xbox user id the game expects in last_xuid.
func xboxUserID(ctx context.Context, accessToken string) (string, error) {
	var user struct{ Token string }
	err := postJSON(ctx, "https://user.auth.xboxlive.com/user/authenticate", map[string]any{
		"Properties":   map[string]any{"AuthMethod": "RPS", "SiteName": "user.auth.xboxlive.com", "RpsTicket": "t=" + accessToken},
		"RelyingParty": "http://auth.xboxlive.com", "TokenType": "JWT",
	}, &user)
	if err != nil {
		return "", err
	}
	var xsts struct {
		DisplayClaims struct {
			Xui []struct {
				Xid string `json:"xid"`
			} `json:"xui"`
		}
	}
	err = postJSON(ctx, "https://xsts.auth.xboxlive.com/xsts/authorize", map[string]any{
		"Properties":   map[string]any{"SandboxId": "RETAIL", "UserTokens": []string{user.Token}},
		"RelyingParty": "http://xboxlive.com", "TokenType": "JWT",
	}, &xsts)
	if err != nil {
		return "", err
	}
	if len(xsts.DisplayClaims.Xui) == 0 || xsts.DisplayClaims.Xui[0].Xid == "" {
		return "", errors.New("Xbox Live returned no user id")
	}
	return xsts.DisplayClaims.Xui[0].Xid, nil
}

func postJSON(ctx context.Context, u string, body, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-xbl-contract-version", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("POST %s: %s", u, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func postForm(ctx context.Context, u string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("POST %s: %s", u, res.Status)
	}
	return nil
}

const clientIDFile = "games/com.mojang/minecraftpe/clientId.txt"

const optionsFile = "games/com.mojang/minecraftpe/options.txt"

// The game signs in silently only with the clientId.txt its tokens were issued to and these
// options from its last sign-in. Each account keeps its own copy.
var accountOptions = []string{"game_haseverloggedintoxbl", "last_xuid", "last_title_account_id", "last_minecraft_id"}

// useAccount points the game's sign-in files at the account's copies.
func useAccount(cfg *config, dataDir string) error {
	if cfg.account == "" {
		return nil
	}
	acct := func(name string) string { return cfg.path("accounts", cfg.account, filepath.Base(name)) }
	if !exists(acct("xal")) {
		return fmt.Errorf("account %s is missing; see bedrock-headless account list", cfg.account)
	}
	for _, name := range []string{"xal", clientIDFile} {
		link := filepath.Join(dataDir, name)
		if fi, err := os.Lstat(link); err == nil && fi.Mode()&os.ModeSymlink == 0 {
			keep := acct(name)
			if name == "xal" {
				keep = cfg.path("accounts", "default", "xal")
			}
			if exists(keep) {
				if name == "xal" {
					return fmt.Errorf("%s is a folder; move it away so account %s can be used", link, cfg.account)
				}
				if err := os.Remove(link); err != nil {
					return err
				}
			} else if err := moveFile(link, keep); err != nil {
				return err
			}
		} else if err == nil {
			if err := os.Remove(link); err != nil {
				return err
			}
		}
		if !exists(acct(name)) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			return err
		}
		if err := os.Symlink(acct(name), link); err != nil {
			return err
		}
	}
	opts, err := readOptions(acct("options.txt"))
	if err != nil {
		return err
	}
	opts["game_haseverloggedintoxbl"] = "1"
	return mergeOptions(filepath.Join(dataDir, optionsFile), opts)
}

// saveAccountOptions copies the sign-in options the game wrote back into the account.
func saveAccountOptions(cfg *config, dataDir string) error {
	if cfg.account == "" {
		return nil
	}
	game, err := readOptions(filepath.Join(dataDir, optionsFile))
	if err != nil {
		return err
	}
	opts := map[string]string{}
	for _, k := range accountOptions {
		if v, ok := game[k]; ok && v != "" {
			opts[k] = v
		}
	}
	if len(opts) == 0 {
		return nil
	}
	return mergeOptions(cfg.path("accounts", cfg.account, "options.txt"), opts)
}

func readOptions(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	opts := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok {
			opts[k] = v
		}
	}
	return opts, nil
}

func moveFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	return os.Rename(from, to)
}

func mergeOptions(path string, opts map[string]string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	done := map[string]bool{}
	for i, l := range lines {
		if k, _, ok := strings.Cut(l, ":"); ok {
			if v, set := opts[k]; set {
				lines[i], done[k] = k+":"+v, true
			}
		}
	}
	for k, v := range opts {
		if !done[k] {
			lines = append(lines, k+":"+v)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}
