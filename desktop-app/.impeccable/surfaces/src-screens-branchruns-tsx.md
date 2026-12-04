---
version: 1
slug: "src-screens-branchruns-tsx"
primary_target: "src/screens/BranchRuns.tsx"
related_targets: ["src/components/Sidebar.tsx","src/index.css"]
---

# Surface brief: App shell + Branch runs

Scope: the app shell (sidebar, theme, shared tokens) and the Branch runs screen. First surface of a replacement visual world; other screens follow in later rounds.
Mode: Operate.
Audience and job: solo developers and team members check run state at a glance mid-run, then open a run for deep review. Each branch lists its runs; each run shows status, five stage states, agent/model, risk, duration, start time.
Constraints: keep the soft·factory mark; keep light and dark themes; standard controls; must not feel like generic SaaS. Text comes from i18n (English + es-AR); CLI content keeps its language.

## Direction contract

THESIS: Runs are departures. The branch screen is a departure board: rows ranked by time, fixed columns that never move, stage cells that flip as a run advances. It refuses the category default of a neutral dark list with pastel badges.

OWN-WORLD: Matte flap black board (#121212 family) on a steel-grey shell; flap-white type; amber owns "running/in progress", red owns failed and cancelled, grey dims what never ran. One condensed grotesk (Barlow Condensed) in fixed cells for times, stage codes, statuses and headings; Barlow for reading text; a mono for ids and paths. Light theme is the same board under daylight: pale steel ground and panels, the flap tiles keep their dark faces.

STORY: The visitor sees which run is moving now (amber lamp), which failed and why (reason line under the row), and how far each got (five flap tiles), then opens a run or starts a new one.

FIRST VIEWPORT: Steel sidebar left with brand mark, Add repository, repository tree, Settings and theme switch at the foot. Main: breadcrumb, branch name as a large condensed title, worktree path with copy, actions top-right (Refresh, Continue, New run primary). Below, the RUNS board: header line with stage-code legend and "Updated hh:mm:ss", then a table of fixed columns (time+date, run id, task, stages, agent·model, risk, duration, status). The running row carries an amber lamp at its left edge.

FORM: Challenger "Departure Board" (signals-instruments-split-flap-concourse), chosen over the assigned direction; seed:c4a1155b0b9c6720. Signature move: each stage is a split-flap tile with its two-letter code (IM CR SR RK RV) and a split line across the face; status cells use the same flap face. Motion: a tile flips once (two-frame step) when its state changes; reduced motion swaps instantly.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
