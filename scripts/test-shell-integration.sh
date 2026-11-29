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


# Runs the shell code printed by `go-dist init` in real shells and checks that the
# managed go wins, that evaluating it again changes nothing, that the go-dist
# function works, and that unusual PATH entries survive. Everything is isolated
# (a fresh HOME, stub Go versions, a minimal PATH) and needs no network.
#
# Shells: bash, dash (the "sh" code), zsh, and fish. A shell that is not installed
# is skipped, unless GODIST_REQUIRE_SHELLS=1, which requires bash, zsh, and fish
# (and dash on Linux) so coverage cannot silently drop in CI.
# The single-quoted strings below are scripts for the shell under test, so
# nothing in them is meant to expand here.
# shellcheck disable=SC2016
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
checks=0
check() { # <name> <got> <want>
  checks=$((checks + 1))
  [[ "$2" == "$3" ]] || { printf 'FAIL: %s\n--- got ---\n%s\n--- want ---\n%s\n' "$1" "$2" "$3" >&2; exit 1; }
}

(cd "$repo" && go build -mod=readonly -o "$work/bin/go-dist" .)
gd="$work/bin/go-dist"   # its directory is deliberately never on PATH

export HOME="$work/home"
mkdir -p "$HOME" "$work/other"
unset GODIST_HOME SHELL
home="$HOME/.go-dist"
bin="$home/bin"
other="$work/other"
printf '#!/bin/sh\necho other-go\n' > "$other/go"
chmod +x "$other/go"

make_stub() { # <go-dist home> <version> <label>: an installed version whose go prints its label
  mkdir -p "$1/versions/$2/bin"
  printf '#!/bin/sh\necho "go version go%s %s"\n' "$2" "$3" > "$1/versions/$2/bin/go"
  chmod +x "$1/versions/$2/bin/go"
}
"$gd" list --offline >/dev/null          # creates and marks the home
make_stub "$home" 1.25.0 stub/stub
make_stub "$home" 1.26.2 stub/stub
"$gd" use 1.25.0 >/dev/null
v125="go version go1.25.0 stub/stub"
v126="go version go1.26.2 stub/stub"

# The alternative home used for GODIST_HOME.
alt="$work/alt-home"
GODIST_HOME="$alt" "$gd" list --offline >/dev/null
make_stub "$alt" 9.9.9 alt/alt
GODIST_HOME="$alt" "$gd" use 9.9.9 >/dev/null

base_path="/usr/bin:/bin"

# Which shells are available, and which are required.
required=""
if [[ "${GODIST_REQUIRE_SHELLS:-}" == 1 ]]; then
  required="bash zsh fish"
  [[ "$(uname -s)" == Linux ]] && required="$required dash"
fi
shells=()
for s in bash dash zsh fish; do
  if command -v "$s" >/dev/null 2>&1; then
    shells+=("$s")
    # macOS ships bash 3.2 at /bin/bash, which is the oldest one the code must work in,
    # while a newer bash may come first on PATH: test both when they differ.
    if [[ "$s" == bash && -x /bin/bash && "$(command -v bash)" != /bin/bash ]]; then shells+=(/bin/bash); fi
  elif [[ " $required " == *" $s "* ]]; then
    fail "$s is required (GODIST_REQUIRE_SHELLS=1) but is not installed"
  else
    echo "skipping $s: not installed"
  fi
done
[[ "${#shells[@]}" -gt 0 ]] || fail "no shell available"

# A shell is named by its base name; an absolute path selects that exact binary.
shell_name() { basename "$1"; }
code_for() { case "$(shell_name "$1")" in dash) echo sh ;; *) shell_name "$1" ;; esac; }

