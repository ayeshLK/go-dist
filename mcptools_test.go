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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// toolsClient starts a server with the real tool table (the default-on tools plus
// any enabled) against the home statusStore prepared.
func toolsClient(t *testing.T, pathEnv string, enable ...string) *mcpClient {
	t.Helper()
	return toolsClientIn(t, pathEnv, realTempDir(t), enable...)
}

// toolsClientIn is toolsClient with go_dist_go's execution root given.
func toolsClientIn(t *testing.T, pathEnv, root string, enable ...string) *mcpClient {
	t.Helper()
	enabled := map[string]bool{}
	for _, e := range enable {
		enabled[e] = true
	}
	c := startMCP(t, selectMCPTools(mcpAllTools(pathEnv, root), enabled)...)
	c.initialize("2025-11-25")
	return c
}

// realTempDir is a temporary directory with its symbolic links resolved (macOS
// puts them under a link), as the execution root is.
func realTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// callTool calls a tool and returns the result object of the response.
func (c *mcpClient) callTool(name, args string) map[string]any {
	c.t.Helper()
	m := c.call("tools/call", "100", fmt.Sprintf(`{"name":%q,"arguments":%s}`, name, args))
	if m["error"] != nil {
		c.t.Fatalf("protocol error from tools/call %s: %v", name, m["error"])
	}
	return asMap(c.t, m["result"])
}

// toolData decodes a result's text block, which mirrors its structured content.
func toolData(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	blocks := res["content"].([]any)
	var data map[string]any
	if err := json.Unmarshal([]byte(asMap(t, blocks[0])["text"].(string)), &data); err != nil {
		t.Fatalf("the text block is not JSON: %v", err)
	}
	if sc, ok := res["structuredContent"]; ok {
		a, _ := json.Marshal(sc)
		b, _ := json.Marshal(data)
		if string(a) != string(b) {
			t.Fatalf("structured content and the text block differ:\n%s\n%s", a, b)
		}
	}
	return data
}

func TestStatusToolReportsProblemsAsAResultNotAnError(t *testing.T) {
	s := statusStore(t)
	other := otherGoDir(t)
	c := toolsClient(t, joinPath(other, s.bin))
	dir := writeModule(t, "go 1.27.0") // a version that is not installed
	res := c.callTool("go_dist_status", fmt.Sprintf(`{"dir":%q}`, dir))
	if res["isError"] != false {
		t.Fatalf("status with problems must not be an error result: %v", res)
	}
	data := toolData(t, res)
	if data["ok"] != false || data["shell_ok"] != false || data["project_ok"] != false || data["schema"] != float64(jsonSchema) {
		t.Errorf("status = %v", data)
	}
	if strings.Join(toStrings(data["installed"]), " ") != "1.26.2 1.25.0" || data["default"] != "1.26.2" {
		t.Errorf("status = %v", data)
	}
	// for exec the shell does not count, so with a satisfied project it is ok
	res = c.callTool("go_dist_status", fmt.Sprintf(`{"for":"exec","dir":%q}`, writeModule(t, "go 1.25.0")))
	data = toolData(t, res)
	if data["ok"] != true || data["shell_ok"] != false || data["project_ok"] != true {
		t.Errorf("status for exec = %v", data)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestStatusToolMatchesTheCLIsStatus(t *testing.T) {
	s := statusStore(t)
	pathEnv := joinPath(s.bin, "/usr/bin")
	c := toolsClient(t, pathEnv)
	dir := t.TempDir()
	data := toolData(t, c.callTool("go_dist_status", fmt.Sprintf(`{"dir":%q}`, dir)))
	want, err := buildStatus(s, pathEnv, dir, projectEnv{}, false)
	if err != nil {
		t.Fatal(err)
	}
	want.OK = want.ProjectOK && want.ShellOK
	a, _ := json.Marshal(data)
	b, _ := json.Marshal(want)
	var wantMap map[string]any
	json.Unmarshal(b, &wantMap)
	b, _ = json.Marshal(wantMap)
	if string(a) != string(b) {
		t.Errorf("the tool and the CLI disagree:\n%s\n%s", a, b)
	}
}

func TestListToolOfflineMakesNoRequest(t *testing.T) {
	s := statusStore(t)
	storeTestHook = func(st *store) {
		st.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			t.Errorf("a request was made to %s", r.URL)
			return nil, errors.New("no network in this test")
		})}
	}
	defer func() { storeTestHook = nil }()
	c := toolsClient(t, joinPath(s.bin, "/usr/bin"))
	data := toolData(t, c.callTool("go_dist_list", `{"offline":true}`))
	if data["available_status"] != "offline" || data["available"] != nil || data["latest"] != nil || data["default"] != "1.26.2" {
		t.Errorf("list = %v", data)
	}
}

