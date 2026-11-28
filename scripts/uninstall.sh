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
