# spotui

Terminal Spotify controller with a CLI and Bubble Tea TUI, plus optional lightweight local playback via `spotifyd`.

## Screenshots

![spotui TUI demo](./docs/screenshots/spotui-demo.gif)

> GIFs connect to Spotify on load — give them a few seconds to show real activity.

Adaptive layout, live in a resized split pane alongside another program:

![spotui adaptive resizing demo](./docs/screenshots/spotui-resize-demo.gif)

Raw terminal recordings: [spotui-demo.cast](./docs/screenshots/spotui-demo.cast), [spotui-resize-demo.cast](./docs/screenshots/spotui-resize-demo.cast)

## Features

- CLI and TUI in one binary
- Spotify Authorization Code with PKCE
- Search tracks, albums, artists, and playlists, with fuzzy matching for `/device` and `/play`
- Playback keys for play/pause, skip, seek, volume, shuffle, repeat, and like
- Browse your playlists, Liked Songs, recently played tracks, and queue
- Device switching that moves the music with you
- Optional managed local playback with `spotifyd`
- Inline autocomplete and ghost completion
- Adaptive layout that reflows from a wide terminal down to a narrow split pane
- Clear error handling for auth expiry, Premium requirements, rate limits, and connectivity issues

## Requirements

- Linux or macOS (amd64 or arm64)
- A Spotify app client ID (free to create; the app owner needs Spotify Premium)
- Spotify Premium for playback control
- Go 1.24.2+ only if you install with Go or build from source
- `spotifyd` on Linux for local playback without the full Spotify desktop app (prefer the upstream release binary over the Homebrew build — it has a fuller backend set for PipeWire/PulseAudio setups)

## Quick Start

