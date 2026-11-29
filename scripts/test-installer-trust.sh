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
mkdir -p "$dir" "$work/config/go-dist/versions/1.25.0"
cp "$work/ok/go-dist" "$dir/go-dist"
GODIST_INSTALL_DIR="$dir" bash "$repo/scripts/uninstall.sh" >/dev/null
[[ ! -e "$dir/go-dist" ]] || fail "uninstall left the executable"
[[ -d "$work/config/go-dist/versions/1.25.0" ]] || fail "uninstall removed managed distributions"
GODIST_INSTALL_DIR="$dir" bash "$repo/scripts/uninstall.sh" >/dev/null || fail "uninstall should be idempotent"

# --- uninstall: not installed, piping, and the opt-in purge
uninstall_sh="$repo/scripts/uninstall.sh"
home="$work/uhome"
case "$(uname -s)" in
  Darwin) cfg_base="$home/Library/Application Support"; xdg_env=() ;;
  *) cfg_base="$home/xdg"; xdg_env=(XDG_CONFIG_HOME="$cfg_base") ;;
esac
cfg="$cfg_base/go-dist"

make_state() { # <name>: an install dir with an executable, and a populated config dir
  rm -rf "$home"
  mkdir -p "$work/$1" "$cfg/versions/1.25.0" "$cfg/bin" "$home/go/bin" "$cfg_base/other-app" "$home/.config/other"
  printf '#!/bin/sh\necho go-dist\n' > "$work/$1/go-dist"; chmod +x "$work/$1/go-dist"
  echo keep > "$home/go/bin/go"; echo keep > "$cfg_base/other-app/data"; echo keep > "$home/.config/other/data"
  echo "$work/$1"
}
purge_run() { # <install-dir> <env...>: run uninstall.sh with GODIST_PURGE=1 and the test home
  local d="$1"; shift
  env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 "$@" bash "$uninstall_sh" 2>&1
}
assert_state_intact() { # <install-dir> <what>
  [[ -x "$1/go-dist" ]] || fail "$2: the executable was removed"
  [[ -d "$cfg/versions/1.25.0" && -d "$cfg/bin" ]] || fail "$2: the config directory was touched"
}
assert_siblings_intact() {
  [[ -f "$home/go/bin/go" && -f "$cfg_base/other-app/data" && -f "$home/.config/other/data" ]] || fail "$1: something outside the go-dist directory was touched"
}

# Not installed: says so and succeeds.
out="$(env HOME="$home" GODIST_INSTALL_DIR="$work/not-installed" bash "$uninstall_sh" 2>&1)" || fail "uninstall with nothing installed should succeed"
grep -q "go-dist is not installed at $work/not-installed/go-dist" <<<"$out" || fail "not-installed message: $out"

# Without the purge variable nothing but the executable goes, whatever else is set.
for value in unset 0 "" yes true 2; do
  d="$(make_state "plain-$value")"
  if [[ "$value" == unset ]]; then
    out="$(env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" bash "$uninstall_sh" 2>&1)"
  else
    out="$(env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" GODIST_PURGE="$value" bash "$uninstall_sh" 2>&1)"
  fi
  [[ ! -e "$d/go-dist" ]] || fail "plain uninstall (purge=$value) left the executable"
  [[ -d "$cfg/versions/1.25.0" ]] || fail "plain uninstall (purge=$value) removed the config directory"
  grep -q "were preserved" <<<"$out" || fail "plain uninstall (purge=$value) message: $out"
  assert_siblings_intact "plain uninstall (purge=$value)"
done

# Purge: lists, removes the executable and the config directory, reminds about PATH, leaves the rest.
d="$(make_state purge)"
out="$(purge_run "$d")" || fail "purge failed: $out"
[[ ! -e "$d/go-dist" ]] || fail "purge left the executable"
[[ ! -e "$cfg" ]] || fail "purge left the config directory"
assert_siblings_intact "purge"
grep -q "purging: will remove $d/go-dist" <<<"$out" || fail "purge did not list the executable: $out"
grep -q "purging: will remove $cfg " <<<"$out" || fail "purge did not list the config directory: $out"
grep -q "from your PATH" <<<"$out" || fail "purge did not remind about PATH: $out"
# The listing comes before anything is removed.
[[ "$(grep -n 'purging: will remove' <<<"$out" | head -1 | cut -d: -f1)" -lt "$(grep -n '^removed ' <<<"$out" | head -1 | cut -d: -f1)" ]] || fail "purge must list before removing"

