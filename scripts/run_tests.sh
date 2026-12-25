#!/bin/sh
# Run when Go + Postgres are available.
set -e
cd "$(dirname "$0")/.."
go test -count=1 ./agent/ ./agent/skills_exec/ ./db/ -timeout 120s
echo "tests done"
