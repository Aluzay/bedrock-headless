package main

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"strings"
	"time"
)

// The game's UI screen reader (MainActivity.startTextToSpeech) is the client's only report of
// what is on screen. A focused control reads "<label> : Button :  2 of 3 : ".
type narration struct {
	seq  int
	text string
}

func buttonLabel(line string) string {
	label, _, ok := strings.Cut(line, " : Button : ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(label)
}

// answers maps the focused button of each known join prompt to the button that joins.
var answers = []struct{ seen, press string }{
	{"Continue", "Continue"},                       // Unknown External Server
	{"Proceed", "Proceed"},                         // Online play is not rated
	{"Don't Trust", "Trust and Join"},              // Trust this server? (green is Don't Trust)
	{"Trust and Join", "Trust and Join"},           //
	{"Download Everything", "Download Everything"}, // Download Resource Packs?
	{"Download Required", "Download"},
	{"Download & Join", "Download"},
	{"Download And Join", "Download"},
}

func answerFor(label string) string {
	for _, a := range answers {
		if strings.HasPrefix(label, a.seen) {
			return a.press
		}
	}
	return ""
}

// Buttons on the screens a failed connection ends on.
var failButtons = []string{"Back to menu", "Back to Menu", "Show details", "Learn more", "Try again"}

func (i *instance) speech(since int) ([]narration, int, error) {
	res, err := i.sock.call("speech", map[string]any{"since": since})
	if err != nil {
		return nil, since, err
	}
	var out []narration
	lines, _ := res["lines"].([]any)
	for _, l := range lines {
		m, _ := l.(map[string]any)
		t, _ := m["text"].(string)
		out = append(out, narration{int(num(m["seq"])), t})
	}
	return out, int(num(res["seq"])), nil
}

func (i *instance) speechSeq() int {
	// Keep the upstream sentinel on 64-bit hosts, but fit a 32-bit controller.
	_, seq, _ := i.speech(int(min(int64(math.MaxInt), int64(1)<<62)))
	return seq
}

// waitForMenu waits until the screen reader announces the main menu.
func (i *instance) waitForMenu(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	seq := 0
	for time.Now().Before(deadline) {
		if !i.alive() {
			return fmt.Errorf("client exited\n%s", i.tail(20))
		}
		lines, next, err := i.speech(seq)
		if err == nil {
			seq = next
			for _, l := range lines {
				if l.text == "Main Menu" {
					return nil
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("the main menu did not come up within %s\n%s", timeout, i.tail(20))
}

func (i *instance) locked() bool {
	st, err := i.sock.call("state", nil)
	if err != nil {
		return false
	}
	locked, _ := st["cursor_locked"].(bool)
	return locked
}

// press moves the focus with the arrow keys until the screen reader names a button starting
// with want, then presses Enter. The menus ignore the arrows until the mouse has moved and
// ignore Enter until the focus has moved, so it nudges the mouse into a corner first and walks
// away and back when the wanted button already has focus.
func (i *instance) press(want, focused string, seq int) (string, int, []string, error) {
	var heard []string
	for _, p := range []float64{2, 1} {
		if _, err := i.sock.call("mouse_pos", map[string]any{"x": p, "y": p}); err != nil {
			return focused, seq, heard, err
		}
		time.Sleep(50 * time.Millisecond)
	}
	dir, turns, moves := "up", 0, 0
	for step := 0; step < 12 && turns < 4; step++ {
		if _, err := i.sock.call("key", map[string]any{"key": dir, "action": "tap", "hold_ms": 60}); err != nil {
			return focused, seq, heard, err
		}
		moved := false
		for t := time.Now(); !moved && time.Since(t) < 1200*time.Millisecond; {
			time.Sleep(100 * time.Millisecond)
			lines, next, err := i.speech(seq)
			if err != nil {
				return focused, seq, heard, err
			}
			seq = next
			for _, l := range lines {
				heard = append(heard, l.text)
				if b := buttonLabel(l.text); b != "" && b != focused {
					focused, moved = b, true
				}
			}
		}
		i.addLog(fmt.Sprintf("bedrock-headless: join: %s, focus %q", dir, focused))
		if moved {
			moves++
		}
		if moves > 0 && strings.HasPrefix(focused, want) {
			i.addLog(fmt.Sprintf("bedrock-headless: join: enter on %q", focused))
			_, err := i.sock.call("key", map[string]any{"key": "enter", "action": "tap", "hold_ms": 60})
			return focused, seq, heard, err
		}
		if !moved || strings.HasPrefix(focused, want) {
			dir = map[string]string{"up": "down", "down": "up"}[dir]
			turns++
		}
	}
	return focused, seq, heard, fmt.Errorf("could not focus %q", want)
}

type joinError struct {
	msg   string
	heard []string
}

func (e *joinError) Error() string { return e.msg }

// join opens the connect deep link and answers the prompts on the way in (Unknown External
// Server, Online play is not rated, Trust this server?, resource packs) until the player is in
// the world: the cursor locks and stays locked for a moment, so a server transfer right after
// spawning (Zeqa's lobby) is followed too.
func (i *instance) join(addr string, timeout time.Duration) (any, error) {
	start := time.Now()
	if _, err := i.sock.call("fps", map[string]any{"cap": 0}); err == nil {
		defer i.sock.call("fps", map[string]any{"cap": i.fpsCap})
	}
	seq := i.speechSeq()
	if _, err := i.sock.call("uri", map[string]any{"uri": joinURI(addr)}); err != nil {
		return nil, err
	}
	var heard []string
	var pressed struct {
		want, focused string
		at            time.Time
		tries         int
	}
	lastHeard, lockedSince, resent := time.Now(), time.Time{}, false
	for time.Since(start) < timeout {
		time.Sleep(200 * time.Millisecond)
		if !i.alive() {
			return nil, i.exitErr(errors.New("client exited"))
		}
		if i.locked() {
			if lockedSince.IsZero() {
				lockedSince = time.Now()
			}
			if time.Since(lockedSince) >= 2*time.Second {
				_, peak := i.memMB()
				return map[string]any{"joined": addr, "seconds": time.Since(start).Round(100 * time.Millisecond).Seconds(), "peak_rss_mb": peak, "heard": tail(heard, 12)}, nil
			}
		} else {
			lockedSince = time.Time{}
		}
		lines, next, err := i.speech(seq)
		if err != nil {
			return nil, i.exitErr(err)
		}
		seq = next
		want, focused := "", pressed.focused
		for _, l := range lines {
			heard = append(heard, l.text)
			lastHeard = time.Now()
			label := buttonLabel(l.text)
			for _, f := range failButtons {
				if strings.HasPrefix(label, f) {
					return nil, &joinError{"could not join " + addr, tail(heard, 12)}
				}
			}
			if label != "" {
				focused = label
			}
			if a := answerFor(label); a != "" {
				want = a
			} else if strings.Contains(l.text, "Trust this server") {
				want = "Trust and Join"
			}
		}
		if len(lines) > 0 {
			pressed.want = ""
		}
		if want == "" && pressed.want != "" && pressed.tries < 3 && time.Since(pressed.at) > 4*time.Second {
			want = pressed.want
		}
		if want != "" {
			if want == pressed.want {
				pressed.tries++
			} else {
				pressed.tries = 0
			}
			var walked []string
			focused, seq, walked, err = i.press(want, focused, seq)
			heard = append(heard, walked...)
			if err != nil {
				if !i.alive() {
					return nil, i.exitErr(err)
				}
				return nil, &joinError{err.Error(), tail(heard, 12)}
			}
			pressed.want, pressed.focused, pressed.at = want, focused, time.Now()
			lastHeard = time.Now()
			continue
		}
		if !resent && len(heard) == 0 && time.Since(lastHeard) > 8*time.Second {
			resent = true
			i.sock.call("uri", map[string]any{"uri": joinURI(addr)})
		}
	}
	return nil, &joinError{fmt.Sprintf("not in the world after %s", timeout), tail(heard, 12)}
}

func tail(s []string, n int) []string { return s[max(0, len(s)-n):] }

func joinURI(addr string) string {
	host, port := addr, "19132"
	if h, p, err := net.SplitHostPort(addr); err == nil {
		host, port = h, p
	}
	return "minecraft://connect/?serverUrl=" + url.QueryEscape(host) + "&serverPort=" + url.QueryEscape(port)
}

// joinResult turns a failed join into a screenshot with what the screen reader said, so the
// agent sees the screen it ended on.
func (i *instance) joinResult(v any, err error) (any, error) {
	var je *joinError
	if !errors.As(err, &je) {
		return v, err
	}
	note := je.msg + ". "
	if len(je.heard) > 0 {
		note += "The screen reader said: " + strings.Join(je.heard, " | ") + ". "
	}
	shot, serr := i.screenshot(map[string]any{}, note)
	if serr != nil {
		return nil, fmt.Errorf("%s (no screenshot: %v)", note, serr)
	}
	return shot, nil
}