# Nothing to purge: still removes the executable and succeeds, and a second purge is fine.
d="$(make_state purge-nothing)"; rm -rf "$cfg"
out="$(purge_run "$d")" || fail "purge with no config directory should succeed: $out"
[[ ! -e "$d/go-dist" ]] || fail "purge with no config directory left the executable"
grep -q "nothing to purge" <<<"$out" || fail "nothing-to-purge message: $out"
purge_run "$d" >/dev/null || fail "a second purge should succeed"

# Refusals remove nothing at all, the executable included.
d="$(make_state refuse-home-unset)"
if out="$(env -u HOME -u XDG_CONFIG_HOME GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with HOME unset should fail"; fi
assert_state_intact "$d" "HOME unset"; grep -q "HOME is not set" <<<"$out" || fail "HOME-unset message: $out"

d="$(make_state refuse-home-empty)"
if out="$(env -u XDG_CONFIG_HOME HOME= GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with an empty HOME should fail"; fi
assert_state_intact "$d" "HOME empty"; grep -q "HOME is not set" <<<"$out" || fail "empty-HOME message: $out"

# A relative base must not turn the purge into a delete relative to the working directory.
d="$(make_state refuse-relative-home)"
mkdir -p "$work/cwd/relhome/Library/Application Support/go-dist/versions" "$work/cwd/relhome/.config/go-dist/versions"
if out="$(cd "$work/cwd" && env -u XDG_CONFIG_HOME HOME=relhome GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with a relative HOME should fail"; fi
assert_state_intact "$d" "relative HOME"; grep -q "not an absolute path" <<<"$out" || fail "relative-HOME message: $out"
[[ -d "$work/cwd/relhome/Library/Application Support/go-dist/versions" && -d "$work/cwd/relhome/.config/go-dist/versions" ]] || fail "a relative HOME made the purge delete under the working directory"
if [[ "$(uname -s)" == Linux ]]; then
  d="$(make_state refuse-relative-xdg)"
  mkdir -p "$work/cwd/cfg/go-dist/versions"
  if out="$(cd "$work/cwd" && env HOME="$home" XDG_CONFIG_HOME=cfg GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "purge with a relative XDG_CONFIG_HOME should fail"; fi
  assert_state_intact "$d" "relative XDG_CONFIG_HOME"
  [[ -d "$work/cwd/cfg/go-dist/versions" ]] || fail "a relative XDG_CONFIG_HOME made the purge delete under the working directory"
  grep -q "XDG_CONFIG_HOME is not an absolute path" <<<"$out" || fail "relative-XDG message: $out"
  # An empty XDG_CONFIG_HOME falls back to $HOME/.config, as the CLI does.
  d="$(make_state xdg-empty)"; mkdir -p "$home/.config/go-dist/versions"
  env HOME="$home" XDG_CONFIG_HOME= GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash "$uninstall_sh" >/dev/null || fail "purge with an empty XDG_CONFIG_HOME should use \$HOME/.config"
  [[ ! -e "$home/.config/go-dist" && -d "$cfg/versions/1.25.0" ]] || fail "an empty XDG_CONFIG_HOME must purge \$HOME/.config/go-dist only"
fi

