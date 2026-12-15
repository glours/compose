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

## Phase 5 — scenarios loop (human feedback: stopped, build/pull, invalid, stale, jobs)

Priority scenarios from the human: active and inactive projects and services,
services that must build or pull before `up`, invalid compose files, repeated
`up`, a compose file that changes while the TUI is open, `stop` of a stack or a
service, odd cases (orphans, crash loops, missing images, port conflicts,
one-off containers, profiles) and **jobs** (run-to-completion services). Method
unchanged: a gap (a journey or check missing in the harness) is written here
first, then fixed, and kept only if the total does not drop. Fixtures:
`fake.Lab()` for the unit tests and goldens, and the real stacks in
`docs/tui/tapes/fixtures/{lab,failing}` for the tapes and pty sessions.

### K0 — spike on a real engine (Docker 29.9.2, compose built from this branch)

No UX change. Facts the plan assumed, measured with `--progress json`:

* **First `up`**: `Image nginx:alpine` Pulling → layer children (`parent_id`,
  `percent`) → `Pulled`; `Image lab-app` Building → Built; `Container lab-x-1`
  Creating → Created → Starting → Started; a dependency on a job shows
  `Waiting` → `Exited`.
* **Second `up`**: running containers report `Running` (Done), and **finished
  jobs are started again** (`Starting` → `Started` for `migrate` and `seed`): a
  repeated `up` re-runs one-shots. After an edit: `Recreate` → `Recreated` →
  `Starting` → `Started` for the changed service only.
* **Missing image**: one `Error` event on `Image <ref>` whose `Text` is just
  `Error`; the message is in `Details` (`failed to resolve reference …: no such
  host`). The recorder dropped `Details` until now.
* **Broken Dockerfile**: `Image fail-broken` Building and **no** Error event;
  the failure only comes back as the error of `Up` (multi-line, with the failing
  Dockerfile lines).
* **Port conflict**: `Container x` Creating/Created/Starting then an `Error`
  event whose text is the engine message (`Bind for 0.0.0.0:18099 failed: port
  is already allocated`); the container is left in state `created`.
* **Invalid files**: a syntax error reads `yaml: line 4: did not find expected
  key`; a schema error `validating <file>: services.a.ports must be a array`.
  Both are untyped strings.
* **`stop`**: nginx exits 0, a `sh -c "sleep …"` service 137: the exit code
  cannot tell "stopped by the user" from "crashed".
* **`run --rm=false -d`**: the one-off container is listed by `Ps(All)` with
  `Service` set and the one-off label; `restart: on-failure:2` ends as
  `exited (3)` after the retries.
* **`--dry-run up`** after an edit lists `Recreate` for the changed service and
  `Running` for the others, builds and pulls skipped, nothing applied.

### K1 — service state vocabulary: stopped, created, done, orphans, profiles (scenarios 1, 7)

* **Gap** (journey J7 *start a stopped stack* and the resilience scenario
  *stack stopped* fail before the change): a stack whose containers all exited
  reads as a wall of red `✗ exited (143)` with a problem banner; `created`
  containers read "starting" for ever; orphans and services behind an inactive
  profile are invisible; a finished one-shot looks like a stopped service.
* **Change**: `client.State` gains `Created` and `Completed` ("done"). Exit
  codes 0, 130 and 143 read **stopped**; 137 reads stopped when it came during
  an operation of ours (live event, or the `Ps` that follows it, within 30 s)
  and failed otherwise (G26). An exited-0 container of a job reads **done**.
  `ServiceSpec` gains `Job`, `Restart`, `Profiles`, `Inactive`; rows for
  inactive-profile services (`profile: debug`) and orphan containers
  (`orphan`, read-only). A stopped stack shows `stack stopped · U up`; a stack
  with no container `not created · U up`.
* **Verification**: state table test, row, banner and stop-by-us tests,
  goldens `Lab`, `LabStopped`, J7 on `fake.Lab()`.

### K2 — `s` stop and `S` start, one operation at a time (scenario 6)

