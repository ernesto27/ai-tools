# agent-sandbox

`agent-sandbox` runs Codex, Claude Code, opencode, or pi inside a Docker
container and on its own Git *worktree*. The agent works on a separate branch
and in a separate directory, without modifying the working copy from which
the command was invoked.

## Installation

Releases are published for Linux x86_64. Install the latest release with:

```bash
curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/agent-sandbox/install.sh | bash
```

The installer downloads the latest `agent-sandbox` release, verifies its
SHA-256 checksum, and places the binary in `~/.local/bin`. If that directory
is not yet in `PATH`, the installer prints the line to add to your shell profile.
Releases are created with `agent-sandbox-v*` tags.

To update to the latest release:

```bash
agent-sandbox update
```

To check for a newer release without installing it:

```bash
agent-sandbox version-check
```

The command makes unauthenticated GitHub API calls and prints JSON with
`latest` (the latest stable release tag) and `newer` (whether that release
is newer than the running version). For example:

```json
{"latest":"agent-sandbox-v0.0.56","newer":true}
```

Network access is required. Development builds reporting `dev` return an
invalid-version error.

To build from this directory:

```bash
go build -o agent-sandbox ./cmd/agent-sandbox
```

## Requirements

- Docker running.
- Git and a Git repository: run the command from any directory inside the
  repository.
- An authenticated session for the selected agent on the host, or an API key
  through `--apiKey` or `./agent-sandbox.json`.

| Agent | Host configuration when not using `apiKey` |
| --- | --- |
| Codex | `~/.codex/` |
| Claude Code | `~/.claude/` and `~/.claude.json` |
| opencode | `~/.config/opencode/`, `~/.local/share/opencode/`, and `~/.local/state/opencode/` |
| pi | `~/.pi/agent/` |

Without `apiKey`, if any of these paths is missing, the command fails without
creating it. Run and authenticate the corresponding agent on the host first.
With an API key, the container uses a temporary home
directory and does not mount host credentials.

On the first run for an agent and base, `agent-sandbox` builds a local image
with shared tools and the selected agent. Later runs reuse that image. Each
execution checks the installed agent's version against npm and rebuilds the
image when the versions differ. The first run can take some time and
requires access to npm.

## Usage

Plain commands report the failed operation and its cause on stderr. When a
recovery step is known, the diagnostic includes it under **Next steps**.

To list host dependencies:

```bash
agent-sandbox doctor
```

This checks whether `git`, `docker`, `gh` (optional, for PRs), and `code`
(optional, for `worktree-editor`) are in `PATH`.

For tools that need machine-readable output:

```bash
agent-sandbox doctor --json
```

This returns a JSON array with only `name` (string) and `installed` (boolean)
for each dependency, in the order `git`, `docker`, `gh`, `code`. Missing tools
are included with `installed: false` and do not cause a nonzero exit status.
The command checks executable availability only; it does not run tools or
check service health. The colored text report includes installation guidance for missing tools.

Browse the public OpenRouter model catalog with `agent-sandbox models`.

```text
agent-sandbox run [--dry-run] [--no-verification] [-b <branch>] -a <codex|claude|opencode|pi> [--apiKey <key>] [--reviewers <username>]... [-m <model>] [--effort <value>] [-i <image>] [--image <file>]... [--file <path>]... [--hn] [-p] [--pr] [-c <commitMessage>] (-q <query> | -f <prompt-file>...)
agent-sandbox resume [--dry-run] [--no-verification] [--pr] [--pr-ensure] -b <branch> -a <codex|claude|opencode|pi> [options] (-q <query> | -f <prompt-file>...)
```

