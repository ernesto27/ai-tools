# Installation

## What you need

The published binary and installer support:

- **Linux x86_64**.
- **macOS Intel (x86_64)**.
- **macOS Apple silicon (arm64)**.

The installer detects your operating system and architecture, downloads the
matching archive, verifies its SHA-256 checksum, and installs the binary to
`~/.local/bin`. On macOS it can use the built-in `shasum` for verification.

- Git, and a Git repository to work in.
- Docker installed, running, and accessible to your user.
- An authenticated agent on your host, or an API key for Codex, Claude Code, or Pi.


## Install the latest release

```bash
curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/agent-sandbox/install.sh | bash
```

## Check your setup

```bash
agent-sandbox --version
agent-sandbox doctor
```

`doctor` checks whether `git`, `docker`, `gh`, and `code` exist in `PATH`.
It succeeds even if dependencies are missing and does **not** check Docker
service health, authentication, or permissions. `docker info` checks whether
your user can reach Docker.

For a GUI or script, request JSON output:

```bash
agent-sandbox doctor --json
```

The response is an array containing only `name` (string) and `installed`
(boolean), in the order `git`, `docker`, `gh`, `code`. For example, if all four
tools are missing:

```json
[
  {"name": "git", "installed": false},
  {"name": "docker", "installed": false},
  {"name": "gh", "installed": false},
  {"name": "code", "installed": false}
]
```

Missing tools still produce a successful exit. JSON output contains no ANSI
colors or text headings; omitting `--json` keeps the colored text report.

## Update

```bash
agent-sandbox update
```

This runs the installer again. Updating the CLI and updating the container's
agent are separate: each run or resume checks the selected agent against npm
and rebuilds its image if needed.

## Build from source

With the Go version required by `go.mod` installed, run from the
`agent-sandbox` directory of the repository:

```bash
go build -o agent-sandbox ./cmd/agent-sandbox
./agent-sandbox --help
```

Next, [choose an authentication mode](authentication.md).
