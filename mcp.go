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

// A Model Context Protocol server over standard input and output.
//
// The protocol is newline-delimited JSON-RPC 2.0 and is implemented here for just
// what a tools-only server needs, so go-dist keeps no dependency on an SDK. Two
// protocol eras are served by one process, as the specification describes for a
// dual-era server: the handshake era (initialize, then requests) and the
// stateless era of 2026-07-28 (no initialize; every request carries the protocol
// version in params._meta; server/discover). The era is chosen per request by
// how the client opens.
//
// What was confirmed against the published specification (modelcontextprotocol.io,
// read for this change) and what was not:
//   - confirmed: revisions 2024-11-05, 2025-03-26, 2025-06-18, 2025-11-25, 2026-07-28;
//     batching only in 2025-03-26; structured content from 2025-06-18; the
//     stateless era's required _meta keys, server/discover result fields, error
//     -32022 with data.supported and data.requested, resultType, ttlMs, cacheScope.
//   - not confirmed: the exact order and content of supportedVersions (the
//     specification's own error example lists the stateless version first and a
//     handshake version after it, which is what is done here), whether 2024-11-05
//     defines tool annotations (they are not sent to it), and the schema text past
//     the first 160,000 characters of the 2026-07-28 reference.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

const (
	mcpStatelessVersion = "2026-07-28"
	mcpMetaVersionKey   = "io.modelcontextprotocol/protocolVersion"
	mcpMetaCapsKey      = "io.modelcontextprotocol/clientCapabilities"
	mcpMetaServerInfo   = "io.modelcontextprotocol/serverInfo"

	mcpMaxCalls = 8 // concurrent tool calls

	// JSON-RPC and MCP error codes.
	rpcParseError         = -32700
	rpcInvalidRequest     = -32600
	rpcMethodNotFound     = -32601
	rpcInvalidParams      = -32602
	rpcNotInitialized     = -32002
	rpcUnsupportedVersion = -32022
)

// mcpMaxLine is the longest message accepted, in bytes. It is a variable so a
// test can use a small one.
var mcpMaxLine = 10 << 20

// mcpHandshakeVersions are the handshake-era revisions, newest first.
var mcpHandshakeVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// mcpSupportedVersions lists every supported revision, the stateless one first.
func mcpSupportedVersions() []string {
	return append([]string{mcpStatelessVersion}, mcpHandshakeVersions...)
}

// mcpFeatures says what the session's protocol version defines.
type mcpFeatures struct {
	annotations bool // tool annotations (from 2025-03-26)
	structured  bool // structuredContent (from 2025-06-18)
	stateless   bool // resultType, ttlMs, cacheScope (2026-07-28)
}

func mcpFeaturesFor(version string) mcpFeatures {
	switch version {
	case "2024-11-05":
		return mcpFeatures{}
	case "2025-03-26":
		return mcpFeatures{annotations: true}
	case mcpStatelessVersion:
		return mcpFeatures{annotations: true, structured: true, stateless: true}
	}
	return mcpFeatures{annotations: true, structured: true}
}

// mcpTool is one tool: what tools/list says about it and the handler tools/call runs.
type mcpTool struct {
	name        string
	description string
	schema      map[string]any
	readOnly    bool
	destructive bool
	openWorld   bool
	idempotent  bool
	defaultOn   bool
	handler     func(ctx context.Context, call *mcpCall) toolOutput
}

// toolOutput is what a handler returns: the data (structured content), and
// whether it is a failure the model should see.
type toolOutput struct {
	Data    any
	IsError bool
}

// toolFailure is the result of a tool that failed, carrying the message.
func toolFailure(format string, args ...any) toolOutput {
	return toolOutput{Data: map[string]any{"error": fmt.Sprintf(format, args...)}, IsError: true}
}

// mcpCall is what a handler receives.
type mcpCall struct {
	args     json.RawMessage
	progress func(progress float64, message string) // nil unless the client sent a progress token
	server   *mcpServer
}

// decodeArgs decodes the call's arguments, rejecting unknown fields.
func (c *mcpCall) decodeArgs(v any) error {
	raw := c.args
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return fmt.Errorf("unexpected data after the arguments")
	}
	return nil
}

