---
name: review-changes
description: Teach how the current branch changes work through a behavior-first walkthrough with focused code excerpts, line references, plain text diagrams, test summaries, and findings.
---

# Review changes

Produce a read-only, complete review of the current branch's changes. Explain what each change does, why it appears to be needed, how it fits the execution or data flow, and whether it introduces a concrete problem. Draw diagrams that help the reader follow the changed behavior.

## Establish the scope

- Honor an explicit base branch, commit, range, or file selection first. Otherwise identify the repository's default branch from local refs (for example `origin/HEAD`, then `main` or `master`) and use the merge base with `HEAD`. If the current branch *is* the default branch, use its upstream tracking ref when it exists. If no reliable base exists, report the ambiguity instead of silently reviewing only the last commit; ask for a base when interactive, or record the limitation and continue when running unattended.
- Check `git status --short`, `git branch -vv`, `git log --oneline <base>..HEAD`, `git diff --find-renames <base>...HEAD`, `git diff --cached`, `git diff`, and untracked paths. Do not fetch or change repository state merely to discover scope.
- When the caller supplies host Git evidence because the sandbox lacks Git metadata, use that evidence for status, base, and tracked patches instead of running Git commands. Inspect listed untracked files in the worktree to show their added lines.
- Build a file inventory from the union of committed, staged, unstaged, and untracked changes. Inspect untracked text files directly; `git diff` does not show them. Note deletions, renames, mode changes, generated files, and binaries even when no textual hunk exists.
- Explain the effective end state of the branch plus worktree, while keeping committed and uncommitted layers distinguishable. Avoid counting the same edit twice. Mention an intermediate committed change only if it matters to understanding a later reversal or risk.

## Analyze every change

- Read every changed hunk and enough surrounding code to understand its function. For changed functions, interfaces, configuration, or schemas, trace relevant callers and callees and check affected contracts. Use commit messages, task documents, and tests as evidence of intent; distinguish an inferred reason from a documented one.
- Cover every changed file and every substantive hunk. Explain adjacent lines together when they form one logical change, but do not use a broad summary to hide other edits. Identify cosmetic or generated changes briefly and explicitly.
- Select short, exact excerpts that help the reader follow the behavior. Use a language-tagged code block for a signature, data structure, or key branch. Use a fenced `diff` block when an exact before-and-after comparison helps, preserving the `+` and `-` markers and hunk location. Give each excerpt a file and line reference. For binaries or other nontext assets, describe the change from inspectable evidence.
- For each logical change, provide the path and exact current line number(s), what changed, why, how it works, and its effect on callers, data, errors, or users. For deleted code, cite the old path and line number or the diff hunk when no current line exists. Do not invent intent or behavior when the code does not establish it.
- Check correctness, edge cases, error handling, security, performance, tests, and project conventions where the edited code makes them relevant. State actionable findings with severity, location, trigger, impact, and a specific fix. Keep findings separate from neutral explanation. Report no findings when none are supported by evidence.
- Run focused read-only verification when it materially tests a concern. Report the command and result. Do not edit code as part of this review unless the user separately asks for fixes.

## Present the walkthrough

1. **The big picture.** Start with what changed for a user or caller. Use a compact plain text diagram to show the main parts, what each does, and which files implement it. Include a brief scope note with the base, head, and worktree layers after the overview. State any unavailable Git details.
2. **Ideas you'll need first.** When the changes rely on unfamiliar syntax or concepts, use a small table with the exact term or expression and its plain meaning in this code. Teach only the concepts used later. Omit this section when the walkthrough needs no prerequisites.
3. **Walk through the main parts.** Group related changes by responsibility or by the order they run in. Name the relevant files in each heading or introduction. Within each part, introduce the purpose, show a short snippet with a file and line reference, and explain how to read it. Walk through actions, decisions, side effects, and error paths in order. Use a concrete before-and-after example when it clarifies a behavior change. Include every in-scope changed file and substantive hunk across these parts, and note the Git change layer where it affects the explanation.
4. **End to end.** Trace one representative action from its entry point through the relevant functions or components to its observable result. Label decisions and meaningful alternate paths. When the opening diagram already shows the complete flow, use that diagram for the trace.
5. **The tests, in one line each.** Group related cases by file and state what behavior they verify. State separately which checks you ran and their results.
6. **Things to watch.** Explain verified edge cases and findings in plain language. For each actionable finding, include its severity, location, trigger, impact, and a specific fix. State any unresolved uncertainty and identify any portion of the evidence you could not cover.

Use fenced `text` blocks for diagrams, with arrows and labels grounded in inspected code. Keep diagrams narrow enough to read in a terminal.

Choose the diagram for the task:

- **Flowchart:** decisions, branches, and workflows; show the entry point through success and error paths.
- **Sequence diagram:** calls or messages between components; show participants and the order of interactions.
- **Architecture diagram:** services, modules, and data flow; show boundaries and the direction data moves.
- **State diagram:** lifecycle or status changes; show states and the events that trigger transitions.
- **Dependency graph:** package, module, or task dependencies; show which items depend on which others.

Use clickable `path:line` links when the interface supports them. Keep the detail proportional to each change while preserving complete coverage.
