package play

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Creds struct {
	Email             string `json:"email"`
	Token             string `json:"token"`
	AndroidID         string `json:"android_id,omitempty"`
	DeviceConfigToken string `json:"device_config_token,omitempty"`
}

const SignInURL = "https://accounts.google.com/EmbeddedSetup"

const (
	minecraft = "com.mojang.minecraftpe"
	fdfeURL   = "https://android.clients.google.com/fdfe/"
	versionDB = "https://raw.githubusercontent.com/minecraft-linux/mcpelauncher-versiondb/master/versions.x86_64.json.min"
	googleSig = "38918a453d07199354f8b19af05ec6562ced5788"
)

var httpClient = &http.Client{}

func Login(ctx context.Context, email, oauthToken string) (Creds, error) {
	email, oauthToken = strings.TrimSpace(email), strings.TrimSpace(oauthToken)
	if strings.HasPrefix(oauthToken, "aas_et/") {
		if email == "" {
			return Creds{}, errors.New("a master token needs the account's email")
		}
		return Creds{Email: email, Token: oauthToken}, nil
	}
	if oauthToken == "" {
		return Creds{}, errors.New("no oauth_token: sign in at " + SignInURL + " and copy the oauth_token cookie")
	}
	r, err := auth(ctx, email, oauthToken, true, "ac2dm", "com.google.android.gsf")
	if err != nil {
		return Creds{}, err
	}
	if r["Token"] == "" {
		return Creds{}, errors.New("google returned no master token; sign in again and copy a fresh oauth_token")
	}
	if r["Email"] != "" {
		email = r["Email"]
	}
	return Creds{Email: email, Token: r["Token"]}, nil
}

func auth(ctx context.Context, email, token string, access bool, service, app string) (map[string]string, error) {
	f := []string{"accountType", "HOSTED_OR_GOOGLE", "Token", token}
	if access {
		f = append(f, "ACCESS_TOKEN", "1")
	}
	if email != "" {
		f = append(f, "Email", email)
	}
	if access {
		f = append(f, "add_account", "1")
	} else if email != "" {
		f = append(f, "check_email", "1")
	}
	f = append(f, "has_permission", "1", "service", service, "source", "android", "app", app,
		"device_country", "us", "lang", "en_US", "sdk_version", strconv.Itoa(deviceSDK),
		"client_sig", googleSig, "system_partition", "1", "droidguard_results", "null")
	var body strings.Builder
	for i := 0; i < len(f); i += 2 {
		if i > 0 {
			body.WriteByte('&')
		}
		body.WriteString(url.QueryEscape(f[i]) + "=" + url.QueryEscape(f[i+1]))
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://android.clients.google.com/auth", strings.NewReader(body.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "GoogleAuth/1.4 ("+deviceProduct+" "+deviceBuildID+"); gzip")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("app", app)
	data, status, err := send(req)
	if err != nil {
		return nil, err
	}
	r := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(strings.TrimRight(line, "\r"), "="); ok {
			r[k] = v
		}
	}
	if r["Error"] != "" {
		if r["Error"] == "BadAuthentication" {
			return nil, errors.New("google rejected the sign-in (BadAuthentication): sign in again")
		}
		return nil, fmt.Errorf("google sign-in failed: %s", r["Error"])
	}
	if r["Auth"] == "" {
		return nil, fmt.Errorf("google sign-in failed with status %d", status)
	}
	return r, nil
}

func send(req *http.Request) ([]byte, int, error) {
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return data, resp.StatusCode, err
}

func serviceToken(ctx context.Context, c Creds, service, app string) (string, error) {
	if c.Email == "" || c.Token == "" {
		return "", errors.New("not signed in to Google")
	}
	r, err := auth(ctx, c.Email, c.Token, false, service, app)
	if err != nil {
		return "", err
	}
	return r["Auth"], nil
}

func Checkin(ctx context.Context, c Creds) (Creds, error) {
	if c.AndroidID == "" {
		cookie, err := serviceToken(ctx, c, "ac2dm", "com.google.android.gsf")
		if err != nil {
			return c, err
		}
		id, err := checkin(ctx, c.Email, cookie)
		if err != nil {
			return c, err
		}
		c.AndroidID, c.DeviceConfigToken = id, ""
	}
	if c.DeviceConfigToken != "" {
		return c, nil
	}
	a, err := newAPI(ctx, c)
	if err != nil {
		return c, err
	}
	var short pbuf
	short.str(2, deviceBrand)
	short.str(3, deviceFingerprint)
	short.num(5, 1)
	short.str(6, deviceBrand)
	short.str(7, "")
	var up pbuf
	up.msg(1, deviceConfig(false))
	up.msg(4, nil)
	up.msg(6, short)
	r, err := a.call(ctx, "POST", "uploadDeviceConfig", up, true)
	if err != nil {
		return c, err
	}
	c.DeviceConfigToken = r.get(1, 28).str(1)
	if c.DeviceConfigToken == "" {
		return c, errors.New("google play returned no device config token")
	}
	a.c = c
	toc, err := a.call(ctx, "GET", "toc", nil, true)
	if err != nil {
		return c, err
	}
	if t := toc.get(1, 6); t.str(7) != "" && t.str(3) != "" {
		if _, err := a.call(ctx, "POST", "acceptTos", []byte("toscme=false&tost="+url.QueryEscape(t.str(7))), true); err != nil {
			return c, err
		}
	}
	return c, nil
}