type mcpServer struct {
	tools []*mcpTool
	log   io.Writer

	outMu sync.Mutex
	out   io.Writer

	mu          sync.Mutex
	initialized bool           // a handshake-era session was opened
	legacyVer   string         // the version negotiated by initialize
	inUse       map[string]int // versions with a go_dist_go call running, by count
	calls       map[string]context.CancelFunc
	cancelled   map[string]bool
	sem         chan struct{}
	wg          sync.WaitGroup
}

func newMCPServer(tools []*mcpTool, out, log io.Writer) *mcpServer {
	return &mcpServer{
		tools: tools, out: out, log: log,
		inUse: map[string]int{}, calls: map[string]context.CancelFunc{}, cancelled: map[string]bool{},
		sem: make(chan struct{}, mcpMaxCalls),
	}
}

func (s *mcpServer) logf(format string, args ...any) {
	if s.log != nil {
		fmt.Fprintf(s.log, "go-dist mcp: "+format+"\n", args...)
	}
}

// send writes one message as one line. Every write goes through here, so
// messages never interleave and nothing else is ever written to standard output.
func (s *mcpServer) send(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		s.logf("cannot encode a message: %v", err)
		return
	}
	s.outMu.Lock()
	defer s.outMu.Unlock()
	s.out.Write(append(b, '\n'))
}

type rpcErrorBody struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (s *mcpServer) reply(id json.RawMessage, result any) {
	s.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (s *mcpServer) fail(id json.RawMessage, code int, message string, data any) {
	if id == nil {
		id = json.RawMessage("null")
	}
	s.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcErrorBody{Code: code, Message: message, Data: data}})
}

