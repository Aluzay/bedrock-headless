package main

import (
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"runtime"
)

// The Go controller is portable; the bundled game runtime is not.
func checkGamePlatform() error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("the game backend requires Linux amd64 and Minecraft purchased on Google Play; the Windows controller cannot launch or attach to Minecraft.Windows.exe (see WINDOWS.md)")
	}
	return nil
}

func doctor(cfg *config, out io.Writer) error {
	platformErr := checkGamePlatform()
	client, clientErr := exec.LookPath(cfg.client)
	report := map[string]any{
		"os": runtime.GOOS, "arch": runtime.GOARCH,
		"controller_supported":    true,
		"game_platform_supported": platformErr == nil,
		"client_found":            clientErr == nil, "client_path": client,
		"gameplay_verified": false,
	}
	if platformErr != nil {
		report["reason"] = platformErr.Error()
	} else if clientErr != nil {
		report["reason"] = "mcpelauncher client not found; build the client submodule first"
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return err
	}
	if platformErr != nil {
		return platformErr
	}
	if clientErr != nil {
		return errors.New("game client unavailable")
	}
	return nil
}
