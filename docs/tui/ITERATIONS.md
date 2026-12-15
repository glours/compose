# Phase 4 iterations

Each iteration picks the single highest-value UX gap, is written here **before** the
change, ships as one small commit, is verified (unit tests, teatest goldens at 80×24
and 200×50 plus resize, lint, VHS tape on a real stack) and scored on the 8-criterion
grid ([UX_PROPOSALS.md §1.7](UX_PROPOSALS.md)). The change is kept only when the
score improves; otherwise it is reverted and the reason is noted.

## Template

* **Gap**:
* **Hypothesis**:
* **Change**:
* **Verification**:
* **Grid before → after** (criterion: score):
* **Decision**: keep / revert (why)

## Baseline (design-time estimate, UX_PROPOSALS §5)

| 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | Σ |
|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| 5 | 3 | 1 | 4 | 4 | 5 | 5 | 4 | 31 |

Criterion 3 was 1 because J3 cost 7; with the marking fix (ARCHITECTURE.md) it is
Σ 14, worst journey 6 → 4.

## Iterations

### F1 (human feedback f21a5d91): projects first, discoverable, readable, browsable

Human review of the Phase 3 branch, in order of the report: (1) `docker compose tui`
must always open on the list of the existing projects; (2) a Compose configuration can
be opened through a directory browser; (3) discoverability is nil: no visible keys, a
header legend truncated to `<enter>open <esc>back <q>quit`, no help; (4) at 200×50 the
projects list is a crammed row of full-width reverse video in a 90 % empty box, with
unshortened paths. The work is split in four small commits, IA to ID. Decisions taken
with the planner's recommendations: **D1** `1`–`9` mark the Nth visible row (J3 =
⏎ 1 3 8 l = 5, registered with the marks iteration); **D2** `o` is "open a Compose file"
globally, "open published port" moves to `O`; **D3** the browse journey J7 is guarded
by the ≤ 6 rule but stays outside Σ; **D4** no `..` row in the browser, `⌫` goes up;
**D5** inherited `COMPOSE_PROFILES`/`COMPOSE_FILE` on a browsed project: warn only.

Baseline re-measured after the review (the design-time numbers were optimistic):
criterion 2 (discoverability) **2** (not 3), criterion 4 (density) **3** (not 4),
criterion 7 (visual hierarchy) **4** (not 5). Σ 31 → **28**.

#### IA — always open on the projects list

* **Gap**: item 1. The cwd project skipped the list.
* **Hypothesis**: choosing the project is explicit; the cwd project is pinned first
  and preselected so the cost is one `enter` on the service journeys.
* **Change**: the stack starts at `projects`; the cwd project is resolved but not
  opened; rows = engine projects + cwd (tag `(cwd)`, "not created" when absent) +
  projects opened by hand; `esc` on services goes back to the list; `enter` on a row
  that has a loaded model does not reload it (keeps `-f/-p/--env-file`).
* **Verification**: `TestStartsOnProjectsWithCwdPreselected`, `TestEnterOnCwdUsesTheResolvedModel`,
  `TestEscFromServicesReturnsToTheList`, `TestCwdProjectNotCreatedIsStillListed`; J4 = 3.
* **Grid before → after**: unchanged (every journey stays ≤ 6). Kept: a human directive.
* **Decision**: keep.

#### IB — one layout, keycap footer, `?` help, header without hints

* **Gap**: item 3. The only help was a legend squeezed into the header (truncated at
  200×50 to `<enter>open <esc>back <q>quit`); a dead `enter open` was advertised on
  services; no `?`.
* **Hypothesis**: a footer that wraps and never truncates, generated from the same
  table that dispatches keys, plus a help overlay, make every key discoverable.
* **Change**: `bindings` is the single source of dispatch, footer and help (`lookup`,
  `dispatch`, `viewBindings`); `layout()` is the only vertical split (header 1, body,
  flash 1, footer 1–3 rows) used by rendering and cursor arithmetic; keycap footer
  (items dropped by priority, never cut; `? help  q quit` as the last resort); `?`
  overlay (swallows every other key, scrolls, marks disabled keys in read-only mode,
  status glyph legend); one-line header whose right side (engine, version, badges) is
  never cut; breadcrumbs moved to the bottom border; selected row = marker + bold +
  subtle background, cell colours kept (no reverse-video bar).
* **Verification**: `TestBindingsAreUniquePerView`, `TestEveryBindingIsHandled` (no dead
  key can be advertised), `TestFooterNeverTruncatesAnItem` (80/100/120/200 × 2/3 rows),
  `TestFooterWrapsInsteadOfTruncating`, `TestLayoutAgreesWithTheCursorArithmetic`,
  `TestHeaderKeepsTheEngineStatus`, `TestHelp*`, `TestSelectedRowKeepsTheCellColours`;
  goldens `services-*`, `projects-*`, `help-{projects,services}-{80x24,200x50}`.
* **Grid before → after**: 2 discoverability 2 → 4; 7 hierarchy 4 → 5. Σ 28 → 31.
* **Decision**: keep.

#### IC — a readable projects table, details, empty state

* **Gap**: item 4. One crammed row, full-width white, comma-glued absolute paths, 90 % of
  the box empty, `no project` while loading.
* **Hypothesis**: shortened paths, real column gutters, a status glyph and a details
  box tell the human what a row is without reading raw paths.
* **Change**: columns PROJECT (tags `(cwd)`/`(opened)`), STATUS (glyph and counts parsed
  from the SDK string, pinned by tests, G20), DIRECTORY (flex: middle-ellipsized, `~`),
  FILES (`compose.yaml +1`); 2-cell gutter and gap; the flex column shrinks before it is
  dropped; a details box under the list (≥ 26 body rows) or one detail line (below);
  empty state with next actions generated from the bindings; `Loading projects…` until
  both answers are in; dead keys are not advertised on an empty list.
* **Verification**: `paths_test.go` (`homeRel`, `splitFiles`, `filesSummary`,
  `ellipsizePath`, `stackState`), `TestProjectsLongPathsGoldens` (the reviewer's
  `avatars` screenshot at 200×50, 80×24, 79×24), `TestProjectsEmptyState`,
  `TestProjectsLoadingIsNotTheEmptyState`, `TestProjectsReadOnlyGolden`,
  `TestProjectDetailsFollowTheSelection`.
* **Grid before → after**: 4 density 3 → 4. Σ 31 → 32.
* **Decision**: keep.

