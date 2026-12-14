# Phase 4 iterations

Loop, per iteration: pick the single highest-value gap against the grid
(`UX_PROPOSALS.md` §1.7), write it here **first**, implement it as one small
change, verify (unit tests, goldens at 80×24 and 200×50 plus resize, lint,
a VHS tape on a real stack from `internal/e2e/fixtures`), score, and keep the
change only if the total improves and no criterion drops.

Scores are produced by `TUI_SCORE=1 go test ./internal/tui -run TestScore -v`
(see I0) and by the VHS tapes; criteria that need humans (2 hallway test) are
proxied and marked as such.

## Phase 3 baseline (slice: discovery, service list, logs, restart)

Implemented: project discovery via the adapter (`-f`, `-p`, `.env`,
label-only fallback), live service list from the events stream, merged log
panel with per-service filter, `r` restart with the CLI equivalent, engine-down
screen, compact/normal/wide layouts, too-small screen, ASCII/NO_COLOR
degradation, non-TTY refusal. Journeys J3 (6 keys) and J4 (2 keys) worked; J1,
J2, J5, J6 did not exist, so criterion 3 stood at 0 (two or more journeys
missing) and criteria 2, 4 and 6 were capped by the missing journeys and the
missing dialog. The scoring harness did not exist yet: **I0 was written after
I1–I4**, so no numeric before/after exists for those four; each was justified
by the one criterion that gates the others (3), and none was reverted.

## Method

* `TUI_SCORE=1 go test ./internal/tui -run TestScore -v` computes the grid
  (`score_test.go`). Each criterion says what it measures; criteria 2 (hallway
  test), 4 and 7 are proxies of human review and are labelled as such.
* Real-engine evidence: `docs/tui/tapes/first_frame.py` (criterion 1) and the
  VHS tapes `phase3.tape`, `journeys.tape` (assertions in `*.expect`, run with
  `docs/tui/tapes/vhs.sh`).
* Every iteration is verified with unit tests, goldens at 80×24 and 200×50
  (plus resize), `golangci-lint`, `go test -race`, and a VHS tape or a
  pseudo-terminal session against the sentences fixture.

## Log

Format: gap → change → verification → grid effect → decision.

### H0 — human feedback: start anywhere, browse, discoverability (priority)

*Gap* (verbatim from the human): outside a Compose directory `docker compose
tui` failed with "no configuration file provided"; it should show the list of
existing projects, allow opening a Compose file through a directory browser,
and show the available keys.
*Change*: with no project resolvable (no `-f`/`-p`/`COMPOSE_*`, no file in the
directory) the TUI starts on a **Projects** screen listing the engine's
projects (SDK `List`), the working directory's Compose file first when there is
one, and an "Open a Compose file…" entry leading to a small custom directory
browser (first home-made, replaced by `bubbles/filepicker` in H2). `P` returns to the
list from any dashboard; `esc` goes back. A broken Compose file in the
directory is reported as a notice on that screen instead of an error. A
project resolved from the directory (or `-f`/`-p`) still opens straight on
its dashboard, so the journeys keep their keystroke counts; **this is a
judgement call**: "always show the list" would add one `⏎` to every session
that starts in a project directory. Discoverability: every screen has a
contextual footer built from the key bindings and as many hints as fit the
width (priority ordered), and `?` opens a help generated from the same
bindings (`help.go`), with a sentence per key.
*Verification*: `projects_test.go` (list, open, failure, browse, switch with
stale-stream isolation, help, "every screen shows its keys"), goldens
(`TestGoldenProjects`, `Browser`, `Help`, `NoticeOnTheProjectList`),
pseudo-terminal run from an empty directory on a real engine.
*Effect*: criteria 2 and 8 (and the human's "no project" scenario). Kept.

### H1 — human feedback: visual quality (priority)

*Gap* (verbatim from the human, about the other prototypes, which applies to
Deck as well): "Bon est-ce qu'on ne pourrait pas améliorer les 2 autres TUI
pour avoir un graphique du même genre [as the Cockpit prototype] car là la
version navigator par exemple c'est bof bof". The Deck of the previous slices
was flat: bold/faint/reverse only, a 70-column services box that was mostly
empty, a logs panel with ~35 blank rows and an Activity panel with 6 blank
rows at 200×50 (about 90 % of the screen blank), a plain-text header and a
footer of tiny hints in one corner.
*Change*, keeping Deck's own layout (services left, Logs/Health right,
Activity below) and not turning it into Cockpit:

