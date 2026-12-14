# AI Tools

![AI Tools logo](geminis-color-1024.png)

Command-line tools and a desktop app for running AI coding agents and development workflows.

## Tools

- **[Agent Sandbox](agent-sandbox/)** — Runs Codex, Claude Code, opencode, or pi inside a Docker container on its own Git worktree, so the agent works on a separate branch without touching your checkout. [Documentation](https://ernesto27.github.io/ai-tools/)
- **[Software Factory](soft-factory/)** — Uses Agent Sandbox to run a full workflow on a task: implement it, review the changes (code and security), apply corrections, classify the risk, and explain the result. Tasks come from local files, Jira issues, or Trello cards. [Documentation](https://ernesto27.github.io/ai-tools/soft-factory/)
- **[Software Factory Desktop](desktop-app/)** — Desktop app for Software Factory and Agent Sandbox. Add repositories, configure workflows, start or continue runs, and follow each stage's progress and logs. [Documentation](https://ernesto27.github.io/ai-tools/desktop/)

## Video



https://github.com/user-attachments/assets/e472f74c-1891-445f-bb62-3516b6929a01



## Software Factory Desktop

Branch runs as a departure board: one row per run, with each pipeline stage (implementation, code review, security review, risk classification, review changes) shown as a tile.

![Branch runs](desktop-app/screenshots/branch-runs-dark.png)

![New run form](desktop-app/screenshots/new-run-dark.png)

![Run detail with stage results and logs](desktop-app/screenshots/run-detail-dark.png)
