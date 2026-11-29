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

//go:build linux

package main

import "syscall"

// setParentDeath asks the kernel to kill the go process if the server dies without
// cleaning up (for example from SIGKILL), which a process group cannot do. It
// reaches only the process the server started: what go started is reparented and
// can run on. The
// signal is tied to the parent thread, so the caller keeps its goroutine on one
// thread until the command exits (see runGo).
func setParentDeath(attr *syscall.SysProcAttr) { attr.Pdeathsig = syscall.SIGKILL }

// parentDeathSupported reports whether setParentDeath does anything here.
const parentDeathSupported = true
