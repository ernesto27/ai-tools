# Commands and flags

Run workflow commands from your project directory.

| Command | Behavior |
| --- | --- |
| `software-factory` | Implement using `run.branch`, then review code, review security, classify risk, and explain changes. |
| `software-factory continue` | Continue implementation and all enabled stages using `resume.branch`. |
| `software-factory resume <path>` | Recover a logged run from its saved stage status, appending to the same log folder; uses `resume.branch`. |
| `software-factory stage NAME --project PATH --branch NAME` | Run exactly one stage on an existing branch, outside the pipeline order. See [Run one stage](#run-one-stage). |
| `software-factory doctor` | Check `agent-sandbox`, `git`, and `docker` on `PATH`; no configuration required. |
| `software-factory update` | Install the latest release using the bundled installer. |
| `software-factory check-version` | Check GitHub for a newer stable release and print JSON with `latest` and `newer`. |
| `software-factory audit --log /absolute/path/to/stage.log` | Generate an HTML audit report next to the log using the existing `resume.branch` worktree or shared `branch`. |
| `software-factory audit ps [--json]` | List active audits with their PID, project path, branch, and log path. With `--json`, print a JSON array instead. |
| `software-factory scheduled-task` | Create, edit, delete, or list [scheduled workflows](#scheduled-tasks). |
| `software-factory ps [--json]` | List your active workflows and their latest stage status. With `--json`, print a JSON array instead. See [Script the process lists](#script-the-process-lists). |
| `software-factory stop --project PATH --branch NAME [--wait]` | Request a graceful stop for one active workflow. With `--wait`, block until it exits. |

| Flag | Purpose |
| --- | --- |
| `--jira URL` | Use a [Jira Cloud issue](providers-setup/jira.md) as the workflow task. |
| `--trello URL` | Use a Trello card's title and description as the task for the default workflow, `continue`, `resume`, or `stage`. |
| `--file PATH` | Run the default workflow with one local prompt file and a new branch. |
| `--image PATH` | Append an image for implementation only; repeat for the default workflow, `continue`, or `stage implementation`. |
| `--dry-run` | Show a stage table with actions, agents, and planned publication, followed by settings and the shared task. Does not execute the workflow. Cannot be combined with `--detach`. |
| `--detach` | Start the default workflow, `continue`, `resume`, or `stage` in the background on Linux or macOS. |
| `--no-verification` | Skip automatic Agent Sandbox verification instructions for the default workflow, `continue`, `resume`, or `stage`. Existing verification files can still be attached to a PR. |
| `-c`, `--config PATH` | Read this configuration file instead of `software-factory.json`; available for the default workflow, `continue`, `resume`, `stage`, and `audit`. |
| `-v`, `--version` | Print the release tag, or `dev` for a local build. |
| `-h`, `--help` | Show command help. |

Pass `--image` once per image. Flag images follow `agentSandbox.run.image`
in the default workflow or `agentSandbox.resume.image` in `continue`, in the
order given. They apply only to the current invocation and are not sent to later
stages. Relative paths resolve from the project root, even with `--config`.
Quote filenames with spaces. Commas are part of the filename, not separators.
Empty or whitespace-only paths are rejected. You can combine `--image` with `--jira` or `--trello`.

```bash
software-factory continue --image 'screenshots/before, desktop.png' --image screenshots/after.png
```

## Run one stage

`stage` runs exactly one stage on an existing branch, at any moment, instead of
the full pipeline. Like `stop`, it requires `--project` and `--branch`.

```bash
software-factory stage codeReview --project /path/to/project --branch fix-login
```

- Stage names are case-sensitive: `implementation`, `codeReview`,
  `securityReview`, `riskClassification`, `reviewChanges`. Other names are
  rejected with the list of valid stages. Run one stage per call.
- Factory works from `--project`: `software-factory.json` (or `--config`),
  `.env`, skills, documents, and logs resolve there, so you can run it from any
  directory.
- `implementation` resumes the branch with `agentSandbox.resume` settings, like
  `continue`. `--image` is accepted only for `implementation`.
- `riskClassification` uses only review reports produced in the same
  invocation. On its own it runs without review evidence; it does not reuse
  reports from earlier runs.
- The selected stage runs even when `stages.<name>.disabled` is `true`.
- Logs go to a `stage-<local-timestamp>` folder that lists only the selected
  stage. After a successful stage, the critical-files check and the pull
  request execution summary run as in a full workflow.

For Trello, set `TRELLO_API_KEY` and `TRELLO_API_TOKEN` in the environment or
project-root `.env`. Use a read-only token from an account that can open the
card. See the [Trello setup guide](providers-setup/trello.md) for steps to create
the key and token. Choose one task source per run when using `--trello`, `--jira`, or `--file`.

```bash
software-factory --trello 'https://trello.com/c/Ab12Cd34/fix-login'
```

By default, Software Factory reads `software-factory.json` from the project root,
including embedded `agentSandbox` settings. Pass `--config` to use another file:

```bash
software-factory --config configs/staging.json
```

Relative paths inside that file stay relative to the project root, not to the
file's folder. Scheduled tasks can select a custom file with an absolute
`--config` path. Software Factory passes supported sandbox settings through flags
without generating a sandbox configuration file.
See [authentication and transport details](configuration.md#sandbox-settings-transport).

See [configuration](configuration.md) for JSON properties and
[reports](reports.md) for output locations and review statuses.

## Run a workflow in the background {#background-workflows}

Run `software-factory --detach` from your project directory.
The launcher prints the child PID and returns the terminal prompt. Check the
[execution logs](reports.md#execution-logs) for stage output. Install
`agent-sandbox` before starting a detached run.

Run `software-factory ps` from any directory to see the PID, project path,
branch, and last recorded stage result for active foreground and detached
workflows. Until a stage result is recorded, `ps` shows `RUNNING` in the
stage column and `PENDING` in the status column.

To stop a run, use the project path and exact branch shown by `ps`:

```bash
software-factory stop --project "/path/to/project" --branch fix-login
```

The command sends a stop request when exactly one active workflow matches and
returns immediately. Check `ps` again to confirm it has exited, or add `--wait`
to block until the workflow exits:

```bash
software-factory stop --project "/path/to/project" --branch fix-login --wait
```

With `--wait`, the command prints `Workflow stopped` after the process exits.
If the workflow is still running after 60 seconds, it fails with
`workflow PID N is still running after 1m0s` and leaves the workflow running.
To recover the interrupted run, see
[Resume a failed or interrupted run](workflow.md#resume-a-failed-or-interrupted-run).

### Script the process lists {#script-the-process-lists}

Add `--json` to `ps` or `audit ps` when another program reads the list. Each
command prints one JSON array, one object per active process, and prints `[]`
when nothing is active:

```bash
software-factory ps --json
# [{"pid":4821,"project":"/path/to/project","branch":"fix-login"}]

software-factory audit ps --json
# [{"pid":4907,"project":"/path/to/project","branch":"fix-login","log":"/path/to/stage.log"}]
```

Workflow objects do not include the stage or status columns. If listing fails,
the error goes to stderr, the command exits with a non-zero status, and
nothing is printed to stdout. Without `--json`, both commands print the usual
table.

## Schedule a workflow {#scheduled-tasks}

On Linux or macOS, run these commands from the project directory.
The installed `software-factory` must be on your `PATH` when you create or edit
a schedule, and `agent-sandbox` must be on
cron's `PATH` when the job runs.

```sh
software-factory scheduled-task create --name weekday-morning --file task.txt --cron '30 8 * * 1-5'
software-factory scheduled-task edit --name weekday-morning --file task.txt --cron '0 9 * * 1-5'
software-factory scheduled-task delete --name weekday-morning
```

The first command schedules 8:30 a.m. on weekdays. The second changes it to
9:00 a.m. Names are unique within the project. Use a relative or absolute
`--file` path and quote the five-field `--cron` expression. To edit only the
prompt file, omit `--cron` to keep the existing time.

Pass an absolute `--config` path to create or edit a schedule with a custom
configuration. Software Factory checks the selected file before saving. On edit,
omit both configuration flags to keep the current selection.

```sh
software-factory scheduled-task create --name nightly --file task.txt --cron '0 22 * * *' --config '/path/to/configs/nightly.json'
software-factory scheduled-task edit --name nightly --file task.txt --default-config
```

`--default-config` clears the custom selection. The next run uses the
repository's `software-factory.json`.

From any directory, use `list` with the repository path. Relative paths resolve
from your current directory.

```sh
software-factory scheduled-task list --path /path/to/repo
```

The command prints a JSON array of saved schedules, including entries pending
crontab installation. A repository with no saved schedules returns `[]`.
Custom selections include an absolute `configPath` in the JSON. Schedules
that use the repository default omit that field.

Each job starts in the project directory and uses the scheduled file as the
task prompt. It reads the current contents of the custom config or the
repository default each time it runs. Each run gets a new branch and uses it
for all enabled stages.

Use `crontab -l` to see the installed jobs. Scheduled output, including
startup errors, is appended to
`~/.config/software-factory/scheduled-tasks/cron-output.log`. For stage logs
and summaries, see [reports](reports.md).