| Parameter | Description |
| --- | --- |
| `-b`, `--branch` | Optional. Branch for the separate worktree; generated if omitted. |
| `-a`, `--agent` | Required. One of `codex`, `claude`, `opencode`, or `pi`. |
| `--apiKey <key>` | Optional. Provider API key for Codex, Claude Code, opencode, or Pi on `run`, `resume`, `run-tui`, and `resume-tui`. Overrides the section's JSON key. `--apiKey=""` selects host authentication. Pi and opencode require a `provider/model` ID when using a key. |
| `--reviewers <username>` | Optional. Repeat for each GitHub username on `run`, `resume`, `run-tui`, and `resume-tui`. Replaces `run.reviewers`; `--reviewers=""` alone clears it. Validated but has no effect on resume. No shorthand. |
| `-m`, `--model` | Optional. Overrides the model selected by the agent. |
| `--effort` | Optional. Agent effort; defaults to `high`. Passed through without checking supported levels. |
| `-i`, `--baseImage` | Optional. Derives an image from a compatible base to make its toolchain available inside the sandbox. |
| `--hn` | Optional. Shares the host network with the container, without port restrictions. Disabled by default; see the risks under "Host networking". |
| `--cpus <cores>` | Optional. CPU limit in cores, for example `1.5`. Minimum `0.01`; `0` clears the limit. |
| `--memory <size>` | Optional. Container memory limit, for example `2GiB`. Minimum `6MiB`. `0` clears the limit. |
| `--timeout <duration>` | Optional. Agent execution limit, for example `30m`. `0` clears the limit. |
| `--dry-run` | Preview effective settings, planned publication, and the user prompt for `run` or `resume`. CLI only. |
| `--no-verification` | Omit the automatic verification instructions for this invocation of `run`, `resume`, `run-tui`, or `resume-tui`. The instructions are included by default. Existing evidence remains eligible for PR attachment. |
| `-p`, `--push` | The agent creates the commit inside the container. If it finishes successfully and leaves the worktree clean, the host runs `git push --set-upstream origin <branch>` without creating a PR. |
| `--pr` | Commit and publish a PR. `run` creates or reuses one. By default, `resume` appends to an existing open PR. Includes `--push`. |
| `--pr-ensure` | Plain `resume` only. After the agent succeeds, update a matching open PR or create one against the recorded base if the branch has reviewable changes. Requires PR publishing. |
| `-q`, `--query` | Instructions for the agent. |
| `-c`, `--commitMessage` | Optional. With `--push` or `--pr`, instructs the agent to use this exact message for the commit inside the container. |
| `-f`, `--filePrompt` | Repeatable. Files whose contents form the agent instructions in order, instead of `-q` or `--query`. |
| `--file <path>` | Optional and repeatable. Mounts any existing regular file read-only for every agent. Filenames are preserved under `/agent-sandbox-files/<number>/`; a filename-to-container-path list is added to the prompt. |
| `--image <file>` | Optional and repeatable. Attaches images to the initial prompt for any of the four agents. Each path must be an existing regular file on the host. Pi and opencode require a model that accepts image input. |

All four agents display tool activity and assistant messages during a
run in the CLI and TUI. Usage appears as a JSON line when the agent reports it.

Without `-p`/`--push` or `--pr`, changes remain uncommitted in the worktree.
With either option, the agent commits before finishing. Provide exactly one
prompt source: `-q`/`--query`, `-f`/`--filePrompt`, or the `"query"`/`"filePrompt"`
value in JSON. Both sources cannot be used at once, and positional instructions
are not accepted. Without `--commitMessage`, the agent chooses a message based
on the actual changes.

To continue a registered worktree, use `agent-sandbox resume -b <branch>`.
The branch is the name shown by `worktree-list`. When combined with `--push`
or `--pr`, the agent must commit its changes before ending the session.

`run` and `resume` read `./agent-sandbox.json` if it exists in the directory
where they are invoked. The JSON root accepts `branch`, `agent`, `model`, `effort`, `baseImage`,
`push`, `pr`, `hn`, `file`, `cpus`, `memory`, and `timeout` as values shared by both commands.
Each section accepts the long option names `branch`, `agent`, `model`, `effort`,
`baseImage`, `query`, `push`, `pr`, `hn`, `commitMessage`, `cpus`, `memory`, and `timeout`, plus
`filePrompt`, `image`, and `file` (arrays of paths), and the `apiKey` field. Only `run`
accepts a JSON `reviewers` array. For `file`, CLI values replace the section
array, which replaces the root array; arrays are not combined, and a section's
empty array clears the root files. Explicit CLI image lists replace their
section JSON lists. For each supported field, an explicit command-line option
takes precedence, followed by the section value, then the root value.
A section's `false` or empty string also overrides the shared value.
The complete JSON file is validated even when CLI flags override its values.
Neither `apiKey` nor `reviewers` is accepted at the JSON root; `resume.reviewers`
is also invalid, even though resume accepts and ignores the CLI flag.

