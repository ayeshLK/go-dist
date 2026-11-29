// Copyright 2026 Ayesh Almeida
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"fmt"
	"strconv"
	"strings"
)

// parseGoVersion parses a Go release version such as "go1.27.4", "1.21", or
// "go1" into major, minor, and patch numbers (missing components are zero) and
// the number of components present. Anything else, such as "1.27rc3", does not
// parse.
func parseGoVersion(v string) (triple [3]int, parts int, ok bool) {
	fields := strings.Split(strings.TrimPrefix(v, "go"), ".")
	if len(fields) < 1 || len(fields) > 3 {
		return triple, 0, false
	}
	for i, f := range fields {
		if f == "" || strings.Trim(f, "0123456789") != "" {
			return triple, 0, false
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			return triple, 0, false
		}
		triple[i] = n
	}
	return triple, len(fields), true
}

// compareVersions compares two parsed versions numerically, one component at a
// time, never as text (so 1.9.2 is lower than 1.27.4).
func compareVersions(a, b [3]int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// resolveLatest returns the newest stable release, without the "go" prefix,
// that has an installable archive for the platform. Prereleases and versions
// that do not parse are skipped, and the result does not depend on the order of
// the list. Entries that parse to the same version are tied in favor of the
// form with more components (1.21.0 over 1.21).
func resolveLatest(releases []release, goos, arch string) (string, error) {
	best, bestParts := "", 0
	var bestVersion [3]int
	for _, r := range releases {
		if !r.Stable || archiveFor(r, goos, arch) == nil {
			continue
		}
		version, parts, ok := parseGoVersion(r.Version)
		if !ok {
			continue
		}
		cmp := compareVersions(version, bestVersion)
		if best == "" || cmp > 0 || (cmp == 0 && parts > bestParts) {
			best, bestVersion, bestParts = strings.TrimPrefix(r.Version, "go"), version, parts
		}
	}
	if best == "" {
		return "", withStatus(statusNoRelease, fmt.Errorf("no stable Go release is available for %s/%s", goos, arch))
	}
	return best, nil
}
