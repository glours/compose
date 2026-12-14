# Phase 3 slice: service list with live status, logs, restart.
# Needs: docker compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo up -d
Output docs/tui/tapes/phase3.gif
Output docs/tui/tapes/phase3.txt
Set Shell bash
Set FontSize 14
Set Width 872
Set Height 565
Set TypingSpeed 80ms
Hide
Type "export PS1='$ '; clear" Enter
Show
Type "docker-compose -f internal/e2e/fixtures/sentences/compose.yaml -p tuidemo tui" Enter
Wait+Screen /Compose Deck/
Wait+Screen /healthy|running/
Sleep 2s
Type "G"
Sleep 500ms
Type "r"
Wait+Screen /restart words/
Sleep 3s
Type "q"
Sleep 500ms
