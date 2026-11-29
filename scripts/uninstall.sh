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
#   GODIST_NO_MODIFY_PROFILE=1   leave shell profiles alone (by default the block the
#                        installer added to a shell profile is removed)
#   GODIST_PROFILE       an additional profile file to remove the block from
#   GODIST_PURGE         set to 1 to also remove the go-dist home, after listing
#                        what is removed. Only a directory that go-dist marked
#                        (it holds a .go-dist-home file) is ever removed, and
#                        everything inside it goes, including anything you added.
set -euo pipefail

install_dir="${GODIST_INSTALL_DIR:-}"
marker_name=".go-dist-home"
marker_line="go-dist home"
# The block the installer adds to a shell profile (see install.sh).
block_start='# >>> go-dist >>>'
block_end='# <<< go-dist <<<'
created_line='# go-dist created this file; the uninstaller removes it if nothing else is in it.'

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

# resolve_link follows symbolic links so the real file is edited, as the installer does.
resolve_link() {
  local p="$1" l n=0
  while [[ -L "$p" ]]; do
    n=$((n + 1))
    [[ "$n" -le 40 ]] || return 1
    l="$(readlink "$p")" || return 1
    case "$l" in /*) p="$l" ;; *) p="$(dirname "$p")/$l" ;; esac
  done
  printf '%s' "$p"
}

# profile_candidates prints every file the installer can have put the block in:
# whatever shell the user ran it from, so the shell in use now does not matter.
profile_candidates() {
  local h="${HOME:-}" xdg="${XDG_CONFIG_HOME:-}"
  if [[ -n "$h" ]]; then
    if [[ -n "${ZDOTDIR:-}" ]]; then printf '%s\n' "$ZDOTDIR/.zshrc"; fi
    printf '%s\n' "$h/.zshrc" "$h/.bash_profile" "$h/.bash_login" "$h/.profile" "$h/.bashrc"
    case "$xdg" in /*) printf '%s\n' "$xdg/fish/conf.d/go-dist.fish" ;; esac
    printf '%s\n' "$h/.config/fish/conf.d/go-dist.fish"
  fi
  if [[ -n "${GODIST_PROFILE:-}" ]]; then printf '%s\n' "$GODIST_PROFILE"; fi
}

# remove_block removes the block, and the one blank line the installer put before it,
# from a profile, and prints what it did: none, removed, deleted, damaged, or
# error:<reason>. It edits through symbolic links, keeps the file's permissions, and
# changes nothing else. A file that the installer created (the block says so) is
# deleted if only whitespace is left, because an empty ~/.bash_profile would go on
# shadowing ~/.profile; a file that existed before is never deleted. A start marker
# with no end marker is damage: the file is left unchanged.
remove_block() {
  local profile="$1" target dir tmp created=0 rc=0
  if [[ ! -e "$profile" && ! -L "$profile" ]]; then echo none; return 0; fi
  target="$(resolve_link "$profile")" || { echo none; return 0; }
  if [[ ! -f "$target" || ! -r "$target" ]] || ! grep -qxF "$block_start" "$target"; then echo none; return 0; fi
  [[ -w "$target" ]] || { echo "error:$target cannot be written"; return 1; }
  dir="$(dirname "$target")"
  [[ -w "$dir" ]] || { echo "error:cannot write in $dir"; return 1; }
  if grep -qxF "$created_line" "$target"; then created=1; fi
  tmp="$(mktemp "$dir/.go-dist-profile.XXXXXX")" || { echo "error:cannot create a temporary file in $dir"; return 1; }
  cp -p "$target" "$tmp" || { rm -f "$tmp"; echo "error:cannot copy $target"; return 1; }
  awk -v startm="$block_start" -v endm="$block_end" '
    {
      if (state == 1) { if ($0 == endm) state = 0; next }
      if ($0 == startm) { held = 0; state = 1; next }
      if (held) { print ""; held = 0 }
      if ($0 == "") { held = 1; next }
      print
    }
    END { if (state == 1) exit 3; if (held) print "" }' "$target" > "$tmp" || rc=$?
  if [[ "$rc" -eq 3 ]]; then rm -f "$tmp"; echo damaged; return 0; fi
  if [[ "$rc" -ne 0 ]]; then rm -f "$tmp"; echo "error:cannot rewrite $target"; return 1; fi
  if [[ "$created" == 1 && ! -L "$profile" ]] && ! grep -q '[^[:space:]]' "$tmp"; then
    rm -f "$tmp" "$target" || { echo "error:cannot remove $target"; return 1; }
    echo deleted
    return 0
  fi
  mv -f "$tmp" "$target" || { rm -f "$tmp"; echo "error:cannot replace $target"; return 1; }
  echo removed
}

# remove_blocks removes the block from every candidate profile, once per real file,
# and never fails the uninstall: problems are warnings.
remove_blocks() {
  local candidate real seen="" result
  while IFS= read -r candidate; do
    real="$(resolve_link "$candidate" 2>/dev/null || true)"
    case "$seen" in *"|$real|"*) continue ;; esac
    seen="$seen|$real|"
    if result="$(remove_block "$candidate")"; then
      case "$result" in
        removed) echo "removed the go-dist block from $candidate" ;;
        deleted) echo "removed $candidate (it only held the go-dist block)" ;;
        damaged) echo "warning: $candidate has a go-dist block with no end marker, so it was left unchanged; remove the block by hand" >&2 ;;
      esac
    else
      echo "warning: could not remove the go-dist block from $candidate: ${result#error:}" >&2
    fi
  done < <(profile_candidates)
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

  # The shell setup the installer added goes too, so no terminal is left with a stale
  # block. This runs on every uninstall, not only a purge.
  if [[ "${GODIST_NO_MODIFY_PROFILE:-}" != 1 ]]; then remove_blocks; fi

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