* **Theme** (`theme/`): the Cockpit palette as semantic tokens for dark and
  light (`Palette`), roles (what text means) and surfaces (what it sits on:
  plain, selected row, raised modal, keycap, danger/caution/good banner,
  accent fill). A `Pen` per surface paints flat segments (every segment and
  every padding space of a filled area goes through the area's pen, so no hole
  is left by an inner reset). `Dimmed()` blends the tokens toward the
  background for what is behind a modal. Without colour (`NO_COLOR`) the same
  cues are attributes and glyphs: reverse for the selection and the keycaps,
  faint for muted text, heavy borders for the focused panel, `[Logs]`
  brackets for the active tab. ASCII mode keeps ASCII-only chrome (`#`/`-`
  progress bar, `=` focused border).
* **Primitives** (`widgets.go`): `panel` (rounded border, title and right
  title embedded in the top edge, optional footer; exactly w×h for any
  title), keycap footer (`hints`: whole hints only, priority ordered), pills,
  coloured log rows (service hue, level token, HTTP status codes), progress
  bar with a gradient.
* **Dashboard**: header with a `Compose Deck` pill, project, coloured state
  counts and right-aligned pills (READ-ONLY, watch, label-only, context, engine
  + clock; the lowest priority goes first when the width is short); a tinted
  problem banner with the actions (`! issue`, `r restart`); the services panel
  is sized to its rows and under it come a card of the selected service
  (state, ports, depends_on, containers, recent errors, recent logs) and a
  project card (state map, progress bar `n/m ready`, files, volumes, engine,
  legend); the Activity panel is as tall as its entries, with a progress bar
  for a running operation; logs take the rest. At 80×24 the left column is the
  services panel plus a small card, with no ellipsis (the density check).
* **Other screens in the same system**: Health tab (status pill, sections with
  muted meta, coloured probes), `?` help (raised panel, keycaps), down dialog
  (raised, red border and `DESTROYS DATA` pill when destructive, the command on
  a keycap-coloured line, volume names listed with `+N more` rather than cut),
  projects (list sized to its rows + a card of the selected project), browser,
  engine-down. The screen behind a modal is dimmed. Short screens are centred
  when the terminal is large.
* Keys and journeys are untouched (`Update` was not changed).

*Verification*: all goldens regenerated and read (the colourless text is the
same information in a better layout); `colour_test.go` asserts the colours per
token in dark and light (selected row on FocusBg, banner on ErrBg, keycaps on
KeyBg, `ERROR` bold red, a 200 green, dimming behind a dialog), `NO_COLOR`
emitting no colour with reverse/heavy/faint cues, and that every screen at
many sizes (wide runes, combining marks, control characters, ASCII, dark and
light, modals) is exactly the terminal's size and ASCII-only in ASCII mode;
`theme_test.go` (tokens, dimming, NO_COLOR, ASCII chrome, no colour built
outside `theme`). Colour screenshots: `docs/tui/tapes/shots.sh` renders every
screen, dark and light, 80×24 / 120×30 / 200×50 through VHS; `visual.tape`
records the real stack. `phase3` and `journeys` still pass.
*Effect*: criterion 7 (visual consistency) stays at 5 and now covers every
screen with one set of tokens; the other criteria are unchanged (38/40; key to
frame p95 still 2.5 ms). **Decision**: kept; a `w` wrap toggle for the logs
(criterion 4 → 5) remains in the backlog.

