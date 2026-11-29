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
	"net/http"
	"os"
	"strings"
	"testing"
)

func statusOf(t *testing.T, args ...string) (int, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := run(args, &out, &errOut, "/usr/bin")
	return exitStatus(err), err
}

func TestUsageErrorsAndInvalidArgumentsExitTwo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	for _, args := range [][]string{
		{"use"}, {"use", "1.2.3", "1.2.4"}, {"use", "../x"}, {"use", "1.26"}, {"install", "--bogus"}, {"install", "a", "b"},
		{"install", ".hidden"}, {"uninstall"}, {"uninstall", "--all"}, {"uninstall", ".hidden"}, {"list", "--bogus"}, {"list", "extra"},
		{"version", "extra"}, {"init", "a", "b"}, {"init", "tcsh"}, {"help", "a", "b"}, {"help", "frobnicate"}, {"frobnicate"},
	} {
		if code, err := statusOf(t, args...); code != statusUsage || err == nil {
			t.Errorf("run(%v): status %d, err %v; want %d", args, code, err, statusUsage)
		}
	}
}

func TestAVersionThatIsNotInstalledExitsThree(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	code, err := statusOf(t, "use", "1.2.3")
	if code != statusNotInstalled || err == nil || err.Error() != "Go 1.2.3 is not installed" {
		t.Fatalf("status %d, err %v", code, err)
	}
}

func TestNetworkFailuresExitFour(t *testing.T) {
	boom := errors.New("connection refused")
	for name, transport := range map[string]roundTripFunc{
		"transport error": func(*http.Request) (*http.Response, error) { return nil, boom },
		"http error": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 503, Status: "503 Service Unavailable", Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		},
	} {
		s := fakeReleaseStore(t, "1.88.7")
		s.httpClient = &http.Client{Transport: transport}
		for _, call := range []struct {
			name string
			f    func() error
		}{
			{"latest", func() error { _, err := s.latest(); return err }},
			{"install", func() error { _, err := s.install("1.88.7"); return err }},
		} {
			if err := call.f(); exitStatus(err) != statusUnavailable {
				t.Errorf("%s %s: status %d, err %v; want %d", name, call.name, exitStatus(err), err, statusUnavailable)
			}
		}
	}
}

func TestADownloadThatFailsMidwayExitsFour(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	if _, err := s.releaseList(); err != nil { // fetch the list while the network works
		t.Fatal(err)
	}
	inner := s.httpClient.Transport
	s.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp, err := inner.RoundTrip(r)
		if err == nil && strings.HasSuffix(r.URL.Path, ".tar.gz") {
			resp.Body = io.NopCloser(io.MultiReader(strings.NewReader("partial"), errReader{errors.New("connection reset")}))
		}
		return resp, err
	})}
	if _, err := s.install("1.88.7"); exitStatus(err) != statusUnavailable {
		t.Fatalf("status %d, err %v", exitStatus(err), err)
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestAReleaseThatDoesNotExistExitsSix(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	if _, err := s.install("1.99.0"); exitStatus(err) != statusNoRelease || !strings.Contains(err.Error(), "is unavailable for") {
		t.Fatalf("missing version: status %d, err %v", exitStatus(err), err)
	}
	none, _ := fakeFeed(t, feedEntry{version: "1.88.7", noPlatformFiles: true})
	if _, err := none.install("1.88.7"); exitStatus(err) != statusNoRelease {
		t.Fatalf("no archive for this platform: status %d, err %v", exitStatus(err), err)
	}
	if _, err := none.latest(); exitStatus(err) != statusNoRelease {
		t.Fatalf("no stable release: status %d, err %v", exitStatus(err), err)
	}
}

func TestAChecksumMismatchStaysAtOne(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.7")
	if _, err := s.releaseList(); err != nil {
		t.Fatal(err)
	}
	s.releases[0].Files[0].SHA256 = strings.Repeat("0", 64)
	_, err := s.install("1.88.7")
	if err == nil || exitStatus(err) != statusFailure || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("status %d, err %v", exitStatus(err), err)
	}
}

