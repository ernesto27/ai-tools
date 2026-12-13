---
name: Software Factory Desktop
description: Runs are departures; the desktop shell reads like a split-flap departure board on a steel concourse.
colors:
  flap-white: "#ecece8"
  flap-white-hover: "#ffffff"
  on-flap-white: "#121314"
  departure-amber: "#f5b400"
  lamp-ink: "#121314"
  alarm-red: "#d3392c"
  go-green: "#4fc27f"
  concourse-canvas: "#1d1f22"
  steel-shell: "#2a2d30"
  panel: "#17191b"
  field: "#17191b"
  ink: "#e4e5e3"
  ink-strong: "#f6f6f3"
  muted: "#a2a7ad"
  faint: "#93989e"
  line: "#303338"
  field-line: "#474b51"
  selected: "#363a40"
  hover: "#2a2d31"
  ok: "#63c58c"
  bad: "#f2594b"
  board: "#121212"
  board-head: "#0b0b0c"
  board-rule: "#000000"
  board-line: "#26282b"
  board-hover: "#1a1b1d"
  flap-face: "#0c0d0e"
  flap-edge: "#2f3337"
  flap-ink: "#f2f2ef"
  flap-dim: "#868b91"
  daylight-canvas: "#e9ecee"
  daylight-steel-shell: "#d9dde1"
  daylight-panel: "#e1e5e8"
  daylight-field: "#ffffff"
  daylight-accent: "#141517"
  daylight-accent-hover: "#2c2e31"
  daylight-on-accent: "#f2f2ef"
  daylight-ink: "#1d2024"
  daylight-ink-strong: "#0c0d0e"
  daylight-muted: "#4e545b"
  daylight-faint: "#5f656c"
  daylight-line: "#cfd4d8"
  daylight-field-line: "#858b92"
  daylight-selected: "#d3d8dc"
  daylight-hover: "#dfe3e6"
  daylight-amber-text: "#7a4f00"
  daylight-ok: "#1d7040"
  daylight-bad: "#b3261e"
  daylight-board: "#dce0e3"
  daylight-board-head: "#c9ced3"
  daylight-board-rule: "#2c3035"
  daylight-board-line: "#bfc5ca"
  daylight-board-hover: "#d2d7db"
typography:
  display:
    fontFamily: "Barlow Condensed, Barlow, system-ui, sans-serif"
    fontSize: "45px"
    fontWeight: 600
    lineHeight: 1.05
    letterSpacing: "-0.005em"
  board-time:
    fontFamily: "Barlow Condensed, Barlow, system-ui, sans-serif"
    fontSize: "27.5px"
    fontWeight: 600
    lineHeight: 1
  headline:
    fontFamily: "Barlow Condensed, Barlow, system-ui, sans-serif"
    fontSize: "22.5px"
    fontWeight: 700
    letterSpacing: "0.04em"
  body:
    fontFamily: "Barlow, system-ui, sans-serif"
    fontSize: "17.5px"
    fontWeight: 400
    lineHeight: 1.5
  body-small:
    fontFamily: "Barlow, system-ui, sans-serif"
    fontSize: "15.625px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Barlow Condensed, Barlow, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 600
    letterSpacing: "0.12em"
  flap:
    fontFamily: "Barlow Condensed, Barlow, system-ui, sans-serif"
    fontSize: "16.25px"
    fontWeight: 700
    lineHeight: 1
    letterSpacing: "0.06em"
  button:
    fontFamily: "Barlow Condensed, Barlow, system-ui, sans-serif"
    fontSize: "16.25px"
    fontWeight: 600
    letterSpacing: "0.08em"
  mono:
    fontFamily: "Geist Mono, ui-monospace, monospace"
    fontSize: "15px"
    fontWeight: 400
rounded:
  flap: "3px"
  board: "4px"
  control: "4px"
  field: "6px"
  lamp: "999px"
