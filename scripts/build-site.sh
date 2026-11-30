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

# Builds the go-dist site into a directory (default _site): the hand-written
# home page and its assets, plus the changelog page generated from
# CHANGELOG.md. The build fails, and leaves no page behind, if the changelog
# cannot be read, and it refuses to replace a directory that does not look like
# build output. SITE_URL sets the absolute URL the site is served from.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:-$root/_site}"
site_url="${SITE_URL:-https://ayeshlk.github.io/go-dist/}"

# The build replaces $out, so refuse any directory that is not clearly a build
# directory: never the checkout or anything above it, "/" or the home directory,
# and nothing else unless it is empty, was written by this script before (it
# leaves a marker), or is named exactly _site.
marker=.go-dist-site
if [[ -e "$out" ]]; then
  [[ -d "$out" ]] || { echo "build-site.sh: $out exists and is not a directory" >&2; exit 1; }
  resolved="$(cd "$out" && pwd -P)"
  home="$(cd "${HOME:-/nonexistent}" 2>/dev/null && pwd -P || true)"
  checkout="$(cd "$root" && pwd -P)"
  if [[ "$resolved" == "/" || "$resolved" == "$home" || "$checkout" == "$resolved" || "$checkout" == "$resolved"/* ]]; then
    echo "build-site.sh: refusing to replace $resolved (the checkout, a parent of it, or the home directory)" >&2
    exit 1
  fi
  if [[ -n "$(ls -A "$resolved")" && ! -e "$resolved/$marker" && "$(basename "$resolved")" != "_site" ]]; then
    echo "build-site.sh: refusing to replace $resolved: it is not empty and does not look like site build output (an empty directory, one named exactly _site, or one this script wrote before)" >&2
    exit 1
  fi
fi

rm -rf "$out"
mkdir -p "$out"
cp "$root/site/index.html" "$out/index.html"
cp -R "$root/site/assets" "$out/assets"

(cd "$root" && go run ./site/gen \
  -in CHANGELOG.md \
  -tmpl site/changelog.tmpl.html \
  -out "$out/changelog/index.html" \
  -site "$site_url") || { rm -rf "$out"; exit 1; }

touch "$out/$marker"
echo "Built the site in $out"
