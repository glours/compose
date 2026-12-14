# The lifecycle on the real engine, with the lab project (internal/tui/testdata/lab): up (marks + options), a job,
# a failure explained, down with its confirmation. Run from the repository root with docker running:
#   make build && vhs internal/tui/tapes/lab-lifecycle.tape
Output internal/tui/tapes/lab-lifecycle.gif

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
Sleep 1500ms
Screenshot internal/tui/tapes/lab-projects.png

# open the lab, mark the two services that must be built / pulled, bring them up with options
Enter
Wait+Screen /services · lab/
Sleep 1s
Type "2"
Type "4"
Sleep 500ms
Type "b"
Wait+Screen /Up with options/
Sleep 1500ms
Screenshot internal/tui/tapes/lab-up-options.png
Type "y"
Wait+Screen /up lab: 2 created/
Sleep 1500ms
Screenshot internal/tui/tapes/lab-up-done.png

# the whole stack, then the job
Escape
Sleep 800ms
Type "U"
Wait+Screen /up lab:/
Sleep 3s
Type "G"
Type "k"
Type "k"
Type "k"
Type "k"
Sleep 500ms
Screenshot internal/tui/tapes/lab-jobs.png
Type "t"
Wait+Screen /run seed done/
Sleep 1500ms
Screenshot internal/tui/tapes/lab-job-ran.png

# a failure that says what to do: the port clash (shop-lite holds 18080)
Type "G"
Type "u"
Sleep 8s
Screenshot internal/tui/tapes/lab-failed.png

# down, with its confirmation
Ctrl+D
Sleep 1500ms
Type "v"
Sleep 1500ms
Screenshot internal/tui/tapes/lab-down.png
Escape
Sleep 500ms
Type "q"
Sleep 500ms
