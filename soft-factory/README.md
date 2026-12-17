# Software Factory

[Read the documentation](https://ernesto27.github.io/ai-tools/soft-factory/).

Software Factory is a command-line tool that uses `agent-sandbox` to implement a task, review the changes, apply corrections, assess the final risk, and explain the final changes.

You can provide a task from a local file, a Jira issue, or a Trello card. Supporting documents can come from local files or Google Drive.

## Preview the workflow

```bash
software-factory --dry-run
software-factory --dry-run --config configs/staging.json
```

The preview starts with a table of all five stages, including skipped stages,
selected agents, and planned publication. Additional settings and the shared
local task appear below the table. It does not fetch Jira, Trello, GitHub Issues, or Google
Drive content or generate stage reports. It does not launch an agent, create a
worktree or execution log, or publish changes. `--dry-run` is only available on
the default workflow and cannot be combined with `--detach`.

## Configuration

Create `software-factory.json` in the project root before running Software Factory.
It is the single user-maintained workflow configuration source.

### `software-factory.json`: workflow and sandbox settings

By default, the CLI reads `software-factory.json` from the current working
directory. Pass `--config PATH` (or `-c PATH`) to the default workflow,
`continue`, `resume`, `stage`, or `audit` to read another file, for example
`software-factory --config configs/staging.json`. Relative paths inside it stay
relative to the current working directory. Scheduled tasks use the repository's
`software-factory.json` by default. Use an absolute `--config` path to select a
custom file, and use `scheduled-task edit --default-config` to restore the default.
There is no automatic fallback to an old `config.json`.

All property names use lower camelCase, including nested properties. These are all the options currently supported:

| Option | Purpose |
| --- | --- |
| `agentSandbox` | Embedded Agent Sandbox shared fields and `run`/`resume` sections; see transport details below. |
| `documents` | Optional list of local document paths. Paths resolve relative to this configuration file. Use `[]` or omit it when no local documents are needed. Blank paths are rejected. |
| `googleDrive` | Optional Google Drive settings. When present, at least one of `folders` or `files` must contain an entry. Omit this section when Drive is not needed. |
| `googleDrive.folders` | Optional list of exact folder names. Each name must identify one accessible folder. Blank names are rejected. |
| `googleDrive.files` | Optional list of full Google Docs URLs. Documents can be outside the configured folders. URLs are validated when configuration loads, before the Drive client starts. |
| `stages.codeReview.customSkill` | Optional project skill name for code review. |
| `stages.securityReview.customSkill` | Optional project skill name for security review. |
| `stages.riskClassification.customSkill` | Optional project skill name for risk classification. |
| `stages.reviewChanges.customSkill` | Optional project skill name for the final change walkthrough. |
| `stages` | Optional per-stage agent, model, and effort overrides and review-stage custom skills. Overrides take priority over section and shared sandbox settings. |
| `stages.<stage>.effort` | Optional effort string for any stage. Omitted or null inherits; an empty string explicitly overrides inherited effort. Supported values are validated by Agent Sandbox. |
| `stages.<name>.disabled` | Optional boolean for any of the five stages. Set `true` to skip the stage; omission or `false` enables it. See [Disabling stages](#disabling-stages). |

Minimal example:

```json
{
  "documents": [],
  "agentSandbox": {
    "agent": "codex",
    "branch": "factory-task",
    "run": {"filePrompt": ["task.txt"]},
    "resume": {"push": false},
    "pr": false
  }
}
```

To add project-specific review instructions, set one skill name in
`stages.<stage>.customSkill`, alongside that stage's agent and model settings.
Skill names keep their own spelling; only property names use camelCase.
The former top-level `customSkills` property is ignored. Move each existing
value into its corresponding stage; there is no automatic migration or fallback.
Custom skills are supported by the four review stages shown below.

```json
{
  "stages": {
    "codeReview": {"customSkill": "test-code-review"},
    "securityReview": {"customSkill": "test-security-review"},
    "riskClassification": {"customSkill": "test-risk-classification"},
    "reviewChanges": {"customSkill": "test-review-changes"}
  }
}
```

Each name must be one directory name, not a path. Software Factory searches for
`.agents/skills/<name>/SKILL.md` first, then `.claude/skills/<name>/SKILL.md`,
relative to `software-factory.json`, and gives the first match to that stage
after its default skill.

To replace the default code review instructions entirely, create
`custom-prompts/code-review.md` next to `software-factory.json`. When the file
exists, code review uses it instead of the bundled review prompt and
`code-review` skill, and prints `codeReview: using custom prompt <path>`.
Software Factory still appends the configured `customSkill`, the task and supporting
documents, its report instructions, which later stages need, and the stage
change summary when execution logging is on. The name must match exactly; other
files in `custom-prompts/` are ignored. An empty file or a
directory with that name stops the workflow before agent execution. Disabled or
unselected code review stages do not read the file. Other stages keep their
default prompts.

Security review accepts `custom-prompts/security-review.md` the same way and
prints `securityReview: using custom prompt <path>`. Without `saveFindings`, the
file replaces the bundled security review prompt and `security-review` skill.
With `saveFindings: true`, it replaces only the security criteria: the read-only
restrictions, the configured `customSkill`, the task and host evidence, and the
JSON report schema still apply. Each stage reads only its own file, so one
override never changes the other review.

The final change walkthrough accepts `custom-prompts/review-changes.md` and
prints `reviewChanges: using custom prompt <path>`. The file replaces the
bundled `review-changes` instructions and `review-changes` skill, and Factory
builds the prompt in this order: your custom prompt text, the configured
`customSkill`, the task and supporting documents, the host-collected Git
evidence, then the read-only rule and the walkthrough report path. The
walkthrough is still archived as `05-reviewChanges.md` in the execution log.
The name must match exactly; an empty file or a directory with that name stops
the workflow before agent execution. Disabled or unselected walkthrough stages
never read the file, and no other stage changes.

A configured skill for an enabled stage at or after the selected start stage
that is missing or cannot be read stops the workflow before agent execution.

Example using both local documents and Google Drive:

```json
{
  "documents": ["requirements.md", "guidelines.md"],
  "googleDrive": {
    "folders": ["Project Documentation"],
    "files": ["https://docs.google.com/document/d/DOCUMENT_ID/edit?tab=t.0"]
  }
}
```

Google Drive requires a separate credentials JSON file named **`service_account.json`** in the project folder. This is the service-account key downloaded from Google Cloud, not `software-factory.json`. The filename and location are fixed in the current version.

The downloaded file must contain service-account credentials, including:

```json
{
  "type": "service_account",
  "client_email": "drive-reader@YOUR_PROJECT_ID.iam.gserviceaccount.com",
  "private_key": "..."
}
```



When `googleDrive` is configured, a missing or invalid credentials file stops the workflow. Without `googleDrive`, this file is not required. Keep the key private; `service_account*.json` files are ignored by Git.

Folder loading includes only Google Docs directly inside the selected folders. Individual URLs load the specified Google Docs regardless of their folder. See [Google Drive setup](GOOGLE_DRIVE_SERVICE_ACCOUNT_SETUP.md) for download and sharing instructions.

#### Per-stage effort

Set `effort` inside any of the five stages to control its effort independently.
Merge these settings into your existing `software-factory.json`, preserving
existing agent, model, custom skill, and other assignments:

```json
{
  "stages": {
    "implementation": {"effort": "high"},
    "codeReview": {"effort": "medium"},
    "securityReview": {"effort": "high"}
  }
}
```

Stage effort takes priority over the active `agentSandbox.run` or
`agentSandbox.resume` section, then shared `agentSandbox.effort`.
If none is configured, Agent Sandbox applies its defaults. Normal
implementation uses `run`; continuation implementation and later stages
use `resume`.

Omitting stage effort or setting it to `null` preserves inheritance.
Setting `"effort": ""` explicitly overrides inherited effort and forwards an
empty value. Factory forwards strings unchanged; Agent Sandbox validates
supported values for the selected agent. Other JSON types cause a configuration
parsing error. Stage effort does not enable a disabled stage.

#### Disabling stages

Set `disabled: true` inside a stage to skip it without changing the order of later stages. Merge the stage settings into your existing `software-factory.json`:

```json
{
  "stages": {
    "securityReview": {"disabled": true},
    "riskClassification": {"disabled": true}
  }
}
```

All five stage keys support this property: `implementation`, `codeReview`, `securityReview`, `riskClassification`, and `reviewChanges`. Omission or `false` enables a stage when it is eligible for the selected workflow. Normal JSON decoding also treats `null` as false; incompatible value types return a configuration parsing error.

The former top-level `disabledStages` property is ignored. Move each listed stage to `stages.<name>.disabled: true` manually; there is no automatic migration or fallback. Preserve its existing agent, model, custom skill, and other settings.

Each skipped stage prints `Skipping disabled stage: <name>` and, when execution logging is enabled, adds that line to `summary.log`. Skipped stages start no agent, create no stage log or report, and do not load their configured custom skill. Skill names are still validated.

Disabling a stage never disables later stages. Risk classification uses only
the reports from reviews that ran in the current invocation and states when
review evidence is missing. Disabling `implementation` does not change branch
selection: the default workflow still uses `run.branch`, so that sandbox
worktree must already exist, and the final walkthrough still runs unless
`reviewChanges` is also disabled. Environment, branch, remote task, and
document checks still run when every stage is disabled. The command then
succeeds without starting an agent.

### Sandbox settings transport

Factory passes supported `agentSandbox` settings as CLI flags and creates no
sandbox configuration JSON files. It keeps the project root as the subprocess
working directory, so relative task, image, and mounted-file paths resolve
from the project root. `--filePrompt` selects a task prompt, not a
configuration file; no `--config` flag is added.

Set `SOFT_FACTORY_CODEX_API_KEY` for Codex or `SOFT_FACTORY_CLAUDE_API_KEY` for
Claude in the environment that starts Software Factory. Set both if stages use both
agents. Software Factory reads credentials from the environment and ignores the
section `apiKey` field. If the matching variable is unset or empty, Agent Sandbox
uses its existing authentication behavior. A supplied key may be visible in
Agent Sandbox's process arguments while the stage is running.

`agentSandbox` is required. If it is `null` or `{}`, Factory supplies no sandbox
settings and Agent Sandbox applies defaults and command requirements. A missing
local task path may still cause a contextual Factory file-read error. The
local task comes from `agentSandbox.run.filePrompt`, including on `continue`
and `resume`. Pass the provider URL for a new remote task or to refresh it with
`continue`. See [Use a GitHub issue task](#use-a-github-issue-task) for GitHub
recovery instructions.

### `agentSandbox`: agent and task

The `run` section controls implementation. The `resume` section controls code review, security review, risk classification, and the final change walkthrough. Set the same branch in both sections so all stages use the same sandbox worktree.

Software Factory decodes `agentSandbox` using Agent Sandbox's exported Go configuration
type and loads the unified configuration once per workflow. Factory reports
filesystem and JSON decoding/type errors and validates its own properties.
Agent Sandbox owns sandbox defaults, allowed agents/models, and command requirements.
Factory forwards supported settings through CLI flags; it does not reproduce the
Agent Sandbox JSON loader's strict unknown-field checks. Use camelCase keys such
as `filePrompt`, `baseImage`, and `commitMessage`.
Keep explicit branch names for Factory's worktree reports and execution logs.

Example for a local task:

```json
{
  "documents": [],
  "agentSandbox": {
    "run": {
      "agent": "codex",
      "branch": "factory-task",
      "filePrompt": ["task.txt"],
      "push": false,
      "pr": false
    },
    "resume": {
      "agent": "codex",
      "branch": "factory-task",
      "push": false,
      "pr": false
    }
  }
}
```

Choose a new branch name for each new task. For `continue`, use an existing sandbox branch in `resume.branch`; list available branches with `agent-sandbox worktree-list`.

Example configuration for a remote task supplied by `--jira`, `--trello`, or `--github-issue`.

```json
{
  "documents": [],
  "agentSandbox": {
    "run": {
      "agent": "codex",
      "branch": "eng-123",
      "push": false,
      "pr": false
    },
    "resume": {
      "agent": "codex",
      "branch": "eng-123",
      "push": false,
      "pr": false
    }
  }
}
```

Shared fields are `agent`, `model`, `effort`, `baseImage`, `branch`, `push`,
`pr`, `hn`, and `file`. A `run` or `resume` section can override each of them
and can also set `query`, `filePrompt`, `commitMessage`, and `image`. Factory
passes strings as individual arguments, booleans as `--push=false` /
`--pr=false` / `--hn=false` (or `true`), and lists as repeatable flags.
Unspecified options are omitted so Agent Sandbox retains its defaults.

Common settings in either section:

| Option | Purpose |
| --- | --- |
| `agent` | Agent to use: `codex`, `claude`, `opencode`, or `pi`. Reviews require subagent support. |
| `branch` | Sandbox branch to create (`run`) or continue (`resume`). |
| `filePrompt` | Ordered array of local task paths, relative to the working directory. Set it in `run`, including for resume workflows; Software Factory supplies review prompts. |
| `model` | Optional model selection; otherwise use the agent's default. |
| `baseImage` | Optional container image with the tools your task needs, such as `golang:1.26-alpine` for Go tasks. |
| `push` | Commit and push changes after a sandbox stage. The examples leave this disabled. |
| `pr` | Commit, push, and create or reuse a GitHub pull request after a sandbox stage. The examples leave this disabled. |
| `commitMessage` | Optional commit message when `push` or `pr` is enabled. |
| `hn` | Allow the container to access host services; defaults to `false`. |
| `file` | Read-only file mounts; a section list replaces the shared list, including an empty list. |
| `effort` | Optional effort setting, validated by Agent Sandbox. |
| `image` | Optional list of image paths to attach for agents that support them. |
| `query` | Inline prompt supported by `agent-sandbox`. For Software Factory, use `run.filePrompt`, `--jira`, `--trello`, or `--github-issue` to supply the task to every stage. |

`run.filePrompt` accepts an array, even for one file: `["task.txt"]`.
For multiple files, use `["task.txt", "constraints.md"]`. Contents are joined
in order with two newline characters between files, preserving whitespace
and repeated paths. Change older string values to arrays; strings are no
longer supported. A missing or empty list cannot supply a local task, and
an unreadable file stops the stage with its path and array index.
`--jira`, `--trello`, and `--github-issue` supply the task in place of these files.

Set `run.reviewers` to a list of GitHub usernames to request when implementation
creates a new PR with `pr: true`.

When `continue`, `resume <path>`, or `stage implementation` resumes the
implementation stage with PR publishing enabled in Factory, implementation
can start before a PR exists. After the agent succeeds, Agent Sandbox updates
the matching open PR or creates one if the branch has reviewable changes.
This path requires Agent Sandbox v0.0.44 or newer. Other stages use their
existing PR validation rules.

Software Factory generates prompts for reviews and for tasks with supporting context or input from Jira, Trello, or GitHub Issues. GitHub issue recovery reuses the task saved by the original run.

## Requirements

- Go 1.26.0 or later when building from source.
- `agent-sandbox` installed and configured.
- Docker running and the selected agent authenticated.

Run the commands below from the project folder.

Check installed dependencies before configuring a workflow:

```bash
software-factory doctor
```

Doctor checks `agent-sandbox`, `git`, and `docker` on `PATH`, then displays all
results together in a table with Dependency, Status, and Path columns.
`FOUND` is green and `MISSING` is red by default; set a non-empty `NO_COLOR`
to disable colors.
The command exits with status 0 when all three are found and 1 if any are
missing. It works without configuration files and does not check agent CLIs,
API keys, versions, or Docker daemon access.

## Installation

For Linux x86_64 or macOS (Intel and Apple Silicon), run [install.sh](https://github.com/ernesto27/ai-tools/blob/master/soft-factory/install.sh) with curl:

```bash
curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/install.sh | bash
```

The installer downloads the archive for your platform from the latest stable Software Factory release, verifies its SHA-256 checksum, and installs `software-factory` in `~/.local/bin`. Set `INSTALL_DIR` to choose a different destination. Add that directory to your `PATH` if needed.

Alternatively, build from this folder:

```bash
go build -o /tmp/software-factory ./cmd/factory
mkdir -p "$HOME/.local/bin"
install -m 755 /tmp/software-factory "$HOME/.local/bin/software-factory"
```

Run `software-factory` from the project you want to work on. Create the configuration and task files there as described below. Review skills are bundled in the binary; files at `skills/<skill-name>/SKILL.md` in the working directory override the bundled instructions.

Run `software-factory -v` or `software-factory --version` to print the binary's release tag. Binaries built locally without an injected release tag print `dev`. These flags do not require configuration files.

The repository-root GitHub workflows run tests, vet, formatting checks, and a CLI build for `soft-factory/`. Pushing a tag matching `software-factory-v*` builds and verifies Linux x86_64, macOS Intel, and macOS Apple Silicon archives on native runners, then publishes all three archives and their checksums after tests and vet pass. A final installation job checks the public installer on each platform.

## Getting started

1. Write your task in `task.txt`.
2. Create `software-factory.json` using the unified local-task example above.
3. Start the workflow:

   ```bash
   go run ./cmd/factory
   ```

Software Factory runs these stages in order:

1. Implement the task.
2. Review the code and apply corrections.
3. Review security and apply corrections.
4. Classify the final risk as **LOW**, **MEDIUM**, **HIGH**, or **UNKNOWN**.
5. Write a read-only walkthrough of the final changes, including diff lines and flow diagrams.

To run one stage on an existing branch at any moment, outside the pipeline
order, use `stage` with the project directory and branch:

```bash
software-factory stage securityReview --project /path/to/project --branch fix-login
```

Valid stages are `implementation`, `codeReview`, `securityReview`,
`riskClassification`, and `reviewChanges`; run one per call. Configuration,
`.env`, skills, documents, and logs resolve from `--project`. `implementation`
resumes the branch like `continue` and is the only stage that accepts
`--image`. `riskClassification` uses only review reports from the same
invocation, so on its own it runs without review evidence. The selected stage
runs even when `stages.<name>.disabled` is true. A successful stage appends its execution summary to the pull request.

New workflows save logs in
`~/.config/software-factory/logs/<project-folder>-<id>/<sanitized-branch>/run-<local-timestamp>/`.
`continue` creates a `continue-<local-timestamp>` child and `stage` a
`stage-<local-timestamp>` child. The project folder is
where you invoke Factory, including a project subfolder inside a monorepo.
The ID is the first 12 hexadecimal characters of SHA-256 of that folder's
cleaned absolute path, separating projects with the same local folder name.
The location does not use `XDG_CONFIG_HOME` and cannot be configured.

Branch slashes and other unsupported characters become hyphens. Invocation
timestamps use local time in `YYYY-MM-DD_HH-MM-SS` format, without fractional
seconds. Collisions receive `-2`, `-3`, and later suffixes. The CLI prints the
absolute invocation path at startup. Existing project-local logs remain in
place and can still be passed to `software-factory resume <path>`.

Stage files are `01-implementation.log`, `02-codeReview.log`,
`03-securityReview.log`, `04-riskClassification.log`, and `05-reviewChanges.log`.
Retries can add a numeric suffix. The final walkthrough is saved separately
as `05-reviewChanges.md`. Timestamps inside log contents retain their existing
UTC format.

Each review stage allows up to three rounds. Reviews require reviewer and fixer subagents; unavailable subagents or incomplete necessary verification are reported as **BLOCKED**.

## Workflow

```mermaid
flowchart TD
    Task[Local file, Jira issue, Trello card, or GitHub issue] --> Context[Add local documents and Google Docs]
    Context --> Mode{Command}
    Mode -->|Default| Implement[Implement task in sandbox worktree]
    Implement --> Code
    Code --> Security[Security review and corrections]
    Security --> Risk[Classify final risk]
    Risk -->|Default workflow| Changes[Explain final changes]
    Changes --> DefaultReports[Reports in terminal and central project logs]
```

Each code or security review follows **review → corrections when needed → verification**, with up to three rounds. Failures before the final walkthrough stop the workflow. A walkthrough failure warns and does not change the exit status.

## Use a Jira task

Set `JIRA_EMAIL` and `JIRA_API_TOKEN` in your environment or in a local `.env` file. You can use `.env.example` as a starting point.

```bash
go run ./cmd/factory --jira 'https://your-company.atlassian.net/browse/ENG-123'
```

The issue summary and description replace the local task for every stage. Comments and attachments are not included. Supporting documents still apply, and `software-factory.json` is still required.

See the [Jira setup guide](site-docs/guide/providers-setup/jira.md) for credentials and configuration.

## Use a Trello task

Set `TRELLO_API_KEY` and `TRELLO_API_TOKEN` in the environment or project-root `.env`. The card title and description become the workflow task. See the [Trello setup guide](site-docs/guide/providers-setup/trello.md) for API key and read-only token instructions.

```bash
go run ./cmd/factory --trello 'https://trello.com/c/Ab12Cd34/fix-login'
```

## Use a GitHub issue task

Pass a GitHub.com issue URL to use its title and Markdown body as the task for
every enabled stage. For a private issue, set `GITHUB_ISSUE_TOKEN` in the
environment or project-root `.env`. Use a fine-grained token scoped to the
issue's repository with **Issues: Read-only** permission. Public issues can
be read without credentials.

```bash
software-factory --github-issue 'https://github.com/OWNER/REPO/issues/123'
software-factory continue --github-issue 'https://github.com/OWNER/REPO/issues/123'
software-factory resume /path/to/run-logs
```

The issue flag replaces the configured local task and is mutually exclusive with
`--file`, `--jira`, and `--trello`. New runs and `continue` also support `--detach`;
`--dry-run` previews a new run without fetching the issue. Only HTTPS issue links
on `github.com` are supported; redirects require using the issue's new URL.

`continue` fetches the latest title and body. `resume` takes the log directory
and reuses the saved task without an issue URL or token. See GitHub's
[issue endpoint](https://docs.github.com/en/rest/issues/issues#get-an-issue)
for token permissions.

## Add supporting documents

List local documents in `software-factory.json`:

```json
{
  "documents": ["requirements.md", "guidelines.md"]
}
```

Document paths are relative to the configuration file. Their contents accompany the task throughout the workflow.

To also include Google Docs from shared Drive folders:

```json
{
  "documents": ["requirements.md"],
  "googleDrive": {
    "folders": ["Project Documentation"]
  }
}
```

Save your service-account key as `service_account.json` in the project folder and share the Drive folder with that account. Folder names must identify a single accessible folder. Only Google Docs directly inside the selected folders are included; subfolders and other file types are excluded.

To load individual Google Docs without loading their folders, use `files`:

```json
{
  "googleDrive": {
    "files": [
      "https://docs.google.com/document/d/DOCUMENT_ID/edit?tab=t.0"
    ]
  }
}
```

Replace the example URL with your document's full Google Docs URL.
You can configure `folders` only, `files` only, or both in the same `googleDrive` block. At least one array must contain an entry. Individual documents can be in different folders, provided the service account has access to them. Invalid URLs fail when configuration loads; inaccessible documents or export errors stop the workflow during context loading.

See [Google Drive setup](GOOGLE_DRIVE_SERVICE_ACCOUNT_SETUP.md) for instructions.

## Reports

Reports appear in the terminal. The default workflow saves the code review,
security review, and risk classification output in their `.log` files, and
only the final walkthrough as `<invocation-path>/05-reviewChanges.md`.
The default workflow's `05-reviewChanges.md` shows the changed code lines,
file-by-file explanations, findings, and flow diagrams. Terminal setup and
command output from that final stage are shown live but are not saved in the
Markdown file. The agent writes the report in its sandbox worktree; Software Factory
copies it to the run logs and removes the worktree copy.
Findings in this report are informational. If the report cannot be generated
or saved, Software Factory prints a warning and keeps the result of the earlier
stages.

Run `./test-factory` from the repository root to execute the full implementation
workflow using `software-factory.json`, then check its new report. The script requires a
plain text flow diagram in the Markdown file and rejects Mermaid code fences.

Review reports include their status (**PASS**, **UNRESOLVED**, or **BLOCKED**), corrections, remaining findings, and verification gaps. Read the reports before accepting the changes: a successful command exit does not guarantee that every finding was resolved.

Local configuration, credentials, task files, and generated reports are ignored by Git. Keep sensitive content out of commits.
