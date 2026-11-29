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
	"encoding/json"
	"io"
)

// jsonSchema is the version of the JSON the commands print with --json. Fields
// are only ever added within a number; removing or changing one means a new
// number and an entry in the changelog.
const jsonSchema = 1

// writeJSON prints value as the single JSON object a --json command prints to
// standard output, and nothing else.
func writeJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

// versionJSON is the output of go-dist version --json.
type versionJSON struct {
	Schema  int    `json:"schema"`
	Version string `json:"version"`
}

// listJSON is the output of go-dist list --json. Available and Latest are null
// unless AvailableStatus is "ok", so a caller can tell a deliberate --offline
// ("offline") from a failure to reach the release list ("unreachable").
type listJSON struct {
	Schema          int      `json:"schema"`
	Default         *string  `json:"default"`
	Installed       []string `json:"installed"`
	AvailableStatus string   `json:"available_status"`
	Latest          *string  `json:"latest"`
	Available       []string `json:"available"`
}
