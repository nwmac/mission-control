#!/usr/bin/env bash
#
# Release a new version of Mission Control: the backend, the Rancher UI extension it serves,
# and the Helm chart that installs both.
#
# What it does:
#   1. Verifies the working tree is clean and the current branch is `main`, in sync with
#      origin/main.
#   2. Sets the version in the extension's package.json (the version Rancher loads the
#      extension as) and in the chart's Chart.yaml.
#   3. Runs the tests (make test), unless --skip-tests.
#   4. Commits the bump ("Release vX.Y.Z") and creates an annotated tag vX.Y.Z.
#   5. Pushes both, after asking. If `gh` is available, follows the release workflow.
#
# The tag triggers .github/workflows/release.yml, which builds and pushes the image
# (linux/amd64 and linux/arm64) to ghcr.io, publishes the chart to ghcr.io and to the Helm
# repository on GitHub Pages, and creates the GitHub release.
#
# Usage:
#   scripts/release.sh <version> [--no-push] [--yes] [--skip-tests]
#   scripts/release.sh 0.2.0
#
# Options:
#   --no-push      Bump, commit and tag locally, but don't push.
#   --yes          Don't ask before pushing.
#   --skip-tests   Don't run make test first.

set -euo pipefail

VERSION=""
DO_PUSH=1
ASSUME_YES=0
RUN_TESTS=1

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-push) DO_PUSH=0 ;;
    --yes|-y) ASSUME_YES=1 ;;
    --skip-tests) RUN_TESTS=0 ;;
    -h|--help)
      sed -n '2,27p' "$0"
      exit 0
      ;;
    -*)
      echo "Unknown flag: $1" >&2
      exit 1
      ;;
    *)
      if [[ -n "$VERSION" ]]; then
        echo "Multiple positional args; only <version> is expected." >&2
        exit 1
      fi
      VERSION="${1#v}"
      ;;
  esac
  shift
done

if [[ -z "$VERSION" ]]; then
  echo "Usage: scripts/release.sh <version> [--no-push] [--yes] [--skip-tests]" >&2
  exit 1
fi

if ! [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Version must look like MAJOR.MINOR.PATCH (optionally with a -prerelease suffix); got: $VERSION" >&2
  exit 1
fi

TAG="v$VERSION"

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO_ROOT"

PKG_JSON="extension/pkg/workbench/package.json"
CHART="deploy/chart/Chart.yaml"

# --- preflight ---------------------------------------------------------------

BRANCH="$(git symbolic-ref --short HEAD)"
if [[ "$BRANCH" != "main" ]]; then
  echo "Current branch is '$BRANCH'; releases must be cut from 'main'." >&2
  exit 1
fi

if ! git diff --quiet || ! git diff --cached --quiet; then
  echo "Working tree has uncommitted changes; commit or stash them first." >&2
  git status --short >&2
  exit 1
fi

echo "Fetching origin..."
git fetch origin main --tags --quiet

LOCAL_HEAD="$(git rev-parse HEAD)"
REMOTE_HEAD="$(git rev-parse origin/main)"
if [[ "$LOCAL_HEAD" != "$REMOTE_HEAD" ]]; then
  echo "Local main is not in sync with origin/main." >&2
  echo "  local : $LOCAL_HEAD" >&2
  echo "  origin: $REMOTE_HEAD" >&2
  echo "Pull/rebase or push before releasing." >&2
  exit 1
fi

if git rev-parse --verify --quiet "refs/tags/$TAG" >/dev/null; then
  echo "Tag $TAG already exists." >&2
  exit 1
fi

if git ls-remote --exit-code --tags origin "$TAG" >/dev/null 2>&1; then
  echo "Tag $TAG already exists on origin." >&2
  exit 1
fi

CURRENT_VERSION="$(node -p "require('./$PKG_JSON').version")"
echo "Current version: $CURRENT_VERSION"
echo "New version    : $VERSION"

if [[ "$CURRENT_VERSION" == "$VERSION" ]]; then
  echo "$PKG_JSON already has $VERSION. Rancher caches extensions by version: choose a new one." >&2
  exit 1
fi

# --- bump --------------------------------------------------------------------

node -e '
  const fs = require("fs");
  const [version, file] = process.argv.slice(1);
  const pkg = JSON.parse(fs.readFileSync(file, "utf8"));
  pkg.version = version;
  fs.writeFileSync(file, JSON.stringify(pkg, null, 2) + "\n");
' "$VERSION" "$PKG_JSON"

# Only the two top-level fields, so the rest of Chart.yaml keeps its comments
sed -i.bak -E "s/^version: .*/version: $VERSION/; s/^appVersion: .*/appVersion: \"$VERSION\"/" "$CHART"
rm -f "$CHART.bak"

restore() {
  git checkout -- "$PKG_JSON" "$CHART"
}

if [[ "$RUN_TESTS" -eq 1 ]]; then
  echo "Running make test..."
  if ! make test; then
    restore
    echo "Tests failed; nothing was committed." >&2
    exit 1
  fi
fi

git add "$PKG_JSON" "$CHART"
git commit -m "Release $TAG"
git tag -a "$TAG" -m "Release $TAG"

echo
echo "Prepared release commit and tag $TAG:"
git --no-pager log -1 --oneline
git --no-pager show-ref --tags "$TAG"

# --- push --------------------------------------------------------------------

if [[ "$DO_PUSH" -eq 0 ]]; then
  echo
  echo "--no-push given; the commit and tag stay local. To push them:"
  echo "  git push origin main"
  echo "  git push origin $TAG"
  exit 0
fi

if [[ "$ASSUME_YES" -eq 0 ]]; then
  echo
  read -r -p "Push the commit and tag to origin? [y/N] " REPLY
  if [[ ! "$REPLY" =~ ^[Yy]$ ]]; then
    echo "Not pushed. The commit and tag stay local."
    exit 1
  fi
fi

git push origin main
git push origin "$TAG"

echo
echo "Pushed $TAG. The release workflow builds and publishes it."

if command -v gh >/dev/null 2>&1; then
  sleep 5
  RUN_ID="$(gh run list --workflow release.yml --branch "$TAG" --limit 1 --json databaseId --jq '.[0].databaseId' 2>/dev/null || true)"
  if [[ -n "$RUN_ID" ]]; then
    gh run watch "$RUN_ID" --exit-status
  else
    echo "Follow it with: gh run list --workflow release.yml"
  fi
fi
