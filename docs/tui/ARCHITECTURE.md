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
Services; the Bubbles `filepicker` lists and moves, see ITERATIONS F3 for what it cannot
do and how it is wrapped; `go-humanize` comes with it), which replaces itself with Services when a project is opened (it then joins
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

## Design system

One token set in `ui/theme`; every view is built from the widgets in `ui/widgets.go`.

| Token | Dark | Light | Used for |
|---|---|---|---|
| Fg / Sub / Muted / Faint | `#E6EDF3` / `#A3AEBB` / `#6E7681` / `#30363D` | `#1F2328` / `#4B5563` / `#8C959F` / `#D8DEE4` | text, secondary, labels, separators |
| Accent / FocusBg | `#4C8DFF` / `#172540` | `#1D63ED` / `#E3EDFF` | logo pill, focus border, selected row, compose files |
| OK / Warn / Err | `#56D364` / `#E3B341` / `#FF7B72` | `#1A7F37` / `#9A6700` / `#CF222E` | status glyphs and text |
| OKBg / WarnBg / ErrBg | `#12321C` / `#3A2E12` / `#3A1D21` | `#DAFBE1` / `#FFF8C5` / `#FFEBE9` | pills and the alert row |
| KeyBg | `#262C36` | `#EAEEF2` | keycaps |
| Svc[8] | `#79C0FF #F778BA #D2A8FF #56D4DD #FFA657 #A5D6A7 #FFD580 #B4A7FF` | `#0969DA #BF3989 #8250DF #1B7C83 #BC4C00 #2F7D32 #9A6700 #6639BA` | service names (table, logs prefix) |

Components: `box` (rounded, title and right title in the top border, one cell of padding),
`pill`, `keycap`, `banner` (alert row), `fieldLines` (aligned label/value of the cards),
`stateBar` (share of states), `lr`, `joinCols`. Every widget returns lines of exactly the
asked width, and the screen is exactly `h` lines of `w` cells at any size (tested).

Breakpoints: below 80×24 the "too small" screen; compact below 120×30 (one box per view);
wide from 120×30 (`layout.splitBody`): hero cards (projects only), table box + card side
by side (the card is 2/5 of the width, 44–76 cells), a panel under them. Boxes are as
high as their content, so a short list never draws a big empty box. The table and the
cursor arithmetic read the same `layout`.

The palette is written in hex; Lip Gloss and Bubble Tea downsample to the terminal's
profile. What stays when colour does not:

| Profile | Colour | Surfaces | What still carries the meaning |
|---|---|---|---|
| TrueColor | hex | hex | everything |
| ANSI256 / ANSI | nearest | nearest; subtle ones may collapse | `▸` marker + bold selection, `▌ ✗` alert, keycap padding, glyph + text for every state |
| `NO_COLOR` | none | none | bold/faint, `▸`, keycaps as `<k>`, pills as `[READ-ONLY]` |
| non-UTF-8 locale | any | any | ASCII glyph set (`+-|` borders, `>` crumbs, `*` logo) |
| not a TTY | none | none | the command refuses (exit 1) |

`TestDegradation` writes every screen through `colorprofile` for each profile and checks
the text is identical and that no colour or escape is left where there must be none.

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

## Mouse: zones

Bubble Tea's mouse mode (`MouseModeCellMotion`, on by default, `M` toggles it) only gives cells; what is at a cell is
known only by what drew it, so widgets **draw what is clickable with what it does**:

* `m.zone(id, text)` wraps a drawn text in a pair of zero-width markers (an APC sequence: `ESC _ zs<id> ESC \` …
  `ESC _ ze ESC \`). The frame that is shown has none (`render`: `zones` off); a click re-composes the frame once with
  `zones` on (`regions()`) and `scanZones` turns it into rectangles (cell columns measured with `ansi.StringWidth`, so
  wide runes, ASCII chrome and every layout, terminal size and resize agree with what is drawn: there is no second
  layout to keep in step). Nothing is stored in the model between frames.
* Zone ids say what to do: `k:<key>` press that key, `r:<list>:<i>` a row (`p` projects, `s` services, `c` suggestions of
  the command line, `f` rows of the file picker), `g:<i>` the gutter of a service (select and mark), `c:<depth>` a
  breadcrumb (go back until the stack is that deep), `n` a box (a click inside a box that hits nothing is not a click
  outside it).
* The narrowest zone under the pointer wins (a gutter inside a row). A click outside the box of an open help, dialog or
  command line closes it, like `esc`.
* **A click never calls an action: it presses the key** (`handleKey(synthKey(…))`), moves a cursor, or pops the stack
  with `esc`. So the gates are the keyboard's: read-only, engine unreachable, one heavy operation per project, the armed
  delay of a dialog that deletes data, the refusals of the command line. A test sweeps every zone of every screen in
  read-only mode, once and twice, and fails if anything starts or opens a dialog.
* Double click (two clicks on the same zone within 400 ms, by the injected clock) = the default key of the row:
  `enter` for a project, a suggestion or a directory, `l` (logs) for a service. The wheel moves three rows of what is
  of the current screen, wherever the pointer is (list, logs, help, suggestions; nothing in a dialog). Motion, release and the other buttons are ignored; the
  keyboard is unchanged.
* **Text from outside cannot forge a zone nor reach the terminal.** Compose files, image and path names, file names and
  engine strings can hold any byte, and only some of them were sanitised on the way in. So (1) the markers carry a random
  per-process tag: text cannot contain a valid one; (2) the frame that is shown goes through `onlyColours`, which keeps
  text and SGR colours (`ESC [ digits ; : m`) and drops every other control or escape sequence (cursor moves, screen
  clears, titles, APC/OSC/DCS, 8-bit C1); (3) the file picker's rows go through it too. A test appends such a string
  (forged zone, `ESC[2J`, a window title) to every string of the project, the stacks, the containers, the engine and the
  plan, at three sizes, over the screens and boxes, and checks both.
* A banner button about a service (`t:<i>:<key>`) first puts the cursor on that service; with marks it refuses, because the
  keys act on the marks.
* The footer keeps its zones while a box is open (a dimmed screen has none): the keycaps of a dialog are its buttons.
* New screens get the mouse by drawing their keycaps and rows through `m.zone` / `tableZones`; there is no other step.