#### ID — directory browser

* **Gap**: item 2. Opening a Compose file other than the working directory's needed
  `-f` knowledge and a restart of the command.
* **Hypothesis**: a keyboard directory browser that knows what a Compose project
  directory is makes "open that project" five or six keys without leaving the TUI.
* **Change**: `o` opens a browser (custom, `os.ReadDir`: the Bubbles file picker would
  pull `go-humanize`, a new dependency). Dirs first, then Compose files, overrides and
  other YAML; hidden entries off (`.`); symlinks shown (`name@`), broken ones marked;
  `⌫`/`h`/`←` up (the directory we came from is preselected), `~` home, `esc` back. A
  directory that holds a project gets a preselected first row `▶ open this directory —
  compose.yaml + compose.override.yaml · .env` that says which files `docker compose`
  would take and which candidates it ignores. Reads are bounded (20 000 scanned, 2 000
  shown, the cut is announced), run in a Cmd and are generation-checked; an unreadable
  directory is a flash, not a state change; an unreadable start directory climbs to the
  first readable parent. The sdk loads with explicit files and a name resolved without
  the process environment (G18, G19), so a `COMPOSE_PROJECT_NAME` in the shell or in the
  working directory's `.env` cannot rename the project that is opened. The equivalent
  command line is shown after opening (`docker compose --project-directory ~/blog`).
* **Verification**: `composeclient/browse_test.go` (pure `BuildDir`), `sdk/browse_test.go`
  (real files: symlinks, permissions, `.env` applied, name precedence with the
  environment set, no walk-up, explicit file, file-name lists equal compose-go's),
  `ui/browse_test.go` (fake tree with a denied dir, 2 300-file dir, symlinks), goldens
  `browse-{80x24,200x50,79x24}`, `browse-blog-80x24`, `TestProgramBrowseAndOpen`
  (resize 80→200→79→80, help, open) and J7 `o ⌫ g j ⏎ ⏎` = 6 (≤ 6, outside Σ, decision D3).
  Manual run on the real stack with `COMPOSE_PROJECT_NAME=bogus` set: the opened project
  is `shop-lite`.
* **Grid before → after**: 2 discoverability 4 → 4 (opening a project needs no CLI
  knowledge); 8 resilience 4 → 4 (denied, vanished, huge and dangling are explicit
  states). Σ 32 → 32.
* **Decision**: keep: a human directive.

### F2 (human feedback f21a5d91, round 2): Navigator at the visual level of the Cockpit prototype

Human review of the pushed branch, at about 200×50: tiny monochrome text, a big
bordered `projects[1]` box with one row, an almost empty details box, keycaps tiny at the
bottom left, ~90 % of the screen blank, no hierarchy: "la version navigator c'est bof
bof" next to the Cockpit prototype. Ask: the Cockpit's look (palette, pills, keycap
footer, status glyphs, cards, rounded borders, spacing) **without** turning Navigator
into Cockpit: the k9s-style resource browser and the command-line structure stay (one
table per view, drill-down, same keys).

Decisions (planner's recommendations, H1–H5): **H1** a bounded activity ring (the last 40
container events and operations the model already receives, no new SDK call) is the only
honest filler for the services view's lower panel; **H2** no clock in the header (it
costs a 1 Hz redraw for no task); **H3** the Cockpit's hex palette, downsampled by Lip
Gloss and Bubble Tea to the terminal's profile (custom 16-colour terminal themes are
approximated, not honoured; the signals that do not depend on colour remain, see
ARCHITECTURE.md "Design system"); **H4** exact colours are asserted through the palette
(SGR strings), not through committed ANSI goldens; **H5** "Cockpit level" means palette,
surfaces, pills, keycaps, cards and banner, not the service-chip strip.

Baseline re-measured against the human's screenshot: criterion 4 (density) **3** (not
4): at 200×50 the screen added chrome and blank space, not information.

#### IE — one design system, an adaptive layout

* **Gap**: the screenshot above. A single full-height box whatever the number of rows,
  ANSI-16 tokens (flat: no surfaces), a header and a footer in plain text.
* **Hypothesis**: a size-aware layout that only draws what has content (cards sized to
  their rows, a panel under them, a hero row), on one token set with surfaces (pills,
  keycaps, alert, focus), makes 200×50 informative and 80×24 as readable, without
  changing a key.
* **Change** (presentation only, no key changes):
  * `theme`: the Cockpit palette (dark/light, `Palette`, `P()`), roles `Sub/Faint/Border`,
    `Pill`, `Fill`, `Sym()` (glyphs with ASCII fallbacks), `Dim` for the screen behind a
    modal. `NoColor` drops every colour; `ASCII` swaps glyphs.
  * `widgets.go`: `box` (title and right title in the rounded border), `pill`, `banner`,
    `fieldLines`, `stateBar`, `lr`, `joinCols`: each returns lines of exactly the asked width.
  * Header: logo pill + breadcrumbs (the last one bold), the project directory and files
    from 120 columns, `context | engine version ●` and the `READ-ONLY`/`DRY-RUN`/`STALE`
    pills on the right, never cut (the context gives way first). Status row: the message
    on the left, chips on the right (`FOLLOW ●`/`PAUSED · n back`, counts, `OPS n`).
    Footer: keycaps on a surface, groups separated by `│` only inside a row.
  * Alert row (services): `✗ api unhealthy · 1 of 8 services need attention` with the
    keys that act on it (`l logs`, `r restart` unless read-only); `engine unreachable`
    in every view.
  * Compact (< 120×30): one box. Projects keep the one-line detail and, when the list is
    short, a brief of the selected project in the room under it.
  * Wide (≥ 120×30): projects = hero cards (projects, running, attention, engine) +
    table box with the totals in its border + project card (state, bar, directory,
    files) + the services of the selected project when its model is known; services =
    table + service card (replicas, ports, image, healthcheck, watch, `depends_on` with
    their state, containers) + activity panel; browser = list + "what compose sees" card.
    Boxes are as high as their content (and the card), never the whole screen.
  * Logs: service hue on prefix and bar, severity word (`ERROR`/`WARN`/`INFO`…) and HTTP
    status codes coloured, markers as `╌╌╌ text ╌╌╌`, `following`/`paused` in the border.
  * Help: an accent box over the dimmed screen, titled in its border.
  * Too small: a centred two-line message that is exactly `h` rows.
