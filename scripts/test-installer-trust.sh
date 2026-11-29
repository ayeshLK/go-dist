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

# --- the installer is safe to pipe
# stdin is the script itself, so it must not read it, and it must not depend on its own path.
dir="$(new_install_dir piped)"
cat "$repo/scripts/install.sh" | GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 \
  bash >/dev/null
[[ "$("$dir/go-dist" version)" == "go-dist 1.2.3" ]] || fail "piped install did not install"

# A script cut short never leaves a partial change. Cuts inside main are syntax
# errors; a cut before the final call defines main without running it; and
# everything above main is only assignments and definitions.
size="$(wc -c < "$repo/scripts/install.sh" | tr -d ' ')"
for pct in 2 5 10 20 35 50 65 80 90 97 99; do
  dir="$(new_install_dir "cut-$pct")"
  head -c "$((size * pct / 100))" "$repo/scripts/install.sh" |
    GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 bash >/dev/null 2>&1 || true
  assert_unchanged "$dir"
done
dir="$(new_install_dir cut-before-final-line)"
sed '$d' "$repo/scripts/install.sh" |
  GODIST_INSTALL_DIR="$dir" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 bash >/dev/null 2>&1 || true
assert_unchanged "$dir"
tail -1 "$repo/scripts/install.sh" | grep -qx 'main "$@"' || fail "the final line of install.sh must be the call to main"

# --- the installer reports what it did
install_dir_with() { # <name> <executable-body | ->: install dir whose go-dist runs the body ("-" for none)
  local d="$work/$1"
  mkdir -p "$d"
  if [[ "$2" != "-" ]]; then
    printf '#!/bin/sh\n%s\n' "$2" > "$d/go-dist"
    chmod +x "$d/go-dist"
  fi
  echo "$d"
}
install_output() { # <dir>: run the installer for 1.2.3 and print what it says
  GODIST_INSTALL_DIR="$1" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 bash "$repo/scripts/install.sh" 2>&1
}
installed_line() { sed -n 's/^\(installed go-dist .*\)$/\1/p' <<<"$1"; }

dir="$(install_dir_with msg-fresh -)"
out="$(install_output "$dir")"
[[ "$(installed_line "$out")" == "installed go-dist 1.2.3 at $dir/go-dist" ]] || fail "fresh install message: $(installed_line "$out")"

dir="$(install_dir_with msg-replace 'echo "go-dist 1.2.2"')"
out="$(install_output "$dir")"
[[ "$(installed_line "$out")" == "installed go-dist 1.2.3 at $dir/go-dist (previously 1.2.2)" ]] || fail "replacement message: $(installed_line "$out")"

# The tag has a v and the executable does not; they must still be seen as equal.
dir="$(install_dir_with msg-same 'echo "go-dist 1.2.3"')"
out="$(install_output "$dir")"
[[ "$(installed_line "$out")" == "installed go-dist 1.2.3 at $dir/go-dist (already at this version)" ]] || fail "same-version message: $(installed_line "$out")"
[[ "$(head -c 2 "$dir/go-dist")" != "#!" ]] || fail "a reinstall must replace the stub with the real executable"

