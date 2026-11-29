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
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestSignalExitCodes(t *testing.T) {
	if got := signalExitCode(syscall.SIGINT); got != 130 {
		t.Errorf("SIGINT = %d, want 130", got)
	}
	if got := signalExitCode(syscall.SIGTERM); got != 143 {
		t.Errorf("SIGTERM = %d, want 143", got)
	}
}

func TestExecuteWithoutSignalKeepsExitStatuses(t *testing.T) {
	var errOut bytes.Buffer
	sigs := make(chan os.Signal, 2)
	if code := execute(func(context.Context) error { return nil }, &errOut, sigs, func(int) {}); code != 0 {
		t.Fatalf("success exit = %d", code)
	}
	code := execute(func(context.Context) error { return errors.New("boom") }, &errOut, sigs, func(int) {})
	if code != 1 || errOut.String() != "go-dist: boom\n" {
		t.Fatalf("failure exit = %d, stderr %q", code, errOut.String())
	}
}

// signalWhenStarted delivers sig once the command is running.
func signalWhenStarted(sigs chan os.Signal, started <-chan struct{}, sig os.Signal) {
	go func() {
		<-started
		sigs <- sig
	}()
}

func TestSignalCancelsTheCommandAndMapsToExitCode(t *testing.T) {
	for _, tc := range []struct {
		sig  os.Signal
		code int
	}{{syscall.SIGINT, 130}, {syscall.SIGTERM, 143}} {
		started := make(chan struct{})
		sigs := make(chan os.Signal, 2)
		signalWhenStarted(sigs, started, tc.sig)
		var errOut bytes.Buffer
		code := execute(func(ctx context.Context) error {
			close(started)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
				return errors.New("never cancelled")
			}
		}, &errOut, sigs, func(int) {})
		if code != tc.code || errOut.String() != "go-dist: interrupted\n" {
			t.Errorf("%v: exit = %d, stderr %q", tc.sig, code, errOut.String())
		}
	}
}

func TestSignalAfterTheWorkIsDoneReportsItCompleted(t *testing.T) {
	// A command that ignores the context (the commit step) finishes, and the
	// real outcome is reported, with the signal's exit code.
	started := make(chan struct{})
	sigs := make(chan os.Signal, 2)
	signalWhenStarted(sigs, started, syscall.SIGTERM)
	var errOut bytes.Buffer
	code := execute(func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return nil
	}, &errOut, sigs, func(int) {})
	if code != 143 || !strings.Contains(errOut.String(), "completed") || strings.Contains(errOut.String(), "go-dist: interrupted\n") {
		t.Fatalf("exit = %d, stderr %q", code, errOut.String())
	}
}

func TestSecondSignalExitsImmediately(t *testing.T) {
	started := make(chan struct{})
	sigs := make(chan os.Signal, 2)
	var exited atomic.Int32
	release := make(chan struct{})
	go func() {
		<-started
		sigs <- syscall.SIGINT
		sigs <- syscall.SIGINT
	}()
	done := make(chan int, 1)
	go func() {
		done <- execute(func(ctx context.Context) error {
			close(started)
			<-release // a stuck cleanup that the first signal cannot end
			return ctx.Err()
		}, &bytes.Buffer{}, sigs, func(code int) { exited.Store(int32(code)); close(release) })
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a second signal did not exit")
	}
	if exited.Load() != 130 {
		t.Fatalf("exit called with %d, want 130", exited.Load())
	}
}

func TestSignalCancelsARunningInstallAndCleansUp(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	body := tarGz(t, map[string]string{"go/bin/go": "x"})
	serveArchive(s, "1.88.7", body)
	started := make(chan struct{})
	sigs := make(chan os.Signal, 2)
	signalWhenStarted(sigs, started, syscall.SIGTERM)
	// A stalled download that ends only when the request is cancelled.
	s.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	var errOut bytes.Buffer
	code := execute(func(ctx context.Context) error {
		s.ctx = ctx
		_, err := s.install("1.88.7")
		return err
	}, &errOut, sigs, func(int) {})
	if code != 143 || errOut.String() != "go-dist: interrupted\n" {
		t.Fatalf("exit = %d, stderr %q", code, errOut.String())
	}
	assertNoScratch(t, s)
	if s.isInstalled("1.88.7") {
		t.Fatal("an interrupted install left a version behind")
	}
}

func TestWrappedCancellationIsReportedAsAnError(t *testing.T) {
	// Only a bare context.Canceled means "interrupted"; a cancellation wrapped by
	// a failing step keeps its message.
	started := make(chan struct{})
	sigs := make(chan os.Signal, 2)
	signalWhenStarted(sigs, started, syscall.SIGINT)
	var errOut bytes.Buffer
	code := execute(func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return fmt.Errorf("downloading: %w", ctx.Err())
	}, &errOut, sigs, func(int) {})
	if code != 130 || errOut.String() != "go-dist: downloading: context canceled\n" {
		t.Fatalf("exit = %d, stderr %q", code, errOut.String())
	}
}
