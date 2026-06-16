#!/usr/bin/env bash
set -euo pipefail

version="${1:?version is required}"
input="${2:-CHANGELOG.md}"
output="${3:-dist/release-notes.md}"

awk -v version="$version" '
  $0 == "## [" version "]" || index($0, "## [" version "] - ") == 1 {
    found = 1
    next
  }
  found && /^## \[/ {
    exit
  }
  found {
    print
  }
' "$input" > "$output"

if ! grep -q '[^[:space:]]' "$output"; then
  echo "No release notes found for ${version} in ${input}." >&2
  exit 1
fi