### H2 — human feedback: the browser must reach any directory, with a Bubbles component

*Gap* (human): "the browser only navigates the child tree of the current
directory, but a Compose project can be anywhere on the disk; look at the Bubble
Tea ecosystem components", then, after a check: "the browser did work, but an
existing component seems a better option here".
*Audit of the home-made browser*: `backspace` walked up to `/`, but nothing said
so, `~` meant the start directory, nothing went above `/` (the drives of
Windows) and there was no typed path nor a jump to a project's directory.
*Decision*: the browser is now **`charm.land/bubbles/v2/filepicker`** (go-humanize
comes with it: the only new module, approved by the human). The picker is
themed from the same tokens (`theme.Styles.Picker`: accent directories, selected
row on the focus surface, muted non-YAML files; bold/reverse/faint without colour)
and sits in a Deck panel. Around it Deck keeps what a Compose project needs:
`o` opens the Compose file of the directory on screen (`Hub.Discover`), `/` is a
prompt to type any path (`~`, absolute or relative; a path to a file opens it;
letters are text there, `q` does not quit, `esc` closes the prompt, `ctrl+c`
quits), `~` is home, `tab` shows the **places** (start directory, home, the
roots/drives, the directory of each engine project; going up from a root shows
them too), `.` toggles hidden files, and a muted line under the list shows the
highlighted path with `Compose file` when it is one. `Hub` gained `Home()` and
`Roots()`.
*What the component does not do, and how it is handled*:

* It reads the disk with `os` (no fake). The tests build real directories; the
  hub stays the seam for typed paths, `Discover`, roots and the pre-check below.
* A directory it cannot read is silently ignored (it would show the previous
  listing under the new name). Before the picker enters a directory the hub
  reads it; on failure the error is shown and a fresh picker is put back on the
  previous directory (`browseFailedMsg`).
* Its cursor index is not clamped when a shorter listing replaces a longer one
  while keys are typed ahead: `enter` then indexed past the end (a panic,
  reproduced by `TestTypedAheadKeysDoNotBreakThePicker`). Open keys are ignored
  while nothing valid is under the cursor.
* Every jump (home, typed path, a place) builds a new picker: the component keeps
  a stack of cursor positions per directory that is wrong after a jump.
* It cannot filter by name: every file is listed, only `.yaml`/`.yml` can be
  selected (any name works for `-f`; others are greyed and refused with a
  message). Lost from the home-made one: listing *only* Compose files, sizes and
  permissions are hidden, the `..` row, a listing read twice per move (the hub pre-check), the cursor on the directory left when
  going up, and the cursor on a typed file path (it is opened instead if it is a YAML file).
* It does file I/O in `View` (one `Info()` per visible row, at most 30, plus a
  symlink resolution) and in `Update` (a stat when a directory is opened): the one
  exception to "pure Update/View". A hung network file system can stall a frame.
* Its output is not safe: names are sanitised before display (`onlySGR` keeps its
  colour sequences and drops every other control character; a name holding a
  newline still shows as two rows, cosmetic only).
* It cannot grow back or keep the cursor in view after a resize: the picker is
  rebuilt (cursor back on top) on every resize of the browser.
* Two quick moves read two directories concurrently under one picker id; the
  pre-check and the sequence of `browseFailedMsg` cover the failures, the order of
  two successful reads is the component's.
* In ASCII mode its symlink arrow `→` is not ASCII (symlinks only).
* `esc` is taken away from its `Back` key (it leaves the browser).

