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
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// mcpClient drives an mcpServer over in-memory pipes, as an MCP client would.
type mcpClient struct {
	t      *testing.T
	in     *io.PipeWriter
	lines  chan string
	done   chan error
	cancel context.CancelFunc
	srv    *mcpServer
}

func echoTool() *mcpTool {
	return &mcpTool{
		name: "echo", description: "echoes its arguments", schema: map[string]any{"type": "object"},
		readOnly: true, defaultOn: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			var a map[string]any
			if err := c.decodeArgs(&a); err != nil {
				return toolFailure("bad arguments: %v", err)
			}
			return toolOutput{Data: map[string]any{"echo": a}}
		},
	}
}

func failTool() *mcpTool {
	return &mcpTool{name: "fail", description: "always fails", schema: map[string]any{"type": "object"},
		handler: func(context.Context, *mcpCall) toolOutput { return toolFailure("it failed") }}
}

// slowTool waits until released or cancelled, reporting progress when asked.
func slowTool(release chan struct{}, started chan struct{}) *mcpTool {
	return slowToolObserved(release, started, nil)
}

// slowToolObserved is slowTool that also closes stopped when its context ends.
func slowToolObserved(release chan struct{}, started chan struct{}, stopped chan struct{}) *mcpTool {
	return &mcpTool{name: "slow", description: "waits", schema: map[string]any{"type": "object"},
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			if started != nil {
				started <- struct{}{}
			}
			if c.progress != nil {
				c.progress(1, "working")
				c.progress(2, "still working")
			}
			select {
			case <-release:
				return toolOutput{Data: map[string]any{"done": true}}
			case <-ctx.Done():
				if stopped != nil {
					close(stopped)
				}
				return toolFailure("cancelled")
			}
		}}
}

func startMCP(t *testing.T, tools ...*mcpTool) *mcpClient {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	c := &mcpClient{t: t, in: inW, lines: make(chan string, 64), done: make(chan error, 1), cancel: cancel}
	c.srv = newMCPServer(tools, outW, io.Discard)
	go func() {
		err := c.srv.serve(ctx, bufio.NewReader(inR))
		outW.Close()
		c.done <- err
	}()
	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			c.lines <- sc.Text()
		}
		close(c.lines)
	}()
	t.Cleanup(func() { cancel(); inW.Close() })
	return c
}

func (c *mcpClient) send(line string) {
	c.t.Helper()
	if _, err := fmt.Fprintln(c.in, line); err != nil {
		c.t.Fatal(err)
	}
}

func (c *mcpClient) recvLine() string {
	c.t.Helper()
	select {
	case l, ok := <-c.lines:
		if !ok {
			c.t.Fatal("the server closed its output")
		}
		return l
	case <-time.After(5 * time.Second):
		c.t.Fatal("no message from the server within 5 seconds")
	}
	return ""
}

// recv returns the next message, checking it is a JSON-RPC 2.0 object.
func (c *mcpClient) recv() map[string]any {
	c.t.Helper()
	line := c.recvLine()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		c.t.Fatalf("standard output holds something that is not one JSON object: %q", line)
	}
	if m["jsonrpc"] != "2.0" {
		c.t.Fatalf("not a JSON-RPC 2.0 message: %q", line)
	}
	return m
}

func (c *mcpClient) noMessage(wait time.Duration) {
	c.t.Helper()
	select {
	case l, ok := <-c.lines:
		if ok {
			c.t.Fatalf("unexpected message: %s", l)
		}
	case <-time.After(wait):
	}
}

func (c *mcpClient) call(method, id, params string) map[string]any {
	c.t.Helper()
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":%q,"params":%s}`, id, method, params))
	return c.recv()
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("not an object: %#v", v)
	}
	return m
}

func errCode(t *testing.T, m map[string]any) int {
	t.Helper()
	e, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("not an error response: %#v", m)
	}
	return int(e["code"].(float64))
}

