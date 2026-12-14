# Projects list, help and the directory browser on the shop-lite fixture.
# Run from the repository root with the stack up:
#   make build && ./bin/build/docker-compose -f internal/tui/testdata/shop/compose.yaml up -d
#   vhs internal/tui/tapes/projects-browser.tape
Output internal/tui/tapes/projects-browser.gif

Require ./bin/build/docker-compose

Set Shell "bash"
Set FontSize 14
Set Width 1100
Set Height 600
Set TypingSpeed 30ms

Hide
Type "export PS1='$ '; export PATH=$PWD/bin/build:$PATH; alias dc=docker-compose; cd internal/tui/testdata/shop; clear"
Enter
Show

Type "dc tui"
Enter
Wait+Screen /\(cwd\)/
Sleep 1500ms

# discoverability: the footer is always there, ? lists every key
Type "?"
Wait+Screen /Keys — projects/
Sleep 2s
Escape
Sleep 500ms

# open the project of a sibling directory: o, backspace (shop is preselected), k (blog), enter, enter
Type "o"
Wait+Screen /open this directory/
Sleep 1s
Backspace
Wait+Screen /blog\//
Sleep 1s
Type "k"
Sleep 500ms
Screenshot internal/tui/tapes/projects-browser-browse.png
Enter
Wait+Screen /open this directory/
Sleep 1s
Enter
Wait+Screen /services\(blog-lite\)/
Sleep 1500ms
Escape
Wait+Screen /\(opened\)/
Sleep 1500ms
Type "q"
Sleep 500ms
