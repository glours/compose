# Phase 3 slice on the shop-lite fixture: services with live status, logs, restart.
# Run from the repository root with the stack up:
#   make build && ./bin/build/docker-compose -f internal/tui/testdata/shop/compose.yaml up -d
#   vhs internal/tui/tapes/phase3.tape
Output internal/tui/tapes/phase3.gif
Output internal/tui/tapes/phase3.ascii

Require ./bin/build/docker-compose

Set Shell "bash"
Set FontSize 14
Set Width 1100
Set Height 560
Set TypingSpeed 30ms

Hide
Type "export PS1='$ '; alias dc=./bin/build/docker-compose; clear"
Enter
Show

Type "dc -f internal/tui/testdata/shop/compose.yaml tui"
Enter
Wait+Screen /\(cwd\)/
Sleep 500ms
Enter
Wait+Screen /services\(shop-lite\)\[8\]/
Sleep 1s

# J4: restart worker = enter G r (the list comes first)
Type "G"
Type "r"
Wait+Screen /restart worker/
Sleep 1s

# logs of the worker, then back
Type "l"
Wait+Screen /logs\(worker\)/
Sleep 2s
Escape
Sleep 500ms
Type "q"
Sleep 500ms
