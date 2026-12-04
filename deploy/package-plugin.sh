#!/bin/sh
# Lay out built extension packages the way Rancher's UIPlugin loader expects
# (mirrors @rancher/shell/scripts/extension/bundle, which builds the official
# Extension Catalog Image):
#
#   <out>/<name>-<version>/plugin/<built files>   <- UIPlugin spec.plugin.endpoint
#   <out>/<name>-<version>/files.txt
#   <out>/<name>-<version>.tgz                    <- spec.plugin.compressedEndpoint
#
# usage: package-plugin.sh <dist-pkg dir> <out dir>
set -eu

DIST=$1
OUT=$2
mkdir -p "$OUT"

for pkgdir in "$DIST"/*/; do
  full=$(basename "$pkgdir")                       # e.g. workbench-0.1.0
  version=$(node -p "require(require('path').resolve('$pkgdir', 'package.json')).version")

  dest="$OUT/$full"
  mkdir -p "$dest/plugin"
  cp -R "$pkgdir"/. "$dest/plugin/"
  rm -f "$dest/plugin/report.html"

  (cd "$dest" && find plugin -type f | sort > files.txt)

  # tgz contains <version>/plugin/..., same as the official publish script
  tmp=$(mktemp -d)
  mkdir -p "$tmp/$version"
  cp -R "$dest/plugin" "$tmp/$version/"
  tar -czf "$OUT/$full.tgz" -C "$tmp" "$version"
  rm -rf "$tmp"

  echo "packaged $full"
done