// readLine reads one line of at most mcpMaxLine bytes. A longer line is skipped
// to its end and reported as tooLong, so the stream stays in step.
func readLine(r *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		chunk, rerr := r.ReadSlice('\n')
		if !tooLong {
			if len(line)+len(chunk) > mcpMaxLine {
				tooLong, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		switch {
		case rerr == nil:
			return line, tooLong, nil
		case errors.Is(rerr, bufio.ErrBufferFull):
			continue
		default:
			if len(line) > 0 || tooLong {
				return line, tooLong, nil // a final line with no newline
			}
			return nil, false, rerr
		}
	}
}

// serve reads messages from r until the input ends or ctx is cancelled, then
// stops every call still running and returns. It returns nil when the input
// ended and ctx.Err() when it was cancelled.
func (s *mcpServer) serve(ctx context.Context, r *bufio.Reader) error {
	callCtx, stopCalls := context.WithCancel(ctx)
	defer stopCalls()
	lines := make(chan struct {
		line    []byte
		tooLong bool
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			line, tooLong, err := readLine(r)
			if err != nil {
				return
			}
			select {
			case lines <- struct {
				line    []byte
				tooLong bool
			}{line, tooLong}:
			case <-callCtx.Done():
				return
			}
		}
	}()
	var result error
loop:
	for {
		select {
		case <-done:
			break loop
		case <-ctx.Done():
			result = ctx.Err()
			break loop
		case in := <-lines:
			if in.tooLong {
				s.fail(nil, rpcParseError, "message too long", nil)
				continue
			}
			s.handle(callCtx, in.line)
		}
	}
	stopCalls() // end of input or a signal: nobody is left to read a result
	s.wg.Wait()
	return result
}

// handle processes one line.
func (s *mcpServer) handle(ctx context.Context, line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	if line[0] == '[' {
		s.fail(nil, rpcInvalidRequest, "batches are not supported", nil)
		return
	}
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(line, &msg); err != nil {
		s.fail(nil, rpcParseError, "parse error: "+err.Error(), nil)
		return
	}
	var method string
	if m, ok := msg["method"]; ok {
		if err := json.Unmarshal(m, &method); err != nil || method == "" {
			s.fail(msg["id"], rpcInvalidRequest, "the method must be a non-empty string", nil)
			return
		}
	}
	rawID, hasID := msg["id"]
	if hasID {
		// An id is a string or a number; null (or anything else) is invalid.
		trimmed := bytes.TrimSpace(rawID)
		if len(trimmed) == 0 || (trimmed[0] != '"' && trimmed[0] != '-' && (trimmed[0] < '0' || trimmed[0] > '9')) {
			s.fail(nil, rpcInvalidRequest, "the id must be a string or a number", nil)
			return
		}
	}
	if method == "" {
		return // a response or something else with no method: nothing to do
	}
	if !hasID {
		s.notification(method, msg["params"])
		return
	}
	s.request(ctx, rawID, method, msg["params"])
}

func (s *mcpServer) notification(method string, params json.RawMessage) {
	switch method {
	case "notifications/cancelled":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(params, &p) != nil || len(p.RequestID) == 0 {
			return
		}
		key := string(bytes.TrimSpace(p.RequestID))
		s.mu.Lock()
		cancel := s.calls[key]
		if cancel != nil {
			s.cancelled[key] = true
		}
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
	// notifications/initialized and anything else need no action.
}

// requestMeta returns params._meta as a map, or nil.
func requestMeta(params json.RawMessage) map[string]json.RawMessage {
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if len(params) == 0 || json.Unmarshal(params, &p) != nil {
		return nil
	}
	return p.Meta
}

func (s *mcpServer) request(ctx context.Context, id json.RawMessage, method string, params json.RawMessage) {
	meta := requestMeta(params)
	verRaw, stateless := meta[mcpMetaVersionKey]

	switch {
	case method == "initialize":
		s.initialize(id, params)
		return
	case method == "ping":
		s.reply(id, map[string]any{})
		return
	case stateless:
		var version string
		if json.Unmarshal(verRaw, &version) != nil {
			s.fail(id, rpcInvalidParams, "_meta "+mcpMetaVersionKey+" must be a string", nil)
			return
		}
		if version != mcpStatelessVersion {
			s.fail(id, rpcUnsupportedVersion, "Unsupported protocol version",
				map[string]any{"supported": mcpSupportedVersions(), "requested": version})
			return
		}
		if _, ok := meta[mcpMetaCapsKey]; !ok {
			s.fail(id, rpcInvalidParams, "_meta is missing the required "+mcpMetaCapsKey, nil)
			return
		}
		s.dispatch(ctx, id, method, params, mcpStatelessVersion)
		return
	}
	// A request without the stateless metadata is a handshake-era request.
	s.mu.Lock()
	ready, version := s.initialized, s.legacyVer
	s.mu.Unlock()
	if method == "server/discover" {
		s.fail(id, rpcInvalidParams, "server/discover needs _meta with "+mcpMetaVersionKey+" and "+mcpMetaCapsKey, nil)
		return
	}
	if !ready {
		s.fail(id, rpcNotInitialized, "the server is not initialized: send initialize first", nil)
		return
	}
	s.dispatch(ctx, id, method, params, version)
}

func (s *mcpServer) initialize(id json.RawMessage, params json.RawMessage) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			s.fail(id, rpcInvalidParams, "invalid initialize parameters: "+err.Error(), nil)
			return
		}
	}
	version := mcpHandshakeVersions[0] // the newest handshake version, unless the client's is supported
	for _, v := range mcpHandshakeVersions {
		if v == p.ProtocolVersion {
			version = v
		}
	}
	s.mu.Lock()
	s.initialized, s.legacyVer = true, version
	s.mu.Unlock()
	s.reply(id, map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "go-dist", "version": cliVersion},
	})
}

func (s *mcpServer) dispatch(ctx context.Context, id json.RawMessage, method string, params json.RawMessage, version string) {
	f := mcpFeaturesFor(version)
	switch method {
	case "server/discover":
		if !f.stateless {
			s.fail(id, rpcMethodNotFound, "method not found: "+method, nil)
			return
		}
		s.reply(id, map[string]any{
			"resultType":        "complete",
			"supportedVersions": mcpSupportedVersions(),
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"_meta":             map[string]any{mcpMetaServerInfo: map[string]any{"name": "go-dist", "version": cliVersion}},
			"ttlMs":             3600000,
			"cacheScope":        "public",
		})
	case "tools/list":
		res := map[string]any{"tools": s.toolList(f)}
		if f.stateless {
			res["resultType"], res["ttlMs"], res["cacheScope"] = "complete", 3600000, "public"
		}
		s.reply(id, res)
	case "tools/call":
		s.startCall(ctx, id, params, f)
	default:
		s.fail(id, rpcMethodNotFound, "method not found: "+method, nil)
	}
}

