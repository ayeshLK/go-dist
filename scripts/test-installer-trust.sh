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

# Tests install.sh and uninstall.sh against local release directories with a
# stub cosign. Each trust failure must leave an existing executable unchanged.
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }

case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) fail "unsupported host" ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) fail "unsupported host" ;; esac

if command -v sha256sum >/dev/null 2>&1; then
  file_sha256() { sha256sum "$1" | awk '{print $1}'; }
else
  file_sha256() { shasum -a 256 "$1" | awk '{print $1}'; }
fi

# Stub cosign: records its arguments and fails when STUB_COSIGN_FAIL is set.
mkdir "$work/stub"
cat > "$work/stub/cosign" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "$STUB_LOG"
[[ -z "${STUB_COSIGN_FAIL:-}" ]]
STUB
chmod +x "$work/stub/cosign"
export STUB_LOG="$work/cosign.log"
export GODIST_COSIGN_BIN="$work/stub/cosign"

sign_dummy() { # <dir>: add placeholder .sig/.pem files the stub will "verify"
  for f in "$1"/go-dist_*.tar.gz "$1/SHA256SUMS"; do : > "$f.sig"; : > "$f.pem"; done
}

bash "$repo/scripts/build-release.sh" 1.2.3 "$work/rel123" >/dev/null
bash "$repo/scripts/build-release.sh" 1.2.4 "$work/rel124" >/dev/null
sign_dummy "$work/rel123"
sign_dummy "$work/rel124"

new_install_dir() { # <name>: install dir holding a previous executable
  local d="$work/$1"
  mkdir -p "$d"
  printf '#!/bin/sh\necho previous\n' > "$d/go-dist"
  chmod +x "$d/go-dist"
  echo "$d"
}

assert_unchanged() { # <install-dir>
  [[ "$("$1/go-dist")" == "previous" ]] || fail "existing executable was replaced in $1"
  [[ -z "$(find "$1" -name '.go-dist.new.*')" ]] || fail "staged file left behind in $1"
}

expect_failure() { # <name> <install-dir> <env...>: run install.sh, expect non-zero and no change
  local name="$1" dir="$2"; shift 2
  if env GODIST_INSTALL_DIR="$dir" "$@" bash "$repo/scripts/install.sh" >/dev/null 2>&1; then
    fail "$name: installer should have failed"
  fi
  assert_unchanged "$dir"
}

# --- success, with the pinned identity passed to cosign
dir="$(new_install_dir ok)"
: > "$STUB_LOG"
GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 \
  bash "$repo/scripts/install.sh" >/dev/null
[[ "$("$dir/go-dist" version)" == "go-dist 1.2.3" ]] || fail "installed binary version"
[[ "$(grep -c verify-blob "$STUB_LOG")" -eq 2 ]] || fail "expected two verify-blob calls"
grep -q 'SHA256SUMS' "$STUB_LOG" || fail "manifest signature was not verified"
identity='^https://github\.com/ayeshLK/go-dist/\.github/workflows/release\.yml@refs/heads/master$'
grep -qF -- "--certificate-identity-regexp $identity " "$STUB_LOG" || fail "identity not pinned"
# The same identity must appear everywhere users or CI rely on it.
grep -qF "$identity" "$repo/.github/workflows/release.yml" || fail "release workflow identity drifted"
grep -qF "$identity" "$repo/README.md" || fail "README identity drifted"
grep -q -- "--certificate-oidc-issuer https://token.actions.githubusercontent.com" "$STUB_LOG" || fail "issuer not pinned"
[[ -z "$(find "$dir" -name '.go-dist.new.*')" ]] || fail "staged file left behind"

# --- version taken from the local manifest when no version is given
dir="$(new_install_dir local-version)"
GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/rel124" \
  bash "$repo/scripts/install.sh" >/dev/null
[[ "$("$dir/go-dist" version)" == "go-dist 1.2.4" ]] || fail "version from local manifest"

# --- checksum mismatch
cp -R "$work/rel123" "$work/tampered"
echo tamper >> "$work/tampered/go-dist_1.2.3_${os}_${arch}.tar.gz"
expect_failure "checksum mismatch" "$(new_install_dir checksum)" \
  GODIST_RELEASE_DIR="$work/tampered" GODIST_VERSION=v1.2.3

