# Configuration

Create `software-factory.json` in the project folder and run Software Factory there.
To keep several configurations, pass one with `--config PATH`; see the
[command reference](reference.md).
Start with this configuration:

```json
{
  "agentSandbox": {
    "agent": "codex",
    "branch": "fix-login",
    "push": false,
    "pr": false,
    "run": {
      "filePrompt": ["task.txt"]
    }
  }
}
```

Write your task in `task.txt`. The shared settings apply to implementation and
reviews. Choose a new branch for each new task.

| Section | Purpose |
| --- | --- |
| `agentSandbox` | Agent, branch, task file, and sandbox settings. Required. |
| `stages` | Optional settings for individual workflow stages. |
| `critical` | Optional paths to flag in the GitHub pull request summary. |
| `documents` | Optional local files to include with the task. |
| `googleDrive` | Optional Google Docs to include with the task. |

Use camelCase property names. The examples below are additions to this file;
keep your existing settings when adding them.

## Shared settings and overrides

Put settings in `agentSandbox` to share them. Add a `run` or `resume` section
only when you need different values:

- `run` controls implementation for a new task.
- `resume` controls later stages, `continue`, and recovery with `resume <path>`.
- Stage settings override the selected section, then shared settings.

The default workflow uses `run.branch`; continuation and recovery use
`resume.branch`. Both fall back to the shared `branch`. Every stage in a run
uses the same selected branch.

