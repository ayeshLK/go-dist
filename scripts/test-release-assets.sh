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
# the published scripts, the asset allowlist, and the injected version in the
# host-target binary.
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

# The scripts are published unchanged and executable, and are not in the manifest.
for script in install.sh uninstall.sh; do
  [[ -f "$dist/$script" ]] || fail "release output is missing $script"
  cmp -s "$repo/scripts/$script" "$dist/$script" || fail "$script differs from the repository copy"
  [[ -x "$dist/$script" ]] || fail "$script is not executable"
  ! grep -q "$script" "$dist/SHA256SUMS" || fail "$script must not be listed in the manifest"
done

# A non-empty output directory is refused.
if bash "$repo/scripts/build-release.sh" "$version" "$dist" >/dev/null 2>&1; then
  fail "build into a non-empty directory should fail"
fi

# Asset allowlist: missing signatures fail, complete sets list exactly 21 assets
# (seven files and a .sig and .pem for each).
if bash "$repo/scripts/list-release-assets.sh" "$dist" >/dev/null 2>&1; then
  fail "listing without signatures should fail"
fi
blobs=("$dist"/go-dist_*.tar.gz "$dist/SHA256SUMS" "$dist/install.sh" "$dist/uninstall.sh")
for f in "${blobs[@]}"; do
  : > "$f.sig"; : > "$f.pem"
done
echo stray > "$dist/stray.txt"
listed="$(bash "$repo/scripts/list-release-assets.sh" "$dist")"
[[ "$(wc -l <<<"$listed" | tr -d ' ')" -eq 21 ]] || fail "expected 21 assets"
! grep -q stray <<<"$listed" || fail "stray file must not be listed"
expected_assets="$( { for t in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do echo "go-dist_${version}_${t}.tar.gz"; done; echo SHA256SUMS; echo install.sh; echo uninstall.sh; } | while read -r name; do echo "$name"; echo "$name.sig"; echo "$name.pem"; done | sort)"
actual_assets="$(xargs -n1 basename <<<"$listed" | sort)"
[[ "$actual_assets" == "$expected_assets" ]] || fail "unexpected asset names: $actual_assets"

# Each missing piece fails the listing, and the failure names it.
for victim in "go-dist_${version}_linux_amd64.tar.gz.pem" "install.sh.sig" "uninstall.sh.pem" "SHA256SUMS.sig"; do
  mv "$dist/$victim" "$work/victim"
  if out="$(bash "$repo/scripts/list-release-assets.sh" "$dist" 2>&1)"; then
    fail "listing without $victim should fail"
  fi
  grep -q "$victim" <<<"$out" || fail "the failure for $victim should name it: $out"
  mv "$work/victim" "$dist/$victim"
done
for script in install.sh uninstall.sh; do
  mv "$dist/$script" "$work/victim"
  if out="$(bash "$repo/scripts/list-release-assets.sh" "$dist" 2>&1)"; then
    fail "listing without $script should fail"
  fi
  grep -q "$script" <<<"$out" || fail "the failure for $script should name it: $out"
  mv "$work/victim" "$dist/$script"
done
[[ "$(bash "$repo/scripts/list-release-assets.sh" "$dist" | wc -l | tr -d ' ')" -eq 21 ]] || fail "the set should be complete again"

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