# --- cosign failure
expect_failure "cosign failure" "$(new_install_dir cosign)" \
  GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 STUB_COSIGN_FAIL=1

# --- cosign missing
expect_failure "cosign missing" "$(new_install_dir nocosign)" \
  GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 GODIST_COSIGN_BIN="$work/stub/missing"

# --- validly signed archive and manifest for a different release
mkdir "$work/forged"
cp "$work/rel124"/go-dist_1.2.4_${os}_${arch}.tar.gz "$work/forged/go-dist_1.2.3_${os}_${arch}.tar.gz"
sed 's/1\.2\.4_/1.2.3_/' "$work/rel124/SHA256SUMS" > "$work/forged/SHA256SUMS"   # header stays # version=1.2.4
sign_dummy "$work/forged"
expect_failure "release mismatch" "$(new_install_dir mismatch)" \
  GODIST_RELEASE_DIR="$work/forged" GODIST_VERSION=v1.2.3

# --- missing local artifact
expect_failure "missing artifact" "$(new_install_dir missing)" \
  GODIST_RELEASE_DIR="$work/does-not-exist" GODIST_VERSION=v1.2.3

# --- unsupported platform fails before any download or verification
mkdir "$work/fakebin"
printf '#!/bin/sh\necho FreeBSD\n' > "$work/fakebin/uname"
chmod +x "$work/fakebin/uname"
: > "$STUB_LOG"
dir="$(new_install_dir platform)"
if PATH="$work/fakebin:$PATH" GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/does-not-exist" \
  GODIST_VERSION=v1.2.3 bash "$repo/scripts/install.sh" >/dev/null 2>&1; then
  fail "unsupported platform should fail"
fi
assert_unchanged "$dir"
[[ ! -s "$STUB_LOG" ]] || fail "cosign ran on an unsupported platform"

# --- only stable releases are resolved from metadata
meta() { echo "$1" > "$work/meta.json"; }
stable='{"tag_name": "v1.2.3", "draft": false, "prerelease": false}'
meta "$stable"
dir="$(new_install_dir meta-ok)"
GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/rel123" GODIST_ALLOW_TEST_OVERRIDES=1 \
  GODIST_RELEASE_METADATA_URL="file://$work/meta.json" bash "$repo/scripts/install.sh" >/dev/null
[[ "$("$dir/go-dist" version)" == "go-dist 1.2.3" ]] || fail "metadata-resolved install"
for bad in \
  '{"tag_name": "v1.2.3", "draft": false, "prerelease": true}' \
  '{"tag_name": "v1.2.3", "draft": true, "prerelease": false}' \
  '{"tag_name": "v1.2.3-rc1", "draft": false, "prerelease": false}' \
  '{"tag_name": "latest", "draft": false, "prerelease": false}'; do
  meta "$bad"
  expect_failure "unstable metadata $bad" "$(new_install_dir "meta-bad-$RANDOM")" \
    GODIST_RELEASE_DIR="$work/rel123" GODIST_ALLOW_TEST_OVERRIDES=1 GODIST_RELEASE_METADATA_URL="file://$work/meta.json"
done

# --- the metadata override is refused outside test mode
meta "$stable"
expect_failure "metadata override without test mode" "$(new_install_dir override)" \
  GODIST_RELEASE_DIR="$work/rel123" GODIST_RELEASE_METADATA_URL="file://$work/meta.json"

# --- uninstall removes only the executable
dir="$work/uninstall"
mkdir -p "$dir" "$work/config/go-dist/versions/1.25.0"
cp "$work/ok/go-dist" "$dir/go-dist"
GODIST_INSTALL_DIR="$dir" bash "$repo/scripts/uninstall.sh" >/dev/null
[[ ! -e "$dir/go-dist" ]] || fail "uninstall left the executable"
[[ -d "$work/config/go-dist/versions/1.25.0" ]] || fail "uninstall removed managed distributions"
GODIST_INSTALL_DIR="$dir" bash "$repo/scripts/uninstall.sh" >/dev/null || fail "uninstall should be idempotent"

echo "Installer trust tests passed"
