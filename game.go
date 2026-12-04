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

	mu  sync.Mutex
	log []string
}

type launchOptions struct {
	id, version, dataDir  string
	width, height, fpsCap int
}

func launch(cfg *config, o launchOptions) (*instance, error) {
	versions := installedVersions(cfg)
	if o.version == "" && len(versions) > 0 {
		o.version = versions[0]
	}
	if o.version == "" || !contains(versions, o.version) {
		return nil, fmt.Errorf("version %q is not downloaded (have: %s); run bedrock-headless download", o.version, strings.Join(versions, ", "))
	}
	if o.dataDir == "" || o.dataDir == cfg.game("data") {
		o.dataDir = cfg.game("data")
		if err := os.MkdirAll(o.dataDir, 0o700); err != nil {
			return nil, err
		}
		if err := useAccount(cfg, o.dataDir); err != nil {
			return nil, err
		}
	} else if err := os.MkdirAll(o.dataDir, 0o700); err != nil {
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
	inst := &instance{id: o.id, version: o.version, dataDir: o.dataDir, cmd: cmd, done: make(chan struct{}), scale: 1}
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
		if o.dataDir == cfg.game("data") {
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

func (i *instance) addLog(line string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.log = append(i.log, line)
	if len(i.log) > 500 {
		i.log = i.log[len(i.log)-500:]
	}
}

func (i *instance) tail(n int) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return strings.Join(i.log[max(0, len(i.log)-n):], "\n")
}

func (i *instance) alive() bool {
	select {
	case <-i.done:
		return false
	default:
		return true
	}
}

// waitForMenu waits for the first frames, then for the main menu to take input (about 20 s
// later), then hovers twice: the menu swallows the first press after it leaves keyboard mode.
func (i *instance) waitForMenu() error {
	deadline := time.Now().Add(120 * time.Second)
	var st map[string]any
	for time.Now().Before(deadline) {
		var err error
		if st, err = i.sock.call("state", nil); err == nil && num(st["fps"]) > 0 {
			break
		}
		if !i.alive() {
			return fmt.Errorf("client exited\n%s", i.tail(20))
		}
		time.Sleep(time.Second)
	}
	time.Sleep(20 * time.Second)
	for _, x := range []float64{600, 640} {
		i.sock.call("mouse_pos", map[string]any{"x": x, "y": 400})
		time.Sleep(time.Second)
	}
	return nil
}

func (i *instance) stop(grace time.Duration) {
	if !i.alive() {
		return
	}
	i.sock.send("quit", nil)
	select {
	case <-i.done:
	case <-time.After(grace):
		i.kill()
	}
	i.sock.close()
}

func (i *instance) kill() {
	if i.cmd.Process != nil {
		i.cmd.Process.Kill()
	}
}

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
	msg["id"], msg["cmd"] = s.nextID, cmd
	s.pending[s.nextID] = ch
	s.mu.Unlock()
	b, _ := json.Marshal(msg)
	if _, err := s.conn.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	res, ok := <-ch
	if !ok {
		return nil, errors.New("agent socket closed")
	}
	return res, nil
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
