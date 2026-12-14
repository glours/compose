# Compose TUI — Phase 2: three UX proposals

Status: **awaiting the human's choice of UX.** Nothing is implemented. Phase 3
(architecture and implementation plan) starts only after a UX is picked.

Input: [RESEARCH.md](RESEARCH.md), plus a survey of the Compose SDK done for
this document. That survey was a static reading of `pkg/api`, `pkg/compose`,
`internal/*` and `cmd/compose`. File:line references are given inline where
a claim depends on them. Nothing was run against a live engine. Where this document
says "verified", it means verified by reading the code.

## TL;DR

| | **A · Deck** | **B · Navigator** | **C · Cockpit** |
|---|---|---|---|
| Model | Multi-panel dashboard (lazydocker family) | Resource browser with a `:` command line (k9s family) | Inner-loop cockpit: log canvas, service strip, activity timeline |
| Interaction | Select an object, then a verb | Command line, drill-down, verb | Verb, then target (`r` → which service?) |
| Persona | Developer keeping a dashboard open all day | Platform engineer juggling many projects | App developer in the edit → watch → logs loop |
| Keystrokes, J1–J6 (Σ / worst journey) | 13 / 6 | 15 / 7 ✗ (J3 over budget) | **10 / 3** |
| Score (out of 40, §5) | 28 | 31 | **33** |
| Effort | L | L | **M** |

**Recommendation: C · Cockpit.** It has the lowest keystroke cost, and it
works best at 80×24. It is also the only proposal centred on what Compose
does that lazydocker and k9s don't: watch, healthchecks with dependencies, and
build progress. It extends the attached `docker compose up` session (logs plus
the `w`/`d` keyboard menu) instead of cloning an existing tool.

It also borrows two cheap patterns from the others: B's `ctrl+p` palette and
A's tabs, which appear inside C's focus card. These are additions to C, not a
hybrid of the three.

