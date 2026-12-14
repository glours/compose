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