func TestListToolWithReleasesAndWhenUnreachable(t *testing.T) {
	statusStore(t)
	src := fakeReleaseStore(t, "1.88.6", "1.88.7")
	useFeed(t, src)
	c := toolsClient(t, "/usr/bin")
	res := c.callTool("go_dist_list", `{}`)
	data := toolData(t, res)
	if res["isError"] != false || data["available_status"] != "ok" || data["latest"] != "1.88.7" {
		t.Errorf("list = %v", data)
	}
	// an unreachable release list is data, not a failure
	down := fakeReleaseStore(t, "1.88.7")
	down.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") })}
	useFeed(t, down)
	res = c.callTool("go_dist_list", `{}`)
	data = toolData(t, res)
	if res["isError"] != false || data["available_status"] != "unreachable" || data["available"] != nil {
		t.Errorf("unreachable list = %v", data)
	}
}

func TestReadOnlyToolsCreateAndSweepNothing(t *testing.T) {
	// no home at all
	home := filepath.Join(t.TempDir(), ".go-dist")
	t.Setenv("GODIST_HOME", home)
	t.Setenv("GOWORK", "")
	c := toolsClient(t, "/usr/bin")
	for _, call := range []struct{ name, args string }{{"go_dist_status", `{}`}, {"go_dist_list", `{"offline":true}`}} {
		res := c.callTool(call.name, call.args)
		if res["isError"] != false {
			t.Errorf("%s with no home: %v", call.name, res)
		}
		if data := toolData(t, res); data["installed"] == nil || len(data["installed"].([]any)) != 0 {
			t.Errorf("%s with no home reports %v", call.name, data["installed"])
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("a read-only tool created the go-dist home: %v", err)
	}
	// a home with a dead owner's old leftover: nothing is swept
	s := statusStore(t)
	if err := s.ensureTmp(); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(s.tmpPath(), fmt.Sprintf("extract-%d-1", deadPid(t)))
	mkScratch(t, leftover, 0)
	setTreeTimes(t, leftover, timeAgo(2))
	before := snapshotTree(t, s.root)
	c2 := toolsClient(t, joinPath(s.bin, "/usr/bin"))
	c2.callTool("go_dist_status", `{}`)
	c2.callTool("go_dist_list", `{"offline":true}`)
	if after := snapshotTree(t, s.root); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("a read-only tool changed the home:\nbefore %v\nafter  %v", before, after)
	}
}

func TestToolsRejectBadArgumentsAsErrorResults(t *testing.T) {
	s := statusStore(t)
	c := toolsClient(t, joinPath(s.bin, "/usr/bin"))
	for name, args := range map[string][]string{
		"go_dist_status": {`{"for":"shell"}`, `{"dir":"relative/path"}`, `{"dir":7}`, `{"dir":"/no/such/directory/anywhere"}`, `{"extra":1}`, `[1]`},
		"go_dist_list":   {`{"offline":"yes"}`, `{"extra":true}`},
	} {
		for _, a := range args {
			res := c.callTool(name, a)
			if res["isError"] != true {
				t.Errorf("%s %s: want an error result, got %v", name, a, res)
			}
			if data := toolData(t, res); data["error"] == nil || data["error"] == "" {
				t.Errorf("%s %s: the error result has no message: %v", name, a, data)
			}
		}
	}
}

func TestReadOnlyToolsAreListedWithHonestAnnotations(t *testing.T) {
	s := statusStore(t)
	c := toolsClient(t, joinPath(s.bin, "/usr/bin"))
	list := asMap(t, c.call("tools/list", "7", `{}`)["result"])
	byName := map[string]map[string]any{}
	for _, e := range list["tools"].([]any) {
		m := asMap(t, e)
		byName[m["name"].(string)] = m
	}
	status, list2 := asMap(t, byName["go_dist_status"]["annotations"]), asMap(t, byName["go_dist_list"]["annotations"])
	if status["readOnlyHint"] != true || status["openWorldHint"] != false || status["destructiveHint"] != false {
		t.Errorf("status annotations %v", status)
	}
	if list2["readOnlyHint"] != true || list2["openWorldHint"] != true || list2["destructiveHint"] != false {
		t.Errorf("list annotations %v", list2)
	}
	if !strings.Contains(byName["go_dist_status"]["description"].(string), "go env GOVERSION") {
		t.Error("the status description must say it starts go env GOVERSION")
	}
}