for case_name in "prints-something-else:echo previous" "fails:exit 3" "prints-nothing:true" "not-go-dist:echo \"other 1.2.2\"" "extra-words:echo \"go-dist 1.2.2 extra\""; do
  dir="$(install_dir_with "msg-unreadable-${case_name%%:*}" "${case_name#*:}")"
  out="$(install_output "$dir")"
  [[ "$(installed_line "$out")" == "installed go-dist 1.2.3 at $dir/go-dist (previous version could not be read)" ]] ||
    fail "unreadable-previous message (${case_name%%:*}): $(installed_line "$out")"
  [[ "$("$dir/go-dist" version)" == "go-dist 1.2.3" ]] || fail "installation must proceed over an unreadable executable (${case_name%%:*})"
done
dir="$(install_dir_with msg-not-executable 'echo "go-dist 1.2.2"')"
chmod -x "$dir/go-dist"
out="$(install_output "$dir")"
[[ "$(installed_line "$out")" == "installed go-dist 1.2.3 at $dir/go-dist (previous version could not be read)" ]] || fail "non-executable previous: $(installed_line "$out")"

# An executable that reads stdin must not hang the installer: stdin is /dev/null for it.
# stdin here is an open pipe that stays silent for four seconds; the installer must
# finish well before that. (No timeout command: macOS has none, so the deadline is polled.)
dir="$(install_dir_with msg-stdin 'read x; echo "go-dist 1.2.2"')"
( install_output "$dir" > "$work/stdin.out" < <(sleep 4) ) &
runner=$!
for _ in $(seq 1 20); do kill -0 "$runner" 2>/dev/null || break; sleep 0.1; done
if kill -0 "$runner" 2>/dev/null; then
  kill "$runner" 2>/dev/null || true
  fail "the installer hung on an executable that reads stdin"
fi
wait "$runner" || fail "installer failed in the stdin case"
[[ "$(installed_line "$(cat "$work/stdin.out")")" == "installed go-dist 1.2.3 at $dir/go-dist (previously 1.2.2)" ]] || fail "stdin case message"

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
mkdir -p "$dir" "$work/gohome/versions/1.25.0"
cp "$work/ok/go-dist" "$dir/go-dist"
GODIST_INSTALL_DIR="$dir" bash "$repo/scripts/uninstall.sh" >/dev/null
[[ ! -e "$dir/go-dist" ]] || fail "uninstall left the executable"
[[ -d "$work/gohome/versions/1.25.0" ]] || fail "uninstall removed managed distributions"
GODIST_INSTALL_DIR="$dir" bash "$repo/scripts/uninstall.sh" >/dev/null || fail "uninstall should be idempotent"

# --- uninstall: not installed, piping, and the opt-in purge
uninstall_sh="$repo/scripts/uninstall.sh"
home="$work/uhome"
ghome="$home/.go-dist"   # the default go-dist home for HOME=$home

mkhome() { # <dir>: a go-dist home as the CLI leaves it, marker first
  mkdir -p "$1/versions/1.25.0" "$1/bin" "$1/tmp"
  printf 'go-dist home\n' > "$1/.go-dist-home"
  echo stub > "$1/versions/1.25.0/go"; : > "$1/lock"; ln -s versions/1.25.0 "$1/active"
}
make_state() { # <name>: an install dir with an executable, a marked default home, and unrelated neighbours
  rm -rf "$home"
  mkdir -p "$work/$1" "$home/go/bin" "$home/.config/other" "$home/mytools/bin"
  printf '#!/bin/sh\necho go-dist\n' > "$work/$1/go-dist"; chmod +x "$work/$1/go-dist"
  mkhome "$ghome"
  echo keep > "$home/go/bin/go"; echo keep > "$home/.config/other/data"; echo keep > "$home/mytools/bin/script"
  echo "$work/$1"
}
purge_run() { # <install-dir> [env...]: uninstall.sh with GODIST_PURGE=1 for the test home
  local d="$1"; shift
  env -u GODIST_HOME HOME="$home" GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 "$@" bash "$uninstall_sh" 2>&1
}
assert_intact() { # <install-dir> <home-dir> <what>: nothing was removed
  [[ -x "$1/go-dist" ]] || fail "$3: the executable was removed"
  [[ -d "$2/versions/1.25.0" ]] || fail "$3: the go-dist home was touched"
}
assert_neighbours() {
  [[ -f "$home/go/bin/go" && -f "$home/.config/other/data" && -f "$home/mytools/bin/script" ]] || fail "$1: something outside the go-dist home was touched"
}

# Not installed: says so and succeeds.
out="$(env HOME="$home" GODIST_INSTALL_DIR="$work/not-installed" bash "$uninstall_sh" 2>&1)" || fail "uninstall with nothing installed should succeed"
grep -q "go-dist is not installed at $work/not-installed/go-dist" <<<"$out" || fail "not-installed message: $out"

# Without the purge variable nothing but the executable goes, whatever else is set.
for value in unset 0 "" yes true 2; do
  d="$(make_state "plain-$value")"
  if [[ "$value" == unset ]]; then
    out="$(env -u GODIST_PURGE HOME="$home" GODIST_INSTALL_DIR="$d" bash "$uninstall_sh" 2>&1)"
  else
    out="$(env HOME="$home" GODIST_INSTALL_DIR="$d" GODIST_PURGE="$value" bash "$uninstall_sh" 2>&1)"
  fi
  [[ ! -e "$d/go-dist" ]] || fail "plain uninstall (purge=$value) left the executable"
  [[ -d "$ghome/versions/1.25.0" ]] || fail "plain uninstall (purge=$value) removed the go-dist home"
  grep -q "were preserved" <<<"$out" || fail "plain uninstall (purge=$value) message: $out"
  assert_neighbours "plain uninstall (purge=$value)"
done

# Purge: lists, removes the executable and the whole home (anything the user added included),
# reminds about PATH, and leaves the neighbours alone.
d="$(make_state purge)"
echo "my own file" > "$ghome/bin/my-script"
out="$(purge_run "$d")" || fail "purge failed: $out"
[[ ! -e "$d/go-dist" ]] || fail "purge left the executable"
[[ ! -e "$ghome" ]] || fail "purge left the go-dist home"
assert_neighbours "purge"
grep -q "purging: will remove $d/go-dist" <<<"$out" || fail "purge did not list the executable: $out"
grep -q "purging: will remove the go-dist home $ghome and everything in it" <<<"$out" || fail "purge did not list the home: $out"
grep -q "from your PATH" <<<"$out" || fail "purge did not remind about PATH: $out"
[[ "$(grep -n 'purging: will remove' <<<"$out" | head -1 | cut -d: -f1)" -lt "$(grep -n '^removed ' <<<"$out" | head -1 | cut -d: -f1)" ]] || fail "purge must list before removing"

# GODIST_HOME moves the purge; the default home is then left alone.
d="$(make_state purge-override)"
mkhome "$work/elsewhere/gh"
out="$(purge_run "$d" GODIST_HOME="$work/elsewhere/gh")" || fail "purge with GODIST_HOME failed: $out"
[[ ! -e "$work/elsewhere/gh" && -d "$ghome/versions/1.25.0" ]] || fail "GODIST_HOME must be purged and the default home left alone"
# A trailing slash is ignored, and the message shows the clean path.
for suffix in "/" "//"; do
  d="$(make_state "purge-slash")"; mkhome "$work/elsewhere/gh"
  out="$(purge_run "$d" GODIST_HOME="$work/elsewhere/gh$suffix")" || fail "purge with a trailing slash failed: $out"
  [[ ! -e "$work/elsewhere/gh" ]] || fail "a trailing slash stopped the purge"
  grep -q "the go-dist home $work/elsewhere/gh and everything in it" <<<"$out" || fail "trailing slash was not removed from the message: $out"
done
# An empty GODIST_HOME counts as unset.
d="$(make_state purge-empty-override)"
out="$(purge_run "$d" GODIST_HOME=)" || fail "purge with an empty GODIST_HOME failed: $out"
[[ ! -e "$ghome" ]] || fail "an empty GODIST_HOME must fall back to the default home"

# Nothing to purge: still removes the executable and succeeds; a second purge is fine.
d="$(make_state purge-nothing)"; rm -rf "$ghome"
out="$(purge_run "$d")" || fail "purge with no go-dist home should succeed: $out"
[[ ! -e "$d/go-dist" ]] || fail "purge with no go-dist home left the executable"
grep -q "nothing to purge" <<<"$out" || fail "nothing-to-purge message: $out"
purge_run "$d" >/dev/null || fail "a second purge should succeed"

# Refusals remove nothing at all, the executable included.
d="$(make_state refuse-home-unset)"
if out="$(env -u HOME -u GODIST_HOME GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with HOME unset should fail"; fi
assert_intact "$d" "$ghome" "HOME unset"; grep -q "HOME is not set" <<<"$out" || fail "HOME-unset message: $out"
d="$(make_state refuse-home-empty)"
if out="$(env -u GODIST_HOME HOME= GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with an empty HOME should fail"; fi
assert_intact "$d" "$ghome" "HOME empty"; grep -q "HOME is not set" <<<"$out" || fail "empty-HOME message: $out"

# Relative paths must not turn the purge into a delete relative to the working directory.
d="$(make_state refuse-relative-home)"
mkdir -p "$work/cwd"; rm -rf "$work/cwd/relhome"; mkhome "$work/cwd/relhome/.go-dist"
if out="$(cd "$work/cwd" && env -u GODIST_HOME HOME=relhome GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with a relative HOME should fail"; fi
assert_intact "$d" "$ghome" "relative HOME"; grep -q "HOME is not an absolute path" <<<"$out" || fail "relative-HOME message: $out"
[[ -d "$work/cwd/relhome/.go-dist/versions/1.25.0" ]] || fail "a relative HOME made the purge delete under the working directory"
d="$(make_state refuse-relative-godist-home)"
rm -rf "$work/cwd/rel"; mkhome "$work/cwd/rel"
if out="$(cd "$work/cwd" && purge_run "$d" GODIST_HOME=rel)"; then fail "purge with a relative GODIST_HOME should fail"; fi
assert_intact "$d" "$ghome" "relative GODIST_HOME"; grep -q "GODIST_HOME must be an absolute path" <<<"$out" || fail "relative-GODIST_HOME message: $out"
[[ -d "$work/cwd/rel/versions/1.25.0" ]] || fail "a relative GODIST_HOME made the purge delete under the working directory"

# A symlinked home is never followed or removed, and the user is told to remove it by hand.
d="$(make_state refuse-symlink)"
mkhome "$work/elsewhere/real"; echo keep > "$work/elsewhere/real/keep"
rm -rf "$ghome"; ln -s "$work/elsewhere/real" "$ghome"
if out="$(purge_run "$d")"; then fail "purge of a symlinked home should fail"; fi
[[ -x "$d/go-dist" && -L "$ghome" && -f "$work/elsewhere/real/keep" ]] || fail "purge touched a symlinked home or the executable"
grep -q "symbolic link" <<<"$out" && grep -q "Remove it by hand" <<<"$out" || fail "symlink message: $out"

# A home that is a file is refused too.
d="$(make_state refuse-file)"
rm -rf "$ghome"; echo data > "$ghome"
if out="$(purge_run "$d")"; then fail "purge of a file should fail"; fi
[[ -x "$d/go-dist" && -f "$ghome" ]] || fail "purge touched a file or the executable"
grep -q "not a directory" <<<"$out" && grep -q "Remove it by hand" <<<"$out" || fail "not-a-directory message: $out"

# A directory that go-dist did not mark is never purged, whatever it holds.
d="$(make_state refuse-home-itself)"
if out="$(purge_run "$d" GODIST_HOME="$home")"; then fail "purge of the user's home directory should fail"; fi
assert_intact "$d" "$ghome" "GODIST_HOME=HOME"; assert_neighbours "GODIST_HOME=HOME"
grep -q "not a go-dist home" <<<"$out" || fail "unmarked-directory message: $out"
d="$(make_state refuse-foreign-bin)"
if out="$(purge_run "$d" GODIST_HOME="$home/mytools")"; then fail "purge of a directory with only a foreign bin should fail"; fi
assert_intact "$d" "$ghome" "foreign bin"; assert_neighbours "foreign bin"
d="$(make_state refuse-unmarked-lookalike)"   # go-dist-shaped, but no marker
rm -rf "$work/lookalike"; mkdir -p "$work/lookalike/versions/1.25.0" "$work/lookalike/bin"
if out="$(purge_run "$d" GODIST_HOME="$work/lookalike")"; then fail "purge of an unmarked lookalike should fail"; fi
assert_intact "$d" "$ghome" "lookalike"; [[ -d "$work/lookalike/versions/1.25.0" ]] || fail "the lookalike was touched"
d="$(make_state refuse-empty-unmarked)"
rm -rf "$work/emptyhome"; mkdir "$work/emptyhome"
if out="$(purge_run "$d" GODIST_HOME="$work/emptyhome")"; then fail "purge of an unmarked empty directory should fail"; fi
assert_intact "$d" "$ghome" "empty unmarked"; [[ -d "$work/emptyhome" ]] || fail "the empty directory was removed"
# A marker that is not valid: wrong text, a link to a valid one, or a FIFO.
bad_marker_case() { # <name> <setup-fn>
  local name="$1" setup="$2" mh="$work/badmarker-$1"
  d="$(make_state "refuse-marker-$name")"
  rm -rf "$mh"; mkhome "$mh"; rm -f "$mh/.go-dist-home"; "$setup" "$mh"
  if out="$(purge_run "$d" GODIST_HOME="$mh")"; then fail "purge with a $name marker should fail"; fi
  assert_intact "$d" "$ghome" "$name marker"; [[ -d "$mh/versions/1.25.0" ]] || fail "the home with a $name marker was touched"
  grep -q "not a go-dist home" <<<"$out" || fail "$name marker message: $out"
}
wrong_text() { printf 'something else\n' > "$1/.go-dist-home"; }
linked() { printf 'go-dist home\n' > "$1/real-marker"; ln -s real-marker "$1/.go-dist-home"; }
empty_marker() { : > "$1/.go-dist-home"; }
prefixed() { printf 'x go-dist home\n' > "$1/.go-dist-home"; }
bad_marker_case wrong-text wrong_text
bad_marker_case linked linked
bad_marker_case empty empty_marker
bad_marker_case prefixed prefixed
# A FIFO marker must be refused without the script blocking on it (no timeout on macOS: poll).
d="$(make_state refuse-marker-fifo)"
mh="$work/badmarker-fifo"; rm -rf "$mh"; mkhome "$mh"; rm -f "$mh/.go-dist-home"; mkfifo "$mh/.go-dist-home"
( env -u GODIST_HOME HOME="$home" GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 GODIST_HOME="$mh" bash "$uninstall_sh" > "$work/fifo.out" 2>&1 ) &
fifo_pid=$!
for _ in $(seq 1 30); do kill -0 "$fifo_pid" 2>/dev/null || break; sleep 0.1; done
if kill -0 "$fifo_pid" 2>/dev/null; then
  kill "$fifo_pid" 2>/dev/null || true; pkill -P "$fifo_pid" 2>/dev/null || true
  fail "the uninstaller blocked on a FIFO marker"
fi
if wait "$fifo_pid"; then fail "purge with a FIFO marker should fail"; fi
assert_intact "$d" "$ghome" "FIFO marker"; grep -q "not a go-dist home" "$work/fifo.out" || fail "FIFO marker message: $(cat "$work/fifo.out")"
# The marker's first line decides: more lines after it, and no final newline, are fine.
for content in 'go-dist home\nextra line\n' 'go-dist home'; do
  d="$(make_state accept-marker)"; mh="$work/okmarker"; rm -rf "$mh"; mkhome "$mh"; printf "$content" > "$mh/.go-dist-home"
  purge_run "$d" GODIST_HOME="$mh" >/dev/null || fail "purge should accept a marker whose first line is exact"
  [[ ! -e "$mh" ]] || fail "a valid marker was not accepted"
done

# A home the real CLI created is accepted: the CLI and the script agree on the marker.
d="$(make_state cli-created)"
rm -rf "$work/clihome"
GODIST_HOME="$work/clihome" "$work/ok/go-dist" list --offline >/dev/null || fail "the CLI could not create a home"
[[ -f "$work/clihome/.go-dist-home" ]] || fail "the CLI did not mark its home"
out="$(purge_run "$d" GODIST_HOME="$work/clihome")" || fail "purge refused a home the CLI created: $out"
[[ ! -e "$work/clihome" ]] || fail "purge left the CLI-created home"
# And the CLI refuses a directory that purge would refuse.
mkdir -p "$work/foreign/bin"; echo x > "$work/foreign/bin/mine"
if GODIST_HOME="$work/foreign" "$work/ok/go-dist" list --offline >/dev/null 2>&1; then fail "the CLI adopted a non-empty directory it did not create"; fi
[[ "$(ls -A "$work/foreign")" == "bin" ]] || fail "the CLI changed a foreign directory"

# --- the uninstaller is safe to pipe, and a cut script removes nothing
d="$(make_state piped-uninstall)"
cat "$uninstall_sh" | env HOME="$home" GODIST_INSTALL_DIR="$d" bash >/dev/null
[[ ! -e "$d/go-dist" && -d "$ghome/versions/1.25.0" ]] || fail "piped uninstall did not behave like a file run"
d="$(make_state piped-purge)"
cat "$uninstall_sh" | env HOME="$home" GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash >/dev/null
[[ ! -e "$d/go-dist" && ! -e "$ghome" ]] || fail "piped purge did not behave like a file run"
usize="$(wc -c < "$uninstall_sh" | tr -d ' ')"
for pct in 2 5 10 20 35 50 65 80 90 97 99; do
  d="$(make_state "ucut-$pct")"
  head -c "$((usize * pct / 100))" "$uninstall_sh" |
    env HOME="$home" GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash >/dev/null 2>&1 || true
  assert_intact "$d" "$ghome" "uninstall script cut at $pct%"
done
d="$(make_state ucut-before-final-line)"
sed '$d' "$uninstall_sh" |
  env HOME="$home" GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash >/dev/null 2>&1 || true
assert_intact "$d" "$ghome" "uninstall script without its final line"
tail -1 "$uninstall_sh" | grep -qx 'main "$@"' || fail "the final line of uninstall.sh must be the call to main"

echo "Installer trust tests passed"