func TestExecuteMapsStatuses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{nil, 0}, {errors.New("plain"), 1}, {usageError("usage: x"), 2}, {withStatus(statusNotInstalled, errors.New("x")), 3},
		{unavailable(errors.New("x")), 4}, {withStatus(statusProblem, errors.New("x")), 5}, {withStatus(statusNoRelease, errors.New("x")), 6},
		{withStatus(statusExecFailure, withStatus(statusNotInstalled, errors.New("x"))), 125}, // the outermost status wins
	} {
		var errOut bytes.Buffer
		sigs := make(chan os.Signal)
		close(sigs)
		if code := execute(func(context.Context) error { return tc.err }, &errOut, sigs, func(int) {}); code != tc.want {
			t.Errorf("error %v: status %d, want %d", tc.err, code, tc.want)
		}
	}
}

func TestACancellationStaysBareSoASignalIsReportedAsInterrupted(t *testing.T) {
	if got := unavailable(context.Canceled); got != context.Canceled {
		t.Fatalf("unavailable(Canceled) = %v, want the bare context.Canceled", got)
	}
	if unavailable(nil) != nil {
		t.Fatal("unavailable(nil) must be nil")
	}
}

func TestStatusesDoNotChangeMessages(t *testing.T) {
	err := usageError("usage: go-dist use <version>")
	if err.Error() != "usage: go-dist use <version>" || !errors.Is(err, err) {
		t.Fatalf("message changed: %q", err)
	}
	if got := withStatus(statusNotInstalled, errors.New("Go 1.2.3 is not installed")).Error(); got != "Go 1.2.3 is not installed" {
		t.Fatalf("message changed: %q", got)
	}
}

func TestADownloadThatCannotStartExitsFour(t *testing.T) {
	for name, fail := range map[string]func(*http.Request) (*http.Response, error){
		"transport error": func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") },
		"http error": func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 503, Status: "503 Service Unavailable", Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		},
	} {
		s := fakeReleaseStore(t, "1.88.7")
		if _, err := s.releaseList(); err != nil { // the list loads; only the archive fails
			t.Fatal(err)
		}
		inner := s.httpClient.Transport
		s.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, ".tar.gz") {
				return fail(r)
			}
			return inner.RoundTrip(r)
		})}
		if _, err := s.install("1.88.7"); exitStatus(err) != statusUnavailable {
			t.Errorf("%s: status %d, err %v; want %d", name, exitStatus(err), err, statusUnavailable)
		}
	}
}

func TestHTTPStatusesAreClassifiedByWhetherRetryHelps(t *testing.T) {
	for _, tc := range []struct {
		code int
		want int
	}{
		{500, statusUnavailable}, {502, statusUnavailable}, {503, statusUnavailable}, {408, statusUnavailable}, {429, statusUnavailable},
		{404, statusNoRelease}, {410, statusNoRelease}, {400, statusFailure}, {401, statusFailure}, {403, statusFailure},
	} {
		code := tc.code
		fail := func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: code, Status: fmt.Sprintf("%d x", code), Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		// the release list
		s := fakeReleaseStore(t, "1.88.7")
		s.httpClient = &http.Client{Transport: roundTripFunc(fail)}
		if _, err := s.latest(); exitStatus(err) != tc.want {
			t.Errorf("release list %d: status %d, want %d (%v)", code, exitStatus(err), tc.want, err)
		}
		// the archive
		s = fakeReleaseStore(t, "1.88.7")
		if _, err := s.releaseList(); err != nil {
			t.Fatal(err)
		}
		inner := s.httpClient.Transport
		s.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, ".tar.gz") {
				return fail(r)
			}
			return inner.RoundTrip(r)
		})}
		if _, err := s.install("1.88.7"); exitStatus(err) != tc.want {
			t.Errorf("archive %d: status %d, want %d (%v)", code, exitStatus(err), tc.want, err)
		}
	}
}

func TestAnAlreadyClassifiedErrorKeepsItsStatus(t *testing.T) {
	inner := withStatus(statusNoRelease, errors.New("x"))
	if exitStatus(unavailable(inner)) != statusNoRelease {
		t.Fatal("unavailable must not override an existing classification")
	}
}
