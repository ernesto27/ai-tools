# Configuration

`run`, `resume`, `run-tui`, and `resume-tui` read `./agent-sandbox.json` from
the directory where you invoke the command. The tool does not search parent
directories for it. Worktree management commands do not read this file.

## Save defaults for your project

```json
{
  "branch": "fix-go-tests",
  "agent": "codex",
  "effort": "high",
  "baseImage": "golang:1.26-alpine",
  "push": false,
  "pr": false,
  "run": {
    "query": "run go test ./... and fix failures"
  },
  "resume": {
    "query": "add a regression test for the fix"
  }
}
```

With this configuration, `agent-sandbox run` uses the shared `fix-go-tests`
branch and the saved agent, image, and prompt. `agent-sandbox resume` then
continues that branch using its section. A section's `branch` or an explicit
`-b` / `--branch` flag overrides the shared branch.

## Understand precedence

Values are resolved in this order, from highest priority to lowest:

1. Explicit CLI flags.
2. The `run` or `resume` section.
3. Shared root values.
4. Built-in defaults.

A section's `false` or empty string overrides the shared value too. For example:

```bash
agent-sandbox run --pr=false -q "inspect the failing tests"
```

This disables `pr` even if the JSON enables it. Also pass `--push=false` if
your configuration enables `push` and you want to leave changes uncommitted.

## Supported fields

Multiword JSON keys and long CLI flags use camelCase: `baseImage`,
`commitMessage`, `filePrompt`, and `apiKey`. For example, use `--baseImage`
and `--apiKey` on the CLI.
Rename the old `base-image`, `commit-message`, `file-prompt`, and `api-key`
names in existing files and invocations; they are rejected, with no aliases.
Short flags (`-i`, `-c`, `-f`) and names such as `hn` and `pr` are unchanged.

| Location | Fields |
| --- | --- |
| Shared root | `branch`, `agent`, `model`, `effort`, `baseImage`, `push`, `pr`, `hn`, `file`, `cpus`, `memory`, `timeout` |
| `run` and `resume` | `branch`, `agent`, `model`, `effort`, `baseImage`, `query`, `filePrompt`, `push`, `pr`, `hn`, `commitMessage`, `image`, `file`, `apiKey`, `cpus`, `memory`, `timeout` |
| `run` only | `reviewers` |

Use strings for text fields, booleans for `push`, `pr`, and `hn`, and arrays
of strings for `filePrompt`, `image`, `file`, and `reviewers`. Unknown fields, `null`, and wrong
types are rejected. Both command sections are validated even when only one
is being used, including when CLI flags override invalid values.

All four execution commands accept `--apiKey <key>` and repeatable
`--reviewers <username>`, without shorthands. The API key flag replaces the
selected section's key; `--apiKey=""` selects host authentication and its required
mounts. All four agents accept API keys. With a key, Pi requires a
`provider/model` ID and supports `openai`, `anthropic`, and `openrouter`;
opencode also requires one and supports `deepseek`, `openrouter`, `openai`,
`anthropic`, and `opencode`.
Flag values are visible in the host process list. On shared hosts, prefer JSON
`apiKey` and keep `agent-sandbox.json` readable only by you (for example,
`chmod 600 agent-sandbox.json`) and out of Git (for example, listed in
`.gitignore`). See [authentication](authentication.md).

On `run` and `run-tui`, CLI reviewers replace the JSON list entirely; omitted
flags use `run.reviewers`. `--reviewers=""` alone clears it. Other empty or
whitespace-only entries, including a clear value mixed with usernames, are usage
errors. Values are trimmed and deduplicated case-insensitively, keeping first
order and spelling. Only plain GitHub usernames are accepted; see
[publishing](publishing.md#request-reviewers).

On `resume` and `resume-tui`, reviewer flag syntax is validated, then valid
values are ignored. Existing reviewers are preserved. This does not change the
JSON schema: root-level `apiKey` and `reviewers`, and `resume.reviewers`, remain
invalid.

## Resource limits

Set CPU, memory, or maximum execution time independently on any execution command.

```bash
agent-sandbox run -b limited-task -a codex --cpus 1.5 --memory 2GiB --timeout 30m -q "inspect this repository"
```

The matching settings in `agent-sandbox.json` use a number for CPU cores and
strings for memory size and duration.

```json
{
  "cpus": 1.5,
  "memory": "2GiB",
  "timeout": "30m",
  "resume": { "timeout": "0" }
}
```

CPU limits start at `0.01` cores and memory limits start at `6MiB`.
Memory accepts whole sizes in `B`, `KiB`, `MiB`, `GiB`, and `TiB`.
Durations accept Go units such as `s`, `m`, and `h`.
The CLI overrides the command section, then the shared root. To clear an
inherited limit, pass `0` to its flag or set the JSON value to `0` for CPU
and `"0"` for memory or timeout. Limits are optional.

The timer starts after Docker starts the agent container, following image
preparation and setup. At the deadline agent-sandbox requests an immediate stop,
waits for cleanup, and exits with status `124`. Your changes stay in the
worktree for inspection or resume, and the host skips push and PR publication.

## Share reference files

Use `file` to mount reference files for any agent:

```json
{
  "file": ["/path/to/spec.pdf", "/path/to/sample.csv"],
  "resume": {
    "file": []
  }
}
```

An explicit CLI `--file` list replaces the section's array, which replaces
the root array. Arrays are not combined; an empty section array clears the
root files. CLI `--image` lists also replace their section arrays.
Relative paths in either array resolve from the invocation directory.
See [reference-file attachments](environment.md#mount-reference-files) for
container paths and PDF tools.

Reference directories use repeatable CLI `--folder` flags instead; JSON does
not accept a `folder` field. See [reference folders](environment.md#mount-reference-folders).

## Set effort globally

Set the root-level `effort` string to share a default across all agents and
all four execution commands:

```json
{
  "effort": "low"
}
```

An explicit `--effort` overrides a section's `effort`, which overrides the root
value. Leading and trailing whitespace is trimmed. Omitted, empty, or
whitespace-only effort resolves to `high`. Values are passed through without
checking allowed levels. The agent
reports unsupported values for its selected model.


## Compose a prompt from files

```json
{"run": {"filePrompt": ["context.md", "task.md"]}}
```

Both `run.filePrompt` and `resume.filePrompt` require arrays. Replace old strings
with one-element arrays; strings, `null`, non-string entries, and empty paths
are rejected even when CLI flags override the field. `[]` supplies no file
prompt, so a query is required. Readable empty files are allowed.

Repeat `-f` / `--filePrompt` on any of the four execution commands. CLI paths
replace the entire JSON list. An explicit CLI query replaces a JSON file prompt,
and explicit CLI file prompts replace a JSON query. Query and file prompts
cannot otherwise be combined.

Files are read from the invocation directory in order, preserving exact contents
and duplicates, with two newline characters (`\n\n`) between files and no
filename headings. Missing or unreadable files fail before the agent starts.
