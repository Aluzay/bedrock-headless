# bedrock-headless

Windows fork status: the Go controller builds on Windows; the game backend does
not run natively yet. See [WINDOWS.md](WINDOWS.md) for build steps and blockers.

Run Minecraft Bedrock off-screen so agents can play it through MCP tools.

It is one small Go program, `bedrock-headless`, plus the game client from
[mcpelauncher-headless](https://github.com/RestartFU/mcpelauncher-headless) (a trimmed mcpelauncher fork:
no launcher, no X server, no audio; it renders on the CPU with Mesa llvmpipe).

```
bedrock-headless login google        sign in with the Google account that owns the game
bedrock-headless download [VERSION]  download the game (default: the newest)
bedrock-headless account add NAME    add a Microsoft (Xbox) account with a device code
bedrock-headless account list
bedrock-headless account use NAME    sign in as NAME on the next launch
bedrock-headless account remove NAME
bedrock-headless mcp                 serve the MCP tools on stdin/stdout
```

No Mojang files are in this repository or in the image. `download` fetches the game from Google Play
with your own Google account, which proves you own it.

## Set up

```sh
bedrock-headless login google     # follow the steps it prints
bedrock-headless download
bedrock-headless account add me   # open the link, type the code
bedrock-headless account use me
```

`login google` asks for the `oauth_token` cookie from Google's sign-in page, trades it for a long-lived
token and forgets it. A token that starts with `aas_et/` is also accepted. `account add` uses Microsoft's
device code sign-in, so no browser is needed on this machine.

## One folder

Everything lives in one folder, so moving to another machine means copying it:
`--dir DIR`, else `$BEDROCK_HEADLESS_DIR`, else `~/.config/bedrock-headless`.

```
config.toml       optional settings (below)
google.json       Google token (0600)
accounts/NAME/    one Microsoft account each
versions/VERSION/ the game
mods/             the updates mod newer versions need
data/             the game's own data: worlds, settings
```

`game_dir` moves `versions/`, `mods/` and `data/` somewhere else, such as a bigger disk.

`config.toml` (every key is optional; `BEDROCK_HEADLESS_<KEY>` overrides it):

```toml
client = "mcpelauncher-client"  # the game client
game_dir = "/game"              # put versions/, mods/ and data/ elsewhere (default: this folder)
play_dir = "/tmp/play"          # the default client's settings, logs and worlds (default: GAME_DIR/data);
                                # set it when game_dir is shared read-only by several sessions
version = "1.26.60.4"           # default: the newest downloaded
width = 640
height = 360
fps_cap = 5                     # frames per second; join lifts the cap while it loads
account = "me"                  # set by account use
```

## MCP tools

`launch` `stop` `list` `state` `screenshot` `key` `hold_key` `type` `chat` `look` `click` `mouse_move_to`
`scroll` `join` `speech` `open_uri` `set_fps` `wait` `log`. Every tool takes an optional `instance`.
`launch` with `server` (`play.example.net` or `host:port`) starts the game and joins in one call;
`join` does the same from the main menu. Both answer the prompts on the way in (Unknown External
Server, Online play is not rated, Trust this server?, resource packs) and return once the player is
in the world, or a screenshot of where it stopped. They know which prompt is up from the game's own
screen reader, which bedrock-headless turns on; `speech` shows what it said. `launch` with its own
`data_dir` runs another bot with its own login.

After 5 minutes without a tool call, every running game is closed, because a game keeps its machine
busy even at the menu. A call still in progress counts as use (`wait` too). The next tool that needs
the game says so, and `launch` starts it again.

```json
{ "mcpServers": { "minecraft": { "command": "bedrock-headless", "args": ["mcp"] } } }
```

## Build

```sh
git clone --recursive https://github.com/RestartFU/bedrock-headless
cd bedrock-headless
podman build -t bedrock-headless .                     # or: ./build.sh --deps (Ubuntu), output in dist/
podman run -i --rm -v ~/.config/bedrock-headless:/data bedrock-headless mcp
```

## warmrack

[warmrack/](warmrack) runs it as a warmrack session. The game goes in a volume on the runner, so only
the small config folder and the two binaries are synced from your machine.

```sh
./build.sh                       # or: warmrack run --get dist -- ./build.sh --deps
mkdir -p ~/.config/offload/envs/bedrock-headless
cp warmrack/Containerfile ~/.config/offload/envs/bedrock-headless/
cp warmrack/bedrock-headless.toml ~/.config/offload/sessions/
cat warmrack/client.toml >> ~/.config/offload/client.toml
warmrack mcp bedrock-headless --prepare    # downloads the game into the volume, once
claude mcp add minecraft -s user -- warmrack mcp bedrock-headless
```

## License

GPL-3.0, to match mcpelauncher. See [LICENSE](LICENSE).