* **Gap** (J8 *stop a service* and J9 *start it again* fail before the change):
  nothing sits between "restart" and "down" (which removes the containers);
  repeated keys start duplicate operations, and the 75-of-80-cell footer has
  no room for a verb.
* **Change**: `Client.Stop` and `Client.Start`; `Up` takes the services to
  bring up. `s` stops the marked services or the one under the cursor, `S`
  starts them (a service with no container, including one whose pull failed,
  goes through `up -d <service>` because `start` cannot create, G27). Whole
  stack: `D` then `s` ("stop only", same arming delay as `y`). One mutating
  operation at a time, `W` included: a refused key leaves `wait: <verb> is
  running`. Footer: `! issue` shows only when a row is in trouble (the banner
  carries it otherwise), `s stop`/`S start` follows the row under the cursor,
  `? help` and `q quit` are pinned.
* **Grid note**: criterion 2 accepts a hint on the banner line as well as on
  the footer.
* **Verification**: J8/J9 (1 key each), command-line tests, one-operation
  test, `TestFooterAlwaysShowsHelpAndQuit` on three fixtures, SDK option tests
  (`Stop`/`Start`/`Up` narrowing, inactive profile enabled for `Start`).
* **Decision**: kept. Closes the known limit "`U`/`r`/`W` not exclusive with
  `down`".

### K3 — repeated `up`: what converged (scenario 4)

* **Gap** (J10 *converge a running stack* fails before the change): a second
  `up` ends with `all services done in 1.2s`; nothing says what was recreated,
  started again (finished jobs are, K0) or left alone.
* **Change**: the operation counts the final event of every container
  (`Running`: unchanged, `Recreated`, `Created`, `Started`…, strongest wins)
  and the end line reads `all services done in 1.2s · 1 recreated · 6
  unchanged`. `Running` no longer overwrites a row's text.
* **Verification**: J10, `TestUpSummaryCountsTheStrongestOutcomePerContainer`.

### K4 — pull and build progress, and why they failed (scenarios 2, 7)

* **Gap** (J11 *why did up fail* fails before the change): a missing image, a
  broken Dockerfile or a held port end an `up` with one truncated line while
  the rows keep saying `not created`; a pull shows nothing per service (the
  resource is `Image <ref>`) and its message sits in `Details`, which the
  recorder dropped. The bake build raises **no** error event (K0).
* **Change**: `OpEvent` carries `Detail`, `Parent`, `Percent`; `ServiceSpec`
  carries `Image`, `Build`. Image events map to the services using the ref;
  layers aggregate into `Pulling 42%` (bounded). A failure is recorded per
  service (`pull`, `build`, `start`) from an error event or, when an `up` or
  `start` fails, for every image still being pulled or built. The row reads
  `✗ pull failed`/`build failed`/`start failed` (also for a container left
  `created` by a held port), the Health tab shows the message, and it is
  forgotten when the next operation targets the service or the service runs.
* **Verification**: J11, unit tests (image mapping, layers bounded, error
  events, build failure blamed on what was building, cancel blames nobody, a
  failed stop blames nothing, port conflict, forgetting, the retry of a failed
  pull goes through `up`), goldens `PullFailed`, `Pulling`. Real engine
  (`fixtures/failing`, pty): `✗ ghost pull failed`; `✗ broken build failed`
  with the failing Dockerfile line; `✗ held start failed` with `Bind for
  0.0.0.0:18099 failed` in the Health tab.
* **Grid effect (K1–K4)**: 39/40 (criterion 4 reads 5 only through the added
  checks, the J3 log line is still cut at 80 columns, K8); resilience
  scenarios *stack stopped* and *pull failed* join criterion 8.

## Phase 6 — full coverage of the Compose CLI (human feedback: compare the three options fairly)

