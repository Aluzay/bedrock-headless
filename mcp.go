package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"sync"
	"time"
)

type tool struct {
	name, desc string
	props      string
	run        func(s *server, a args) (any, error)
}

type args map[string]any

func (a args) str(k string) string { s, _ := a[k].(string); return s }
func (a args) num(k string, d float64) float64 {
	if v, ok := a[k].(float64); ok {
		return v
	}
	return d
}
func (a args) has(k string) bool { _, ok := a[k]; return ok }

const joinTimeout = 150 * time.Second

// unusedLimit is how long the game runs without a tool call before it is closed.
const unusedLimit = 5 * time.Minute

const instanceProp = `"instance":{"type":"string","description":"Instance id; defaults to the most recently launched"}`

var tools = []tool{
	{"launch", "Start a Minecraft Bedrock client off-screen with the agent socket attached", `"id":{"type":"string","description":"Instance id, unique per running client (default main)"},"version":{"type":"string","description":"Downloaded game version; defaults to the newest"},"data_dir":{"type":"string","description":"Separate data dir (own Xbox login, worlds, settings) for running several bots"},"width":{"type":"integer"},"height":{"type":"integer"},"fps_cap":{"type":"integer","description":"Render cap; the game ticks at full speed regardless"},"wait_for_menu":{"type":"boolean","description":"Block until the main menu is up (~25 s); default true"},"server":{"type":"string","description":"Join this server (host or host:port) and return once in the world, as join does"}`, (*server).launch},
	{"stop", "Quit a running client (in-game quit, killed after 35 s)", instanceProp, (*server).stop},
	{"list", "List downloaded game versions and running instances", ``, (*server).list},
	{"state", "Window size, focus, measured fps, cursor lock (locked = in the world) and client memory", instanceProp, func(s *server, a args) (any, error) {
		inst, err := s.pick(a)
		if err != nil {
			return nil, err
		}
		st, err := inst.sock.call("state", nil)
		if err != nil {
			return nil, err
		}
		st["rss_mb"], st["peak_rss_mb"] = inst.memMB()
		return st, nil
	}},
	{"screenshot", "Capture the current frame as PNG", instanceProp + `,"width":{"type":"integer","description":"Downscale to this width (aspect kept); default = window size"}`, (*server).screenshot},
	{"key", "Press a key (tap by default; use action press/release to hold across calls)", instanceProp + `,"key":{"type":"string","description":"a-z, 0-9, f1-f12, space, enter, escape, tab, shift, ctrl, alt, up/down/left/right, ..."},"action":{"type":"string","enum":["tap","press","release"]},"hold_ms":{"type":"integer"},"mods":{"type":"array","items":{"type":"string","enum":["shift","ctrl","alt","super"]}}`, (*server).key},
	{"hold_key", "Hold a key for a duration (walk: w/a/s/d, jump: space, sneak: shift, sprint: ctrl)", instanceProp + `,"key":{"type":"string"},"ms":{"type":"integer","minimum":1,"maximum":60000}`, (*server).holdKey},
	{"type", "Type text into the focused text field", instanceProp + `,"text":{"type":"string"}`, func(s *server, a args) (any, error) { return s.call(a, "text", map[string]any{"text": a.str("text")}) }},
	{"chat", "Open chat, type a message and send it", instanceProp + `,"message":{"type":"string"}`, (*server).chat},
	{"look", "Turn the camera by a relative mouse delta (pixels)", instanceProp + `,"dx":{"type":"number"},"dy":{"type":"number"}`, func(s *server, a args) (any, error) {
		return s.call(a, "mouse_move", map[string]any{"dx": a.num("dx", 0), "dy": a.num("dy", 0)})
	}},
	{"click", "Click at coordinates in the last screenshot's pixels (or at the last position). left = attack/break, right = use/place", instanceProp + `,"button":{"type":"string","enum":["left","right","middle"]},"x":{"type":"number"},"y":{"type":"number"},"action":{"type":"string","enum":["tap","press","release"]},"hold_ms":{"type":"integer"}`, (*server).click},
	{"mouse_move_to", "Move the cursor to coordinates in the last screenshot's pixels (menus; in-world use look)", instanceProp + `,"x":{"type":"number"},"y":{"type":"number"}`, (*server).mouseMoveTo},
	{"scroll", "Scroll the mouse wheel (hotbar, lists)", instanceProp + `,"dy":{"type":"number"}`, func(s *server, a args) (any, error) { return s.call(a, "scroll", map[string]any{"dy": a.num("dy", 0)}) }},
	{"join", "Join a server (host or host:port, default port 19132) from the main menu. Answers the prompts on the way in (Unknown External Server, Online play is not rated, Trust this server?, resource packs) and returns once the player is in the world; on failure it returns a screenshot and what the screen reader said", instanceProp + `,"address":{"type":"string"}`, func(s *server, a args) (any, error) {
		inst, err := s.pick(a)
		if err != nil {
			return nil, err
		}
		return inst.joinResult(inst.join(a.str("address"), joinTimeout))
	}},
	{"speech", "What the game's screen reader said: dialog titles, messages and the focused button, newest last", instanceProp + `,"since":{"type":"integer","description":"Only lines after this seq (from an earlier call)"}`, func(s *server, a args) (any, error) {
		return s.call(a, "speech", map[string]any{"since": a.num("since", 0)})
	}},
	{"open_uri", "Send a raw minecraft: URI to the game (deep links: servers, worlds, marketplace)", instanceProp + `,"uri":{"type":"string","description":"Must start with minecraft:"}`, func(s *server, a args) (any, error) { return s.call(a, "uri", map[string]any{"uri": a.str("uri")}) }},
	{"set_fps", "Change the render cap at runtime (0 = uncapped)", instanceProp + `,"cap":{"type":"integer","minimum":0}`, func(s *server, a args) (any, error) { return s.call(a, "fps", map[string]any{"cap": a.num("cap", 0)}) }},
	{"wait", "Wait for the game to catch up", `"ms":{"type":"integer","minimum":1,"maximum":60000}`, func(s *server, a args) (any, error) {
		time.Sleep(time.Duration(a.num("ms", 1000)) * time.Millisecond)
		return map[string]any{"ok": true}, nil
	}},
	{"log", "Recent client log lines, also after the client exited", instanceProp + `,"lines":{"type":"integer","minimum":1,"maximum":2000},"grep":{"type":"string","description":"Only lines containing this text"}`, func(s *server, a args) (any, error) {
		s.mu.Lock()
		id := a.str("instance")
		if id == "" {
			id = s.current
		}
		inst := s.insts[id]
		s.mu.Unlock()
		if inst == nil {
			return nil, errors.New("no instance; call launch first")
		}
		return inst.grep(a.str("grep"), int(a.num("lines", 50))), nil
	}},
}

