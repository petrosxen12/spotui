"""Drop everything from the moment the TUI closes, so the GIF does not end on a blank shell."""
import json
import sys

path = sys.argv[1]
with open(path) as f:
    lines = f.read().splitlines()
exits = [i for i, line in enumerate(lines[1:], 1) if "\x1b[?1049l" in json.loads(line)[2]]
if exits:
    with open(path, "w") as f:
        f.write("\n".join(lines[: exits[-1]]) + "\n")
