# Architecture reference

This document maps the current implementation. [README.md](../README.md)
describes the CLI contract; consult the linked source when changing behavior.

## Package responsibilities

```text
cmd/agent-sandbox -> config
                 -> openrouter
                 -> sandbox -> agent -> docker
                            -> docker
                            -> git
                            -> github
                            -> utils
```

- [cmd/agent-sandbox](../cmd/agent-sandbox/root.go) uses Cobra for dispatch,
  flags, and usage errors. [config.go](../cmd/agent-sandbox/config.go) loads
  `./agent-sandbox.json` from the invocation directory. Explicit CLI flags
  override command-section values, which override shared root values. Shared
  execution bindings register `--apiKey <key>` and repeatable
  `--reviewers <username>` on all four commands, without shorthands. The loader
  validates the complete JSON file before applying CLI overrides; the schema
  still accepts `apiKey` only in sections and `reviewers` only in `run`.
  [run_tui.go](../cmd/agent-sandbox/run_tui.go) adds `run-tui` and `resume-tui`
  using the same execution and configuration as `run` and `resume`.
  [dry_run.go](../cmd/agent-sandbox/dry_run.go) handles `--dry-run` for plain
  `run` and `resume` before either command enters sandbox execution.
  The preview uses the shared local option resolver and writes settings,
  planned publication, and the user prompt to stdout. Sandbox instructions
  are appended when building the runtime prompt.
  [update.go](../cmd/agent-sandbox/update.go) runs the embedded
  [install.sh](../install.sh) with Bash to install the latest release, independently
  of sandbox execution and configuration.
  [models.go](../cmd/agent-sandbox/models.go) owns the model browser's terminal
  layout, provider selection, and asynchronous OpenRouter requests. Request
  identifiers prevent older responses from replacing a newer selection.
- [internal/clierror](../internal/clierror/error.go) carries structured error
  categories, summaries, details, recovery hints, and wrapped causes without
  printing or invoking commands. The CLI's
  [error_output.go](../cmd/agent-sandbox/error_output.go) renders plain-command
  failures to stderr with terminal-aware color and wrapping. Existing usage and
  exit-status handling remain in the CLI; TUI final output retains its format.
  Operation boundaries annotate failures where the failed step is known and add
  recovery hints when the cause supports them. The plain CLI supplies
  command-specific summaries for unclassified failures.
- [config](../config/config.go) exposes the public `Config` and `Section` JSON
  types and a `DefaultModel` accessor backed by `internal/agent`. The CLI owns
  file loading, validation, reviewer normalization, and flag merging.
- [agentoutput](../agentoutput/usage.go) exposes the public `TokenUsage` JSON
  type for structured usage events. Internal agent output decoders and writers
  use the same type, so external consumers can share its fields and JSON names.
- [internal/openrouter](../internal/openrouter/openrouter.go) fetches the public
  model catalog without authentication, filtering by model creator with
  `model_authors` and sorting by `newest`. It decodes model metadata and formats
  input/output prices in USD per million tokens. The CLI formats context limits
  and the `created` timestamp, which records when the model was added to OpenRouter.
- [internal/sandbox](../internal/sandbox/sandbox.go) orchestrates image preparation,
  worktree creation or reuse, container execution, and publication.
  [Runtime](../internal/sandbox/runtime.go) routes output and execution events
  without creating a separate TUI execution workflow.
- [internal/git](../internal/git/git.go) wraps the Git CLI. `Repo.At(dir)` addresses
  the same repository through a worktree.
- [internal/docker](../internal/docker/run.go) uses the Docker Engine API for
  builds, throwaway probes (`Output`), and attached execution (`Run`).
- [internal/agent](../internal/agent/agent.go) defines agent-specific commands,
  models, authentication, and container options. It depends on Docker option types.
  Effort resolves in `sandbox.NewOptions` to the shared `sandbox.DefaultEffort`
  constant (`high`) when empty, after CLI and JSON overrides are merged and
  leading and trailing whitespace is trimmed.
  `Args` and `APIKeyArgs` receive the resolved effort;
  each adapter builds its own argument without validating allowed levels or
  adding effort escaping.
- [internal/github](../internal/github/github.go) wraps host-side GitHub CLI
  authentication and pull request operations, including creation-time reviewer
  requests and read-only confirmation after an ambiguous create failure.
- [internal/utils](../internal/utils/utils.go) provides prompt-file loading.

Prompt files use ordered `[]string` options and section-only JSON arrays. Shared
CLI bindings accept repeated `-f` / `--filePrompt`; `sandbox.NewOptions` reads
all selected files before execution and joins their exact contents with two
newline characters. The TUI displays all source paths.

## Execution and worktree ownership

