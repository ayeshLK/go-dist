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

# Live smoke test: installs two official Go releases with go-dist in an
# isolated environment and verifies default and project toolchain selection.
# Requires network access to go.dev.
# Optional: EXPECT_ARCH=amd64|arm64, GODIST_BIN=/abs/path/to/prebuilt/go-dist.
set -euo pipefail

DEFAULT_VERSION=1.25.0
PROJECT_VERSION=1.26.2

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "unsupported architecture $(uname -m)" >&2; exit 1 ;;
esac
echo "Runner architecture: $arch"
if [[ -n "${EXPECT_ARCH:-}" && "$EXPECT_ARCH" != "$arch" ]]; then
  echo "expected architecture $EXPECT_ARCH but running on $arch" >&2
  exit 1
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Use the prebuilt binary when GODIST_BIN is set (release verification);
# otherwise build before touching PATH.
if [[ -n "${GODIST_BIN:-}" ]]; then
  bin="$GODIST_BIN"
  [[ "$bin" == /* ]] || { echo "GODIST_BIN must be an absolute path: $bin" >&2; exit 1; }
  [[ -x "$bin" && ! -d "$bin" ]] || { echo "GODIST_BIN is not an executable file: $bin" >&2; exit 1; }
  "$bin" version >/dev/null 2>&1 || { echo "GODIST_BIN does not run: $bin" >&2; exit 1; }
else
  bin="$work/go-dist"
  (cd "$repo" && go build -mod=readonly -o "$bin" .)
fi

# Isolated environment, outside the checkout.
export HOME="$work/home"
mkdir -p "$HOME"
export GOENV=off GOWORK=off
unset GODIST_HOME   # a caller's value must not leak into the isolated run
managed_bin="$HOME/.go-dist/bin"
cd "$work"

# Installing a fresh version makes it the default, with no use step.
install_output="$("$bin" install "$DEFAULT_VERSION")"
echo "$install_output"
grep -qx "Using Go $DEFAULT_VERSION as the machine-wide default" <<<"$install_output"
grep -qx "\* go$DEFAULT_VERSION" <<<"$("$bin" list --offline)"

# State lives in ~/.go-dist, marked as a go-dist home, and nowhere else.
[[ -f "$HOME/.go-dist/.go-dist-home" ]]
[[ "$(head -n 1 "$HOME/.go-dist/.go-dist-home")" == "go-dist home" ]]
[[ -d "$HOME/.go-dist/versions/$DEFAULT_VERSION" ]]
[[ "$(ls -A "$HOME" | grep -vc '^\.go-dist$')" -eq 0 ]]   # nothing else was created in HOME

export PATH="$managed_bin:$PATH"
[[ "$(command -v go)" == "$managed_bin/go" ]]

# Project mode: `go-dist install` with no version provisions the toolchain a
# project requires without changing the default. The project needs a newer
# toolchain than the default, so Go will switch to it.
mkdir project
cat > project/go.mod <<MOD
module example.com/toolchain-check

go $DEFAULT_VERSION
toolchain go$PROJECT_VERSION
MOD
project_install_output="$(cd project && "$bin" install)"
echo "$project_install_output"
grep -q "This project requires Go $PROJECT_VERSION (toolchain line go$PROJECT_VERSION in " <<<"$project_install_output"
grep -q "compared with Go $DEFAULT_VERSION (go-dist default)" <<<"$project_install_output"
grep -qx "Installed Go $PROJECT_VERSION in .*" <<<"$project_install_output"
list_output="$("$bin" list --offline)"
echo "$list_output"
grep -qx "\* go$DEFAULT_VERSION" <<<"$list_output"      # the default did not move
grep -qx "  go$PROJECT_VERSION" <<<"$list_output"
[[ "$(command -v "go$PROJECT_VERSION")" == "$managed_bin/go$PROJECT_VERSION" ]]

# Native Go, not go-dist, now selects it: the project version inside the
# project, the default outside. GOTOOLCHAIN=path stops a download from masking a miss.
default_output="$(GOTOOLCHAIN=path go version)"
echo "$default_output"
[[ "$default_output" == *"go$DEFAULT_VERSION "* ]]
project_output="$(cd project && GOTOOLCHAIN=path go version)"
echo "$project_output"
[[ "$project_output" == *"go$PROJECT_VERSION "* ]]

# Shell integration: a shell that has only evaluated `go-dist init` (managed bin
# not on PATH beforehand) finds go, and `go-dist use` changes what `go` is in the
# same shell with no new terminal. GOTOOLCHAIN=local keeps Go from switching.
clean_path=":$PATH:"
clean_path="${clean_path//:$managed_bin:/:}"; clean_path="${clean_path#:}"; clean_path="${clean_path%:}"
for shell_name in bash zsh; do
  command -v "$shell_name" >/dev/null || continue
  shell_output="$(PATH="$clean_path" GOTOOLCHAIN=local "$shell_name" -c '
    bin="$1"; first="$2"; second="$3"; managed="$4"
    if [ "$(command -v go 2>/dev/null)" = "$managed/go" ]; then echo "managed go was on PATH before init" >&2; exit 1; fi
    eval "$("$bin" init)"
    if [ "$(command -v go)" != "$managed/go" ]; then echo "init did not put the managed go first" >&2; exit 1; fi
    go version
    go-dist use "$second" >/dev/null
    go version
    go-dist use "$first" >/dev/null
    go version
  ' _ "$bin" "$DEFAULT_VERSION" "$PROJECT_VERSION" "$managed_bin")"
  echo "$shell_name: $shell_output"
  [[ "$(sed -n 1p <<<"$shell_output")" == *"go$DEFAULT_VERSION "* ]]
  [[ "$(sed -n 2p <<<"$shell_output")" == *"go$PROJECT_VERSION "* ]]
  [[ "$(sed -n 3p <<<"$shell_output")" == *"go$DEFAULT_VERSION "* ]]
done
list_output="$("$bin" list --offline)"
grep -qx "\* go$DEFAULT_VERSION" <<<"$list_output"      # back on the default

# Agent use: exec runs one command under a chosen version without changing the
# default, status reports the state as JSON, and go-dist's own failures exit 125.
exec_output="$(cd "$work" && "$bin" exec "$PROJECT_VERSION" -- go version)"
echo "$exec_output"
[[ "$exec_output" == *"go$PROJECT_VERSION "* ]]
grep -qx "\* go$DEFAULT_VERSION" <<<"$("$bin" list --offline)"   # the default did not move
# shellcheck disable=SC2016  # the inner shell, not this one, expands nothing here
nested_output="$(cd "$work" && "$bin" exec "$PROJECT_VERSION" -- sh -c 'go version')"
[[ "$nested_output" == *"go$PROJECT_VERSION "* ]]
status_json="$("$bin" status --for exec --json)"
echo "$status_json"
grep -q '"schema": 1' <<<"$status_json"
grep -q "\"default\": \"$DEFAULT_VERSION\"" <<<"$status_json"
grep -q '"ok": true' <<<"$status_json"
version_json="$("$bin" version --json)"
grep -q '"schema": 1' <<<"$version_json"
rc=0; "$bin" exec --no-install 1.99.0 -- go version >/dev/null 2>&1 || rc=$?
[[ "$rc" -eq 125 ]] || { echo "exec of a missing version with --no-install exited $rc, want 125" >&2; exit 1; }
rc=0; "$bin" exec "$PROJECT_VERSION" -- go bogus-subcommand >/dev/null 2>&1 || rc=$?
[[ "$rc" -eq 2 ]] || { echo "the command's own status was not passed through (got $rc, want 2)" >&2; exit 1; }
rc=0; "$bin" use 9.9.9 >/dev/null 2>&1 || rc=$?
[[ "$rc" -eq 3 ]] || { echo "use of an uninstalled version exited $rc, want 3" >&2; exit 1; }

# MCP server: a client of each protocol era drives the built binary over standard
# input and output. Everything on standard output must be a protocol message, the
# tools must include go_dist_go (opt-in, limited to the work directory), a go
# command must run under the chosen version without moving the default, and one
# the allowlist refuses must not run. The server's input stays open until the
# replies are in, because closing it stops calls that are still running.
mcp_in="$work/mcp.in"; mcp_out="$work/mcp.out"; mcp_err="$work/mcp.err"
mkfifo "$mcp_in"
"$bin" mcp --enable go --execution-root "$work" < "$mcp_in" > "$mcp_out" 2> "$mcp_err" &
mcp_pid=$!
exec 7> "$mcp_in"
mcp_send() { printf '%s\n' "$1" >&7; }
mcp_wait() { # <id>: wait up to 60 seconds for the reply with that id
  for _ in $(seq 1 600); do
    grep -q "\"id\":$1," "$mcp_out" && return 0
    sleep 0.1
  done
  echo "no MCP reply with id $1" >&2; cat "$mcp_out" "$mcp_err" >&2; return 1
}
stateless_meta='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}'
mcp_send '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}'
mcp_wait 1
mcp_send '{"jsonrpc":"2.0","method":"notifications/initialized"}'
mcp_send '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'
mcp_send '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"go_dist_status","arguments":{"for":"exec"}}}'
mcp_send "{\"jsonrpc\":\"2.0\",\"id\":4,\"method\":\"tools/call\",\"params\":{\"name\":\"go_dist_go\",\"arguments\":{\"version\":\"$PROJECT_VERSION\",\"args\":[\"version\"],\"dir\":\"$work\"}}}"
mcp_send "{\"jsonrpc\":\"2.0\",\"id\":7,\"method\":\"tools/call\",\"params\":{\"name\":\"go_dist_go\",\"arguments\":{\"version\":\"$PROJECT_VERSION\",\"args\":[\"run\",\".\"],\"dir\":\"$work\"}}}"
mcp_send "{\"jsonrpc\":\"2.0\",\"id\":5,\"method\":\"tools/list\",\"params\":{$stateless_meta}}"
mcp_send "{\"jsonrpc\":\"2.0\",\"id\":6,\"method\":\"server/discover\",\"params\":{$stateless_meta}}"
for id in 2 3 4 5 6 7; do mcp_wait "$id"; done
exec 7>&-
rc=0; wait "$mcp_pid" || rc=$?
[[ "$rc" -eq 0 ]] || { echo "the MCP server exited $rc at end of input, want 0" >&2; exit 1; }
if grep -qv '^{.*}$' "$mcp_out"; then echo "standard output holds more than protocol messages:" >&2; cat "$mcp_out" >&2; exit 1; fi
grep -q '"protocolVersion":"2025-11-25"' "$mcp_out"
grep -q '"name":"go_dist_go"' "$mcp_out"
grep -q "go version go$PROJECT_VERSION " "$mcp_out"
grep -q 'go run . is not allowed' "$mcp_out"   # refused by the allowlist, not run
grep -q '"resultType":"complete"' "$mcp_out"
grep -q '"supportedVersions"' "$mcp_out"
[[ ! -s "$mcp_err" ]] || { echo "the MCP server wrote to standard error:" >&2; cat "$mcp_err" >&2; exit 1; }
grep -qx "\* go$DEFAULT_VERSION" <<<"$("$bin" list --offline)"   # the default did not move

# One full list call: both sections, installed versions are not repeated under
# Available, and the newest stable release is marked exactly once.
full_list="$("$bin" list)"
echo "$full_list"
grep -qx "Installed" <<<"$full_list"
grep -qx "\* go$DEFAULT_VERSION" <<<"$full_list"
grep -qx "  go$PROJECT_VERSION" <<<"$full_list"
host_os="$(uname -s | tr '[:upper:]' '[:lower:]')"
grep -qx "Available (stable, not installed, for $host_os/$arch)" <<<"$full_list"
available_section="$(sed -n '/^Available (/,$p' <<<"$full_list")"
grep -qE '^  go1\.[0-9]+ +[0-9]' <<<"$available_section"        # grouped by minor version
! grep -qE "(^|[[:space:]])($DEFAULT_VERSION|$PROJECT_VERSION)([[:space:]]|$)" <<<"$available_section"
[[ "$(grep -c '(latest)' <<<"$full_list")" -eq 1 ]]
! grep -qE 'rc[0-9]|beta[0-9]' <<<"$available_section"           # no prereleases

# An unreachable go.dev degrades: Installed still prints, the failure goes to
# stderr with a pointer to --offline, and the command succeeds.
degraded_err="$work/degraded.err"
degraded_out="$(HTTPS_PROXY=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 NO_PROXY= no_proxy= "$bin" list 2>"$degraded_err")"
grep -qx "\* go$DEFAULT_VERSION" <<<"$degraded_out"
! grep -q 'Available' <<<"$degraded_out"
grep -q "could not fetch the available releases" "$degraded_err"
grep -q -- "--offline" "$degraded_err"

# Re-running is safe: nothing is downloaded and the default is unchanged.
again_output="$(cd project && "$bin" install)"
grep -qx "Go $PROJECT_VERSION is already installed" <<<"$again_output"
grep -qx "\* go$DEFAULT_VERSION" <<<"$("$bin" list --offline)"

# A project the default already satisfies installs nothing.
mkdir satisfied
printf 'module example.com/satisfied\n\ngo %s\n' "$DEFAULT_VERSION" > satisfied/go.mod
satisfied_output="$(cd satisfied && "$bin" install)"
grep -q "^Nothing to install: " <<<"$satisfied_output"

# The link layout: every link is relative to the directory holding it, bin/go
# goes through active and is written once, and bin/go<version> deliberately does
# not follow the default.
config_root="$(dirname "$managed_bin")"
inode() { stat -c %i "$1" 2>/dev/null || stat -f %i "$1"; }   # the link itself, not its target
[[ "$(readlink "$managed_bin/go")" == "../active/bin/go" ]]
[[ "$(readlink "$config_root/active")" == "versions/$DEFAULT_VERSION" ]]
[[ "$(readlink "$managed_bin/go$PROJECT_VERSION")" == "../versions/$PROJECT_VERSION/bin/go" ]]

# use switches between installed versions with one atomic swap of active:
# bin/go is the same link before and after, and go runs the new version through it.
go_link_before="$(inode "$managed_bin/go")"
"$bin" use "$PROJECT_VERSION"
grep -qx "\* go$PROJECT_VERSION" <<<"$("$bin" list --offline)"
[[ "$(inode "$managed_bin/go")" == "$go_link_before" ]]
[[ "$(readlink "$managed_bin/go")" == "../active/bin/go" ]]
[[ "$(readlink "$config_root/active")" == "versions/$PROJECT_VERSION" ]]
switched_go="$(GOTOOLCHAIN=path go version)"
echo "$switched_go"
[[ "$switched_go" == *"go$PROJECT_VERSION "* ]]
"$bin" use "$DEFAULT_VERSION"
[[ "$(inode "$managed_bin/go")" == "$go_link_before" ]]
back_go="$(GOTOOLCHAIN=path go version)"
[[ "$back_go" == *"go$DEFAULT_VERSION "* ]]

# Re-installing by name warns on stderr, succeeds, and leaves the default unchanged.
reinstall_stdout="$("$bin" install "$PROJECT_VERSION" 2>"$work/reinstall.err")"
[[ -z "$reinstall_stdout" ]]
grep -q "already installed" "$work/reinstall.err"
grep -q "go-dist use $PROJECT_VERSION" "$work/reinstall.err"
grep -qx "\* go$DEFAULT_VERSION" <<<"$("$bin" list --offline)"

# Negative check: without the managed versioned command, selection must fail.
rm "$managed_bin/go$PROJECT_VERSION"
# Restrict PATH to the managed directory so a caller's own go$PROJECT_VERSION cannot be selected.
if (cd project && PATH="$managed_bin" GOTOOLCHAIN=path "$managed_bin/go" version >/dev/null 2>&1); then
  echo "project selection succeeded without the managed go$PROJECT_VERSION command" >&2
  exit 1
fi

# Optional: install the newest stable release (not pinned, so only shapes are asserted).
latest_installed=""
if [[ "${SMOKE_LATEST:-}" == 1 ]]; then
  latest_output="$("$bin" install latest)"
  echo "$latest_output"
  resolved="$(sed -n 's/^Resolved latest to Go //p' <<<"$latest_output")"
  [[ "$resolved" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]   # a stable version, never an rc or beta
  if [[ "$resolved" == "$DEFAULT_VERSION" || "$resolved" == "$PROJECT_VERSION" ]]; then
    echo "latest resolved to an already-installed fixture version ($resolved); skipping install assertions"
  else
    latest_installed="$resolved"
    grep -qF "Installed Go $resolved in " <<<"$latest_output"
    grep -qxF "Using Go $resolved as the machine-wide default (was $DEFAULT_VERSION)" <<<"$latest_output"
    grep -qxF "* go$resolved" <<<"$("$bin" list --offline)"
    latest_go="$(GOTOOLCHAIN=path go version)"
    echo "$latest_go"
    [[ "$latest_go" == *"go$resolved "* ]]

    # Re-running warns and succeeds for the version the first run resolved, and
    # tolerates a newer release published in the meantime.
    again_stdout="$("$bin" install latest 2>"$work/latest.err")"
    again="$(sed -n 's/^Resolved latest to Go //p' <<<"$again_stdout")"
    if [[ "$again" == "$resolved" ]]; then
      grep -q "Go $resolved is already installed" "$work/latest.err"
      ! grep -q "Installed Go" <<<"$again_stdout"
    else
      echo "a newer release ($again) was published during the run; skipping the re-run assertion"
    fi
  fi
fi

# Optional: concurrency and interruption (two extra downloads, so CI runs it on
# one platform). Both steps leave the default as they found it.
if [[ "${SMOKE_CONCURRENT:-}" == 1 ]]; then
  prev_default="${latest_installed:-$DEFAULT_VERSION}"
  tmp_dir="$config_root/tmp"
  empty_tmp() { [[ -z "$(ls -A "$tmp_dir" 2>/dev/null)" ]]; }
  restore_default_and_remove() {   # $1: a version a step may have installed
    if grep -qF "go$1" <<<"$("$bin" list --offline)"; then
      "$bin" use "$prev_default" >/dev/null
      "$bin" uninstall "$1" >/dev/null
    fi
  }

  # Two installs of the same version at once: both succeed, exactly one reports
  # it as already installed, and the version is installed once and works.
  RACE_VERSION=1.24.0
  "$bin" install "$RACE_VERSION" >"$work/race1.out" 2>"$work/race1.err" &
  race1=$!
  "$bin" install "$RACE_VERSION" >"$work/race2.out" 2>"$work/race2.err" &
  race2=$!
  wait "$race1"
  wait "$race2"
  [[ "$(cat "$work"/race?.err | grep -c "Go $RACE_VERSION is already installed")" -eq 1 ]]
  [[ "$(cat "$work"/race?.out | grep -c "^Installed Go $RACE_VERSION in ")" -eq 1 ]]
  [[ "$(grep -cF "go$RACE_VERSION" <<<"$("$bin" list --offline)")" -eq 1 ]]
  [[ "$(GOTOOLCHAIN=path go version)" == *"go$RACE_VERSION "* ]]
  empty_tmp
  echo "Concurrent installs of Go $RACE_VERSION: one installed, one reported already installed"
  restore_default_and_remove "$RACE_VERSION"

  # SIGTERM in the middle of a download: nothing is left behind. If the download
  # finishes before the signal lands there is nothing to assert, so skip.
  INTERRUPT_VERSION=1.23.0
  "$bin" install "$INTERRUPT_VERSION" >"$work/int.out" 2>"$work/int.err" &
  int_pid=$!
  sleep 1
  kill -TERM "$int_pid" 2>/dev/null || true
  int_rc=0
  wait "$int_pid" || int_rc=$?
  if [[ "$int_rc" -eq 143 && ! "$(cat "$work/int.out")" =~ Installed ]]; then
    grep -q "go-dist: interrupted" "$work/int.err"
    empty_tmp
    ! grep -qF "go$INTERRUPT_VERSION" <<<"$("$bin" list --offline)"
    echo "Interrupted install of Go $INTERRUPT_VERSION left nothing behind"
  else
    echo "the install finished before the signal landed (exit $int_rc); skipping the interruption assertions"
  fi
  restore_default_and_remove "$INTERRUPT_VERSION"
  grep -qxF "* go$prev_default" <<<"$("$bin" list --offline)"
fi

# Uninstall. The newer fixture becomes the default so that removing it always
# exercises the fallback to the older one.
"$bin" use "$PROJECT_VERSION"
if [[ -n "$latest_installed" ]]; then
  # A non-default version is removed without touching the default.
  out="$("$bin" uninstall "$latest_installed")"
  echo "$out"
  [[ "$out" == "Removed Go $latest_installed" ]]
  ! grep -qF "go$latest_installed" <<<"$("$bin" list --offline)"
  [[ ! -e "$managed_bin/go$latest_installed" ]]
  grep -qx "\* go$PROJECT_VERSION" <<<"$("$bin" list --offline)"
fi

# Removing the default falls back to the remaining version, and `go` keeps working.
out="$("$bin" uninstall "$PROJECT_VERSION")"
echo "$out"
grep -qx "Removed Go $PROJECT_VERSION" <<<"$out"
grep -qx "Using Go $DEFAULT_VERSION as the machine-wide default (was $PROJECT_VERSION)" <<<"$out"
remaining="$("$bin" list --offline)"
grep -qx "\* go$DEFAULT_VERSION" <<<"$remaining"
! grep -qF "go$PROJECT_VERSION" <<<"$remaining"
[[ ! -e "$managed_bin/go$PROJECT_VERSION" ]]
fallback_go="$(GOTOOLCHAIN=path go version)"
echo "$fallback_go"
[[ "$fallback_go" == *"go$DEFAULT_VERSION "* ]]

# Uninstalling something that is not installed warns and succeeds.
absent_err="$work/absent.err"
absent_out="$("$bin" uninstall "$PROJECT_VERSION" 2>"$absent_err")"
[[ -z "$absent_out" ]]
grep -q "is not installed; nothing to remove" "$absent_err"

# Wrong arguments are a usage error.
if "$bin" uninstall >/dev/null 2>&1; then echo "uninstall with no version should fail" >&2; exit 1; fi
if "$bin" uninstall "$DEFAULT_VERSION" "$PROJECT_VERSION" >/dev/null 2>&1; then echo "uninstall with two versions should fail" >&2; exit 1; fi

# Removing the last version leaves no default: the machine is back to its state
# before go-dist installed any Go.
out="$("$bin" uninstall "$DEFAULT_VERSION")"
echo "$out"
grep -qx "Removed Go $DEFAULT_VERSION" <<<"$out"
grep -qx "No managed Go distributions remain; no default is set" <<<"$out"
grep -qx "  No managed Go distributions are installed." <<<"$("$bin" list --offline)"
for leftover in "$managed_bin/go" "$managed_bin/go$DEFAULT_VERSION" "$config_root/active" "$config_root/versions/$DEFAULT_VERSION"; do
  if [[ -e "$leftover" || -L "$leftover" ]]; then echo "still present after uninstall: $leftover" >&2; exit 1; fi
done

echo "Smoke test passed"
