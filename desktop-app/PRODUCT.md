# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

Tauri 2 desktop app (Linux x64 AppImage, macOS Apple Silicon DMG) rendering a React 19 + Tailwind UI. The design language is web, not native OS chrome. Default window 1280×860, minimum width 960.

## Users

Solo developers and engineering teams are equally first-class.

- **Solo developers** delegate tasks on their own repositories to sandboxed AI coding agents and review the results.
- **Team members and leads** run agent workflows on shared repositories, often from Jira or Trello tickets, and hand the output to code review and pull requests.

Both are technical users comfortable with Git, branches, worktrees, and AI agents; the desktop app exists so they do not have to drive the `software-factory` and `agent-sandbox` CLIs by hand.

## Product Purpose

Software Factory Desktop is the desktop interface for Software Factory and Agent Sandbox. Users register repositories, configure workflows and profiles, launch runs (Run / Continue / Resume), and follow progress and logs until a reviewed result and pull request are ready.

Success: a user can go from a task to a reviewed, risk-assessed, explained change without touching the terminal, and trust what the run did.

## Positioning

Three things together, which neighboring agent tools (Cursor, Claude Code, Codex app) do not combine:

1. **Full pipeline, not a single agent run.** Implement → code/security review → corrections → risk classification → change walkthrough, with stages that can be individually disabled or customized.
2. **Agent-agnostic.** Codex, Claude Code, opencode, or pi, with per-stage agent, model, and effort overrides.
3. **Sandboxed isolation.** Every run executes in Docker with its own Git worktree; the user's checkout is never touched.

## Operating Context

- Usage is a mix: users glance in periodically during a run (stage progress, logs) and do deep review at the end (changes, audit report, risk, walkthrough, PR). Desktop notifications signal state changes.
- Task sources: local files, Jira issues, Trello cards (Software Factory ≥ 0.0.40, credentials saved in Settings). Supporting documents from local files or Google Drive.
- Workflow configuration lives in each repository's `software-factory.json`; the app reads and writes it plus a native registry of repositories and run logs.
- Scheduled runs are part of the workflow (Schedules screen).
- Requires `software-factory` and `agent-sandbox` installed separately on the desktop process's `PATH`; the Dependency Setup screen covers missing CLIs.

## Capabilities and Constraints

- Screens: Add Repo, Branch Runs, New Run (Run / Continue / Resume), Run Detail, Config, Schedules, Settings, Dependency Setup; sidebar of repositories and branches; first-run walkthrough; desktop update banner.
- Factory profiles, model and skill autocomplete, worktree paths, run changes view, audit report links, stage timing and summaries, debug output.
- Light and dark themes (theme toggle).
- Interface languages: English (default) and Español (Argentina), switchable in Settings, offline. CLI output, logs, and agent-generated content keep their original language, so UI must tolerate mixed-language content.
- Browser previews (`npm run dev`) cannot exercise native Tauri commands; real workflows need the desktop build.
- Terminology to keep: Software Factory, Agent Sandbox, run, stage, worktree, profile, Run / Continue / Resume.

## Brand Commitments

- Product name: **Software Factory** (window title; the packaged app bundle is still named "Soft Factory"); CLI is `software-factory`.
- Existing mark: `site-docs/guide/public/mark.svg`.
- Voice in docs and UI: plain, technical, precise; no marketing language.

## Evidence on Hand

- User guide and real app screenshots: `site-docs/guide/` (`screenshots.md`, `public/screenshots/`).
- Product docs: `README.md`, `../README.md`, `../soft-factory/README.md`.
- No testimonials, customer names, usage metrics, or pricing exist; do not fabricate them.

## Product Principles

1. **Trust through visibility.** Always show which stage is running, what each stage decided, and what changed; never hide failures or CLI errors.
2. **Glanceable, then deep.** Status must read at a glance mid-run; full detail (logs, diffs, risk, walkthrough) is one step away for the final review.
3. **The CLI is the source of truth.** The desktop app surfaces Software Factory and Agent Sandbox behavior faithfully rather than reinventing it.
4. **Agent-neutral.** No agent or model is privileged in the UI.
5. **Safe by default.** Isolation and destructive actions (deletes, overwrites) are explicit and confirmed.
