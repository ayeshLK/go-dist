#!/usr/bin/env bash
# Prints the exact set of release assets to upload: four archives, SHA256SUMS,
# and a .sig and .pem for each of those five files. Fails if any is missing.
set -euo pipefail

dist="${1:?usage: list-release-assets.sh <release-dist-directory>}"
[[ -d "$dist" ]] || { echo "release directory does not exist: $dist" >&2; exit 1; }

archives=()
while IFS= read -r path; do
  archives+=("$path")
done < <(find "$dist" -maxdepth 1 -type f -name 'go-dist_*.tar.gz' -print | sort)
[[ "${#archives[@]}" -eq 4 ]] || { echo "expected four release archives, found ${#archives[@]}" >&2; exit 1; }
[[ -f "$dist/SHA256SUMS" ]] || { echo "missing release asset: $dist/SHA256SUMS" >&2; exit 1; }

assets=("${archives[@]}" "$dist/SHA256SUMS")
for base in "${archives[@]}" "$dist/SHA256SUMS"; do
  for suffix in .sig .pem; do
    [[ -f "${base}${suffix}" ]] || { echo "missing signed release asset: ${base}${suffix}" >&2; exit 1; }
    assets+=("${base}${suffix}")
  done
done
printf '%s\n' "${assets[@]}"
