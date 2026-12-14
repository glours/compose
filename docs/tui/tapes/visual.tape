# The Deck on a real stack, in colour: a tour of the screens that the visual
# design covers (dashboard, Health, help, down dialog, projects). Screenshots
# land in docs/tui/shots/real-*.png.
Output docs/tui/tapes/visual.gif
Output docs/tui/tapes/visual.txt
Set Shell bash
Set FontSize 14
Set Width 1168
Set Height 680
Set Padding 20
Set TypingSpeed 80ms
Set WaitTimeout 90s
Set Theme { "background": "#0D1117", "foreground": "#E6EDF3" }
Hide
Type "export COLORTERM=truecolor LANG=C.UTF-8 LC_ALL=C.UTF-8 PS1='$ '; docker-compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo up -d >/dev/null 2>&1; clear" Enter
Sleep 12s
Show
Type "docker-compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo tui" Enter
Wait+Screen /Compose Deck/
Wait+Screen /healthy|running/
Sleep 2s
Screenshot docs/tui/shots/real-dashboard.png
Type "j"
Sleep 400ms
Type "j"
Sleep 600ms
Enter
Sleep 1s
Escape
Type "]"
Sleep 1500ms
Screenshot docs/tui/shots/real-health.png
Type "l"
Type "?"
Sleep 1s
Screenshot docs/tui/shots/real-help.png
Type "x"
Type "D"
Sleep 1500ms
Type "v"
Sleep 800ms
Screenshot docs/tui/shots/real-down.png
Escape
Sleep 500ms
Type "P"
Sleep 1500ms
Screenshot docs/tui/shots/real-projects.png
Sleep 500ms
Type "o"
Sleep 1s
Backspace
Sleep 500ms
Screenshot docs/tui/shots/real-browser.png
Tab
Sleep 800ms
Screenshot docs/tui/shots/real-places.png
Type "q"
Sleep 500ms
Hide
Type "clear; docker-compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo down >/dev/null 2>&1"
Enter
Sleep 8s
