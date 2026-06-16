#!/usr/bin/env bash
set -euo pipefail

version="${1:?version is required}"
image_repo="${2:?image repository is required}"
destination="${3:-dist/chart-source}"

rm -rf "$destination"
mkdir -p "$(dirname "$destination")"
cp -R charts/edge-manager "$destination"

awk -v repo="$image_repo" -v tag="$version" '
  $0 == "image:" {
    in_image = 1
    print
    next
  }
  in_image && /^  repository:/ {
    print "  repository: " repo
    next
  }
  in_image && /^  tag:/ {
    print "  tag: " tag
    next
  }
  /^[^[:space:]]/ && $0 != "image:" {
    in_image = 0
  }
  { print }
' "$destination/values.yaml" > "$destination/values.yaml.tmp"
mv "$destination/values.yaml.tmp" "$destination/values.yaml"

