# Deck architecture (UX A)

`docker compose tui` is one cobra command (`cmd/compose/tui.go`, the only file
outside `internal/tui` and the docs) that resolves the project like every
other command, builds an SDK-backed client and runs the Bubble Tea program.

```text
cmd/compose/tui.go      adapter: TTY check, projectOrName, ansi/NO_COLOR, backend factory
internal/tui/
  client/               Client interface + domain types (no pkg/api import), ServiceState
  client/sdk/           real client over api.Compose (the only importer of pkg/api)
  client/fake/          scriptable fake + the 8-service `shop` fixture
  logbuf/               per-service ring buffers, merged tail, line sanitiser
  theme/                the only place that builds colours: palette, pens, glyph sets
  *.go                  Model/Update/View, pumps, supervisor, keymap
```

## Rules

* **Elm.** `Update` is a pure function of (model, message): no I/O, no clock
  (time comes in messages), no goroutines. Side effects are `tea.Cmd`s built in
  `cmds.go`.
* **One seam.** The UI only knows `client.Client`. Every screen is tested with
  the fake, with no daemon (`golden_test.go`, `update_test.go`).
* **No render storms.** Engine events, log lines and operation progress go
  through a `pump`: the producer pushes without blocking (oldest item dropped
  and counted when full), the model receives one batch per window (logs 50 ms,
  events 100 ms, ops 100 ms). Container state is reconciled with `Ps` 300 ms
  after the last state-changing event.
* **Bounded memory.** 2 000 lines per service (a chatty service cannot evict a
  quiet one), 4 KiB per line, 200 activity entries, 4 096 items per pump.
* **No leaks.** Goroutines start only from Cmds through the `supervisor`;
  `Run` cancels it and waits (3 s cap) before returning. `goleak` guards the
  pump, supervisor, fake and sdk tests.
* **Streams re-arm.** `Logs` and `Events` end by themselves (G5, G10); the
  model re-subscribes with exponential backoff (1→10 s) and a new generation
  number, so late messages of a superseded stream are ignored.
* **Mutations get their own backend** (G4) so that progress events belong to
  one operation. The prompt is bridged to "refuse" until the confirm dialog
  exists; streams are discarded; logrus is captured.
* **Terminal.** The frame goes to stdout (it must be a TTY, as must stdin);
  diagnostics go to stderr after the TUI exits. Colour is dropped for
  `--ansi never`, `COMPOSE_ANSI=never` or `NO_COLOR`
  (`tea.WithColorProfile(colorprofile.Ascii)`: bold/reverse/faint stay), and
  glyphs/borders fall back to ASCII on a non-UTF-8 locale.

## Look

`theme` holds the Cockpit palette as semantic tokens (dark and light), the
roles (`Fg`, `Sub`, `Muted`, `Accent`, `OK`, `Warn`, `Err`…) and the surfaces
text sits on (`Plain`, `Focus`, `Raised`, `Key`, `Danger`, `Caution`, `Good`,
`AccentFill`). Views never build a colour: they ask the pen of a surface to
paint a string with a role (`m.th.On(theme.Raised).Bold(theme.Err, "…")`).
Segments are flat and each starts from a reset, so a filled area (banner,
selected row, modal) is painted without holes only if every segment and every
padding space goes through that area's pen (`Pen.Pad`/`Pen.Sp`). Without
colour the same cues are attributes and glyphs (reverse, faint, heavy border,
`[Logs]`), and in ASCII mode the chrome is ASCII only.

`widgets.go` holds the few primitives: `panel` (titled border, exactly w×h),
`hints` (keycap footer, whole hints only), pills, coloured log rows. `view.go`
lays out the dashboard (services panel sized to its rows, the cards of the
selected service and of the project, logs, Activity sized to its entries; a
compact layout below 120×30) and `cards.go` draws the cards. Behind a modal the
base screen is rendered from a copy of the model with the dimmed theme, which
keeps `View` pure.

Colour screenshots: `docs/tui/tapes/shots.sh` (VHS) renders every screen from
`TestShots` (`TUI_SHOTS=<dir>`); `visual.tape` records the real stack.

## Screens and sessions

The model has three screens: the **dashboard** of one project, the
**projects** list (engine projects through SDK `List`, the working directory's
Compose file first, "Open a Compose file…") and a small **file browser**. They
are reached through `client.Hub`, which the adapter implements over the SDK and
the local disk. Opening a project builds its `client.Client` and starts a
*session*: a child supervisor, fresh state, new stream generations (the late
messages of the previous project are ignored) and a ping. The previous
session's goroutines are stopped in a Cmd. A project that resolves from the
directory or from `-f`/`-p` opens straight on its dashboard; with none, the TUI
starts on the list.

The browser is the Bubbles file picker in a panel (`browser.go`), themed by
`theme.Styles.Picker`. It reads the disk itself; around it Deck adds
navigation to anywhere (`backspace` up to the root and then the *places*, `~`
home, `/` a typed path, `tab` the places: start directory, home, roots/drives and
the directory of each engine project), `o` to open the Compose file of the
directory on screen and `.` for hidden files. `client.Hub` (`Browse`, `Discover`,
`Home`, `Roots`) is the seam for typed paths and for checking a directory before
the picker enters it (the component ignores read errors). The component's
limits and our workarounds are listed in ITERATIONS.md (H2).

Every screen has a contextual footer built from the key bindings (as many
hints as fit the width, by priority) and `?` opens a help generated from the
same bindings, so help and behaviour cannot drift.

## Layout

| Terminal | Layout |
|----------|--------|
| < 80×24 | "terminal too small" screen |
| < 120 cols or < 30 rows | compact: Services (25 cols) + Logs, one status line |
| 120–179 cols | normal: wider Services (state, replicas, ports) + Logs + Activity |
| ≥ 180 cols | wide: same, more room for service columns |

## Removal

Delete `internal/tui/`, `cmd/compose/tui.go`, the `tuiCommand(...)` line in
`RootCommand`, `docs/reference/*tui*`, then `go mod tidy` and `make docs`.
