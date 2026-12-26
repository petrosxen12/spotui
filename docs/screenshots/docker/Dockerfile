# Toolchain image for recording the spotui asciinema demo and converting it to a GIF.
# The repo itself is bind-mounted at /workspace at `docker run` time (see record-demo.sh /
# .claude/skills/update-demo/SKILL.md) rather than copied in, so this image only needs to
# provide: Go (to build the demo), tmux + asciinema (to script the recording), and agg (to
# convert the resulting .cast to .gif).

FROM rust:1.86-slim AS agg-builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    git pkg-config libfontconfig1-dev ca-certificates \
    && rm -rf /var/lib/apt/lists/*

RUN cargo install --git https://github.com/asciinema/agg --root /usr/local

FROM golang:1.24-bookworm

RUN apt-get update && apt-get install -y --no-install-recommends \
    tmux asciinema ca-certificates fontconfig fonts-dejavu-core fonts-noto-mono \
    && rm -rf /var/lib/apt/lists/* \
    && fc-cache -f

COPY --from=agg-builder /usr/local/bin/agg /usr/local/bin/agg

WORKDIR /workspace