type server struct {
	cfg     *config
	mu      sync.Mutex
	insts   map[string]*instance
	current string
	calls   int        // tool calls in progress
	used    time.Time  // the end of the last one
	closed  bool       // the game was closed for being unused, and not launched since
	closing sync.Mutex // held until it has exited, so a new one doesn't share its data dir
}

var errClosed = fmt.Errorf("the game was closed after %.0f minutes without a tool call; call launch to start it again", unusedLimit.Minutes())

func serveMCP(ctx context.Context, cfg *config, in io.Reader, out io.Writer) error {
	s := &server{cfg: cfg, insts: map[string]*instance{}}
	defer s.stopAll()
	go func() {
		for now := range time.Tick(10 * time.Second) {
			s.closeUnused(now)
		}
	}()
	var wmu sync.Mutex
	write := func(v any) {
		b, _ := json.Marshal(v)
		wmu.Lock()
		out.Write(append(b, '\n'))
		wmu.Unlock()
	}
	lines := make(chan []byte)
	go func() {
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for sc.Scan() {
			lines <- append([]byte(nil), sc.Bytes()...)
		}
		close(lines)
	}()
	for {
		var line []byte
		select {
		case <-ctx.Done():
			return nil
		case l, ok := <-lines:
			if !ok {
				return nil
			}
			line = l
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(line, &req) != nil || req.ID == nil {
			continue
		}
		go func() {
			result, err := s.handle(req.Method, req.Params)
			if err != nil {
				write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": err.Error()}})
				return
			}
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		}()
	}
}

func (s *server) handle(method string, params json.RawMessage) (any, error) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "bedrock-headless", "version": "0.1.0"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		list := make([]any, len(tools))
		for i, t := range tools {
			list[i] = map[string]any{"name": t.name, "description": t.desc, "inputSchema": json.RawMessage(`{"type":"object","properties":{` + t.props + `}}`)}
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments args   `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if p.Arguments == nil {
			p.Arguments = args{}
		}
		for _, t := range tools {
			if t.name == p.Name {
				s.mu.Lock()
				s.calls++
				s.mu.Unlock()
				defer func() {
					s.mu.Lock()
					s.calls--
					s.used = time.Now()
					s.mu.Unlock()
				}()
				return toolResult(t.run(s, p.Arguments)), nil
			}
		}
		return nil, fmt.Errorf("unknown tool %s", p.Name)
	}
	return nil, fmt.Errorf("method %s not found", method)
}

func toolResult(v any, err error) any {
	if err != nil {
		return map[string]any{"isError": true, "content": []any{text(err.Error())}}
	}
	if c, ok := v.([]any); ok {
		return map[string]any{"content": c}
	}
	if str, ok := v.(string); ok {
		return map[string]any{"content": []any{text(str)}}
	}
	b, _ := json.Marshal(v)
	return map[string]any{"content": []any{text(string(b))}}
}

func text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

func (s *server) pick(a args) (*instance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := a.str("instance")
	if id == "" {
		id = s.current
	}
	if s.closed {
		return nil, errClosed
	}
	inst := s.insts[id]
	if inst == nil || !inst.alive() {
		if id == "" {
			return nil, errors.New("no running instance; call launch first")
		}
		return nil, fmt.Errorf("instance %s is not running", id)
	}
	return inst, nil
}

func (s *server) call(a args, cmd string, params map[string]any) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	return inst.sock.call(cmd, params)
}

func (s *server) launch(a args) (any, error) {
	id := a.str("id")
	if id == "" {
		id = "main"
	}
	s.closing.Lock()
	s.closing.Unlock()
	s.mu.Lock()
	if old := s.insts[id]; old != nil && old.alive() {
		s.mu.Unlock()
		return nil, fmt.Errorf("instance %s already running", id)
	}
	s.mu.Unlock()
	inst, err := launch(s.cfg, launchOptions{
		id: id, version: a.str("version"), dataDir: a.str("data_dir"),
		width: int(a.num("width", float64(s.cfg.width))), height: int(a.num("height", float64(s.cfg.height))),
		fpsCap: int(a.num("fps_cap", float64(s.cfg.fpsCap))),
	})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.insts[id], s.current, s.closed = inst, id, false
	s.mu.Unlock()
	addr := a.str("server")
	if wait, ok := a["wait_for_menu"].(bool); !ok || wait || addr != "" {
		if err := inst.waitForMenu(120 * time.Second); err != nil {
			return nil, err
		}
	}
	if addr != "" {
		return inst.joinResult(inst.join(addr, joinTimeout))
	}
	st, err := inst.sock.call("state", nil)
	if err != nil {
		return nil, err
	}
	st["instance"], st["version"], st["pid"] = id, inst.version, inst.cmd.Process.Pid
	return st, nil
}

func (s *server) stop(a args) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	inst.stop(35 * time.Second)
	s.mu.Lock()
	delete(s.insts, inst.id)
	if s.current == inst.id {
		s.current = ""
		for id := range s.insts {
			s.current = id
		}
	}
	s.mu.Unlock()
	return map[string]any{"stopped": inst.id}, nil
}

// closeUnused quits every client once no tool call has been in progress for unusedLimit: a game
// always renders, so one that nobody uses would keep its machine busy.
func (s *server) closeUnused(now time.Time) {
	s.closing.Lock()
	defer s.closing.Unlock()
	s.mu.Lock()
	running := false
	for _, inst := range s.insts {
		running = running || inst.alive()
	}
	if !running || s.calls > 0 || now.Sub(s.used) < unusedLimit {
		s.mu.Unlock()
		return
	}
	s.closed = true
	insts := maps.Clone(s.insts)
	s.mu.Unlock()
	stopInstances(insts, 35*time.Second)
}

func (s *server) stopAll() {
	s.mu.Lock()
	insts := s.insts
	s.insts = map[string]*instance{}
	s.mu.Unlock()
	stopInstances(insts, 5*time.Second)
}

func stopInstances(insts map[string]*instance, grace time.Duration) {
	var wg sync.WaitGroup
	for _, inst := range insts {
		wg.Add(1)
		go func() { defer wg.Done(); inst.stop(grace) }()
	}
	wg.Wait()
}

func (s *server) list(a args) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var running []any
	for _, i := range s.insts {
		if i.alive() {
			running = append(running, map[string]any{"id": i.id, "version": i.version, "pid": i.cmd.Process.Pid, "data_dir": i.dataDir})
		}
	}
	return map[string]any{"versions": installedVersions(s.cfg), "instances": running, "current": s.current, "account": s.cfg.account}, nil
}

func (s *server) screenshot(a args) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if a.has("width") {
		params["width"] = a.num("width", 0)
	}
	return inst.screenshot(params, "")
}

func (i *instance) screenshot(params map[string]any, note string) (any, error) {
	res, err := i.sock.call("screenshot", params)
	if err != nil {
		return nil, err
	}
	if w := num(res["width"]); w > 0 {
		i.scale = num(res["source_width"]) / w
		if i.scale == 0 {
			i.scale = 1
		}
	}
	png, _ := res["png_base64"].(string)
	return []any{
		map[string]any{"type": "image", "data": png, "mimeType": "image/png"},
		text(note + fmt.Sprintf("%.0fx%.0f (click coordinates are in this image's pixels)", num(res["width"]), num(res["height"]))),
	}, nil
}

func (s *server) key(a args) (any, error) {
	p := map[string]any{"key": a.str("key"), "action": "tap", "hold_ms": a.num("hold_ms", 60)}
	if a.has("action") {
		p["action"] = a.str("action")
	}
	if m, ok := a["mods"]; ok {
		p["mods"] = m
	}
	return s.call(a, "key", p)
}

func (s *server) holdKey(a args) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	key, ms := a.str("key"), a.num("ms", 500)
	if _, err := inst.sock.call("key", map[string]any{"key": key, "action": "press"}); err != nil {
		return nil, err
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
	if _, err := inst.sock.call("key", map[string]any{"key": key, "action": "release"}); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "key": key, "ms": ms}, nil
}

func (s *server) chat(a args) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	steps := []struct {
		cmd   string
		p     map[string]any
		pause time.Duration
	}{
		{"key", map[string]any{"key": "t"}, 400 * time.Millisecond},
		{"text", map[string]any{"text": a.str("message")}, 100 * time.Millisecond},
		{"key", map[string]any{"key": "enter"}, 0},
	}
	for _, st := range steps {
		if _, err := inst.sock.call(st.cmd, st.p); err != nil {
			return nil, err
		}
		time.Sleep(st.pause)
	}
	return map[string]any{"ok": true}, nil
}

func (s *server) click(a args) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	p := map[string]any{"button": "left", "action": "tap", "hold_ms": a.num("hold_ms", 60)}
	for _, k := range []string{"button", "action"} {
		if v := a.str(k); v != "" {
			p[k] = v
		}
	}
	if a.has("x") && a.has("y") {
		p["x"], p["y"] = a.num("x", 0)*inst.scale, a.num("y", 0)*inst.scale
	}
	return inst.sock.call("click", p)
}

func (s *server) mouseMoveTo(a args) (any, error) {
	inst, err := s.pick(a)
	if err != nil {
		return nil, err
	}
	return inst.sock.call("mouse_pos", map[string]any{"x": a.num("x", 0) * inst.scale, "y": a.num("y", 0) * inst.scale})
}