* **Verification**: `visual_test.go`: every screen is exactly `h` lines of `w` cells for 7
  scenarios × dark/light/ASCII/NO_COLOR × 9 sizes (incl. 79×24, 80×23, 10×3);
  `TestDegradation` writes each screen through `colorprofile` at TrueColor, ANSI256, ANSI,
  ASCII and NoTTY (same text, no colour where there must be none, no escape at all
  without a TTY); `TestSurfacesUseThePalette` (alert, focus, pill and keycap surfaces,
  light palette, no surface without colour), `TestAsciiThemeUsesOnlyAscii`, box/lr/bar
  geometry, `highlight`, activity ring and event mapping, `splitBody`, alert rules,
  `TestHelpDimsTheScreenBehindIt`; goldens `screen-{projects,services,logs,help,browse,empty}-{80x24,120x30,200x50}`
  plus the previous ones, regenerated. `TUI_FRAMES_DIR=/tmp/frames go test ./internal/tui/ui -run TestWriteFrames`
  writes the styled frames the screenshots are made from; `tapes/visual.tape` records the
  real shop-lite stack.
* **Grid before → after**: 4 density 3 → 4 (200×50 now adds a card, a panel and the
  totals instead of blank; the lower third of a 50-row screen is still empty when there
  are few rows); 7 visual consistency 5 → 5 (one token set, now proven for TrueColor,
  256, 16 colours, `NO_COLOR` and ASCII by the matrix test above). Σ 32 → **33**.
* **Decision**: keep: a human directive. Known limits: custom 16-colour terminal themes
  are approximated; the activity panel only shows what happens while the TUI is open.

### F3 (human feedback f21a5d91, round 3): the browser is the Bubbles file picker

Human report: the browser only seemed to let you go down from the working directory
(later withdrawn: it did go up, see below), and "avoir un composant existant me semble
tout de même une meilleure option": use `charm.land/bubbles/v2/filepicker` (its
`go-humanize` is approved; nothing else non-Charm).

#### IF — the file picker replaces the custom list

* **Reproduction of the first report** (real binary, pty, a directory three levels under
  `/tmp`): the custom browser was never clamped to the working directory (`⌫` climbed to
  `/`), but **`ctrl+h` was not bound**: terminals and multiplexers that send `^H` for the
  Backspace key got nothing from the advertised `⌫`. `ctrl+h` is now bound, and `/` jumps
  to the root of the disk (`~` to the home directory), so leaving the tree is a visible,
  one-key move.
* **Change**: the picker lists and moves (cursor, scrolling, `⌫`/`h`/`←` up, `⏎`/`l`/`→` in,
  hidden entries with `.`); its key map is built from our binding table (a test pins it),
  its styles from our theme (Cockpit look: accent directories, muted disabled files, the
  selected row's surface to the edge), the footer and the help stay generated from the
  table. Around it, what the picker cannot know: a line above the list says what Compose
  would do with the directory (`o open this directory  compose.yaml + compose.override.yaml
  · .env · ignores …`), the "what compose sees" card (wide screens), `o` opens the
  directory's project, `⏎` on a `.yaml`/`.yml` file opens it (the directory when it is the
  file Compose picks there, that file alone otherwise), other files are greyed and say so.
  What Compose sees is still read through `ComposeClient.ReadDir` (bounded, generation
  checked); the picker's own answers are tagged with the same generation, so a listing of
  a directory we left is dropped, and an unreadable directory (denied, vanished) is a
  flash that brings the picker back to the last readable one.