func timeAgo(hours int) time.Time { return time.Now().Add(-time.Duration(hours) * time.Hour) }

// installHome prepares a go-dist home served by an in-memory feed with versions
// 1.88.6 (installed and the default) and 1.88.7 (not installed).
func installHome(t *testing.T) (*store, *feedStats) {
	t.Helper()
	src, stats := fakeFeed(t, feedEntry{version: "1.88.6"}, feedEntry{version: "1.88.7"})
	useFeed(t, src)
	home := filepath.Join(t.TempDir(), ".go-dist")
	t.Setenv("GODIST_HOME", home)
	s, err := newStoreContext(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	mustInstall(t, s, "1.88.6")
	stats.archiveRequests = 0
	return s, stats
}

func TestInstallToolAddsAVersionWithoutChangingTheDefault(t *testing.T) {
	s, _ := installHome(t)
	c := toolsClient(t, "/usr/bin")
	res := c.callTool("go_dist_install", `{"version":"1.88.7"}`)
	if res["isError"] != false {
		t.Fatalf("%v", res)
	}
	data := toolData(t, res)
	if data["version"] != "1.88.7" || data["downloaded"] != true || data["default_changed"] != false || data["default"] != "1.88.6" {
		t.Errorf("result = %v", data)
	}
	if s.active() != "1.88.6" || !s.isInstalled("1.88.7") {
		t.Fatalf("default %q, installed: %v", s.active(), s.isInstalled("1.88.7"))
	}
}

func TestInstallToolDoesNothingForAnInstalledVersion(t *testing.T) {
	_, stats := installHome(t)
	c := toolsClient(t, "/usr/bin")
	data := toolData(t, c.callTool("go_dist_install", `{"version":"go1.88.6"}`))
	if data["downloaded"] != false || data["version"] != "1.88.6" || stats.archiveRequests != 0 {
		t.Errorf("result = %v, archive requests = %d", data, stats.archiveRequests)
	}
}

func TestInstallToolRejectsInvalidVersionsAndCreatesNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".go-dist")
	t.Setenv("GODIST_HOME", home)
	c := toolsClient(t, "/usr/bin")
	for _, args := range []string{`{"version":"../x"}`, `{"version":".hidden"}`, `{"version":"1.26"}`, `{"version":""}`, `{}`, `{"version":7}`, `{"version":"1.88.7","extra":true}`} {
		res := c.callTool("go_dist_install", args)
		if res["isError"] != true {
			t.Errorf("%s: want an error result, got %v", args, res)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("an invalid install created the go-dist home: %v", err)
	}
}

func TestInstallToolReportsProgressWithTheToken(t *testing.T) {
	installHome(t)
	c := toolsClient(t, "/usr/bin")
	c.send(`{"jsonrpc":"2.0","id":55,"method":"tools/call","params":{"name":"go_dist_install","arguments":{"version":"1.88.7"},"_meta":{"progressToken":"p-1"}}}`)
	var progress []float64
	for {
		m := c.recv()
		if m["method"] == "notifications/progress" {
			p := asMap(t, m["params"])
			if p["progressToken"] != "p-1" || p["message"] == nil {
				t.Errorf("progress params %v", p)
			}
			progress = append(progress, p["progress"].(float64))
			continue
		}
		if m["id"] != float64(55) || m["result"] == nil {
			t.Fatalf("unexpected message %v", m)
		}
		break
	}
	if len(progress) < 3 {
		t.Fatalf("%d progress notifications, want one per stage", len(progress))
	}
	for i := 1; i < len(progress); i++ {
		if progress[i] <= progress[i-1] {
			t.Errorf("progress did not increase: %v", progress)
		}
	}
}

func TestInstallToolStopsWhenCancelledMidDownload(t *testing.T) {
	s, _ := installHome(t)
	reached := make(chan struct{}, 1)
	stopped := make(chan struct{})
	inner := s.httpClient.Transport
	storeTestHook = func(st *store) {
		st.releasesURL, st.downloadBase = s.releasesURL, s.downloadBase
		st.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, ".tar.gz") {
				reached <- struct{}{}
				<-r.Context().Done() // the download hangs until the call is cancelled
				close(stopped)
				return nil, r.Context().Err()
			}
			return inner.RoundTrip(r)
		})}
	}
	defer func() { storeTestHook = nil }()
	c := toolsClient(t, "/usr/bin")
	c.send(`{"jsonrpc":"2.0","id":77,"method":"tools/call","params":{"name":"go_dist_install","arguments":{"version":"1.88.7"}}}`)
	<-reached
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":77}}`)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelling did not stop the download")
	}
	c.noMessage(300 * time.Millisecond)
	if s.isInstalled("1.88.7") {
		t.Fatal("a cancelled install left the version installed")
	}
	if entries, _ := os.ReadDir(s.tmpPath()); len(entries) != 0 {
		t.Fatalf("a cancelled install left scratch behind: %v", entries)
	}
}

