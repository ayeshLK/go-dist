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

# Installs or upgrades go-dist from a signed GitHub release.
#
# The executable is replaced only after the manifest signature, the signed
# version, the archive checksum, and the archive signature all verify.
# Managed Go distributions and configuration are never touched.
#
# Safe to pipe (curl -fsSL <url>/install.sh | bash): everything that does work
# is inside main, which is called on the last line, so a download cut short
# runs nothing. Above main there are only assignments and function definitions.
# The script never reads stdin and does not depend on its own path.
#
# Environment (all optional):
#   GODIST_VERSION       release tag to install (default: latest stable release)
#   GODIST_INSTALL_DIR   install directory (default: ~/.local/bin)
#   GODIST_RELEASE_DIR   use a local, already-downloaded release directory
#   GODIST_REPO          GitHub repository (default: ayeshLK/go-dist)
#   GODIST_COSIGN_BIN    cosign executable (default: cosign)
#
# GODIST_RELEASE_METADATA_URL (tests only) is honored only together with
# GODIST_ALLOW_TEST_OVERRIDES=1; production runs resolve "latest" from the
# GitHub API over HTTPS.
set -euo pipefail

repo="${GODIST_REPO:-ayeshLK/go-dist}"
version="${GODIST_VERSION:-}"
install_dir="${GODIST_INSTALL_DIR:-${HOME}/.local/bin}"
cosign_bin="${GODIST_COSIGN_BIN:-cosign}"
release_dir="${GODIST_RELEASE_DIR:-}"
cosign_identity='^https://github\.com/ayeshLK/go-dist/\.github/workflows/release\.yml@refs/heads/master$'
cosign_issuer='https://token.actions.githubusercontent.com'
base_url="https://github.com/${repo}/releases"

# Shared with the EXIT trap, so they live outside main.
tmp_dir=""
staged=""

die() { echo "go-dist install: $*" >&2; exit 1; }

cleanup() {
  [[ -z "$tmp_dir" ]] || rm -rf "$tmp_dir"
  [[ -z "$staged" ]] || rm -f "$staged"
}

