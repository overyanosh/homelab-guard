#!/usr/bin/env sh
# Run the agent vet and tests inside the backend Go module.
#
# The agent has no go.mod of its own: it is compiled from the backend module
# (see Dockerfile). Its tests therefore need a prepared copy where
# backend/internal is importable as github.com/overyanosh/homelab-guard/backend/internal.
#
# Usage:
#   ./scripts/test-agent.sh            # all agent tests
#   ./scripts/test-agent.sh -run SSH   # extra args go to `go test`
#
# Set GUARD_AGENT_TEST_DIR to keep the prepared copy (useful for debugging).
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
keep=0
if [ -n "${GUARD_AGENT_TEST_DIR:-}" ]; then
    work=$GUARD_AGENT_TEST_DIR
    keep=1
else
    work=$(mktemp -d)
fi

cleanup() {
    if [ "$keep" -eq 0 ]; then
        rm -rf "$work"
    fi
}
trap cleanup EXIT INT TERM

mkdir -p "$work"
cp "$root/backend/go.mod" "$root/backend/go.sum" "$work/"
cp -a "$root/backend/internal" "$work/"
cp -a "$root/agent" "$work/"

cd "$work"
go vet ./agent/...
go test "$@" ./agent/...
