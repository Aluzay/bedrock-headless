# Windows port: controller only

This fork builds the Go CLI/MCP controller on Windows. It does **not** yet run
Minecraft for Windows, provide headless Windows rendering, or automate two clients.

## Build and check

Go 1.24 or later and PowerShell are sufficient for the controller:

```powershell
./build-windows.ps1
./dist/bedrock-headless-windows-amd64.exe --help
./dist/bedrock-headless-windows-amd64.exe doctor
```

`doctor` emits JSON and exits nonzero if the game backend is unavailable. On
Windows this is expected. MCP initialization and tool discovery work, but
`launch` returns an explicit unsupported-backend error before writing game data.
The build defaults to amd64 even if the installed Go toolchain defaults to 386.

## Why the Windows game cannot be substituted

Upstream launches an Android game through a modified Linux launcher. Its private
agent protocol uses a Unix socket and commands implemented inside that launcher.
`Minecraft.Windows.exe` does not implement those launch arguments or that protocol.
Changing paths, socket transport or compiler target alone cannot supply the backend.
The memory diagnostic also reads Linux `/proc`.

The Android download flow requires ownership on Google Play. A Windows-only
purchase does not satisfy this flow. WSL2 can host Linux software but does not
remove that requirement or turn the Windows executable into the Android client.

On 2026-12-08, cloning the upstream `client` submodule at
`https://github.com/RestartFU/mcpelauncher-headless.git` returned
`Repository not found` with the available account. The runtime source was therefore
unavailable for inspection/build; this does not establish whether it is private,
removed, or renamed.

## Remaining work for a real native port

- Supply a Windows runtime implementing instance ownership, frame capture,
  keyboard/mouse input, screen narration, game state and clean shutdown.
- Preserve separate identities and data directories for two real game clients.
- Validate compatible Bedrock versions and local-server connections.
- Verify normal-input behavior before using automation in anticheat experiments.

An existing Windows-oriented project worth evaluating is
[RedEagleStudios/bedrock-mcp](https://github.com/RedEagleStudios/bedrock-mcp).
Its README describes controlling the installed Windows game through agent DLLs.
It is not integrated here and has not been tested with ZAC, the installed game
version, Backtrack, or simultaneous clients. It is not evidence of a working port.

No game files, account tokens, credentials or third-party binaries belong in this fork.

## Validation on 2026-12-08

- Existing Go tests and the Windows-specific tests passed on Windows 386 and amd64.
- Windows amd64 controller built; Linux amd64 controller cross-compilation passed.
- A real Windows executable completed MCP initialization and advertised 19 tools.
- MCP `launch` returned the expected unsupported-backend error without creating
  a game-data directory. `doctor` also returned the expected nonzero status.
- No Minecraft process was launched or controlled, and no gameplay was validated.

## Multiple Windows accounts remain unverified

[BeDD](https://github.com/LiteLDev/BeDD) documents background automation of several
Windows clients, including 1.26.60. This establishes an alternative runtime path,
not successful simultaneous online sessions with distinct Xbox identities.
Its README also documents shared online sign-in and multiplayer failures (Blaze).
[LeviLauncher instance isolation](https://levimc.org/LeviLauncher/concepts/isolation)
separates game data but explicitly leaves the Microsoft account shared.
Multiple processes alone are therefore insufficient evidence for the two-player
anticheat setup. Verify distinct authenticated identities and stable concurrent
connections on the local test server before claiming this works or buying Android.