# previous_version prints the release the executable at $1 reports ("go-dist
# 0.1.0" gives "0.1.0"), or nothing if it cannot be run or reports anything else.
# No timeout is used (macOS ships none); stdin is /dev/null so a program that
# reads it cannot wait on the terminal or on this script.
previous_version() {
  local out
  out="$("$1" version </dev/null 2>/dev/null)" || return 0
  if [[ "$out" =~ ^go-dist\ ([^[:space:]]+)$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
  fi
}

main() {
  local metadata_override="" curl_opts os arch metadata metadata_url tag asset f
  local manifest_version expected_sha previous note files

  if [[ -n "${GODIST_RELEASE_METADATA_URL:-}" ]]; then
    [[ "${GODIST_ALLOW_TEST_OVERRIDES:-}" == 1 ]] ||
      die "GODIST_RELEASE_METADATA_URL is only honored with GODIST_ALLOW_TEST_OVERRIDES=1"
    metadata_override="$GODIST_RELEASE_METADATA_URL"
  fi
  # Network downloads use HTTPS only; the test override may use file://.
  curl_opts=(-fsSL --proto '=https' --tlsv1.2)
  [[ -z "$metadata_override" ]] || curl_opts=(-fsSL)

  # Platform checks come first, before anything is downloaded.
  case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
    darwin) os=darwin ;;
    linux) os=linux ;;
    *) die "unsupported operating system: $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "unsupported architecture: $(uname -m)" ;;
  esac
  command -v "$cosign_bin" >/dev/null 2>&1 || die "cosign is required to verify release signatures"

  if command -v sha256sum >/dev/null 2>&1; then
    file_sha256() { sha256sum "$1" | awk '{print $1}'; }
  else
    file_sha256() { shasum -a 256 "$1" | awk '{print $1}'; }
  fi

  # Resolve the release tag. Only stable vMAJOR.MINOR.PATCH releases are accepted.
  if [[ -z "$version" ]]; then
    if [[ -n "$release_dir" && -z "$metadata_override" ]]; then
      version="$(sed -n 's/^# version=//p' "$release_dir/SHA256SUMS" | head -1)"
      [[ -n "$version" ]] || die "local SHA256SUMS is missing # version metadata"
    else
      metadata_url="${metadata_override:-https://api.github.com/repos/${repo}/releases/latest}"
      metadata="$(curl "${curl_opts[@]}" -H 'Accept: application/vnd.github+json' "$metadata_url")" ||
        die "unable to resolve the latest release for $repo"
      grep -Eq '"draft"[[:space:]]*:[[:space:]]*false' <<<"$metadata" &&
        grep -Eq '"prerelease"[[:space:]]*:[[:space:]]*false' <<<"$metadata" ||
        die "latest release metadata is malformed or not a stable release"
      version="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' <<<"$metadata" | head -1)"
    fi
  fi
  [[ "$version" == v* ]] || version="v$version"
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "invalid or non-stable release version: $version"
  tag="$version"
  version="${tag#v}"
  echo "resolved go-dist release: $tag"

  asset="go-dist_${version}_${os}_${arch}.tar.gz"
  tmp_dir="$(mktemp -d)"
  trap cleanup EXIT

  files=("$asset" SHA256SUMS "$asset.sig" "$asset.pem" SHA256SUMS.sig SHA256SUMS.pem)
  for f in "${files[@]}"; do
    if [[ -n "$release_dir" ]]; then
      [[ -f "$release_dir/$f" ]] || die "missing local release artifact: $release_dir/$f"
      cp "$release_dir/$f" "$tmp_dir/$f"
    else
      curl -fsSL --proto '=https' --tlsv1.2 "${base_url}/download/${tag}/$f" -o "$tmp_dir/$f" || die "unable to download $f"
    fi
  done

  verify_blob() { # <file>
    "$cosign_bin" verify-blob \
      --signature "$tmp_dir/$1.sig" \
      --certificate "$tmp_dir/$1.pem" \
      --certificate-identity-regexp "$cosign_identity" \
      --certificate-oidc-issuer "$cosign_issuer" \
      "$tmp_dir/$1" >/dev/null 2>&1 || die "signature verification failed for $1"
  }

  # 1. The manifest is signed by the release workflow.
  verify_blob SHA256SUMS
  # 2. The signed manifest belongs to the requested release.
  manifest_version="$(sed -n 's/^# version=//p' "$tmp_dir/SHA256SUMS" | head -1)"
  [[ "${manifest_version#v}" == "$version" ]] ||
    die "signed manifest is for release '${manifest_version}', not $tag"
  # 3. The exact archive for this platform matches its manifest checksum.
  expected_sha="$(awk -v a="$asset" '$2 == a {print $1}' "$tmp_dir/SHA256SUMS")"
  [[ -n "$expected_sha" && "$(wc -l <<<"$expected_sha" | tr -d ' ')" -eq 1 ]] ||
    die "manifest has no unique entry for $asset"
  [[ "$(file_sha256 "$tmp_dir/$asset")" == "$expected_sha" ]] || die "checksum mismatch for $asset"
  # 4. The archive itself is signed by the release workflow.
  verify_blob "$asset"

  tar -xzf "$tmp_dir/$asset" -C "$tmp_dir" go-dist || die "archive does not contain go-dist"

  # What is being replaced, read before it is replaced. `go-dist version` prints
  # the release without the leading v, like $version here.
  note=""
  if [[ -e "$install_dir/go-dist" || -L "$install_dir/go-dist" ]]; then
    previous="$(previous_version "$install_dir/go-dist")"
    if [[ -z "$previous" ]]; then
      note=" (previous version could not be read)"
    elif [[ "$previous" == "$version" ]]; then
      note=" (already at this version)"
    else
      note=" (previously ${previous})"
    fi
  fi

  # Stage next to the destination and rename, so replacement is atomic.
  mkdir -p "$install_dir"
  staged="$install_dir/.go-dist.new.$$"
  cp "$tmp_dir/go-dist" "$staged"
  chmod 0755 "$staged"
  mv -f "$staged" "$install_dir/go-dist"
  staged=""

  echo "installed go-dist ${version} at ${install_dir}/go-dist${note}"
  echo "managed Go distributions and configuration were preserved"
  case ":$PATH:" in
    *":$install_dir:"*) ;;
    *) echo "add $install_dir to PATH to run go-dist" ;;
  esac
}

main "$@"
