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
if [[ "$(uname -s)" == "Darwin" ]]; then
  managed_bin="$HOME/Library/Application Support/go-dist/bin"
else
  export XDG_CONFIG_HOME="$work/config"
  managed_bin="$XDG_CONFIG_HOME/go-dist/bin"
fi
cd "$work"

# Installing a fresh version makes it the default, with no use step.
install_output="$("$bin" install "$DEFAULT_VERSION")"
echo "$install_output"
grep -qx "Using Go $DEFAULT_VERSION as the machine-wide default" <<<"$install_output"
grep -qx "\* go$DEFAULT_VERSION" <<<"$("$bin" list)"

# A second install replaces the default and names the previous one.
install_output="$("$bin" install "$PROJECT_VERSION")"
echo "$install_output"
grep -qx "Using Go $PROJECT_VERSION as the machine-wide default (was $DEFAULT_VERSION)" <<<"$install_output"
grep -qx "\* go$PROJECT_VERSION" <<<"$("$bin" list)"

# use switches between installed versions.
"$bin" use "$DEFAULT_VERSION"

# Re-installing warns on stderr, succeeds, and leaves the default unchanged.
reinstall_stdout="$("$bin" install "$PROJECT_VERSION" 2>"$work/reinstall.err")"
[[ -z "$reinstall_stdout" ]]
grep -q "already installed" "$work/reinstall.err"
grep -q "go-dist use $PROJECT_VERSION" "$work/reinstall.err"

list_output="$("$bin" list)"
echo "$list_output"
grep -qx "  go$PROJECT_VERSION" <<<"$list_output"
grep -qx "\* go$DEFAULT_VERSION" <<<"$list_output"

export PATH="$managed_bin:$PATH"
[[ "$(command -v go)" == "$managed_bin/go" ]]
[[ "$(command -v "go$PROJECT_VERSION")" == "$managed_bin/go$PROJECT_VERSION" ]]

# Scope GOTOOLCHAIN=path to the assertions so downloads cannot mask failures.
default_output="$(GOTOOLCHAIN=path go version)"
echo "$default_output"
[[ "$default_output" == *"go$DEFAULT_VERSION "* ]]

mkdir project
cat > project/go.mod <<MOD
module example.com/toolchain-check

go $DEFAULT_VERSION
toolchain go$PROJECT_VERSION
MOD

project_output="$(cd project && GOTOOLCHAIN=path go version)"
echo "$project_output"
[[ "$project_output" == *"go$PROJECT_VERSION "* ]]

# Negative check: without the managed versioned command, selection must fail.
rm "$managed_bin/go$PROJECT_VERSION"
# Restrict PATH to the managed directory so a caller's own go$PROJECT_VERSION cannot be selected.
if (cd project && PATH="$managed_bin" GOTOOLCHAIN=path "$managed_bin/go" version >/dev/null 2>&1); then
  echo "project selection succeeded without the managed go$PROJECT_VERSION command" >&2
  exit 1
fi

# Optional: install the newest stable release (not pinned, so only shapes are asserted).
if [[ "${SMOKE_LATEST:-}" == 1 ]]; then
  latest_output="$("$bin" install latest)"
  echo "$latest_output"
  resolved="$(sed -n 's/^Resolved latest to Go //p' <<<"$latest_output")"
  [[ "$resolved" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]   # a stable version, never an rc or beta
  if [[ "$resolved" == "$DEFAULT_VERSION" || "$resolved" == "$PROJECT_VERSION" ]]; then
    echo "latest resolved to an already-installed fixture version ($resolved); skipping install assertions"
  else
    grep -qF "Installed Go $resolved in " <<<"$latest_output"
    grep -qxF "* go$resolved" <<<"$("$bin" list)"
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

echo "Smoke test passed"