func (c *mcpClient) initialize(version string) map[string]any {
	c.t.Helper()
	res := c.call("initialize", "1", fmt.Sprintf(`{"protocolVersion":%q,"capabilities":{},"clientInfo":{"name":"test","version":"1"}}`, version))
	c.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	return asMap(c.t, res["result"])
}

const statelessMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func TestHandshakeSessionForEachHandshakeVersion(t *testing.T) {
	for _, version := range mcpHandshakeVersions {
		c := startMCP(t, echoTool())
		init := c.initialize(version)
		if init["protocolVersion"] != version {
			t.Errorf("%s: negotiated %v", version, init["protocolVersion"])
		}
		if info := asMap(t, init["serverInfo"]); info["name"] != "go-dist" {
			t.Errorf("%s: serverInfo %v", version, info)
		}
		if caps := asMap(t, init["capabilities"]); len(caps) != 1 || caps["tools"] == nil {
			t.Errorf("%s: capabilities %v, want only tools", version, caps)
		}
		list := asMap(t, c.call("tools/list", "2", `{}`)["result"])
		tool := asMap(t, list["tools"].([]any)[0])
		_, hasAnnotations := tool["annotations"]
		wantAnnotations := version != "2024-11-05"
		if hasAnnotations != wantAnnotations {
			t.Errorf("%s: annotations present = %v, want %v", version, hasAnnotations, wantAnnotations)
		}
		if _, ok := list["ttlMs"]; ok {
			t.Errorf("%s: a handshake session must not carry ttlMs", version)
		}
		res := asMap(t, c.call("tools/call", "3", `{"name":"echo","arguments":{"a":1}}`)["result"])
		if len(res["content"].([]any)) != 1 || res["isError"] != false {
			t.Errorf("%s: result %v", version, res)
		}
		_, hasStructured := res["structuredContent"]
		wantStructured := version == "2025-06-18" || version == "2025-11-25"
		if hasStructured != wantStructured {
			t.Errorf("%s: structuredContent present = %v, want %v", version, hasStructured, wantStructured)
		}
		if _, ok := res["resultType"]; ok {
			t.Errorf("%s: a handshake session must not carry resultType", version)
		}
	}
}

func TestInitializeRequestingTheStatelessOrAnUnknownVersion(t *testing.T) {
	for _, requested := range []string{"2026-07-28", "1999-01-01", ""} {
		c := startMCP(t, echoTool())
		if got := c.initialize(requested)["protocolVersion"]; got != "2025-11-25" {
			t.Errorf("requested %q: answered %v, want the newest handshake version", requested, got)
		}
	}
}

func TestStatelessSessionNeedsNoHandshake(t *testing.T) {
	c := startMCP(t, echoTool())
	disc := asMap(t, c.call("server/discover", "1", `{`+statelessMeta+`}`)["result"])
	if disc["resultType"] != "complete" || disc["cacheScope"] != "public" || disc["ttlMs"] == nil {
		t.Fatalf("discover: %v", disc)
	}
	versions := fmt.Sprint(disc["supportedVersions"])
	if !strings.HasPrefix(versions, "[2026-07-28 ") || !strings.Contains(versions, "2025-11-25") {
		t.Errorf("supportedVersions = %v", versions)
	}
	if caps := asMap(t, disc["capabilities"]); len(caps) != 1 || caps["tools"] == nil {
		t.Errorf("capabilities %v", caps)
	}
	info := asMap(t, asMap(t, disc["_meta"])[mcpMetaServerInfo])
	if info["name"] != "go-dist" || info["version"] != cliVersion {
		t.Errorf("serverInfo %v", info)
	}
	list := asMap(t, c.call("tools/list", "2", `{`+statelessMeta+`}`)["result"])
	if list["resultType"] != "complete" || list["ttlMs"] == nil || list["cacheScope"] != "public" {
		t.Errorf("tools/list result %v", list)
	}
	if asMap(t, list["tools"].([]any)[0])["annotations"] == nil {
		t.Error("the stateless era carries annotations")
	}
	res := asMap(t, c.call("tools/call", "3", `{"name":"echo","arguments":{"a":1},`+statelessMeta[:len(statelessMeta)]+`}`)["result"])
	if res["resultType"] != "complete" || res["structuredContent"] == nil || res["isError"] != false {
		t.Errorf("tools/call result %v", res)
	}
}