*Also fixed (review of the visual redesign)*: the volumes of the down dialog were
listed in 6 cells too many, which cut the "+N more" of the destructive
confirmation; a first name wider than the dialog is cut with an ellipsis and still
followed by the count (`TestTheDownDialogNeverHidesHowManyVolumesAreCut`).
*Verification*: `browser_test.go` (walk from the start directory up to `/`, then
places, a project, home, a typed path, open; typed paths; `o`; hidden files and a
refused file; an unreadable directory; typed-ahead keys; frames of the right size),
goldens of the places and of the prompt, `TestNoColorEmitsNoColourOnAnyScreen`.
*Effect*: criteria 2 and 8 unchanged (38/40). Kept. Not done: tab-completion of the
typed path.

### I1 — J1: `U` up (criteria 3, 2)

`U` runs `Up` with the defaults of `up -d` (G8: full model with the
environment resolved, diverged services recreated, builds included, detached).
Per-service progress from the operation's events lands on the rows
(`◔ Creating → Starting → ✔ healthy`). Tests: `TestJourneys/J1`,
`TestOpProgressShowsOnRowsAndClearsAtTheEnd`, golden `UpInProgress`; VHS
`journeys.tape`. Kept.

### I2 — J6: `D` down with a confirmation dialog (criteria 6, 3)

Dialog with the exact command, `--volumes`/`--rmi`/`--remove-orphans` as
opt-in toggles (`v`, `i`, `o`), red border and a 1 s armed delay when data
would be destroyed, the volumes at stake named. Tests:
`TestDownDialogIsOptInAndArmed`, `TestStaleArmTimerIsIgnored`, goldens. Kept.

### I3 — J2: `!` next problem and the Health tab (criteria 3, 4)

`!` jumps to the next service in trouble and opens **Health**: probe command and
timing, the last probes with exit codes and (wrapped, not cut) output,
`depends_on` states, restarts/OOM, and the service's recent error lines (G2:
engine `ContainerInspect` through the adapter). Re-inspected on a health event.
Tests: `TestJourneys/J2`, `TestNextProblemJumpsAndWraps`,
`TestHealthTabReinspectsOnHealthEvent`, goldens. Kept.

### I4 — J5: `W` watch (criterion 3)

Detached `Up` then `Watch` in a context of its own (G9); the watcher's free
text is parsed into events (G3, pinned by `TestParseWatch`), shown in the
activity line and as `syncing`/`rebuilding` on the rows. `W` again cancels the
context only. Tests: `TestJourneys/J5`, `TestWatchToggle`. Kept.

### I5 — resilience (criterion 8)

A probe every 5 s (3 s timeout, one in flight): a failure freezes the screen in
a stale state (rows greyed, `✗ engine lost`), disables every action with the
reason, and recovery re-subscribes events and logs from where they stopped
(G10, G13). Tests: `TestEngineLostMidSession`, golden `EngineLost`.
Real-daemon stop/start is not testable in this sandbox: covered with the fake.
Kept.

### I9 — `--read-only` (criterion 6)

Hides and disables `U r D W`, shows `READ-ONLY`. Test:
`TestReadOnlyHidesAndDisablesActions`. Kept.

### I0 — scoring harness (measurement)

`score_test.go`, written after I1–I5 (see above).

### Fix — status line drowned by events

Found on the real stack: the exit events (143) of an operation's own stop
replaced `down … done` in the status line. Exits during an operation are no
longer news and a finished operation holds the status line for 8 s.
(`TestStatusLineKeepsTheFinishedOperation`.)

### Review fixes — session boundary

An independent review of the phase found real defects, fixed with tests:
the first project's streams were never stopped on `P` (every session now owns
a child supervisor, the first included); the late `ping/ps/inspect` answers
of a previous session could corrupt the new one (they now carry a session id,
and `engineLost`/`pingBusy` are reset); a late `projectOpened` after `esc`
moved the screen (sequence number); switching while an operation runs is
refused instead of cancelling it half way; the Health cache is invalidated on
`die`/`oom`/`start`; the multi-line Compose error notice is sanitised and
wrapped; `?` is not swallowed on the engine-down screen. Second review: the
`down` dialog now always opens disarmed for 1 s (a typed-ahead `Dy` reached a
real `down` on a real engine), a second `down` cannot queue behind a running
one, and the "operation running" guard also covers opening from the browser.