[Run and Resume](../internal/sandbox/sandbox.go) resolve the repository and
worktree before sharing container execution through `Runtime.execute`.
`Run` creates and registers a worktree; `Resume` requires an existing valid
record and locks that worktree for the session. The TUI commands call these
same entry points.

[config.go](../internal/sandbox/config.go) uses `os.UserConfigDir()` for
`agent-sandbox/worktrees/<repo>-<hash>/<branch>` and `agent-sandbox/worktrees.jsonl`.
On Linux this normally means `~/.config`, honoring `XDG_CONFIG_HOME`.
The slug combines the repository basename with a short hash of its resolved path.
New runs refuse existing worktree paths.

[worktreestate.go](../internal/sandbox/worktreestate.go) records the Git root,
canonical starting project, path, branch, base branch, and creation time.
Older records may lack a project. Worktree management selects only
registered sandbox worktrees; manually created worktrees are outside its scope.
A run records its worktree before starting the agent and rolls back creation
if registration fails. Delete commands rewrite the registry.
[worktreelock.go](../internal/sandbox/worktreelock.go) coordinates resume and deletion.

`worktree-list --repo` supplies an explicit directory to the shared repository
lookup. [list.go](../internal/sandbox/list.go) lists records with a project.
With `--project`, it filters them by the canonical selected directory.
Text and JSON use the same filter and keep stale records without inspecting
worktree paths. The JSON
writer in [worktree.go](../cmd/agent-sandbox/worktree.go) emits branch and path.
Resume reuses the recorded worktree and its original project.

## Authentication and container mounts

`containerOptions` in [sandbox.go](../internal/sandbox/sandbox.go) selects one
of two credential modes:

- Host authentication calls `Agent.Container(home)` to validate and bind mount
  existing configuration. Missing required paths fail rather than being created.
  [Codex](../internal/agent/codex.go) mounts `.codex`; [Claude](../internal/agent/claude.go)
  mounts `.claude` and `.claude.json`; [opencode](../internal/agent/opencode.go)
  mounts configuration, data, and state; [pi](../internal/agent/pi.go) mounts `.pi/agent`.
- `--apiKey` or section JSON `apiKey` authentication requires `APIKeyAgent`,
  implemented by Codex, Claude, and Pi. The key is supplied through the provider's
  environment variable. Pi resolves the variable from the `provider/model` prefix
  and accepts `openai`, `anthropic`, or `openrouter` in this mode. These runs use
  a tmpfs home and do not mount host
  agent credentials. An explicit flag overrides the selected section, including
  `--apiKey=""`, which selects host authentication and its required mounts.
  Nonempty keys for other agents remain usage errors. Keys are not added to
  prompts, worktree records, help, or transcripts. The `--api-key` alias is rejected.

The container runs as the invoking UID/GID with the worktree at `/workspace`.
It also mounts the repository's common Git directory at its original absolute
path and receives Git directory settings and the host's commit identity.
That metadata mount is writable, with nested read-only mounts protecting its
shared `config` and existing `config.worktree` files for the main and current
worktrees. [gitconfig.go](../internal/sandbox/gitconfig.go) validates these files
before container creation; the shared config is required. Missing optional
worktree config files are not created or protected. Git commits and history
remain available, but the separate worktree does not isolate other shared Git
metadata or inherited Git environment variables. Supported image attachments
receive separate read-only mounts. Generic `--file` attachments are mounted for
all agents outside the worktree under numbered directories that preserve
basenames. [files.go](../internal/sandbox/files.go) supplies the same container
paths to mounts and the initial prompt manifest.
`HostNetwork` enables Docker host networking only when requested.

## Commit and publication flow

[Options.FullPrompt()](../internal/sandbox/options.go) appends mode-specific
instructions. Without `--push` or `--pr`, it forbids staging, committing, and
pushing. With either option, it instructs the agent to stage and commit related
changes inside the container, using `CommitMessage` exactly when supplied or
choosing a short message from the actual changes. It forbids agent-side push
and PR creation and constrains Git commands and metadata changes.

[publishResult](../internal/sandbox/pullrequest.go) skips publication after a
nonzero agent exit. Both publishing modes require a clean worktree; the host
does not create the commit. `--push` alone pushes the recorded branch to `origin`.

For `--pr`, preflight validates GitHub authentication, origin URLs, and a named
recorded base branch. Execution fetches a base snapshot before the agent runs.
The same agent session writes title and body to the untracked
`.agent-sandbox-pr.json` artifact after committing, using the complete branch
comparison. The PR body starts with a summary of up to three lines followed by
a checklist. A resumed session appends this format for its own committed changes.
[prcontent.go](../internal/sandbox/prcontent.go) validates and
consumes that artifact before publication. The host checks for reviewable
differences against the snapshot, pushes, and reuses an open PR for the same
head and base or creates a PR ready for review. Combining `--push` and `--pr`
uses this single PR publication flow.

