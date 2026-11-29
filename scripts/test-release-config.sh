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


# Verifies the Release Please configuration keeps go-dist's versions below 1.0.0:
# the first release is 0.1.0 and, afterwards, features and breaking changes bump
# the minor number until 1.0.0 is declared on purpose.
#
# Without `initial-version`, Release Please starts an unreleased package at 1.0.0
# whatever the manifest says, and `bump-minor-pre-major` (which only applies once a
# 0.x release exists) cannot prevent it. The manifest is deliberately not checked:
# Release Please rewrites it in every release pull request, including the one that
# finally declares 1.0.0.
#
# Usage: test-release-config.sh [config-file]   (default: release-please-config.json)
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
config="${1:-$repo/release-please-config.json}"
[[ -f "$config" ]] || { echo "FAIL: no such configuration file: $config" >&2; exit 1; }

python3 - "$config" <<'PY'
import json
import sys

path = sys.argv[1]
try:
    with open(path) as f:
        config = json.load(f)
except ValueError as err:
    print(f"FAIL: {path} is not valid JSON: {err}", file=sys.stderr)
    sys.exit(1)

problems = []
packages = config.get("packages") if isinstance(config, dict) else None
package = packages.get(".") if isinstance(packages, dict) else None
if not isinstance(package, dict):
    problems.append('packages["."] is missing; the go-dist package must be configured there')
else:
    initial = package.get("initial-version")
    if initial != "0.1.0":
        problems.append(
            f'packages["."]["initial-version"] must be "0.1.0" (got {initial!r}); '
            "without it Release Please starts the first release at 1.0.0"
        )
    if package.get("bump-minor-pre-major") is not True:
        problems.append(
            f'packages["."]["bump-minor-pre-major"] must be true (got {package.get("bump-minor-pre-major")!r}); '
            "otherwise a breaking change below 1.0.0 would jump to 1.0.0"
        )

if problems:
    for problem in problems:
        print(f"FAIL: {problem}", file=sys.stderr)
    sys.exit(1)
PY

echo "Release configuration test passed"
