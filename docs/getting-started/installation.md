---
title: Installation
---

## Installation

A single static Go binary with no runtime dependencies. Four install
options, in order of recommendation.

### Requirements

- An **ETSI (EOL) account** — ETSI and 3GPP share the same login. Create
  one at <https://portal.etsi.org> if you do not have one.
- To build from source: **Go 1.27+** and a C toolchain (none for the
  pre-built binary).

### Pre-built archive (recommended)

Download the archive for your platform from the
[releases page](https://github.com/jr2804/etsi-portal-tool/releases/latest).
Versions are CalVer (`vYYYY.M.N`); the set is `linux-amd64`, `linux-arm64`,
`darwin-amd64`, `darwin-arm64`, `windows-amd64`. Each archive is a zip
containing the matching binary under `bin/` and the offline documentation
under `site/` — one download, no separate manual to chase.

```bash
# Linux / macOS (use the version of the release you downloaded; e.g. v2026.10.19)
unzip etsi-portal-tool-v2026.10.19-linux-amd64.zip
./bin/etsi-portal-tool --help
xdg-open site/index.html   # the bundled manual, double-clickable

# Windows
Expand-Archive .\etsi-portal-tool-v2026.10.19-windows-amd64.zip
.\bin\etsi-portal-tool.exe --help
```

Move the binary somewhere on your `PATH` (e.g. `~/.local/bin/`,
`/usr/local/bin/`) so the rest of the documentation works without the
version suffix. The site's full-text search is the only part that needs
a web server (`python -m http.server` inside `site/`).

### Install via `mise`

[mise](https://mise.jdx.dev/) can manage the binary the same way it
manages Go, Python or Node — it pulls the latest release from the forge
and resolves the version automatically. The verified form (October 2026)
is a `[tools]` table entry:

```toml title="mise.toml"
[tools."github:jr2804/etsi-portal-tool"]
version = "latest"
```

```bash
mise install               # fetches the latest release
mise exec -- etsi-portal-tool --version
```

The `github:` backend reads the releases of the GitHub repository; `mise`
finds the binary inside the release archive, under `bin/`. The first GitHub
release is cut by the release workflow; until it exists, the
[Forge mirror](https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases)
still carries the earlier releases.

### Install via PyPI (`uv` / `pip` / `pipx`)

Every release also publishes platform wheels for the five release targets
to PyPI (`etsi-portal-tool`), installing the native static Go binary
directly on your `PATH` with no Python wrapper overhead
([ADR 0015](../architecture/decisions/0015-pypi-wheel-distribution.md)):

```bash
uv tool install etsi-portal-tool        # persistent install on PATH
uvx etsi-portal-tool --version          # run directly without installing
pip install etsi-portal-tool            # inside a virtual environment
```

PyPI wheels carry only the binary; read the documentation online at
<https://jr2804.github.io/etsi-portal-tool/> or download a release archive
above for the bundled offline site.

### Build from source

```bash
git clone https://github.com/jr2804/etsi-portal-tool.git
cd etsi-portal-tool
go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/
./bin/etsi-portal-tool --version
```

Cross-compile for any target from any host:

```bash
GOOS=linux  GOARCH=arm64 go build -o bin/etsi-portal-tool-linux-arm64   ./cmd/etsi-portal-tool/
GOOS=windows GOARCH=amd64 go build -o bin/etsi-portal-tool-windows-amd64.exe ./cmd/etsi-portal-tool/
```

The repository ships an out-of-the-box toolchain pinned in `.config/mise/`
(`go = "1.27.2"`, plus the optional docs / MCP dependency groups).
`mise run build` runs the same `go build ./...` the release uses.

### The web GUI / PWA

The same binary serves an installable web app (M4) over HTTP — no
separate server to install. The app is a PWA: Android Chrome/Edge
offers *Install app* / *Add to Home Screen*, iOS Safari uses the share
menu. The installed app gets its own launcher icon and runs offline
once cached.

```bash
etsi-portal-tool serve                                  # http://127.0.0.1:8080
```

See the [Web GUI section of the authentication guide](../guides/authentication.md#web-gui)
for the headless recipe and the LAN-exposure warning.
