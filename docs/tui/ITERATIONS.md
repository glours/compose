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
label-only fallback), service list with live status from the events stream
(`Ps` reconciled 300 ms after events), merged log panel with per-service
filter (mark with `space`), `r` restart with the CLI equivalent in the
activity line, engine-down screen with retry, compact/normal/wide layouts,
too-small screen, ASCII/NO_COLOR degradation, non-TTY refusal.

Not scored numerically yet (harness comes with I0). Known state per journey:

| Journey | Keys | State |
|---------|------|-------|
| J1 start | `U` (1) | not implemented |
| J2 unhealthy | `!` (1) | not implemented |
| J3 logs of 3 | `space j j space G space` (6) | works; at 80×24 long log lines truncate |
| J4 restart | `G r` (2) | works |
| J5 watch | `W` (1) | not implemented |
| J6 clean up | `D y` (2) | not implemented |

## Backlog (ordered by value against the grid)

Criterion 3 gates the rest: it needs every journey done within N.

| Id | Iteration | Criteria moved |
|----|-----------|----------------|
| I0 | Scoring harness `score_test.go` | all (measurement) |
| I1 | J1 `U` up with CLI defaults, per-row progress | 3, 2 |
| I2 | J6 `D` down: confirm dialog with exact command, opt-in volumes, armed delay | 6, 3 |
| I3 | J2 `!` next problem + Health tab (Engine inspect, depends_on, recent errors) | 3, 4 |
| I4 | J5 `W` watch (detached up, separate context, `#watch` parsing) | 3 |
| I5 | Resilience: ping loop, stale banner, mutating keys disabled | 8 |
| I6 | Theme: light/dark, 16 colours, NO_COLOR goldens | 7 |
| I7 | `?` help overlay from the keymap | 2 |
| I8 | Missing project / label-only banner, disabled actions | 8 |
| I9 | `--read-only` | 6 |
| I10 | Performance at 60 containers, 2 000 lines/s | 5 |
| I11 | Containers [2] / Resources [3] panels, stats columns | 4 (fidelity) |
| I12 | More verbs: stop/start, recreate, rebuild, open port, shell | — |

## Log
