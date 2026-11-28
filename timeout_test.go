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
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNewTransportFailsFastAndKeepsProxySettings(t *testing.T) {
	tr := newTransport()
	if tr.TLSHandshakeTimeout != 10*time.Second || tr.ResponseHeaderTimeout != 15*time.Second {
		t.Fatalf("TLS %v, headers %v", tr.TLSHandshakeTimeout, tr.ResponseHeaderTimeout)
	}
	if tr.DialContext == nil {
		t.Fatal("the connection attempt must have a timeout")
	}
	if tr.Proxy == nil {
		t.Fatal("proxy settings from the environment must be preserved")
	}
	if http.DefaultTransport.(*http.Transport) == tr {
		t.Fatal("the shared default transport must not be modified")
	}
}

func TestDefaultClientUsesTheLimitedTransportAndKeepsTheLongArchiveTimeout(t *testing.T) {
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := s.client()
	if c.Timeout != 10*time.Minute {
		t.Fatalf("archive downloads need the long client timeout, got %v", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr.ResponseHeaderTimeout != 15*time.Second {
		t.Fatalf("transport = %#v", c.Transport)
	}
	if s.client() != c {
		t.Fatal("the client should be created once")
	}
}

// storeWith returns a store whose HTTP transport is the given function.
func storeWith(t *testing.T, rt roundTripFunc) *store {
	t.Helper()
	s, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.releasesURL = "https://releases.invalid/releases"
	s.httpClient = &http.Client{Transport: rt}
	return s
}

func TestReleaseListFailsPromptlyWhenHeadersNeverArrive(t *testing.T) {
	s := storeWith(t, func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	start := time.Now()
	_, err := s.releaseListWithin(50 * time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("err = %v, want a deadline error", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	if s.releases != nil {
		t.Fatal("a failed fetch must not be remembered")
	}
}

// stallingBody delivers the start of a JSON array and then stops arriving.
type stallingBody struct {
	ctx  context.Context
	sent bool
}

func (b *stallingBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, "["), nil
	}
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}
func (b *stallingBody) Close() error { return nil }

func TestReleaseListDeadlineCoversTheBody(t *testing.T) {
	s := storeWith(t, func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: &stallingBody{ctx: req.Context()}, Request: req}, nil
	})
	start := time.Now()
	_, err := s.releaseListWithin(50 * time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("err = %v, want a deadline error from the stalled body", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

func okEmptyList(req *http.Request) *http.Response {
	return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader("[]")), Request: req}
}

func TestReleaseListDeadlineDependsOnTheCaller(t *testing.T) {
	var got time.Duration
	capture := func(req *http.Request) (*http.Response, error) {
		deadline, ok := req.Context().Deadline()
		if !ok {
			t.Error("the release-list request must have a deadline")
		}
		got = time.Until(deadline)
		return okEmptyList(req), nil
	}

	// The install paths allow a slow link two minutes.
	s := storeWith(t, capture)
	if _, err := s.releaseList(); err != nil {
		t.Fatal(err)
	}
	if got < 100*time.Second || got > 2*time.Minute {
		t.Fatalf("install-path deadline = %v, want about 2m", got)
	}

	// list is interactive and gives up after 30 seconds.
	s = storeWith(t, capture)
	if _, err := s.releaseListWithin(listReleaseTimeout); err != nil {
		t.Fatal(err)
	}
	if got < 25*time.Second || got > 30*time.Second {
		t.Fatalf("list deadline = %v, want about 30s", got)
	}
}

func TestArchiveDownloadsAreNotGivenTheReleaseListDeadline(t *testing.T) {
	s, stats := fakeFeed(t, feedEntry{version: "1.88.7"})
	inner := s.httpClient.Transport
	var listDeadline, archiveDeadline bool
	s.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		_, has := req.Context().Deadline()
		switch {
		case strings.HasSuffix(req.URL.Path, "/releases"):
			listDeadline = has
		case strings.HasSuffix(req.URL.Path, ".tar.gz"):
			archiveDeadline = has
		}
		return inner.RoundTrip(req)
	})
	mustInstall(t, s, "1.88.7")
	if !listDeadline {
		t.Error("the release-list request must carry a deadline")
	}
	if archiveDeadline {
		t.Error("the archive download must not be cut off by the release-list deadline")
	}
	if stats.archiveRequests != 1 {
		t.Fatalf("archives downloaded = %d", stats.archiveRequests)
	}
}

func TestReleaseListIsStillRequestedOncePerRun(t *testing.T) {
	s, stats := fakeFeed(t, feedEntry{version: "1.88.6"}, feedEntry{version: "1.88.7"})
	if _, err := s.releaseListWithin(listReleaseTimeout); err != nil {
		t.Fatal(err)
	}
	if _, err := s.releaseList(); err != nil {
		t.Fatal(err)
	}
	mustInstall(t, s, "1.88.7")
	if stats.listRequests != 1 {
		t.Fatalf("release list requested %d times, want 1", stats.listRequests)
	}
}