// --- go_dist_go ---

// mcpStub writes a go script for a version that can report itself, show its
// environment, exit with a status, read standard input, echo its arguments,
// flood its output, sleep, start a child, and report where it is.
func mcpStub(t *testing.T, s *store, version string) {
	t.Helper()
	// go_dist_go accepts only allowlisted commands, so the stub is driven the way
	// a real call would be: `version`, `env`, and `test -run <mode> -count|-tags <value>`.
	// Every start is recorded, so a test can show that a refused call ran nothing.
	log := filepath.Join(s.root, "stub-calls-"+version)
	script := `#!/bin/sh
echo called >> '` + log + `'
case "$1" in
  version) echo "go version go` + version + ` stub/stub" ;;
  env) echo "PATH=$PATH"; echo "GOROOT=$GOROOT"; echo "GOTOOLCHAIN=$GOTOOLCHAIN"; echo "EXTRA=$EXTRA" ;;
  test)
    case "$3" in
      exit) exit "$5" ;;
      stdin) echo "stdin:[$(cat)]" ;;
      args) shift; for a in "$@"; do echo "arg:$a"; done ;;
      flood) i=0; while [ $i -lt 200 ]; do echo xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx; i=$((i+1)); done ;;
      sleep) sleep 30 ;;
      spawn) sleep 300 & echo $! > "$5"; wait ;;
      pwd) echo "pwd:$(pwd)" ;;
      orphan) sleep 300 & echo $! > "$5" ;;
      selfpid) echo $$ > "$5"; sleep 300 ;;
    esac ;;
esac
`
	p := filepath.Join(s.versions, version, "bin", "go")
	writeFile(t, p, script)
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

// stubCalls is how many times the stub go of a version was started.
func stubCalls(s *store, version string) int {
	b, err := os.ReadFile(filepath.Join(s.root, "stub-calls-"+version))
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "called")
}

// modeArgs are the arguments that make the stub do something, written as an
// allowed `go test` call: -run names the mode, and the value is its argument.
func modeArgs(mode, value string) []string {
	flag := "-tags"
	if mode == "exit" {
		flag = "-count"
	}
	args := []string{"test", "-run", mode}
	if value != "" {
		args = append(args, flag, value)
	}
	return args
}

// goClient is a client of the real tool table over a home with stub toolchains.
func goClient(t *testing.T, enable ...string) (*mcpClient, *store) {
	t.Helper()
	c, s, _ := goClientRoot(t, enable...)
	return c, s
}

// goClientRoot is goClient that also returns the execution root.
func goClientRoot(t *testing.T, enable ...string) (*mcpClient, *store, string) {
	t.Helper()
	s := statusStore(t)
	for _, v := range []string{"1.25.0", "1.26.2"} {
		mcpStub(t, s, v)
	}
	writeFile(t, filepath.Join(s.root, homeMarker), homeMarkerLine+"\n") // a go-dist home, as the mutating tools expect
	root := realTempDir(t)
	return toolsClientIn(t, joinPath(s.bin, "/usr/bin", "/bin"), root, append([]string{"go_dist_go"}, enable...)...), s, root
}

func goArgs(version string, args ...string) string {
	b, _ := json.Marshal(map[string]any{"version": version, "args": args})
	return string(b)
}

func TestGoToolRunsTheChosenVersionAndLeavesTheDefaultAlone(t *testing.T) {
	c, s := goClient(t)
	res := c.callTool("go_dist_go", goArgs("1.25.0", "version"))
	data := toolData(t, res)
	if res["isError"] != false || data["exit_code"] != float64(0) || !strings.Contains(data["stdout"].(string), "go1.25.0") {
		t.Fatalf("result = %v", data)
	}
	if s.active() != "1.26.2" {
		t.Errorf("the default is now %q", s.active())
	}
	if c.srv.versionInUse("1.25.0") {
		t.Error("the version is still marked in use after the call ended")
	}
}

