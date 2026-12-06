package main

import (
	"bufio"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

func fakeGame(id string) *instance {
	ours, games := net.Pipe()
	i := &instance{id: id, sock: newAgentSocket(ours), done: make(chan struct{})}
	go func() {
		sc := bufio.NewScanner(games)
		for sc.Scan() {
			if strings.Contains(sc.Text(), `"quit"`) {
				close(i.done)
				games.Close()
				return
			}
		}
	}()
	return i
}

func TestUnusedGameIsClosed(t *testing.T) {
	a, b := fakeGame("a"), fakeGame("b")
	s := &server{insts: map[string]*instance{"a": a, "b": b}, current: "b"}
	tool := func(params string) string {
		res, err := s.handle("tools/call", json.RawMessage(params))
		if err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(res)
		return string(out)
	}

	s.calls = 1
	s.closeUnused(time.Now().Add(time.Hour))
	if !a.alive() || !b.alive() {
		t.Fatal("closed the game during a tool call")
	}
	s.calls = 0
	tool(`{"name":"wait","arguments":{"ms":1}}`)
	s.closeUnused(time.Now().Add(unusedLimit - time.Minute))
	if !a.alive() || !b.alive() {
		t.Fatal("closed the game too soon after a tool call")
	}
	s.closeUnused(time.Now().Add(unusedLimit))
	if a.alive() || b.alive() {
		t.Fatal("left an unused game running")
	}
	if got := tool(`{"name":"look"}`); !strings.Contains(got, "closed after 5 minutes without a tool call; call launch") {
		t.Fatalf("got %s", got)
	}
}
