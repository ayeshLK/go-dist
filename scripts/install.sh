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

# Installs or upgrades go-dist from a signed GitHub release.
#
# The executable is replaced only after the manifest signature, the signed
# version, the archive checksum, and the archive signature all verify.
# Managed Go distributions and configuration are never touched.
#
# Safe to pipe (curl -fsSL <url>/install.sh | bash): everything that does work
# is inside main, which is called on the last line, so a download cut short
# runs nothing. Above main there are only assignments and function definitions.
# The script never reads stdin and does not depend on its own path.
#
# Environment (all optional):
#   GODIST_VERSION       release tag expected in a GODIST_RELEASE_DIR (release checks and tests);
#                        not a supported way to choose a release (default: the latest stable release)
#   GODIST_INSTALL_DIR   install directory (default: ~/.local/bin)
#   GODIST_RELEASE_DIR   use a local, already-downloaded release directory
#   GODIST_REPO          GitHub repository (default: ayeshLK/go-dist)
#   GODIST_COSIGN_BIN    cosign executable (default: cosign)
#   GODIST_PROFILE       shell profile file to set up (default: chosen from $SHELL)
#   GODIST_NO_MODIFY_PROFILE=1   do not touch any shell profile; print the line to add
#
# GODIST_RELEASE_METADATA_URL (tests only) is honored only together with
# GODIST_ALLOW_TEST_OVERRIDES=1; production runs resolve "latest" from the
# GitHub API over HTTPS.
set -euo pipefail

repo="${GODIST_REPO:-ayeshLK/go-dist}"
version="${GODIST_VERSION:-}"
install_dir="${GODIST_INSTALL_DIR:-${HOME}/.local/bin}"
cosign_bin="${GODIST_COSIGN_BIN:-cosign}"
release_dir="${GODIST_RELEASE_DIR:-}"
cosign_identity='^https://github\.com/ayeshLK/go-dist/\.github/workflows/release\.yml@refs/heads/master$'
cosign_issuer='https://token.actions.githubusercontent.com'
base_url="https://github.com/${repo}/releases"

# Shared with the EXIT trap, so they live outside main.
tmp_dir=""
staged=""

die() { echo "go-dist install: $*" >&2; exit 1; }

cleanup() {
  [[ -z "$tmp_dir" ]] || rm -rf "$tmp_dir"
  [[ -z "$staged" ]] || rm -f "$staged"
}

