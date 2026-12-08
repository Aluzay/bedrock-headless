package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsLaunchDoesNotCreateGameData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not-created")
	_, err := launch(&config{dir: dir, gameDir: dir, playDir: dir}, launchOptions{})
	if err == nil || !strings.Contains(err.Error(), "Minecraft.Windows.exe") {
		t.Fatalf("expected actionable platform error, got %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("unsupported launch touched game data: %v", err)
	}
}

func TestWindowsDoctorReportsUnsupportedGame(t *testing.T) {
	var output bytes.Buffer
	if err := doctor(&config{client: "missing-bedrock-client"}, &output); err == nil {
		t.Fatal("doctor should fail when gameplay is unsupported")
	}
	var report map[string]any
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report["controller_supported"] != true || report["game_platform_supported"] != false || report["gameplay_verified"] != false {
		t.Fatalf("misleading report: %v", report)
	}
}