func TestGoToolFailingCommandIsAnErrorResultAndTheServerStaysUp(t *testing.T) {
	c, _ := goClient(t)
	res := c.callTool("go_dist_go", goArgs("1.25.0", modeArgs("exit", "3")...))
	data := toolData(t, res)
	if res["isError"] != true || data["exit_code"] != float64(3) || data["timed_out"] != false {
		t.Fatalf("result = %v", data)
	}
	if ping := c.call("ping", "9", `{}`); ping["result"] == nil {
		t.Fatalf("the server did not keep serving: %v", ping)
	}
}

func TestGoToolNeedsAnInstalledVersionAndNeverInstalls(t *testing.T) {
	c, s := goClient(t)
	res := c.callTool("go_dist_go", goArgs("1.99.0", "version"))
	if res["isError"] != true || !strings.Contains(toolData(t, res)["error"].(string), "go_dist_install") {
		t.Fatalf("result = %v", res)
	}
	if exists(filepath.Join(s.versions, "1.99.0")) {
		t.Error("go_dist_go installed a version")
	}
}

func TestGoToolEnvironment(t *testing.T) {
	t.Setenv("EXTRA", "kept")
	t.Setenv("GOTOOLCHAIN", "auto")
	t.Setenv("GOROOT", "/elsewhere")
	c, s := goClient(t)
	t.Setenv("GOTOOLCHAIN", "auto")
	data := toolData(t, c.callTool("go_dist_go", goArgs("1.25.0", "env", "GOVERSION")))
	lines := strings.Split(strings.TrimSpace(data["stdout"].(string)), "\n")
	bin := filepath.Join(s.versions, "1.25.0", "bin")
	if !strings.HasPrefix(lines[0], "PATH="+bin+":") || lines[1] != "GOROOT="+filepath.Join(s.versions, "1.25.0") || lines[2] != "GOTOOLCHAIN=local" || lines[3] != "EXTRA=kept" {
		t.Errorf("environment:\n%s", data["stdout"])
	}
}

func TestGoToolGivesTheCommandNoStandardInputAndLeavesTheProtocolStreamAlone(t *testing.T) {
	c, _ := goClient(t)
	// The ping follows the call on the protocol's input: if the command consumed
	// that input it would never be answered.
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":"call","method":"tools/call","params":{"name":"go_dist_go","arguments":%s}}`, goArgs("1.25.0", modeArgs("stdin", "")...)))
	c.send(`{"jsonrpc":"2.0","id":"ping","method":"ping"}`)
	got := map[string]map[string]any{}
	for len(got) < 2 {
		m := c.recv()
		got[fmt.Sprint(m["id"])] = m
	}
	data := toolData(t, asMap(t, got["call"]["result"]))
	if data["stdout"] != "stdin:[]\n" {
		t.Errorf("the command read %q from standard input", data["stdout"])
	}
	if got["ping"]["result"] == nil {
		t.Error("the protocol stream was consumed")
	}
}

func TestGoToolCapsOutput(t *testing.T) {
	old := mcpOutputCap
	mcpOutputCap = 100
	defer func() { mcpOutputCap = old }()
	c, _ := goClient(t)
	data := toolData(t, c.callTool("go_dist_go", goArgs("1.25.0", modeArgs("flood", "")...)))
	if data["truncated"] != true || len(data["stdout"].(string)) != 100 || data["exit_code"] != float64(0) {
		t.Errorf("truncated = %v, stdout length = %d, exit = %v", data["truncated"], len(data["stdout"].(string)), data["exit_code"])
	}
}