* **What the component cannot do, and what replaces it** (to tell the human):
  1. *Bounded, fake-able reads.* It calls `os.ReadDir` itself (whole directory, no 20 000
     / 2 000 bound, no file-system abstraction): the ui tests now run on a real temporary
     tree, and a directory of millions of entries is read entirely (in a Cmd, so the screen
     stays live) — only what Compose sees stays bounded.
  2. *Pure `View`.* The picker's `View` runs `lstat` on the visible entries (and resolves
     symlinks) on every frame, and its selection stacks are closures shared by copies of
     the model: a documented exception to the strict Elm rule, like the log ring. Visible
     rows are bounded by the screen height.
  3. *Errors and stale answers.* It ignores read errors and cannot tell a stale listing
     (its `readDirMsg` carries the picker's id, not the directory): handled by our
     generation tag and our own read (above).
  4. *Compose-awareness in the list.* No per-row styling hook: compose files are not
     highlighted (non-YAML files are greyed instead), no synthetic "open this directory"
     row (the line above and `o` do it), no `name@` / `broken link` markers (it shows
     `name → target`, a dangling link shows `name →`), no preselection of the directory we
     came from nor of the project row (the cursor starts on the first entry), no `..`
     row, no "list cut at N entries" in the list (only in the card).
  5. *Robustness the wrapper adds.* The picker restores the parent's cursor before the
     parent's listing arrives, and its `Open` then indexes the child's files (a panic we
     reproduced): the browser ignores `⏎`/`l`/`→` until the listing is there. After a
     resize the picker only recomputes the bottom of its window, so the cursor is walked
     back into view from the top. A failing revert (the last readable directory vanished)
     climbs instead of looping.
  6. *Sizes.* `ShowSize`/`ShowPermissions` are off (we never showed them); `go-humanize` is
     still linked because the picker's `View` formats sizes unconditionally.
* **Not carried over** from the unpushed first attempt of this round: a typed-path field,
  a list of known project directories, a `..` row. They were additions for the (withdrawn)
  "cannot leave the tree" report, they would sit beside the component instead of in it.
  Say if you still want them.
* **Verification**: `ui/browse_test.go` on a real temporary tree (`fake.DefaultTreeAt`,
  `fake.WriteTree`, `fake.UseRealFS`): up with `⌫`, `ctrl+h`, `h`, `←` from the start
  directory to the root of the file system and no error past it, `/`, `~`, key map = bindings,
  hidden toggle, denied directory (skipped as root), fast navigation never shows another
  directory's files, stale answers dropped, `o`, `⏎` on the default / a non-default / an
  explicit file, a non-YAML file, an empty directory, a 2 300-file directory, resize with
  the cursor kept, one selected row surface only; goldens `browse-*`, `screen-browse-*`;
  `TestProgramBrowseAndOpen`; J7 `o ⌫ g j ⏎ o` = 6; `TestReadDirWalksUpToTheRoot` on the
  real file system (sdk).
* **Grid before → after**: unchanged (2 discoverability 4, 7 consistency 5). Σ 33.
* **Decision**: keep: a human directive, with the limits above.

### F4 (human feedback f21a5d91, round 4): lifecycle, awkward cases, jobs

The human's scenarios for the improvement loop: active and inactive projects and services;
services that must be built or pulled before `up`; invalid compose files; repeated `up`;
compose files that change while the TUI is open; `stop` of a stack or of single services;
orphans, crash loops, missing images, port conflicts, one-off containers, profiles; and
**jobs** (run-to-completion services). Seven iterations (IT1–IT7), each a gap taken from
those scenarios; the plan is the planner's, the decisions below are taken without the
human with the planner's recommendations.

* **Decisions**: keys `U` (up the project) / `u` (up the service) / `S` start / `s` stop on
  projects and services (all mutating, so hidden and refused read-only); `ctrl+d` down and
  `ctrl+r` reload later; **up is always detached with the CLI's defaults** (G8, G9), up/start/
  stop run at once (they are recoverable), only down gets a confirmation (IT2); file changes
  by polling `stat` every 2 s (fsnotify is a non-Charm dependency); the "config changed, up
  will recreate X" preview is a dry-run `Up` (G21); **jobs**: both the `jobs:` section and
  run-to-completion services are shown; schedules are displayed, never registered or edited
  by the TUI beyond what `up` already does (H1); a dry-run `Up` is acceptable as the change
  detector (H2). Auxiliary journeys J8 (stop one service), J9 (re-run a job) and J10 (apply a
  changed file) are guarded by the ≤ 6 rule and stay outside Σ, like J7.
* **Fixture**: `internal/tui/testdata/lab` (project `lab`): web → api → migrate (one-shot,
  `service_completed_successfully`), a `build:` service, a service whose image has to be
  pulled, and profiles `debug`, `crash` (restart loop), `clash` (published port clash with
  shop-lite) and `broken` (missing image); `invalid-yaml`, `invalid-schema` and `missing-var`
  hold the three kinds of unloadable file.

#### IT1 — operations core: up, start, stop, with per-resource progress and a converge summary

* **Gap**: one verb (restart), one operation label for the whole model, no progress per
  service, no way to start a stopped stack, to `up` again, or to stop one service.
* **Hypothesis**: with up/start/stop on the project and on a service, and the SDK's per-resource
  events folded per service, active and inactive stacks become manageable and J1 is one key.
* **Change**: `Verb{Up,Start,Stop}`; `OpEvent` keeps the SDK's status, percentage and parent;
  `ClassifyResource` splits "Container x" / "Image y" (G24: progress is keyed by resource,
  not service, so containers are matched to services by name); the sdk runs `Up` detached
  with the CLI's defaults (diverged → recreate, anonymous volumes inherited, missing images
  built, deps included; a service narrows the project to itself and its dependencies, and
  enables its profile), `Start` and `Stop` with the services, an unloaded project is started
  and stopped from its labels but cannot be `up`ed. The ui keeps a bounded list of operations
  (`ui/ops.go`): two concurrent operations no longer share a label; the services table shows
  the word of the operation in place of the state while it works (`◔ Creating`, `◔ Stopping`),
  the projects list shows `◔ up…`; when an operation ends the flash and the activity say what
  an `up` did (`up shop: 6 unchanged · 1 recreated (mail) · 1 created (cache) · 3.2s`), by the
  words each container went through (a created container ends as "Started", like a recreated
  one). An operation started from the list no longer lists the containers of "no project"
  (that made the engine look down, found on the real stack).
* **Verification**: `ops_test.go` (CLI strings, resource classifier, converge summary from a
  scripted `up`, the badge while running, two operations, read-only/stale gating, label-only
  projects, the list's verbs), `sdk/ops_test.go` with a recording `api.Compose` (detached,
  defaults, narrowing, start/stop arguments), goldens regenerated; J1 = `U` (stack down,
  1 key), J8 = `enter G s` (3, outside Σ); a pty run on the real `lab` stack: up pulls,
  builds and converges, the list follows.
* **Grid before → after**: 3 keystrokes: J1 registered (Σ 3 + 1 = 4 of the 20 budget);
  2 discoverability 4 → 4 (the verbs are in the footer and help); 8 resilience unchanged.
* **Decision**: keep.

#### IT2 — a confirmation dialog, Compose's questions, and `down`

* **Gap**: no way to bring a stack down; an SDK prompt (a changed volume, say) was answered
  "no" silently, so some `up`s could not converge; criterion 6 (destructive-action safety)
  needs a confirmation that names the command and arms volume deletion.
* **Hypothesis**: one dialog serves both `down` (with its two options) and any question of
  Compose; J6 stays at 2 keys.
* **Change**: `ctrl+d` (projects: the selected project; services: the open one) opens a
  dialog over the dimmed screen: what is removed (the containers counted from what we know),
  `v` volumes (turns the dialog red, says the data is deleted, and re-arms it: `y` is ignored
  for `ArmDelay`, 1 s, so it cannot be hit by reflex), `o` orphans, the exact command that
  will run (`docker compose -p shop down --volumes --remove-orphans`, rebuilt with the
  toggles), `y` confirm, `esc`/`n` cancel; the dialog owns the keyboard (`q` and `?` do
  nothing, `ctrl+c` still quits). Compose's prompts now reach the user: the sdk's prompt
  function sends the question as an operation event and blocks on the answer or the context;
  the dialog answers it (`y`/`esc`); a second question while one is open gets the default;
  quitting cancels the operation (no goroutine is left behind). Read-only hides and refuses
  `ctrl+d`.
* **Verification**: `dialog_test.go`: asks first and names the command, nothing runs before
  the confirmation, cancel, the armed delay (with a controllable clock), toggles rebuild the
  command, the dialog owns the keyboard, read-only gating, down from the list, a scripted
  question answered yes and no, quitting with a pending question (goleak), goldens
  `dialog-down-*` / `dialog-down-volumes-*` at 80×24 and 200×50, the frame invariant for the
  dialog in every mode; J6 = `ctrl+d y` = 2.
* **Grid before → after**: 6 destructive-action safety 5 → 5 (now verified end to end, not
  only designed); 3 keystrokes Σ 6 for J1 + J4 + J6.
* **Decision**: keep.