spacing:
  hairline: "2px"
  tile-gap: "6px"
  control-gap: "12px"
  cell-y: "14px"
  cell-x: "16px"
  section-gap: "36px"
  main-top: "40px"
  sidebar-width: "275px"
  content-max: "1180px"
components:
  button-primary:
    backgroundColor: "{colors.flap-white}"
    textColor: "{colors.on-flap-white}"
    typography: "{typography.button}"
    rounded: "{rounded.control}"
    padding: "0 18px"
    height: "40px"
  button-primary-hover:
    backgroundColor: "{colors.flap-white-hover}"
  button-outline:
    backgroundColor: "{colors.field}"
    textColor: "{colors.ink}"
    typography: "{typography.button}"
    rounded: "{rounded.control}"
    padding: "0 14px"
    height: "40px"
  input:
    backgroundColor: "{colors.field}"
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.field}"
    padding: "0 10px"
    height: "38px"
  nav-item:
    textColor: "{colors.muted}"
    typography: "{typography.body-small}"
    rounded: "{rounded.field}"
    padding: "0 8px"
    height: "32px"
  nav-item-current:
    backgroundColor: "{colors.selected}"
    textColor: "{colors.ink}"
  board:
    backgroundColor: "{colors.board}"
    rounded: "{rounded.board}"
  board-head:
    backgroundColor: "{colors.board-head}"
    textColor: "{colors.muted}"
    typography: "{typography.label}"
    padding: "9px 16px"
  flap-tile:
    backgroundColor: "{colors.flap-face}"
    textColor: "{colors.flap-ink}"
    typography: "{typography.flap}"
    rounded: "{rounded.flap}"
    padding: "0 6px"
    height: "35px"
    width: "37.5px"
  flap-tile-running:
    backgroundColor: "{colors.departure-amber}"
    textColor: "{colors.lamp-ink}"
  flap-tile-failed:
    backgroundColor: "{colors.alarm-red}"
  flap-status:
    backgroundColor: "{colors.flap-face}"
    textColor: "{colors.flap-ink}"
    typography: "{typography.flap}"
    rounded: "{rounded.flap}"
    width: "130px"
  status-lamp:
    backgroundColor: "{colors.field-line}"
    rounded: "{rounded.lamp}"
    size: "9px"
  status-lamp-running:
    backgroundColor: "{colors.departure-amber}"
---

# Design System: Software Factory Desktop

## Overview

**Creative North Star: "The Departure Board"**

Runs are departures. A branch's runs sit on a matte black split-flap board, ranked by start time, in fixed columns that never move; only the tiles change. Each pipeline stage is a split-flap tile carrying its two-letter code (IM, CR, SR, RK, RV), and the run's status sits in a wider tile of the same face. A single lamp at the left edge of each row says, from across the room, which run is moving now (amber), which failed (red), which finished (green), and which never ran (grey). The shell around the board is the station concourse: a steel-grey sidebar and a quiet steel ground, so the board is the darkest, most legible object on screen.

The board is an instrument, not a dashboard. Density is moderate and tabular; numbers are tabular figures; Barlow Condensed speaks in the board's fixed cells (times, stage codes, statuses, column heads, buttons, titles) while Barlow carries reading text and Geist Mono carries ids and worktree paths. Daylight (the light theme) is the same board under station lighting: the ground and panels go pale steel, but flap faces stay dark. The system deliberately refuses the category default of a neutral dark list with pastel status badges.

As built, the world lives fully in the app shell (sidebar, buttons, fields, tokens) and the Branch runs screen. New run, Run detail, Config, Schedules, Settings, Add repository and Dependency setup inherit the tokens, fonts and shared primitives but have not yet been redesigned into the world; their legacy rounded cards (10-12px), dashed empty states and markdown styling predate it and are not rules.

**Key Characteristics:**
- Matte flap-black board on a steel concourse, in both themes.
- Split-flap tiles with a hinge line across the face for stage and status.
- One amber lamp per moving run; red, green and grey lamps for the rest.
- Fixed board columns; state changes flip a tile once, never re-layout.
- Condensed uppercase for board cells and controls, plain Barlow for reading.
- Flat: depth comes from tone and hairline rules, not shadows.

