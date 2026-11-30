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
	"os"
	"path/filepath"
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
		{"--execution-root"}, {"--execution-root", "/tmp"}, {"--enable", "go", "--execution-root", "relative/dir"},
		{"--enable", "go", "--execution-root", "/"}, {"--enable", "go", "--execution-root", "/no/such/dir/at/all"},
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
		"go":               {"go_dist_go"},
		"go,use":           {"go_dist_go", "go_dist_use"},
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
		{name: "go_dist_go"},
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

// The execution root is checked before anything is read, and a server that
// cannot limit go_dist_go does not start.
func TestMCPCommandExecutionRoot(t *testing.T) {
	home := realTempDir(t)
	t.Setenv("HOME", home)
	project := filepath.Join(home, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	inDir := func(dir string, args ...string) (error, string) {
		old, _ := os.Getwd()
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(old)
		var out, errOut bytes.Buffer
		err := mcpCommand(context.Background(), args, strings.NewReader(""), &out, &errOut, "/usr/bin")
		return err, out.String()
	}

	// A root that is given, or the working directory when it is omitted, starts the server.
	if err, out := inDir(realTempDir(t), "--enable", "go", "--execution-root", project); err != nil || out != "" {
		t.Errorf("a given root: err = %v, stdout = %q", err, out)
	}
	if err, out := inDir(project, "--enable", "go"); err != nil || out != "" {
		t.Errorf("the working directory as the root: err = %v, stdout = %q", err, out)
	}

	// A working directory that is the home or the file system root limits nothing.
	for name, dir := range map[string]string{"the home": home, "/": "/"} {
		err, out := inDir(dir, "--enable", "go")
		if err == nil || exitStatus(err) != statusUsage || !strings.Contains(err.Error(), "--execution-root") || out != "" {
			t.Errorf("a working directory that is %s: err = %v, stdout = %q", name, err, out)
		}
		// The same directory is fine when the tool is not enabled: there is no root to apply.
		if err, _ := inDir(dir); err != nil {
			t.Errorf("without --enable go, %s as the working directory failed: %v", name, err)
		}
		// And it is fine once a project root is named.
		if err, _ := inDir(dir, "--enable", "go", "--execution-root", project); err != nil {
			t.Errorf("%s as the working directory with a named root failed: %v", name, err)
		}
	}

	// A root without the tool it limits is a mistake worth saying so.
	err, _ := inDir(project, "--execution-root", project)
	if err == nil || exitStatus(err) != statusUsage || !strings.Contains(err.Error(), "--enable go") {
		t.Errorf("--execution-root without --enable go: err = %v", err)
	}
	err, _ = inDir(project, "--enable", "use", "--execution-root", project)
	if err == nil || exitStatus(err) != statusUsage {
		t.Errorf("--execution-root with only --enable use: err = %v", err)
	}
}
