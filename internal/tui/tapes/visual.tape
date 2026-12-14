# The visual design on the real shop-lite stack: projects, services (api is unhealthy),
# logs, help and the directory browser, in a wide terminal; screenshots are written next
# to the recording (not committed: they are artifacts).
# Run from the repository root with the stack up:
#   make build && ./bin/build/docker-compose -f internal/tui/testdata/shop/compose.yaml up -d
#   vhs internal/tui/tapes/visual.tape
Output internal/tui/tapes/visual.gif

Require ./bin/build/docker-compose

Set Shell "bash"
Set FontSize 13
Set Width 1750
Set Height 1000
Set TypingSpeed 30ms
Set Theme "Catppuccin Mocha"

Hide
Type "export COLORTERM=truecolor PS1='$ '; export PATH=$PWD/bin/build:$PATH; alias dc=docker-compose; cd internal/tui/testdata/shop; clear"
Enter
Show

Type "dc tui"
Enter
Wait+Screen /\(cwd\)/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-projects.png

Enter
Wait+Screen /services · shop-lite/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-services.png

# an operation lands in the activity panel
Type "r"
Wait+Screen /restart api done/
Sleep 1s
Screenshot internal/tui/tapes/visual-activity.png

Type "l"
Wait+Screen /following/
Sleep 2s
Screenshot internal/tui/tapes/visual-logs.png

Type "?"
Wait+Screen /keys · logs/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-help.png
Escape
Sleep 500ms
Escape
Sleep 500ms

Type "o"
Wait+Screen /open this directory/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-browse.png
Escape
Sleep 500ms
Escape
Sleep 500ms
Type "q"
Sleep 500ms