func TestGoToolTimeout(t *testing.T) {
	c, _ := goClient(t)
	started := time.Now()
	res := c.callTool("go_dist_go", `{"version":"1.25.0","args":["test","-run","sleep"],"timeout_seconds":1}`)
	data := toolData(t, res)
	if res["isError"] != true || data["timed_out"] != true {
		t.Fatalf("result = %v", data)
	}
	if time.Since(started) > 8*time.Second {
		t.Errorf("the timeout took %v", time.Since(started))
	}
	for _, bad := range []string{`"timeout_seconds":-1`, `"timeout_seconds":3601`, `"timeout_seconds":"5"`} {
		if r := c.callTool("go_dist_go", `{"version":"1.25.0",`+bad+`}`); r["isError"] != true {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestGoToolPassesArgumentsToGoAndNeverToAShell(t *testing.T) {
	c, _ := goClient(t)
	// Flag values are the one place an agent's text reaches go unchecked.
	args := []string{"test", "-run", "args", "-tags", "; echo pwned", "-skip", "$(echo hacked)", "-bench", "a b", "-benchtime", "`id`", "-shuffle", "*"}
	data := toolData(t, c.callTool("go_dist_go", goArgs("1.25.0", args...)))
	var want strings.Builder
	for _, a := range args[1:] {
		want.WriteString("arg:" + a + "\n")
	}
	if data["stdout"] != want.String() {
		t.Errorf("stdout = %q, want %q", data["stdout"], want.String())
	}
}

func TestGoToolDirectory(t *testing.T) {
	c, _, root := goClientRoot(t)
	inside := filepath.Join(root, "pkg", "api")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	ranIn := func(dir string) string {
		args := map[string]any{"version": "1.25.0", "args": modeArgs("pwd", "")}
		if dir != "" {
			args["dir"] = dir
		}
		b, _ := json.Marshal(args)
		data := toolData(t, c.callTool("go_dist_go", string(b)))
		got, _ := data["stdout"].(string)
		return strings.TrimPrefix(strings.TrimSpace(got), "pwd:")
	}
	if got := ranIn(""); got != root {
		t.Errorf("with no dir the command ran in %q, want the root %q", got, root)
	}
	if got := ranIn(inside); got != inside {
		t.Errorf("the command ran in %q, want %q", got, inside)
	}
	for _, bad := range []string{"relative/dir", "/no/such/directory/at/all"} {
		b, _ := json.Marshal(map[string]any{"version": "1.25.0", "args": []string{"version"}, "dir": bad})
		if res := c.callTool("go_dist_go", string(b)); res["isError"] != true {
			t.Errorf("dir %q was accepted", bad)
		}
	}
}

func TestGoToolRunsOnlyInsideTheExecutionRoot(t *testing.T) {
	c, s, root := goClientRoot(t)
	outside := realTempDir(t)
	sibling := root + "2" // starts with the root's name, but is not inside it
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sibling) })
	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"outside":        outside,
		"sibling prefix": sibling,
		"dotdot":         filepath.Join(root, "..", filepath.Base(outside)),
		"symlink":        link,
		"through a link": filepath.Join(link, "x"),
	} {
		b, _ := json.Marshal(map[string]any{"version": "1.25.0", "args": []string{"version"}, "dir": dir})
		res := c.callTool("go_dist_go", string(b))
		if res["isError"] != true {
			t.Errorf("%s: dir %q was accepted: %v", name, dir, res)
		}
	}
	if n := stubCalls(s, "1.25.0"); n != 0 {
		t.Errorf("go was started %d times for refused directories", n)
	}
}

func TestGoToolRefusesWhatIsNotAllowedAndRunsNothing(t *testing.T) {
	c, s, root := goClientRoot(t)
	outside := realTempDir(t)
	if err := os.Symlink(outside, filepath.Join(root, "linkpkg")); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"run":                    {"run", "./cmd/x"},
		"remote run":             {"run", "example.com/x@v1"},
		"generate":               {"generate", "./..."},
		"get":                    {"get", "example.com/x@v1"},
		"mod tidy":               {"mod", "tidy"},
		"exec flag":              {"test", "-exec", "/bin/sh", "./..."},
		"ldflags":                {"build", "-ldflags=-extld=/bin/sh", "./..."},
		"bare env":               {"env"},
		"env write":              {"env", "-w", "GOFLAGS=-toolexec=x"},
		"package leaves by link": {"test", "./linkpkg"},
		"package version":        {"test", "example.com/x@v1"},
	} {
		res := c.callTool("go_dist_go", goArgs("1.25.0", args...))
		if res["isError"] != true || toolData(t, res)["error"] == nil {
			t.Errorf("%s: %v was not refused as a tool error: %v", name, args, res)
		}
	}
	if n := stubCalls(s, "1.25.0"); n != 0 {
		t.Errorf("go was started %d times for refused arguments", n)
	}
	res := c.callTool("go_dist_go", goArgs("1.25.0", "run", "./cmd/x"))
	msg := fmt.Sprint(toolData(t, res)["error"])
	if !strings.Contains(msg, "go run") || !strings.Contains(msg, "build") || !strings.Contains(msg, "test") {
		t.Errorf("the error does not name the refusal and what is allowed: %s", msg)
	}
}