## Final grid


| # | Criterion | Score | Evidence |
|---|-----------|-------|----------|
| 1 | time to first useful screen | 5 | skeleton lists 8/8 services at once, states replace it in one update (wall time on a real engine: first_frame.py) |
| 2 | discoverability (proxy) | 5 | 13/13 journey keys are hinted on screen when needed; missing: [] |
| 3 | keystrokes | 4 | Σ=13 keys over 6 journeys, worst journey 6, 0 over budget or missing |
| 4 | density | 4 | 8/9 checks: journey done-frames at 80x24 without truncated state; 200x50 adds columns and Activity |
| 5 | responsiveness at scale | 5 | key-to-frame p95 2.58ms (n=200), heap growth 0.0% between 100k and 200k lines, log lines held 60000 (cap 60000) |
| 6 | destructive-action safety | 5 | 15/15 checks: no one-key data loss, dialog with exact command, opt-in volumes/images, armed delay, --read-only, disabled while the engine is lost. R/x/ctrl+k verbs do not exist yet |
| 7 | visual consistency | 5 | 11/11 checks: no key bound twice per context, same key same verb, glyph+text, ASCII frames, tokens only from theme |
| 8 | resilience | 5 | 4/4 scenarios: engine lost+back, crash loop, project removed, resize below 80x24 and back (a real daemon stop is not testable here: fake client) |
| | **Total** | **38 / 40** | |

Real engine, sentences fixture (3 services, local Docker 29.9.2): every service
listed after ≈50 ms and states after ≈65 ms (`first_frame.py`, three runs).

Criteria stand at 4 where the harness is honest about a limit:

* **3 (4/5)**: Σ = 13 keys, worst journey J3 at 6 keys. A 5 needs every
  journey ≤ 3 keys; selecting three services costs `space` + a move each.
* **4 (4/5)**: at 80×24 the log text of J3 is cut at the panel width (no wrap
  toggle for logs yet).

## Not done (backlog)

| Iteration | What | Criteria |
|-----------|------|----------|
| I6 | 16-colour goldens (dark/light colours are asserted in `colour_test.go`; goldens stay colourless) | 7 |
| I8 | "Compose file removed under the TUI" banner (only `U`/`W` report the failed load) | 8 |
| I11 | Containers [2] / Resources [3] panels, CPU/MEM columns (G1, G11), `Stats`, `Config` tabs | 4 |
| I12 | More verbs: stop/start, recreate, rebuild, open port, shell (`tea.Exec`) | — |
| — | `w` wrap toggle for logs, `/` filter and grep, mouse | 4, 5 |

### Known limits left by the reviews (not blocking)

* `q` during a running operation cancels it (no warning); `U`/`r`/`W` are not
  mutually exclusive with a running `down` (only same-verb duplicates are).
* `targetOptions` does not carry `--project-directory` and `--insecure-registry`
  to projects opened from the list or the browser.
* Probe timeout (3 s) also bounds the first connection probe: a very slow
  remote context reads as unreachable.
* C1 control characters (U+0080–U+009F) are not stripped from log text.
* Of the adapter decisions of `cmd/compose/tui.go` only `targetOptions` is unit
  tested; the project-vs-list branching of `runTUI` and `newTUIBackend` are not.
* `U` does not mirror `COMPOSE_REMOVE_ORPHANS`/`COMPOSE_IGNORE_ORPHANS` or the
  stop timeout of `up`; the inherited `--dry-run` is not marked on screen.
* A label-only project opened while `COMPOSE_FILE` is set loads the working
  directory's model under that project's name.
* Container/service names from engine labels are not stripped of control
  characters (log text is).
