# Push and pull requests

Choose what should happen when the agent finishes:

| Mode | Result |
| --- | --- |
| No publishing flags | The agent is instructed to leave changes uncommitted in its worktree. |
| `--push` / `-p` | The agent commits; the host pushes the branch to `origin`. |
| `--pr` | The agent commits and prepares PR text; the host pushes and creates or reuses a GitHub PR. |

For either publishing mode, configure your Git commit identity on the host
and ensure you can push to `origin`. The agent uses that identity inside
the container. Git push and GitHub operations happen on the host.

## Push a branch

```bash
agent-sandbox run -b add-test -a claude --push \
  -q "add a regression test for the login redirect"
```

Add `-c "Fix login redirect"` to specify the exact commit message. Otherwise,
the agent chooses a message from its actual changes.

## Create a GitHub pull request

Install GitHub CLI and authenticate it on the host for the server used by
`origin`. For github.com:

```bash
gh auth login
gh auth status
```

Start from a named local branch that exists on `origin`. Its name becomes the
recorded PR base; it must differ from the task's branch. The origin fetch and
push URLs must identify the same GitHub repository, with one push destination.

```bash
agent-sandbox run -b fix-login -a codex --pr \
  -q "fix the login redirect loop and add a regression test"
```

`--pr` includes the push; you do not need `--push`. The agent prepares the
title and body during the same session, using the full branch comparison.
The body starts with a summary of up to three lines, followed by a checklist.
A new PR is created ready for review, rather than as a draft.
Publication requires a successful agent exit and a clean worktree. If there
are no reviewable differences against the base, the initial run skips both
the push and PR creation.

If an open PR already exists for the same repository, head branch, and base,
the tool prints its URL and preserves its title, body, and draft status.

## Open a PR from existing sandbox commits

```bash
agent-sandbox create-pr --repo /path/to/project -b fix-login
```

Both flags are required. Use an absolute or relative path inside the original
repository checkout. The command uses the registered worktree's recorded base,
pushes existing commits to `origin` if needed, and leaves pending edits alone.
If there are no reviewable committed changes, it reports that and exits
successfully.

A matching open PR is reused as it is. For a new PR, the command uses a valid
`.agent-sandbox-pr.json` for the title and body. The fallback uses the branch
name as the title and starts with an empty body. An unusable JSON file also
produces a warning. Existing verification evidence is included when available,
and the command keeps the local JSON and evidence files.

## Update the PR

```bash
agent-sandbox resume -b fix-login -a codex --pr \
  -q "address the review feedback and run the relevant tests"
```

The original base is retained for later resumes. Detached starts and older
records without a stored base cannot use `--pr`.

`resume --pr` requires an existing open PR for the recorded head and base.
After a successful agent exit with a clean worktree, it pushes and appends a
summary of up to three lines followed by a checklist of this session's committed
changes to the current PR description.
Earlier text, the title, draft status, and reviewers are preserved. If the
agent reports no net session changes, it pushes without editing the description.
`resume-tui --pr` behaves the same way.

If PR creation or a description update fails after pushing, the branch stays
published and the command reports an error. Failed description updates are
not saved or replayed on the next resume. See [publication recovery](troubleshooting.md#push-or-pr-creation-fails).

## Verification in pull requests

When creating a new PR or appending a resumed session's description, the host
collects available files from `.agent-sandbox-verification/` in the worktree.
Text files (`.txt`, `.log`, `.md`, `.json`) are embedded as collapsible sections
in the PR description. Supported images and videos are passed to GitHub CLI
with `--attach`. Hidden files and directories, temporary scripts, and unsupported
file types are excluded.

After successful creation or a successful resumed description update, the host
removes local evidence contents while preserving `.gitignore`. An initial run
that reuses an existing PR leaves its description and local evidence unchanged.
A resume reporting no net session changes also leaves both unchanged.
Push-only runs do not publish or clean up evidence.

A missing evidence directory does not block publication. Errors reading evidence
or attaching it can still fail publication after the branch was pushed. The
agent is instructed to keep text evidence concise enough to fit within the
PR description's 65,536-character limit. Review the
[verification summary](running.md#review-verification-evidence) for actual checks
and limitations; an agent's successful exit does not guarantee its checks passed.

## Request reviewers

Pass one plain GitHub username per repeatable flag, without a shorthand:

```bash
agent-sandbox run -a claude --pr --reviewers alice --reviewers bob -q "fix the login redirect"
```

On `run` and `run-tui`, explicit CLI values replace `run.reviewers` entirely;
lists are not combined. Omit the flag to use the JSON list. Pass
`--reviewers=""` alone to clear configured reviewers. Empty or whitespace-only
entries in any other list, including a clear value mixed with named reviewers,
are usage errors before sandbox execution.

Surrounding whitespace is trimmed. Usernames may contain letters, digits, and
hyphens, starting with a letter or digit. Mentions (`@alice`), emails, teams,
comma-separated lists, and option-like strings are rejected. Duplicate names
are removed case-insensitively, retaining first occurrence order and spelling.

For saved defaults, add usernames to the `run` section:

```json
{
  "agent": "codex",
  "run": {
    "pr": true,
    "reviewers": ["alice", "bob"]
  }
}
```

Then supply your prompt with `agent-sandbox run -q "your task"`.
Reviewer requests apply only when creating a new PR with `--pr` through `run`
or `run-tui`. Existing PRs are preserved. Push-only runs, absent `--pr`, no
reviewable changes, agent failures, and cancellation do not request reviewers.
If PR creation reports an error but recovery finds the PR, the host checks its
outstanding review requests without re-requesting them; missing requests remain
an error.

`resume` and `resume-tui` accept and validate the same flags, then ignore valid
reviewer values, including `--reviewers=""`. They do not add, remove, or
re-request reviewers. With `--pr`, they still require an existing open PR and
preserve its reviewers. The JSON schema is unchanged: reviewers are accepted
only in `run`; `resume.reviewers` and root-level `reviewers` are invalid.

