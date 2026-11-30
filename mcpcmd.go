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
	"bufio"
	"context"
	"flag"
	"io"
	"sort"
	"strings"
)

const mcpUsage = "usage: go-dist mcp [--enable go,use,uninstall] [--execution-root DIR]"

// mcpOptInTools are the tools that run code or change shared state and so stay
// off unless --enable names them: the flag's word, and the tool it turns on.
var mcpOptInTools = map[string]string{"go": "go_dist_go", "use": "go_dist_use", "uninstall": "go_dist_uninstall"}

// parseMCPEnable validates the value of --enable: a comma-separated list of
// words from mcpOptInTools. An unknown word is a usage error.
func parseMCPEnable(value string) (map[string]bool, error) {
	enabled := map[string]bool{}
	if value == "" {
		return enabled, nil
	}
	for _, word := range strings.Split(value, ",") {
		word = strings.TrimSpace(word)
		if _, ok := mcpOptInTools[word]; !ok {
			names := make([]string, 0, len(mcpOptInTools))
			for n := range mcpOptInTools {
				names = append(names, n)
			}
			sort.Strings(names)
			return nil, usageErrorf("--enable: unknown tool %q (the tools that can be enabled are: %s)", word, strings.Join(names, ", "))
		}
		enabled[mcpOptInTools[word]] = true
	}
	return enabled, nil
}

// selectMCPTools returns the tools to serve: those on by default plus the opt-in
// tools that were enabled.
func selectMCPTools(all []*mcpTool, enabled map[string]bool) []*mcpTool {
	var out []*mcpTool
	for _, t := range all {
		if t.defaultOn || enabled[t.name] {
			out = append(out, t)
		}
	}
	return out
}

// mcpCommand serves the MCP protocol on in and out until in ends or ctx is
// cancelled. Arguments are checked before anything is read. Diagnostics go to
// errOut; out carries only protocol messages.
func mcpCommand(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, pathEnv string) error {
	fset := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	enable := fset.String("enable", "", "")
	executionRoot := fset.String("execution-root", "", "")
	if err := fset.Parse(args); err != nil || fset.NArg() > 0 {
		return usageError(mcpUsage)
	}
	enabled, err := parseMCPEnable(*enable)
	if err != nil {
		return err
	}
	root := ""
	if enabled["go_dist_go"] {
		if root, err = resolveExecutionRoot(*executionRoot); err != nil {
			return err
		}
	} else if *executionRoot != "" {
		return usageError("--execution-root needs --enable go")
	}
	srv := newMCPServer(selectMCPTools(mcpAllTools(pathEnv, root), enabled), out, errOut)
	return srv.serve(ctx, bufio.NewReaderSize(in, 64<<10))
}
