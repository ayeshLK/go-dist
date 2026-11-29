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
	"errors"
	"fmt"
)

// The exit statuses of go-dist commands other than exec (see "go-dist help").
const (
	statusFailure       = 1   // any failure not listed below, including a checksum mismatch
	statusUsage         = 2   // a usage error or an invalid argument
	statusNotInstalled  = 3   // a requested version is not installed
	statusUnavailable   = 4   // a network resource is unreachable; may succeed on retry
	statusProblem       = 5   // go-dist status found a problem
	statusNoRelease     = 6   // the release does not exist or has no archive for this platform
	statusExecFailure   = 125 // exec: a failure that originates in go-dist
	statusNotExecutable = 126 // exec: the command was found but cannot be run
	statusNotFound      = 127 // exec: the command was not found
)

// statusError carries an exit status with an error without changing its message.
type statusError struct {
	code int
	err  error
}

func (e *statusError) Error() string { return e.err.Error() }
func (e *statusError) Unwrap() error { return e.err }

// withStatus gives err an exit status. The outermost status wins, so a caller
// can override one set deeper down (exec does, with 125).
func withStatus(code int, err error) error {
	if err == nil {
		return nil
	}
	return &statusError{code: code, err: err}
}

// usageError is a usage error or an invalid argument: status 2.
func usageError(msg string) error { return withStatus(statusUsage, errors.New(msg)) }

// usageErrorf is usageError with a format.
func usageErrorf(format string, args ...any) error {
	return withStatus(statusUsage, fmt.Errorf(format, args...))
}

// unavailable marks a network failure (status 4), except a cancellation, which
// must stay a bare context.Canceled so a signal is reported as "interrupted".
func unavailable(err error) error {
	if err == nil || err == context.Canceled {
		return err
	}
	var se *statusError
	if errors.As(err, &se) {
		return err // already classified, for example an HTTP status that will not succeed on retry
	}
	return withStatus(statusUnavailable, err)
}

// exitStatus is the exit status an error maps to: its own, or 1.
func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	var se *statusError
	if errors.As(err, &se) {
		return se.code
	}
	return statusFailure
}

// httpFailure classifies an unexpected HTTP status: a server error, a timeout, or
// rate limiting may succeed on retry (4); a missing resource will not (6); any
// other client error is a plain failure (1).
func httpFailure(code int, err error) error {
	switch {
	case code >= 500 || code == 408 || code == 429:
		return withStatus(statusUnavailable, err)
	case code == 404 || code == 410:
		return withStatus(statusNoRelease, err)
	}
	return withStatus(statusFailure, err)
}
