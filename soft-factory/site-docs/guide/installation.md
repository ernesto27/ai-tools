# Installation

## What you need

Software Factory supports **Linux x86_64** and **macOS on Intel and Apple Silicon**.

- Git installed and a project to work on.
- [Agent Sandbox installed and configured](https://ernesto27.github.io/ai-tools/installation.html).
- Docker running and [authentication configured for each agent you use](configuration.md#sandbox-settings-transport).

## Install Software Factory

Open a terminal and run:

```bash
curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/install.sh | bash
```

The installer installs the latest version. Follow any instructions it shows
so you can run `software-factory` from your terminal.

## Check your setup

```bash
software-factory --version
software-factory doctor
```

The first command shows your installed version. The second checks for
Agent Sandbox, Git, and Docker. If it reports a missing tool, install that
tool before starting your first task.

## Set up an Ubuntu server {#ubuntu-server}

Use the server installer on an x86_64 Ubuntu server or VM with systemd. Run it
as the account that will run Software Factory. That account needs `sudo` access.

```bash
curl -fsSL -o install.sh \
  https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/remote/install.sh &&
bash install.sh
```

The installer sets up Git, Docker, Agent Sandbox, and Software Factory. It starts
Docker, adds your account to the `docker` group, and adds `~/.local/bin` to
the PATH for future Bash login sessions. Reconnect over SSH, then check access:

```bash
docker info
software-factory doctor
```

Set up [agent authentication](configuration.md#sandbox-settings-transport)
for the server account that runs Software Factory. Then [configure your first task](first-run.md). Use
[background workflows](reference.md#background-workflows) to keep a run going
after you disconnect.

## Update {#update}

To get the latest version:

```bash
software-factory update
```

Next, [configure your first task](first-run.md).
