#!/usr/bin/env bash
# Records a VHS tape against the local Docker engine, using the binary built
# by `make build`. Usage: docs/tui/tapes/vhs.sh <tape-name>   (e.g. phase3)
# The workspace is mounted at the same path so bind mounts resolve on the host.
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$(pwd)
[ -x bin/build/docker-compose ] || make build
docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$root":"$root" \
  -v "$root/bin/build/docker-compose":/usr/local/bin/docker-compose:ro \
  -w "$root" \
  ghcr.io/charmbracelet/vhs "docs/tui/tapes/$1.tape"
sudo chown -R "$(id -u):$(id -g)" docs/tui/tapes docs/tui/shots 2>/dev/null || true
# Assertions: every line of <tape>.expect must appear in the recorded text.
if [ -f "docs/tui/tapes/$1.expect" ]; then
  while IFS= read -r want; do
    [ -z "$want" ] && continue
    grep -qF -- "$want" "docs/tui/tapes/$1.txt" || { echo "MISSING in $1.txt: $want" >&2; exit 1; }
  done < "docs/tui/tapes/$1.expect"
fi