# The Linux rules, exercised on any host by stubbing uname.
mkdir -p "$work/linuxbin"
printf '#!/bin/sh\nif [ "$1" = "-s" ]; then echo Linux; else exec /usr/bin/uname "$@"; fi\n' > "$work/linuxbin/uname"
chmod +x "$work/linuxbin/uname"
linux_run() { # <install-dir> <env...>
  local d="$1"; shift
  env PATH="$work/linuxbin:$PATH" GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 "$@" bash "$uninstall_sh" 2>&1
}
lhome="$work/lhome"
reset_linux() { rm -rf "$lhome" "$work/lcwd"; mkdir -p "$lhome/xdg/go-dist/versions" "$lhome/.config/go-dist/versions" "$work/lcwd/cfg/go-dist/versions" "$work/lbin"; printf '#!/bin/sh\n' > "$work/lbin/go-dist"; chmod +x "$work/lbin/go-dist"; }
reset_linux
out="$(cd "$work/lcwd" && linux_run "$work/lbin" HOME="$lhome" XDG_CONFIG_HOME="$lhome/xdg")" || fail "Linux purge with an absolute XDG_CONFIG_HOME failed: $out"
[[ ! -e "$lhome/xdg/go-dist" && -d "$lhome/.config/go-dist" && ! -e "$work/lbin/go-dist" ]] || fail "Linux purge must remove XDG_CONFIG_HOME/go-dist and leave \$HOME/.config alone"
reset_linux
if out="$(cd "$work/lcwd" && linux_run "$work/lbin" HOME="$lhome" XDG_CONFIG_HOME=cfg)"; then fail "Linux purge with a relative XDG_CONFIG_HOME should fail"; fi
grep -q "XDG_CONFIG_HOME is not an absolute path" <<<"$out" || fail "relative-XDG message: $out"
[[ -x "$work/lbin/go-dist" && -d "$work/lcwd/cfg/go-dist/versions" && -d "$lhome/xdg/go-dist/versions" && -d "$lhome/.config/go-dist/versions" ]] || fail "a relative XDG_CONFIG_HOME must remove nothing, nothing under the working directory included"
reset_linux
out="$(cd "$work/lcwd" && linux_run "$work/lbin" HOME="$lhome" XDG_CONFIG_HOME=)" || fail "Linux purge with an empty XDG_CONFIG_HOME failed: $out"
[[ ! -e "$lhome/.config/go-dist" && -d "$lhome/xdg/go-dist/versions" ]] || fail "an empty XDG_CONFIG_HOME must fall back to \$HOME/.config"
reset_linux
if out="$(cd "$work/lcwd" && env -u HOME -u XDG_CONFIG_HOME PATH="$work/linuxbin:$PATH" GODIST_INSTALL_DIR="$work/lbin" GODIST_PURGE=1 bash "$uninstall_sh" 2>&1)"; then fail "Linux purge with HOME and XDG_CONFIG_HOME unset should fail"; fi
grep -q "HOME is not set" <<<"$out" || fail "Linux HOME-unset message: $out"
[[ -x "$work/lbin/go-dist" && -d "$lhome/.config/go-dist/versions" ]] || fail "Linux HOME-unset purge must remove nothing"
reset_linux
# HOME is not needed when XDG_CONFIG_HOME is absolute.
out="$(cd "$work/lcwd" && env -u HOME PATH="$work/linuxbin:$PATH" GODIST_INSTALL_DIR="$work/lbin" GODIST_PURGE=1 XDG_CONFIG_HOME="$lhome/xdg" bash "$uninstall_sh" 2>&1)" || fail "Linux purge needs no HOME when XDG_CONFIG_HOME is absolute: $out"
[[ ! -e "$lhome/xdg/go-dist" ]] || fail "absolute XDG_CONFIG_HOME without HOME was not purged"

# A symlinked go-dist directory is never followed or removed.
d="$(make_state refuse-symlink)"
mkdir -p "$work/elsewhere/versions"; echo keep > "$work/elsewhere/versions/x"
rm -rf "$cfg"; ln -s "$work/elsewhere" "$cfg"
if out="$(purge_run "$d")"; then fail "purge of a symlinked directory should fail"; fi
[[ -x "$d/go-dist" && -L "$cfg" && -f "$work/elsewhere/versions/x" ]] || fail "purge touched a symlinked directory or the executable"
grep -q "symbolic link" <<<"$out" || fail "symlink message: $out"

# A go-dist that is a file is refused too.
d="$(make_state refuse-file)"
rm -rf "$cfg"; echo data > "$cfg"
if out="$(purge_run "$d")"; then fail "purge of a file should fail"; fi
[[ -x "$d/go-dist" && -f "$cfg" ]] || fail "purge touched a file or the executable"
grep -q "not a directory" <<<"$out" || fail "not-a-directory message: $out"

# --- the uninstaller is safe to pipe, and a cut script removes nothing
d="$(make_state piped-uninstall)"
cat "$uninstall_sh" | env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" bash >/dev/null
[[ ! -e "$d/go-dist" && -d "$cfg/versions/1.25.0" ]] || fail "piped uninstall did not behave like a file run"
d="$(make_state piped-purge)"
cat "$uninstall_sh" | env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash >/dev/null
[[ ! -e "$d/go-dist" && ! -e "$cfg" ]] || fail "piped purge did not behave like a file run"
usize="$(wc -c < "$uninstall_sh" | tr -d ' ')"
for pct in 2 5 10 20 35 50 65 80 90 97 99; do
  d="$(make_state "ucut-$pct")"
  head -c "$((usize * pct / 100))" "$uninstall_sh" |
    env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash >/dev/null 2>&1 || true
  assert_state_intact "$d" "uninstall script cut at $pct%"
done
d="$(make_state ucut-before-final-line)"
sed '$d' "$uninstall_sh" |
  env HOME="$home" ${xdg_env[@]+"${xdg_env[@]}"} GODIST_INSTALL_DIR="$d" GODIST_PURGE=1 bash >/dev/null 2>&1 || true
assert_state_intact "$d" "uninstall script without its final line"
tail -1 "$uninstall_sh" | grep -qx 'main "$@"' || fail "the final line of uninstall.sh must be the call to main"

echo "Installer trust tests passed"
