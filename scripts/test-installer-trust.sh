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

# The installer edits shell profiles, so every run here uses an isolated HOME and,
# unless a test opts in, leaves profiles alone. Without this a test would edit the
# profile of whoever runs it.
export HOME="$work/default-home"
mkdir -p "$HOME"
export GODIST_NO_MODIFY_PROFILE=1
unset GODIST_PROFILE ZDOTDIR XDG_CONFIG_HOME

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
grep -qF "$identity" "$repo/SECURITY.md" || fail "SECURITY.md identity drifted"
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

# --- shell profile setup
mkdir -p "$work/uname-darwin" "$work/uname-linux"
for sys in darwin:Darwin linux:Linux; do
  printf '#!/bin/sh\nif [ "$1" = "-s" ]; then echo %s; else exec /usr/bin/uname "$@"; fi\n' "${sys#*:}" > "$work/uname-${sys%%:*}/uname"
  chmod +x "$work/uname-${sys%%:*}/uname"
done
block_head='# >>> go-dist >>>
# Managed by go-dist: the installer and uninstaller rewrite this block.'
created_note='# go-dist created this file; the uninstaller removes it if nothing else is in it.'
expect_block() { # <shell> <executable> <1 if the installer created the file>: the block, written out independently
  local shell="$1" exe="$2" created="$3"
  printf '%s\n' "$block_head"
  if [[ "$created" == 1 ]]; then printf '%s\n' "$created_note"; fi
  if [[ "$shell" == fish ]]; then
    printf "if test -x '%s'\n    '%s' init fish | source\nend\n" "$exe" "$exe"
  else
    printf "if [ -x '%s' ]; then eval \"\$('%s' init %s)\"; fi\n" "$exe" "$exe" "$shell"
  fi
  printf '# <<< go-dist <<<\n'
}
new_home() { mktemp -d "$work/ph.XXXXXX"; }
inst() { # <home> <shell path> [VAR=value ...]: run the installer for that HOME and SHELL, profiles enabled
  local h="$1" sh="$2"
  shift 2
  env -u GODIST_NO_MODIFY_PROFILE -u GODIST_PROFILE -u ZDOTDIR -u XDG_CONFIG_HOME \
    HOME="$h" SHELL="$sh" GODIST_INSTALL_DIR="$h/.local/bin" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 \
    "$@" bash "$repo/scripts/install.sh" 2>&1
}
file_mode() { stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"; }
count_lines() { grep -cxF "$2" "$1" || true; }

# zsh: a fresh home gets ~/.zshrc with exactly the block, recording that it was created.
h="$(new_home)"
out="$(inst "$h" /bin/zsh)" || fail "installer failed with a profile to set up: $out"
check_eq() { [[ "$2" == "$3" ]] || { printf 'FAIL: %s\n--- got ---\n%s\n--- want ---\n%s\n' "$1" "$2" "$3" >&2; exit 1; }; }
check_eq "zsh profile content" "$(cat "$h/.zshrc")" "$(expect_block zsh "$h/.local/bin/go-dist" 1)"
[[ "$(file_mode "$h/.zshrc")" == 644 ]] || fail "a created profile should be 0644, got $(file_mode "$h/.zshrc")"
grep -q "added go-dist to $h/.zshrc" <<<"$out" && grep -q "source $h/.zshrc" <<<"$out" || fail "the installer must say what it changed and how to load it: $out"

# A second run changes nothing, byte for byte, and says so.
cp "$h/.zshrc" "$work/zshrc.before"
out="$(inst "$h" /bin/zsh)"
cmp -s "$h/.zshrc" "$work/zshrc.before" || fail "a second run changed the profile"
grep -q "already set up in $h/.zshrc" <<<"$out" || fail "second run message: $out"

# A different executable path is rewritten in the one block; the created-file note survives.
out="$(inst "$h" /bin/zsh GODIST_INSTALL_DIR="$h/other-bin")"
[[ "$(count_lines "$h/.zshrc" '# >>> go-dist >>>')" == 1 && "$(count_lines "$h/.zshrc" '# <<< go-dist <<<')" == 1 ]] || fail "reinstall left more than one block"
check_eq "block rewritten with the new path and the created note kept" "$(cat "$h/.zshrc")" "$(expect_block zsh "$h/other-bin/go-dist" 1)"
grep -q "updated the go-dist block in $h/.zshrc" <<<"$out" || fail "update message: $out"

# Surrounding content, a profile with no final newline, permissions, and symbolic links.
h="$(new_home)"
printf 'export A=1\nalias ll="ls -l"\n' > "$h/.zshrc"
chmod 640 "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
{ printf 'export A=1\nalias ll="ls -l"\n\n'; expect_block zsh "$h/.local/bin/go-dist" 0; } > "$work/want"
cmp -s "$h/.zshrc" "$work/want" || fail "content around the block changed: $(cat "$h/.zshrc")"
[[ "$(file_mode "$h/.zshrc")" == 640 ]] || fail "permissions changed: $(file_mode "$h/.zshrc")"
! grep -qF "$created_note" "$h/.zshrc" || fail "a file that already existed must not be marked as created"
# exactly one blank line always separates the block from what was there, even after a blank last
# line, so that the uninstaller can remove exactly that line and restore the file
h="$(new_home)"; printf 'export A=1\n\n' > "$h/.zshrc"; inst "$h" /bin/zsh >/dev/null
{ printf 'export A=1\n\n\n'; expect_block zsh "$h/.local/bin/go-dist" 0; } > "$work/want"
cmp -s "$h/.zshrc" "$work/want" || fail "one separator blank line is expected: $(cat "$h/.zshrc")"
# no final newline: the last line is kept, then a blank line and the block
h="$(new_home)"; printf 'export A=1' > "$h/.zshrc"; inst "$h" /bin/zsh >/dev/null
{ printf 'export A=1\n\n'; expect_block zsh "$h/.local/bin/go-dist" 0; } > "$work/want"
cmp -s "$h/.zshrc" "$work/want" || fail "a profile without a final newline: $(cat "$h/.zshrc")"
# an empty profile that existed before is filled, not recorded as created
h="$(new_home)"; : > "$h/.zshrc"; inst "$h" /bin/zsh >/dev/null
check_eq "an empty existing profile" "$(cat "$h/.zshrc")" "$(expect_block zsh "$h/.local/bin/go-dist" 0)"
# a symbolic link (a dotfile manager's) is edited through, never replaced
h="$(new_home)"; mkdir -p "$h/dotfiles"; printf 'export A=1\n' > "$h/dotfiles/zshrc"; ln -s dotfiles/zshrc "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
[[ -L "$h/.zshrc" && "$(readlink "$h/.zshrc")" == dotfiles/zshrc ]] || fail "the profile link was replaced"
grep -qxF '# >>> go-dist >>>' "$h/dotfiles/zshrc" && grep -qxF 'export A=1' "$h/dotfiles/zshrc" || fail "the link's target was not edited"
h="$(new_home)"; mkdir -p "$h/a" "$h/b"; printf 'x\n' > "$h/b/real"; ln -s ../b/real "$h/a/link"; ln -s a/link "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
[[ -L "$h/.zshrc" && -L "$h/a/link" ]] && grep -qxF '# >>> go-dist >>>' "$h/b/real" || fail "a chain of links was not followed"
# no leftover temporary files next to the profile
h="$(new_home)"; inst "$h" /bin/zsh >/dev/null
[[ -z "$(find "$h" -maxdepth 1 -name '.go-dist-profile.*')" ]] || fail "a temporary file was left behind"

# ZDOTDIR is honoured for zsh.
h="$(new_home)"; mkdir -p "$h/zdot"
inst "$h" /bin/zsh ZDOTDIR="$h/zdot" >/dev/null
[[ -f "$h/zdot/.zshrc" && ! -e "$h/.zshrc" ]] || fail "ZDOTDIR was not honoured"

# bash on macOS reads the first of three files: never create one that shadows another.
darwin="PATH=$work/uname-darwin:$PATH"
h="$(new_home)"; printf 'export FROM_PROFILE=yes\n' > "$h/.profile"
inst "$h" /bin/bash "$darwin" >/dev/null
[[ -f "$h/.profile" && ! -e "$h/.bash_profile" && ! -e "$h/.bash_login" ]] || fail "macOS bash: only .profile existed, so only .profile may be edited: $(ls -A "$h")"
grep -qxF '# >>> go-dist >>>' "$h/.profile" || fail "macOS bash: .profile was not edited"
check_eq "a login bash still reads the user's .profile" "$(env -i HOME="$h" PATH=/usr/bin:/bin bash -l -c 'echo "${FROM_PROFILE:-missing}"')" "yes"
h="$(new_home)"; printf 'export A=1\n' > "$h/.bash_profile"; printf 'x\n' > "$h/.profile"
inst "$h" /bin/bash "$darwin" >/dev/null
grep -qxF '# >>> go-dist >>>' "$h/.bash_profile" && ! grep -qxF '# >>> go-dist >>>' "$h/.profile" || fail "macOS bash: .bash_profile exists and comes first"
h="$(new_home)"; printf 'x\n' > "$h/.bash_login"; printf 'x\n' > "$h/.profile"
inst "$h" /bin/bash "$darwin" >/dev/null
grep -qxF '# >>> go-dist >>>' "$h/.bash_login" && ! grep -qxF '# >>> go-dist >>>' "$h/.profile" && [[ ! -e "$h/.bash_profile" ]] || fail "macOS bash: .bash_login comes before .profile"
h="$(new_home)"
inst "$h" /bin/bash "$darwin" >/dev/null
[[ -f "$h/.bash_profile" && ! -e "$h/.profile" && ! -e "$h/.bashrc" && ! -e "$h/.bash_login" ]] || fail "macOS bash with no profile creates .bash_profile only: $(ls -A "$h")"
# bash elsewhere uses ~/.bashrc, created if missing, whatever else exists.
linux="PATH=$work/uname-linux:$PATH"
h="$(new_home)"; printf 'x\n' > "$h/.bash_profile"; printf 'x\n' > "$h/.profile"
inst "$h" /bin/bash "$linux" >/dev/null
grep -qxF '# >>> go-dist >>>' "$h/.bashrc" && ! grep -qxF '# >>> go-dist >>>' "$h/.bash_profile" "$h/.profile" || fail "Linux bash must use .bashrc"
check_eq "the bash block names bash" "$(grep -c 'init bash' "$h/.bashrc")" "1"

# fish: a go-dist file in conf.d with fish syntax; XDG_CONFIG_HOME honoured when absolute.
h="$(new_home)"
inst "$h" /usr/bin/fish >/dev/null
check_eq "fish file" "$(cat "$h/.config/fish/conf.d/go-dist.fish")" "$(expect_block fish "$h/.local/bin/go-dist" 1)"
h="$(new_home)"
inst "$h" /usr/bin/fish XDG_CONFIG_HOME="$h/xdg" >/dev/null
[[ -f "$h/xdg/fish/conf.d/go-dist.fish" && ! -e "$h/.config" ]] || fail "an absolute XDG_CONFIG_HOME was not honoured"
h="$(new_home)"
inst "$h" /usr/bin/fish XDG_CONFIG_HOME=relative >/dev/null
[[ -f "$h/.config/fish/conf.d/go-dist.fish" && ! -e "$h/relative" ]] || fail "a relative XDG_CONFIG_HOME must be ignored"

# Opting out, choosing the file, an unknown shell, and a missing home.
h="$(new_home)"
out="$(inst "$h" /bin/zsh GODIST_NO_MODIFY_PROFILE=1)"
[[ -z "$(find "$h" -mindepth 1 -maxdepth 1 ! -name .local)" ]] || fail "the opt-out still created files: $(ls -A "$h")"
grep -q "init zsh" <<<"$out" && grep -q "not changing any shell profile" <<<"$out" || fail "the opt-out must print the line to add: $out"
h="$(new_home)"
inst "$h" /bin/zsh GODIST_PROFILE="$h/my-profile" >/dev/null
[[ -f "$h/my-profile" && ! -e "$h/.zshrc" ]] || fail "GODIST_PROFILE was not used"
h="$(new_home)"
inst "$h" /bin/tcsh GODIST_PROFILE="$h/my-profile" >/dev/null
grep -q "init sh" "$h/my-profile" || fail "an explicit profile with an unknown shell gets the sh code"
for unknown in /bin/tcsh /usr/bin/dash ""; do
  h="$(new_home)"
  out="$(inst "$h" "$unknown")" || fail "an unknown shell must not fail the install"
  [[ -z "$(find "$h" -maxdepth 1 -type f)" && ! -e "$h/.config" ]] || fail "an unknown shell ($unknown) changed a profile: $(ls -A "$h")"
  grep -q "could not tell which shell you use" <<<"$out" && grep -q 'init sh' <<<"$out" || fail "an unknown shell ($unknown) must print the line to add: $out"
done

# A profile that cannot be written is a warning, not a failure, and is left unchanged.
if [[ "$(id -u)" != 0 ]]; then
  h="$(new_home)"; printf 'export A=1\n' > "$h/.zshrc"; chmod 444 "$h/.zshrc"
  out="$(inst "$h" /bin/zsh)" || fail "an unwritable profile must not fail the install"
  grep -q "warning: could not update $h/.zshrc" <<<"$out" && grep -q 'init zsh' <<<"$out" || fail "unwritable profile message: $out"
  [[ "$(cat "$h/.zshrc")" == 'export A=1' ]] || fail "an unwritable profile was changed"
  [[ -x "$h/.local/bin/go-dist" ]] || fail "the executable must still be installed"
  chmod 644 "$h/.zshrc"
  h="$(new_home)"; mkdir -p "$h/ro"; : > "$h/ro/.zshrc"; chmod 555 "$h/ro"
  out="$(inst "$h" /bin/zsh ZDOTDIR="$h/ro")" || fail "an unwritable directory must not fail the install"
  grep -q "warning: could not update" <<<"$out" || fail "unwritable directory message: $out"
  chmod 755 "$h/ro"
fi
h="$(new_home)"; mkdir "$h/.zshrc"
out="$(inst "$h" /bin/zsh)" || fail "a profile that is a directory must not fail the install"
grep -q "warning: could not update $h/.zshrc: .* is not a regular file" <<<"$out" || fail "directory profile message: $out"
# a damaged block (start marker, no end marker) is never rewritten
h="$(new_home)"; printf 'export A=1\n# >>> go-dist >>>\nstale\n' > "$h/.zshrc"
cp "$h/.zshrc" "$work/damaged"
out="$(inst "$h" /bin/zsh)" || fail "a damaged block must not fail the install"
cmp -s "$h/.zshrc" "$work/damaged" || fail "a damaged block was rewritten"
grep -q "no end marker" <<<"$out" || fail "damaged block message: $out"
# duplicate blocks collapse to one
h="$(new_home)"; { printf 'a\n'; expect_block zsh /old/go-dist 0; printf 'b\n'; expect_block zsh /older/go-dist 0; printf 'c\n'; } > "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
[[ "$(count_lines "$h/.zshrc" '# >>> go-dist >>>')" == 1 ]] && grep -qxF 'b' "$h/.zshrc" && grep -qxF 'c' "$h/.zshrc" || fail "duplicate blocks were not collapsed: $(cat "$h/.zshrc")"

# A script cut short never edits a profile (everything runs inside main, after the install).
isize="$(wc -c < "$repo/scripts/install.sh" | tr -d ' ')"
for pct in 5 20 40 60 80 90 95 99; do
  h="$(new_home)"
  head -c "$((isize * pct / 100))" "$repo/scripts/install.sh" |
    env -u GODIST_NO_MODIFY_PROFILE HOME="$h" SHELL=/bin/zsh GODIST_INSTALL_DIR="$h/.local/bin" GODIST_RELEASE_DIR="$work/rel123" GODIST_VERSION=v1.2.3 bash >/dev/null 2>&1 || true
  [[ ! -e "$h/.zshrc" ]] || fail "a script cut at $pct% changed a profile"
done

# The install-directory message appears whether or not the profile was set up.
h="$(new_home)"
out="$(inst "$h" /bin/zsh)"
grep -q "is not on your PATH; terminals that load your profile get a go-dist command" <<<"$out" || fail "install directory note with a profile: $out"
out="$(inst "$h" /bin/zsh GODIST_NO_MODIFY_PROFILE=1)"
grep -q "add $h/.local/bin to PATH to run go-dist" <<<"$out" || fail "install directory note without a profile: $out"
out="$(inst "$h" /bin/zsh PATH="$h/.local/bin:$PATH")"
! grep -q "PATH" <<<"$out" || fail "no PATH note is wanted when the directory is already on PATH: $out"

# With the executable gone, a new shell starts silently, even under set -e.
h="$(new_home)"; inst "$h" /bin/zsh >/dev/null; inst "$h" /bin/bash >/dev/null
rm "$h/.local/bin/go-dist"
if command -v zsh >/dev/null 2>&1; then
  check_eq "zsh starts silently with the executable gone" "$(env -i HOME="$h" PATH=/usr/bin:/bin "$(command -v zsh)" -i -o noglobalrcs -c 'echo ok' 2>&1)" "ok"
fi
check_eq "bash under set -e starts silently with the executable gone" "$(for f in "$h"/.bash_profile "$h"/.bashrc; do [[ -f "$f" ]] && env -i HOME="$h" PATH=/usr/bin:/bin bash --noprofile --norc -c "set -e; . '$f'; echo ok" 2>&1; done)" "ok"

# End to end with real shells: a new terminal, and an open one that sources the profile, find the managed go.
e2e_check() { # <name> <shell binary> <profile relative to HOME> <script run in a fresh shell>
  local name="$1" shell="$2" profile="$3" script="$4" out
  h="$(new_home)"
  inst "$h" "$shell" >/dev/null
  # a real executable, a managed home with a stub version, and a decoy go ahead of it on PATH
  HOME="$h" "$h/.local/bin/go-dist" list --offline >/dev/null
  mkdir -p "$h/.go-dist/versions/1.25.0/bin" "$h/decoy"
  printf '#!/bin/sh\necho "go version go1.25.0 stub/stub"\n' > "$h/.go-dist/versions/1.25.0/bin/go"
  printf '#!/bin/sh\necho decoy-go\n' > "$h/decoy/go"
  chmod +x "$h/.go-dist/versions/1.25.0/bin/go" "$h/decoy/go"
  HOME="$h" "$h/.local/bin/go-dist" use 1.25.0 >/dev/null
  script="${script//@PROFILE@/$h/$profile}"
  out="$(env -i HOME="$h" PATH="$h/decoy:/usr/bin:/bin" "$shell" "${@:5}" -c "$script" 2>/dev/null)"
  printf '%s' "$out"
}
v125="go version go1.25.0 stub/stub"
if command -v zsh >/dev/null 2>&1; then
  check_eq "zsh: a new terminal finds the managed go" "$(e2e_check x "$(command -v zsh)" .zshrc 'go version' -i)" "$v125"
  check_eq "zsh: sourcing the profile in an open terminal, twice" "$(e2e_check x "$(command -v zsh)" .zshrc 'echo before=$(go); source @PROFILE@; echo a=$(go); source @PROFILE@; echo b=$(go); echo n=$(printf %s "$PATH" | tr : "\n" | grep -c "/.go-dist/bin$")' -f)" "before=decoy-go
a=$v125
b=$v125
n=1"
fi
if [[ "$(uname -s)" == Darwin ]]; then
  check_eq "bash: a new login terminal finds the managed go" "$(e2e_check x "$(command -v bash)" .bash_profile 'go version' -l)" "$v125"
else
  check_eq "bash: a new interactive terminal finds the managed go" "$(e2e_check x "$(command -v bash)" .bashrc 'go version' -i)" "$v125"
fi
bash_profile=.bashrc; [[ "$(uname -s)" == Darwin ]] && bash_profile=.bash_profile
check_eq "bash: sourcing the profile in an open terminal, twice" "$(e2e_check x "$(command -v bash)" "$bash_profile" 'echo before=$(go); . @PROFILE@; echo a=$(go); . @PROFILE@; echo b=$(go); echo n=$(printf %s "$PATH" | tr : "\n" | grep -c "/.go-dist/bin$")' --noprofile --norc)" "before=decoy-go
a=$v125
b=$v125
n=1"

# The text the installer writes is the text go-dist prints in its guidance.
h="$(new_home)"
inst "$h" /bin/zsh >/dev/null
installed_block="$(cat "$h/.zshrc")"
h2="$(new_home)"; mkdir -p "$h2/bin-only"
HOME="$h2" "$h/.local/bin/go-dist" list --offline >/dev/null
mkdir -p "$h2/.go-dist/versions/1.25.0/bin"; printf '#!/bin/sh\n' > "$h2/.go-dist/versions/1.25.0/bin/go"; chmod +x "$h2/.go-dist/versions/1.25.0/bin/go"
guidance="$(env -i HOME="$h2" SHELL=/bin/zsh PATH=/usr/bin:/bin "$h/.local/bin/go-dist" use 1.25.0)"
printed_block="$(printf '%s\n' "$guidance" | sed -n "/^  cat >> ~\/.zshrc <<'EOF'\$/,/^EOF\$/p" | sed '1d;$d')"
# the guidance names the executable it runs, which here is the one installed under $h
check_eq "the installer's block equals the one go-dist prints" "$installed_block" "$printed_block"

# --- uninstall removes the shell setup, and only that
uninst() { # <home> <shell path> [VAR=value ...]: run the uninstaller for that HOME and SHELL, profiles enabled
  local h="$1" sh="$2"
  shift 2
  env -u GODIST_NO_MODIFY_PROFILE -u GODIST_PROFILE -u ZDOTDIR -u XDG_CONFIG_HOME -u GODIST_PURGE \
    HOME="$h" SHELL="$sh" GODIST_INSTALL_DIR="$h/.local/bin" "$@" bash "$repo/scripts/uninstall.sh" 2>&1
}
roundtrip() { # <name> <original content, printf format> <expected after, printf format>
  local name="$1" h
  h="$(new_home)"
  printf "$2" > "$h/.zshrc"
  inst "$h" /bin/zsh >/dev/null
  grep -qxF '# >>> go-dist >>>' "$h/.zshrc" || fail "round trip ($name): the installer did not add the block"
  uninst "$h" /bin/zsh >/dev/null || fail "round trip ($name): the uninstaller failed"
  printf "$3" > "$work/want"
  cmp -s "$h/.zshrc" "$work/want" || { printf 'FAIL: round trip (%s) did not restore the file\n--- got ---\n%s\n--- want ---\n%s\n' "$name" "$(cat "$h/.zshrc")" "$(cat "$work/want")" >&2; exit 1; }
}

# A file the installer created, holding only the block, is removed: no file to no file.
h="$(new_home)"
inst "$h" /bin/zsh >/dev/null
[[ -f "$h/.zshrc" ]] || fail "setup: the installer should have created .zshrc"
out="$(uninst "$h" /bin/zsh)" || fail "uninstall failed: $out"
[[ ! -e "$h/.zshrc" ]] || fail "a file the installer created was left behind"
grep -q "removed $h/.zshrc (it only held the go-dist block)" <<<"$out" || fail "deleted-file message: $out"
[[ ! -e "$h/.local/bin/go-dist" ]] || fail "the executable was not removed"
# and install then works again after an uninstall
inst "$h" /bin/zsh >/dev/null && [[ -f "$h/.zshrc" ]] || fail "a reinstall after an uninstall failed"

# Files that existed are restored byte for byte, whatever their ending.
roundtrip "content" 'export A=1\nalias ll="ls -l"\n' 'export A=1\nalias ll="ls -l"\n'
roundtrip "ends with a blank line" 'export A=1\n\n' 'export A=1\n\n'
roundtrip "several blank lines inside" 'a\nb\n\n\nc\n' 'a\nb\n\n\nc\n'
roundtrip "a pre-existing empty file is kept, empty" '' ''
roundtrip "only a newline" '\n' '\n'
roundtrip "no final newline gains one" 'export A=1' 'export A=1\n'
h="$(new_home)"; : > "$h/.zshrc"; inst "$h" /bin/zsh >/dev/null; uninst "$h" /bin/zsh >/dev/null
[[ -f "$h/.zshrc" && ! -s "$h/.zshrc" ]] || fail "an empty profile that existed before must stay, empty"

# A created file that the user then added to keeps the user's lines.
h="$(new_home)"
inst "$h" /bin/zsh >/dev/null
printf 'export B=2\n' >> "$h/.zshrc"
uninst "$h" /bin/zsh >/dev/null
[[ "$(cat "$h/.zshrc")" == 'export B=2' ]] || fail "a created profile with later additions must keep them: $(cat "$h/.zshrc")"
# text around a block in the middle of a file is kept
h="$(new_home)"
{ printf 'before\n'; expect_block zsh /x/go-dist 0; printf 'after\n'; } > "$h/.zshrc"
uninst "$h" /bin/zsh >/dev/null
[[ "$(cat "$h/.zshrc")" == "before
after" ]] || fail "text around a block was not kept: $(cat "$h/.zshrc")"

# macOS bash: a .bash_profile the installer created would shadow ~/.profile if left empty.
h="$(new_home)"; printf 'export FROM_PROFILE=yes\n' > "$h/.profile"
inst "$h" /bin/bash PATH="$work/uname-darwin:$PATH" >/dev/null
rm -f "$h/.bash_profile"          # (the installer used .profile: nothing was created)
h="$(new_home)"
inst "$h" /bin/bash PATH="$work/uname-darwin:$PATH" >/dev/null
[[ -f "$h/.bash_profile" ]] || fail "setup: .bash_profile should have been created"
printf 'export FROM_PROFILE=yes\n' > "$h/.profile"     # the user's real profile appears later
check_eq "with the block in place, .bash_profile shadows .profile" "$(env -i HOME="$h" PATH=/usr/bin:/bin bash -l -c 'echo "${FROM_PROFILE:-missing}"')" "missing"
uninst "$h" /bin/bash >/dev/null
[[ ! -e "$h/.bash_profile" ]] || fail "the .bash_profile the installer created was not removed"
check_eq "after the uninstall a login bash reads .profile again" "$(env -i HOME="$h" PATH=/usr/bin:/bin bash -l -c 'echo "${FROM_PROFILE:-missing}"')" "yes"

# A symbolic link is edited through, never replaced.
h="$(new_home)"; mkdir -p "$h/dotfiles"; printf 'export A=1\n' > "$h/dotfiles/zshrc"; ln -s dotfiles/zshrc "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
uninst "$h" /bin/zsh >/dev/null
[[ -L "$h/.zshrc" && "$(cat "$h/dotfiles/zshrc")" == 'export A=1' ]] || fail "a linked profile was not restored through the link"
# a linked file that held only the block is emptied, not deleted: the link is the user's
h="$(new_home)"; mkdir -p "$h/dotfiles"; : > "$h/dotfiles/zshrc"; ln -s dotfiles/zshrc "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
uninst "$h" /bin/zsh >/dev/null
[[ -L "$h/.zshrc" && -f "$h/dotfiles/zshrc" && ! -s "$h/dotfiles/zshrc" ]] || fail "a linked profile must stay in place"
# no temporary files are left behind
[[ -z "$(find "$h" -name '.go-dist-profile.*')" ]] || fail "a temporary file was left behind"

# A link whose target the installer had to create: the link is the user's, so the (now empty) target stays.
h="$(new_home)"; mkdir -p "$h/dotfiles"; ln -s dotfiles/zshrc "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
[[ -f "$h/dotfiles/zshrc" ]] && grep -qxF "$created_note" "$h/dotfiles/zshrc" || fail "setup: the installer should have created the link's target"
uninst "$h" /bin/zsh >/dev/null
[[ -L "$h/.zshrc" && -f "$h/dotfiles/zshrc" ]] && ! grep -q 'go-dist' "$h/dotfiles/zshrc" || fail "the link and its target must stay, without the block"
# permissions of an edited profile are kept
h="$(new_home)"; printf 'export A=1\n' > "$h/.zshrc"; chmod 640 "$h/.zshrc"
inst "$h" /bin/zsh >/dev/null
uninst "$h" /bin/zsh >/dev/null
[[ "$(file_mode "$h/.zshrc")" == 640 && "$(cat "$h/.zshrc")" == 'export A=1' ]] || fail "uninstall changed the permissions or the content: $(file_mode "$h/.zshrc")"

# A profile with a damaged block is warned about and left unchanged; the executable still goes.
h="$(new_home)"; mkdir -p "$h/.local/bin"; printf '#!/bin/sh\n' > "$h/.local/bin/go-dist"; chmod +x "$h/.local/bin/go-dist"
printf 'export A=1\n# >>> go-dist >>>\nstale\n' > "$h/.zshrc"
cp "$h/.zshrc" "$work/damaged"
out="$(uninst "$h" /bin/zsh)" || fail "a damaged block must not fail the uninstall: $out"
cmp -s "$h/.zshrc" "$work/damaged" || fail "a damaged profile was changed"
grep -q "warning: $h/.zshrc has a go-dist block with no end marker" <<<"$out" || fail "damaged block warning: $out"
[[ ! -e "$h/.local/bin/go-dist" ]] || fail "the executable must be removed even when a profile is damaged"

# fish: the file the installer wrote goes; user additions stay; an unrelated file of that name is left alone.
h="$(new_home)"
inst "$h" /usr/bin/fish >/dev/null
[[ -f "$h/.config/fish/conf.d/go-dist.fish" ]] || fail "setup: the fish file is missing"
uninst "$h" /bin/bash >/dev/null
[[ ! -e "$h/.config/fish/conf.d/go-dist.fish" ]] || fail "the fish file the installer wrote was not removed"
h="$(new_home)"
inst "$h" /usr/bin/fish >/dev/null
printf 'set -gx MINE 1\n' >> "$h/.config/fish/conf.d/go-dist.fish"
uninst "$h" /bin/bash >/dev/null
[[ "$(cat "$h/.config/fish/conf.d/go-dist.fish")" == 'set -gx MINE 1' ]] || fail "a fish file with user additions must keep them"
h="$(new_home)"; mkdir -p "$h/.config/fish/conf.d"; printf 'set -gx YOURS 1\n' > "$h/.config/fish/conf.d/go-dist.fish"
uninst "$h" /bin/bash >/dev/null
[[ "$(cat "$h/.config/fish/conf.d/go-dist.fish")" == 'set -gx YOURS 1' ]] || fail "a go-dist.fish without the block must be left alone"

# Nothing to remove: files without the block, and missing files, are untouched.
h="$(new_home)"; printf 'export A=1\n' > "$h/.zshrc"; printf 'export B=1\n' > "$h/.bashrc"
cp "$h/.zshrc" "$work/z0"; cp "$h/.bashrc" "$work/b0"
out="$(uninst "$h" /bin/zsh)" || fail "uninstall with no block failed: $out"
cmp -s "$h/.zshrc" "$work/z0" && cmp -s "$h/.bashrc" "$work/b0" || fail "profiles without a block were changed"
! grep -qi "go-dist block" <<<"$out" || fail "nothing was removed, so nothing should be reported: $out"
[[ -z "$(find "$h" -mindepth 1 -maxdepth 1 ! -name .zshrc ! -name .bashrc ! -name .local)" ]] || fail "uninstall created files: $(ls -A "$h")"

# The shell in use during the uninstall does not matter: every place the installer could have written is checked.
h="$(new_home)"; inst "$h" /bin/zsh >/dev/null
uninst "$h" /bin/bash >/dev/null
[[ ! -e "$h/.zshrc" ]] || fail "the block in .zshrc was missed because SHELL was bash"
# ZDOTDIR and an explicit profile
h="$(new_home)"; mkdir -p "$h/zdot"; inst "$h" /bin/zsh ZDOTDIR="$h/zdot" >/dev/null
uninst "$h" /bin/zsh ZDOTDIR="$h/zdot" >/dev/null
[[ ! -e "$h/zdot/.zshrc" ]] || fail "a ZDOTDIR profile was not cleaned"
h="$(new_home)"; inst "$h" /bin/zsh GODIST_PROFILE="$h/custom-profile" >/dev/null
uninst "$h" /bin/zsh GODIST_PROFILE="$h/custom-profile" >/dev/null
[[ ! -e "$h/custom-profile" ]] || fail "an explicit profile was not cleaned"
# duplicate blocks all go
h="$(new_home)"; { printf 'a\n'; expect_block zsh /old/go-dist 0; printf 'b\n'; expect_block zsh /older/go-dist 0; printf 'c\n'; } > "$h/.zshrc"
uninst "$h" /bin/zsh >/dev/null
[[ "$(cat "$h/.zshrc")" == "a
b
c" ]] || fail "duplicate blocks were not all removed: $(cat "$h/.zshrc")"

# The opt-out leaves profiles alone.
h="$(new_home)"; inst "$h" /bin/zsh >/dev/null; cp "$h/.zshrc" "$work/z0"
uninst "$h" /bin/zsh GODIST_NO_MODIFY_PROFILE=1 >/dev/null
cmp -s "$h/.zshrc" "$work/z0" || fail "GODIST_NO_MODIFY_PROFILE=1 must leave profiles alone"

# A profile that cannot be written is a warning; the uninstall still succeeds and removes the executable.
if [[ "$(id -u)" != 0 ]]; then
  h="$(new_home)"; inst "$h" /bin/zsh >/dev/null; printf 'export B=1\n' >> "$h/.zshrc"; chmod 444 "$h/.zshrc"; cp "$h/.zshrc" "$work/z0"
  out="$(uninst "$h" /bin/zsh)" || fail "an unwritable profile must not fail the uninstall: $out"
  grep -q "warning: could not remove the go-dist block from $h/.zshrc" <<<"$out" || fail "unwritable profile warning: $out"
  cmp -s "$h/.zshrc" "$work/z0" && [[ ! -e "$h/.local/bin/go-dist" ]] || fail "an unwritable profile was changed, or the executable stayed"
  chmod 644 "$h/.zshrc"
fi

# A refused purge removes nothing, profiles included.
h="$(new_home)"; inst "$h" /bin/zsh >/dev/null; cp "$h/.zshrc" "$work/z0"
if out="$(uninst "$h" /bin/zsh GODIST_PURGE=1 GODIST_HOME=relative/home)"; then fail "a purge with a relative GODIST_HOME must fail"; fi
cmp -s "$h/.zshrc" "$work/z0" && [[ -x "$h/.local/bin/go-dist" ]] || fail "a refused purge touched the profile or the executable"

# An uninstall script cut short changes no profile.
usize="$(wc -c < "$repo/scripts/uninstall.sh" | tr -d ' ')"
for pct in 10 30 50 70 85 95 99; do
  h="$(new_home)"; inst "$h" /bin/zsh >/dev/null; cp "$h/.zshrc" "$work/z0"
  head -c "$((usize * pct / 100))" "$repo/scripts/uninstall.sh" |
    env -u GODIST_NO_MODIFY_PROFILE HOME="$h" SHELL=/bin/zsh GODIST_INSTALL_DIR="$h/.local/bin" bash >/dev/null 2>&1 || true
  cmp -s "$h/.zshrc" "$work/z0" || fail "an uninstall script cut at $pct% changed a profile"
done

# After an uninstall a new terminal starts without a trace of go-dist.
h="$(new_home)"; printf 'export A=1\n' > "$h/.zshrc"; printf 'export A=1\n' > "$h/.bashrc"
inst "$h" /bin/zsh >/dev/null; inst "$h" /bin/bash PATH="$work/uname-linux:$PATH" >/dev/null
uninst "$h" /bin/zsh >/dev/null
if command -v zsh >/dev/null 2>&1; then
  check_eq "zsh starts silently after the uninstall" "$(env -i HOME="$h" PATH=/usr/bin:/bin "$(command -v zsh)" -i -o noglobalrcs -c 'echo ok; echo "[$GODIST_INIT]"; type go-dist 2>&1 | head -1' 2>&1)" "ok
[]
go-dist not found"
fi
check_eq "bash starts silently after the uninstall" "$(env -i HOME="$h" PATH=/usr/bin:/bin bash --noprofile --norc -c ". '$h/.bashrc'; echo ok; echo \"[\${GODIST_INIT:-}]\"" 2>&1)" "ok
[]"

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
