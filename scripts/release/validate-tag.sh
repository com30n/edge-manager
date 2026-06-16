#!/usr/bin/env bash
set -euo pipefail

tag="${1:-${GITHUB_REF_NAME:-}}"

if [[ ! "$tag" =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Release tag must be semver in the form vX.Y.Z or vX.Y.Z-prerelease; got: ${tag}" >&2
  exit 1
fi

version="${tag#v}"
major="${BASH_REMATCH[1]}"
minor="${BASH_REMATCH[2]}"
stable="false"
if [[ "$version" != *-* ]]; then
  stable="true"
fi

if [[ ! -f CHANGELOG.md ]] || ! grep -Fq "## [${version}]" CHANGELOG.md; then
  echo "CHANGELOG.md must contain a section headed '## [${version}]' before releasing ${tag}." >&2
  exit 1
fi

owner="${GITHUB_REPOSITORY_OWNER:-example}"
owner_lc="$(echo "$owner" | tr '[:upper:]' '[:lower:]')"
image_repo="${IMAGE_REPOSITORY:-ghcr.io/${owner_lc}/edge-manager}"
chart_repo="${CHART_REPOSITORY:-oci://ghcr.io/${owner_lc}/charts}"

if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  {
    echo "tag=${tag}"
    echo "version=${version}"
    echo "major=${major}"
    echo "minor=${minor}"
    echo "stable=${stable}"
    echo "image_repo=${image_repo}"
    echo "chart_repo=${chart_repo}"
    echo "image_tags<<EOF"
    echo "${image_repo}:${version}"
    if [[ "$stable" == "true" ]]; then
      echo "${image_repo}:${major}.${minor}"
      if [[ "$major" != "0" ]]; then
        echo "${image_repo}:${major}"
      fi
      echo "${image_repo}:latest"
    fi
    echo "EOF"
  } >> "$GITHUB_OUTPUT"
else
  echo "tag=${tag}"
  echo "version=${version}"
  echo "image_repo=${image_repo}"
  echo "chart_repo=${chart_repo}"
fi
