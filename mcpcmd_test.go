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
	"bytes"
	"context"
	"strings"
	"testing"
)

// failReader fails the test if the server reads its input.
type failReader struct{ t *testing.T }

func (r failReader) Read([]byte) (int, error) {
	r.t.Helper()
	r.t.Error("the server read its input before checking its arguments")
	return 0, nil
}

func TestMCPArgumentErrorsAreStatusTwoAndReadNothing(t *testing.T) {
	for _, args := range [][]string{
		{"--enable", "bogus"}, {"--enable", "use,bogus"}, {"--enable"}, {"--bogus"}, {"extra"}, {"--enable", "go_dist_use"},
	} {
		var out, errOut bytes.Buffer
		err := mcpCommand(context.Background(), args, failReader{t}, &out, &errOut, "/usr/bin")
		if err == nil || exitStatus(err) != statusUsage || out.Len() != 0 {
			t.Errorf("mcp %v: err = %v, stdout = %q", args, err, out.String())
		}
	}
	// through the dispatcher too
	var out, errOut bytes.Buffer
	if err := run([]string{"mcp", "--enable", "bogus"}, &out, &errOut, "/usr/bin"); exitStatus(err) != statusUsage || !strings.Contains(err.Error(), "unknown tool") {
		t.Errorf("run: err = %v", err)
	}
}

func TestParseMCPEnable(t *testing.T) {
	for value, want := range map[string][]string{
		"":                 {},
		"use":              {"go_dist_use"},
		"uninstall":        {"go_dist_uninstall"},
		"use,uninstall":    {"go_dist_use", "go_dist_uninstall"},
		" use , uninstall": {"go_dist_use", "go_dist_uninstall"},
	} {
		got, err := parseMCPEnable(value)
		if err != nil || len(got) != len(want) {
			t.Errorf("%q: %v, %v", value, got, err)
			continue
		}
		for _, name := range want {
			if !got[name] {
				t.Errorf("%q does not enable %s", value, name)
			}
		}
	}
}

func TestSelectMCPToolsKeepsOptInToolsOffUnlessEnabled(t *testing.T) {
	all := []*mcpTool{
		{name: "go_dist_status", defaultOn: true},
		{name: "go_dist_use"},
		{name: "go_dist_uninstall"},
	}
	if got := mcpToolNames(selectMCPTools(all, map[string]bool{})); got != "go_dist_status" {
		t.Errorf("default tools = %s", got)
	}
	if got := mcpToolNames(selectMCPTools(all, map[string]bool{"go_dist_use": true})); got != "go_dist_status,go_dist_use" {
		t.Errorf("with use = %s", got)
	}
	if got := mcpToolNames(selectMCPTools(all, map[string]bool{"go_dist_use": true, "go_dist_uninstall": true})); got != "go_dist_status,go_dist_use,go_dist_uninstall" {
		t.Errorf("with both = %s", got)
	}
}

func TestMCPCommandServesAndEndsAtEndOfInput(t *testing.T) {
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")
	var out, errOut bytes.Buffer
	if err := mcpCommand(context.Background(), nil, in, &out, &errOut, "/usr/bin"); err != nil {
		t.Fatalf("err = %v, want nil at end of input", err)
	}
	if got := strings.TrimSpace(out.String()); got != `{"id":1,"jsonrpc":"2.0","result":{}}` {
		t.Errorf("stdout = %q: only the protocol reply belongs there", got)
	}
}

func TestMCPCommandWithAnEnabledToolFlagStarts(t *testing.T) {
	in := strings.NewReader("")
	var out, errOut bytes.Buffer
	if err := mcpCommand(context.Background(), []string{"--enable", "use,uninstall"}, in, &out, &errOut, "/usr/bin"); err != nil || out.Len() != 0 {
		t.Errorf("err = %v, stdout = %q", err, out.String())
	}
}
