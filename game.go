package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type instance struct {
	id      string
	version string
	dataDir string
	cmd     *exec.Cmd
	sock    *agentSocket
	done    chan struct{}
	scale   float64
	fpsCap  int
	unused  bool // closed because nobody used it

	mu      sync.Mutex
	log     []string
	lastLog string
}

// playOptions skip the once-per-launch "Online play is not rated" and "Unknown External Server"
// prompts and turn on the UI screen reader, whose lines (MainActivity.startTextToSpeech) tell join
// which dialog is up.
var playOptions = map[string]string{
	"do_not_show_multiplayer_online_safety_warning": "1",
	"do_not_show_multiplayer_ip_safety_warning":     "1",
	"ui_text_to_speech":                             "1",
	"chat_text_to_speech":                           "0",
	"monitor_platform_text_to_speech":               "0",
	"text_to_speech_discovered":                     "1",
}

type launchOptions struct {
	id, version, dataDir  string
	width, height, fpsCap int
}

func launch(cfg *config, o launchOptions) (*instance, error) {
	if err := checkGamePlatform(); err != nil {
		return nil, err
	}
	versions := installedVersions(cfg)
	if o.version == "" && len(versions) > 0 {
		o.version = versions[0]
	}
	if o.version == "" || !contains(versions, o.version) {
		return nil, fmt.Errorf("version %q is not downloaded (have: %s); run bedrock-headless download", o.version, strings.Join(versions, ", "))
	}
	if o.dataDir == "" || o.dataDir == cfg.playDir {
		o.dataDir = cfg.playDir
		if err := os.MkdirAll(o.dataDir, 0o700); err != nil {
			return nil, err
		}
		if err := useAccount(cfg, o.dataDir); err != nil {
			return nil, err
		}
	} else if err := os.MkdirAll(o.dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := mergeOptions(filepath.Join(o.dataDir, optionsFile), playOptions); err != nil {
		return nil, err
	}
	sockDir, err := os.MkdirTemp("", "bedrock-headless-")
	if err != nil {
		return nil, err
	}
	sockPath := filepath.Join(sockDir, "agent.sock")
	args := []string{
		"-dg", cfg.game("versions", o.version), "-dd", o.dataDir,
		"-ww", strconv.Itoa(o.width), "-wh", strconv.Itoa(o.height),
		"--fps-cap", strconv.Itoa(o.fpsCap), "--agent-socket", sockPath, "--disable-fmod",
	}
	if mod := cfg.game("mods", "mcpelauncher-updates", o.version, "x86_64"); exists(mod) {
		args = append(args, "-m", mod+"/")
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(cfg.client, args...)
	cmd.Env = append(os.Environ(), "MCPELAUNCHER_CREDENTIALS_HELPER="+self, "BEDROCK_HEADLESS_DIR="+cfg.dir, "MCPELAUNCHER_DISABLE_TELEMETRY=1")
	inst := &instance{id: o.id, version: o.version, dataDir: o.dataDir, cmd: cmd, done: make(chan struct{}), scale: 1, fpsCap: o.fpsCap}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("cannot start %s: %w (set client in config.toml)", cfg.client, err)
	}
	go func() {
		s := bufio.NewScanner(out)
		s.Buffer(make([]byte, 64*1024), 1024*1024)
		for s.Scan() {
			inst.addLog(s.Text())
		}
		cmd.Wait()
		if o.dataDir == cfg.playDir {
			if err := saveAccountOptions(cfg, o.dataDir); err != nil {
				inst.addLog("bedrock-headless: cannot save account options: " + err.Error())
			}
		}
		os.RemoveAll(sockDir)
		close(inst.done)
	}()
	deadline := time.Now().Add(90 * time.Second)
	for {
		conn, err := net.Dial("unix", sockPath)
		if err == nil {
			inst.sock = newAgentSocket(conn)
			return inst, nil
		}
		select {
		case <-inst.done:
			return nil, fmt.Errorf("client exited (%s)\n%s", cmd.ProcessState, inst.tail(20))
		case <-time.After(250 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			inst.kill()
			return nil, fmt.Errorf("agent socket did not appear after 90s\n%s", inst.tail(20))
		}
	}
}

// addLog drops a line that repeats the previous one apart from its timestamp: the game logs some
// warnings several times a second, which would push everything else out.
func (i *instance) addLog(line string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	msg := line
	if _, rest, ok := strings.Cut(line, " "); ok {
		msg = rest
	}
	if msg == i.lastLog {
		return
	}
	i.lastLog = msg
	i.log = append(i.log, line)
	if len(i.log) > 2000 {
		i.log = i.log[len(i.log)-2000:]
	}
}

func (i *instance) tail(n int) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return strings.Join(i.log[max(0, len(i.log)-n):], "\n")
}

func (i *instance) grep(text string, n int) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	var out []string
	for _, l := range i.log {
		if strings.Contains(l, text) {
			out = append(out, l)
		}
	}
	return strings.Join(out[max(0, len(out)-n):], "\n")
}