EXTRA_ENV=()
# run_in <shell> <PATH> <script>: run the script in a fresh shell with no start-up
# files. @INIT@ expands to the line that evaluates the init code. EXTRA_ENV holds
# additional VAR=value pairs for the shell's environment.
run_in() {
  local shell="$1" path="$2" script="$3" exe code init
  exe="$shell"; [[ "$shell" == /* ]] || exe="$(command -v "$shell")"
  code="$(code_for "$shell")"
  if [[ "$(shell_name "$shell")" == fish ]]; then init='command $GDBIN init fish | source'; else init='eval "$("$GDBIN" init '"$code"')"'; fi
  script="${script//@INIT@/$init}"
  case "$(shell_name "$shell")" in
    bash) set -- --noprofile --norc -c "$script" ;;
    zsh) set -- -f -c "$script" ;;
    fish) set -- --no-config -c "$script" ;;
    *) set -- -c "$script" ;;
  esac
  env -i HOME="$HOME" PATH="$path" GDBIN="$gd" BIN="$bin" OTHER="$other" ${EXTRA_ENV[@]+"${EXTRA_ENV[@]}"} "$exe" "$@" 2>&1 || true   # the status of the last command (fish: 127 for a missing one) is not under test; the output is
}

posix_count='printf %s "$PATH" | tr : "\n" | grep -cx "$BIN" || true'

for shell in "${shells[@]}"; do
  name="$(shell_name "$shell")"
  echo "== $shell ($("$shell" --version 2>/dev/null | head -1 || true))"
  "$gd" use 1.25.0 >/dev/null
  fishy=0; [[ "$name" == fish ]] && fishy=1

  # The go-dist directory is not on PATH, and the managed go loses to another go until the code runs.
  if ((fishy)); then
    out="$(run_in "$shell" "$other:$base_path" 'echo before=(go); set -l gd (command -v go-dist); echo "gd=$gd"; @INIT@; echo after=(go); echo first=$PATH[1]; echo init=$GODIST_INIT; echo exported=(env | grep -c "^GODIST_INIT=1\$"); echo where=(command -v go)')"
  else
    out="$(run_in "$shell" "$other:$base_path" 'echo "before=$(go)"; echo "gd=$(command -v go-dist || true)"; @INIT@; echo "after=$(go)"; echo "first=${PATH%%:*}"; echo "init=$GODIST_INIT"; echo "exported=$(env | grep -c "^GODIST_INIT=1$" || true)"; echo "where=$(command -v go)"')"
  fi
  check "$shell: managed go wins" "$out" "before=other-go
gd=
after=$v125
first=$bin
init=1
exported=1
where=$bin/go"

  # Evaluating again, as `source ~/.zshrc` does, repeats only idempotent steps.
  if ((fishy)); then
    out="$(run_in "$shell" "$other:$base_path" '@INIT@; @INIT@; @INIT@; echo count=(string join \n $PATH | grep -cx $BIN); echo first=$PATH[1]; echo go=(go)')"
  else
    out="$(run_in "$shell" "$other:$base_path" '@INIT@; @INIT@; @INIT@; echo "count=$('"$posix_count"')"; echo "first=${PATH%%:*}"; echo "go=$(go)"')"
  fi
  check "$shell: evaluated three times" "$out" "count=1
first=$bin
go=$v125"

  # An entry that is already on PATH but behind another go is moved to the front, once.
  if ((fishy)); then
    out="$(run_in "$shell" "$other:$bin:$base_path" '@INIT@; echo count=(string join \n $PATH | grep -cx $BIN); echo first=$PATH[1]; echo go=(go); echo other=(string join \n $PATH | grep -cx $OTHER)')"
  else
    out="$(run_in "$shell" "$other:$bin:$base_path" '@INIT@; echo "count=$('"$posix_count"')"; echo "first=${PATH%%:*}"; echo "go=$(go)"; echo "other=$(printf %s "$PATH" | tr : "\n" | grep -cx "$OTHER")"')"
  fi
  check "$shell: an entry behind another go is moved" "$out" "count=1
first=$bin
go=$v125
other=1"

  # Unusual PATH entries (posix shells; fish keeps PATH as a list, where empty entries do not exist).
  if ((!fishy)); then
    while IFS='|' read -r start want; do
      out="$(run_in "$shell" "$start" '@INIT@; printf "%s\n" "$PATH"')"
      check "$shell: PATH [$start]" "$out" "${want//@BIN@/$bin}"
    done <<CASES
/a b::/c*d:$base_path:|@BIN@:/a b::/c*d:$base_path:
:$base_path|@BIN@::$base_path
$base_path:$bin:/zz:$bin|@BIN@:$base_path:/zz
$bin|@BIN@
$bin:$bin|@BIN@
$base_path:|@BIN@:$base_path:
/a:/b:/c|@BIN@:/a:/b:/c
CASES
    out="$(run_in "$shell" "" '@INIT@; printf "%s\n" "$PATH"')"
    # zsh on Linux replaces an empty PATH with its built-in default before any code runs.
    [[ "$name" == zsh ]] && out="${out%%:*}"
    check "$shell: empty PATH" "$out" "$bin"
  fi

  # Using a version takes effect in the same terminal, even if something prepended another go meanwhile.
  case "$name" in
    dash)
      out="$(run_in "$shell" "$other:$base_path" '@INIT@; if command -v go-dist >/dev/null 2>&1; then echo has-function; else echo no-function; fi; "$GDBIN" use 1.26.2 >/dev/null; echo "go=$(go)"')"
      check "dash: no function, PATH still first" "$out" "no-function
go=$v126" ;;
    fish)
      out="$(run_in "$shell" "$other:$base_path" '@INIT@; go-dist use 1.26.2 >/dev/null; echo a=(go); go-dist use 1.25.0 >/dev/null; echo b=(go); set -gx PATH $OTHER $PATH; go-dist use 1.26.2 >/dev/null; echo c=(go); type -t go-dist')"
      check "fish: use takes effect in the same terminal" "$out" "a=$v126
b=$v125
c=$v126
function" ;;
    *)
      out="$(run_in "$shell" "$other:$base_path" '@INIT@; go-dist use 1.26.2 >/dev/null; echo "a=$(go)"; go-dist use 1.25.0 >/dev/null; echo "b=$(go)"; PATH="$OTHER:$PATH"; go-dist use 1.26.2 >/dev/null; echo "c=$(go)"; type go-dist | head -1')"
      want_type="go-dist is a function"
      [[ "$name" == zsh ]] && want_type="go-dist is a shell function from zsh"
      check "$shell: use takes effect in the same terminal" "$out" "a=$v126
b=$v125
c=$v126
$want_type" ;;
  esac
  "$gd" use 1.25.0 >/dev/null

  # The function hands arguments and the exit status through to the real executable.
  if [[ "$name" != dash ]]; then
    want_version="$("$gd" version)"
    if ((fishy)); then
      out="$(run_in "$shell" "$base_path" '@INIT@; go-dist version; echo status=$status; go-dist bogus-command 2>/dev/null; echo status=$status; go-dist use 9.9.9 2>/dev/null; echo status=$status; go-dist version extra 2>/dev/null; echo status=$status')"
    else
      out="$(run_in "$shell" "$base_path" '@INIT@; go-dist version; echo status=$?; go-dist bogus-command 2>/dev/null; echo status=$?; go-dist use 9.9.9 2>/dev/null; echo status=$?; go-dist version extra 2>/dev/null; echo status=$?')"
    fi
    check "$shell: arguments and exit status pass through" "$out" "$want_version
status=0
status=1
status=1
status=1"
  fi

  # GODIST_HOME moves the managed bin directory.
  EXTRA_ENV=(GODIST_HOME="$alt")
  if ((fishy)); then
    out="$(run_in "$shell" "$other:$base_path" '@INIT@; echo first=$PATH[1]; echo go=(go)')"
  else
    out="$(run_in "$shell" "$other:$base_path" '@INIT@; echo "first=${PATH%%:*}"; echo "go=$(go)"')"
  fi
  EXTRA_ENV=()
  check "$shell: GODIST_HOME moves the managed bin" "$out" "first=$alt/bin
go=go version go9.9.9 alt/alt"

  # An unusable go-dist home makes init print nothing, so evaluating it changes nothing.
  EXTRA_ENV=(GODIST_HOME="relative/home")
  if ((fishy)); then
    out="$(run_in "$shell" "$other:$base_path" '@INIT@; echo path=$PATH[1]; echo go=(go); type -q go-dist; echo function=$status')"
  else
    out="$(run_in "$shell" "$other:$base_path" '@INIT@; echo "path=${PATH%%:*}"; echo "go=$(go)"; if command -v go-dist >/dev/null 2>&1; then echo function=0; else echo function=1; fi')"
  fi
  EXTRA_ENV=()
  check "$shell: a failing init reports the problem and changes nothing" "$out" "go-dist: GODIST_HOME must be an absolute path, got \"relative/home\"
path=$other
go=other-go
function=1"
done

echo "Shell integration tests passed ($checks checks; shells: ${shells[*]})"
