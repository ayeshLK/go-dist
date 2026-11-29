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
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	lockPollInterval = 100 * time.Millisecond
	lockNoticeAfter  = 2 * time.Second
	lockTimeout      = 60 * time.Second
)

func (s *store) lockPath() string { return filepath.Join(s.root, "lock") }

// lockTimes returns the polling interval, notice delay, and timeout, using the
// store's overrides (set by tests) when present.
func (s *store) lockTimes() (poll, notice, timeout time.Duration) {
	poll, notice, timeout = lockPollInterval, lockNoticeAfter, lockTimeout
	if s.lockPoll > 0 {
		poll = s.lockPoll
	}
	if s.lockNotice > 0 {
		notice = s.lockNotice
	}
	if s.lockWait > 0 {
		timeout = s.lockWait
	}
	return
}

// lock takes the advisory lock that serializes commands changing the installed
// state, and returns the function that releases it. The lock is taken once per
// command, by its outermost step: flock conflicts between separately opened
// descriptors even inside one process, so a nested acquire would wait on itself.
// Internal steps therefore run in lock-held form and never call lock.
//
// The kernel drops the lock if the holder dies, so it cannot go stale. It is
// acquired by polling a non-blocking flock so that the wait can stop for a
// signal and for the timeout. The first attempt is made even when the context is
// already cancelled: only waiting is interruptible, never a step that can
// proceed at once. The file is opened with os.OpenFile, which sets close-on-exec,
// so child processes (project mode runs go env) never inherit the descriptor
// and keep the lock held after this process lets go.
func (s *store) lock() (release func(), err error) {
	if s.lockHeld {
		return nil, errors.New("internal error: the lock is already held by this command")
	}
	f, err := os.OpenFile(s.lockPath(), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	try := func() (bool, error) {
		for {
			err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
			switch {
			case err == nil:
				return true, nil
			case errors.Is(err, syscall.EINTR):
				continue
			case errors.Is(err, syscall.EWOULDBLOCK):
				return false, nil
			default:
				return false, err
			}
		}
	}
	held := func() func() {
		s.lockHeld = true
		return func() {
			s.lockHeld = false
			_ = syscall.Flock(fd, syscall.LOCK_UN)
			_ = f.Close()
		}
	}
	ok, err := try()
	if err != nil {
		f.Close()
		return nil, err
	}
	if ok {
		return held(), nil
	}
	poll, notice, timeout := s.lockTimes()
	notify := s.notice
	if notify == nil {
		notify = os.Stderr
	}
	start := time.Now()
	noticed := false
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		select {
		case <-s.context().Done():
			f.Close()
			return nil, s.context().Err()
		case <-ticker.C:
		}
		if ok, err = try(); err != nil {
			f.Close()
			return nil, err
		}
		if ok {
			return held(), nil
		}
		waited := time.Since(start)
		if !noticed && waited >= notice {
			noticed = true
			printNotice(notify)
		}
		if waited >= timeout {
			f.Close()
			return nil, fmt.Errorf("timed out after %ds waiting for another go-dist command (lock %s)", int(timeout.Seconds()), s.lockPath())
		}
	}
}

func printNotice(w io.Writer) { fmt.Fprintln(w, "waiting for another go-dist command…") }