func TestStatelessMetadataIsValidated(t *testing.T) {
	c := startMCP(t, echoTool())
	// a required field missing
	m := c.call("tools/list", "1", `{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}`)
	if errCode(t, m) != rpcInvalidParams {
		t.Errorf("missing capabilities: %v", m)
	}
	// a version of the wrong type
	m = c.call("tools/list", "2", `{"_meta":{"io.modelcontextprotocol/protocolVersion":7,"io.modelcontextprotocol/clientCapabilities":{}}}`)
	if errCode(t, m) != rpcInvalidParams {
		t.Errorf("version not a string: %v", m)
	}
	// an unsupported version
	m = c.call("tools/list", "3", `{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}}}`)
	if errCode(t, m) != rpcUnsupportedVersion {
		t.Fatalf("unsupported version: %v", m)
	}
	data := asMap(t, m["error"].(map[string]any)["data"])
	if data["requested"] != "1900-01-01" || !strings.Contains(fmt.Sprint(data["supported"]), "2026-07-28") || !strings.Contains(fmt.Sprint(data["supported"]), "2025-11-25") {
		t.Errorf("-32022 data = %v", data)
	}
	// discover without the metadata
	if code := errCode(t, c.call("server/discover", "4", `{}`)); code != rpcInvalidParams {
		t.Errorf("discover without _meta: code %d", code)
	}
}

func TestAHandshakeRequestBeforeInitializeIsRefusedButPingWorks(t *testing.T) {
	c := startMCP(t, echoTool())
	if code := errCode(t, c.call("tools/list", "1", `{}`)); code != rpcNotInitialized {
		t.Errorf("code %d, want %d", code, rpcNotInitialized)
	}
	if code := errCode(t, c.call("tools/call", "2", `{"name":"echo"}`)); code != rpcNotInitialized {
		t.Errorf("code %d", code)
	}
	if res := c.call("ping", "3", `{}`); res["result"] == nil {
		t.Errorf("ping before initialize: %v", res)
	}
}

func TestBothErasOnOneProcess(t *testing.T) {
	c := startMCP(t, echoTool())
	c.initialize("2025-06-18")
	// a stateless request served by the rules of its own era
	list := asMap(t, c.call("tools/list", "2", `{`+statelessMeta+`}`)["result"])
	if list["resultType"] != "complete" {
		t.Errorf("stateless request on a process with a handshake session: %v", list)
	}
	// and a handshake request still by the handshake rules
	list = asMap(t, c.call("tools/list", "3", `{}`)["result"])
	if _, ok := list["resultType"]; ok {
		t.Errorf("handshake request carried the stateless fields: %v", list)
	}
}

func TestOnlyProtocolMessagesAndEveryIdIsEchoedExactly(t *testing.T) {
	c := startMCP(t, echoTool())
	c.initialize("2025-11-25")
	for _, id := range []string{`"abc"`, `12345678901234567890`, `0`, `-7`, `"üñí"`} {
		res := c.call("ping", id, `{}`)
		raw, _ := json.Marshal(res["id"])
		if id == `12345678901234567890` {
			// a JSON decoder into float64 would round this; the server echoes the bytes it was given
			c.send(`{"jsonrpc":"2.0","id":12345678901234567890,"method":"ping"}`)
			line := c.recvLine()
			if !strings.Contains(line, `"id":12345678901234567890`) {
				t.Errorf("large integer id not echoed exactly: %s", line)
			}
			continue
		}
		if string(raw) != id {
			t.Errorf("id %s came back as %s", id, raw)
		}
	}
	// a null id is invalid
	c.send(`{"jsonrpc":"2.0","id":null,"method":"ping"}`)
	if code := errCode(t, c.recv()); code != rpcInvalidRequest {
		t.Errorf("null id: code %d", code)
	}
}

