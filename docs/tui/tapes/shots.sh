#!/usr/bin/env bash
# Renders coloured PNG screenshots of the Deck's screens, dark and light, with
# VHS: `TestShots` dumps the raw frames (colours included) and each one is
# `cat`ed in a terminal of the right size. Output: docs/tui/shots/*.png
# Usage: docs/tui/tapes/shots.sh [name-prefix]   (e.g. dashboard-dark-200x50)
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$(pwd)
frames=$(mktemp -d /tmp/tui-frames.XXXXXX)
mkdir -p docs/tui/shots
TUI_SHOTS="$frames" go test ./internal/tui -run TestShots -count=1 >/dev/null
for f in "$frames"/${1:-}*.ansi; do
  name=$(basename "$f" .ansi)
  size=${name##*-}; cols=${size%x*}; rows=${size#*x}
  case "$name" in *-light-*) bg='#FFFFFF'; fg='#1F2328' ;; *) bg='#0D1117'; fg='#E6EDF3' ;; esac
  # VHS at 14px: a cell is about 9.4 x 18.5 px, plus 20px of padding
  w=$(( (cols * 95 + 9) / 10 + 40 )); h=$(( (rows * 187 + 9) / 10 + 40 ))
  cat > "$frames/$name.tape" <<TAPE
Output "$frames/$name.gif"
Set Shell bash
Set FontSize 14
Set Width $w
Set Height $h
Set Padding 20
Set Theme { "background": "$bg", "foreground": "$fg" }
Hide
Type "export PS1=''; clear; tput civis; cat $f; read -n1"
Enter
Sleep 500ms
Show
Sleep 500ms
Screenshot "$root/docs/tui/shots/$name.png"
TAPE
  docker run --rm -v "$frames":"$frames" -v "$root":"$root" -w "$root" ghcr.io/charmbracelet/vhs "$frames/$name.tape" >/dev/null
done
sudo chown -R "$(id -u):$(id -g)" docs/tui/shots 2>/dev/null || true
rm -rf "$frames"
