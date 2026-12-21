# Software Factory Desktop

A Tauri 2 desktop app for Software Factory and Agent Sandbox.

## Documentation

The desktop user guide lives in [site-docs](site-docs/README.md), using the same
VitePress setup as Agent Sandbox. It includes screenshots of the real desktop app.

## Install a release

Download a `desktop-vX.Y.Z` release from
[GitHub Releases](https://github.com/ernesto27/ai-tools/releases).
Install `software-factory` and `agent-sandbox` separately first; the desktop
installers do not include them. Both commands must be available on the desktop
process's `PATH`. Check them from the terminal you will use to launch the app:

```bash
software-factory --version
agent-sandbox --version


```

The Software Factory public installer currently supports Linux only. Preparing
that CLI for macOS is separate from installing the desktop DMG.

Desktop Trello tasks require Software Factory 0.0.40 or later. Save the Trello API key and token in Settings, then select Trello URL in Run or Continue.

Desktop GitHub issue tasks require a Software Factory CLI that supports
`--github-issue` in Run and Continue. Select **GitHub Issue** in New run and
paste the issue link. For private issues, use **Settings → GitHub Issue** to
save a token with read access to the repository’s issues. Public issues can
run without a token. If Settings has a token, it takes precedence for desktop
GitHub issue launches. Otherwise Software Factory uses its environment or
the project’s `.env`.

In a run’s **Changes** tab, changes load automatically once the run finishes.
Drag over diff line numbers (Shift+click extends the selection), or select
diff text and right-click it, to ask an agent about those lines. Right-click a
file in the changed-files list and choose **Ask agent about whole file** to ask
about all of the file’s changes. The question box starts with “Explain this in
a simple way.”, which you can edit before asking. **Expand changes** opens the
Changes tab in a full-screen panel. Pick `claude`, `codex`, `opencode`, or
`pi`; the chosen CLI must be installed, signed in, and on the `PATH` of the
desktop app. It runs on your computer in the branch worktree, read-only: it
can read files but cannot change them. Answers are not saved and time out
after five minutes.

| Computer | Download |
|---|---|
| Linux x64 | `soft-factory_X.Y.Z_linux_amd64.AppImage` |
| macOS Apple Silicon | `soft-factory_X.Y.Z_darwin_arm64.dmg` |

Download the matching `.sha256` file alongside the installer. In that directory,
verify it with `sha256sum -c FILE.sha256` on Linux or
`shasum -a 256 -c FILE.sha256` on macOS, replacing `FILE` with the full installer
filename.

### Linux

AppImages are built on Ubuntu 24.04 with glibc 2.39. Older distributions are
unsupported; compatibility with other distributions depends on their runtime
libraries and desktop environment. The initial release targets x64 only.

For example, after downloading version 0.1.0:

```bash
chmod +x soft-factory_0.1.0_linux_amd64.AppImage
env PATH="$HOME/.local/bin:$PATH" ./soft-factory_0.1.0_linux_amd64.AppImage
```

If the system cannot mount AppImages through FUSE, use extraction mode:

```bash
APPIMAGE_EXTRACT_AND_RUN=1 ./soft-factory_0.1.0_linux_amd64.AppImage
```

### macOS

Requires an Apple Silicon (ARM64) Mac with macOS 11 or later. Open the DMG and drag
**Soft Factory.app** into **Applications**. Builds use an ad hoc signature without
Apple Developer credentials or notarization. After a blocked first launch, use
**System Settings > Privacy & Security > Open Anyway** and confirm opening the app.
See [Apple's instructions](https://support.apple.com/en-us/102445) if your macOS
version presents different controls.

Finder does not necessarily inherit your terminal's `PATH`. To make separately
installed CLIs available, launch the installed executable from a configured terminal:

```bash
env PATH="$HOME/.local/bin:$PATH" "/Applications/Soft Factory.app/Contents/MacOS/desktop-app"
```

## Desktop language

Open **Settings → Language** in the sidebar and choose **English** or
**Español (Argentina)**. The change applies immediately and is remembered on
this device. English is the default. Interface translations work offline;
CLI output, logs, and agent-generated content keep their original language.

## Recommended IDE Setup

- [VS Code](https://code.visualstudio.com/) + [Tauri](https://marketplace.visualstudio.com/items?itemName=tauri-apps.tauri-vscode) + [rust-analyzer](https://marketplace.visualstudio.com/items?itemName=rust-lang.rust-analyzer)

## Desktop integration tests (Linux)

Run the following commands from this directory. The suite requires Node.js
22.19 or newer, Rust, the [Tauri Linux prerequisites](https://v2.tauri.app/start/prerequisites/#linux),
and real `git`, `software-factory`, and `agent-sandbox` executables on `PATH`.

Install the test drivers and X11 tools (Ubuntu/Debian). The folder picker
check uses `xdotool` to enter the repository path in the native dialog.

```bash
cargo install tauri-driver --locked
sudo apt-get install webkit2gtk-driver xvfb xauth xdotool
export PATH="$HOME/.cargo/bin:$PATH"
```

Verify that both drivers can be found:

```bash
tauri-driver --help
WebKitWebDriver --help
```

Install the frontend and test dependencies:

```bash
npm ci
npm ci --prefix e2e
```

Run the suite using a virtual X11 display:

```bash
xvfb-run -a npm run test:desktop
```

With an existing X11 `DISPLAY`, you can run `npm run test:desktop` directly.
Keep ports 4444 and 4445 free. The suite builds and launches the actual Tauri
application automatically and checks screen navigation using temporary fixtures.
Driver logs and failure screenshots/HTML are saved under `e2e/artifacts/launch-*`.

If you see `spawnSync tauri-driver ENOENT`, install `tauri-driver` and ensure
`$HOME/.cargo/bin` is on `PATH` in the terminal running the tests. The npm
`Run npm audit for details` notice is unrelated to this missing executable.