The human wants the whole `docker compose` surface reachable from the Deck so
that the three options can be compared on equal terms. Method as before; the
gap metric is the number of **todo** rows of `docs/tui/COVERAGE.md`, which
must reach 0 (covered, or n/a with a reason). Generic mechanisms first: one
verb table (`internal/tui/client/verbs_table.go`), a command palette with the
exact command line of every row, forms for flags, an output viewer for
read-only commands, a background CLI runner for what the SDK lacks, and an
interactive hand-off (`tea.ExecProcess`) for exec, run, attach and live logs.

### C0 — the matrix and its guard

* **Gap**: no inventory of what the Deck covers; nothing notices when Compose
  gains a flag.
* **Change**: `client.Verbs` lists every command (hidden `alpha` included) and
  non-hidden flag with its kind, danger level, how it runs (`sdk`, `cli`,
  `handoff`, `n/a`) and what the Deck supports today. `COVERAGE.md` is
  generated from it (`TestCoverageDoc`, `TUI_UPDATE_DOCS=1` to refresh), and
  `TestEveryCommandAndFlagIsCovered` in `cmd/compose` walks the real cobra tree
  both ways (a Compose flag missing from the table, a table flag Compose does
  not have).
* **Baseline**: 44 commands (10 partial, 30 todo, 4 n/a), 213 flags (18
  covered, 192 todo, 3 n/a). `TestNoTodoLeft` logs the count and is switched to
  failing at the end of the work.
* **Grid effect**: none (documentation and a test). **Decision**: kept.

### C1 — the command palette `:`

* **Gap** (J12 *discover any command* is missing; a user cannot learn the
  verbs without reading the help): the footer holds seven hints and is full at
  80 columns; every new verb would push out another hint.
* **Change**: `:` opens a palette generated from `client.Verbs` (rows with a
  `Letter`): the letter of a row runs it, `⏎` runs the highlighted one (the
  cursor opens on the verb run last), `/` filters (letters are text there),
  `esc` clears the filter then closes. Every row shows the **exact command
  line for the current targets** (`$ docker compose stop api`). A palette
  letter is the dashboard key of the same verb (`TestPaletteLettersAreTheDashboardKeys`:
  same key, same verb, no letter twice). `--read-only` hides the mutating rows.
  The first row is help, so `? help` leaves the 80-column footer; `: cmds` and
  `q quit` are pinned, `? help` shows again from about 100 columns. The palette
  adds no behaviour of its own: a row calls what its dashboard key calls.
* **Footer trade-off**: at 80×24 the footer reads `jk move ␣ mark U up s stop r
  restart D down W watch : cmds q quit` (75/80 cells); with a problem the
  banner carries `! issue`. Criterion 2 stays 19/19.
* **Verification**: palette tests (letters, enter and memory, help row, filter,
  read-only, scrolling with many rows, resize), goldens `Palette80x24` and
  `Palette200x50`, J12 (1 key).
* **Review fixes**: the help line of `:` fits 80 columns; a row without a
  handler warns instead of closing silently (`TestEveryPaletteRowHasAHandler`);
  `config` and `version` are CLI verbs (no SDK call); free-form values
  (`format`, `kill --signal`) are text, not choices; Done flags that are fixed
  values say so in the Note; the palette footer reads `esc close`; the guard
  also sees the persistent flags of any command. Known limit: the palette's
  command line is the dashboard's for the current targets; with no service
  listed the stop/start/restart rows show the bare command and do nothing.
* **Decision**: kept.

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
| I12 | More verbs: recreate, open port, shell (`tea.Exec`); stop/start (K2) is done | — |
| — | `w` wrap toggle for logs, `/` filter and grep, mouse | 4, 5 |

### Known limits left by the reviews (not blocking)

* `q` during a running operation cancels it (no warning). One mutating
  operation runs at a time (K2), `W` waits for it too; a running watch is not
  an operation, so `U`/`r`/`s` are not refused while one runs (nor while its
  initial `up` is still in flight: accepted).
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
* A service that sets `restart: "no"` or `on-failure` explicitly is shown as a
  job (gap G24): a long-running one with an explicit `restart: "no"` reads
  `done` instead of `stopped` after a clean exit.
* Container/service names from engine labels are not stripped of control
  characters (log text is).