Plain `resume --pr --pr-ensure` prepares both session and branch descriptions
in the same artifact. Publication looks up the open PR after a successful agent
exit. It applies the normal session update to a matching PR or publishes the
full branch description when creating one against the recorded base.

[`create-pr`](../internal/sandbox/createpr.go) resolves a registered worktree
from the explicit repository directory and branch. It locks the worktree,
compares a pinned branch tip against the recorded remote base, and pushes that
commit if needed. It reads PR metadata in place and reuses the GitHub client
and verification helpers. The index, working files, and local evidence are
preserved.

Repeatable CLI `--reviewers` values replace `run.reviewers` entirely; omitted
flags use the JSON list. A single `--reviewers=""` clears it. All other empty or
whitespace-only entries are usage errors. Both input paths trim usernames,
validate letters, digits, and hyphens with an initial letter or digit, and
deduplicate case-insensitively, preserving first occurrence order and spelling.
Mentions, emails, teams, comma lists, and option-like strings are rejected.
`run-tui` uses the same configuration. `resume` and `resume-tui` validate CLI
reviewer syntax, then discard valid values before execution; they add no effective
reviewer configuration and still reject `resume.reviewers` in JSON.
Reviewer options pass through `Options` to host publication only for new PR
creation with `--pr`; existing PRs are not modified. Push-only runs, absent
`--pr`, no reviewable changes, agent failures, and cancellation do not request
reviews. `Resume` also clears reviewer options at its entry point, and reviewers
are not stored in worktree records or prompts. Resume preserves existing reviewer
requests and adds none when `--pr-ensure` creates a PR.
After a failed create call with reviewers, recovery also checks outstanding
review requests before reporting success; missing requests remain an error.

## Image lifecycle and cleanup

[embed.go](../embed.go) embeds [Dockerfile](../Dockerfile) so the binary can
build a sandbox image without a checkout. [baseimage.go](../internal/sandbox/baseimage.go)
selects a local image from the agent name and a hash of the agent, base
reference, and embedded Dockerfile. It passes `AGENT` for every build and
`BASE_IMAGE` for custom bases. A Dockerfile change selects a new image identity.
Poppler and the other shared tools are installed before the selected agent.
The same Dockerfile installs distribution Chromium, fonts, FFmpeg for video
recording, and Puppeteer Core
25.15.0 under `/opt/agent-sandbox-browser` (Node >=22.12.0). Base-image package
repositories must provide Chromium, fonts, and FFmpeg. The `agent-sandbox-browser` helper
takes a URL, PNG output path, and optional required selector; custom assertions
can import `launch` from `/opt/agent-sandbox-browser/browser.cjs`. Each browser
uses a temporary writable home, removed when the browser disconnects. Chromium's
inner sandbox is disabled within the existing Docker isolation; no additional
container privileges are requested. Browser tools are installed at build time.

Image preparation compares the installed version of the selected agent with
`npm view <package> version` on every run or resume. On a mismatch it rebuilds
with the same agent and base arguments and pins the agent's version argument.
The agent's npm prefix takes precedence on PATH, including in login shells,
so a custom base can supply its own toolchain without shadowing the selected
agent.

[docker.Run](../internal/docker/run.go) registers the next-exit wait before
starting the container, drains output, and stops and waits on cancellation
using a context derived with `context.WithoutCancel`. Deferred removal also
covers attach/start failures and unexpected wait failures. Preserve these
orderings so an agent cannot outlive the command and hold its worktree open.

The four execution commands resolve optional `cpus`, `memory`, and `timeout`
independently through flag, command section, and root values. Zero clears an
inherited limit. The shared sandbox executor sends CPU nanocores and memory
bytes to Docker's host configuration and checks that the daemon retained them
before starting the agent. Image builds and probe containers use their usual
configuration.

The elapsed-time deadline is local to `docker.Run` and begins after
`ContainerStart` succeeds. Expiry uses the existing stop-and-wait path with
zero shutdown grace and a separate cleanup context. The sandbox reports exit
`124` before publication and preserves the registered worktree. Manual
interruption still uses its shutdown grace and reports exit `130`.

## Automatic verification evidence