// exitErr explains a failed socket call by the client's exit, which closes the socket.
func (i *instance) exitErr(err error) error {
	select {
	case <-i.done:
		return fmt.Errorf("the client exited (%s)\n%s", i.cmd.ProcessState, i.tail(20))
	case <-time.After(time.Second):
		return err
	}
}

// memMB reads the client's current and peak resident memory.
func (i *instance) memMB() (rss, peak int) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", i.cmd.Process.Pid))
	if err != nil {
		return 0, 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(l, ":")
		kb, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), " kB"))
		switch k {
		case "VmRSS":
			rss = kb / 1024
		case "VmHWM":
			peak = kb / 1024
		}
	}
	return rss, peak
}

func (i *instance) alive() bool {
	select {
	case <-i.done:
		return false
	default:
		return true
	}
}

func (i *instance) stop(grace time.Duration) {
	if !i.alive() {
		return
	}
	go i.sock.send("quit", nil) // a hung client never answers
	select {
	case <-i.done:
	case <-time.After(grace):
		i.kill()
		select {
		case <-i.done:
		case <-time.After(10 * time.Second): // something it started keeps its output open
		}
	}
	i.sock.close()
}

func (i *instance) kill() {
	if i.cmd.Process != nil {
		i.cmd.Process.Kill()
	}
}

// answerTimeout keeps a call to a hung game from counting as use for ever.
const answerTimeout = 2 * time.Minute

type agentSocket struct {
	conn    net.Conn
	mu      sync.Mutex
	nextID  int
	pending map[int]chan map[string]any
}

func newAgentSocket(conn net.Conn) *agentSocket {
	s := &agentSocket{conn: conn, pending: map[int]chan map[string]any{}}
	go func() {
		sc := bufio.NewScanner(conn)
		sc.Buffer(make([]byte, 64*1024), 64*1024*1024)
		for sc.Scan() {
			var res map[string]any
			if json.Unmarshal(sc.Bytes(), &res) != nil {
				continue
			}
			id := int(num(res["id"]))
			delete(res, "id")
			s.mu.Lock()
			ch := s.pending[id]
			delete(s.pending, id)
			s.mu.Unlock()
			if ch != nil {
				ch <- res
			}
		}
		s.mu.Lock()
		for id, ch := range s.pending {
			close(ch)
			delete(s.pending, id)
		}
		s.pending = nil
		s.mu.Unlock()
	}()
	return s
}

func (s *agentSocket) send(cmd string, args map[string]any) (map[string]any, error) {
	msg := map[string]any{}
	for k, v := range args {
		msg[k] = v
	}
	ch := make(chan map[string]any, 1)
	s.mu.Lock()
	if s.pending == nil {
		s.mu.Unlock()
		return nil, errors.New("agent socket closed")
	}
	s.nextID++
	id := s.nextID
	msg["id"], msg["cmd"] = id, cmd
	s.pending[id] = ch
	s.mu.Unlock()
	b, _ := json.Marshal(msg)
	if _, err := s.conn.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	select {
	case res, ok := <-ch:
		if !ok {
			return nil, errors.New("agent socket closed")
		}
		return res, nil
	case <-time.After(answerTimeout):
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, fmt.Errorf("the game didn't answer within %s; stop it and launch it again", answerTimeout)
	}
}

func (s *agentSocket) call(cmd string, args map[string]any) (map[string]any, error) {
	res, err := s.send(cmd, args)
	if err != nil {
		return nil, err
	}
	if ok, _ := res["ok"].(bool); !ok {
		msg, _ := res["error"].(string)
		if msg == "" {
			msg = "failed"
		}
		return nil, fmt.Errorf("%s: %s", cmd, msg)
	}
	return res, nil
}

func (s *agentSocket) close() { s.conn.Close() }

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
