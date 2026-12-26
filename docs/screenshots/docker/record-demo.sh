#!/usr/bin/env bash
# Runs *inside* the demo-record container (see Dockerfile + Taskfile `demo:record`).
# Drives the real TUI through a scripted tmux session under `asciinema rec`, then converts
# the cast to a GIF with agg. Both land in docs/screenshots/ through the bind mount.
#
# It records cmd/spotui-demo, which is the real interface on an invented library, so no
# Spotify account is needed and nothing personal ends up in the recording.
#
# Edit the "drive the TUI" block whenever a change alters this path, so the recording keeps
# demonstrating reality rather than a stale script.
set -euo pipefail

cd /workspace

# Without this, termenv downsamples the album-art accent color to 256 colors. It must be
# set before asciinema and tmux start, because the TUI inherits it from them.
export TERM=xterm-256color
export COLORTERM=truecolor

mkdir -p "$HOME"
git config --global --add safe.directory /workspace
DEMO=/tmp/spotui-demo
go build -o "$DEMO" ./cmd/spotui-demo

SESSION=spotui-demo-rec
CAST=docs/screenshots/spotui-demo.cast
GIF=docs/screenshots/spotui-demo.gif

press() { # press <seconds to linger> <key>...
	local linger=$1
	shift
	tmux send-keys -t "$SESSION" "$@"
	sleep "$linger"
}
enter_text() { # type like a person, one character at a time
	local i
	for ((i = 0; i < ${#1}; i++)); do
		tmux send-keys -t "$SESSION" -l -- "${1:i:1}"
		sleep 0.08
	done
	sleep 0.5
}

tmux kill-session -t "$SESSION" 2>/dev/null || true
tmux new-session -d -s "$SESSION" -x 100 -y 30 "asciinema rec --overwrite -c $DEMO $CAST"
sleep 3

# --- drive the TUI (edit per recording) ---

# Search, then play a result. The accent color follows the album art.
enter_text "lanterns"
press 1.5 Enter
press 0.7 Down
press 0.7 Down
press 2.5 Enter

# Playback keys: volume, seek, shuffle.
for _ in 1 2 3 4; do press 0.35 +; done
press 1 +
press 0.4 Right
press 1.2 Right
press 1.2 s

# Library: open a playlist, play from the middle, and queue another track.
enter_text "/playlists"
press 1.5 Enter
press 0.5 Tab
press 1.5 o
press 0.5 Down
press 2.5 Enter
press 0.5 Down
press 0.5 Down
press 2 a

# Move the music to another device.
press 1.2 d
press 0.8 Down
press 2 Enter

# Go back, then show the built-in help.
press 1 Escape
press 2.5 "?"
press 1 Escape

# --- end drive the TUI ---

press 1.5 q
tmux kill-session -t "$SESSION" 2>/dev/null || true

python3 docs/screenshots/docker/trim-cast.py "$CAST"
agg --idle-time-limit 2.5 --last-frame-duration 2 "$CAST" "$GIF"

echo "Wrote $CAST and $GIF"
