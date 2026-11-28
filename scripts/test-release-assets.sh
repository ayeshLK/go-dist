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

# Verifies the release build output: archive names and contents, checksums,
# the asset allowlist, and the injected version in the host-target binary.
set -euo pipefail
export LC_ALL=C   # stable sort order across platforms

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
version=1.2.3
dist="$work/dist"

fail() { echo "FAIL: $*" >&2; exit 1; }

bash "$repo/scripts/build-release.sh" "v$version" "$dist"

# Archive names.
expected="$(for t in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do echo "go-dist_${version}_${t}.tar.gz"; done | sort)"
actual="$(cd "$dist" && ls go-dist_*.tar.gz | sort)"
[[ "$actual" == "$expected" ]] || fail "unexpected archives: $actual"

# Archive contents.
for archive in "$dist"/go-dist_*.tar.gz; do
  contents="$(tar -tzf "$archive" | sort | tr '\n' ' ')"
  [[ "$contents" == "LICENSE README.md go-dist " ]] || fail "unexpected contents of $archive: $contents"
done

# Manifest version header and checksums.
[[ "$(head -1 "$dist/SHA256SUMS")" == "# version=$version" ]] || fail "manifest version header"
[[ "$(grep -vc '^#' "$dist/SHA256SUMS")" -eq 4 ]] || fail "manifest should list four archives"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$dist" && grep -v '^#' SHA256SUMS | sha256sum -c - >/dev/null) || fail "checksums"
else
  (cd "$dist" && grep -v '^#' SHA256SUMS | shasum -a 256 -c - >/dev/null) || fail "checksums"
fi

# A non-empty output directory is refused.
if bash "$repo/scripts/build-release.sh" "$version" "$dist" >/dev/null 2>&1; then
  fail "build into a non-empty directory should fail"
fi

# Asset allowlist: missing signatures fail, complete sets list 15 assets.
if bash "$repo/scripts/list-release-assets.sh" "$dist" >/dev/null 2>&1; then
  fail "listing without signatures should fail"
fi
for f in "$dist"/go-dist_*.tar.gz "$dist/SHA256SUMS"; do
  : > "$f.sig"; : > "$f.pem"
done
echo stray > "$dist/stray.txt"
listed="$(bash "$repo/scripts/list-release-assets.sh" "$dist")"
[[ "$(wc -l <<<"$listed" | tr -d ' ')" -eq 15 ]] || fail "expected 15 assets"
! grep -q stray <<<"$listed" || fail "stray file must not be listed"
rm "$dist/go-dist_${version}_linux_amd64.tar.gz.pem"
if bash "$repo/scripts/list-release-assets.sh" "$dist" >/dev/null 2>&1; then
  fail "listing with a missing certificate should fail"
fi

# Archives are reproducible where GNU tar is used (CI release builds run on Linux).
if tar --version 2>/dev/null | grep -q 'GNU tar'; then
  rm -rf "$work/dist2"
  bash "$repo/scripts/build-release.sh" "v$version" "$work/dist2"
  cmp -s "$dist/SHA256SUMS" "$work/dist2/SHA256SUMS" || fail "release archives are not reproducible"
fi

# Host-target binary reports the injected version.
case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) fail "unsupported host" ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) fail "unsupported host" ;; esac
mkdir "$work/host"
tar -xzf "$dist/go-dist_${version}_${os}_${arch}.tar.gz" -C "$work/host"
[[ "$("$work/host/go-dist" version)" == "go-dist $version" ]] || fail "host binary version"

echo "Release asset tests passed"
