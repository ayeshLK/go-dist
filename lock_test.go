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
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// twoStores returns two stores over one root, as two go-dist processes would be.
func twoStores(t *testing.T) (*store, *store) {
	t.Helper()
	a, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := newStoreAt(a.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*store{a, b} {
		s.lockPoll, s.lockNotice, s.lockWait = 5*time.Millisecond, 40*time.Millisecond, 2*time.Second
	}
	return a, b
}

func TestLockUncontendedIsImmediate(t *testing.T) {
	a, _ := twoStores(t)
	release, err := a.lock()
	if err != nil {
		t.Fatal(err)
	}
	release()
	release2, err := a.lock() // reusable after release
	if err != nil {
		t.Fatal(err)
	}
	release2()
}

func TestLockSecondWaitsThenProceedsWithNotice(t *testing.T) {
	a, b := twoStores(t)
	var notice bytes.Buffer
	b.notice = &notice
	release, err := a.lock()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		release()
	}()
	start := time.Now()
	release2, err := b.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release2()
	if time.Since(start) < 100*time.Millisecond {
		t.Fatal("the second command did not wait")
	}
	if notice.String() != "waiting for another go-dist command…\n" {
		t.Fatalf("notice = %q", notice.String())
	}
}

func TestLockNoNoticeWhenTheWaitIsShort(t *testing.T) {
	a, b := twoStores(t)
	b.lockNotice = time.Second
	var notice bytes.Buffer
	b.notice = &notice
	release, _ := a.lock()
	go func() { time.Sleep(30 * time.Millisecond); release() }()
	release2, err := b.lock()
	if err != nil {
		t.Fatal(err)
	}
	release2()
	if notice.Len() != 0 {
		t.Fatalf("unexpected notice %q", notice.String())
	}
}

func TestLockTimesOutWithTheSpecifiedError(t *testing.T) {
	a, b := twoStores(t)
	b.lockWait = 120 * time.Millisecond
	b.notice = &bytes.Buffer{}
	release, _ := a.lock()
	defer release()
	_, err := b.lock()
	if err == nil || !strings.Contains(err.Error(), "waiting for another go-dist command (lock "+b.lockPath()+")") || !strings.HasPrefix(err.Error(), "timed out after ") {
		t.Fatalf("err = %v", err)
	}
}

func TestLockTimeoutMessageNamesSixtySecondsByDefault(t *testing.T) {
	if lockTimeout != 60*time.Second || lockNoticeAfter != 2*time.Second || lockPollInterval != 100*time.Millisecond {
		t.Fatalf("defaults changed: %v %v %v", lockTimeout, lockNoticeAfter, lockPollInterval)
	}
}

func TestLockReleasedHolderFreesItAtOnce(t *testing.T) {
	a, b := twoStores(t)
	release, _ := a.lock()
	release()
	start := time.Now()
	release2, err := b.lock()
	if err != nil {
		t.Fatal(err)
	}
	release2()
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("a released lock was not free at once")
	}
}

func TestLockCancellingStopsTheWait(t *testing.T) {
	a, b := twoStores(t)
	ctx, cancel := context.WithCancel(context.Background())
	b.ctx = ctx
	release, _ := a.lock()
	defer release()
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := b.lock()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("cancelling did not stop the wait promptly")
	}
}

func TestLockFirstAttemptIgnoresACancelledContext(t *testing.T) {
	a, _ := twoStores(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.ctx = ctx
	release, err := a.lock()
	if err != nil {
		t.Fatalf("an uncontended lock must not fail for a cancelled context: %v", err)
	}
	release()
}

func TestLockRefusesNestedAcquisition(t *testing.T) {
	a, _ := twoStores(t)
	release, _ := a.lock()
	defer release()
	if _, err := a.lock(); err == nil || !strings.Contains(err.Error(), "already held") {
		t.Fatalf("err = %v", err)
	}
}

// TestLockHelperProcess is not a test: it is the body of a child process that
// takes the lock, starts a long-lived grandchild, and exits without releasing,
// the way a killed go-dist command would.
func TestLockHelperProcess(t *testing.T) {
	root := os.Getenv("GODIST_LOCK_HELPER_ROOT")
	if root == "" {
		t.Skip("helper process only")
	}
	s, err := newStoreAt(root)
	if err != nil {
		os.Exit(2)
	}
	if _, err := s.lock(); err != nil {
		os.Exit(3)
	}
	grandchild := exec.Command("sleep", "30")
	if err := grandchild.Start(); err != nil {
		os.Exit(4)
	}
	if err := os.WriteFile(os.Getenv("GODIST_LOCK_HELPER_PID"), []byte(strconv.Itoa(grandchild.Process.Pid)), 0600); err != nil {
		os.Exit(5)
	}
	os.Exit(0) // no release: only the kernel can free the lock
}

func TestLockDescriptorIsNotInheritedByChildren(t *testing.T) {
	_, b := twoStores(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	helper := exec.Command(os.Args[0], "-test.run=^TestLockHelperProcess$")
	helper.Env = append(os.Environ(), "GODIST_LOCK_HELPER_ROOT="+b.root, "GODIST_LOCK_HELPER_PID="+pidFile)
	if out, err := helper.CombinedOutput(); err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(raw))
	defer func() {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	}()
	// The holder is gone but its grandchild is still running. If the grandchild
	// had inherited the descriptor, the lock would still be held.
	b.lockWait = 300 * time.Millisecond
	release, err := b.lock()
	if err != nil {
		t.Fatalf("a child process kept the lock held after its parent died: %v", err)
	}
	release()
}

func TestLockFileAndScratchPermissions(t *testing.T) {
	a, _ := twoStores(t)
	release, _ := a.lock()
	defer release()
	fi, err := os.Stat(a.lockPath())
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("lock mode = %v, want 0600", fi.Mode().Perm())
	}
}

