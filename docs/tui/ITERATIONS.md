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