func TestMalformedInputThenAValidRequest(t *testing.T) {
	c := startMCP(t, echoTool())
	c.send(`this is not json`)
	m := c.recv()
	if errCode(t, m) != rpcParseError || m["id"] != nil {
		t.Errorf("parse error response: %v", m)
	}
	c.send(`{"jsonrpc":"2.0","id":5,"method":""}`)
	if code := errCode(t, c.recv()); code != rpcInvalidRequest {
		t.Errorf("empty method: code %d", code)
	}
	if res := c.call("ping", "6", `{}`); res["result"] == nil {
		t.Errorf("the session did not survive: %v", res)
	}
}

func TestUnknownMethodsAndBatches(t *testing.T) {
	c := startMCP(t, echoTool())
	c.initialize("2025-11-25")
	if code := errCode(t, c.call("resources/list", "1", `{}`)); code != rpcMethodNotFound {
		t.Errorf("unknown method: code %d", code)
	}
	c.send(`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"ping"}]`)
	if code := errCode(t, c.recv()); code != rpcInvalidRequest {
		t.Errorf("batch: code %d", code)
	}
	if res := c.call("ping", "9", `{}`); res["result"] == nil {
		t.Errorf("the session did not survive a batch: %v", res)
	}
}

func TestAnOverlongLineIsSkipped(t *testing.T) {
	old := mcpMaxLine
	mcpMaxLine = 256
	defer func() { mcpMaxLine = old }()
	c := startMCP(t, echoTool())
	c.send(`{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"` + strings.Repeat("x", 2000) + `"}}`)
	if code := errCode(t, c.recv()); code != rpcParseError {
		t.Errorf("overlong line: code %d", code)
	}
	if res := c.call("ping", "2", `{}`); res["result"] == nil {
		t.Errorf("the stream fell out of step: %v", res)
	}
}

func TestEndOfInputEndsTheServerWithNilAfterStoppingCalls(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 1)
	c := startMCP(t, slowTool(release, started))
	c.initialize("2025-11-25")
	c.send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"slow"}}`)
	<-started
	c.in.Close() // the client closes the server's standard input
	select {
	case err := <-c.done:
		if err != nil {
			t.Fatalf("serve returned %v at end of input, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop its running call and exit at end of input")
	}
}

func TestACancelledContextStopsCallsAndReturnsItsError(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 1)
	c := startMCP(t, slowTool(release, started))
	c.initialize("2025-11-25")
	c.send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"slow"}}`)
	<-started
	c.cancel() // what SIGTERM does through the server's signal context
	select {
	case err := <-c.done:
		if err != context.Canceled {
			t.Fatalf("serve returned %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop")
	}
}

func TestAClientCancellationStopsTheCallAndSendsNothingForIt(t *testing.T) {
	release, started, stopped := make(chan struct{}), make(chan struct{}, 1), make(chan struct{})
	c := startMCP(t, slowToolObserved(release, started, stopped))
	c.initialize("2025-11-25")
	c.send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"slow"}}`)
	<-started
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"user"}}`)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled call was not stopped")
	}
	c.noMessage(300 * time.Millisecond) // no response, no progress, for a cancelled request
	if res := c.call("ping", "8", `{}`); res["result"] == nil {
		t.Errorf("the server did not keep serving: %v", res)
	}
	close(release)
}