func TestGoToolPassesAcceptedArgumentsThroughUnchanged(t *testing.T) {
	c, s, root := goClientRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"test", "-run", "args", "-race", "-count=1", "./...", "./pkg"}
	data := toolData(t, c.callTool("go_dist_go", goArgs("1.25.0", args...)))
	var want strings.Builder
	for _, a := range args[1:] {
		want.WriteString("arg:" + a + "\n")
	}
	if data["stdout"] != want.String() {
		t.Errorf("stdout = %q, want %q", data["stdout"], want.String())
	}
	if n := stubCalls(s, "1.25.0"); n != 1 {
		t.Errorf("go was started %d times, want once", n)
	}
}

// waitGone waits for a process to disappear.
func waitGone(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil || isZombie(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("%s: process %d is still running", what, pid)
}

// startSpawner starts a command that has a child (a long sleep) and returns the
// child's pid once it exists.
func startSpawner(t *testing.T, c *mcpClient, id string) int {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":"tools/call","params":{"name":"go_dist_go","arguments":%s}}`, id, goArgs("1.25.0", modeArgs("spawn", pidFile)...)))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			var pid int
			fmt.Sscan(strings.TrimSpace(string(b)), &pid)
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the command never started its child")
	return 0
}

func TestGoToolCancellationStopsTheCommandAndItsChild(t *testing.T) {
	c, _ := goClient(t)
	pid := startSpawner(t, c, "31")
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":31}}`)
	waitGone(t, pid, "after the client cancelled")
	c.noMessage(300 * time.Millisecond)
	if ping := c.call("ping", "32", `{}`); ping["result"] == nil {
		t.Fatalf("the server did not keep serving: %v", ping)
	}
}

func TestEndOfInputAndASignalStopTheCommandAndItsChild(t *testing.T) {
	for name, end := range map[string]func(*mcpClient){
		"input closed":    func(c *mcpClient) { c.in.Close() },
		"signal (cancel)": func(c *mcpClient) { c.cancel() },
	} {
		c, _ := goClient(t)
		pid := startSpawner(t, c, "41")
		end(c)
		waitGone(t, pid, name)
		select {
		case <-c.done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the server did not exit", name)
		}
	}
}

func TestGoToolIsMarkedAsArbitraryCodeExecution(t *testing.T) {
	c, _ := goClient(t)
	list := asMap(t, c.call("tools/list", "7", `{}`)["result"])
	var tool map[string]any
	for _, e := range list["tools"].([]any) {
		if m := asMap(t, e); m["name"] == "go_dist_go" {
			tool = m
		}
	}
	hints := asMap(t, tool["annotations"])
	if hints["readOnlyHint"] != false || hints["destructiveHint"] != true || hints["openWorldHint"] != true {
		t.Errorf("annotations %v", hints)
	}
	desc := tool["description"].(string)
	for _, want := range append([]string{"credentials", "code you have written", "Auto-approval is not recommended", "execution root", "timeout_seconds", "go_dist_install first"}, strings.Split(allowedGoCommands(), ", ")...) {
		if !strings.Contains(desc, want) {
			t.Errorf("the description lacks %q", want)
		}
	}
}

func TestTheDefaultToolSet(t *testing.T) {
	c := toolsClient(t, "/usr/bin")
	list := asMap(t, c.call("tools/list", "7", `{}`)["result"])
	got := map[string]map[string]any{}
	var order []string
	for _, e := range list["tools"].([]any) {
		m := asMap(t, e)
		got[m["name"].(string)] = asMap(t, m["annotations"])
		order = append(order, m["name"].(string))
	}
	if strings.Join(order, ",") != "go_dist_status,go_dist_list,go_dist_install" {
		t.Fatalf("default tools = %v", order)
	}
	for name, readOnly := range map[string]bool{"go_dist_status": true, "go_dist_list": true, "go_dist_install": false} {
		if got[name]["readOnlyHint"] != readOnly {
			t.Errorf("%s readOnlyHint = %v, want %v", name, got[name]["readOnlyHint"], readOnly)
		}
	}
}

func TestEnablingGoAddsTheGoTool(t *testing.T) {
	c := toolsClient(t, "/usr/bin", "go_dist_go")
	list := asMap(t, c.call("tools/list", "7", `{}`)["result"])
	var order []string
	for _, e := range list["tools"].([]any) {
		order = append(order, asMap(t, e)["name"].(string))
	}
	if strings.Join(order, ",") != "go_dist_status,go_dist_list,go_dist_install,go_dist_go" {
		t.Fatalf("tools = %v", order)
	}
}

func TestTheGoToolIsUnknownUntilEnabled(t *testing.T) {
	c := toolsClient(t, "/usr/bin")
	m := c.call("tools/call", "100", `{"name":"go_dist_go","arguments":{"version":"1.25.0","args":["version"]}}`)
	if m["error"] == nil {
		t.Fatalf("go_dist_go was callable without --enable go: %v", m)
	}
}

func TestNothingTheCommandStartedOutlivesIt(t *testing.T) {
	c, _ := goClient(t)
	pidFile := filepath.Join(t.TempDir(), "orphan.pid")
	res := c.callTool("go_dist_go", goArgs("1.25.0", modeArgs("orphan", pidFile)...)) // the command exits at once, leaving a child
	if res["isError"] != false {
		t.Fatalf("%v", res)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	fmt.Sscan(strings.TrimSpace(string(b)), &pid)
	waitGone(t, pid, "a child the finished command left behind")
}

// --- through the real binary: the protocol's standard input, and a killed server ---

// mcpProcess runs `go-dist mcp` as a child with a pipe on each side.
type mcpProcess struct {
	t     *testing.T
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan string
}

func startMCPProcess(t *testing.T, home string, env ...string) *mcpProcess {
	t.Helper()
	cmd := exec.Command(goDistBinary(t), "mcp", "--enable", "go")
	cmd.Dir = t.TempDir() // the execution root: a directory that is neither / nor the home
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "GODIST_HOME=" + home}, env...)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &mcpProcess{t: t, cmd: cmd, in: in, lines: make(chan string, 64)}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			p.lines <- sc.Text()
		}
		close(p.lines)
	}()
	t.Cleanup(func() { in.Close(); cmd.Process.Kill(); cmd.Wait() })
	return p
}

