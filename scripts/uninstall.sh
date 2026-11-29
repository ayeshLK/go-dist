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

# Removes the installed go-dist executable. The go-dist home (the managed Go
# distributions and everything else go-dist keeps) is left in place unless
# GODIST_PURGE=1 is set.
#
# Safe to pipe (curl -fsSL <url>/uninstall.sh | bash): everything that does work
# is inside main, which is called on the last line, so a download cut short
# removes nothing. Above main there are only assignments and function
# definitions. The script never reads stdin, so there is no prompt: the explicit
# GODIST_PURGE=1 is the confirmation for the destructive option.
#
# Environment (all optional):
#   GODIST_INSTALL_DIR   directory holding go-dist (default: ~/.local/bin)
#   GODIST_HOME          the go-dist home to purge; an absolute path (default:
#                        ~/.go-dist). The go-dist CLI reads the same variable.
#   GODIST_PURGE         set to 1 to also remove the go-dist home, after listing
#                        what is removed. Only a directory that go-dist marked
#                        (it holds a .go-dist-home file) is ever removed, and
#                        everything inside it goes, including anything you added.
set -euo pipefail

install_dir="${GODIST_INSTALL_DIR:-}"
marker_name=".go-dist-home"
marker_line="go-dist home"

die() { echo "go-dist uninstall: $*" >&2; exit 1; }

# go_dist_home prints the go-dist home by the rules the CLI uses (except that the
# CLI also normalises "." and ".." components and repeated slashes, which this
# script does not; the marker requirement keeps that safe): GODIST_HOME
# when set and non-empty (it must be absolute; trailing slashes are ignored),
# otherwise $HOME/.go-dist. An unset, empty, or relative HOME, and a relative
# GODIST_HOME, are refused. Nothing is removed before this succeeds.
go_dist_home() {
  local dir="${GODIST_HOME:-}"
  if [[ -n "$dir" ]]; then
    [[ "$dir" == /* ]] || die "GODIST_HOME must be an absolute path, got '$dir'; refusing to purge"
  else
    [[ -n "${HOME:-}" ]] || die "HOME is not set and GODIST_HOME is not given; refusing to purge"
    [[ "$HOME" == /* ]] || die "HOME is not an absolute path; set GODIST_HOME to an absolute path; refusing to purge"
    dir="$HOME/.go-dist"
  fi
  while [[ "$dir" == */ && "$dir" != "/" ]]; do dir="${dir%/}"; done
  printf '%s' "$dir"
}

# has_marker succeeds only if $1 holds the marker as a regular file, not a link
# (tested before anything is read, so a FIFO or device cannot block), whose first
# line is exactly the marker line.
has_marker() {
  local marker="$1/$marker_name" first=""
  [[ -f "$marker" && ! -L "$marker" ]] || return 1
  IFS= read -r first < "$marker" || [[ -n "$first" ]] || return 1
  [[ "$first" == "$marker_line" ]]
}

main() {
  local binary home="" purge=0
  if [[ -z "$install_dir" ]]; then
    [[ -n "${HOME:-}" ]] || die "HOME is not set and GODIST_INSTALL_DIR is not given"
    install_dir="$HOME/.local/bin"
  fi
  binary="$install_dir/go-dist"
  [[ "${GODIST_PURGE:-}" != 1 ]] || purge=1

  # Decide and validate everything before removing anything.
  if [[ "$purge" == 1 ]]; then
    home="$(go_dist_home)"
    if [[ -L "$home" ]]; then
      die "$home is a symbolic link; refusing to purge. Remove it by hand if you want it gone."
    elif [[ -e "$home" && ! -d "$home" ]]; then
      die "$home is not a directory; refusing to purge. Remove it by hand if you want it gone."
    elif [[ -d "$home" ]] && ! has_marker "$home"; then
      die "$home is not a go-dist home (it has no valid $marker_name file); refusing to purge. If it is yours to delete, remove it by hand."
    fi
    echo "purging: will remove $binary (if present)"
    if [[ -d "$home" ]]; then
      echo "purging: will remove the go-dist home $home and everything in it"
    else
      echo "purging: the go-dist home $home does not exist, nothing to purge"
    fi
  fi

  if [[ -e "$binary" || -L "$binary" ]]; then
    rm -f "$binary"
    echo "removed $binary"
  else
    echo "go-dist is not installed at $binary"
  fi

  if [[ "$purge" == 1 ]]; then
    if [[ -d "$home" ]]; then
      rm -rf -- "$home"
      echo "removed $home"
    fi
    echo "remove $home/bin and $install_dir from your PATH if you added them"
  else
    echo "the go-dist home and the managed Go distributions were preserved"
  fi
}

main "$@"
