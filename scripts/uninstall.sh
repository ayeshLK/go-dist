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

# Removes the installed go-dist executable. Managed Go distributions and
# configuration are left in place unless GODIST_PURGE=1 is set.
#
# Safe to pipe (curl -fsSL <url>/uninstall.sh | bash): everything that does work
# is inside main, which is called on the last line, so a download cut short
# removes nothing. Above main there are only assignments and function
# definitions. The script never reads stdin, so there is no prompt: the explicit
# GODIST_PURGE=1 is the confirmation for the destructive option.
#
# Environment (all optional):
#   GODIST_INSTALL_DIR   directory holding go-dist (default: ~/.local/bin)
#   GODIST_PURGE         set to 1 to also remove the managed Go distributions and
#                        configuration directory (what go-dist keeps under the
#                        user config directory), after listing what is removed
set -euo pipefail

install_dir="${GODIST_INSTALL_DIR:-}"

die() { echo "go-dist uninstall: $*" >&2; exit 1; }

# config_dir prints the directory the go-dist CLI keeps its state in, computed
# like Go's os.UserConfigDir: $XDG_CONFIG_HOME (or $HOME/.config) on Linux and
# $HOME/Library/Application Support on macOS. Anything the CLI would reject is
# refused: an unset or empty HOME, a set but relative XDG_CONFIG_HOME, and a
# result that is not an absolute path. Nothing is removed before this succeeds.
config_dir() {
  local base
  case "$(uname -s)" in
    Darwin)
      [[ -n "${HOME:-}" ]] || die "HOME is not set; refusing to purge"
      base="$HOME/Library/Application Support"
      ;;
    Linux)
      if [[ -n "${XDG_CONFIG_HOME:-}" ]]; then
        [[ "$XDG_CONFIG_HOME" == /* ]] || die "XDG_CONFIG_HOME is not an absolute path; refusing to purge"
        base="$XDG_CONFIG_HOME"
      else
        [[ -n "${HOME:-}" ]] || die "HOME is not set; refusing to purge"
        base="$HOME/.config"
      fi
      ;;
    *) die "unsupported operating system: $(uname -s)" ;;
  esac
  [[ "$base" == /* ]] || die "the configuration directory is not an absolute path; refusing to purge"
  printf '%s' "$base/go-dist"
}

main() {
  local binary cfg="" purge=0
  if [[ -z "$install_dir" ]]; then
    [[ -n "${HOME:-}" ]] || die "HOME is not set and GODIST_INSTALL_DIR is not given"
    install_dir="$HOME/.local/bin"
  fi
  binary="$install_dir/go-dist"
  [[ "${GODIST_PURGE:-}" != 1 ]] || purge=1

  # Decide and validate everything before removing anything.
  if [[ "$purge" == 1 ]]; then
    cfg="$(config_dir)"
    if [[ -L "$cfg" ]]; then
      die "$cfg is a symbolic link; refusing to purge"
    elif [[ -e "$cfg" && ! -d "$cfg" ]]; then
      die "$cfg is not a directory; refusing to purge"
    fi
    echo "purging: will remove $binary (if present)"
    if [[ -d "$cfg" ]]; then
      echo "purging: will remove $cfg (managed Go distributions and configuration)"
    else
      echo "purging: $cfg does not exist, nothing to purge"
    fi
  fi

  if [[ -e "$binary" || -L "$binary" ]]; then
    rm -f "$binary"
    echo "removed $binary"
  else
    echo "go-dist is not installed at $binary"
  fi

  if [[ "$purge" == 1 ]]; then
    if [[ -d "$cfg" ]]; then
      rm -rf -- "$cfg"
      echo "removed $cfg"
    fi
    echo "remove $cfg/bin and $install_dir from your PATH if you added them"
  else
    echo "managed Go distributions and configuration were preserved"
  fi
}

main "$@"