func (p *mcpProcess) send(line string) { p.t.Helper(); fmt.Fprintln(p.in, line) }

func (p *mcpProcess) recv() map[string]any {
	p.t.Helper()
	select {
	case l, ok := <-p.lines:
		if !ok {
			p.t.Fatal("the server closed its output")
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil || m["jsonrpc"] != "2.0" {
			p.t.Fatalf("standard output holds something that is not a JSON-RPC message: %q", l)
		}
		return m
	case <-time.After(10 * time.Second):
		p.t.Fatal("no message from the server within 10 seconds")
	}
	return nil
}

func TestTheCommandNeverReadsTheProtocolsStandardInputThroughTheRealBinary(t *testing.T) {
	s := statusStore(t)
	mcpStub(t, s, "1.25.0")
	p := startMCPProcess(t, s.root)
	p.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	p.recv()
	p.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":"call","method":"tools/call","params":{"name":"go_dist_go","arguments":%s}}`, goArgs("1.25.0", modeArgs("stdin", "")...)))
	p.send(`{"jsonrpc":"2.0","id":"ping","method":"ping"}`)
	got := map[string]map[string]any{}
	for len(got) < 2 {
		m := p.recv()
		got[fmt.Sprint(m["id"])] = m
	}
	if data := toolData(t, asMap(t, got["call"]["result"])); data["stdout"] != "stdin:[]\n" {
		t.Errorf("the command read %q", data["stdout"])
	}
}

func TestAKilledServerTakesTheGoProcessWithItOnLinux(t *testing.T) {
	if !parentDeathSupported {
		t.Skip("this system has no equivalent of Pdeathsig: a server killed with SIGKILL can leave go running (documented)")
	}
	s := statusStore(t)
	mcpStub(t, s, "1.25.0")
	p := startMCPProcess(t, s.root)
	p.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	p.recv()
	pidFile := filepath.Join(t.TempDir(), "go.pid")
	p.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"go_dist_go","arguments":%s}}`, goArgs("1.25.0", modeArgs("selfpid", pidFile)...)))
	var pid int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && pid == 0 {
		if b, err := os.ReadFile(pidFile); err == nil {
			fmt.Sscan(strings.TrimSpace(string(b)), &pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("the go process never started")
	}
	// What go started (the sleep) is reparented and can outlive it; clean it up.
	defer syscall.Kill(-pid, syscall.SIGKILL)
	p.cmd.Process.Kill() // SIGKILL: no chance to clean up
	waitGone(t, pid, "the go process after the server was killed")
}

// isZombie reports whether the process has exited but has not been reaped yet,
// which still answers signal 0. Only Linux exposes this through /proc.
func isZombie(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	s := string(b)
	if i := strings.LastIndex(s, ")"); i >= 0 && i+2 < len(s) {
		return s[i+2] == 'Z'
	}
	return false
}