## Colors

A near-monochrome steel-and-flap-black palette with three signal lamps: amber for movement, red for failure, green for success.

### Primary
- **Flap White** (#ecece8, hover #ffffff): the primary action fill in dark (New run) and the letter color family of the board. In daylight the primary inverts to **Board Black** (#141517, hover #2c2e31) with flap-white text (#f2f2ef), so the primary button always reads as a flap face against the ground.

### Secondary
- **Departure Amber** (#f5b400): owns "running / started / in progress": the running row's lamp, a running stage tile's full amber face, the RUNNING status word, and the amber ring of an interrupted or unfinished lamp and tile. It is also the instrument's attention color: focus outline, text caret and 35% selection highlight. Text on amber uses **Lamp Ink** (#121314). On daylight ground, amber text and focus use **Burnt Amber** (#7a4f00) for contrast; the lamp itself stays #f5b400.

### Tertiary
- **Alarm Red** (#d3392c): failed and cancelled. Failed stage tiles take a full red face with white letters; the FAILED status word is a light red (#ff7a6b) on the dark face; the failed row gets an 8% red wash. Reason text under a failed row uses **Signal Red** (#f2594b dark, #b3261e daylight).
- **Go Green** (#4fc27f): succeeded, by user decision. Succeeded tiles keep the dark face with green letters; the SUCCEEDED status tile adds a green-tinted edge; the lamp is solid green. General success text uses #63c58c (dark) / #1d7040 (daylight).

### Neutral
- **Concourse Canvas** (#1d1f22; daylight #e9ecee): the main ground behind the board.
- **Steel Shell** (#2a2d30; daylight #d9dde1): sidebar background.
- **Board Black** (#121212; daylight #dce0e3): the board body. **Board Head** (#0b0b0c; daylight #c9ced3) for the column-head strip, closed by a 2px **Board Rule** (#000000; daylight #2c3035). **Board Line** (#26282b; daylight #bfc5ca) for row and column hairlines; **Board Hover** (#1a1b1d; daylight #d2d7db).
- **Flap Face** (#0c0d0e) with **Flap Edge** (#2f3337) and **Flap Ink** (#f2f2ef): identical in both themes. **Flap Dim** (#868b91) greys the letters of stages that never ran.
- **Ink** (#e4e5e3 / daylight #1d2024) for body text; **Ink Strong** (#f6f6f3 / #0c0d0e) for titles and board times; **Muted** (#a2a7ad / #4e545b) for crumbs, legends, column heads and inactive nav; **Faint** (#93989e / #5f656c) for counts and skipped tiles.
- **Line** (#303338 / #cfd4d8) for shell dividers; **Field Line** (#474b51 / #858b92) for control strokes and the idle lamp; **Field** (#17191b / #ffffff) and **Panel** (#17191b / #e1e5e8) for inputs and panels; **Selected** (#363a40 / #d3d8dc) and **Hover** (#2a2d31 / #dfe3e6) for nav states.

### Named Rules
**The Amber Means Moving Rule.** Amber marks a run or stage in progress, plus the instrument's own attention marks (focus, caret, selection). It never decorates, never labels a category, never fills a button.

**The Dark Face Rule.** Flap faces, flap edges and flap ink are theme-independent. Daylight changes the ground and the board body, never the tiles.

**The Lamp, Not Stripe Rule.** Running and selected states are shown with fills, washes (8% of the lamp color into the board) and the round lamp. No colored side stripe on rows, cards or nav items.

## Typography

**Display Font:** Barlow Condensed 500/600/700 (fallback Barlow, system-ui), self-hosted woff2.
**Body Font:** Barlow 400/500/600 (fallback system-ui), self-hosted woff2.
**Label/Mono Font:** Geist Mono (fallback ui-monospace) for run ids, worktree paths and branch names in the tree.

**Character:** A condensed grotesk lettered like board cells paired with its own regular-width cut for reading, so the board and the prose are clearly one family with two jobs.

Every size is a base size multiplied by `--font-scale` (1.25); values below are the rendered sizes at that scale.

### Hierarchy
- **Display** (Condensed 600, 45px, line-height 1.05, -0.005em): the screen title, e.g. the branch name.
- **Board Time** (Condensed 600, 27.5px, line-height 1, tabular figures): the start time in each board row.
- **Headline** (Condensed 700, 22.5px, 0.04em): section heads such as the run count; the soft·factory wordmark uses the same size at 0.01em.
- **Body** (Barlow 400, 17.5px, line-height 1.5): default reading text and inputs. **Body Small** (15.6px) for sidebar navigation and legend definitions.
- **Label** (Condensed 600-700, 15px, 0.10-0.14em, uppercase): board column heads, the date under a board time, sidebar group headers with their count. Labels name a column or a group; they never sit above a title as an eyebrow.
- **Flap** (Condensed 700, 16.25px, 0.06em uppercase; 0.14em on the wide status tile): stage codes and status words.
- **Button** (Condensed 600, 0.08em uppercase): all filled and outlined buttons.
- **Mono** (Geist Mono, 15-16.25px): ids and paths, never prose.

### Named Rules
**The Board Voice Rule.** Condensed uppercase is reserved for what would be painted or flapped on a board: fixed cells, codes, statuses, column heads and buttons. Sentences, descriptions and error reasons are Barlow in sentence case.

**The Tabular Board Rule.** The board sets `font-variant-numeric: tabular-nums` so times and counts never shift width.

## Layout

A two-pane desktop shell: a fixed steel sidebar (275px at scale 1.25) and a main column padded `clamp(24px, 4vw, 64px)` inline and 40px on top, content capped at 1180px. Screen header: crumb, display title, mono worktree path with copy on the left; actions on the right aligned to the title baseline (Refresh and Continue outlined, New run primary), 12px apart; 36px to the next section.

The board is a CSS grid of fixed columns: 40px lamp, 165px start (time over date), a flexible stages column, 185px status (widths at scale 1.25). Each cell pads 14px by 16px and carries its own hairline rule from the stages column onward. Stage tiles sit 6px apart. A failure reason runs under its row, indented to the start column (56px). Columns are fixed: the board never re-sorts or re-flows when a state changes.

Below 760px the shell stacks (sidebar on top, capped at 36dvh), the column-head strip hides, and the stages move to a second grid row under the time.

## Elevation & Depth

Flat. There are no drop shadows anywhere in the world. Depth is tonal: the board (darkest) sits on the canvas, the steel sidebar sits beside it, and the head strip is darker than the board body, closed by a 2px black rule. The only lighting effect is the flap hinge: a vertical gradient on each tile, 7% white above a 1px black seam at mid-height and 12% black below, which reads as the fold line of a physical flap. An idle-but-unfinished lamp uses an inset 2px amber ring, not a glow.

### Named Rules
**The Flat Board Rule.** Surfaces never lift. State shows as a fill, a wash or a lamp, never as elevation.

## Shapes

Nearly square. Flap tiles round 3px, the board and buttons 4px, fields and nav items 6px. Lamps are perfect circles (9px). Rules are 1px hairlines with one 2px rule under the board head. Skipped stages draw a dashed tile edge on a transparent face, the only dashed form in the world.

## Components

### Buttons
Flat, lettered like board signage.
- **Shape:** squared (4px).
- **Primary:** flap-white fill with near-black text in dark; board-black fill with flap-white text in daylight; Condensed 600 uppercase at 0.08em; 40px tall, 18px inline padding at the large size (36px / 14px at the default size).
- **Outline:** field background, field-line 1px stroke, ink text, same type; 40px tall, 14px padding. Hover moves the stroke to Muted.
- **Hover / Focus:** primary brightens to pure white (dark) or lifts to #2c2e31 (daylight); focus is a 2px amber outline offset 2px. Disabled drops to 40% opacity.
- **Text and link buttons:** plain Barlow text, underlined on hover or always, for row-level and inline actions.

### Inputs / Fields
- **Style:** field background, 1px field-line stroke, 6px radius, 38px tall, Barlow 17.5px (mono variant for paths).
- **Focus:** stroke switches to the accent and a 2px amber outline appears, offset 2px.
- **Placeholder:** Faint.

### Navigation
- **Sidebar:** steel shell, 1px line on its right edge, the soft·factory mark (36px icon plus Condensed 700 wordmark) at the top, Add repository, a Condensed uppercase "Repositories" group head with its count, a search field, then the repository tree (Barlow 15.6px; branches in Geist Mono) indented with 1px line guides. Settings and the version sit at the foot behind a line. The theme switch lives in Settings, not the sidebar.
- **Items:** Muted text, 6px radius; hover fills Hover and darkens to Ink; the current page fills Selected with medium weight. No stripes or accent bars.

### Departure Board (signature)
The Branch runs table.
- **Body:** board black, 1px board-line border, 4px radius, tabular figures.
- **Head strip:** board-head fill, Condensed 600 uppercase 0.12em in Muted, 9px vertical padding, 2px board-rule underneath. Columns: lamp, Start, Stages, Status. There are no task, agent/model, risk or duration columns because the backend does not provide them for Branch runs, and no "Updated" timestamp.
- **Rows:** whole-row button opens the run; hover and focus-within fill Board Hover; running and started rows take an 8% amber wash, failed rows an 8% red wash; 1px board-line between rows.
- **Lamp:** 9px circle; Field Line when idle, amber running, red failed, green succeeded, amber 2px ring for interrupted or unfinished.

### Split-Flap Tile (signature)
- **Stage tile:** 37.5 x 35px minimum, flap face, flap-edge stroke, 3px radius, hinge gradient, Condensed 700 uppercase. Pending letters are Flap Dim; succeeded letters green; running and started take a full amber face with Lamp Ink; failed a full red face with white; interrupted and unfinished an amber edge with amber letters; skipped a dashed edge on a transparent face with Faint letters. Each tile carries an accessible label naming the stage and its state.
- **Status tile:** the same face, 130px minimum width, 0.14em tracking; carries only the word, so running stays on the dark face in amber, failed in light red, succeeded in green with a green-tinted edge.
- **Motion:** when a tile's state changes, its upper half folds down once (`rotateX(0 → -90deg)`, 180ms, `steps(3, end)`), a deliberately stepped mechanical flip. Tiles present when a load (first visit, branch change, Refresh) completes never flip. Under reduced motion the change is instant.

## Do's and Don'ts

### Do:
- **Do** keep flap faces (#0c0d0e), edges (#2f3337) and ink (#f2f2ef) identical in both themes; change only the ground and board body for daylight.
- **Do** mark a moving run with the amber lamp, an amber tile face and an 8% amber row wash; mark failure with red, success with green (#4fc27f).
- **Do** keep board columns fixed and let state changes show only as a single 180ms stepped flip on the tile that changed.
- **Do** use Barlow Condensed uppercase for board cells, codes, statuses, column heads and buttons, and Barlow sentence case for everything a person reads as prose.
- **Do** put ids, paths and branch names in Geist Mono.
- **Do** honor reduced motion by swapping tile states instantly.
- **Do** keep design work to markup and CSS; a change that needs new data or logic (for example a column the backend does not provide) waits for the user's approval.

### Don't:
- **Don't** use colored side stripes to mark running, selected or current items; use fills, washes and lamps.
- **Don't** use amber for decoration, categories or buttons; amber means in progress, plus focus, caret and selection.
- **Don't** add drop shadows or elevation; the board is flat.
- **Don't** render statuses as pastel rounded badges; statuses are flap tiles.
- **Don't** flip tiles on load, refresh or navigation; only a real state change flips.
- **Don't** add an "Updated hh:mm:ss" timestamp or a sidebar theme switch; both were declined.
- **Don't** put a condensed uppercase label above a title as an eyebrow.
