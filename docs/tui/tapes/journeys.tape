# J6 (down), J1 (up), J2 (health tab) and J4 (restart) on a real stack.
# Starts the sentences fixture by itself (and leaves it up).
Output docs/tui/tapes/journeys.gif
Output docs/tui/tapes/journeys.txt
Set Shell bash
Set FontSize 14
Set Width 872
Set Height 565
Set TypingSpeed 80ms
Set WaitTimeout 90s
Hide
Type "export PS1='$ '; docker-compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo up -d >/dev/null 2>&1; clear" Enter
Sleep 12s
Show
Type "docker-compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo tui" Enter
Wait+Screen /Compose Deck/
Wait+Screen /healthy|running/
Sleep 1s
# J2: the Health tab of the next problem (or "no service needs attention")
Type "!"
Sleep 1500ms
Type "l"
# J6: down, confirm (the dialog arms after 1s: typed-ahead keys cannot confirm)
Type "D"
Sleep 1500ms
Type "y"
Wait+Screen /down all services done/
Sleep 1s
# J1: up
Type "U"
Wait+Screen /up all services done/
Sleep 1500ms
# J4: restart the service under the cursor
Type "G"
Type "r"
Wait+Screen /restart words/
Sleep 2s
Type "q"
Sleep 500ms