Main trade-off: C is weaker than A for an ambient "everything at a glance"
dashboard. Its default "all services" log stream is also the heaviest
workload of the three proposals. The risks and mitigations are in
[§4](#4-ux-c--cockpit--the-inner-loop-centred-on-up-watch-and-logs).

**Decisions needed from the human** are listed in [§7](#7-decisions-requested).

---

## 1. Ground rules shared by all three proposals

### 1.1 Command name

Recommended: **`docker compose tui`**, with the Short description
"Interactive terminal UI for the project (experimental)".

| Candidate | Verdict |
|-----------|---------|
| `tui` | **Chosen.** Neutral across the three UXs, explicit, short, and it collides with nothing. |
| `dashboard` | Rejected. Docker Desktop's GUI is already called the Dashboard. |
| `ui` | Rejected. Too easily read as "open the Desktop GUI". |
| `top` | Taken (`compose top`). |
| `console` | Rejected. Suggests `exec`/`attach`. |
| `deck`, `cockpit`, `nav` | Rejected for the command. They fit one UX only. Keep them as internal UX names. |

### 1.2 Scope and non-goals

* One project per session. The project is resolved exactly like every other
  command: `-f`, `-p`, `--project-directory`, `--profile`, `--env-file`,
  `.env`, `COMPOSE_*`, and the label-only fallback when there is no file. B
  additionally lists other projects.
* Non-goals for v1:
  * editing compose files;
  * swarm and remote stacks;
  * a plugin system;
  * user themes and keymap files;
  * `publish`, `bridge`, `commit`, `export`, `cp`;
  * job runs (`run` of jobs);
  * replacing the classic commands in scripts.

### 1.3 Architecture envelope (proposal, confirmed in phase 3)

The plan has to satisfy the black-box constraint, and phase 3 will turn it
into a plan.

* **Layout:** all logic lives in `internal/tui/…`. One new file,
  `cmd/compose/tui.go`, holds the cobra command and a ~50-line adapter. One
  line is added to the `AddCommand` list in `RootCommand`:
  `tuiCommand(&opts, dockerCli, backendOptions),`.
  * **Removal** means deleting `internal/tui/`, deleting
    `cmd/compose/tui.go`, removing that one line, and running `go mod tidy`.
  * **Generated reference docs:** like every command, `tui` gets generated
    reference pages (`docs/reference/compose_tui.md`,
    `docs/reference/docker_compose_tui.yaml`, and a row in `compose.md`),
    and the `docs-validate` CI check enforces them. Adding or removing the
    command therefore also means running `make docs`.
  * **Why the adapter sits in package `compose` and not in
    `cmd/compose/tui/`:** project resolution uses `ProjectOptions.ToProject`
    and `projectOrName` (cmd/compose/compose.go:304, 458).
    * Their signatures use unexported types, so a sub-package can't call
      them.
    * `cmd/compose` importing a sub-package that imports `cmd/compose` back
      would be an import cycle.
    * Re-implementing resolution inside `internal/tui` would drift from the
      other commands (`.env`, `COMPOSE_FILE`, label-only fallback).
    * The new file modifies no existing command.
* **Reads:**
  * One long-lived `api.Compose` from `compose.NewComposeService` serves
    `Ps`, `Events`, `Logs`, `List`, `Images`, `Volumes` and `Top`.
  * Data that is missing from the SDK comes from the Engine through
    `dockerCli.Client()`: stats, health probe logs, OOM state and networks.
    The existing commands use that same data source.
* **Mutations:**
  * Each operation gets **its own** `api.Compose` with its own
    `WithEventProcessor`. The reason: `EventProcessor.On` carries no
    operation identity (pkg/api/event.go:122-131), so events of concurrent
    operations would otherwise mix.
  * `WithPrompt` is bridged to the TUI's confirm dialog. Without it, the
    default prompt prints to `os.Stdout` (pkg/compose/compose.go:86-92),
    which would corrupt the screen.
  * `WithStreams` captures the CLI streams. `logrus` output is redirected to
    an in-app message log, because 74 call sites in the library log to
    stderr.
  * Build runs with `BuildOptions.Out` set and `Progress: "plain"`, as
    `watch` already does.
* **Terminal handover:** shells (`e`) release the terminal through
  `tea.Exec`. Phase 3 decides whether they run the SDK `Exec` or a
  `docker compose exec` subprocess.

### 1.4 Stack

Recommended stack:
* **Bubble Tea v2** (`charm.land/bubbletea/v2`, v2.3.0).
* **Bubbles v2** and **Lip Gloss v2**.
* **teatest v2**, pinned, because it is `x/exp` (see RESEARCH §15).
* **VHS** for demos and `.ascii` goldens.

Why v2 over v1:
* v2 is the current major. The v1 line only shows v1.3.x patch releases
  (v1.3.11, 2026-11-30); we found no official maintenance-only statement.
* `View` fields make alt-screen and mouse mode plain model state. That is
  needed for mouse release and for a possible inline mode.
* It detects the terminal background asynchronously (`BackgroundColorMsg`)
  and downsamples colour profiles natively, which covers light/dark and
  `NO_COLOR`.
* Synchronized output and the ncurses-style renderer keep chatty logs
  flicker-free.
* Its `go 1.26.0` requirement fits Compose's `go 1.26.11`.

What we don't take in v1:
* **Glamour.** It pulls chroma, goldmark, bluemonday and x/image (V, .mod
  files), and v1 has no markdown to render. Help is generated from the key
  bindings.
* **Huh.** Its value is the accessible mode, which an alt-screen TUI can't
  really deliver. Confirm dialogs are about 100 lines with Bubbles. We will
  revisit Huh if we add a form flow, for example a "new project" wizard.
* **Harmonica.** It comes in transitively with Bubbles. Use it only to ease
  progress bars.

### 1.5 Evaluation fixture and journeys

Fixture project `shop`, with eight services in this display order:

| # | Service | Notes |
|---|---------|-------|
| 1 | `api` | built from `./api`; healthcheck `curl -fsS localhost:8080/health`; `develop.watch`: sync `./api`, rebuild on `go.mod` |
| 2 | `cache` | `redis:7`; healthcheck |
| 3 | `db` | `postgres:17`; healthcheck; volume `shop_dbdata` |
| 4 | `mail` | `mailpit`; no healthcheck |
| 5 | `proxy` | `traefik:v3`; healthcheck; ports 80/443 |
| 6 | `queue` | `rabbitmq:4-management`; healthcheck; volume `shop_queuedata` |
| 7 | `web` | built from `./web`; healthcheck; `develop.watch`: sync `./web/src` |
| 8 | `worker` | 2 replicas; no healthcheck; chatty logs |

The brief lists **six** journeys while saying "five". We keep all six instead
of dropping one silently:

| Id | Journey | Start state | Done when |
|----|---------|-------------|-----------|
| J1 | Start the stack | Project down | `up` is issued and per-service progress is visible |
| J2 | Understand why a service is unhealthy | Stack up, `api` unhealthy | The failing probe output **and** api's recent errors are on screen |
| J3 | Follow logs of N services | Stack up | Logs of `api`, `db`, `worker` (N = 3) are interleaved and following |
| J4 | Restart a service | Stack up | `restart worker` is issued and its progress is visible |
| J5 | Watch mode during dev | Stack up, watch off | Watch is on, and sync/rebuild events are visible as they happen |
| J6 | Clean up | Stack up | `down` (volumes kept) is issued after confirmation |

### 1.6 Keystroke budget **N** (exit criterion)

**N = 6 keystrokes per journey on the fixture, and at most 20 for J1–J6
combined.**

The UX chosen in phase 3 must pass all six journeys within that budget, as
`teatest` scripts that stay in the test suite as regression guards. A
proposal whose design already exceeds N is flagged ✗.

Counting rules:
1. Counting starts at the first frame after `docker compose tui`. The shell
   command itself is not counted.
2. Every key press is 1, including `enter`, `esc` and each typed character.
   A chord such as `ctrl+d` is 1. A mouse click is 1.
3. Counting stops when the "done when" condition is on screen. For an action,
   that means issued with progress visible, not completed.
4. Default configuration, default cursor position (first service), no prior
   session state.
5. Scale (50+ services) is judged by criterion 5 of the grid, not by N. Where
   a design uses a fixture-only shortcut (digit keys, `G` for the last row),
   the per-UX table also gives the general cost.

Why 6: the research shows that a 2-key grammar (a target and a verb, or a
verb and a target) plus a confirmation covers every single-target journey
in 3 keys. J3 needs three targets, so 6 leaves room for one target-selection
keystroke each plus mode keys. Above 6, users reach for the classic CLI
instead (I).

### 1.7 Scoring grid (8 criteria, 0–5 each, 40 max)

| # | Criterion | How it is measured | 5 | 3 | 0 |
|---|-----------|--------------------|---|---|---|
| 1 | **Time to first useful screen** | Wall time from exec to the first frame that shows every service with its state (fixture, local engine) | ≤ 300 ms, never blank: a skeleton from the model first, then states stream in | ≤ 1 s | > 3 s, or blocks on slow calls (stats, images) |
| 2 | **Discoverability without docs** | Hallway test: 3 Compose users new to the TUI attempt J1–J6 with no docs | All six by every user, from on-screen cues alone | ≥ 4 journeys; `?` needed | Docs needed for most journeys |
| 3 | **Keystrokes for the journeys** | Counted per §1.6 | Σ ≤ 12 and every journey ≤ 3 | Σ ≤ 20 and every journey ≤ 6 (budget met); 4 = Σ ≤ 16 | Budget exceeded on two or more journeys (1 = on one journey) |
| 4 | **Density vs overload** | Review of the 80×24 and 200×50 screens | Each journey's information fits one 80×24 screen with no truncated state, and 200×50 adds information rather than chrome | One extra view switch needed at 80×24 | State truncated, or more than 2 competing focal points |
| 5 | **Responsiveness with 50+ containers and chatty logs** | Fixture scaled to 60 containers plus a 2 000 lines/s log generator | Key-to-frame p95 < 50 ms, < 1 CPU core, memory bounded by caps | p95 < 150 ms | Input lag > 500 ms, or unbounded memory |
| 6 | **Destructive-action safety** | Review of the keymap and dialogs | No data loss reachable with one unmodified key; keys graded by reversibility; blast-radius confirm with the exact command; volume deletion opt-in with an armed delay; `--read-only` | Confirm dialogs, but generic | Any destructive action without confirmation |
| 7 | **Visual consistency** | Review across views and themes | One token set (colour, glyph, spacing); same key = same verb in every view; correct in dark, light, `NO_COLOR` and 16 colours | Minor per-view drift | Ad hoc styling |
| 8 | **Resilience** | Four scripted scenarios: daemon stopped mid-session, service crash loop, project deleted under the TUI (`down` from another shell + compose file removed), resize to 80×24 and back | All four show an explicit state, don't crash, and recover automatically | Two of four | Crash or hang in any |

### 1.8 Shared design system

The same design system applies to all three proposals, so the choice of UX is
about the interaction model, not the styling.

**Status vocabulary.** Glyph and text always come together, so colour is
never the only signal (colour-blind and `NO_COLOR` users):

| State | Glyph | ASCII fallback | Colour token |
|-------|-------|----------------|--------------|
| healthy | `✔` | `+` | ok |
| running (no healthcheck) | `●` | `*` | ok |
| starting / health starting | `◔` | `~` | warn |
| restarting | `↻` | `@` | warn |
| unhealthy / exited ≠ 0 / failed op | `✗` | `x` | error |
| exited 0 / stopped | `■` | `#` | muted |
| paused | `‖` | `=` | muted |
| not created | `·` | `.` | muted |

**Colour tokens:**
* Roles: `ok`, `warn`, `error`, `muted`, `accent` (focus and selection), and
  8 stable `service-N` hues for log prefixes, assigned by service order.
* Each role has a dark and a light value, picked with Lip Gloss
  `LightDark(isDark)` after `tea.BackgroundColorMsg`. With no answer, assume
  dark, like lazygit.
* `NO_COLOR` (or `--ansi never` / `COMPOSE_ANSI=never`, to be confirmed in
  phase 3) drops every colour. The remaining signals are bold for headers,
  reverse video for selection, faint for muted text, plus the glyphs.

**Layout breakpoints** are recomputed on every `tea.WindowSizeMsg`:
* compact: < 120 columns or < 30 rows;
* normal: 120–179 columns;
* wide: ≥ 180 columns.

Below 80×24, a "terminal too small (needs 80×24, have W×H)" screen replaces
the UI until the terminal is resized.

**Degradation (identical in A, B and C):**

| Situation | Behaviour |
|-----------|-----------|
| stdin or stdout is not a TTY | Exit with status 1 and the message: `docker compose tui needs an interactive terminal; use "docker compose ps", "logs -f" or "events --json" in scripts`. Nothing is rendered. |
| Engine unreachable at start | A full-screen state shows "Cannot reach the Docker engine (context `x`, host `y`)". It retries with backoff (`r` retries now) and shows the equivalent `docker context` hint. |
| Engine lost mid-session | A banner shows "engine unreachable — retrying". The last-known state is kept but greyed and stamped "stale". Mutating keys are disabled, with the reason in the footer. Events and logs re-subscribe with `since=<last seen>` on reconnect. |
| Service crash loop | `↻` and a restart count appear in the row. `!` opens the diagnosis (C), jumps to the service (A), or filters to faulty rows (B). The log view inserts a "── restarted (exit 137, OOM) ──" separator. |
| Project deleted (containers gone and/or file removed) | Containers gone: services show `·`, and `U` stays available. File gone: a banner "compose file not found — label-only mode", like `docker compose -p` commands. Actions that need the model (up, build, watch) are disabled, with the reason shown. |
| Docker Desktop vs plain Engine | The core is identical. Desktop-only extras (for example "open in Docker Desktop") appear only when detected, and fail silently otherwise, as `up`'s menu does. |
| Windows / macOS / Linux | No Unix-only syscalls in `internal/tui`. ASCII glyphs are used automatically when the locale is not UTF-8. Shells go through `tea.Exec`. teatest runs headless on all three OSes in CI. |
| `--read-only` flag | Every mutating key and palette entry is hidden. The mode indicator shows `READ-ONLY`. |

**Confirmation dialog.** Destructive actions are graded:
* Recoverable actions run immediately: restart, stop, start, pause, up,
  build.
* Disruptive actions (`down`, `rm`, `kill`, force-recreate) need a
  confirmation.
* Data-destroying options (`-v`, `--rmi`) are **opt-in toggles inside the
  dialog**, are never the default, and turn the dialog red. The confirm key
  is also *armed* only 1 s after the dialog opens, so typed-ahead keys can't
  confirm it.

The dialog always prints the exact CLI equivalent (lazygit command-log
pattern, k9s confirm, gh-dash ≥ 3.10 prompt). Example, down with the volumes
toggle on (80×24):

```text
 Deck ▸ shop  6✔ 1● 1✗   watch off                          ● engine 14:02
┌─[1]Svc 2 3 ───────────┐┌─[Logs] Hlth Stat Cfg ───────────────────── 3 marked─┐
│> ✗ api      unhealthy ││ api-1  │ ERROR pool: timeout acquiring conn…        │
│+ ✔ cache    healthy   ││ api-1  │ ERROR http: GET /orders/9913 500 50…       │
│+ ✔ db ┌─Down project "shop" — DESTROYS DATA ─────────────────────────┐       │
│  ● mai│                                                              │       │
│  ✔ pro│ Stops and removes 9 containers (8 services + 1 one-off)      │       │
│  ✔ que│ and 2 networks (shop_default, shop_backend).                 │       │
│  ✔ web│                                                              │       │
│+ ● wor│ [x] v  remove named volumes — data cannot be recovered:      │       │
│       │        shop_dbdata (db) · shop_queuedata (queue)             │       │
│       │        shop_cachedata (cache)                                │       │
│       │ [ ] i  remove images: none ▸ local ▸ all                     │       │
│       │ [x] o  remove orphans                                        │       │
│       │                                                              │       │
│       │ $ docker compose down --volumes --remove-orphans             │       │
│       │                                                              │       │
│       │      [ Cancel  esc ]          [ Down  y ]  (armed in 1s)     │       │
│       └──────────────────────────────────────────────────────────────┘       │
│                       ││                            ▼ follow · 3 418         │
│                       ││                                                     │
└───────────────────────┘└─────────────────────────────────────────────────────┘
 ✔ up 18.2s · ✗ api unhealthy · ✔ restart worker 3.1s            2 ops
 jk move ␣ mark ⏎ main u/U up r restart ! problem D down . menu ? help
```

### 1.9 Compose data needed → API (common to A, B and C)

Legend:
* **SDK**: `pkg/api` `Compose` method.
* **Engine**: `dockerCli.Client()`, the same data source an existing command
  uses.
* **G#**: a gap, listed in §1.10. Phase 3 will seed `docs/tui/GAPS.md` from
  §1.10.

| Data | Source | Notes |
|------|--------|-------|
| Project model: services, `depends_on`, healthcheck config, `develop.watch`, ports, profiles | adapter → `ProjectOptions.ToProject` → SDK `LoadProject` | Same resolution as `up` (G12) |
| Containers: state, health, exit code, ports, replica number, one-offs | SDK `Ps(PsOptions{All:true})` | 1 `ContainerList`, plus an inspect per exited container. Concurrency is unbounded by default, so set `WithMaxConcurrency` |
| Live state changes | SDK `Events` | Container events only. Status is the raw action (`health_status: unhealthy`). The container is the ID, with the name in `Attributes["name"]`. No reconnect (G10) |
| Logs | SDK `Logs(LogOptions{Follow, Tail, Since, Timestamps})` | Called once per line, from per-container goroutines. stdout and stderr are merged (G6). Following can end by itself (G5) |
| Health probe log, OOMKilled, last error | Engine `ContainerInspect` | G2 |
| CPU / MEM | Engine `ContainerStats` | G1. Copy the math from `cmd/compose/stats_projects.go:246-283` |
| up / start / stop / restart / pause / kill / rm / down / build / pull | SDK, plus a per-operation `EventProcessor` | G4, G7, G8. `Down` never prompts; `Remove` prompts unless forced |
| Watch | SDK `Watch(WatchOptions{LogTo, Build})` after a detached `Up` | G3, G9 |
| Exec shell | SDK `Exec` or `docker compose exec` via `tea.Exec` | Decided in phase 3 |
| Published ports to open in a browser | `ContainerSummary.Publishers` | — |
| Projects on the engine | SDK `List(ListOptions{All:true})` | `Status` reads like `exited(1), running(3)` |
| Images, volumes | SDK `Images`, `Volumes` | — |
| Networks | Engine `NetworkList` with the project label | G11 |

### 1.10 Gaps found so far (seed for `GAPS.md`)

| Id | Missing in the SDK | UX it blocks | Workaround |
|----|--------------------|--------------|------------|
| G1 | No stats API | CPU/MEM columns and sparklines | Engine `ContainerStats` stream, with the math copied from `stats_projects.go` (unexported) |
| G2 | No health probe log, `OOMKilled` or `State.Error` | "Why is it unhealthy?" (J2) | Engine `ContainerInspect` on demand |
| G3 | Watch reports free text through `LogTo` only. No structured events, no per-service state, and rebuilds emit bare `On()` with no `Start`/`Done` | Watch lane with per-service sync/rebuild status (J5) | Parse the `#watch` lines. This is brittle, so pin it with tests |
| G4 | `EventProcessor.On` has no operation identity | Per-operation progress in the activity view | One `api.Compose` instance per operation |
| G5 | Following `Logs` returns when no tracked container is left. This happens on an empty project and during a recreate of the only or last service | Continuous log view across `up`/recreate | Re-arm loop driven by `Events`/`Ps` |
| G6 | stdout and stderr are merged before the `LogConsumer` | Colouring stderr lines | None. Accept it |
| G7 | The default prompt, `Remove`, `Wait` and dry-run write to `os.Stdout`. Watch exec output goes to `dockerCli.Out()`. `logrus` writes to stderr from 74 call sites | Screen corruption | `WithPrompt`, `WithStreams`, `logrus.SetOutput` to an in-app log, and avoiding the affected calls |
| G8 | CLI-layer preprocessing for `up` lives in `cmd/compose` (`createOptions.Apply`, `upOptions.apply`, remote-stack checks, `--build` as pull policy) | Exact parity with `docker compose up -d` | Mirror the CLI defaults (`Inherit: true`, `Recreate: diverged`, `Build{Deps:true}`), or shell out for `up` |
| G9 | `Up` rejects `Watch` without `Attach`. Cancelling an attached `Up` *stops* the stack | Detached up plus watch | Detached `Up`, then `Watch()` in its own context. Toggling watch cancels that context |
| G10 | `Events` does not reconnect | Resilience (criterion 8) | Re-subscribe with `Since` |
| G11 | No networks listing | A's resources panel | Engine `NetworkList` |
| G12 | Project resolution helpers are unexported in `cmd/compose` | Same `-f`/`-p`/`.env` behaviour as other commands | Adapter file in package `compose` (§1.3) |
| G13 | No engine connectivity helper | Engine-lost state | Engine `Ping` |

---

## 2. UX A · Deck — multi-panel dashboard

### Concept and persona

**Persona: Maya**, a full-stack developer on a 12-service monorepo.
* She keeps a Compose window open all day, often on a second monitor, and
  glances at it rather than drives it.
* She knows lazydocker and lazygit, and uses the mouse as much as the
  keyboard.
* She wants to see everything at once: services, containers, resources, logs
  and what just happened.

**Model: spatial and object-first.**
* The left column has three stacked, numbered panels: `[1]` Services, `[2]`
  Containers, `[3]` Volumes / Networks / Images.
* The right side has a tabbed main panel for the selection: Logs, Health,
  Stats, Config, Inspect, Top. Below it, an Activity panel shows operations
  and notable events with their CLI equivalent.
* You select an object, then press a verb.
* The three screen modes (normal / half / full) are cycled with `+`/`_`.
  Below 120 columns, the left column collapses into one panel with tabs (`1`
  `2` `3`).

### Mockups

**200×50 — main dashboard.** `api`, `db` and `worker` are marked, and their
logs are merged in the main panel.

```text
 Compose Deck ▸ shop   compose.yaml + compose.override.yaml   context desktop-linux   │ 8 services: 6 ✔  1 ●  1 ✗ │ watch: off │ read-write │ engine ● connected   14:02:31
┌─[1] Services ──────────────────────────────────── 8 · / filter─┐┌─[Logs] Health  Stats  Config  Inspect  Top ───────────────────────────────── api + db + worker (marked) · t time · w wrap · / grep─┐
│    SERVICE  STATE                REPL PORTS          CPU   MEM ││ api-1     │ 14:01:58.004 INFO  http: GET /orders/9912 200 14ms                                                                     │
│> ✗ api      unhealthy (3 fails)  1/1  8080→8080    12.4%  212M ││ db-1      │ 14:01:58.120 LOG:  duration: 3.812 ms  statement: SELECT * FROM orders WHERE id=$1                                     │
│+ ✔ cache    healthy              1/1  -             0.3%   11M ││ worker-2  │ 14:01:58.330 job=4410 sending confirmation email to c***@example.com                                                   │
│+ ✔ db       healthy              1/1  -             2.1%  148M ││ worker-1  │ 14:01:58.331 job=4411 picked from queue=emails                                                                         │
│  ● mail     running              1/1  8025→8025     0.1%   19M ││ api-1     │ 14:01:59.512 WARN  pool: 9/10 connections busy                                                                         │
│  ✔ proxy    healthy              1/1  80, 443       0.4%   23M ││ db-1      │ 14:02:00.001 LOG:  checkpoint starting: time                                                                           │
│  ✔ queue    healthy              1/1  15672→15672   1.7%  131M ││ api-1     │ 14:02:01.402 INFO  http: GET /health 503 5001ms                                                                        │
│  ✔ web      healthy              1/1  3000→3000     3.9%   96M ││ worker-2  │ 14:02:02.876 job=4410 done in 4.5s                                                                                     │
│+ ● worker   running              2/2  -             8.8%  174M ││ worker-1  │ 14:02:03.003 job=4411 SMTP connect mail:1025                                                                           │
│                                                                ││ api-1     │ 14:02:04.115 INFO  http: POST /orders 201 88ms                                                                         │
│                                                                ││ db-1      │ 14:02:04.207 LOG:  checkpoint complete: wrote 312 buffers (1.9%)                                                       │
└────────────────────────────────────────────────────────────────┘│ worker-1  │ 14:02:05.090 job=4411 done in 6.7s                                                                                     │
┌─[2] Containers ──────────────────────────────── all · a toggle─┐│ api-1     │ 14:02:07.993 ERROR pool: timeout acquiring connection (max=10, waited=5s)                                              │
│   CONTAINER            STATE      HEALTH     EXIT  RST  UP     ││ api-1     │ 14:02:07.994 ERROR http: GET /orders/9913 500 5002ms                                                                   │
│> shop-api-1           running    unhealthy  -     0    6m      ││ worker-2  │ 14:02:08.410 job=4412 picked from queue=emails                                                                         │
│  shop-cache-1         running    healthy    -     0    6m      ││ api-1     │ 14:02:11.403 INFO  http: GET /health 503 5001ms                                                                        │
│  shop-db-1            running    healthy    -     0    6m      ││ db-1      │ 14:02:11.880 LOG:  duration: 2.044 ms  statement: UPDATE stock SET qty=qty-1 WHERE sku=$1                              │
│  shop-mail-1          running    -          -     0    6m      ││ worker-2  │ 14:02:12.551 job=4412 done in 4.1s                                                                                     │
│  shop-proxy-1         running    healthy    -     0    6m      ││ api-1     │ 14:02:12.001 ERROR pool: timeout acquiring connection (max=10, waited=5s)                                              │
│  shop-worker-1        running    -          -     1    9s      ││ worker-1  │ 14:02:13.020 ── container restarted (exit 137 → running) ──                                                            │
│  shop-worker-2        running    -          -     0    6m      ││ worker-1  │ 14:02:13.502 starting worker concurrency=4 queue=emails                                                                │
│  shop-api-run-3f2a    exited     -          0     -    one-off ││ api-1     │ 14:02:15.660 INFO  http: GET /orders/9914 200 17ms                                                                     │
│                                                                ││ db-1      │ 14:02:17.300 LOG:  duration: 1.551 ms  statement: SELECT count(*) FROM jobs                                            │
└────────────────────────────────────────────────────────────────┘│ api-1     │ 14:02:21.404 INFO  http: GET /health 503 5001ms                                                                        │
┌─[3] Volumes │ Networks │ Images ───────────────────────────────┐│ worker-1  │ 14:02:22.871 job=4413 picked from queue=emails                                                                         │
│   VOLUME                DRIVER   USED BY                       ││ worker-1  │ 14:02:24.010 job=4413 done in 1.1s                                                                                     │
│   shop_dbdata           local    db                            ││ api-1     │ 14:02:27.212 INFO  http: GET /orders/9915 200 12ms                                                                     │
│   shop_queuedata        local    queue                         ││ db-1      │ 14:02:29.990 LOG:  duration: 0.871 ms  statement: SELECT 1                                                             │
│   shop_cachedata        local    cache                         ││ api-1     │ 14:02:31.405 INFO  http: GET /health 503 5001ms                                                                        │
│                                                                ││                                                                                                                                    │
│   NETWORK               DRIVER   SERVICES                      ││                                                                                          ▼ following · 3 418 lines (cap 20 000) · f│
│   shop_default          bridge   all (8)                       ││                                                                                                                                    │
│   shop_backend          bridge   api db cache queue worker     │└────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
│                                                                │┌─Activity ───────────────────────────────────────────────────────────────────────────────────────────────── 2 ops today · 0 running─┐
│   IMAGE                 TAG      SIZE    BUILT                 ││ 14:01:40  up        ✔ done in 18.2s · 8 created, 8 started                     $ docker compose up -d                              │
│   shop-api              latest   38 MB   yes (./api)           ││ 14:01:58  health    ✗ api unhealthy: 3 consecutive failing probes (exit 22)    ! diagnose                                          │
│   shop-web              latest   142 MB  yes (./web)           ││ 14:02:05  restart   ✔ worker done in 3.1s (1 container)                        $ docker compose restart worker                     │
│   postgres              17       438 MB  -                     ││ 14:02:13  event     ↻ worker-1 died (exit 137, OOM killed) → restarted by policy                                                   │
│   redis                 7        117 MB  -                     ││ 14:02:31  stats     ● 8 containers · CPU 29.7% · MEM 814 MB                                                                        │
│   rabbitmq              4-mgmt   254 MB  -                     ││                                                                                                                                    │
│   traefik               v3       187 MB  -                     ││                                                                                                                                    │
│   axllent/mailpit       latest   36 MB   -                     ││                                                                                                                                    │
│                                                                ││                                                                                                                                    │
│   [ ] tabs   enter inspect                                     ││                                                                     enter: details of an entry · c copy command                    │
│                                                                ││                                                                                                                                    │
└────────────────────────────────────────────────────────────────┘└────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
 NORMAL │ focus: Services │ marked: api, db, worker │ logs: follow │ watch: off │ mouse: on (M releases)
 ↑↓/jk move  space mark  enter main panel  [ ] tabs  1-3 panels  u/U up  r restart  R recreate  b rebuild  s/S stop/start  e shell  o open port  ! next problem  W watch  D down  . actions  / filter  ?
```

**80×24 — compact mode.** The left panels collapse into tabs, and Activity
shrinks to one status line.

```text
 Deck ▸ shop  6✔ 1● 1✗   watch off                          ● engine 14:02
┌─[1]Svc 2 3 ───────────┐┌─[Logs] Hlth Stat Cfg ───────────────────── 3 marked─┐
│> ✗ api      unhealthy ││ api-1  │ ERROR pool: timeout acquiring conn…        │
│+ ✔ cache    healthy   ││ api-1  │ ERROR http: GET /orders/9913 500 50…       │
│+ ✔ db       healthy   ││ wrk-2  │ job=4412 picked from queue=emails          │
│  ● mail     running   ││ api-1  │ INFO  http: GET /health 503 5001ms         │
│  ✔ proxy    healthy   ││ db-1   │ LOG:  duration: 2.044 ms  statemen…        │
│  ✔ queue    healthy   ││ wrk-2  │ job=4412 done in 4.1s                      │
│  ✔ web      healthy   ││ api-1  │ ERROR pool: timeout acquiring conn…        │
│+ ● worker   2/2 run   ││ wrk-1  │ ── restarted (exit 137 → running) ──       │
│                       ││ wrk-1  │ starting worker concurrency=4 queu…        │
│                       ││ api-1  │ INFO  http: GET /orders/9914 200 1…        │
│                       ││ db-1   │ LOG:  duration: 1.551 ms  statemen…        │
│                       ││ api-1  │ INFO  http: GET /health 503 5001ms         │
│                       ││ wrk-1  │ job=4413 picked from queue=emails          │
│                       ││ wrk-1  │ job=4413 done in 1.1s                      │
│                       ││ api-1  │ INFO  http: GET /orders/9915 200 1…        │
│                       ││ db-1   │ LOG:  duration: 0.871 ms  statemen…        │
│                       ││ api-1  │ INFO  http: GET /health 503 5001ms         │
│                       ││                            ▼ follow · 3 418         │
│                       ││                                                     │
└───────────────────────┘└─────────────────────────────────────────────────────┘
 ✔ up 18.2s · ✗ api unhealthy · ✔ restart worker 3.1s            2 ops
 jk move ␣ mark ⏎ main u/U up r restart ! problem D down . menu ? help
```

**80×24 — J2: the Health tab** (reached with `!`, which jumps to the next
problem and opens this tab).

```text
 Deck ▸ shop  6✔ 1● 1✗   watch off                          ● engine 14:02
┌─[1]Svc 2 3 ───────────┐┌─Logs [Health] Stat Cfg ──────────────────────── api─┐
│> ✗ api      unhealthy ││ api · ✗ unhealthy for 2m14s · failing streak 3      │
│+ ✔ cache    healthy   ││ test  curl -fsS http://localhost:8080/health        │
│+ ✔ db       healthy   ││ every 10s · timeout 3s · retries 3 · start 20s      │
│  ● mail     running   ││ ── last probes ──────────────────────────────       │
│  ✔ proxy    healthy   ││ 14:02:21 exit 22 curl: (22) …returned error: 503    │
│  ✔ queue    healthy   ││ 14:02:11 exit 22 curl: (22) …returned error: 503    │
│  ✔ web      healthy   ││ 14:02:01 exit 22 curl: (22) …returned error: 503    │
│+ ● worker   2/2 run   ││ 13:59:51 exit 0  {"status":"ok"}                    │
│                       ││ ── context ──────────────────────────────────       │
│                       ││ depends_on  db ✔ healthy · cache ✔ healthy          │
│                       ││ restarts 0 · OOM no · CPU 12% · MEM 212M/512M       │
│                       ││ ── recent errors in api logs ─────────────────      │
│                       ││ 14:02:12 ERROR pool: timeout acquiring conn…        │
│                       ││ 14:02:07 ERROR pool: timeout acquiring conn…        │
│                       ││                                                     │
│                       ││ l logs  r restart  b rebuild  e shell  c config     │
│                       ││                                                     │
│                       ││                                                     │
│                       ││                                                     │
└───────────────────────┘└─────────────────────────────────────────────────────┘
 ✗ api unhealthy · 3 failing probes · HTTP 503                    2 ops
 [ ] tabs  esc back  l logs  r restart  b rebuild  e shell  ? help
```

### Journeys (fixture keystrokes)

| Journey | Keys | Count | Notes |
|---------|------|-------|-------|
| J1 Start | `U` | 1 | Progress shows in each Services row (`◔ Creating → ● Started → ✔ healthy`) and as one Activity line |
| J2 Unhealthy | `!` | 1 | Jumps to the next problem and opens the Health tab (probe log, dependencies, recent errors) |
| J3 Logs of 3 | `space` `j` `j` `space` `G` `space` | 6 | Marked services feed the Logs tab. In general, each target costs a move plus `space` |
| J4 Restart | `G` `r` | 2 | In general: `/` `w` `o` `enter` `r` = 5 |
| J5 Watch | `W` | 1 | The Activity panel streams watch events, and the header shows `watch: on` |
| J6 Clean up | `D` `y` | 2 | Shared dialog. `v` adds volumes (+1) |
| **Total** | | **13** | Worst journey: 6 (J3), so the budget is met |

### Keymap

| Scope | Keys |
|-------|------|
| Global | `1` `2` `3` focus a panel · `tab`/`shift+tab` cycle focus · `+`/`_` screen mode · `?` help · `/` filter the focused list · `!` next problem · `W` watch on/off · `U` up project · `D` down project · `M` release/capture the mouse · `ctrl+p` palette · `q` quit (confirms if operations are running) |
| Services / Containers | `↑↓`/`jk` move · `g`/`G` top/bottom · `space` mark · `enter` focus the main panel · `u` up · `r` restart · `R` force-recreate (confirm) · `b` rebuild (up `--build`) · `s`/`S` stop/start · `p` pause/unpause · `e` shell · `o` open published port · `x` remove stopped containers (confirm) · `ctrl+k` kill (confirm) · `a` all/running (Containers) · `.` action menu for the selection |
| Main panel | `[` `]` tabs · `esc` back to the list · Logs: `f` follow/pause, `t` timestamps, `w` wrap, `/` grep, `n`/`N` next/previous match, `c` copy line · Stats: `<`/`>` time window (1, 5, 15 min) |
| Resources | `[` `]` Volumes/Networks/Images · `enter` inspect · (no deletion in v1) |

### State machine

```mermaid
stateDiagram-v2
  [*] --> Loading
  Loading --> EngineDown: ping fails
  EngineDown --> Loading: ping ok
  Loading --> Dashboard: model + Ps ready
  state Dashboard {
    [*] --> Services
    Services --> Containers: 2 / tab
    Containers --> Resources: 3 / tab
    Resources --> Services: 1 / tab
    Services --> Main: enter
    Containers --> Main: enter
    Main --> Services: esc
    state Main {
      [*] --> Logs
      Logs --> Health: ]
      Health --> Stats: ]
      Stats --> Config: ]
      Config --> Inspect: ]
      Inspect --> Top: ]
    }
  }
  Dashboard --> ActionMenu: .
  ActionMenu --> Dashboard: safe verb / esc
  ActionMenu --> Confirm: destructive verb
  Dashboard --> Confirm: D / R / x / ctrl+k
  Confirm --> Dashboard: y (operation starts, shown in Activity) / esc
  Dashboard --> Overlay: help, filter or palette
  Overlay --> Dashboard: esc / enter
  Dashboard --> Shell: e (terminal released)
  Shell --> Dashboard: shell exits
  Dashboard --> Stale: events stream lost
  Stale --> Dashboard: reconnected (re-subscribe since last event)
  Dashboard --> TooSmall: resize below 80x24
  TooSmall --> Dashboard: resize back
  Dashboard --> [*]: q
```

### Compose data and API specific to A

On top of the common table (§1.9):
* **Stats run for every visible service**, so the CPU/MEM columns use one
  Engine stats stream per running container (G1). This is the main cost
  driver at 50+ containers. Mitigation: sample only the rows on screen, at
  2 s.
* **Resources panel:** SDK `Volumes`, `Images`, and Engine `NetworkList`
  (G11).
* **Top tab:** SDK `Top`.
* **Inspect tab:** Engine `ContainerInspect`.
* **Config tab:** the loaded `types.Project`, marshalled to YAML for the
  selected service.

### Risks

* **It is a lazydocker clone.** Users can already run lazydocker against
  Compose. Its edge would only be watch, Health and parity with Compose's own
  project resolution, which A shows least of the three proposals.
* **80×24 is cramped.** Three panels plus six tabs collapse into nested tabs.
  The density score suffers, and state can be hidden behind a tab.
* **Most concurrent data streams:** stats for every row, logs, events and
  resources. This hurts responsiveness at scale (criterion 5).
* **Focus model complexity:** panels, tabs, overlays and mouse focus give the
  largest surface for "where is my cursor?" bugs.

### Effort: **L**

There are many distinct views: 3 panels, 6 tabs, the Activity panel and 3
resource lists. Each needs its own data source, a compact variant and tests
at two sizes. Screen modes and mouse hit-testing come on top.

---

## 3. UX B · Navigator — resource browser with a command line

### Concept and persona

**Persona: Karim**, a platform engineer.
* He runs 4–6 Compose projects on one engine (blog, infra, ml, shop,
  legacy), switches between them constantly, and lives in k9s for
  Kubernetes.
* He wants one dense table at a time, a command line to jump anywhere, and
  zero mouse.

**Model: hierarchical, one view at a time.**
* A k9s-style header shows the context block and a hotkey legend for the
  current view.
* Below it is a full-width table. Breadcrumbs (`<shop> <services> <api>`)
  and a flash line with the last result and its CLI equivalent sit at the
  bottom.
* `:` opens command mode, with resource aliases and verbs, and tab
  completion: `:svc`, `:c @all`, `:logs api db`, `:restart worker`,
  `:projects`, `:vol`, `:net`, `:img`, `:events`, `:watch`.
* `enter` drills down (project → services → containers → describe) and `esc`
  goes back up.
* It is the only proposal that spans **several projects** (via `List`).

### Mockups

**200×50 — `:containers @all`**, the cross-project view that only B offers.

```text
 Scope:    all projects (5)     <enter> drill  <l> logs     <e> shell    <r> restart   <s> stop     <ctrl-d> down project   <:> command   </> filter
 Context:  desktop-linux        <esc>   back   <t> top      <o> open     <R> recreate  <S> start    <ctrl-k> kill           <ctrl-p> palette
 Engine:   ● connected          <space> mark   <i> inspect  <y> config   <b> rebuild   <p> pause    <W> watch project       <!> faulty only
 Compose:  v5 · read-write      <shift-c> sort cpu  <shift-m> sort mem  <shift-s> sort state  <ctrl-w> wide                 <?> help

 :containers @all
┌─containers(all)[24] ───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────── sort: PROJECT↑ · filter: none · refresh 2s─┐
│ PROJECT   SERVICE      CONTAINER                STATE      HEALTH     EXIT RST  IMAGE                          PORTS                    CPU%     MEM    AGE  NETWORKS                   COMPOSE FILES│
│ blog      ghost        ✔ blog-ghost-1           running    healthy       -   0  ghost:5-alpine                 2368→2368                 0.6    182M     3d  blog_default               ~/src/blog/co│
│ blog      mysql        ✔ blog-mysql-1           running    healthy       -   0  mysql:8.4                      -                         0.9    402M     3d  blog_default               ~/src/blog/co│
│ blog      backup       ■ blog-backup-run-77c1   exited     -             0   0  alpine:3.21                    -                           -       -     2d  blog_default               ~/src/blog/co│
│ infra     traefik      ✔ infra-traefik-1        running    healthy       -   0  traefik:v3                     80,443,8081               0.2     31M     9d  infra_default              ~/src/infra/c│
│ infra     grafana      ✔ infra-grafana-1        running    healthy       -   0  grafana/grafana:11             3001→3000                 0.4     88M     9d  infra_default              ~/src/infra/c│
│ infra     prometheus   ● infra-prometheus-1     running    -             -   0  prom/prometheus:v3             9090→9090                 1.8    211M     9d  infra_default              ~/src/infra/c│
│ infra     loki         ● infra-loki-1           running    -             -   2  grafana/loki:3                 3100→3100                 0.7     96M     9d  infra_default              ~/src/infra/c│
│ infra     promtail     ● infra-promtail-1       running    -             -   0  grafana/promtail:3             -                         0.3     44M     9d  infra_default              ~/src/infra/c│
│ legacy    app          ✗ legacy-app-1           exited     -             1   5  legacy/app:2019                -                           -       -    41d  legacy_default             ~/src/legacy/│
│ legacy    db           ■ legacy-db-1            exited     -             0   0  mysql:5.7                      -                           -       -    41d  legacy_default             ~/src/legacy/│
│ ml        jupyter      ● ml-jupyter-1           running    -             -   0  quay.io/jupyter/scipy          8888→8888                 0.1    1.2G     5h  ml_default                 ~/src/ml/comp│
│ ml        trainer      ● ml-trainer-1           running    -             -   0  ml-trainer:latest              -                       396.2    6.1G     5h  ml_default                 ~/src/ml/comp│
│ ml        mlflow       ✔ ml-mlflow-1            running    healthy       -   0  ghcr.io/mlflow/mlflow          5000→5000                 0.2    143M     5h  ml_default                 ~/src/ml/comp│
│ ml        minio        ✔ ml-minio-1             running    healthy       -   0  minio/minio:latest             9000,9001                 0.3     97M     5h  ml_default                 ~/src/ml/comp│
│>shop      api          ✗ shop-api-1             running    unhealthy     -   0  shop-api:latest                8080→8080                12.4    212M     6m  shop_default               ~/src/shop/co│
│ shop      api          ■ shop-api-run-3f2a      exited     -             0   0  shop-api:latest                -                           -       -     4m  shop_default               ~/src/shop/co│
│ shop      cache        ✔ shop-cache-1           running    healthy       -   0  redis:7                        -                         0.3     11M     6m  shop_default               ~/src/shop/co│
│ shop      db           ✔ shop-db-1              running    healthy       -   0  postgres:17                    -                         2.1    148M     6m  shop_default               ~/src/shop/co│
│ shop      mail         ● shop-mail-1            running    -             -   0  axllent/mailpit                8025→8025                 0.1     19M     6m  shop_default               ~/src/shop/co│
│ shop      proxy        ✔ shop-proxy-1           running    healthy       -   0  traefik:v3                     80,443                    0.4     23M     6m  shop_default               ~/src/shop/co│
│ shop      queue        ✔ shop-queue-1           running    healthy       -   0  rabbitmq:4-management          15672→15672               1.7    131M     6m  shop_default               ~/src/shop/co│
│ shop      web          ✔ shop-web-1             running    healthy       -   0  shop-web:latest                3000→3000                 3.9     96M     6m  shop_default               ~/src/shop/co│
│ shop      worker       ● shop-worker-1          running    -             -   1  shop-worker:latest             -                         4.1     88M     9s  shop_default               ~/src/shop/co│
│ shop      worker       ● shop-worker-2          running    -             -   0  shop-worker:latest             -                         4.7     86M     6m  shop_default               ~/src/shop/co│
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
│                                                                                                                                                                                                      │
└──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
 <all-projects> <containers>
 ✔ shop: restart worker done in 3.1s   $ docker compose -p shop restart worker
```

**80×24 — `:services`, the default view.**

```text
 shop · desktop-linux · ● engine   <u>up <r>restart <s>stop <l>logs <e>shell
 compose.yaml · watch off          <space>mark <ctrl-d>down <:>cmd <?>help

┌─services(shop)[8] ───────────────────────────────────────────────── / filter─┐
│ SERVICE  STATE      HEALTH    REPL PORTS         CPU%   MEM RST              │
│>✗ api    running    unhealthy 1/1  8080→8080     12.4  212M   0              │
│ ✔ cache  running    healthy   1/1  -              0.3   11M   0              │
│ ✔ db     running    healthy   1/1  -              2.1  148M   0              │
│ ● mail   running    -         1/1  8025→8025      0.1   19M   0              │
│ ✔ proxy  running    healthy   1/1  80,443         0.4   23M   0              │
│ ✔ queue  running    healthy   1/1  15672→15672    1.7  131M   0              │
│ ✔ web    running    healthy   1/1  3000→3000      3.9   96M   0              │
│ ● worker running    -         2/2  -              8.8  174M   1              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
└──────────────────────────────────────────────────────────────────────────────┘
 <shop> <services>
 ✔ restart worker done in 3.1s · $ docker compose restart worker
```

**80×24 — logs of the marked services** (J3), with k9s-style toggles in the
header.

```text
 shop · desktop-linux · ● engine   <s>autoscroll <t>time <w>wrap <0-4>since
 logs of 3 marked services         </>grep <n/N>next <c>copy <M>mouse <esc>back

┌─logs(api,db,worker) ─────────────────────────────────────────────── follow ●─┐
│ Autoscroll:On  Timestamps:Off  Wrap:Off  Since:tail 200   3 418 / 20 000     │
│                                                                              │
│ api-1    ERROR pool: timeout acquiring connection (max=10, wai               │
│ api-1    ERROR http: GET /orders/9913 500 5002ms                             │
│ worker-2 job=4412 picked from queue=emails                                   │
│ api-1    INFO  http: GET /health 503 5001ms                                  │
│ db-1     LOG:  duration: 2.044 ms  statement: UPDATE stock SET               │
│ worker-2 job=4412 done in 4.1s                                               │
│ worker-1 ── restarted (exit 137 → running) ──                                │
│ worker-1 starting worker concurrency=4 queue=emails                          │
│ api-1    INFO  http: GET /orders/9914 200 17ms                               │
│ db-1     LOG:  duration: 1.551 ms  statement: SELECT count(*) F              │
│ api-1    INFO  http: GET /health 503 5001ms                                  │
│ worker-1 job=4413 picked from queue=emails                                   │
│ api-1    INFO  http: GET /orders/9915 200 12ms                               │
│ api-1    INFO  http: GET /health 503 5001ms                                  │
│                                                                              │
└──────────────────────────────────────────────────────────────────────────────┘
 <shop> <services> <logs>
 grep: none · 2 errors in view (n jumps)
```

**80×24 — command mode with completion** (`:re…`).

```text
 shop · desktop-linux · ● engine   <u>up <r>restart <s>stop <l>logs <e>shell
 compose.yaml · watch off          <space>mark <ctrl-d>down <:>cmd <?>help
 :re█
┌─services(shop)[8] ───────────────────────────────────────────────── / filter─┐
│ ┌────────────────────────────────────────────────────────────┐T              │
│>│ restart <service…>   r   restart containers (no recreate)  │0              │
│ │ recreate <service…>  R   up -d --force-recreate            │0              │
│ │ rebuild <service…>   b   up -d --build                     │0              │
│ │ remove <service…>    x   rm stopped containers (confirm)   │0              │
│ │ resources            :res  volumes, networks, images       │0              │
│ └────────────────────────────────────────────────────────────┘0              │
│ ✔ web    running    healthy   1/1  3000→3000      3.9   96M   0              │
│ ● worker running    -         2/2  -              8.8  174M   1              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
└──────────────────────────────────────────────────────────────────────────────┘
 <shop> <services>
 tab complete · ↑↓ choose · enter run · esc cancel
```

### Journeys (fixture keystrokes)

| Journey | Keys | Count | Notes |
|---------|------|-------|-------|
| J1 Start | `U` | 1 | Services show `·` until created. The flash line and row glyphs show progress |
| J2 Unhealthy | `!` `d` | 2 | `!` keeps only faulty rows (like k9s `ctrl-z`). `d` describes: health probes, dependencies and recent errors |
| J3 Logs of 3 | `space` `j` `j` `space` `G` `space` `l` | **7 ✗** | `:logs api db worker` costs more keys even with completion. Over budget by 1 |
| J4 Restart | `G` `r` | 2 | In general: `/` `w` `o` `enter` `r` = 5, or `:restart wo⇥⏎` = 12 |
| J5 Watch | `W` | 1 | Watch events show one at a time in the flash line. The full stream is at `:watch` (+4) |
| J6 Clean up | `ctrl+d` `y` | 2 | `ctrl+d` = down the project of the current view, through the shared dialog |
| **Total** | | **15** | Worst journey: 7 (J3), **over budget** |

### Keymap

| Scope | Keys |
|-------|------|
| Global | `:` command mode (`tab` completes, `↑↓` history) · `/` filter (regex; `/!x` inverts; `/-l key=val` filters by label) · `!` faulty only · `esc` back / cancel · `?` help · `ctrl+a` all aliases · `ctrl+p` palette · `W` watch · `U` up project · `ctrl+d` down project (confirm) · `q` quit |
| Any table | `↑↓`/`jk` · `g`/`G` · `space` mark · `ctrl+space` mark all filtered rows · `enter` drill down · `shift+c`/`shift+m`/`shift+s` sort by CPU/MEM/state · `ctrl+w` wide columns |
| services / containers | `u` up · `r` restart · `R` force-recreate (confirm) · `b` rebuild · `s`/`S` stop/start · `p` pause · `l` logs · `d` describe · `y` config (YAML) · `t` top · `e` shell · `o` open port · `x` rm (confirm) · `ctrl+k` kill (confirm) |
| logs | `s` autoscroll · `t` timestamps · `w` wrap · `0`–`4` since (tail 200 / 1m / 5m / 15m / 1h) · `/` grep · `n`/`N` · `c` copy · `M` mouse |
| projects | `enter` open the project (uses its `config_files` label; falls back to label-only mode if the files are gone) |

### State machine

```mermaid
stateDiagram-v2
  [*] --> Services: project resolved
  [*] --> Projects: no project in cwd and no -p
  Projects --> Services: enter
  Services --> Containers: enter
  Containers --> Describe: enter / d
  Services --> Describe: d
  Services --> Logs: l
  Containers --> Logs: l
  Describe --> Containers: esc
  Containers --> Services: esc
  Logs --> Services: esc
  Services --> Projects: esc (at root) / :projects
  state "any view" as Any
  Any --> Command: colon
  Command --> Any: enter (jump / run) / esc
  Any --> Confirm: ctrl+d / R / x / ctrl+k
  Confirm --> Any: y / esc
  Any --> Help: ?
  Help --> Any: esc
  Any --> Shell: e
  Shell --> Any: exit
  Any --> Stale: engine lost
  Stale --> Any: reconnected
```

The "any view" state stands for Projects, Services, Containers, Describe,
Logs, plus `:vol`, `:net`, `:img`, `:events` and `:watch`. The view history
is a stack, and the breadcrumbs render it.

### Compose data and API specific to B

On top of the common table (§1.9):
* **Projects view:** SDK `List(All:true)` (`Status`, `ConfigFiles`).
* **`@all` scope:** one Engine `ContainerList` filtered on the Compose
  project label, so no per-project `Ps` calls. Health for exited containers
  comes from a lazy inspect.
* **Opening another project:** load it from its `ConfigFiles` label through
  SDK `LoadProject`. That load fails when files have moved, in which case the
  project opens in label-only mode.
* **Stats:** only for the rows on screen in the current view (G1).
* **Describe:** Engine inspect (G2) plus project model data.

### Risks

* **Steep learning curve.** The power is in `:` and the aliases, which
  occasional users never learn (discoverability 3/5). The header legend
  helps, but only for the current view.
* **Over the keystroke budget for J3.** Multi-target selection is awkward in
  a single-table model.
* **Multi-project broadens the failure surface.** It means other projects'
  files, other `.env` files, and a different working directory. It is also
  outside the "one project per command" shape every other Compose command
  has.
* **Large view count:** projects, services, containers, describe, logs,
  events, watch, volumes, networks and images, all sharing one table grammar
  that must stay consistent.

### Effort: **L**

The work is a command parser with completion and history, about 10 views, a
view stack with breadcrumbs, and multi-project loading. One table component
is reused everywhere, which keeps the visual consistency score high.

---

## 4. UX C · Cockpit — the inner loop, centred on up, watch and logs

### Concept and persona

**Persona: Lea**, an application developer on a 5–10 service stack.
* She runs `docker compose up --watch` many times a day. She edits code,
  watches it sync or rebuild, reads the logs, and restarts or rebuilds one
  service when something is off.
* Today she juggles `up`, `logs -f`, `ps` and `restart` in three terminal
  tabs.
* She wants the stack's *story*: what is happening now, what just failed,
  and why.

**Model: temporal and verb-first.** C is the attached `docker compose up`
session grown into a cockpit. The screen, from top to bottom:
* **Service strip.** One numbered chip per service, in compose-file order so
  that the digits stay stable. Each chip carries a glyph and a colour.
  * Digits `1`–`9` show or hide a service in the logs, like a mixing desk.
    The first digit pressed from "all" solos that service.
  * `←`/`→` (or `tab`/`shift+tab`) move the *focus* along the strip.
* **Problem banner.** It appears only when something is wrong, and states
  the problem *and the next key* ("api is unhealthy … · `!` why"). This is
  the agentic "tell me what to do next" pattern.
* **Log canvas.** The main area: the merged, following logs of the services
  in scope. It has search, follow/pause, wrap and timestamps. Watch syncs and
  restarts appear inline as separators.
* **Focus card.** Shown on wide terminals only, with a summary of the focused
  service: health, ports, dependencies, watch rules, CPU/MEM sparkline,
  recent errors. Elsewhere `enter` opens it as an overlay, with A's tabs
  (Summary / Health / Stats / Config / Inspect).
* **Activity timeline.** Every operation (up, restart, build, watch sync and
  rebuild with progress) and every notable engine event (die, OOM,
  unhealthy), each with its exact `docker compose …` equivalent.

**Verbs come first.** `r`, `b`, `s`, `e`, `o`… open a small *target picker*
with the focused service preselected:
* `enter` = the focused service, a digit = that service, typing filters, `a`
  = all services.
* The picker shows the CLI equivalent live.

That costs one key more than object-first for the focused service (`r enter`
vs `r`). In exchange, the target is always named before anything runs, and
the target and the CLI are learned together.

**Launchpad.** When the project has no containers, the log canvas becomes a
launchpad:
* the service list with `·` markers;
* "`U` up · `W` up + watch · `b` build · `ctrl+p` more";
* `$ docker compose up -d`, the CLI equivalent.

### Mockups

**200×50 — cockpit while `api` is unhealthy and an `api` rebuild runs.** Watch
is on.

```text
 ◆ shop   up · watch ● api, web   │   8 services  ✔ 5  ● 2  ✗ 1   │   compose.yaml + override   │   desktop-linux                                                         engine ● 14:06:21
 ‹1 ✗ api›  2 ✔ cache  3 ✔ db  4 ● mail  5 ✔ proxy  6 ✔ queue  7 ✔ web  8 ● worker ×2                                     logs: all 8  ·  focus: api  ·  1-9 show/hide in logs · 0 all · ←→ focus
 ✗ api is unhealthy — its healthcheck failed 3 times in a row (HTTP 503) · ! why
┌─Logs · all services ──────────────────────────────────────────────────────────────────────────────────── t time · w wrap · @ scope─┐┌─Focus: api ──────────────────────────────────────── tab: cycle─┐
│ api     14:05:58  INFO  http: GET /orders/9931 200 13ms                                                                            ││ ✗ unhealthy for 2m14s · failing streak 3                       │
│ worker  14:05:58  job=4502 picked from queue=emails                                                                                ││   probe  curl -fsS localhost:8080/health                       │
│ web     14:05:59  ▲ Next.js 15.1  ready in 812ms                                                                                   ││   last   exit 22 · HTTP 503 · 14:06:11                         │
│ db      14:06:00  LOG:  checkpoint starting: time                                                                                  ││                                                                │
│ api     14:06:01  INFO  http: GET /health 503 5001ms                                                                               ││ container  shop-api-1 · up 10m · restarts 0                    │
│ proxy   14:06:01  172.18.0.1 - GET /api/orders 502 5003ms                                                                          ││ image      shop-api:latest (built from ./api)                  │
│ worker  14:06:02  job=4502 done in 4.0s                                                                                            ││ ports      8080→8080   o open in browser                       │
│ queue   14:06:03  accepting AMQP connection 172.18.0.9:41822 -> 172.18.0.5:5672                                                    ││ depends    db ✔ healthy · cache ✔ healthy                      │
│ web     14:06:04  ○ Compiling /checkout ...                                                                                        ││ watch      sync ./api → /app · rebuild go.mod                  │
│ web     14:06:05  ✓ Compiled /checkout in 1.2s (812 modules)                                                                       ││                                                                │
│ api     14:06:07  ERROR pool: timeout acquiring connection (max=10, waited=5s)                                                     ││ CPU  ▁▁▂▂▃▅▇█▇▆▅▆▇█  12.4%                                     │
│ api     14:06:07  ERROR http: GET /orders/9932 500 5002ms                                                                          ││ MEM  ▃▃▃▄▄▄▄▅▅▅▅▅▅▅  212M / 512M                               │
│ proxy   14:06:07  172.18.0.1 - GET /api/orders/9932 500 5004ms                                                                     ││                                                                │
│ cache   14:06:08  1:M 14 Dec 2026 14:06:08.112 * 10 changes in 300 seconds. Saving...                                              ││ recent errors (2)                                              │
│ cache   14:06:08  1:M 14 Dec 2026 14:06:08.140 * Background saving terminated with success                                         ││  14:06:07 ERROR pool: timeout acquiring conn…                  │
│ worker  14:06:09  job=4503 picked from queue=emails                                                                                ││  14:05:52 ERROR pool: timeout acquiring conn…                  │
│ api     14:06:11  INFO  http: GET /health 503 5001ms                                                                               ││                                                                │
│ mail    14:06:12  [smtpd] message received from worker@shop.local to c***@example.com                                              ││ ! diagnosis   l only api logs   c config                       │
│ worker  14:06:12  job=4503 done in 3.1s                                                                                            ││ r restart   b rebuild   e shell   s stop                       │
│ web     14:06:14  ── watch: synced 2 files (src/app/checkout/page.tsx, …) ──                                                       ││                                                                │
│ web     14:06:14  ○ Compiling /checkout ...                                                                                        ││                                                                │
│ web     14:06:15  ✓ Compiled /checkout in 402ms (812 modules)                                                                      ││                                                                │
│ api     14:06:16  ── watch: go.mod changed → rebuilding api ──                                                                     ││                                                                │
│ db      14:06:17  LOG:  duration: 1.551 ms  statement: SELECT count(*) FROM jobs                                                   ││                                                                │
│ api     14:06:17  INFO  http: GET /orders/9933 200 15ms                                                                            ││                                                                │
│ queue   14:06:18  closing AMQP connection 172.18.0.9:41822 (normal shutdown)                                                       ││                                                                │
│ api     14:06:21  INFO  http: GET /health 503 5001ms                                                                               ││                                                                │
│                                                                                                                                    ││                                                                │
│                                                                                                                                    ││                                                                │
│                                                                                                                                    ││                                                                │
│                                                                                                                                    ││                                                                │
│                                                                                       ▼ following · 12 806 lines in memory (cap 50 ││                                                                │
│                                                                                                                                    ││                                                                │
│                                                                                                                                    ││                                                                │
└────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘└────────────────────────────────────────────────────────────────┘
┌─Activity ───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────── enter details · c copy command · ctrl+x cancel running op─┐
│ 14:01:40  up        ✔ 8 services started in 18.2s (pulled 0, built 2)                              $ docker compose up -d                                                                            │
│ 14:01:58  health    ✗ api unhealthy (3 failing probes)                                              ! why                                                                                            │
│ 14:02:05  restart   ✔ worker in 3.1s                                                                $ docker compose restart worker                                                                  │
│ 14:05:40  watch     ● enabled for api, web (web: sync · api: sync+restart, rebuild on go.mod)       $ docker compose watch                                                                           │
│ 14:06:14  watch     ✔ web  synced 2 files in 38ms                                                                                                                                                    │
│ 14:06:16  watch     ◔ api  rebuilding  ━━━━━━━━━━━━━━━━━━━━╺━━━━━━━━━━━━━━━━━━━  step 7/12  go build ./...  9.4s                                                                                     │
│                                                                                                                                                                                                      │
└──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
 › r restart  b rebuild  s stop  e shell  o open  l logs  ! why  W watch  U up  D down  / search  @ scope  ctrl+p palette  ? help  q quit
 FOLLOW ●   SCOPE all (8)   FOCUS api   WATCH on (2 services)   OPS 1 running   MOUSE on (M releases)                                                                     problems: 1 (! cycles)
```

**80×24 — the same moment in compact mode.** There is no focus card, the
strip is condensed, and the banner and activity take 4 lines.

```text
 ◆ shop · watch ● · ✔5 ●2 ✗1                              engine ● 14:06
 ‹1✗api› 2✔cache 3✔db 4●mail 5✔proxy 6✔queue 7✔web 8●worker      logs: all
 ✗ api unhealthy — healthcheck failed 3× (HTTP 503) · ! why
─ logs ───────────────────────────────────────────── t time · w wrap · @ scope
api    ERROR pool: timeout acquiring connection (max=10, waited=5s)
api    ERROR http: GET /orders/9932 500 5002ms
proxy  172.18.0.1 - GET /api/orders/9932 500 5004ms
cache  1:M * 10 changes in 300 seconds. Saving...
worker job=4503 picked from queue=emails
api    INFO  http: GET /health 503 5001ms
mail   [smtpd] message received from worker@shop.local to c***@exa…
worker job=4503 done in 3.1s
web    ── watch: synced 2 files (src/app/checkout/page.tsx, …) ──
web    ✓ Compiled /checkout in 402ms (812 modules)
api    ── watch: go.mod changed → rebuilding api ──
api    INFO  http: GET /orders/9933 200 15ms
api    INFO  http: GET /health 503 5001ms
db     LOG:  duration: 1.551 ms  statement: SELECT count(*) FROM jobs
                                                  ▼ following · 12 806
─ activity ─────────────────────────────────────────────────────────────────
 14:06:14 watch ✔ web synced 2 files in 38ms
 14:06:16 watch ◔ api rebuilding ━━━━━━━━━╺━━━━━━━━ 7/12 9.4s
 › r restart b rebuild e shell ! why W watch U up D down @ scope ? help
 FOLLOW ● SCOPE all FOCUS api WATCH on OPS 1
```

**80×24 — J2: `!` opens the diagnosis card.**

```text
 ◆ shop · watch ● · ✔5 ●2 ✗1                              engine ● 14:06
 ┌─Why is api unhealthy? ─────────────────────────────────────── 1/1 problems─┐
 │ ✗ unhealthy for 2m14s · failing streak 3 · restarts 0 · OOM no             │
 │                                                                            │
 │ Healthcheck  curl -fsS http://localhost:8080/health                        │
 │              every 10s · timeout 3s · retries 3 · start period 20s         │
 │  14:06:11  exit 22  curl: (22) The requested URL returned error: 503       │
 │  14:06:01  exit 22  curl: (22) The requested URL returned error: 503       │
 │  14:05:51  exit 22  curl: (22) The requested URL returned error: 503       │
 │  14:03:41  exit 0   {"status":"ok"}                                        │
 │                                                                            │
 │ Errors in the last 200 lines of api logs (2)                               │
 │  14:06:07  ERROR pool: timeout acquiring connection (max=10, waited=5s)    │
 │  14:05:52  ERROR pool: timeout acquiring connection (max=10, waited=5s)    │
 │                                                                            │
 │ Dependencies  db ✔ healthy · cache ✔ healthy                               │
 │ Resources     CPU 12.4% · MEM 212M of 512M limit                           │
 │ Events        14:03:51 health_status: unhealthy · 13:56:07 start           │
 │                                                                            │
 │ l api logs  r restart  b rebuild  e shell  c config  y copy  esc close     │
 │                                                                            │
 │                                                                            │
 └────────────────────────────────────────────────────────────────────────────┘
 esc close · ! next problem · enter on a line copies it
```

**80×24 — J4: verb-first target picker** (`r`, then `8` for worker, or
`enter` for the focused api).

```text
 ◆ shop · watch ● · ✔5 ●2 ✗1                              engine ● 14:06
 ‹1✗api› 2✔cache 3✔db 4●mail 5✔proxy 6✔queue 7✔web 8●worker      logs: all
 ✗ api unhealthy — healthcheck failed 3× (HTTP 503) · ! why
─ logs ───────────────────────────────────────────── t time · w wrap · @ scope
api    ERROR pool: timeout acquiring connection (max=10, waited=5s)
api    ERROR http: G┌─restart › which service? ────────────┐
proxy  172.18.0.1 - │ enter  api (focused)                 │
cache  1:M * 10 chan│                                      │
worker job=4503 pick│ 1 ✗ api        5 ✔ proxy             │
api    INFO  http: G│ 2 ✔ cache      6 ✔ queue             │
mail   [smtpd] messa│ 3 ✔ db         7 ✔ web               │**@exa…
worker job=4503 done│ 4 ● mail       8 ● worker            │
web    ── watch: syn│                                      │…) ──
web    ✓ Compiled /c│ type to filter · a all · esc cancel  │
api    ── watch: go.│ $ docker compose restart <service>   │
api    INFO  http: G└──────────────────────────────────────┘
api    INFO  http: GET /health 503 5001ms
db     LOG:  duration: 1.551 ms  statement: SELECT count(*) FROM jobs
                                                  ▼ following · 12 806
─ activity ─────────────────────────────────────────────────────────────────
 14:06:14 watch ✔ web synced 2 files in 38ms
 14:06:16 watch ◔ api rebuilding ━━━━━━━━━╺━━━━━━━━ 7/12 9.4s
 › r restart b rebuild e shell ! why W watch U up D down @ scope ? help
 FOLLOW ● SCOPE all FOCUS api WATCH on OPS 1
```

### Journeys (fixture keystrokes)

| Journey | Keys | Count | Notes |
|---------|------|-------|-------|
| J1 Start | `U` | 1 | The launchpad turns into the cockpit. Chips go `·` → `◔` → `✔`, and the Activity line shows `up` progress (pull/build collapsed per service) |
| J2 Unhealthy | `!` | 1 | Opens the diagnosis card for the first problem: probe log, recent errors, dependencies, events. `!` again cycles to the next problem |
| J3 Logs of 3 | `1` `3` `8` | 3 | The first digit solos api, then db and worker are added. Beyond 9 services: `@` + fuzzy multi-select (about 10 keys for 3 targets) |
| J4 Restart | `r` `8` | 2 | In general: `r` `w` `o` `enter` = 4. On the focused service: `r` `enter` |
| J5 Watch | `W` | 1 | Starts `Watch()` (after a detached `up` if needed). Activity shows sync and rebuild with progress, and the logs show separators |
| J6 Clean up | `D` `y` | 2 | Shared dialog. `v` adds volumes (+1) |
| **Total** | | **10** | Worst journey: 3, so the budget is met with margin |

### Keymap

| Scope | Keys |
|-------|------|
| Global | `1`–`9` show/hide service N in the logs (first press solos) · `0` all services · `←→` or `tab`/`shift+tab` move focus · `@` scope picker (fuzzy, multi-select) · `!` diagnose the next problem · `enter` focus card (`[` `]` tabs) · `U` up · `W` watch on/off · `D` down (confirm) · `ctrl+p` palette (every verb, including pull, build `--no-cache`, config, top, images, volumes) · `?` help · `M` mouse · `q` quit |
| Verbs (open the target picker; `enter` = focused) | `r` restart · `b` rebuild (up `--build`) · `s`/`S` stop/start · `p` pause/unpause · `e` shell · `o` open port · `R` force-recreate (confirm) · `x` remove stopped containers (confirm) · `ctrl+k` kill (confirm) |
| Direct (no picker) | `l` solo the focused service's logs |
| Logs | `/` search · `n`/`N` · `f` follow/pause (scrolling up pauses, `G`/`end` resumes) · `t` timestamps · `w` wrap · `c` copy line · `pgup`/`pgdn` · `g`/`G` |
| Activity (`a` focuses it) | `↑↓` · `enter` full operation output (for example the build log) · `c` copy the CLI equivalent · `ctrl+x` cancel a running operation |
| Picker | digit / `enter` / type to filter · `space` multi-select · `a` all · `esc` cancel |

### State machine

```mermaid
stateDiagram-v2
  [*] --> Resolving
  Resolving --> EngineDown: ping fails
  EngineDown --> Resolving: ping ok / r
  Resolving --> Launchpad: project has no containers
  Resolving --> Cockpit: containers exist
  Launchpad --> Cockpit: U / W (up runs in Activity)
  Cockpit --> Launchpad: containers gone (down here or elsewhere)
  state Cockpit {
    [*] --> Following
    Following --> Paused: f / scroll up
    Paused --> Following: f / G / end
    Following --> Searching: /
    Searching --> Following: enter (matches kept) / esc
  }
  Cockpit --> Picker: r b s S p e o R x ctrl+k
  Picker --> Cockpit: safe verb + target (operation starts) / esc
  Picker --> Confirm: target chosen for R / x / ctrl+k
  Cockpit --> Confirm: D
  Confirm --> Cockpit: y (armed after 1s) / esc
  Cockpit --> Diagnosis: !
  Diagnosis --> Diagnosis: ! (next problem)
  Diagnosis --> Picker: r / b / e (target preset)
  Diagnosis --> Cockpit: esc / l (solo its logs)
  Cockpit --> Card: enter
  Card --> Cockpit: esc
  Cockpit --> Overlay: ctrl+p / @ / ?
  Overlay --> Cockpit: esc / enter
  Cockpit --> Shell: e + target (terminal released)
  Shell --> Cockpit: shell exits
  Cockpit --> Stale: engine lost
  Stale --> Cockpit: reconnected (logs and events re-armed)
  Cockpit --> [*]: q (confirms if operations are running)
```

Two concurrent regions run alongside the screens:
* **Operations:** `queued → running → done | failed | cancelled`. Each
  operation has its own `api.Compose` and `EventProcessor`.
* **Watch:** `off → starting → on ⇄ (syncing | rebuilding) → off`. Toggling
  cancels the watch context; the stack stays up.

### Compose data and API specific to C

On top of the common table (§1.9):
* **Logs:** follow **all** services by default, with `Tail: 200` at start.
  A re-arm loop (G5) feeds a shared ring buffer (50 000 lines total, capped
  per service so one chatty service can't evict the rest). Scope and search
  filter the buffer and never re-query the engine.
* **Strip and banner:** `Ps` once, then `Events`. Health transitions come
  from `health_status: *` actions, `die`/`oom` from their actions, with a
  debounced `Ps` re-sync on bursts.
* **Diagnosis:** Engine `ContainerInspect` on demand (G2), the service's
  buffered log lines (error-line heuristic, labelled as such), the
  dependency states from the model plus `Ps`, and recent `Events`.
* **Stats:** **only for the focused service** (one Engine stream, G1). This
  is the cheapest of the three proposals.
* **Watch:** detached `Up` if needed, then `Watch(LogTo: activity parser)`
  (G3, G9). Rebuild progress comes from the operation's `EventProcessor`
  plus `BuildOptions.Out` set to the activity's detail log.

### Risks

* **50+ services:** the strip cannot show 50 chips.
  * Mitigation: past the available width, the strip collapses to
    "problems first + counts" (`✗ api  ↻ worker  … 46 ✔ 2 ●`).
  * Digits address only the first 9 services in file order, and `@` takes
    over beyond that.
  * J3 at scale costs about 10 keys. A and B pay a similar cost.
* **The heaviest default log load:** following all services.
  * Mitigations: a ring buffer with per-service caps, render coalescing
    (≤ 30 frames/s, one frame per batch of lines), and only the visible
    window rendered.
  * The first frame does not wait for logs: the strip comes from the model
    and `Ps`, and logs stream in afterwards.
  * Criterion 5 is scored 3 until measured.
* **Watch status depends on parsing free text** (G3). Mitigation: unit tests
  pin today's strings, and GAPS.md asks for structured watch events.
* **The error-line heuristic can mislead** (it looks for `ERROR`, `FATAL`,
  `panic`, `Exception`, `Traceback`). Mitigation: it is labelled
  "heuristic", and the raw last lines are always one key away (`l`).
* **Verb-first is unfamiliar to lazydocker users.** Mitigation: `enter` in
  the picker picks the focused service, so object-first habits cost one
  extra key, and the picker teaches the target set and the CLI.
* **Positioning against `up`'s attached mode** is a product question. C does
  not change `up` (black-box rule). It is the richer sibling, and the
  question of whether `up` should someday offer to "open in TUI" is out of
  scope.

### Effort: **M**

C has the fewest distinct views: strip, log canvas, focus card with tabs,
activity, picker, diagnosis, palette and confirm. The heavy parts are the log
engine (ring buffer, re-arm, search) and the operation runner (per-operation
`EventProcessor`, prompt bridge). Every UX needs both of those anyway.

---

## 5. Scoring

The scores are **design-time estimates (I)**. Phase 3's exit tests replace
criteria 1, 3, 5 and 8 with measurements.

| # | Criterion | A · Deck | B · Navigator | C · Cockpit |
|---|-----------|:-------:|:-------------:|:-----------:|
| 1 | Time to first useful screen | **3**: many panels to fill; stats and resources arrive late | **5**: one table from one `Ps` | **4**: strip from model + `Ps`; logs stream in after the first frame |
| 2 | Discoverability without docs | **4**: titled, numbered panels; footer; `.` action menu; mouse | **3**: the power is behind `:` and aliases; per-view legend only | **4**: the banner names the next key; pickers show targets and the CLI; footer; palette. J3 digits are learned from the strip hint at wide sizes, or through `@` |
| 3 | Keystrokes (Σ / worst) | **4**: 13 / 6 | **1**: 15 / 7, J3 over budget | **5**: 10 / 3 |
| 4 | Density vs overload | **3**: superb at 200×50; nested tabs hide state at 80×24 | **4**: one dense table; detail needs a drill-down | **4**: everything for J1–J6 fits 80×24; wide adds the focus card |
| 5 | Responsiveness, 50+ containers and chatty logs | **3**: stats for every row, logs, events and resources in parallel | **4**: only the current view streams | **3**: all-service log follow by default (mitigated, still to be measured) |
| 6 | Destructive-action safety | **4**: graded keys + shared dialog; object-first single keys act immediately on the selection | **5**: `ctrl`-chords for destructive actions + shared dialog + `--read-only` | **5**: shared dialog + `--read-only`; every verb names its target before running |
| 7 | Visual consistency | **3**: the most component types to keep aligned | **5**: one table grammar everywhere | **4**: few components; the strip and activity are bespoke |
| 8 | Resilience | **4**: shared design; the most streams to re-arm | **4**: shared design; multi-project adds failure modes | **4**: shared design; relies on the log re-arm loop (G5) |
| | **Total / 40** | **28** | **31** | **33** |

Keystroke detail (fixture, §1.6):

| Journey | A | B | C |
|---------|:-:|:-:|:-:|
| J1 Start | 1 | 1 | 1 |
| J2 Unhealthy | 1 | 2 | 1 |
| J3 Logs of 3 | 6 | 7 ✗ | 3 |
| J4 Restart | 2 (general 5) | 2 (general 5) | 2 (general 4) |
| J5 Watch | 1 | 1 (+4 for the full stream) | 1 |
| J6 Clean up | 2 | 2 | 2 |
| **Σ** | **13** | **15** | **10** |

## 6. Recommendation

**Build C · Cockpit.** Trade-offs, plainly:

* **What we gain:**
  * The best keystroke economy (10, worst journey 3).
  * The best fit at 80×24.
  * The cheapest effort (M).
  * A product that differentiates on Compose's own concepts: watch,
    healthchecks with dependencies, build progress, and the CLI equivalent
    of every action.
* **What we give up:**
  * A's ambient "see everything" dashboard. Resources (volumes, networks,
    images) are reachable from the palette but not on screen.
  * B's multi-project browser. C stays one project per session, like every
    Compose command.
* **What we must prove early:** the all-services log follow at scale
  (criterion 5). The first implementation PR after the skeleton should be
  the log engine, with a load test (60 containers, 2 000 lines/s) against
  the criterion-5 thresholds.
* **What we borrow** (additions to C, not a hybrid):
  * the `ctrl+p` palette from B;
  * the inspector tabs from A, inside the focus card.

If the human prefers A or B instead:
* **B** needs a fix for J3 before phase 3, for example "`l` on a filtered
  view follows every visible row", to get back under N.
* **A** fits the budget as designed.

Next, in phase 3, once a UX is chosen:
* an architecture section with an ADR;
* `GAPS.md`, seeded from §1.10;
* a PR plan with acceptance criteria;
* the six journeys as teatest scripts, which enforce N;
* VHS tapes that double as demos and `.ascii` goldens.

## 7. Decisions requested

1. **Choose the UX: A, B or C.** C is recommended.
2. **Command name:** `docker compose tui` (recommended), or another from §1.1.
3. **Registration shape:** one adapter file `cmd/compose/tui.go` plus
   `internal/tui/` plus one `AddCommand` line (recommended, §1.3). The
   alternative is a strict "directory + one line" layout, which needs
   re-implementing project resolution and accepting drift from the other
   commands.
4. **Keystroke budget:** N = 6 per journey and Σ ≤ 20 (§1.6), as the exit
   criterion.
5. **Dependencies:** Bubble Tea v2, Bubbles v2, Lip Gloss v2 and teatest v2
   (pinned) are in. Glamour and Huh are out for v1 (§1.4).