`run.filePrompt` and `resume.filePrompt` accept only arrays of paths, for
example `"filePrompt": ["context.md", "task.md"]
flags. All four execution commands support repeated `-f` / `--filePrompt`.
CLI paths replace the entire JSON list. An explicit CLI query replaces a JSON
file prompt, and explicit CLI file prompts replace a JSON query.


Multiword JSON keys and long CLI flags use camelCase: `baseImage`,
`commitMessage`, `filePrompt`, and `apiKey`.
The previous names `base-image`, `commit-message`, `file-prompt`, and `api-key`
are rejected. Rename them in existing configuration files and invocations.
Short flags (`-i`, `-c`, `-f`) and names such as `hn` and `pr` are unchanged.

```json
{
  "branch": "fix-login",
  "agent": "codex",
  "model": "gpt-6.1-sol",
  "effort": "high",
  "baseImage": "golang:1.26-alpine",
  "push": false,
  "pr": false,
  "hn": false,
  "run": {
    "model": "gpt-5.6-sol",
    "query": "run go version and do not change any files",
    "push": false,
    "reviewers": ["alice", "bob"]
  },
  "resume": {
    "query": "add a regression test"
  }
}
```

With this file, `agent-sandbox run` uses the `run` section; `resume` uses the
`resume` section. Both use the shared `fix-login` branch unless overridden
in their section or with `-b` / `--branch`.
You can also pass `-q "another task"` to override the JSON
query. Worktree management commands do not read this file.

### Preview a sandbox command

```bash
agent-sandbox run --dry-run -a codex -q "fix the login redirect loop"
agent-sandbox resume --dry-run -b fix-login -a codex -f context.md -f task.md
```

The preview validates the same local inputs as the real command. It prints the
effective settings and planned publication, followed by the user prompt from
the query or prompt files. Multiple prompt files are joined with two newlines.
It works without Git, Docker, GitHub authentication, or network access.

### GitHub pull requests

`--pr` is available in `run` and `resume`, and can also be enabled with
`"pr": true` in the corresponding section of `agent-sandbox.json`. It requires
GitHub CLI (`gh`) installed and authenticated on the host for the server used
by `origin`, plus permission to push and create or edit the PR. The fetch and
push URLs for `origin` must identify the same GitHub repository, with a
single push destination. With `--push` and `--pr`, the commit is created inside
the container; push and GitHub operations run on the host. For `--pr`, the
container receives write access to the repository's Git metadata and uses
the Git identity configured on the host.

The PR base is the branch from which the worktree was created with `run`, and
is recorded for future `resume` invocations. That branch must exist on `origin`
and differ from the worktree branch. `--pr` is not supported when starting
from a *detached HEAD* or continuing older records without `base_branch`;
another base is not chosen automatically.

Create a worktree and publish its changes as a PR:

```bash
agent-sandbox run -b fix-login -a codex --pr -q "fix the login redirect loop"
```

Continue the task and append its session summary to the PR:

```bash
agent-sandbox resume -b fix-login -a codex --pr -q "add a regression test for the login redirect"
```

Publication requires a successful agent exit and a clean worktree.

With `run --pr`, the same agent session generates a title and a description from
the full branch comparison. The description starts with a summary of up to
three lines, followed by a checklist. Without reviewable changes, nothing is
published.
Otherwise, the host pushes and creates a PR ready for review or reuses an open
PR for the same head and base without changing its metadata.

By default, `resume --pr` requires a matching open PR before the agent starts.
It pushes and appends a summary of up
to three lines followed by a checklist of this session's committed changes,
preserving earlier text, the title, draft status, and reviewers. If the agent
reports no net changes, the host pushes
without editing the description. The TUI commands behave the same way.

Use `--pr-ensure` when a previous attempt may have stopped before publishing:

```bash
agent-sandbox resume -b fix-login -a codex --pr --pr-ensure -q "finish the fix"
```

The open PR lookup runs after a successful agent exit. The command updates a
matching open PR using the current session summary or opens one with a full
branch description when there are reviewable changes against the recorded base.
`--pr-ensure` is CLI-only. The PR setting can come from the command line or the
existing JSON configuration.

If PR creation or editing fails after pushing, the error is reported and the
branch remains published. Failed description updates are not saved or replayed.

Combining `--pr` with `--push` follows this same flow, without duplicating the
commit or push. `--commitMessage` controls the message given to the agent for
the commit, not the PR title.

### Open a PR from existing sandbox commits

```bash
agent-sandbox create-pr --repo /path/to/project -b fix-login
```

Use this after a failed publish or after committing work from a run that
omitted `--pr`. Both flags are required. `--repo` accepts an absolute or relative
directory inside the original repository checkout. The command uses the
registered worktree's recorded base and pushes existing commits to `origin`
if needed. Staged and unstaged changes stay local.

The host uses its authenticated `gh` session. If a matching open PR exists,
the command prints its URL. For a new PR, it reads the title and description
from `.agent-sandbox-pr.json` when valid. Otherwise it uses the branch name and
an empty description, with a warning for unusable JSON. Existing verification
evidence is included when available. The command keeps the local JSON and
evidence files.

### Host networking

`--hn` enables Docker's `host` network mode for the agent container.
It is disabled by default and can also be configured with `"hn": true` in
`run` or `resume` within `agent-sandbox.json`. To disable a value enabled in
JSON, pass `--hn=false`.

This mode shares the host network and reduces container isolation: the agent
can access local host services without a port allowlist. Use it when the task
needs that access.

### Request PR reviewers

All four execution commands accept repeatable `--reviewers <username>`, without
a shorthand. On `run` and `run-tui`, an explicit list replaces `run.reviewers`
entirely. Omit the flag to use the JSON list. Use `--reviewers=""` alone to clear
configured reviewers; empty or whitespace-only entries in any other list are
usage errors, including an empty value combined with a username.

```bash
agent-sandbox run -a claude --pr --reviewers alice --reviewers bob -q "fix the login redirect"
agent-sandbox run -a codex --apiKey="" --reviewers="" -q "inspect this repository"
```

Usernames are trimmed and deduplicated case-insensitively, preserving the first
occurrence's order and spelling. Use letters, digits, and hyphens, starting with
a letter or digit. Mentions, email addresses, teams, comma-separated lists, and
option-like strings are rejected before sandbox execution.

Reviewers are requested only when a run creates a new PR with `--pr`. Reused PRs,
push-only runs, runs without `--pr`, no reviewable changes, failed agents, and
cancellation do not request reviewers. Create recovery checks existing requests
without re-requesting them. `resume` and `resume-tui` validate reviewer flag syntax,
then ignore valid values, including clearing: they preserve existing reviewers.
Resume makes no reviewer requests when it creates a PR with `--pr-ensure`.

### API keys

All four execution commands accept `--apiKey <key>`, without a shorthand.
It overrides the selected section's JSON `apiKey`. Omit the flag to use that
section's key and existing defaults. Pass `--apiKey=""` to clear a configured
key and use host authentication, including its required configuration mounts.
All four agents pass keys to the container environment and use a
disposable home. For Pi, set a model in `provider/model` format with `--model`
or JSON `model`. Pi API-key mode supports `openai`, `anthropic`, and `openrouter`.
The `openai-codex` provider uses Pi's host ChatGPT sign-in.
opencode also requires a `provider/model` model. Its API-key mode supports
`deepseek`, `openrouter`, `openai`, `anthropic`, and `opencode`; the key goes to
the provider's variable (for example `DEEPSEEK_API_KEY`), and the container gets
none of your opencode configuration, so custom providers and MCP servers from
`opencode.json` are unavailable.
A `--apiKey` value is part of the host process arguments for the whole run, so
other local users and processes can read it from the process list (for example
`ps`), and a literal value may be saved in shell history. Referencing an
environment variable avoids the history entry but not the process list; on
shared hosts, prefer the JSON `apiKey` shown below, and keep `agent-sandbox.json`
readable only by you (for example, `chmod 600 agent-sandbox.json`) and out of
Git (for example, listed in `.gitignore`).

```bash
agent-sandbox run -a codex --apiKey "$OPENAI_API_KEY" -q "inspect this repository"
agent-sandbox resume -b fix-login -a codex --apiKey "$OPENAI_API_KEY" --pr -q "add a regression test"
agent-sandbox run -a pi -m openrouter/openai/gpt-6-luna --apiKey "$OPENROUTER_API_KEY" -q "inspect this repository"
agent-sandbox run -a opencode -m deepseek/deepseek-v4-pro --apiKey "$DEEPSEEK_API_KEY" -q "inspect this repository"
```

Alternatively, add `apiKey` to the `run` or `resume` JSON section you will execute.
For example, for Codex:

```json
{
  "run": {
    "agent": "codex",
    "apiKey": "<OPENAI_API_KEY>",
    "query": "inspect this repository"
  }
}
```

For Claude Code:

```json
{
  "run": {
    "agent": "claude",
    "apiKey": "<ANTHROPIC_API_KEY>",
    "query": "inspect this repository"
  }
}
```

### External base image

`--baseImage` uses an image that already contains the project's runtime.
Alpine, Debian, Ubuntu, Fedora, RHEL 8/9, UBI 8/9, and Amazon Linux 2023 are
supported. For example, `golang:1.26-alpine` makes Go, `gofmt`, and `go test`
available inside the container:

```bash
agent-sandbox run -b fix-go-tests -a codex -i golang:1.26-alpine -q "run gofmt and go test ./..., then fix failures"
```

The first run for a selected agent and base creates a local derived image.
It keeps the base's toolchain and adds the selected agent plus shared tools
such as Node.js, npm, Bash, Git, ripgrep, and Poppler. Later runs reuse the
image for the same agent and base, and rebuild it with the published npm
version when the installed version differs.

The base must provide `apk` (Alpine), `apt-get` (Debian/Ubuntu), `dnf`
(Fedora/RHEL/UBI/Amazon Linux), or `microdnf` (UBI minimal). Other bases fail
during the build. A single Dockerfile serves both default and derived images.
When both Node.js and npm are already available, they are reused. Otherwise,
Alpine installs them from its packages; other bases use Node.js 22 from NodeSource.

On RHEL, the image must have enabled repositories and, where applicable, a
valid subscription: the sandbox does not mount host credentials. It does not
enable EPEL or CRB/CodeReady Builder, and does not support `yum`; if a package
such as `ripgrep` is missing, the build fails with the package manager's error.

```bash
docker image ls 'agent-sandbox-*'
docker image rm <IMAGE_ID>
```

### Models

When `--model` is omitted, Codex uses `gpt-6.1-sol` and Claude Code uses
`claude-opus-5-5`. opencode and pi let their own configuration select the model.
Values of `--model` are passed directly to the agent: for example, `gpt-5.6-sol`
for Codex, `sonnet` for Claude Code, and `provider/model` for opencode or pi.

### Effort

All four agents default to `high`. Set `--effort` per invocation, or set the
global `effort` string in `./agent-sandbox.json` for a shared default:

```json
{
  "effort": "low"
}
```

Precedence is explicit CLI flag, then the `run` or `resume` section, then the
global JSON value, then `high`. Leading and trailing whitespace is trimmed;
an empty or whitespace-only value resets effort to `high`.
The same rules apply to `run-tui` and `resume-tui`.

```bash
agent-sandbox run -a codex --effort low -q "inspect this repository"
```

The value is passed to Codex's `model_reasoning_effort`, Claude's `--effort`,
opencode's model variant (`-m provider/model` becomes `provider/model#<effort>`;
without `-m`, opencode's configured model and variant apply), or pi's
`--thinking`. Supported levels depend on the
agent and model; the agent reports unsupported values and its exit status is
propagated. The sandbox does not validate levels or modify host agent settings.