By default, the local task comes from `run.filePrompt`, including continuation
and recovery. Pass [`--jira`](providers-setup/jira.md) for a Jira issue or
[`--trello`](providers-setup/trello.md) for a Trello card. For a new workflow,
`software-factory --file task.txt` uses that single file and creates a unique
branch named `scheduled-task-<UTC timestamp>-<random suffix>`.
[Scheduled runs](reference.md#scheduled-tasks) use the same file and branch behavior.

Set `run.filePrompt` to an array, even for one file: `["task.txt"]`.
For multiple files, use `["task.txt", "constraints.md"]`. Contents are joined
in order with two newline characters between files. Whitespace and repeated
paths are preserved. Relative paths start in the project folder.

Replace older string values with arrays; strings are no longer supported.
A missing or empty list cannot supply a local task. An unreadable file stops
the stage with its path and array index. A remote task supplied by `--jira` or
`--trello` takes the place of these files.

### Sandbox options

These options can be shared or set inside `run` and `resume`:

| Option | Purpose |
| --- | --- |
| `agent` | `codex`, `claude`, `opencode`, or `pi`. Reviews need subagent support. |
| `branch` | Sandbox branch for the task. |
| `model` | Model supported by your selected agent and account. |
| `effort` | Effort setting supported by the agent. |
| `baseImage` | Docker image with the tools your task needs. |
| `push` | Commit and push changes after a stage. |
| `pr` | Commit, push, and create or reuse a GitHub pull request. |
| `hn` | Allow access to host services. Defaults to `false`. |
| `file` | List of read-only file mounts. |

Only `run` and `resume` also accept `filePrompt`, `query`, `commitMessage`,
and `image`. Use `run.filePrompt` for the original task; Factory supplies
prompts for later stages. `image` is a list of attachments for agents that
support them. `commitMessage` applies when publishing changes.

Section values replace shared values, including explicit `false`, empty
strings, and empty lists. Omitted options use Agent Sandbox defaults.

### GitHub pull request reviewers

Set `agentSandbox.run.pr` to `true` and list GitHub usernames in
`agentSandbox.run.reviewers`. Agent Sandbox requests these reviewers
when implementation creates a new pull request.

```json
{
  "agentSandbox": {
    "run": {
      "pr": true,
      "reviewers": ["alice", "bob"]
    }
  }
}
```

### Flag critical files in pull requests {#critical-files}

Add a top-level `critical` section to call out changes that need extra review.
List exact file paths under `files` and directory paths under `folders`.
Directories match files at any depth. Use paths relative to the project folder.

```json
{
  "critical": {
    "files": ["go.mod"],
    "folders": ["internal/auth"]
  }
}
```

Software Factory checks committed changes on the workflow branch. Matches appear
in the [existing pull request's description](reports.md#github-pull-request-summaries).

## Stage agents and models

Use `stages` to change individual steps:

```json
{
  "stages": {
    "implementation": {"effort": "high"},
    "codeReview": {"agent": "claude", "model": "claude-sonnet-4-6"}
  }
}
```

Authenticate each agent you use. When switching agents, choose a compatible
model too.

| Stage key | Step |
| --- | --- |
| `implementation` | Implement the task. |
| `codeReview` | Review code and apply corrections. |
| `securityReview` | Review security and apply corrections. |
| `riskClassification` | Classify the final risk. |
| `reviewChanges` | Write a read-only walkthrough. |

All five stages accept `agent`, `model`, `effort`, `customSkill`, and `disabled`.
Security review also accepts `saveFindings`.

Omitted or empty stage `agent` and `model` values keep the inherited settings.
For `effort`, omission or `null` inherits; `""` overrides with an empty value.
Agent Sandbox validates supported agents, models, and effort values.

## Custom skills

Add a skill name to any stage:

```json
{
  "stages": {
    "implementation": {"customSkill": "implementation-guide"},
    "codeReview": {"customSkill": "project-review"}
  }
}
```

Create `.agents/skills/<name>/SKILL.md` in your project. Factory also checks
`.claude/skills/<name>/SKILL.md`, using the first match. Supply a directory
name, not a path.

Skills add instructions to the task or the stage's default review instructions.
A missing or unreadable skill stops the workflow before agent execution when
its stage is due to run. Disabled stages do not load their skills.

## Custom code review prompt

To replace the default code review instructions, create this file in your
project, next to `software-factory.json`:

```text
custom-prompts/code-review.md
```

When the file exists, code review uses its text instead of the bundled review
prompt and `code-review` skill. Factory prints
`codeReview: using custom prompt <path>` and builds the prompt in this order:

1. Your `custom-prompts/code-review.md` text.
2. The stage's `customSkill`, when configured.
3. The task and supporting documents.
4. Factory's report instructions, which later stages read.
5. The stage change summary, when execution logging is on.

The file name must match exactly: `code_review.md`, `Code-Review.md`, or any
other file in `custom-prompts/` is ignored. An empty file, or a directory named
`code-review.md`, stops the workflow before agent execution. Disabled or
unselected code review stages do not read the file. Other stages keep their
default prompts.

## Custom security review prompt

To replace the default security review criteria, create this file in your
project, next to `software-factory.json`:

```text
custom-prompts/security-review.md
```

Factory prints `securityReview: using custom prompt <path>`. Without
`saveFindings`, the file replaces the bundled review prompt and
`security-review` skill, and the prompt uses the same order as code review:

1. Your `custom-prompts/security-review.md` text.
2. The stage's `customSkill`, when configured.
3. The task and supporting documents.
4. Factory's report instructions, which later stages read.
5. The stage change summary, when execution logging is on.

With `saveFindings: true`, the file replaces only the security criteria. The
read-only restrictions, the configured `customSkill`, the task and host
evidence, and the JSON report schema stay in force.

The file name must match exactly: `security_review.md`, `Security-Review.md`, or
any other file in `custom-prompts/` is ignored. An empty file, or a directory
named `security-review.md`, stops the workflow before agent execution. Disabled
or unselected security review stages do not read the file. Each stage reads only
its own file, so a security review override never changes code review, and the
reverse. Other stages keep their default prompts.

## Custom change walkthrough prompt

To replace the final change walkthrough instructions, create this file in your
project, next to `software-factory.json`:

```text
custom-prompts/review-changes.md
```

Factory prints `reviewChanges: using custom prompt <path>`. The file replaces
the bundled review-changes prompt and `review-changes` skill. Because the
walkthrough depends on host-collected Git evidence and a fixed report location,
Factory always appends the fixed frame after your text. The prompt is built in
this order:

1. Your `custom-prompts/review-changes.md` text.
2. The stage's `customSkill`, when configured.
3. The task and supporting documents.
4. The host-collected Git evidence for the worktree.
5. The read-only rule and the walkthrough report path.

The walkthrough is still saved as `05-reviewChanges.md` in the execution log,
like a default run.

The file name must match exactly: `review_changes.md`, `Review-Changes.md`, or
any other file in `custom-prompts/` is ignored. An empty file, or a directory
named `review-changes.md`, stops the workflow before agent execution. A
disabled or unselected walkthrough stage never reads the file, and an override
never changes another stage.

## Disabling stages

Set `disabled: true` to skip a stage:

```json
{
  "stages": {
    "securityReview": {"disabled": true}
  }
}
```

Later stages still run. Skipped stages produce no stage log or report.
Risk classification notes missing review evidence.

If you skip implementation, the selected sandbox worktree must already exist.
If you skip every stage, configuration and context checks still run.

## Save security findings without corrections

To get suggested fixes without applying them:

```json
{
  "stages": {
    "securityReview": {"saveFindings": true}
  }
}
```

Security review makes one pass without editing task files, committing, pushing,
or opening a PR. Findings, suggested fixes, and verification gaps go into
`summary.log`. Risk classification receives the unapplied findings.
Other stages keep their usual behavior.

The default is `false`; `null` also means `false`. Findings do not stop later
stages, but execution errors do. See [reports](reports.md).

## Supporting documents

```json
{
  "documents": ["requirements.md"],
  "googleDrive": {
    "folders": ["Project Documentation"],
    "files": ["https://docs.google.com/document/d/DOCUMENT_ID/edit"]
  }
}
```

Local paths are relative to the project folder, even when `--config` points to a
file elsewhere. Omit sections you do not
need. For Drive, provide folders, document URLs, or both. Folder names must
identify one accessible folder; only Google Docs directly inside it are loaded.

Drive requires `service_account.json` in the project folder and shared access
for that account. Keep credentials private. See [supporting documents](documents.md)
and [Google Drive setup](providers-setup/google-drive.md).

## Sandbox settings transport

Factory sends settings to Agent Sandbox as CLI flags. It creates no sandbox
configuration file. Relative paths keep the project folder as their base.
Factory's generated prompts and stage controls take priority over configured
values.

Set `SOFT_FACTORY_CODEX_API_KEY` for Codex or `SOFT_FACTORY_CLAUDE_API_KEY` for
Claude in the environment that starts Software Factory. Set both if stages use both
agents. Software Factory reads credentials from the environment and ignores the
section `apiKey` field. If the matching variable is unset or empty, Agent Sandbox
uses its existing authentication behavior. A supplied key may be visible in
Agent Sandbox's process arguments while the stage is running.

::: tip Migrating an older configuration
Rename `config.json` to `software-factory.json`, or pass it with `--config`. Move top-level `customSkills` values into
`stages.<stage>.customSkill`, and `disabledStages` entries into
`stages.<stage>.disabled: true`. Keep existing stage assignments.
:::
