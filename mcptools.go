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
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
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
// pathEnv is the PATH the server runs with; executionRoot is the directory
// go_dist_go may run in (empty when go_dist_go is not enabled).
func mcpAllTools(pathEnv, executionRoot string) []*mcpTool {
	return []*mcpTool{
		toolStatus(pathEnv),
		toolList(),
		toolInstall(),
		toolGo(pathEnv, executionRoot),
		toolUse(),
		toolUninstall(),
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

const (
	mcpDefaultTimeout = 600 * time.Second
	mcpMaxTimeout     = 3600 * time.Second
	mcpKillGrace      = 5 * time.Second
)

// mcpOutputCap is how much of each of a command's output streams is kept. It is
// a variable so a test can use a small one.
var mcpOutputCap = 1 << 20

// cappedBuffer keeps the first max bytes written and discards the rest, always
// reporting the whole write as accepted so a chatty command never blocks.
type cappedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	room := b.max - b.buf.Len()
	switch {
	case room <= 0:
		b.truncated = true
	case len(p) > room:
		b.buf.Write(p[:room])
		b.truncated = true
	default:
		b.buf.Write(p)
	}
	return len(p), nil
}

func toolGo(pathEnv, executionRoot string) *mcpTool {
	return &mcpTool{
		name: "go_dist_go",
		description: "Run the `go` command of an installed Go version, directly (no shell), and return its exit status and captured output. The default Go version is not changed. " +
			"Only these commands are accepted: " + allowedGoCommands() + ". Each takes a fixed set of flags (for example `test` takes -run, -v, -count, -race, -short, -timeout, -tags), package arguments must be local patterns (`.`, `./...`, `./pkg`), and `env` takes only named variables (for example GOVERSION, GOROOT, GOOS). Anything else, such as `run`, `generate`, `get`, `-exec`, or `-ldflags`, is refused with an error that names it. `dir` must be inside the server's execution root. " +
			"WARNING: `test` and `build` run the project's own code with your permissions and the server's whole environment (tokens and credentials included), including code you have written there, and `build` and `fmt` write files inside the root. Auto-approval is not recommended. " +
			"It never installs a version: call go_dist_install first. Output is capped at 1 MiB per stream; set `timeout_seconds` to a value that fits your client's request timeout (default 600, maximum 3600). A non-zero exit status is returned as an error result with the output.",
		schema: objectSchema([]string{"version"}, map[string]any{
			"version":         map[string]any{"type": "string", "description": "An installed Go version such as 1.26.2."},
			"args":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Arguments to `go`, for example [\"test\", \"./...\"]."},
			"dir":             map[string]any{"type": "string", "description": "Absolute working directory inside the execution root. Default: the root."},
			"timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 3600, "description": "Stop the command after this long."},
		}),
		destructive: true, openWorld: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			var a struct {
				Version        string   `json:"version"`
				Args           []string `json:"args"`
				Dir            string   `json:"dir"`
				TimeoutSeconds int      `json:"timeout_seconds"`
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
			timeout := mcpDefaultTimeout
			if a.TimeoutSeconds != 0 {
				if a.TimeoutSeconds < 1 || time.Duration(a.TimeoutSeconds)*time.Second > mcpMaxTimeout {
					return toolFailure("invalid arguments: timeout_seconds must be between 1 and %d", int(mcpMaxTimeout/time.Second))
				}
				timeout = time.Duration(a.TimeoutSeconds) * time.Second
			}
			dir, err := resolveGoDir(executionRoot, a.Dir)
			if err != nil {
				return toolFailure("invalid arguments: %v", err)
			}
			if err := checkGoArgs(a.Args, dir, executionRoot); err != nil {
				return toolFailure("%v", err)
			}
			ro, err := readOnlyStore()
			if err != nil {
				return toolFailure("%v", err)
			}
			if !ro.isInstalled(v) {
				return toolFailure("Go %s is not installed; call go_dist_install first", v)
			}
			defer c.server.markInUse(v)()
			goroot := filepath.Join(ro.versions, v)
			return runGo(ctx, c, filepath.Join(goroot, "bin", "go"), a.Args, dir,
				execEnvironment(os.Environ(), versionPath(goroot, pathEnv), goroot), timeout)
		},
	}
}

// runGo runs the go binary with the arguments, captured and bounded, in its own
// process group so that a cancellation, a timeout, or the end of the server stops
// go and everything it started.
func runGo(ctx context.Context, c *mcpCall, goBin string, args []string, dir string, env []string, timeout time.Duration) toolOutput {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stdout, stderr := &cappedBuffer{max: mcpOutputCap}, &cappedBuffer{max: mcpOutputCap}
	cmd := exec.CommandContext(runCtx, goBin, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdin = nil // /dev/null: never the protocol's standard input
	// The command writes to pipes that this function reads itself, so that Wait
	// returns when the command exits even if a child it started still holds them.
	outR, outW, err := os.Pipe()
	if err != nil {
		return toolFailure("could not create a pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return toolFailure("could not create a pipe: %v", err)
	}
	cmd.Stdout, cmd.Stderr = outW, errW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	setParentDeath(cmd.SysProcAttr)
	var killMu sync.Mutex
	var killTimer *time.Timer
	cmd.Cancel = func() error {
		pid := cmd.Process.Pid
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		killMu.Lock()
		killTimer = time.AfterFunc(mcpKillGrace, func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
		killMu.Unlock()
		return nil
	}

	if parentDeathSupported {
		// Pdeathsig is tied to the thread that started the command, and the Go
		// runtime may retire a thread, so stay on this one until the command ends.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}
	started := time.Now()
	if err := cmd.Start(); err != nil {
		for _, f := range []*os.File{outR, outW, errR, errW} {
			f.Close()
		}
		return toolFailure("could not start %s: %v", goBin, err)
	}
	outW.Close() // the command holds the write ends now
	errW.Close()
	var readers sync.WaitGroup
	readers.Add(2)
	go func() { defer readers.Done(); io.Copy(stdout, outR) }()
	go func() { defer readers.Done(); io.Copy(stderr, errR) }()
	if c.progress != nil {
		stopBeat := make(chan struct{})
		defer close(stopBeat)
		go func() {
			tick := time.NewTicker(10 * time.Second)
			defer tick.Stop()
			for {
				select {
				case <-tick.C:
					c.progress(time.Since(started).Seconds(), fmt.Sprintf("running for %d seconds", int(time.Since(started).Seconds())))
				case <-stopBeat:
					return
				}
			}
		}()
	}
	waitErr := cmd.Wait()
	killMu.Lock()
	if killTimer != nil {
		killTimer.Stop()
	}
	killMu.Unlock()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // nothing the command started may outlive it
	drained := make(chan struct{})
	go func() { readers.Wait(); close(drained) }()
	select {
	case <-drained:
	case <-time.After(2 * time.Second): // something outside the group still holds the pipes
		outR.Close()
		errR.Close()
		<-drained
	}
	outR.Close()
	errR.Close()

	timedOut := errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	exitCode := -1
	var signal any
	if ps := cmd.ProcessState; ps != nil {
		exitCode = ps.ExitCode()
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			signal = ws.Signal().String()
		}
	}
	failed := waitErr != nil || timedOut || exitCode != 0
	return toolOutput{
		Data: map[string]any{
			"exit_code": exitCode, "signal": signal,
			"stdout": stdout.buf.String(), "stderr": stderr.buf.String(),
			"truncated": stdout.truncated || stderr.truncated, "timed_out": timedOut,
			"duration_ms": time.Since(started).Milliseconds(),
		},
		IsError: failed,
	}
}

// versionArg decodes the one argument of go_dist_use and go_dist_uninstall and
// validates it as the CLI does.
func versionArg(c *mcpCall) (string, *toolOutput) {
	var a struct {
		Version string `json:"version"`
	}
	if err := c.decodeArgs(&a); err != nil {
		out := toolFailure("invalid arguments: %v", err)
		return "", &out
	}
	if a.Version == "" {
		out := toolFailure("invalid arguments: version is required")
		return "", &out
	}
	v, err := parseVersion(a.Version)
	if err != nil {
		out := toolFailure("%v", err)
		return "", &out
	}
	return v, nil
}

func toolUse() *mcpTool {
	return &mcpTool{
		name: "go_dist_use",
		description: "Make an installed Go version the machine-wide default for ordinary `go` commands. " +
			"This changes shared state for everyone using this machine's go-dist, which is why it is off unless the server was started with `--enable use`; " +
			"prefer go_dist_go, which runs a version without changing the default.",
		schema: objectSchema([]string{"version"}, map[string]any{
			"version": map[string]any{"type": "string", "description": "An installed Go version such as 1.26.2."},
		}),
		destructive: true, idempotent: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			v, bad := versionArg(c)
			if bad != nil {
				return *bad
			}
			warn := c.server.log
			if warn == nil {
				warn = io.Discard
			}
			s, err := newStoreContext(ctx, warn)
			if err != nil {
				return toolFailure("%v", err)
			}
			previous := s.installedDefault()
			if err := s.use(v); err != nil {
				return toolFailure("%v", err)
			}
			return toolOutput{Data: map[string]any{"version": v, "default": v, "previous_default": nullable(previous)}}
		},
	}
}

func toolUninstall() *mcpTool {
	return &mcpTool{
		name: "go_dist_uninstall",
		description: "Remove an installed Go version. If it was the default, the newest stable version that remains becomes the default. " +
			"This deletes files and changes shared state, which is why it is off unless the server was started with `--enable uninstall`. " +
			"A version that a go_dist_go call from this server is running is refused. A version that is not installed is reported, not an error.",
		schema: objectSchema([]string{"version"}, map[string]any{
			"version": map[string]any{"type": "string", "description": "An installed Go version such as 1.25.0."},
		}),
		destructive: true, idempotent: true,
		handler: func(ctx context.Context, c *mcpCall) toolOutput {
			v, bad := versionArg(c)
			if bad != nil {
				return *bad
			}
			if c.server.versionInUse(v) {
				return toolFailure("Go %s is in use by a running go_dist_go call; wait for it to finish or cancel it", v)
			}
			warn := c.server.log
			if warn == nil {
				warn = io.Discard
			}
			s, err := newStoreContext(ctx, warn)
			if err != nil {
				return toolFailure("%v", err)
			}
			res, err := s.uninstall(v)
			if errors.Is(err, errNotInstalled) {
				return toolOutput{Data: map[string]any{"version": v, "removed": false, "note": "not installed; nothing to remove"}}
			}
			data := map[string]any{
				"version": res.Version, "removed": res.Removed, "was_default": res.WasDefault,
				"new_default": nullable(res.NewDefault), "incomplete": res.Incomplete,
			}
			if err != nil {
				data["error"] = err.Error()
				return toolOutput{Data: data, IsError: true}
			}
			return toolOutput{Data: data}
		},
	}
}
