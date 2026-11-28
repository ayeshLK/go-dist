#!/usr/bin/env bash
# Removes the installed go-dist executable only. Managed Go distributions and
# configuration are left in place.
set -euo pipefail

install_dir="${GODIST_INSTALL_DIR:-${HOME}/.local/bin}"
binary="$install_dir/go-dist"
if [[ -e "$binary" || -L "$binary" ]]; then
  rm -f "$binary"
  echo "removed $binary"
else
  echo "go-dist is not installed at $binary"
fi
echo "managed Go distributions and configuration were preserved"
