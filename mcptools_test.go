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
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// toolsClient starts a server with the real tool table (the default-on tools plus
// any enabled) against the home statusStore prepared.
func toolsClient(t *testing.T, pathEnv string, enable ...string) *mcpClient {
	t.Helper()
	enabled := map[string]bool{}
	for _, e := range enable {
		enabled[e] = true
	}
	c := startMCP(t, selectMCPTools(mcpAllTools(pathEnv), enabled)...)
	c.initialize("2025-11-25")
	return c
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
