#!/usr/bin/env bash
# Copyright 2026 Ayesh Almeida
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Prints the exact set of release assets to upload: four archives, SHA256SUMS,
# install.sh and uninstall.sh, and a .sig and .pem for each of those seven
# files (21 assets). Fails if any is missing.
set -euo pipefail

dist="${1:?usage: list-release-assets.sh <release-dist-directory>}"
[[ -d "$dist" ]] || { echo "release directory does not exist: $dist" >&2; exit 1; }

archives=()
while IFS= read -r path; do
  archives+=("$path")
done < <(find "$dist" -maxdepth 1 -type f -name 'go-dist_*.tar.gz' -print | sort)
[[ "${#archives[@]}" -eq 4 ]] || { echo "expected four release archives, found ${#archives[@]}" >&2; exit 1; }
[[ -f "$dist/SHA256SUMS" ]] || { echo "missing release asset: $dist/SHA256SUMS" >&2; exit 1; }

for script in install.sh uninstall.sh; do
  [[ -f "$dist/$script" ]] || { echo "missing release asset: $dist/$script" >&2; exit 1; }
done

blobs=("${archives[@]}" "$dist/SHA256SUMS" "$dist/install.sh" "$dist/uninstall.sh")
assets=("${blobs[@]}")
for base in "${blobs[@]}"; do
  for suffix in .sig .pem; do
    [[ -f "${base}${suffix}" ]] || { echo "missing signed release asset: ${base}${suffix}" >&2; exit 1; }
    assets+=("${base}${suffix}")
  done
done
printf '%s\n' "${assets[@]}"
