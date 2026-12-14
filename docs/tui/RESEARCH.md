# Compose TUI — Phase 1: prior-art research

Status: research input for [UX_PROPOSALS.md](UX_PROPOSALS.md). It does not
decide anything; the human picks the UX after reading both documents.

## How to read this document

Research done on 2026-12-14. The sandbox had internet access, so most claims
were checked against primary sources (official READMEs, docs sites, keybinding
files in the projects' repositories). Every claim carries a label:

| Label | Meaning |
|-------|---------|
| **V** | Verified: the cited source was fetched and read during this research. |
| **R** | Recall: from prior knowledge of the tool, **not** re-fetched. Treat as likely but unconfirmed. |
| **I** | Inference: our reading of the facts, not a claim about the tool. |

Not verified: screenshots or recordings. No tool was run in the sandbox. Layout
descriptions come from documentation, not from screens we watched. Absence
claims ("no NO_COLOR option") only mean the fetched document does not mention it.

Each tool is reviewed on seven dimensions: **layout**, **navigation**,
**discoverability**, **density**, **live data**, **destructive-action safety**,
**colour & typography**. The [synthesis table](#synthesis-pattern--why--applicability--cost)
at the end lists the reusable patterns, why they work, how they apply to
Compose, and what they cost.

---

## 1. lazydocker — the closest prior art

Sources: [LD-K] <https://github.com/jesseduffield/lazydocker/blob/master/docs/keybindings/Keybindings_en.md>,
[LD-C] <https://github.com/jesseduffield/lazydocker/blob/master/docs/Config.md>,
[LD-R] <https://github.com/jesseduffield/lazydocker/blob/master/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | A fixed left column of stacked side panels (Project, Services, Containers, Images, Volumes, Networks) next to one large main panel with tabs, switched with `[`/`]` (V LD-K). The side column is `sidePanelWidth` = 0.333 of the width. `expandFocusedSidePanel` gives an accordion (V LD-C). Three screen modes (normal, half, fullscreen) are cycled with `+`/`_` (V LD-K). The main-panel tabs are Logs, Stats, Env, Config and Top (R). |
| Navigation | `1`–`6` focus a panel, `enter` focuses the main panel and `esc` returns. `/` filters the focused list (V LD-K). The mouse is on by default. `gui.ignoreMouseEvents` turns it off to allow text selection (V LD-C). There is no command palette (R). |
| Discoverability | A bottom line shows key hints and status (`showBottomLine`) (V LD-C). Action menus group the less frequent actions: `R` restart options, `b` bulk commands, `c` predefined custom commands (V LD-K). An in-app menu lists the bindings of the focused panel (R; the generated keybindings file is titled "Lazydocker menu"). |
| Density | Health can be shown as `long`, `short` or `icon` (`containerStatusHealthStyle`). Long registry prefixes can be abbreviated (`replacements.imageNamePrefixes`). `e` hides stopped containers (V LD-C, LD-K). |
| Live data | Service logs come from `docker compose logs --since=60m --follow <svc>`. The 60-minute default exists "so that we're not putting too much strain on the machine" (V LD-C, LD-R). Stats are configurable ASCII graphs, CPU% and MEM% by default (V LD-C). The README FAQ says wrapping the main panel can cost CPU (V LD-R). |
| Destructive safety | Service keys separate `d` (remove containers) from `D` (down project), and `u` (up service) from `U` (up project) (V LD-K). Separate `down` and `downWithVolumes` command templates exist (V LD-C). Removal asks for confirmation (R). |
| Colour | Active border green+bold, selected line blue background, border style rounded/single/double/hidden. Attributes can be `reverse` "for high-contrast" (V LD-C). No light/dark or `NO_COLOR` option is documented (V, absence). |
| Compose integration | Shells out to `docker compose` command templates: `up -d`, `down`, `down --volumes`, `restart <svc>`, `up -d <svc>`, `up -d --build <svc>`, `up -d --force-recreate <svc>`, `logs`, `config --quiet`, `top <svc>` (V LD-C). Services panel keys: `u` up svc, `U` up project, `d` rm, `D` down, `s` stop, `S` start, `p` pause, `r` restart, `R` restart options, `a` attach, `m` logs, `E` exec shell, `w` open in browser, `c` custom cmd, `b` bulk (V LD-K). |

Takeaway (I): lazydocker proves the demand and gives Compose users a key
vocabulary they may already know (`u`/`U`, `d`/`D`, `r`, `E`, `w`). But Compose
is a side concern there. It has no watch mode, no explanation of why a service
is unhealthy, no dependency view, and it shows build and pull progress only as
subprocess output.

## 2. lazygit — the reference for panel UX and safety

Sources: [LG-C] <https://github.com/jesseduffield/lazygit/blob/master/docs/Config.md>,
[LG-K] <https://github.com/jesseduffield/lazygit/blob/master/docs/keybindings/Keybindings_en.md>

| Dimension | Findings |
|-----------|----------|
| Layout | Side panels, where several views can share one panel as tabs, plus a main panel (V LG-C). Screen modes normal/half/full via `+`/`_` (V LG-K). `portraitMode: auto` stacks the UI vertically when width ≤ 84 and height ≥ 46. `mainPanelSplitMode: flexible` splits horizontally or vertically depending on the aspect ratio (V LG-C). An 8-line command log shows which git commands ran (V LG-C). |
| Navigation | Panel jumps `1`–`5`, shown in window titles (`showPanelJumps`). `/` filters with substring (smart-case, multi-term) or fuzzy matching. The mouse is on by default. `:` runs a shell command (V LG-C). All keys can be remapped (V LG-C). |
| Discoverability | `?` opens the keybindings menu for the current context (V LG-K). It also has a bottom key line, startup tips and a "5 of 20" list footer (V LG-C). The keybindings menu can be searched with `/` (R). |
| Density | Short hashes, author initials (`commitAuthorShortLength: 2`), no icons by default (`nerdFontsVersion` empty) (V LG-C). |
| Live data | `autoFetch`, `autoRefresh`, detection of external changes, and a spinner (180 ms) for running actions (V LG-C). |
| Destructive safety | Confirmations are on by default, with one opt-out flag per warning (`skipDiscardChangeWarning`, `skipStashWarning`, …) (V LG-C). `z` undoes and `Z` redoes using the reflog (V LG-K). |
| Colour | `colorScheme: auto|dark|light`. Auto queries the terminal background and assumes dark if there is no answer. Separate `darkTheme`/`lightTheme` (V LG-C). The selected-line colour is computed from the terminal background on light terminals (V LG-C). No `NO_COLOR` mention (V, absence). |

Takeaway (I): lazygit is the benchmark for being safe without nagging:
confirm by default, let users opt out, offer undo where the domain allows it.
Compose can't undo a `down -v`, so confirmation has to carry the safety there.
Its command log is a strong trust pattern: users see the exact CLI command
behind each action and can learn it.

## 3. k9s — the resource-browser reference

Sources: [K9-C] <https://k9scli.io/topics/commands/>, [K9-H] <https://k9scli.io/topics/hotkeys/>,
[K9-R] <https://raw.githubusercontent.com/derailed/k9s/master/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | A header (cluster info, hotkey hint menu, logo), a full-width resource table, breadcrumbs and a flash/status line. The skin schema names `frame.menu`, `frame.crumbs`, `frame.title` and `frame.status` (V K9-R). UI flags `logoless`, `crumbsless`, `headless` and `defaultsToFullScreen` reclaim space (V K9-R). |
| Navigation | `:` command mode takes a resource name, plural, short name or alias, with arguments: `:pod ns-x`, `:pod /fred`, `:pod app=fred,env=dev`, `:pod @ctx1`, `:ctx`, `:xray deploy` (V K9-C). `/` filters by regex, `/!` inverts, `/-l` filters by label selector, `/-f` is fuzzy (V K9-C). `esc` backs out of a view, command or filter (V K9-C). `enter` drills down to containers (R). |
| Discoverability | `?` shows the active mnemonics, `ctrl-a` lists all resource aliases (V K9-C). The header always shows the hotkeys of the current view (V K9-R `frame.menu`). Custom hotkeys and plugins appear in `?` (V K9-H, K9-R). |
| Density | Table-first, `refreshRate: 2` seconds (V K9-R). Wide columns with `ctrl-w`, sort by CPU/MEM with `shift-c`/`shift-m`, `ctrl-z` shows only faulty resources (R). |
| Live data | The logger has `tail: 100`, `buffer: 5000`, `sinceSeconds`, `textWrap`, `disableAutoscroll`, `showTime` (V K9-R). The log view toggles autoscroll (`s`), wrap (`w`), timestamps (`t`) and fullscreen (`f`), and `0`–`4` set the time window (R). |
| Destructive safety | `ctrl-d` deletes through a confirm dialog (TAB then ENTER). `ctrl-k` kills without one. `--readonly` disables every mutating command (V K9-C). Plugins declare `confirm` and `dangerous` (V K9-R). |
| Colour | YAML skins, per context or `K9S_SKIN`. `default` means a transparent background. Semantic status colours for new, modify, add, error, kill and completed. CPU/MEM thresholds warn at 70 and are critical at 90 (V K9-R). |
| Resilience | `maxConnRetry: 5` (V K9-R). A "connection lost" indicator (R). |

Takeaway (I): k9s shows that one command line (`:`) plus one filter syntax
(`/`) can address hundreds of resources without a mouse. Ctrl-chorded
destructive keys and a global `--readonly` mode are safety patterns worth
copying. The learning curve is steep: it pays off for daily operators, less
for a developer who opens the tool twice a week.

## 4. btop

Source: [BT] <https://raw.githubusercontent.com/aristocratos/btop/main/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | Boxes (cpu, mem, net, proc) arranged by up to 9 layout presets, configurable with `presets = "cpu:1:default,proc:0:default …"`, and `-p <id>` picks one at startup (V BT). |
| Navigation | `vim_keys` is optional, and `h`/`k` then move to shift because they clash with help/kill. "Full mouse support: all buttons with a highlighted key are clickable" (V BT). |
| Discoverability | The highlighted letter in a box title is that box's key, so the UI is its own legend. A "game inspired menu system" (V BT). |
| Density | Braille graphs (highest resolution), `block` or `tty` symbols, per box (V BT). |
| Live data | `update_ms = 2000` by default, with at least 2000 ms advised for graph quality. `terminal_sync` reduces flicker (V BT). |
| Destructive safety | A signal menu for kill (R). |
| Colour | `.theme` files. Truecolour falls back to the 256-colour cube. `-t`/`force_tty` gives 16 colours with a TTY theme, and `theme_background=false` gives a transparent background (V BT). |

Takeaway (I): btop is the best case of "the label is the shortcut" (a
highlighted letter in each box title) and of graceful colour degradation. Its
2 s sampling advice also applies to Docker stats. The Engine stats stream
already ticks at about 1 s (R), so faster rendering buys nothing.

## 5. htop

Source: [HT] <https://raw.githubusercontent.com/htop-dev/htop/main/htop.1.in>

| Dimension | Findings |
|-----------|----------|
| Layout | A meters header, the process table, and an F-key function bar: F1 Help, F2 Setup, F3 Search, F4 Filter, F5 Tree, F6 Sort, F9 Kill, F10 Quit. `--no-function-bar` hides it (V HT). |
| Navigation | Arrows, Alt-hjkl, PgUp/PgDn, horizontal scroll, typing digits jumps to a PID. The mouse can be disabled with `-M` (V HT). |
| Discoverability | The function bar is the archetypal always-visible key footer (V HT). |
| Density | F2 Setup picks the columns and their order. The `I`/`N`/`M`/`P`/`T` keys sort (V HT). |
| Live data | `-d` sets the delay. `Z` pauses updates, `F` follows the selected process when re-sorting moves it, `-H` highlights new and old processes (V HT). |
| Destructive safety | F9 opens a signal menu. Space tags rows so one action applies to all of them. `--readonly` (V HT). |
| Colour | `-C` monochrome, `-U` ASCII-only meters, semantic colours (V HT). |

Takeaway (I): from htop, borrow *pause updates* (`Z`) and *follow the
selection* (`F`). A table that re-sorts under the cursor every second is the
classic live-data bug.

## 6. dive

Source: [DV] <https://raw.githubusercontent.com/wagoodman/dive/main/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | Two panes. On the left, the layer list with layer details and an image-efficiency score. On the right, the file tree for the selected layer (V DV). `pane-width` is configurable (V DV). |
| Navigation | `tab` switches panes. `j`/`k` or arrows move, `u`/`d` page. `ctrl+f` filters files and `esc` closes the filter. Keys are rebindable in YAML (V DV). |
| Discoverability | A footer of key hints, taken from the first binding of each action (V DV). |
| Density | Toggles show or hide added, removed, modified and unmodified files (`ctrl+a`/`r`/`n`/`u`), file attributes (`ctrl+b`), and wrap (`ctrl+p`) (V DV). |
| Live data | None: it is a static analysis. `CI=true dive <image>` skips the UI and returns a pass/fail exit code (V DV). |
| Destructive safety | Read-only. The only side effect is extracting a file (`ctrl+e`) (V DV). |
| Colour | Diff colours for added, removed and modified files (R). |

Takeaway (I): dive is a deep inspector for one object. The same program also
works headless, so the UI is optional. For Compose, its "two synchronised
panes, toggle filters" model fits an *inspect one service* screen (config,
env, mounts, ports) better than it fits a whole dashboard.

## 7. ctop

Source: [CT] <https://raw.githubusercontent.com/bcicen/ctop/master/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | A grid of containers, each row with live metrics, plus a single-container view (`o`) (V CT). |
| Navigation | `enter` opens a container menu. `a` toggles all containers, `f` filters, `s` picks the sort field and `r` reverses it. `l` shows logs (`t` timestamps), `e` opens an exec shell, `c` configures columns and `S` saves the config (V CT). |
| Discoverability | `h` help (V CT). |
| Density | Rows have CPU/MEM/NET/IO gauges or sparklines (R). |
| Live data | Docker and runC connectors (V CT). |
| Destructive safety | The container menu holds start, stop, pause, restart and remove (R). |
| Colour | `-i` inverts colours for light terminals (V CT). |

Takeaway (I): ctop's `enter` opens an *action menu on the row*, so verbs live
next to their object. It is a gentler discoverability model than memorising
keys. The project is mostly unmaintained (R).

## 8. oxker

Source: [OX] <https://raw.githubusercontent.com/mrjackwills/oxker/main/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | A container table, a commands panel and a logs panel. `-`/`=` shrink or grow the logs panel and `\` toggles it (V OX). CPU/MEM charts (R). |
| Navigation | `tab`/`shift+tab` cycle panels, a click selects a panel, `j`/`k`, mouse wheel, `←`/`→` scroll horizontally. `1`–`9` sort by a column and `0` resets the sort. `/` or `F1` filters, `#` searches logs (V OX). |
| Discoverability | `h` help (V OX). |
| Density | Raw log mode (`-r`) versus ANSI-stripped, which is the default. `-t` drops timestamps (V OX). |
| Live data | `-d` sets the minimum update interval (below 1000 ms is ignored). `-l` caps log lines, default 25 000. `s` saves logs to a file. `m` toggles mouse capture **so text can be selected** (V OX). |
| Destructive safety | `--read-only` hides the commands panel (V OX). Delete asks for confirmation (R). |
| Colour | `-c` colours logs. Configurable colour scheme and keymap (V OX). |
| Resilience | `--host` / `$DOCKER_HOST`, including `ssh://` (V OX). |

Takeaway (I): oxker covers two practical problems that most TUIs ignore. It
**caps log memory** (25 000 lines) and lets the user **release the mouse** to
copy text. Both are mandatory for chatty Compose logs.

## 9. gh-dash — the Charm-stack reference

Sources: [GD-R] <https://raw.githubusercontent.com/dlvhdr/gh-dash/main/README.md>,
[GD-K] keybinding docs under <https://github.com/dlvhdr/gh-dash/tree/main/docs/src/content/docs/getting-started/keybindings>
(`global.mdx`, `navigation.mdx`, `preview.mdx`, `selected-pr.mdx`)

| Dimension | Findings |
|-----------|----------|
| Layout | PR and Issue views (`s` switches). Config-defined sections act as tabs (`h`/`l`). A table plus a preview pane, toggled with `p`, with `P` to move it. The preview pane has tabs, switched with `[`/`]` (V GD-K). |
| Navigation | `j`/`k`/arrows, `g`/`G` (home/end). `/` focuses a search box that takes GitHub query syntax, and `enter` re-runs the section (V GD-K). |
| Discoverability | `?` toggles a help menu listing the available keys (V GD-K). |
| Density | Configurable table columns (`width`, `hidden`) (R). |
| Live data | `r` refreshes the section, `R` refreshes all sections (V GD-K). A periodic refetch interval (R). |
| Destructive safety | "Since v3.10.0 … the dashboard displays a confirmation prompt" for state-changing PR commands such as close and reopen (V GD-K selected-pr). |
| Colour | Theme section in YAML. Markdown is rendered with Glamour (V GD-R: stack is Bubble Tea, Lip Gloss, Glamour). |

Takeaway (I): gh-dash proves that the exact stack we must use (Bubble Tea +
Lip Gloss + Glamour) supports a polished table + preview + tabs dashboard. The
*sections defined by saved queries* idea maps well to "views" of a Compose
project (all, unhealthy, changed since last up).

## 10. yazi

Sources: [YZ-Q] <https://yazi-rs.github.io/docs/quick-start>, [YZ-F] <https://yazi-rs.github.io/features>

| Dimension | Findings |
|-----------|----------|
| Layout | Miller columns (parent / current / preview) with a scrollable preview. Tabs (`t`, `1`–`9`, `[`/`]`). A task manager opens with `w` (V YZ-Q, YZ-F). |
| Navigation | `h`/`j`/`k`/`l` or arrows, `gg`/`G`. Multi-key chords group families of actions (`g…` goto, `c…` copy, `,…` sort). `z` jumps via fzf and `Z` via zoxide (V YZ-Q). |
| Discoverability | `F1` or `~` opens the help menu (V YZ-Q). A which-key style popup completes chords (R). |
| Density | Incremental find shows the current match and the total (V YZ-F). |
| Live data | An async task system with real-time progress and cancellation (V YZ-F). Async previews (R). |
| Destructive safety | **Two separate keys:** `d` moves to the trash (reversible) and `D` deletes permanently (V YZ-Q). Permanent delete asks for confirmation (R). |
| Colour | Themes called "flavors" (V YZ-Q). Nerd Font icons (R). |

Takeaway (I): yazi teaches *reversibility-graded keys*. The lowercase key does
the recoverable action and the uppercase key the irreversible one. It also
shows a visible task manager for long operations. In Compose, `stop`
(recoverable) and `down -v` (destroys data) deserve the same grading.

## 11. atuin

Source: [AT] <https://docs.atuin.sh/latest/configuration/config/>

| Dimension | Findings |
|-----------|----------|
| Layout | Renders **inline** below the prompt, up to `inline_height` lines (default 40, `0` means fullscreen). `style: compact|full|auto`, where auto falls back to compact on short terminals. `auto_hide_height` drops chrome below 8 rows, and `invert` moves the search bar to the top (V AT). |
| Navigation | Typing *is* the navigation: prefix, fulltext or fuzzy search (fzf syntax `'exact ^prefix suffix$ !not a|b`). `ctrl-r` cycles the filter scope: global, host, session, directory, workspace (V AT). |
| Discoverability | An optional help row (`show_help`) and tabs (`show_tabs`) (V AT). |
| Density | Configurable columns. The command column takes the remaining width and the directory column is truncated (V AT). |
| Live data | A daemon keeps an in-memory index for fast fuzzy search (V AT). |
| Destructive safety | `secrets_filter` and `history_filter`. `esc` returns the original command line untouched (V AT). |
| Colour | Themes, with syntax highlighting in ANSI palette colours so it follows the terminal scheme. `prefers_reduced_motion` (V AT). |

Takeaway (I): atuin shows that a TUI need not take over the screen. Inline
rendering costs the user nothing: their scrollback survives, and the time to
first useful screen is near zero. A Compose tool could do the same for short
tasks such as "pick services to restart", and keep fullscreen for monitoring.

## 12. Posting (Textual)

Sources: [PO-N] <https://posting.sh/guide/navigation/>, [PO-P] <https://posting.sh/guide/command_palette/>,
[PO-T] <https://posting.sh/guide/themes/>

| Dimension | Findings |
|-----------|----------|
| Layout | A collection sidebar (`ctrl+h` hides it), a URL bar, and request and response panels, stacked or side by side. `alt+z` expands a panel, and the dividers can be dragged with the mouse (V PO-N). |
| Navigation | `ctrl+p` opens a **command palette**: fuzzy search over every command, each shown with its shortcut. Some rare actions are *only* in the palette (V PO-P). `ctrl+o` turns on **jump mode**, which puts a label over every focusable target (V PO-N). Everything is clickable as well (V PO-N). |
| Discoverability | A contextual footer with the most useful keys for the focused widget, and `F1` lists all shortcuts (V PO-N). |
| Density | A request in flight is marked `…` on its tab (V PO-N). |
| Live data | Requests are async per tab. Focus is not stolen when a response arrives (`focus.on_response`), and `esc` cancels (V PO-N). |
| Destructive safety | Closing a tab with unsaved changes asks Save / Discard / Esc. `ctrl+shift+t` reopens closed tabs (V PO-N). |
| Colour | 37 themes, 9 of them light. The palette previews a theme live and `esc` reverts. HTTP methods have semantic colours. Nerd Font icons are optional and only on by default in Ghostty (V PO-T). |

Takeaway (I): Posting combines three discoverability layers that reinforce
each other: a contextual footer, `F1` for all keys, and a palette that
*teaches the shortcut* every time it is used. That layering is the strongest
answer to the "discoverability without docs" criterion. It also shows that
async work must never move the user's focus.

## 13. Modern agentic TUIs (Claude Code, Codex CLI, Crush)

Sources: [CC-I] <https://code.claude.com/docs/en/interactive-mode>, [CC-F] <https://code.claude.com/docs/en/fullscreen>,
[CR] <https://raw.githubusercontent.com/charmbracelet/crush/main/README.md>

| Dimension | Findings |
|-----------|----------|
| Layout | Claude Code has two renderers. The classic one is **inline** and keeps terminal scrollback. The fullscreen one is an alt-screen research preview that removes flicker, adds mouse support and renders only the visible messages, so memory stays flat (V CC-F). Screen-reader mode always uses the classic renderer (V CC-F). Codex CLI is inline by default (R). Crush is a fullscreen Bubble Tea app (R). |
| Navigation | `?` on empty input toggles a shortcut panel, and typing `?` with text inserts the character (V CC-I). `esc` interrupts the running work or closes a dialog, and `esc esc` opens rewind (V CC-I). `ctrl+r` searches history, `ctrl+o` opens the transcript viewer, `ctrl+b` backgrounds a running task (V CC-I). `/` slash commands with autocomplete (R). Crush has a `ctrl+p` palette (R). |
| Discoverability | An always-visible mode indicator, cycled with `shift+tab` (V CC-I). A "? for shortcuts" hint under the prompt (R). |
| Density | Progressive disclosure: repeated tool calls collapse to one line ("Called slack 3 times"), and `ctrl+o` expands them (V CC-I). |
| Live data | Streaming text with a spinner and elapsed time (R). Long commands can be moved to the background and the UI stays usable (V CC-I `ctrl+b`). |
| Destructive safety | A permission prompt before acting: allow once, always allow, or deny (R). `esc` on a permission prompt declines (V CC-I). Permission *modes*, including a plan/read-only mode (V CC-I mode list). **Double-press to confirm** a sweeping action: "Press twice within 3 seconds to confirm" (V CC-I, `ctrl+x ctrl+k`). Rewind and checkpoints act as undo (V CC-I). |
| Colour | `/theme` offers light, dark, colour-blind and ANSI-only themes (R). |

Takeaway (I): agentic TUIs made a few patterns mainstream:
* the user can always interrupt (`esc`), and a long task can be pushed to
  the background;
* the current mode is always on screen;
* the tool asks before it acts, with a remembered "always allow";
* repetitive output collapses and expands on demand;
* the tool can render inline, so it doesn't have to take over the screen.

For Compose, "asks before acting" maps to *showing the exact `docker compose`
command and its blast radius before running it*.

---

## 14. Cross-cutting observations

1. **There are three layout families.** All the surveyed tools fall into one
   of three:
   * *Multi-panel dashboards* (lazydocker, lazygit, btop, oxker) show
     everything at once and switch focus between panels.
   * *Single-table browsers* (k9s, htop, ctop, gh-dash) show one big list and
     drill down into it, with a command or filter line.
   * *Task-centred* tools (atuin, the agentic TUIs, Posting's request focus)
     are built around one activity, often rendered inline.

   The three UX proposals deliberately map to these three families (I).
2. **Discoverability comes in layers.** The best tools stack three layers:
   * an always-visible, *contextual* key footer or header (htop, k9s,
     lazygit, Posting);
   * a `?`/`F1` full list for the current context (lazygit, k9s, gh-dash,
     yazi, Claude Code);
   * a searchable palette that also shows each shortcut (Posting `ctrl+p`,
     k9s `:` with `ctrl-a`).

   No tool relies on one layer alone (V for each tool as cited above; the
   synthesis is I).
3. **`/` means filter everywhere.** lazydocker, lazygit, k9s, gh-dash, yazi,
   htop (F3) and oxker all bind `/` to filter or search the current list (V).
   `esc` means "back out / cancel" everywhere (V k9s, lazydocker, Claude Code,
   Posting, dive).
4. **Live data needs explicit governance.**
   * Every tool that shows logs caps them by default: lazydocker
     `--since=60m`, k9s `tail 100`/`buffer 5000`, oxker 25 000 lines (V).
   * Refresh rates are 1–2 s, and nothing faster is useful (V: btop 2000 ms,
     k9s 2 s, oxker ≥ 1000 ms).
   * Pause and follow controls exist where data moves under the cursor (V:
     htop `Z`/`F`, k9s autoscroll toggle).
5. **Destructive safety is graded, not uniform.**
   * Recoverable actions run immediately.
   * Destructive ones ask for confirmation (k9s `ctrl-d`, lazygit, gh-dash
     ≥ 3.10).
   * Irreversible ones sit on a different, harder key (yazi `d` vs `D`,
     lazydocker `d` vs `D`, k9s plain keys vs `ctrl-` chords) (V).
   * Several tools have a global read-only switch (k9s `--readonly`, htop
     `--readonly`, oxker `--read-only`) (V).
6. **Colour is configurable, but `NO_COLOR` is rarely documented.** None of
   the fetched docs mention `NO_COLOR`. lazygit auto-detects light or dark
   and btop/htop offer monochrome or 16-colour modes (V). For Compose, honour
   `NO_COLOR` and auto-detect the background *by default*, not through a
   config file (I).
7. **The mouse is optional and can be turned off.** Tools that capture the
   mouse provide a way to release it for text selection: oxker `m`,
   lazydocker `ignoreMouseEvents`, htop `-M` (V).
8. **Small terminals are handled explicitly.** lazygit switches to portrait
   mode at ≤ 84 columns. atuin drops chrome below 8 rows. btop has presets.
   k9s has logoless/crumbsless modes (V). At 80×24 a three-panel layout has
   to collapse.

## 15. Stack research (Charm ecosystem), verified 2026-12-14

Module versions were read from `proxy.golang.org` (`@latest` and `.mod`
endpoints) (V). The API facts come from [BT-U]
<https://raw.githubusercontent.com/charmbracelet/bubbletea/main/UPGRADE_GUIDE_V2.md>,
[BT-REL] <https://github.com/charmbracelet/bubbletea/releases/tag/v2.0.0>,
[LG-U] <https://raw.githubusercontent.com/charmbracelet/lipgloss/main/UPGRADE_GUIDE_V2.md>,
[TT] <https://pkg.go.dev/github.com/charmbracelet/x/exp/teatest/v2>,
[VHS] <https://raw.githubusercontent.com/charmbracelet/vhs/main/README.md>,
[HUH] <https://raw.githubusercontent.com/charmbracelet/huh/main/README.md>,
[BB] <https://raw.githubusercontent.com/charmbracelet/bubbles/main/README.md>.

| Module | Latest | Notes |
|--------|--------|-------|
| `charm.land/bubbletea/v2` | v2.3.0 (2026-12-09) | Requires `go 1.26.0`. Compose's `go.mod` is `go 1.26.11`, so it is compatible (V). The v1 line (`github.com/charmbracelet/bubbletea`) is at v1.3.11 (2026-11-30) (V). We found no explicit "v1 is maintenance-only" statement, so that status is R/I. |
| `charm.land/bubbles/v2` | v2.2.2 | Components: spinner, text input, text area, table, progress, paginator, viewport, list, file picker, timer, stopwatch, help, key (V BB). Depends on `harmonica`, `sahilm/fuzzy`, `atotto/clipboard`, `go-humanize` (V .mod). |
| `charm.land/lipgloss/v2` | v2.1.1 | Pure styles with no hidden renderer. `colorprofile` handles detection and downsampling. `LightDark(isDark)` picks colours, and `compat.AdaptiveColor` keeps the v1 behaviour (V LG-U). |
| `charm.land/huh/v2` | v2.0.3 | Forms and `Confirm` fields, embeddable in Bubble Tea. Has an accessible mode (`WithAccessible(true)`) for screen readers (V HUH). Pulls `catppuccin/go`, `hashstructure`, `x/xpty`, `x/conpty` (V .mod). |
| `charm.land/glamour/v2` | v2.1.0 | Markdown rendering. **Heavy:** pulls `alecthomas/chroma`, `yuin/goldmark`, `bluemonday`, `oksvg`/`rasterx` and `golang.org/x/image` (V .mod). |
| `github.com/charmbracelet/harmonica` | v0.2.0 (2022) | Spring animations. **Already a transitive dependency of Bubbles v2** (V .mod), so it adds nothing to the dependency graph. |
| `github.com/charmbracelet/x/exp/teatest/v2` | pseudo-version only | Imports Bubble Tea v2. API: `NewTestModel`, `WithInitialTermSize`, `Send`, `Type`, `WaitFor`, `FinalOutput`, `FinalModel`, `RequireEqualOutput`, golden files with `-update` (V TT). It is `x/exp`, so it has **no stability promise** and must be pinned (I). |
| `github.com/charmbracelet/vhs` | v0.12.2 | Tape DSL: `Output`, `Set`, `Type`, keys, `Wait /regex/`, `Sleep`, `Hide`/`Show`, `Screenshot`, `Env`, `Require`. Outputs gif/mp4/webm/png, plus `.txt`/`.ascii` that "can be used to generate golden files" in CI. There is a GitHub Action, `vhs-action` (V VHS). |

Bubble Tea v2 facts that matter for the requirements (V BT-U, BT-REL):
* `View()` returns a `tea.View` struct. Alt-screen, mouse mode, window title,
  cursor and keyboard enhancements are *fields*, not imperative commands. So
  switching between inline and fullscreen, or releasing the mouse for text
  selection, is just state in the model.
* Keys arrive as `tea.KeyPressMsg`/`KeyReleaseMsg`. Keyboard enhancements
  (Kitty protocol) are used when the terminal supports them, and
  `KeyboardEnhancementsMsg` reports that support.
* Colour downsampling is built in and on by default, and `tea.ColorProfileMsg`
  reports the detected profile. `tea.RequestBackgroundColor` /
  `tea.BackgroundColorMsg` query the terminal background asynchronously, which
  is what light/dark detection needs without blocking.
* Synchronized output (mode 2026) is on by default. The ncurses-style
  "Cursed renderer" cuts terminal bandwidth. Both matter for chatty logs.
* `tea.WithWindowSize(w, h)` sets the initial size, which is useful for
  deterministic tests at 80×24 and 200×50.
* Windows: `key.IsRepeat` names the "Windows Console" input path, and the
  README lists Windows Terminal among supported terminals for images. Full
  Windows support is **R** (we did not find an explicit compatibility
  statement).

Existing Compose dependencies that overlap the Charm graph (V `go.mod`):
`mattn/go-runewidth`, `clipperhouse/uax29/v2`, `golang.org/x/sys`. Compose
already uses `morikuni/aec` and `buger/goterm` for its own progress display.
New transitive modules for Bubble Tea + Bubbles + Lip Gloss would be roughly
`colorprofile`, `ultraviolet`, `x/ansi`, `x/term`, `x/termios`, `x/windows`,
`go-colorful`, `cancelreader`, `xo/terminfo`, `rivo/uniseg`,
`displaywidth`, `harmonica`, `sahilm/fuzzy`, `atotto/clipboard`,
`go-humanize` (I, from the `.mod` files).

---

## Synthesis: pattern → why → applicability → cost

How to read the last two columns:
* **Applicability** says how much the pattern matters for a Compose TUI:
  **Essential**, **High**, **Medium** or **Low**.
* **Cost** is our estimate of the implementation effort with Bubble Tea v2 +
  Bubbles + Lip Gloss, ignoring the rest of the app. **S** is under a day,
  **M** is a few days, **L** is a week or more.

| # | Pattern (seen in) | Why it works | Applicability to Compose | Cost |
|---|-------------------|--------------|--------------------------|------|
| 1 | **Contextual key footer** (htop F-bar, lazygit bottom line, Posting footer, k9s header menu) | Nothing to remember. The footer only lists what is valid *here*. | **Essential.** This is the main answer to "discoverability without docs". It is native to `bubbles/help` (`ShortHelp`). | S |
| 2 | **`?` full help overlay for the current context** (lazygit, k9s, gh-dash, yazi `F1`, Claude Code) | The complete list is one key away, scoped to the focused view. | **Essential.** `bubbles/help` `FullHelp`. | S |
| 3 | **Command palette that shows each shortcut** (Posting `ctrl+p`, k9s `:` + `ctrl-a`, Crush) | One search box reaches every action. Using it teaches the shortcut. | **High.** Compose has more than 30 verbs. The palette lets rare ones (`pull`, `build --no-cache`, `config`, `down --rmi`) stay out of the footer. | M |
| 4 | **`/` type-to-filter** on lists and logs (lazydocker, lazygit, k9s, gh-dash, yazi, oxker) | A universal convention, and fast at any list size. | **Essential.** Needed at 50+ services and for grepping logs. Fuzzy matching comes with Bubbles (`sahilm/fuzzy`). | S–M |
| 5 | **Drill-down `enter` / back `esc` with breadcrumbs** (k9s crumbs, dive, gh-dash preview) | Go deep without losing your way back. | **High.** Compose has a natural hierarchy: project → service → replica container → logs/inspect/health. | M |
| 6 | **Panel jump digits** (lazydocker `1`–`6`, lazygit `1`–`5`) | Direct, constant-time focus changes that build muscle memory. | **Medium.** Useful for a multi-panel layout, meaningless for a single-table one. | S |
| 7 | **Screen modes and auto-portrait** (lazygit `+`/`_`, `portraitMode: auto`; btop presets) | One layout cannot fit both 80×24 and 200×50. | **Essential for the 80×24 requirement.** Collapse panels and promote the focused one. | M |
| 8 | **Inline rendering, no alt-screen** (atuin, Claude Code classic) | Low commitment. Scrollback survives, and the first useful output is instant. | **Medium.** Good for short task flows and screen readers. Long monitoring sessions need fullscreen. In Bubble Tea v2 this is a `View.AltScreen` field. | M |
| 9 | **Action menu on the selected row** (ctop `enter`, lazydocker `R`/`b`) | Verbs sit next to their object, so there is nothing to memorise. | **High.** "Restart this service" can be reached without knowing a key. | S |
| 10 | **Keys graded by reversibility** (yazi `d`/`D`, lazydocker `d`/`D`, `u`/`U`) | The irreversible variant needs a harder, deliberate key. | **High.** Compose has a clear ladder: restart/stop < rm < down < down `-v`/`--rmi`. | S |
| 11 | **Confirmation that states the blast radius, default No** (k9s `ctrl-d` dialog, gh-dash ≥ 3.10, Claude Code double-press) | Users confirm what will actually happen, not a vague "are you sure". | **Essential** for `down`, `down -v`, `rm`, `kill`. Show the exact `docker compose …` command plus the volumes and containers affected. | S |
| 12 | **Global read-only mode** (k9s `--readonly`, htop, oxker `--read-only`) | Safe to point at a shared or production daemon, and safe for demos. | **High.** `--read-only` hides every mutating action. | S |
| 13 | **Command log of the equivalent CLI** (lazygit command log) | Trust and learning: users see what ran and can reproduce it in scripts. | **High.** Every TUI action maps to a `docker compose` command line, which reinforces Compose's CLI instead of replacing it. | S |
| 14 | **Bounded log buffers, plus autoscroll, wrap and timestamp toggles** (k9s logger, oxker `-l 25000`, lazydocker `--since=60m`) | Memory and CPU stay flat with chatty services. | **Essential** for "chatty logs, 50+ containers". Use a ring buffer per stream and render only the viewport. | M |
| 15 | **Pause updates and follow the selection** (htop `Z`/`F`) | The cursor never jumps while rows re-sort live. | **High.** Status changes reorder services every second during `up`. | S |
| 16 | **Semantic status colours and thresholds** (k9s skin status colours, CPU/MEM 70/90) | State can be read at a glance. | **Essential.** running/healthy, starting, unhealthy, exited(0), exited(≠0), restarting. Each state also gets a glyph so colour is never the only signal. | S |
| 17 | **Light/dark auto-detection and monochrome fallback** (lazygit `colorScheme: auto`, btop 16-colour/tty, htop `-C`) | Readable on any terminal without configuration. | **Essential (requirement).** Lip Gloss v2 `LightDark` + `tea.BackgroundColorMsg`, with `NO_COLOR` through `colorprofile`. | S |
| 18 | **The label is the key** (btop highlighted letters, lazygit `showPanelJumps` numbers in titles) | A legend that costs no space. | **Medium.** Works for tabs and panel titles. | S |
| 19 | **Jump-mode labels** (Posting `ctrl+o`) | Reach any target in two keystrokes without a mouse. | **Low–Medium.** Only valuable in a dense multi-panel layout. | M |
| 20 | **Release the mouse for text selection** (oxker `m`, lazydocker `ignoreMouseEvents`, htop `-M`) | Copying a log line or error message is a core developer need. | **High.** In Bubble Tea v2 this is `View.MouseMode` state. | S |
| 21 | **Background tasks with progress and cancel** (yazi task manager, Claude Code `ctrl+b`, Posting `…` tab marker) | Long work does not freeze the UI and can be inspected. | **High.** `up --build` and `pull` take minutes. Feed it from `api.EventProcessor`. | M |
| 22 | **Progressive disclosure of noisy output** (Claude Code collapsed tool calls, `ctrl+o`) | A summary by default, detail on demand. | **Medium.** Collapse per-layer pull and build progress into one line per service. | M |
| 23 | **Always-visible mode indicator** (Claude Code permission mode) | The user always knows the global state. | **High.** Watch on/off, read-only, paused, follow, daemon connection. | S |
| 24 | **Async results never steal focus** (Posting `focus.on_response`) | No surprise context switches. | **High.** An operation finishing must not move the cursor or the view. | S |
| 25 | **Saved sections or views** (gh-dash config sections) | Recurring filters become one key. | **Low for v1.** Built-in views such as "unhealthy only" are enough. | M |
| 26 | **Same tool headless** (dive `CI=true`) | The UI is optional and scripts keep working. | **Not needed.** The classic Compose commands *are* the headless path. The TUI refuses non-TTY use and points to them. | S |

Patterns rejected for Compose (I):
* **Nerd-font icons by default.** lazygit and Posting both default them off;
  they need font installation and break on Windows conhost. Use plain Unicode
  glyphs with ASCII fallbacks.
* **Spring animations for their own sake.** Harmonica is free as a
  transitive dependency. It is only justified where motion carries
  information, for example a progress bar easing to a new value.
* **Config-file theming in v1.** Auto light/dark, `NO_COLOR` and one
  high-contrast variant cover the requirements. Skins can come later.
