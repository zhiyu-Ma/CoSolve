#!/bin/bash
# Run inside the development container. Use only tracked files from the selected worktree.
set -euo pipefail
mode=${1:-all}
case "$mode" in all|quick|browser) ;; *) echo "usage: cosolve-check [all|quick|browser]" >&2; exit 2 ;; esac
unset COSOLVE_TOKEN COLLAB_CONFIG CODEX_HOME
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GOPROXY=off
cd /work
scratch=$(mktemp -d /tmp/cosolve-check-XXXXXXXX)
trap 'rm -rf -- "$scratch"' EXIT
git ls-files --cached -z | tar --null --no-recursion -T - -cf - | tar -C "$scratch" -xf -
cd "$scratch"
export HOME="$scratch/.test-home" SHOTS="$scratch/.shots"
mkdir -p "$HOME" "$SHOTS"
npm ci --offline --ignore-scripts --no-audit --no-fund
npm run build
node --experimental-strip-types --test integration/relations.test.mjs
python3 checks/schema.py
if [[ "$mode" != browser ]]; then
  go test -count=1 ./...
fi
go build -buildvcs=false -o "$scratch/collab" .
if [[ "$mode" == all ]]; then
  python3 -u integration/faults.py "$scratch/collab"
fi
if [[ "$mode" != quick ]]; then
  COLLAB_BIN="$scratch/collab" node integration/browser.mjs
fi
echo "PASS CoSolve $mode"