[verification.go](../internal/sandbox/verification.go) contains instructions
that `Options.FullPrompt` appends by default for all agents and plain/TUI
run/resume commands. `--no-verification` omits the block for one invocation.
Existing evidence remains eligible for PR publication.
The agent attempts task-appropriate checks, creates
`/workspace/.agent-sandbox-verification/`, and saves a `summary.md` containing
checks, commands, exit codes, results, and limitations; one `verification.log`
when there is useful output; and useful final UI screenshots and a demo video. It creates a local
`.gitignore` containing `*` to exclude all evidence, including that ignore file,
from normal staging. The prompt forbids staging, committing, or uploading evidence
and asks the agent to update evidence on resume rather than accumulating copies.
Separate exit-code files, per-command or empty logs, duplicate screenshots, and
intermediate screenshots are not requested. Temporary verification scripts and
intermediate artifacts created by the current execution are removed after checks;
project files and user-provided files are left untouched.
For web UI changes, the prompt requests retained `desktop.png` and `mobile.png`
at 1280x800 and 390x844 viewports in the requested theme, plus a short `demo.webm`
showing the changed functionality through relevant clicks, typing, and navigation.
The agent finalizes the recording before closing the browser, retains the final
video alongside the screenshots during cleanup, and removes incomplete recordings
created during the current execution. On resume, it updates the video with the
other evidence rather than accumulating copies. Recording uses an API supported
by the installed Puppeteer and Chromium versions, with FFmpeg available in newly
built images. The agent describes what the video demonstrates in `summary.md`
and reports saved screenshot and video paths, or explains unavailable capture
in the summary.

Verification storage, checking, and reporting are agent-driven. The host does not
create directories, parse reports, or add publication checks. Failed or unavailable
verification must not prevent completion or publication; existing agent-exit,
cancellation, and clean-worktree behavior remains unchanged. Browser tools are
one verification option; backend, infrastructure, documentation, and other tasks
use relevant project checks and report missing prerequisites as limitations.

## Agent output and usage

[Claude arguments](../internal/agent/claude.go) request print mode with
`--output-format stream-json --verbose --include-partial-messages` for both
credential modes and all four execution commands. [Codex arguments](../internal/agent/codex.go)
request the non-interactive JSONL stream. [Pi arguments](../internal/agent/pi.go)
request one-shot JSONL mode with `--mode json`. CLI presentation in
[agent_output.go](../cmd/agent-sandbox/agent_output.go) selects each agent's
[decoder](../internal/agentoutput/) and supplies a stdout formatter through
`Runtime.FormatStdout` and `RunOptions.FormatStdout`. Docker's non-TTY pump
wraps only agent stdout and flushes the formatter after draining the attachment;
stderr and image/version probes retain their existing routing.

The [writer](../internal/agentoutput/writer.go) buffers incomplete lines and
renders normalized agent events as a terminal transcript. Unsupported or invalid
events receive diagnostic output. A trailing event without a newline is flushed
at EOF. Usage events are emitted as single unprefixed JSON lines with `type`,
`agent`, and a `usage` object using the public
[TokenUsage](../agentoutput/usage.go) type. Sandbox preparation, transcript, and
publication messages still accompany agent output, so command output is not a
pure JSONL stream. The TUI receives this formatted output through its existing
terminal decoder and records it in the transcript.

The Claude decoder normalizes input as ordinary input plus cache reads and
cache creation. It maps top-level result `total_cost_usd` into the optional
`usage.total_cost_usd` field, without computing costs or altering the reported
scope. Claude cache writes are included in input but are not separately exposed.
The Codex decoder preserves input, cached input, and output, plus optional
`usage.cache_write_input_tokens`. Codex reads and writes are already included
in input. The Pi decoder combines uncached input, cache reads, and cache writes
and emits usage once for each completed assistant message with usage. Pi cache
writes and cost are included when reported. Each decoder calculates total as
input plus output. Optional pointers preserve zero and omit missing or null
values. Missing or null usage suppresses the usage event, including Claude
results with cost alone. Each event reports usage for its own message or turn.

Pi's transcript includes tool starts, tool results, and completed assistant
messages. When Docker reports exit status zero, the sandbox checks Pi's final
assistant outcome after draining stdout. A final error, abort, or truncation
produces exit status one before the publication check.

## Exit status

[fail()](../cmd/agent-sandbox/main.go) maps `UsageError` to a usage synopsis and
exit 2, cancellation to exit 130, `StatusError` to its status, and other errors
to exit 1. Successful command dispatch returns the agent's own exit code.
Route Cobra flag and argument errors through the existing hooks. Check required
flags in `RunE` rather than `MarkFlagRequired`, which bypasses those hooks.

## Adding an agent

Implement `Agent` under [internal/agent](../internal/agent/agent.go) and add it
to `registry`, whose order determines CLI display order. Add the matching
version argument and agent case to the shared [Dockerfile](../Dockerfile).
`Container` validates and mounts host configuration. Implement `APIKeyAgent`
only if the agent supports isolated key authentication. `DefaultModel()`
returning an empty string leaves model selection to the agent; Codex and Claude
read defaults from [providers.json](../internal/agent/providers.json).