func TestProgressNotificationsCarryTheToken(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 1)
	c := startMCP(t, slowTool(release, started))
	c.initialize("2025-11-25")
	c.send(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"slow","_meta":{"progressToken":"tok-1"}}}`)
	<-started
	for i := 0; i < 2; i++ {
		m := c.recv()
		if m["method"] != "notifications/progress" {
			t.Fatalf("expected a progress notification, got %v", m)
		}
		p := asMap(t, m["params"])
		if p["progressToken"] != "tok-1" || p["progress"] == nil {
			t.Errorf("progress params %v", p)
		}
	}
	close(release)
	if res := c.recv(); res["id"] != float64(9) || res["result"] == nil {
		t.Errorf("final response %v", res)
	}
}

func TestNoProgressWithoutAToken(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 1)
	c := startMCP(t, slowTool(release, started))
	c.initialize("2025-11-25")
	c.send(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"slow"}}`)
	<-started
	c.noMessage(200 * time.Millisecond)
	close(release)
	c.recv()
}

func TestConcurrentCallsAreAnsweredWithTheirOwnIds(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 1)
	c := startMCP(t, slowTool(release, started), echoTool())
	c.initialize("2025-11-25")
	c.send(`{"jsonrpc":"2.0","id":"slow-1","method":"tools/call","params":{"name":"slow"}}`)
	<-started
	c.send(`{"jsonrpc":"2.0","id":"fast-1","method":"tools/call","params":{"name":"echo","arguments":{}}}`)
	if m := c.recv(); m["id"] != "fast-1" {
		t.Fatalf("the fast call was blocked behind the slow one: %v", m)
	}
	close(release)
	if m := c.recv(); m["id"] != "slow-1" {
		t.Fatalf("slow call answered as %v", m["id"])
	}
}

func TestToolFailuresAreResultsAndUnknownToolsAreProtocolErrors(t *testing.T) {
	c := startMCP(t, failTool(), echoTool())
	c.initialize("2025-11-25")
	res := asMap(t, c.call("tools/call", "1", `{"name":"fail"}`)["result"])
	if res["isError"] != true {
		t.Errorf("a tool failure must be a result marked as an error: %v", res)
	}
	if code := errCode(t, c.call("tools/call", "2", `{"name":"nope"}`)); code != rpcInvalidParams {
		t.Errorf("unknown tool: code %d", code)
	}
	if code := errCode(t, c.call("tools/call", "3", `{}`)); code != rpcInvalidParams {
		t.Errorf("no tool name: code %d", code)
	}
	// a bad argument is a tool error the model can see, not a protocol error
	res = asMap(t, c.call("tools/call", "4", `{"name":"echo","arguments":[1,2]}`)["result"])
	if res["isError"] != true {
		t.Errorf("a mistyped argument must be an error result: %v", res)
	}
}

func TestListedToolsComeFromTheTable(t *testing.T) {
	c := startMCP(t, echoTool(), failTool())
	c.initialize("2025-11-25")
	list := asMap(t, c.call("tools/list", "1", `{}`)["result"])
	var names []string
	for _, e := range list["tools"].([]any) {
		names = append(names, asMap(t, e)["name"].(string))
	}
	if strings.Join(names, ",") != "echo,fail" || mcpToolNames(c.srv.tools) != "echo,fail" {
		t.Errorf("tools = %v", names)
	}
	echo := asMap(t, list["tools"].([]any)[0])
	if hints := asMap(t, echo["annotations"]); hints["readOnlyHint"] != true || hints["destructiveHint"] != false {
		t.Errorf("annotations %v", hints)
	}
}

// unsafeWriter is not safe for concurrent use, like a pipe to a terminal is not
// safe to interleave: only the server's output mutex keeps it correct.
type unsafeWriter struct {
	buf []byte
}

func (w *unsafeWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	return len(p), nil
}

func TestConcurrentWritesNeverInterleave(t *testing.T) {
	w := &unsafeWriter{}
	srv := newMCPServer(nil, w, io.Discard)
	var wg sync.WaitGroup
	const n = 200
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			srv.reply(json.RawMessage(fmt.Sprint(i)), map[string]any{"pad": strings.Repeat("x", 100+i)})
		}(i)
	}
	wg.Wait()
	lines := strings.Split(strings.TrimSuffix(string(w.buf), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("%d lines written, want %d", len(lines), n)
	}
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("an interleaved or broken message: %q", l)
		}
	}
}
