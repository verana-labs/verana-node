#!/bin/bash
# scripts/run_all.sh
# Runs every journey with the harness runner, in id order, skipping those whose needs are not met;
# arguments go to `harness all` (e.g. --area co,ec --json report.json).
set -e
cd "$(dirname "$0")/.."
exec go run ./cmd all "$@"