### Resource limits

Set any combination of limits on `run`, `resume`, `run-tui`, or `resume-tui`.

```bash
agent-sandbox run -b limited-task -a codex --cpus 1.5 --memory 2GiB --timeout 30m -q "inspect this repository"
```

In `agent-sandbox.json`, use a number for CPU and strings for memory and duration.
Memory accepts whole sizes in `B`, `KiB`, `MiB`, `GiB`, or `TiB`.
Durations accept Go units such as `s`, `m`, and `h`.

```json
{
  "cpus": 1.5,
  "memory": "2GiB",
  "timeout": "30m",
  "resume": { "timeout": "0" }
}
```

Each CLI flag overrides the command section and then the root value. Use
`--cpus 0`, `--memory 0`, or `--timeout 0` to clear an inherited limit for one
invocation. Use `0` for CPU or `"0"` for memory and timeout in JSON. A setting
with no value at any level is unlimited by agent-sandbox.

The limits apply to the agent container. The timer starts after Docker starts
the container, so setup and image builds are outside the execution window.
At the deadline, agent-sandbox requests an immediate stop, waits for cleanup,
and exits with status `124`. The worktree remains available to inspect or
resume, and the host skips push and PR publication.

## Examples

Create a worktree for Codex and leave its changes ready for review:

