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
	"strings"
)

// parseVersion validates a version argument and returns it in its cleaned form:
// whitespace and one leading "go" removed, and nothing else accepted but the
// shape of a Go release (see goVersionRE) with at least a major and a minor.
// Every command that takes a version goes through it, so a hidden or path-like
// name is rejected in one place before any network or file system access.
//
// From Go 1.21 on every release has a patch number or a prerelease, so a bare
// "1.26" can never be downloaded; it is rejected with a hint instead of being
// sent to the network. Earlier releases ("1.20") have no patch and are accepted.
func parseVersion(s string) (string, error) {
	v := strings.TrimPrefix(strings.TrimSpace(s), "go")
	// Match the cleaned text itself: parseGoVersionOrdered would strip a second "go".
	m := goVersionRE.FindStringSubmatch(v)
	if m == nil || !strings.Contains(v, ".") {
		return "", fmt.Errorf("invalid Go version %q", v)
	}
	gv, _ := parseGoVersionOrdered(v)
	if gv.major == 1 && gv.minor >= 21 && gv.patch < 0 && gv.kind == "" {
		return "", fmt.Errorf("invalid Go version %q: it is not a release, which from Go 1.21 needs a patch number (for example %s.0); run 'go-dist list' to see what is available", v, v)
	}
	return v, nil
}
