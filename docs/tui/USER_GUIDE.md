# Navigator TUI: user guide

`docker compose tui` (Navigator). Press `?` for the keys of the screen you are on and `:` for a command line that reaches
every command ([COVERAGE.md](COVERAGE.md)).

## Mouse

The mouse works everywhere the keyboard does; the keyboard is unchanged and always enough.

| Do | To |
|---|---|
| click a keycap of the footer (or of an alert banner) | press that key |
| click a row | select it |
| double-click a row | open the project / directory, or show the logs of a service |
| click the left margin of a service | select and mark it (space) |
| click a breadcrumb (`projects › shop › services`) | go back to it |
| click a button of a dialog (`y confirm`, `esc cancel`, `v volumes`…) | press it; a dialog that deletes data still waits before it accepts `y` |
| click a suggestion of the command line | choose it; double-click runs it as `enter` does |
| click outside a help, dialog or command line | close it (`esc`) |
| wheel | scroll the list, the logs (it pauses following; `G` follows again), the help or the suggestions, three rows a notch |

A click is exactly the key it stands for: in `--read-only` mode, with the engine unreachable or while an operation is
running, it is refused with the same message as the key.

### Selecting text (copying)

While the mouse is on, the terminal hands the mouse to the TUI, so a plain drag does not select text. Either:

* hold **Shift** while dragging (xterm, GNOME Terminal and other VTE terminals, Konsole, kitty, Alacritty, WezTerm,
  Windows Terminal), **Option (⌥)** in iTerm2 and **fn** / "Allow Mouse Reporting" off in macOS Terminal (⌘R toggles
  mouse reporting there); or
* press **`M`** to turn the mouse off (the header shows `MOUSE OFF`) and press it again to turn it back on.

### Sizes

Same behaviour from 80×24 (the minimum; under it the mouse is ignored, like the keys) to 200×50 and after a resize: what
can be clicked is what is drawn where it is drawn.

### Not clickable yet

Table headers (there is no sorting) and tabs (there are none); dragging; right and middle button; horizontal wheel.