```bash
agent-sandbox run -a codex -m gpt-5.6-sol -q "fix the login redirect loop"
```

Run Claude Code and publish the branch when it finishes:

```bash
agent-sandbox run -b add-test -a claude -m sonnet -p -q "add a regression test for the login redirect"
```

Continue a registered worktree by name:

```bash
agent-sandbox resume -b fix-login -a codex -q "add a regression test for the login redirect"
```

Let opencode resolve its configured model:

```bash
agent-sandbox run -b update-copy -a opencode -q "update the empty-state copy"
```

Run Codex with a Go image:

```bash
agent-sandbox run -b fix-go-tests -a codex -i golang:1.26-alpine -q "run go test ./... and fix failures"
```

Read the prompt from multiple files:

```bash
agent-sandbox run -b prompt-file-test -a codex -f context.md -f task.md
```

Attach one or more images to the initial prompt for any of the four agents.

```bash
agent-sandbox run -a claude \
  --image "/home/user/Pictures/mockup.png" \
  --image "/home/user/Pictures/reference.png" \
  -q "compare these screenshots and implement the resulting UI"
```

Mount reference files for any agent, and refer to their names in the prompt:

```bash
agent-sandbox run -a claude \
  --file "/home/user/Documents/spec.pdf" \
  --file "/home/user/Documents/sample.csv" \
  -q 'read "spec.pdf" and "sample.csv", then implement the requested feature'
```