func checkin(ctx context.Context, email, cookie string) (string, error) {
	var build pbuf
	build.str(1, deviceFingerprint)
	build.str(2, deviceProduct)
	build.str(3, deviceBrand)
	build.str(5, "unknown")
	build.str(6, "android-google")
	build.num(7, 1480546800)
	build.num(8, gmsVersion)
	build.str(9, deviceName)
	build.num(10, deviceSDK)
	build.str(11, deviceModel)
	build.str(12, deviceBrand)
	build.str(13, deviceProduct)
	build.num(14, 0)
	var event pbuf
	event.str(1, "event_log_start")
	event.num(3, uint64(time.Now().UnixMilli()-rand.Int64N(270000)-30000))
	var ci pbuf
	ci.msg(1, build)
	ci.num(2, 0)
	ci.msg(3, event)
	ci.str(8, "WIFI::")
	ci.num(9, 0)
	ci.num(14, 3)
	ci.num(18, 0)
	var req pbuf
	req.msg(4, ci)
	req.str(6, "en_US")
	req.num(7, uint64(rand.Int64N(math.MaxInt64-1)+1))
	req.str(11, "["+email+"]")
	req.str(11, cookie)
	req.str(12, "America/New_York")
	req.num(14, 3)
	req.msg(18, deviceConfig(true))
	req.num(20, 0)
	req.num(22, 0)

	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write(req)
	w.Close()
	hr, err := http.NewRequestWithContext(ctx, "POST", "https://android.clients.google.com/checkin", &gz)
	if err != nil {
		return "", err
	}
	hr.Header.Set("Content-Type", "application/x-protobuffer")
	hr.Header.Set("Content-Encoding", "gzip")
	hr.Header.Set("User-Agent", "Dalvik/2.1.0 (Linux; U; Android "+deviceRelease+"; "+deviceModel+" Build/"+deviceBuildID+")")
	data, status, err := send(hr)
	if err != nil {
		return "", err
	}
	if status != 200 {
		return "", fmt.Errorf("google checkin failed with status %d", status)
	}
	m, err := parse(data)
	if err != nil {
		return "", err
	}
	if m.num(7) == 0 {
		return "", errors.New("google checkin returned no device id")
	}
	return strconv.FormatUint(m.num(7), 16), nil
}

type api struct {
	c    Creds
	auth string
}

func newAPI(ctx context.Context, c Creds) (*api, error) {
	if c.AndroidID == "" {
		return nil, errors.New("no checked-in device: run Checkin first")
	}
	t, err := serviceToken(ctx, c, "androidmarket", "com.android.vending")
	if err != nil {
		return nil, err
	}
	return &api{c: c, auth: t}, nil
}

func (a *api) call(ctx context.Context, method, path string, body []byte, configToken bool) (pmsg, error) {
	req, err := http.NewRequestWithContext(ctx, method, fdfeURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	h := req.Header
	h.Set("User-Agent", fmt.Sprintf("Android-Finsky/%s (api=3,versionCode=%d,sdk=%d,device=%s,hardware=%s,product=%s,platformVersionRelease=%s,buildId=%s,isWideScreen=0,supportedAbis=%s)",
		vendingName, vendingVersion, deviceSDK, deviceName, deviceProduct, deviceProduct, deviceRelease, deviceBuildID, deviceABI))
	h.Set("Authorization", "GoogleLogin auth="+a.auth)
	switch {
	case path == "uploadDeviceConfig":
		h.Set("Content-Type", "application/x-protobuf")
	case method == "POST":
		h.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	h.Set("Accept-Language", "en-US")
	h.Set("X-DFE-Device-Id", a.c.AndroidID)
	h["X-DFE-Content-Filters"] = []string{""}
	h.Set("X-DFE-Network-Type", "4")
	h.Set("X-DFE-Request-Params", "timeoutMs=2500")
	h.Set("X-DFE-Client-Id", "am-android-google")
	if configToken && a.c.DeviceConfigToken != "" {
		h.Set("X-DFE-Device-Config-Token", a.c.DeviceConfigToken)
	}
	data, status, err := send(req)
	if err != nil {
		return nil, err
	}
	m, perr := parse(data)
	if msg := m.get(2).str(2); msg != "" {
		return nil, fmt.Errorf("google play: %s", msg)
	}
	switch {
	case status == 401 || status == 403:
		return nil, fmt.Errorf("google play refused %s (status %d): sign in again", strings.Split(path, "?")[0], status)
	case status != 200:
		return nil, fmt.Errorf("google play %s failed with status %d", strings.Split(path, "?")[0], status)
	}
	return m, perr
}

func Latest(ctx context.Context, c Creds) (string, int, error) {
	a, err := newAPI(ctx, c)
	if err != nil {
		return "", 0, err
	}
	r, err := a.call(ctx, "GET", "details?doc="+minecraft, nil, false)
	if err != nil {
		return "", 0, err
	}
	app := r.get(1, 2, 4, 13, 1)
	if app.num(3) == 0 {
		return "", 0, errors.New("google play returned no Minecraft version")
	}
	return app.str(4), int(app.num(3)), nil
}

func CodeFor(ctx context.Context, name string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", versionDB, nil)
	if err != nil {
		return 0, err
	}
	data, status, err := send(req)
	if err != nil {
		return 0, err
	}
	if status != 200 {
		return 0, fmt.Errorf("fetching the version list failed with status %d", status)
	}
	var rows [][]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return 0, fmt.Errorf("bad version list: %w", err)
	}
	best := 0
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		code, _ := r[0].(float64)
		n, _ := r[1].(string)
		if sameVersion(n, name) && int(code) > best {
			best = int(code)
		}
	}
	if best == 0 {
		return 0, fmt.Errorf("version %s is not in the mcpelauncher version list", name)
	}
	return best, nil
}

func sameVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	if len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		x, err1 := strconv.Atoi(pa[i])
		y, err2 := strconv.Atoi(pb[i])
		if err1 != nil || err2 != nil {
			if pa[i] != pb[i] {
				return false
			}
		} else if x != y {
			return false
		}
	}
	return true
}