# previous_version prints the release the executable at $1 reports ("go-dist
# 0.1.0" gives "0.1.0"), or nothing if it cannot be run or reports anything else.
# No timeout is used (macOS ships none); stdin is /dev/null so a program that
# reads it cannot wait on the terminal or on this script.
previous_version() {
  local out
  out="$("$1" version </dev/null 2>/dev/null)" || return 0
  if [[ "$out" =~ ^go-dist\ ([^[:space:]]+)$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
  fi
}

# --- Shell profile setup ------------------------------------------------------
# The installer adds one marked block to the user's shell profile that loads
# `go-dist init`, so a new terminal (or an open one that sources the profile) runs
# the managed go. The block text must match what `go-dist` prints in its guidance
# (profileBlock in pathguidance.go); a test keeps the two in step. The block is
# guarded, so a removed executable prints nothing at shell start.
block_start='# >>> go-dist >>>'
block_end='# <<< go-dist <<<'
managed_line='# Managed by go-dist: the installer and uninstaller rewrite this block.'
created_line='# go-dist created this file; the uninstaller removes it if nothing else is in it.'

posix_quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
fish_quote() { printf "'%s'" "$(printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e "s/'/\\\\'/g")"; }

# block_text prints the block: <shell> <executable> <1 if it records that the file was created>
block_text() {
  local shell="$1" exe="$2" created="$3" q
  printf '%s\n%s\n' "$block_start" "$managed_line"
  if [[ "$created" == 1 ]]; then printf '%s\n' "$created_line"; fi
  if [[ "$shell" == fish ]]; then
    q="$(fish_quote "$exe")"
    printf 'if test -x %s\n    %s init fish | source\nend\n' "$q" "$q"
  else
    q="$(posix_quote "$exe")"
    # shellcheck disable=SC2016  # the $( is meant literally: it is shell code for the profile
    printf 'if [ -x %s ]; then eval "$(%s init %s)"; fi\n' "$q" "$q" "$shell"
  fi
  printf '%s\n' "$block_end"
}

# resolve_link follows symbolic links so the real file is edited and a dotfile
# manager's link is never replaced by a regular file.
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

# choose_profile sets prof_shell (zsh, bash, fish, sh, or empty) and profile (a file, or
# empty). The rule is that go-dist never creates a file that makes the shell stop
# reading another one: bash on macOS reads the first of ~/.bash_profile,
# ~/.bash_login, and ~/.profile for a login shell and ignores the rest, so the first
# that exists is used and ~/.bash_profile is created only when none does.
choose_profile() {
  local f xdg
  prof_shell="$(basename "${SHELL:-}")"
  case "$prof_shell" in zsh | bash | fish) ;; *) prof_shell="" ;; esac
  profile=""
  if [[ -n "${GODIST_PROFILE:-}" ]]; then
    profile="$GODIST_PROFILE"
    [[ -n "$prof_shell" ]] || prof_shell="sh"
    return 0
  fi
  [[ -n "${HOME:-}" ]] || return 0
  case "$prof_shell" in
    zsh) profile="${ZDOTDIR:-$HOME}/.zshrc" ;;
    bash)
      if [[ "$(uname -s)" == Darwin ]]; then
        for f in .bash_profile .bash_login .profile; do
          if [[ -e "$HOME/$f" ]]; then profile="$HOME/$f"; break; fi
        done
        profile="${profile:-$HOME/.bash_profile}"
      else
        profile="$HOME/.bashrc"
      fi ;;
    fish)
      xdg="${XDG_CONFIG_HOME:-}"
      case "$xdg" in /*) ;; *) xdg="$HOME/.config" ;; esac
      profile="$xdg/fish/conf.d/go-dist.fish" ;;
  esac
}

# apply_block adds or replaces the block in a profile and prints added, updated, or
# unchanged. It edits through symbolic links, keeps the file's permissions, changes
# nothing else in the file, and writes through a temporary file and a rename. On
# failure it prints "error:<reason>" and returns non-zero without changing the
# profile (it runs in a command substitution, so a variable could not carry the reason).
apply_block() {
  local profile="$1" shell="$2" exe="$3" target dir tmp blockfile existing=0 had_block=0 note=0 rc=0 input
  target="$(resolve_link "$profile")" || { echo "error:too many levels of symbolic links"; return 1; }
  dir="$(dirname "$target")"
  if [[ -e "$target" ]]; then
    existing=1
    [[ -f "$target" ]] || { echo "error:$target is not a regular file"; return 1; }
    [[ -r "$target" && -w "$target" ]] || { echo "error:$target cannot be read and written"; return 1; }
    if grep -qxF "$block_start" "$target"; then had_block=1; fi
    if grep -qxF "$created_line" "$target"; then note=1; fi
  else
    mkdir -p "$dir" 2>/dev/null || { echo "error:cannot create $dir"; return 1; }
  fi
  [[ -w "$dir" ]] || { echo "error:cannot write in $dir"; return 1; }
  blockfile="$(mktemp)" || { echo "error:cannot create a temporary file"; return 1; }
  tmp="$(mktemp "$dir/.go-dist-profile.XXXXXX")" || { rm -f "$blockfile"; echo "error:cannot create a temporary file in $dir"; return 1; }
  if [[ "$existing" == 1 ]]; then
    cp -p "$target" "$tmp" || { rm -f "$blockfile" "$tmp"; echo "error:cannot copy $target"; return 1; }
    input="$target"
  else
    chmod 0644 "$tmp"
    input=/dev/null
  fi
  block_text "$shell" "$exe" "$(( (existing == 0) || note ))" > "$blockfile"
  # Replace the first block in place, drop any later duplicates, or append it after
  # exactly one blank line (when the file is not empty). The uninstaller removes that
  # one blank line with the block, which is what makes install followed by uninstall
  # leave the file as it was. A start marker with no end marker is damage: exit 3 and
  # change nothing.
  awk -v startm="$block_start" -v endm="$block_end" -v blockfile="$blockfile" '
    BEGIN { while ((getline l < blockfile) > 0) block = block l "\n"; state = 0 }
    {
      if (state == 1) { if ($0 == endm) state = 0; next }
      if ($0 == startm) { if (!placed) { printf "%s", block; placed = 1 } state = 1; next }
      print; nonempty = 1
    }
    END {
      if (state == 1) exit 3
      if (!placed) { if (nonempty) printf "\n"; printf "%s", block }
    }' "$input" > "$tmp" || rc=$?
  if [[ "$rc" -eq 3 ]]; then
    rm -f "$blockfile" "$tmp"
    echo "error:$target has a go-dist block with no end marker; fix or remove it by hand"
    return 1
  elif [[ "$rc" -ne 0 ]]; then
    rm -f "$blockfile" "$tmp"
    echo "error:cannot rewrite $target"
    return 1
  fi
  rm -f "$blockfile"
  if [[ "$existing" == 1 ]] && cmp -s "$tmp" "$target"; then
    rm -f "$tmp"
    echo unchanged
    return 0
  fi
  mv -f "$tmp" "$target" || { rm -f "$tmp"; echo "error:cannot replace $target"; return 1; }
  if [[ "$had_block" == 1 ]]; then echo updated; else echo added; fi
}

# setup_profile sets up the shell profile, or says how to. It never fails the
# installation: every problem becomes a warning and the line to add by hand.
# It sets profile_done to 1 when the profile now holds the block.
profile_done=0
setup_profile() {
  local exe="$1" manual shell_for_line result
  choose_profile
  shell_for_line="${prof_shell:-sh}"
  # shellcheck disable=SC2016  # the $( is meant literally: it is shell code for the profile
  manual="$(printf 'eval "$(%s init %s)"' "$(posix_quote "$exe")" "$shell_for_line")"
  if [[ "${GODIST_NO_MODIFY_PROFILE:-}" == 1 ]]; then
    echo "not changing any shell profile (GODIST_NO_MODIFY_PROFILE=1); to use go-dist in new terminals, add this line to your shell's startup file:"
    echo "  $manual"
    return 0
  fi
  if [[ -z "$profile" ]]; then
    if [[ -z "$prof_shell" ]]; then
      echo "could not tell which shell you use (SHELL is '${SHELL:-}'), so no shell profile was changed; to use go-dist in new terminals, add this line to your shell's startup file:"
    else
      echo "could not find your home directory, so no shell profile was changed; to use go-dist in new terminals, add this line to your shell's startup file:"
    fi
    echo "  $manual"
    return 0
  fi
  if result="$(apply_block "$profile" "$shell_for_line" "$exe")"; then
    profile_done=1
    case "$result" in
      added) echo "added go-dist to $profile" ;;
      updated) echo "updated the go-dist block in $profile" ;;
      *) echo "go-dist is already set up in $profile" ;;
    esac
    echo "open a new terminal, or run: source $profile"
  else
    echo "warning: could not update $profile: ${result#error:}" >&2
    echo "to use go-dist in new terminals, add this line to your shell's startup file:"
    echo "  $manual"
  fi
  return 0
}

main() {
  local metadata_override="" curl_opts os arch metadata metadata_url tag asset f
  local manifest_version expected_sha previous note files abs_install_dir

  if [[ -n "${GODIST_RELEASE_METADATA_URL:-}" ]]; then
    [[ "${GODIST_ALLOW_TEST_OVERRIDES:-}" == 1 ]] ||
      die "GODIST_RELEASE_METADATA_URL is only honored with GODIST_ALLOW_TEST_OVERRIDES=1"
    metadata_override="$GODIST_RELEASE_METADATA_URL"
  fi
  # Network downloads use HTTPS only; the test override may use file://.
  curl_opts=(-fsSL --proto '=https' --tlsv1.2)
  [[ -z "$metadata_override" ]] || curl_opts=(-fsSL)

  # Platform checks come first, before anything is downloaded.
  case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
    darwin) os=darwin ;;
    linux) os=linux ;;
    *) die "unsupported operating system: $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "unsupported architecture: $(uname -m)" ;;
  esac
  command -v "$cosign_bin" >/dev/null 2>&1 || die "cosign is required to verify release signatures"

  if command -v sha256sum >/dev/null 2>&1; then
    file_sha256() { sha256sum "$1" | awk '{print $1}'; }
  else
    file_sha256() { shasum -a 256 "$1" | awk '{print $1}'; }
  fi

  # Resolve the release tag. Only stable vMAJOR.MINOR.PATCH releases are accepted.
  if [[ -z "$version" ]]; then
    if [[ -n "$release_dir" && -z "$metadata_override" ]]; then
      version="$(sed -n 's/^# version=//p' "$release_dir/SHA256SUMS" | head -1)"
      [[ -n "$version" ]] || die "local SHA256SUMS is missing # version metadata"
    else
      metadata_url="${metadata_override:-https://api.github.com/repos/${repo}/releases/latest}"
      metadata="$(curl "${curl_opts[@]}" -H 'Accept: application/vnd.github+json' "$metadata_url")" ||
        die "unable to resolve the latest release for $repo"
      grep -Eq '"draft"[[:space:]]*:[[:space:]]*false' <<<"$metadata" &&
        grep -Eq '"prerelease"[[:space:]]*:[[:space:]]*false' <<<"$metadata" ||
        die "latest release metadata is malformed or not a stable release"
      version="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' <<<"$metadata" | head -1)"
    fi
  fi
  [[ "$version" == v* ]] || version="v$version"
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "invalid or non-stable release version: $version"
  tag="$version"
  version="${tag#v}"
  echo "resolved go-dist release: $tag"

  asset="go-dist_${version}_${os}_${arch}.tar.gz"
  tmp_dir="$(mktemp -d)"
  trap cleanup EXIT

  files=("$asset" SHA256SUMS "$asset.sig" "$asset.pem" SHA256SUMS.sig SHA256SUMS.pem)
  for f in "${files[@]}"; do
    if [[ -n "$release_dir" ]]; then
      [[ -f "$release_dir/$f" ]] || die "missing local release artifact: $release_dir/$f"
      cp "$release_dir/$f" "$tmp_dir/$f"
    else
      curl -fsSL --proto '=https' --tlsv1.2 "${base_url}/download/${tag}/$f" -o "$tmp_dir/$f" || die "unable to download $f"
    fi
  done

  verify_blob() { # <file>
    "$cosign_bin" verify-blob \
      --signature "$tmp_dir/$1.sig" \
      --certificate "$tmp_dir/$1.pem" \
      --certificate-identity-regexp "$cosign_identity" \
      --certificate-oidc-issuer "$cosign_issuer" \
      "$tmp_dir/$1" >/dev/null 2>&1 || die "signature verification failed for $1"
  }

  # 1. The manifest is signed by the release workflow.
  verify_blob SHA256SUMS
  # 2. The signed manifest belongs to the requested release.
  manifest_version="$(sed -n 's/^# version=//p' "$tmp_dir/SHA256SUMS" | head -1)"
  [[ "${manifest_version#v}" == "$version" ]] ||
    die "signed manifest is for release '${manifest_version}', not $tag"
  # 3. The exact archive for this platform matches its manifest checksum.
  expected_sha="$(awk -v a="$asset" '$2 == a {print $1}' "$tmp_dir/SHA256SUMS")"
  [[ -n "$expected_sha" && "$(wc -l <<<"$expected_sha" | tr -d ' ')" -eq 1 ]] ||
    die "manifest has no unique entry for $asset"
  [[ "$(file_sha256 "$tmp_dir/$asset")" == "$expected_sha" ]] || die "checksum mismatch for $asset"
  # 4. The archive itself is signed by the release workflow.
  verify_blob "$asset"

  tar -xzf "$tmp_dir/$asset" -C "$tmp_dir" go-dist || die "archive does not contain go-dist"

  # What is being replaced, read before it is replaced. `go-dist version` prints
  # the release without the leading v, like $version here.
  note=""
  if [[ -e "$install_dir/go-dist" || -L "$install_dir/go-dist" ]]; then
    previous="$(previous_version "$install_dir/go-dist")"
    if [[ -z "$previous" ]]; then
      note=" (previous version could not be read)"
    elif [[ "$previous" == "$version" ]]; then
      note=" (already at this version)"
    else
      note=" (previously ${previous})"
    fi
  fi

  # Stage next to the destination and rename, so replacement is atomic.
  mkdir -p "$install_dir"
  staged="$install_dir/.go-dist.new.$$"
  cp "$tmp_dir/go-dist" "$staged"
  chmod 0755 "$staged"
  mv -f "$staged" "$install_dir/go-dist"
  staged=""

  echo "installed go-dist ${version} at ${install_dir}/go-dist${note}"
  echo "managed Go distributions and configuration were preserved"
  abs_install_dir="$(cd "$install_dir" && pwd)"
  setup_profile "$abs_install_dir/go-dist" || true
  case ":$PATH:" in
    *":$install_dir:"* | *":$abs_install_dir:"*) ;;
    *)
      if [[ "$profile_done" == 1 ]]; then
        echo "note: $abs_install_dir is not on your PATH; terminals that load your profile get a go-dist command from it, but scripts and non-interactive shells need the directory on PATH"
      else
        echo "add $install_dir to PATH to run go-dist"
      fi ;;
  esac
}

main "$@"