The prompt lists each file's container path. Duplicate filenames have separate
numbered directories; use their container paths to distinguish them. Paths are
resolved from the invocation directory, including JSON paths. `--file` is also
available on `resume`, `run-tui`, and `resume-tui`. It does not replace `-f` /
`--filePrompt`, which reads the instructions themselves from files.

Default and derived images include Poppler tools for PDF text extraction and
inspection. PDF tools are installed when images are built; there is no runtime
probe or automatic rebuild for missing PDF tools.
Files are read when requested by the prompt; they are not automatically converted.

## Manage worktrees created by the sandbox

The command creates worktrees at
`~/.config/agent-sandbox/worktrees/<repo>-<hash>/<branch>` and records those it
created in `~/.config/agent-sandbox/worktrees.jsonl`. The repository identifier
prevents collisions between branches with the same name in different
repositories. The following subcommands only list and delete those entries;
they do not affect manually created worktrees.

```bash
# Show registered worktrees for the current repository.
agent-sandbox worktree-list

# Get branch and path objects for a repository selected by a GUI or script.
agent-sandbox worktree-list --repo /path/to/repository --json

# Open a registered worktree in VS Code.
agent-sandbox worktree-editor -b fix-login

# Delete a clean worktree and its branch.
agent-sandbox worktree-delete --branch fix-login

# Also allow deletion of its uncommitted changes.
agent-sandbox worktree-delete -b fix-login --force

# Show all worktrees, ask for confirmation, and delete them and their branches.
agent-sandbox worktree-delete-all

# Skip confirmation for bulk deletion.
agent-sandbox worktree-delete-all --yes
```

`worktree-list --repo <directory>` accepts an absolute or relative directory
inside a Git repository and resolves its root. Without `--repo`, it uses the
current directory. Only records belonging to that repository are selected.

Use `--project` to list worktrees started from the selected directory:

```bash
agent-sandbox worktree-list --json --repo /path/to/repository/project-a --project
```

Agent Sandbox records the canonical starting directory for each new worktree.
Both listing modes require a recorded project. The project filter matches
that exact directory, including when you select the Git root. Resuming a
worktree preserves its owner.

`--json` returns an array of objects containing `branch` and `path`, for example
`[{"branch":"fix-login","path":"/home/user/.config/agent-sandbox/worktrees/repo-hash/fix-login"}]`,
in reverse registration order, newest registered first. The path is the recorded
worktree directory; sandbox-created worktrees have absolute paths. Listing
returns selected records without checking or resolving their worktree paths.
No matches returns `[]`. Without `--json` (or with `--json=false`), text
output retains the branch/path columns. Both formats include stale records;
subsequent actions handle invalid worktree paths. Errors retain stderr diagnostics and
nonzero exit status rather than returning JSON error objects.

`worktree-delete` refuses to discard changes without `--force`.
`worktree-delete-all` always deletes uncommitted changes after confirmation
(or immediately with `--yes`). Do not run deletion commands from the worktree
you want to remove.
`worktree-editor` requires `-b` and opens the branch's worktree in VS Code.
