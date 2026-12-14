# The same screens at 80×24 in a light terminal (the compact layout and the light palette).
# Run from the repository root with the stack up (see visual.tape).
Output internal/tui/tapes/visual-compact-light.gif

Require ./bin/build/docker-compose

Set Shell "bash"
Set FontSize 14
Set Width 860
Set Height 560
Set TypingSpeed 30ms
Set Theme "Catppuccin Latte"
Set Padding 10

Hide
Type "export COLORTERM=truecolor PS1='$ '; export PATH=$PWD/bin/build:$PATH; alias dc=docker-compose; cd internal/tui/testdata/shop; clear"
Enter
Show

Type "dc tui"
Enter
Wait+Screen /\(cwd\)/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-compact-projects.png

Enter
Wait+Screen /services · shop-lite/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-compact-services.png
Sleep 1s

Type "?"
Wait+Screen /keys · services/
Sleep 1500ms
Screenshot internal/tui/tapes/visual-compact-help.png
Escape
Sleep 500ms
Type "q"
Sleep 500ms
