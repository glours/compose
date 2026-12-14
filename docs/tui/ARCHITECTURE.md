# Compose TUI — UX B "Navigator": architecture

Status: implemented on `feat/tui-navigator`. Command: `docker compose tui`.
Source of truth for the UX: [UX_PROPOSALS.md §3](UX_PROPOSALS.md) plus the shared
design system (§1). This page records the decisions taken while building it.

## Constraints

Compose is a black box. The TUI lives in `internal/tui/…`, plus one adapter file
(`cmd/compose/tui.go`), one `AddCommand` line, `go.mod`/`go.sum` and the generated
reference docs. It drives Compose only through `pkg/api` (and the Engine client the
existing commands already use). Whatever the SDK does not offer is recorded in
[GAPS.md](GAPS.md).

## Layout

```text
internal/tui/
  run.go                 Options, Run(): TTY guard, logrus redirect, tea.Program
  composeclient/         ComposeClient interface + domain types (stdlib only)
    sdk/                 real implementation (pkg/api + Engine client)
    fake/                deterministic in-memory implementation (tests, demos)
  stream/                Batcher[T]: coalesces a channel into rate-limited batches
  logbuf/                bounded ring buffer of log lines
  ui/                    Bubble Tea model, views, keymap, layout
    theme/               colour tokens, glyph sets, status vocabulary
  testdata/shop/         "shop-lite" fixture (8 services) used by VHS tapes
  tapes/                 VHS tapes
cmd/compose/tui.go       cobra adapter (resolves the project like every command)
```

`ui` never imports Compose: it only sees `composeclient` types, so every screen is
testable without a daemon (`fake`). `internal/**` may not import `cmd/**` (depguard),
so the adapter injects everything it needs through `sdk.Config`.

## Elm discipline

* `Update` is pure: it returns a new `Model` and `tea.Cmd`s. Client calls, timers,
  cancellation and prompt replies are `tea.Cmd`s.
* Streams (engine events, logs, operation progress) are owned by a subscription
  registry that is **not** part of the model value. A model stores only a generation
  number; every stream message carries its generation and stale ones are dropped.
  The registry is only touched from `tea.Cmd`s.
* One documented exception: `*logbuf.Ring` is mutated in `Update` (bounded, O(1)).
* Stream → message path: producer goroutine → `stream.Batcher` (interval + max size,
  drop-oldest with a dropped counter) → a "wait" `tea.Cmd` that returns one batch
  message and is re-armed by `Update`. Engine events are batched every 100 ms, log
  lines every 50 ms (max 2 000 per batch). Container state is reconciled with a
  debounced `Ps` (≥ 300 ms after the last event), so event storms cost one call.
* Mutations: each operation gets its **own** `api.Compose` (own `EventProcessor`,
  prompt bridge and output sinks) because `EventProcessor.On` has no operation
  identity (G4) and the default prompt writes to stdout (G7).
* Exit: `tea.Quit` cancels the root context; producers close their channels; the
  registry waits for every pump. Tests use `goleak`.

## Views and navigation

The program **always starts on Projects** (the working directory's project, when
there is one, is pinned first, tagged `(cwd)` and preselected, but never opened on its
own). Projects → Services → Logs, plus the directory browser (`o`, from Projects or
Services), which replaces itself with Services when a project is opened (it then joins
the list tagged `(opened)`). The view history is a stack; breadcrumbs render it in the
bottom border of the frame; `esc` pops.

Screen, top to bottom, from one `layout()` used by rendering and cursor arithmetic:
header (1 row: context left, engine and badges right, never cut), framed body (the
projects list has a details box under it from 26 body rows), flash (1 row, always
reserved) and the keycap footer (1–3 rows, wrapped, never cut). `bindings` (`keys.go`)
is the single source of dispatch, footer and the `?` help overlay. Later iterations add Containers, Describe, resources, events, watch
and the `:` command line (see [ITERATIONS.md](ITERATIONS.md)).

## Keymap decision: J3 fixed (7 → 6 keystrokes)

UX_PROPOSALS §3 counted J3 (logs of `api`, `db`, `worker`) at 7, over the budget N = 6.
Fix: **`space` marks the row *and* moves the cursor down** (k9s does the same; the
cursor stays on the last row), and **`l` follows the marked set**, or the cursor row
when nothing is marked.

Since the program starts on the list, every service-level journey pays one `enter`
(J4 = `enter G r` = 3). J3 is re-planned for this (decision D1 of
[ITERATIONS.md](ITERATIONS.md)): `1`–`9` toggle the mark of the Nth visible row, so J3
= `enter` `1` `3` `8` `l` = 5; the table below is the pre-feedback design.

J3 on the fixture: `space`(api→cache) `j`(→db) `space`(db→mail) `G`(→worker) `space`
`l` = **6**.

| Journey | Keys | Count |
|---------|------|------:|
| J1 Start | `U` | 1 |
| J2 Unhealthy | `!` `d` | 2 |
| J3 Logs of 3 | `space` `j` `space` `G` `space` `l` | 6 |
| J4 Restart | `enter` `G` `r` | 3 |
| J5 Watch | `W` | 1 |
| J6 Clean up | `ctrl+d` `y` | 2 |
| **Σ** | | **15** (≤ 20, worst 6 ≤ 6) |

The journeys are enforced by teatest scripts in `internal/tui/ui` (`TestJourney*`,
`TestJourneyBudget`).

## Degradation

* Not a TTY (stdin or stdout): exit 1 with a message pointing to `ps`, `logs -f`,
  `events --json`; nothing is rendered.
* `NO_COLOR`/`--ansi never`: no colour; the selected row is bold with the `▸` marker,
  headers bold, keycaps as `<key>`, state is always glyph + text.
* Light/dark: `tea.BackgroundColorMsg`; dark assumed until answered.
* ASCII glyph set when the locale is not UTF-8.
* Below 80×24: a "terminal too small" screen. Hot resize recomputes the layout.
* `--read-only`: mutating keys are ignored and hidden from the legend.
* Engine lost: banner + stale stamp, mutating keys disabled, events re-subscribed.
* Rendering goes to stdout (alt screen), as Bubble Tea does; refusals and fatal errors
  go to stderr.
