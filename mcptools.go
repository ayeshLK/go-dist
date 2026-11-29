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
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// objectSchema builds the JSON Schema of a tool's arguments: an object with the
// given properties and no others.
func objectSchema(required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// mcpAllTools returns every tool the server can offer. Which are served is
// decided by selectMCPTools: those on by default plus the ones --enable names.
// pathEnv is the PATH the server runs with.
func mcpAllTools(pathEnv string) []*mcpTool {
	return []*mcpTool{
		toolStatus(pathEnv),
		toolList(),
		toolInstall(),
	}
}

// requireDir returns dir, or the server's directory when empty, after checking
// that it is an absolute path to an existing directory.
func requireDir(dir string) (string, error) {
	if dir == "" {
		return os.Getwd()
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("dir must be an absolute path, got %q", dir)
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("dir %q is not an existing directory", dir)
	}
	return dir, nil
}

func toolStatus(pathEnv string) *mcpTool {
	return &mcpTool{
		name: "go_dist_status",
		description: "Report what go-dist manages and what a command would run: the installed Go versions and the default, which `go` the server's environment would run and whether it is the managed one, and what the Go module or workspace in `dir` requires, with a fix for each problem. " +
			"It changes nothing in go-dist's state and creates no go-dist home, but it does start `go env GOVERSION` from PATH to learn the Go that would start. " +
			"Set `for` to `exec` when you will use go_dist_go, which does not depend on PATH.",
		schema: objectSchema(nil, map[string]any{
			"for": map[string]any{"type": "string", "enum": []string{"exec"}, "description": "Do not count the shell's PATH as a problem, because go_dist_go sets its own."},
			"dir": map[string]any{"type": "string", "description": "Absolute directory of the project to examine. Default: the server's working directory."},
		}),
		readOnly: true, defaultOn: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			var a struct {
				For string `json:"for"`
				Dir string `json:"dir"`
			}
			if err := c.decodeArgs(&a); err != nil {
				return toolFailure("invalid arguments: %v", err)
			}
			if a.For != "" && a.For != "exec" {
				return toolFailure("invalid arguments: for must be \"exec\" or omitted, got %q", a.For)
			}
			dir, err := requireDir(a.Dir)
			if err != nil {
				return toolFailure("invalid arguments: %v", err)
			}
			s, err := readOnlyStore()
			if err != nil {
				return toolFailure("%v", err)
			}
			st, err := buildStatus(s, pathEnv, dir, projectEnv{gowork: os.Getenv("GOWORK"), gotoolchain: os.Getenv("GOTOOLCHAIN")}, a.For == "exec")
			if err != nil {
				return toolFailure("%v", err)
			}
			st.OK = st.ProjectOK && (st.ShellOK || a.For == "exec")
			return toolOutput{Data: st} // problems are a result, not an error
		},
	}
}

func toolList() *mcpTool {
	return &mcpTool{
		name: "go_dist_list",
		description: "List the Go versions go-dist has installed and the default, and unless `offline` is true the stable releases available to install (this reaches go.dev). " +
			"`available_status` says whether the release list was read (`ok`), skipped (`offline`), or could not be reached (`unreachable`, which may succeed on retry).",
		schema: objectSchema(nil, map[string]any{
			"offline": map[string]any{"type": "boolean", "description": "Report only what is installed and make no network request."},
		}),
		readOnly: true, openWorld: true, defaultOn: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			var a struct {
				Offline bool `json:"offline"`
			}
			if err := c.decodeArgs(&a); err != nil {
				return toolFailure("invalid arguments: %v", err)
			}
			s, err := readOnlyStore()
			if err != nil {
				return toolFailure("%v", err)
			}
			s.ctx = ctx
			warn := c.server.log
			if warn == nil {
				warn = io.Discard
			}
			installed, active, status, remote, err := listData(s, a.Offline, warn)
			if err != nil {
				return toolFailure("%v", err)
			}
			return toolOutput{Data: buildListJSON(installed, active, status, remote)}
		},
	}
}

func toolInstall() *mcpTool {
	return &mcpTool{
		name: "go_dist_install",
		description: "Install a Go version, verified against the official checksum, without changing the machine-wide default. " +
			"Nothing is downloaded if the version is already installed. This reaches go.dev and may take a while; progress is reported when the request has a progress token. " +
			"Use go_dist_go to run `go` under the version afterwards.",
		schema: objectSchema([]string{"version"}, map[string]any{
			"version": map[string]any{"type": "string", "description": "A full Go version such as 1.26.2 (a leading `go` is allowed)."},
		}),
		openWorld: true, idempotent: true, defaultOn: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			var a struct {
				Version string `json:"version"`
			}
			if err := c.decodeArgs(&a); err != nil {
				return toolFailure("invalid arguments: %v", err)
			}
			if a.Version == "" {
				return toolFailure("invalid arguments: version is required")
			}
			v, err := parseVersion(a.Version)
			if err != nil {
				return toolFailure("%v", err)
			}
			warn := c.server.log
			if warn == nil {
				warn = io.Discard
			}
			s, err := newStoreContext(ctx, warn)
			if err != nil {
				return toolFailure("%v", err)
			}
			before := s.installedDefault()
			if c.progress != nil {
				stage := 0.0
				s.progress = func(msg string) { stage++; c.progress(stage, msg) }
			}
			res, err := s.provision(v)
			if err != nil {
				return toolFailure("%v", err)
			}
			after := s.installedDefault()
			return toolOutput{Data: map[string]any{
				"version":         res.Version,
				"downloaded":      res.Fetched,
				"default":         nullable(after),
				"default_changed": before != after,
			}}
		},
	}
}

// nullable is s, or nil (JSON null) when s is empty.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
