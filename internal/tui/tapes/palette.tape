# F5-I1: the command line (:) on the real engine, with the lab project (internal/tui/testdata/lab): the list of
# commands, completion, the exact CLI before it runs, flags that reach the engine, a refusal with its reason, down
# with its confirmation. Run from the repository root with docker running:
#   make build && vhs internal/tui/tapes/palette.tape
Output internal/tui/tapes/palette.gif

Require ./bin/build/docker-compose

Set Shell "bash"
Set FontSize 13
Set Width 1750
Set Height 1000
Set TypingSpeed 40ms
Set WaitTimeout 90s
Set Theme "Catppuccin Mocha"

Hide
Type "export COLORTERM=truecolor PS1='$ '; export PATH=$PWD/bin/build:$PATH; alias dc=docker-compose; cd internal/tui/testdata/lab; dc --profile clash --profile broken --profile crash --profile debug down -v >/dev/null 2>&1; clear"
Enter
Show

Type "dc tui"
Enter
Wait+Screen /\(cwd\)/
Enter
Wait+Screen /services · lab/
Sleep 1s
Type "U"
Wait+Screen /up lab:/
Sleep 2s

Type ":"
Sleep 800ms
Screenshot internal/tui/tapes/palette-list.png
Type "rest"
Tab
Type "--ti"
Tab
Type "2 web"
Sleep 800ms
Screenshot internal/tui/tapes/palette-typed.png
Enter
Wait+Screen /restart/
Sleep 2s

Type ":logs --tail 3 --timestamps web"
Sleep 500ms
Enter
Sleep 1500ms
Screenshot internal/tui/tapes/palette-logs.png
Escape
Sleep 500ms

Type ":restart --bogus web"
Sleep 600ms
Screenshot internal/tui/tapes/palette-error.png
Enter
Sleep 800ms
Escape

Type ":down --volumes"
Enter
Sleep 1500ms
Screenshot internal/tui/tapes/palette-down.png
Escape
Sleep 500ms
Type "q"
Sleep 500ms
