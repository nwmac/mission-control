#!/usr/bin/env bash
#
# Package the Helm chart for a release: its version, the image it runs, and the extension's
# Rancher annotations, which Rancher reads from the UIPlugin.
#
# Usage: scripts/package-chart.sh <version> <image repository> [<out dir>]
#   scripts/package-chart.sh 0.2.0 ghcr.io/nwmac/mission-control dist
#
# Needs helm, yq (mikefarah) and node.

set -euo pipefail

VERSION=${1:?usage: package-chart.sh <version> <image repository> [<out dir>]}
IMAGE=${2:?usage: package-chart.sh <version> <image repository> [<out dir>]}
OUT=${3:-dist}

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

cp -R "$ROOT/deploy/chart" "$WORK/mission-control"
CHART="$WORK/mission-control"
rm -f "$CHART/values-dev.yaml"

META="$(node -p "JSON.stringify(require('$ROOT/extension/pkg/workbench/package.json').rancher.annotations)")"

V="$VERSION" yq -i '.version = strenv(V) | .appVersion = strenv(V)' "$CHART/Chart.yaml"
I="$IMAGE" M="$META" yq -i '.image.repository = strenv(I) | .plugin.metadata = (strenv(M) | from_json)' "$CHART/values.yaml"

helm lint "$CHART" >/dev/null
helm package "$CHART" -d "$OUT" >/dev/null

# The CRDs too: Helm installs them, but never updates them on an upgrade
cat "$CHART"/crds/*.yaml > "$OUT/mission-control-crds-$VERSION.yaml"

echo "$OUT/mission-control-$VERSION.tgz"