1. Install spotui. The [latest release](https://github.com/petrosxen12/spotui/releases/latest) has binaries for Linux and macOS, plus `.deb`, `.rpm`, and Arch packages. Or use Go:

```bash
go install github.com/petrosxen12/spotui/cmd/spotui@latest
```

2. Run it:

```bash
spotui
```

The first run walks you through creating a free Spotify app (redirect URI `http://127.0.0.1:8888/callback`) and logging in, then opens the TUI.

On macOS, a downloaded binary is not notarized. If the system blocks it, run `xattr -d com.apple.quarantine spotui` or install with Go.

Logging in on a remote machine? Forward the callback port first: `ssh -L 8888:127.0.0.1:8888 host`.

To build from a checkout instead, run `go build -o spotui ./cmd/spotui` (or `task build`).

## Usage

```bash
spotui --help              # full command reference
spotui login               # log in again, or switch app with --client-id
spotui devices
spotui search "daft punk"
spotui play track 3        # an index from the last search, or a Spotify link, URI, or ID
spotui play album 1        # also: play playlist
spotui queue 2             # add a track to the queue
spotui use kitchen         # move playback to a device, by substring match
spotui status              # what is playing
spotui volume 40           # also: seek 1:30, shuffle on, repeat context
```

Shell completions are included in the packages; otherwise see `spotui completion --help`.

### Local Playback (Linux)

```bash
spotui local status
spotui local start
spotui local use
spotui local reset
spotui local stop
```

Recommended config shape:

```json
{
  "local_player": {
    "backend": "pulseaudio",
    "spotifyd_path": "/home/you/.local/bin/spotifyd"
  }
}
```

On PipeWire desktops, leave `audio_device` empty unless you need to force a sink.

## TUI

Run `spotui` for the interactive interface. Type a query and press `Enter` to search, then `↓` to move into the results and `Enter` to play.

| Key | Action |
| --- | --- |
| `Space` | Play or pause (also from an empty search box) |
| `n` / `p` | Next or previous track |
| `←` / `→` | Seek 10 seconds |
| `-` / `+` | Volume, shown as a circle that fills up |
| `s` / `r` | Shuffle / cycle repeat |
| `l` | Like or unlike the current track |
| `o` | Open the selected playlist, album, or artist |
| `a` | Add the selected track to the queue |
| `d` | Devices; `Enter` moves playback to the selected one |
| `/` | Command, with `Tab` / `Shift+Tab` to cycle suggestions |
| `Tab` | Switch between search and results |
| `Esc` | Go back |
| `?` | All shortcuts and commands |
| `q` / `Ctrl+C` | Quit (`q` is ordinary text while you are typing a search) |

Letter keys and arrows control playback when the results list is focused.

Quitting the TUI also stops the managed local player, including one started with `spotui local start`.

`/playlists`, `/liked`, `/recent`, and `/queue` open your library. Playing a track inside a listing continues with the ones after it.

`/local` expands to local-player subcommands (`start`, `stop`, `use`, `status`, `reset`); `/device` uses known Spotify devices; `/play` uses the latest search results.

## Config

Stored in `~/.config/spotui/`: `config.json` (client ID, redirect URI, preferred device, local-player settings, caches) and `token.json` (Spotify tokens, mode `0600`, atomic writes).

```bash
export SPOTUI_CLIENT_ID=your_spotify_client_id
export SPOTUI_REDIRECT_URI=http://127.0.0.1:8888/callback
```

`local_player` fields in `config.json`:

| Field | Default | Description |
| --- | --- | --- |
| `enabled` | `false` | Intent flag surfaced in `spotui local status`; use `spotui local start`/`stop` to actually control `spotifyd` |
| `device_name` | `"spotui"` | Spotify Connect device name the managed `spotifyd` advertises |
| `backend` | `"portaudio"` | Audio backend passed to `spotifyd` (e.g. `pulseaudio`, `alsa`) |
| `audio_device` | `""` | Output device; empty uses `spotifyd`'s default |
| `bitrate` | `320` | Streaming kbps; valid values `96`/`160`/`320`, else resets to `320` |
| `initial_volume` | `100` | `0`-`100`; out-of-range resets to `100` |
| `cache_limit_mb` | `1024` | Maximum size of `spotifyd`'s audio cache in MB; `0` removes the limit |
| `spotifyd_path` | `""` | Path to the `spotifyd` binary; empty looks up `PATH` |
| `use_mpris` | `true` | Enables MPRIS (D-Bus) integration; set `false` on systems without a D-Bus session bus |

## Troubleshooting

**No active device** — start Spotify on a desktop, mobile, or web player, then run `spotui devices` or `/devices`. If `spotifyd` is installed, try `spotui local use`; if local-player state is stuck, run `spotui local reset`.

**`spotifyd` exits during startup** — `spotui` prints the tail of the managed `spotifyd` log. Common causes: unsupported backend, invalid `audio_device`, or no D-Bus session bus (set `"use_mpris": false` in `local_player`). Full log: `~/.config/spotui/runtime/spotifyd/spotifyd.log`.

**Linux audio backend issues** — on PipeWire, prefer an upstream `spotifyd` full build with `backend = "pulseaudio"`, and avoid forcing `audio_device`. PortAudio-specific device errors are usually a `spotifyd` build issue, not `spotui`.

**Login expired** — run `spotui login`. Spotify ends every login after about six months, so this is expected occasionally.

**"Needs more Spotify permissions"** — a newer version added features your login does not cover. Run `spotui login`.

**Playing one track continues with its album** — current `spotifyd` versions cannot play a plain list of tracks, so on the local player, tracks from search, Liked Songs, and recently played start inside their album. Playlists and albums are unaffected.

**A playlist will not open** — Spotify does not let apps list its own editorial playlists. They still play with `Enter`.

**Premium required** — playback control requires Spotify Premium.

**Rate limited** — `spotui` backs off automatically on `429`.

## QA Review Bundle

`task qa:tui-review` generates a deterministic multi-layout TUI review bundle in `docs/qa/tui-review/` (SVG renders, text captures, a review-brief prompt, and a manifest) for visual-polish QA, separate from the main binary.

PRs touching TUI surfaces also run the `TUI Review` GitHub Actions workflow, which builds the bundle, sends it to OpenAI for review, and posts a sticky PR comment with blocker-level findings. Requires an `OPENAI_API_KEY` secret; adjust the model in `.github/workflows/tui-review.yml` if needed.

## Development

```bash
go test -race ./...
```

Report security issues privately; see [SECURITY.md](./SECURITY.md).

## License

[MIT](./LICENSE)