// toolList is the tools/list payload for a session with features f.
func (s *mcpServer) toolList(f mcpFeatures) []map[string]any {
	list := make([]map[string]any, 0, len(s.tools))
	for _, t := range s.tools {
		entry := map[string]any{"name": t.name, "description": t.description, "inputSchema": t.schema}
		if f.annotations {
			entry["annotations"] = map[string]any{
				"readOnlyHint": t.readOnly, "destructiveHint": t.destructive,
				"idempotentHint": t.idempotent, "openWorldHint": t.openWorld,
			}
		}
		list = append(list, entry)
	}
	return list
}

func (s *mcpServer) findTool(name string) *mcpTool {
	for _, t := range s.tools {
		if t.name == name {
			return t
		}
	}
	return nil
}

// startCall runs a tools/call in its own goroutine, so the loop keeps reading
// (and can see a cancellation) while it runs.
func (s *mcpServer) startCall(ctx context.Context, id json.RawMessage, params json.RawMessage, f mcpFeatures) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Meta      struct {
			ProgressToken json.RawMessage `json:"progressToken"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		s.fail(id, rpcInvalidParams, "tools/call needs a tool name", nil)
		return
	}
	tool := s.findTool(p.Name)
	if tool == nil {
		s.fail(id, rpcInvalidParams, "unknown tool: "+p.Name, nil)
		return
	}
	key := string(bytes.TrimSpace(id))
	callCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.calls[key] = cancel
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.calls, key)
			delete(s.cancelled, key)
			s.mu.Unlock()
			cancel()
		}()
		select {
		case s.sem <- struct{}{}:
			defer func() { <-s.sem }()
		case <-callCtx.Done():
			return
		}
		call := &mcpCall{args: p.Arguments, server: s}
		if tok := bytes.TrimSpace(p.Meta.ProgressToken); len(tok) > 0 && !bytes.Equal(tok, []byte("null")) {
			var progress float64
			call.progress = func(value float64, message string) {
				if value <= progress {
					value = progress + 1
				}
				progress = value
				body := map[string]any{"progressToken": json.RawMessage(tok), "progress": value}
				if message != "" {
					body["message"] = message
				}
				s.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/progress", "params": body})
			}
		}
		out := tool.handler(callCtx, call)
		s.mu.Lock()
		suppressed := s.cancelled[key]
		s.mu.Unlock()
		if suppressed {
			return // the client cancelled this request: no further message for it
		}
		s.reply(id, s.callResult(out, f))
	}()
}

// callResult shapes a tool's output for the session's version: structured
// content when the version has it, always a text block with the same JSON.
func (s *mcpServer) callResult(out toolOutput, f mcpFeatures) map[string]any {
	text, err := json.Marshal(out.Data)
	if err != nil {
		text = []byte(`{"error":"the result could not be encoded"}`)
		out.IsError = true
	}
	res := map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(text)}},
		"isError": out.IsError,
	}
	if f.structured {
		if m, ok := out.Data.(map[string]any); ok {
			res["structuredContent"] = m
		} else {
			var generic any
			if json.Unmarshal(text, &generic) == nil {
				if gm, ok := generic.(map[string]any); ok {
					res["structuredContent"] = gm
				}
			}
		}
	}
	if f.stateless {
		res["resultType"] = "complete"
	}
	return res
}

// mcpToolNames lists the names of the tools, for tests and documentation checks.
func mcpToolNames(tools []*mcpTool) string {
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.name
	}
	return strings.Join(names, ",")
}

// markInUse records that a call is running a version and returns the function that
// ends it, so go_dist_uninstall can refuse to remove a toolchain this server is
// running.
func (s *mcpServer) markInUse(version string) (done func()) {
	s.mu.Lock()
	s.inUse[version]++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		if s.inUse[version]--; s.inUse[version] <= 0 {
			delete(s.inUse, version)
		}
		s.mu.Unlock()
	}
}

// versionInUse reports whether a call is running the version.
func (s *mcpServer) versionInUse(version string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inUse[version] > 0
}