// sibling returns a second store over the same root, sharing the first one's
// feed, as another go-dist process would.
func sibling(t *testing.T, s *store) *store {
	t.Helper()
	o, err := newStoreAt(s.root)
	if err != nil {
		t.Fatal(err)
	}
	o.releasesURL, o.downloadBase, o.httpClient = s.releasesURL, s.downloadBase, s.httpClient
	return o
}

func TestConcurrentInstallsOfOneVersionLeaveOneInstallAndOneAlreadyInstalled(t *testing.T) {
	a := fakeReleaseStore(t, "1.88.7")
	b := sibling(t, a)
	// Hold both archive downloads until both commands have asked for theirs, so
	// both stage the version before either commits.
	inner := a.httpClient.Transport
	arrived := make(chan struct{}, 2)
	gate := make(chan struct{})
	gated := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, ".tar.gz") {
			arrived <- struct{}{}
			<-gate
		}
		return inner.RoundTrip(req)
	})}
	a.httpClient, b.httpClient = gated, gated
	go func() {
		<-arrived
		<-arrived
		close(gate)
	}()
	errs := make(chan error, 2)
	for _, s := range []*store{a, b} {
		go func() { _, err := s.install("1.88.7"); errs <- err }()
	}
	var ok, already int
	for i := 0; i < 2; i++ {
		switch err := <-errs; {
		case err == nil:
			ok++
		case errors.Is(err, errAlreadyInstalled):
			already++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || already != 1 {
		t.Fatalf("ok=%d already=%d, want 1 and 1", ok, already)
	}
	if got, err := os.ReadFile(filepath.Join(a.versions, "1.88.7", "bin", "go")); err != nil || string(got) != "fake go 1.88.7" {
		t.Fatalf("installation is not intact: %q, %v", got, err)
	}
	if a.active() != "1.88.7" {
		t.Fatalf("active = %q", a.active())
	}
	assertNoScratch(t, a)
}

func TestConcurrentUseAndUninstallEndInAValidState(t *testing.T) {
	for i := 0; i < 20; i++ {
		a := installedStore(t, "1.26.2", "1.26.2", "1.25.0")
		b := sibling(t, a)
		done := make(chan struct{}, 2)
		go func() { _ = a.use("1.25.0"); done <- struct{}{} }()
		go func() { _, _ = b.uninstall("1.25.0"); done <- struct{}{} }()
		<-done
		<-done
		// The default is a valid installed version or absent; links never dangle.
		active := a.active()
		if active != "" && !a.isInstalled(active) {
			t.Fatalf("run %d: default %q is not installed", i, active)
		}
		if active != "" {
			if got, err := os.ReadFile(filepath.Join(a.bin, "go")); err != nil || string(got) != "stub "+active {
				t.Fatalf("run %d: bin/go = %q, %v (default %q)", i, got, err, active)
			}
		}
		if a.isInstalled("1.25.0") {
			t.Fatalf("run %d: uninstalled version is still installed", i)
		}
		if exists(filepath.Join(a.bin, "go1.25.0")) {
			if _, err := os.Stat(filepath.Join(a.bin, "go1.25.0")); err == nil {
				t.Fatalf("run %d: go1.25.0 resolves although the version was removed", i)
			}
		}
		for _, link := range []string{a.activePath(), filepath.Join(a.bin, "go")} {
			if _, err := os.Lstat(link); err == nil {
				if _, err := os.Stat(link); err != nil {
					t.Fatalf("run %d: dangling link %s", i, link)
				}
			}
		}
	}
}

func TestListNeverWaitsForTheLock(t *testing.T) {
	a := installedStore(t, "1.26.2", "1.26.2")
	b := sibling(t, a)
	release, err := a.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	done := make(chan error, 1)
	go func() {
		_, _, err := runList(t, b, true)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("list waited for the lock")
	}
}

func TestInstallAndUninstallWithFallbackNeverWaitOnThemselves(t *testing.T) {
	// A nested acquisition would wait on itself until the timeout. A short
	// timeout and a notice buffer make that visible as a failure here.
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	var notice bytes.Buffer
	s.notice = &notice
	s.lockPoll, s.lockNotice, s.lockWait = 5*time.Millisecond, 20*time.Millisecond, 300*time.Millisecond
	mustInstall(t, s, "1.88.6")
	mustInstall(t, s, "1.88.7")
	res, err := s.uninstall("1.88.7") // the default, so 1.88.6 is activated through the same lock
	if err != nil || res.NewDefault != "1.88.6" || s.active() != "1.88.6" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if _, err := s.provision("1.88.7"); err != nil {
		t.Fatal(err)
	}
	if notice.Len() != 0 {
		t.Fatalf("a command waited on itself: %q", notice.String())
	}
}
