#!/usr/bin/env bash
set -euo pipefail

tag=${1:?Missing release tag}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$ ]] || { echo "Invalid release tag: $tag" >&2; exit 1; }

# A published tag uses the existing installer/checksum maintenance flow.
if release=$(gh release view "$tag" --json isDraft,targetCommitish); then
  if [[ $(jq -r '.isDraft' <<< "$release") == false ]]; then exit 0; fi
else
  release=
fi

if git show-ref --quiet --verify "refs/tags/$tag"; then
  # A retry must build the original tag, even if main has since advanced.
  commit=$(git rev-parse "refs/tags/$tag^{commit}")
  git merge-base --is-ancestor "$commit" origin/main
  [[ $(git show "$commit:client/frontend/package.json" | jq -r '.version') == "${tag#v}" ]]
else
  [[ -z $release ]] || { echo 'Draft exists without its tag' >&2; exit 1; }
  version=${tag#v}
  current=$(jq -r '.version' client/frontend/package.json)
  (cd client/frontend && npm --no-git-tag-version --ignore-scripts version "$version")
  python3 - "$current" "$version" <<'PY'
from pathlib import Path
import sys

old, new = sys.argv[1:]
for name, template in [
    ("build.ps1", "param([string]$Version = '{}')"),
    ("jumpvnc.iss", '#define AppVersion "{}"'),
]:
    path = Path("deployments/windows/installer") / name
    data = path.read_bytes()
    previous = template.format(old).encode()
    if data.count(previous) != 1:
        sys.exit(f"Installer version in {name} does not match {old}")
    path.write_bytes(data.replace(previous, template.format(new).encode()))
PY
  git add -- client/frontend/package{,-lock}.json deployments/windows/installer/{build.ps1,jumpvnc.iss}
  git -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
    commit -m "chore(release): prepare Viewer and Server $tag"
  commit=$(git rev-parse HEAD)
  git tag "$tag" "$commit"
  newest=$(git -c versionsort.suffix=- tag --sort=-version:refname --list "v$current" "$tag" | sed -n '1p')
  [[ $newest == "$tag" ]] || { echo "New version must follow v$current" >&2; exit 1; }
  git push --atomic origin HEAD:refs/heads/main "refs/tags/$tag"
fi

if [[ -z $release ]]; then
  flags=(--draft --verify-tag --target "$commit" --title "JumpVNC $tag" --generate-notes)
  if [[ $tag == *-* ]]; then flags+=(--prerelease); fi
  gh release create "$tag" "${flags[@]}"
else
  [[ $(jq -r '.targetCommitish' <<< "$release") == "$commit" ]] || { echo 'Draft targets a different commit' >&2; exit 1; }
fi
echo "sha=$commit" >> "$GITHUB_OUTPUT"
