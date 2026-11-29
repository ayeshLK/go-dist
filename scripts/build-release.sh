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

# Builds release archives and SHA256SUMS for the four supported targets, and
# copies install.sh and uninstall.sh unchanged beside them so they are signed and
# published with the release.
# Usage: build-release.sh <version> <output-dir>   (output-dir must be empty)
set -euo pipefail

version="${1:?usage: build-release.sh <version> <output-dir>}"
output_dir="${2:?usage: build-release.sh <version> <output-dir>}"
version="${version#v}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$ ]] || {
  echo "invalid release version: $version" >&2
  exit 1
}
invocation_dir="$(pwd)"
[[ "$output_dir" == /* ]] || output_dir="$invocation_dir/$output_dir"
root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "$output_dir" || "$output_dir" == "/" || -L "$output_dir" ]]; then
  echo "refusing unsafe release output directory: $output_dir" >&2
  exit 1
fi
mkdir -p "$output_dir"
if [[ -n "$(find "$output_dir" -mindepth 1 -maxdepth 1 -print -quit)" ]]; then
  echo "release output directory must be empty: $output_dir" >&2
  exit 1
fi
output_dir="$(cd "$output_dir" && pwd)"
cd "$root_dir"

if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$@"; }
else
  sha256() { shasum -a 256 "$@"; }
fi

ldflags="-s -w -X main.cliVersion=${version}"
stage_dir=""
trap '[[ -z "$stage_dir" ]] || rm -rf "$stage_dir"' EXIT

# Reproducible archives where GNU tar is available: fixed order, owner, and mtime,
# and no timestamp in the gzip header.
if tar --version 2>/dev/null | grep -q 'GNU tar'; then
  make_archive() { tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner -C "$1" -cf - go-dist LICENSE README.md | gzip -n > "$2"; }
else
  make_archive() { tar -C "$1" -czf "$2" go-dist LICENSE README.md; }
fi

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  goos="${target%/*}"
  goarch="${target#*/}"
  stage_dir="$(mktemp -d)"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -mod=readonly -trimpath -ldflags "$ldflags" -o "$stage_dir/go-dist" .
  cp "$root_dir/LICENSE" "$root_dir/README.md" "$stage_dir/"
  make_archive "$stage_dir" "$output_dir/go-dist_${version}_${goos}_${goarch}.tar.gz"
  rm -rf "$stage_dir"
  stage_dir=""
done

{
  echo "# version=${version}"
  (cd "$output_dir" && sha256 go-dist_*.tar.gz)
} > "$output_dir/SHA256SUMS"

# The scripts are release assets of their own; they are signed individually and
# deliberately not listed in SHA256SUMS, which stays "archives only".
for script in install.sh uninstall.sh; do
  cp "$root_dir/scripts/$script" "$output_dir/$script"
  chmod 0755 "$output_dir/$script"
done
