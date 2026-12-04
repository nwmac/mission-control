#!/bin/sh
# Dev loop used inside the Okteto dev container (see okteto.yml):
# build, run, and rebuild/restart whenever a synced Go file changes.
# A failed build just waits for the next change.
set -u
cd "$(dirname "$0")"

snapshot() {
  find . -type f \( -name '*.go' -o -name go.mod -o -name go.sum \) \
    -exec stat -c '%n %Y %s' {} + 2>/dev/null | sort | md5sum
}

pid=""
stop() { [ -n "$pid" ] && kill "$pid" 2>/dev/null && wait "$pid" 2>/dev/null; pid=""; }
trap 'stop; exit 0' INT TERM

while true; do
  stamp=$(date -u +%Y%m%d.%H%M%S)
  echo "[dev] building $stamp..."
  if go build -ldflags "-X main.build=$stamp" -o /tmp/server ./cmd/server; then
    echo "[dev] starting build $stamp on ${ADDR:-:8080}"
    /tmp/server &
    pid=$!
  else
    echo "[dev] build failed; waiting for changes"
  fi

  last=$(snapshot)
  while [ "$(snapshot)" = "$last" ]; do sleep 1; done
  echo "[dev] change detected"
  stop
done