#### IT3 — a vocabulary for what a stack is made of: inactive, never created, completed, profiles, orphans, one-offs, crash loops

* **Gap**: every container that exits 0 was a plain "exited"; every exit ≠ 0, including the
  143/137 that `stop` itself produces, was a failure (so stopping a service raised the red
  alert); a one-shot migration looked half-dead; services left out by profiles, services never
  created, leftovers of removed services and `compose run` containers were invisible or
  mixed into the state of the service they belong to.
* **Hypothesis**: reading the model (restart policy, `service_completed_successfully`,
  profiles, image) and one `inspect` per interesting container is enough to tell all of these
  apart in one word each, and keeps the alert for real failures.
* **Change**: `ServiceSpec` carries image, build, restart policy, profiles and `OneShot`
  (restart "no" and something waits for its completion); `Project.Inactive` lists the services
  the active profiles leave out; `ComposeClient.Inspect` (G2/G16/G17, only for the selected
  states) gives start/finish times, restart count and OOM kill. States: **never created**
  (`·`), **completed (0) · 2.1s** (`✓`, calm: a one-shot that ended well), **inactive**
  (`○ profile crash`, listed last, `u` enables its profile), **stopped** for exit 0 and for
  SIGINT/SIGTERM/SIGKILL exits (the aftermath of `stop`, unless the engine says OOM), **failed**
  for the other non-zero exits, **restarting ×5** from the restart count, **orphan** tag for a
  container of a service the file lacks, one-off runs listed under their service ("One-off
  runs", never counted in its state). Inspects are asked for exited/restarting containers only,
  at most 8 per refresh, cached by container and state, pruned with the listing. The service
  card shows only what is there (ports, healthcheck, watch, restart policy, profiles, build).
* **Verification**: `lab_test.go` on the fake lab (states table, screen, exit-code table,
  `stop` is not a failure, crash-loop count and alert, inspect bounded/cached/pruned, `u` on
  an inactive service, goldens `services-lab-*` at three sizes), the frame/degradation matrix
  still green with the two new glyphs (`✓`/`○`, ASCII `v`/`-`), the help legend lists them.
* **Grid before → after**: 4 density/readability 4 → 4; 8 resilience 4 → 5 (crash loops,
  orphans and one-offs are explicit states). Σ 33 → 34.
* **Decision**: keep. Exit codes 130/137/143 read as a stop is a heuristic: a process that
  really dies of SIGKILL or SIGTERM by itself looks stopped, not failed.

#### IT4 — an invalid compose file is a state, not an error

* **Gap**: a file that does not load was a one-line flash ("cannot load project") and, for the
  working directory's project, no row at all; a project opened from the list silently became
  "file missing"; there was no way to see what is wrong or to get back after fixing it.
* **Hypothesis**: if the TUI keeps the project, says why in the place the user looks (file, line,
  the lines around it), keeps everything that works from labels (logs, stop, start) and reloads
  by itself when the file is saved, an invalid file stops being a dead end.
* **Change**: `Project.LoadErr` (`LoadError`: file, line, column, model path, reason, excerpt) from
  `ParseLoadError` (YAML syntax with its line, schema "unknown property", interpolation, references;
  G22: the SDK errors are untyped, so they are read from their text, pinned by tests); the
  sdk returns such a project (label-only) for the working directory (files from `-f` or
  discovery), for a project opened from the list (file missing stays a different state) and for a
  browsed file, instead of an error. The list says `✗ invalid compose file` and the card gives the
  reason and the excerpt with the line marked; the services view shows an alert, or a card with the
  excerpt when there is nothing to list; `up` explains itself (`up needs a valid compose file:
  ~/shop/compose.yaml:4:4 — …`) while stop/start/logs keep working from the labels. The TUI looks at
  the files every 2 s (`Stamp`: size and mtime of the compose files and the project's `.env`, no
  fsnotify: G26 — files pulled in by `include`/`extends` are not watched) and reloads an invalid
  project when they change; `ctrl+r` reloads any project the way it was loaded (working
  directory, browsed path or engine listing) keeping the cursor on the same service. A valid
  project whose files change says so (`shop changed on disk … ctrl+r reload`).
* **Verification**: `loaderror_test.go` (seven message shapes, excerpt), `sdk/invalid_test.go` on
  real files (YAML, schema, interpolation; invalid vs missing; the stamp follows files and `.env`),
  `ui/invalid_test.go` (list row and card, stays usable, fixing the file brings the project back
  by itself, breaking the open file raises the banner and `ctrl+r` shows why, the cursor survives
  a reload, goldens `projects-invalid-*`, `services-invalid-*`), scenario `invalid` and `lab` in the
  frame/degradation matrices.
* **Grid before → after**: 8 resilience 5 → 5 (stays usable, recovers by itself: verified); 2
  discoverability 4 → 4 (the reason is on screen with its fix). Σ 34.
* **Decision**: keep.

#### IT5 — marks (several services at once) and up with options: build all or the marked, pull always, no build

* **Gap** (human, on the Cockpit branch, applied here too): offering to build on an `up` is not
  enough: there must be a way to build **all** services and to pick **several**, and the pull and
  no-build variants; the multi-service logs of the backlog (J3 = 5 keys) need the same selection.
* **Hypothesis**: one selection model (marks) serves every verb and the logs, and one dialog that
  shows the exact command serves the up variants, without a key per flag.
* **Change**: `space` marks or unmarks the service under the cursor, `1`–`9` mark the Nth row on
  screen, `*` marks all or none, `esc` forgets the marks (before it leaves the view); marked rows
  get `◆`, the status row says `3 marked`. `u`/`s`/`S`/`r`/`l` act on the marked services, else
  on the row under the cursor; `U` stays the whole project. **`b` opens "Up with options"**:
  the services (the marked ones, or the row), `a` all services, `b` cycles build **missing only →
  always (`--build`) → never (`--no-build`)** (preset to `--build`; it says how many of the services
  have a `build:` section), `p` pull always (`--pull always`), the exact command rebuilt live
  (`docker compose -p lab up -d --build built pulled`), `y` runs, `esc` cancels; read-only, stale
  engine, an invalid file and label-only projects refuse it with the reason. The sdk does what
  `up --build` / `--pull always` do (G8): on a copy of the model narrowed to the services and their
  dependencies (the cached model is never touched), `--build` forces `pull_policy: build` on the
  services that have a build section, `--pull always` on all, `--no-build` drops the build step.
  Logs open on the marked set (`logs · api, db, worker`).
* **Verification**: `marks_test.go` (space/digits/all, esc order, marks follow services not rows,
  actions on the marked set with their exact commands, J3 `enter 1 3 8 l`, the dialog end to end:
  all, marked, build cycle, pull, run, gating, goldens `services-marked-*` and `dialog-up-options-*`),
  `sdk/ops_test.go` (every option on a recording `api.Compose`, marked build narrows the build
  to them, cached model untouched), the `marked` scenario in the frame/degradation matrices; on the
  real engine: mark `built` and `pulled` of the lab, `b`, `y`: `up -d --build built pulled`, summary
  `2 created (built, pulled)`, both containers up.
* **Grid before → after**: 3 keystrokes: J3 registered at 5 (Σ J1 + J3 + J4 + J6 = 11 of 20);
  2 discoverability 4 → 4. Σ 34.
* **Decision**: keep.

#### IT5b — pull/build progress per service and a failure taxonomy

* **Gap**: an `up` that pulls or builds was silent on the services that needed it, and a failure was
  the daemon's raw sentence (`driver failed programming external connectivity … Bind for 0.0.0.0:18080
  failed: port is already allocated`) with nothing to do about it; the failed service looked as it did.
* **Change**: image resources are matched to the services that run the image (the model's image name),
  so the row says `◔ Pulling 50%` (share of the layers done) or `◔ Building`; a service whose
  resource failed shows `✗ failed` until the next operation, and the services view keeps a banner for the
  last operation when it failed (`✗ up portclash failed — port 18080 is already in use on this machine:
  stop what uses it or change ports:` with `U up all` / `l logs`). `classifyOpError` (G23: operation errors
  are plain strings) reads **real messages captured from the daemon** (`ui/testdata/errors`): port
  conflict (port extracted), registry unreachable (registry host extracted), `denied`/unauthorized
  (`docker login <registry>`), image or tag that does not exist, failed build, disk full; anything
  else keeps its first line. The flash and the activity use the same sentence.
* **Verification**: `errors_test.go` on the captured messages, `progress_test.go` (layers → percent,
  an up of one service says nothing of the others, failure explained + kept until the next operation,
  no banner while an operation runs, goldens `services-pulling-*`); real engine: lab with
  `--profile clash --profile broken` against the running shop-lite: both failures appear as above.
* **Grid before → after**: 8 resilience 5 → 5; 2 discoverability 4 → 4 (a failure says what to do). Σ 34.
* **Decision**: keep.

#### IT6 — the compose file changed: what `up` would do about it

* **Gap**: the model on screen is the one loaded at the start; a changed file (or one edited and never
  re-upped before the TUI started) said nothing about which containers an `up` would recreate.
* **Hypothesis**: asking Compose itself what `up` would do, without doing it, gives the "will recreate X"
  the config hash would (the hash is internal: G21), at the price of one extra Compose initialisation.
* **Change**: `ComposeClient.Preview` runs a **dry-run `up`** and reads, per container, the words it went
  through (`Recreate…` → recreate, `Creating…` → create, `Starting…` → start, `Running` → unchanged). The
  services view asks once when it opens with containers present and again after every reload (`ctrl+r`, or the
  automatic one of IT4); one preview at a time, cancelled when the view is left, a late answer dropped, an
  error says nothing. The result is a banner (`◔ config changed — up will recreate web · create built, pulled
  · U up all`), a `→ recreate` tag on the rows, and it goes when the `up` has run. The re-run of a one-shot
  that already completed is not a change (`up` always runs it again). **A trap found on the real engine**:
  `compose.WithDryRun` together with `WithStreams` (what the TUI's `quiet()` uses) is silently not dry —
  `NewComposeService` re-wraps the original docker CLI for the streams and drops the dry-run client — so the
  first preview created the whole stack for real. The preview therefore builds its service without streams, and
  `TestPreviewChangesNothingOnTheRealEngine` (build tag `e2e`, needs a daemon) fails if that ever regresses (checked:
  it fails with `quiet()`).
* **Verification**: `plan_test.go` (open → plan → banner, tags, nothing to apply → nothing, no preview without
  containers or model, reload re-asks and leaving cancels, applying clears the plan, J10 `ctrl+r U` = 2, the
  one-shot re-run filter, goldens `services-config-changed-*`), `sdk/ops_test.go` (dry-run words → changes),
  the e2e guard above; on the real lab: edited `web` → `up will recreate web`, nothing else created.
* **Grid before → after**: 2 discoverability 4 → 4; 8 resilience 5 → 5. Σ 34.
* **Decision**: keep.

#### IT7 — jobs: declared jobs and one-shot services, their runs, `t` to run again

* **Gap**: run-to-completion work had no place in the TUI: a `jobs:` entry was invisible, a one-shot
  service that ended read as stopped, and a `compose run` left containers nobody could see or re-run.
* **Hypothesis**: a job is a row whose state is the state of its last run (never run / running /
  completed with its duration / failed with its exit code), with a key to run it again and the logs of that
  run one key away; exit 0 must read as success, never as an alert.
* **Change**: `Project.Jobs` (name, manual-only-off, cron schedules, image) from the model; the services
  table lists the jobs after the services (`1 run`, trigger `manual` / `cron 0 3 * * *` / `… (only)`), with
  `✓ completed (0) · 1.1s`, `✗ failed (2)`, `○ scheduled only`, `· never run`; a job card (trigger, image,
  the last five runs with their codes and durations); one-off `run` containers of a service sit under it
  (IT3). **`t`** runs the job (`docker compose -p lab run -T seed`: the adapter hands the sdk the CLI's own
  `materializeManualJob` — G25 —; the engine's jobs API first, the one-off fallback when the engine has none,
  as the CLI does; the run's output becomes operation events; a non-zero exit code is the operation's
  failure, with a banner `✗ run seed failed — seed exited with code 2 · l logs  t run`), or runs a one-shot
  service again by recreating it (`up -d --force-recreate migrate`); `t` on a service that keeps running
  says so, on `manual: false` says the job only runs on its schedule, and read-only refuses it. **`l` on a
  job** streams the last run's container straight from the engine (G27: the services' logs do not include
  one-off runs). Schedules are shown, never registered or edited by the TUI (decision H1).
* **Verification**: `jobs_test.go` (states from the last run, triggers and ordering, run adds a run and exit 0
  is no failure, a failing run with its code and banner, one-shot re-run command, what is refused, logs of the
  last run only, J9 = `enter G k k k t` = 6 on the lab); on the real engine (no jobs API, so the fallback):
  `t` on `seed` → `1 run`, `✓ completed (0) · 1.1s`, logs `seeding`/`seeded`.
* **Grid before → after**: 2 discoverability 4 → 4; 8 resilience 5 → 5 (jobs are explicit states, a failed run
  is an alert with its exit code). Σ 34.
* **Decision**: keep.

#### F4 summary

* **Journeys registered** (≤ 6 keys each, Σ ≤ 20): J1 start the stack `U` (1), J3 logs of three services
  `enter 1 3 8 l` (5), J4 restart `enter G r` (3), J6 clean up `ctrl+d y` (2) = **11**; J2 (diagnose) and J5
  (watch) are still in the backlog. Outside Σ, guarded by the same ≤ 6: J7 open a sibling project (6), J8 stop one
  service `enter G s` (3), J9 re-run a job `enter G k k k t` (6 on the lab), J10 apply a changed file `ctrl+r U` (2).
* **Scenarios of the human's list and where they are covered**: active/inactive projects and services (IT1, IT3);
  build/pull before `up` with progress and failures (IT1, IT5, IT5b); invalid compose files (IT4); repeated `up`
  with its converge summary (IT1); compose file changed while open (IT4 banner, IT6 preview); stopping a stack or
  services, from the list or the services (IT1, `ctrl+d` for down); orphans, crash loops, missing images, port
  conflicts, one-off runs, profiles (IT3, IT5b); jobs and one-shot services (IT7); build/pull options and several
  services at once (IT5 marks and the options dialog).
* **Grid**: 8 resilience 4 → 5 (the awkward states are explicit, recoverable and tested, on the real lab project);
  3 keystrokes: four of the six journeys registered, Σ 11. Σ **34**.
* **Real-engine findings that tests alone had not shown**: a list-level operation listed the containers of "no project"
  and made the engine look down (IT1); a dry-run that is not dry when combined with `WithStreams` created the stack
  for real (IT6, now guarded by an e2e test); an `up` of a project that holds a scheduled job fails on an engine
  without the jobs API ("scheduled jobs are not supported", shown as an explained failure; the lab keeps its
  scheduled job behind a profile); an `esc` followed at once by a letter reads as `alt+letter` (a terminal fact:
  tapes wait after `esc`).
* **Not done this round** (backlog): watch (J5), diagnose (J2), a containers drill-down, stats, exec,
  kill/rm/pause dialogs, schedule registration, `include`/`extends` change detection (G26).

#### F4 review round (independent reviewer, two high findings)

* **Global `--dry-run`**: with `docker compose --dry-run tui` the TUI's operations ran for real under a DRY-RUN
  badge: the same trap as the preview (`WithStreams` re-wraps the original docker CLI). A dry run now starts
  operations with no streams at all (no live job output then); `TestOperationsAreDryUnderAGlobalDryRun` (e2e) guards it.
* **Unbounded memory**: what a run printed accumulated in one resource's history (50 000 lines froze the UI for 14 s);
  output is now only its last line, a resource remembers the few words that tell what an `up` did, and an operation
  tracks at most 256 resources.
* An operation's badges are scoped to its project; jobs and orphans cannot be marked or be the target of
  `u`/`s`/`S`/`r`/`b` (they say what to use instead); everything that comes from a compose file or an error (excerpt,
  reasons, messages) is sanitised before it reaches the terminal (an excerpt with `ESC[2J` used to reach it);
  a question of Compose is shown at once but its answer keys wait (and it is red when it is about losing data),
  never replaces a dialog the user is reading (it gets its default answer) and closes the help; two operations that
  create or remove (`up`, `down`, `run`) no longer overlap on a project; the file baseline is taken at load time; a
  job stopped by a signal reads as stopped, like a service; `docker.sock` errors are not "registry unreachable".

### F5 (human feedback, task c907989a): complete coverage of the Compose CLI

The human wants to compare the three UX options on the same surface: every command and meaningful flag of
`docker compose`, with a key and the exact CLI shown, or a justified "not applicable". Plan (planner, same session as
F4): a generic catalog + palette + forms + output viewer + hand-off, rather than one bespoke screen per command.
Iterations: I0 matrix and guard, I1 generic Action and the `:` palette, I2 the classic command as a child process and
the output viewer (read commands), I3 flag forms and the disruptive verbs, I4 containers, describe and `!` (J2), I5
images and publishing, I6 hand-offs and files, I7 watch (J5), I8 stats and load options, I9 completion. Decisions
taken without the human: **H-F5-1** the matrix lives in a UX-neutral package so Deck and Cockpit can reuse it;
**H-F5-2** hand-off and the read commands re-invoke this binary (`os.Executable`) with the same endpoint, exactly like
the CLI's own shell-outs.

#### I0 — the coverage matrix and its guard

* **Gap**: nobody can tell what the TUI covers of the CLI, and the human has to compare three options.
* **Change**: `internal/tui/catalog` (types, `commands.go` with 44 rows and 216 flags read from
  `docs/reference`, a Markdown renderer) and `docs/tui/COVERAGE.md` generated from it, with the tests listed there.
  Every row is true today: what the TUI does now is ✔/◐, what comes next is ○ with its iteration.
* **Verify**: the catalog tests (reference completeness both ways, well-formedness, generated doc up to date); lint.
* **Grid**: documentation only; no change (Σ 34). **Decision**: keep, as the directive of the following iterations.

#### I1 — the command line `:`: every command, its flags, the exact CLI

* **Gap**: the single keys reach a dozen actions; nothing lists what the TUI can do, and nothing takes a flag
  (`restart --timeout 5`, `logs --since 10m`). Discoverability is capped at 4.
* **Hypothesis**: one generic entry point, driven by the matrix, makes every covered row reachable and discoverable,
  and every later iteration only has to flip a row to run from it.
* **Change**: `:` (or `ctrl+p`) opens a command line (`ui/cmdline.go`): a list of the commands filtered by what is typed
  (covered ones first, planned ones dimmed with their iteration), tab completes the command, then its flags, then the
  services, ↑/↓ choose, ↑ walks a history of 50, `enter` on a prefix completes instead of running something else. The
  line is parsed against the matrix (`catalog.Parse`: quotes, `--flag value`, `--flag=value`, `-t 5`, `--`; a flag that
  is not applicable or not yet available is refused with the reason and the classic command), and the exact CLI is shown
  under the input before anything runs. Without service names it acts on the marked services or the row, like the keys
  (`up` and `down` act on the project, like the command). `Action` carries `Flags` and `Args`, `CLI()` renders them, so
  the CLI shown is built from what runs; the SDK honours `restart --no-deps/--timeout`, `stop --timeout`,
  `start --wait/--wait-timeout`, `up --build/--no-build/--pull always`, `down --volumes/--remove-orphans` (through the
  confirmation dialog, red and armed with `--volumes`) and all of `logs` (`--since --until --tail --index --timestamps -f`;
  like the command it follows only with `-f`). `ls` and `ps` are the views. Read-only mode, an unreachable engine and
  the "one heavy operation per project" rule gate it like the keys. Typing `q` in it does not quit; a question of
  Compose that arrives while it is open replaces it (the answer keys wait for the delay, so typing does not answer it).
  What is previewed is what runs: one function (`refusal`) decides for the preview and for enter, the CLI is wrapped
  (never cut) and the end of what is typed stays visible; a command that does not fit the terminal is refused;
  `run` takes exactly one name and no flag; numbers are canonical (`010` is refused: pflag reads it as octal);
  `up --pull missing` (which overrides every pull_policy) is refused; `ls` and `ps` take no argument and `ps` needs an open project.
* **Verify**: unit tests for the tokenizer, the parser (errors with their reasons), the lookup and the match; 24 tests of the command line
  on the fake (flags reach the action and the CLI, defaults to marks, refusals, read-only, down confirmation, logs flags, completion, history,
  prompts); an SDK test that the flags reach the options; a test that every command the matrix calls covered runs from
  the command line; goldens of the list, a typed line and an error at 80×24, 120×30 and 200×50 (frame size, colour
  profiles and ASCII come with the scenarios). Real stack (lab project, tape `palette.tape`): `restart --timeout 2 web`
  restarted the container for real (exit 137, "restart web done in 2.3s"), `logs --tail 3 --timestamps web` showed
  timestamped lines, `restart --bogus` was refused with the list of flags, `down --volumes` opened the red dialog.
* **Bug the tests found**: `q` typed in the command line quit the program (the quit key was tested before the open line).
* **Grid before → after**: 2 discoverability 4 → 5 (one place lists everything, completes, explains why not, and shows
  the CLI); 3 keystrokes unchanged (J1–J6 unaffected, the footer gains `:`). Σ 34 → **35**.
* **Decision**: keep. Rows covered: restart/stop/start flags, logs flags, up/down flags already reachable, ls/ps views.

### F5-IM (human, task c907989a): the mouse

* **Gap** (human: "il me manque le support de la souris", for every proposed TUI): nothing can be clicked or scrolled; the
  people who reach for the mouse first (a footer keycap, a row, a dialog button, the wheel in the logs) cannot use the TUI.
* **Hypothesis**: if what is drawn says what a click on it does, the mouse is complete for free on every current and
  future screen, and it cannot bypass the gates if a click is only a way to press a key.
* **Change**: `ui/mouse.go` and the arguments of `ARCHITECTURE.md#mouse-zones`: Bubble Tea mouse mode on (`M` turns it off
  and shows `MOUSE OFF`, which gives the terminal its native selection back); clickable: footer keycaps, the keycaps of the
  alert banner, rows of the projects and services tables (a double click opens / shows the logs), the mark gutter, the
  breadcrumbs, the buttons of the dialogs (toggles, confirm, cancel), the suggestions of the command line, the rows of
  the file picker and its "open this directory"; the wheel scrolls lists, logs, help and suggestions; a click outside a box closes it.
  The footer is clickable while a box is open. Table headers and tabs: nothing to click yet (no sort, no tabs); the
  zone mechanism takes them when they exist. Planner decision changed: the plan threaded a region accumulator through
  every renderer; zones inside the drawn text do the same with one wrapper and cannot drift from the drawing.
* **Verify**: unit tests (frame shown has no marker and the same cells as the zoned one at 80×24, 120×30, 200×50 and with
  box overlays; every zone is inside the frame and on what it names; zones follow a resize; the key synthesised for a keycap
  is the key of the binding; every footer keycap presses the binding it shows); model tests (keycap = key, rows, double
  click with a fake clock, gutter, crumbs, wheel in lists/logs/help/suggestions, outside click, dialog buttons incl. the
  unarmed `y`, suggestions, picker rows, `M`, a terminal too small); the **read-only sweep** (click and double-click on
  every zone of projects, services, marked, help, command line, logs and the browser at 80×24 and 200×50 starts nothing)
  with its non-vacuous twin; teatest on the real program at 80×24 and 200×50 (the program asks for the mouse, a click
  restarts the clicked service, motion and release are ignored, a resize in the middle). Goldens of a selected row and of
  a dialog after clicks at both sizes. VHS cannot send mouse events (its tapes are keyboard only), so the evidence on a real
  stack is the built binary run in a pseudo-terminal that sends real xterm SGR mouse reports (80×24 and 200×50, lab
  project): two quick clicks open the project, a click selects a service, the wheel moves three rows, a click on the
  `restart` keycap runs the key's code path on the selected row (it said "seed is a job" for a job, as `r` does), a click
  outside the help closes it, `M` shows `MOUSE OFF` and the next click does nothing. The keyboard tapes are unchanged.
* **Grid before → after**: 2 discoverability 5 → 5 (the keycaps become buttons; unchanged score), 3 keystrokes: the
  mouse journeys are 1 click per key. No criterion is worse (6 safety: the sweep proves the gates hold). Σ 35 → **35**.
  The change is kept on the human's request, not on the grid: the grid has no criterion for pointing devices.
* **Review (round 1) found**: text from outside could forge a zone and reach the terminal raw (an ESC in an image name of a
  compose file, in a path, in a file name; the raw-ESC leak predates the mouse, the forged zone did not): fixed with a
  per-process marker tag and `onlyColours` on every frame (test over every string field); a banner button acted on the
  cursor row instead of the service it names (it now selects that service, and refuses with marks); only the selected row
  was clickable on its whole width.
* **Decision**: keep. Not done: drag (nothing to drag), right click, horizontal wheel.
