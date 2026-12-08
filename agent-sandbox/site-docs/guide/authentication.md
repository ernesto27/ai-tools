# Authentication

Use your agent's existing host session, or supply an API key for Codex,
Claude Code, opencode, or Pi. Both modes use your own provider account.

## Use your existing host session

Install and authenticate the selected agent on your host first, following
that agent's login instructions. Then select it with `-a`:

```bash
agent-sandbox run -a claude -q "inspect this repository and summarize its structure"
```

The tool validates and mounts these existing paths:

| Agent | Required host paths |
| --- | --- |
| `codex` | `~/.codex/` |
| `claude` | `~/.claude/` and `~/.claude.json` |
| `opencode` | `~/.config/opencode/`, `~/.local/share/opencode/`, `~/.local/state/opencode/` |
| `pi` | `~/.pi/agent/` |

Missing paths cause an error; the tool does not create them for you.

## Use an API key

Pass `--apiKey <key>` on `run`, `resume`, `run-tui`, or `resume-tui`:

```bash
agent-sandbox run -a codex --apiKey "$OPENAI_API_KEY" -q "inspect this repository"
agent-sandbox resume -b fix-login -a codex --apiKey "$OPENAI_API_KEY" --pr -q "add a regression test"
agent-sandbox run -a pi -m openrouter/openai/gpt-6-luna --apiKey "$OPENROUTER_API_KEY" -q "inspect this repository"
agent-sandbox run -a opencode -m deepseek/deepseek-v4-pro --apiKey "$DEEPSEEK_API_KEY" -q "inspect this repository"
```

The flag has no shorthand and overrides the selected section's JSON `apiKey`.
Omit it to use that section's value and existing defaults.

Alternatively, create `agent-sandbox.json` in the invocation directory.
For Codex:

```json
{
  "run": {
    "agent": "codex",
    "apiKey": "<YOUR_OPENAI_API_KEY>",
    "query": "inspect this repository and summarize its structure"
  }
}
```

Then run:

```bash
agent-sandbox run
```

For Claude Code, use `"agent": "claude"` and your Anthropic API key instead.
For Pi, set `"agent": "pi"` and a `provider/model` ID in `model` or with
`--model`. API-key mode supports `openai`, `anthropic`, and `openrouter`.
Use host authentication for Pi's `openai-codex` ChatGPT provider.
For opencode, set `"agent": "opencode"` and a `provider/model` ID. API-key mode
supports `deepseek`, `openrouter`, `openai`, `anthropic`, and `opencode`, and
does not load your host `opencode.json`.
In JSON, `apiKey` is supported only in the `run` and `resume` sections.

In this mode, the key is supplied to the container as the provider's environment
variable. The container uses a temporary home and does not mount host agent
credentials. Keys are not added to prompts, worktree records, help, or
transcript output.

::: warning Keep your key out of Git
Replace the placeholder locally and add `agent-sandbox.json` to your
project's `.gitignore` before storing a real key. Do not include keys in
prompts, screenshots, or shared logs.
:::

Continue with [your first run](first-run.md).
