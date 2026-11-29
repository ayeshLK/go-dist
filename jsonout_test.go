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
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// decodeOnly decodes stdout as exactly one JSON object into v and fails if
// anything else is on it.
func decodeOnly(t *testing.T, stdout string, v any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stdout))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("standard output is not one JSON object: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("standard output holds more than one JSON value:\n%s", stdout)
	}
	if rest := strings.TrimSpace(stdout[dec.InputOffset():]); rest != "" {
		t.Fatalf("standard output has text after the object: %q", rest)
	}
}

func TestVersionJSON(t *testing.T) {
	old := cliVersion
	defer func() { cliVersion = old }()
	cliVersion = "9.8.7"
	var out, errOut bytes.Buffer
	if err := run([]string{"version", "--json"}, &out, &errOut, "/bin"); err != nil || errOut.Len() != 0 {
		t.Fatalf("err = %v, stderr = %q", err, errOut.String())
	}
	var got versionJSON
	decodeOnly(t, out.String(), &got)
	if got.Schema != jsonSchema || got.Version != "9.8.7" {
		t.Fatalf("got %+v", got)
	}
	var text bytes.Buffer
	_ = run([]string{"version"}, &text, &errOut, "/bin")
	if strings.TrimSpace(text.String()) != "go-dist "+got.Version {
		t.Fatalf("text %q and JSON %q disagree", text.String(), got.Version)
	}
}

func TestListJSONOffline(t *testing.T) {
	s := installedStore(t, "1.26.2", "1.25.0", "1.26.2")
	var out, errOut bytes.Buffer
	if err := listCommandOpts(s, true, true, &out, &errOut); err != nil || errOut.Len() != 0 {
		t.Fatalf("err = %v, stderr = %q", err, errOut.String())
	}
	var got listJSON
	decodeOnly(t, out.String(), &got)
	if got.Schema != jsonSchema || got.Default == nil || *got.Default != "1.26.2" || got.AvailableStatus != "offline" {
		t.Fatalf("got %+v", got)
	}
	if strings.Join(got.Installed, " ") != "1.26.2 1.25.0" || got.Latest != nil || got.Available != nil {
		t.Fatalf("got %+v", got)
	}
	var text bytes.Buffer
	_ = listCommandOpts(s, true, false, &text, &errOut)
	for _, v := range got.Installed {
		if !strings.Contains(text.String(), "go"+v) {
			t.Errorf("text form lacks %s:\n%s", v, text.String())
		}
	}
	if !strings.Contains(text.String(), "* go"+*got.Default) {
		t.Errorf("text form does not mark the default %s:\n%s", *got.Default, text.String())
	}
}

func TestListJSONWithNoDefaultAndNothingInstalled(t *testing.T) {
	s := fakeReleaseStore(t)
	var out, errOut bytes.Buffer
	if err := listCommandOpts(s, true, true, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"default": null`) || !strings.Contains(out.String(), `"installed": []`) {
		t.Fatalf("an empty home must print null default and an empty array:\n%s", out.String())
	}
}

func TestListJSONWithReleases(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6", "1.88.7")
	mustInstall(t, s, "1.88.6")
	var out, errOut bytes.Buffer
	if err := listCommandOpts(s, false, true, &out, &errOut); err != nil || errOut.Len() != 0 {
		t.Fatalf("err = %v, stderr = %q", err, errOut.String())
	}
	var got listJSON
	decodeOnly(t, out.String(), &got)
	if got.AvailableStatus != "ok" || got.Latest == nil || *got.Latest != "1.88.7" {
		t.Fatalf("got %+v", got)
	}
	if strings.Join(got.Available, " ") != "1.88.7" {
		t.Fatalf("available = %v; want only the version that is not installed", got.Available)
	}
}

func TestListJSONWhenTheReleaseListIsUnreachable(t *testing.T) {
	s := fakeReleaseStore(t, "1.88.6")
	mustInstall(t, s, "1.88.6")
	s.releases = nil // forget the list the install fetched
	s.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") })}
	var out, errOut bytes.Buffer
	if err := listCommandOpts(s, false, true, &out, &errOut); err != nil {
		t.Fatalf("an unreachable release list must not fail the command: %v", err)
	}
	var got listJSON
	decodeOnly(t, out.String(), &got)
	if got.AvailableStatus != "unreachable" || got.Available != nil || got.Latest != nil || len(got.Installed) != 1 {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(errOut.String(), "warning: could not fetch the available releases") || strings.Contains(out.String(), "warning") {
		t.Fatalf("the warning belongs on standard error only:\nstdout %q\nstderr %q", out.String(), errOut.String())
	}
}

func TestJSONFlagIsOnlyForTheReportingCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GODIST_HOME", "")
	for _, args := range [][]string{{"use", "--json"}, {"uninstall", "--json"}, {"version", "--json", "x"}, {"list", "--json", "x"}} {
		var out, errOut bytes.Buffer
		if err := run(args, &out, &errOut, "/bin"); err == nil || exitStatus(err) != statusUsage || out.Len() != 0 {
			t.Errorf("run(%v): err = %v, stdout = %q", args, err, out.String())
		}
	}
}

func TestTheSchemaNumberIsPinned(t *testing.T) {
	// Changing the JSON incompatibly means a new number and a changelog entry;
	// update this test only with both.
	if jsonSchema != 1 {
		t.Fatalf("jsonSchema = %d; the documented schema is 1", jsonSchema)
	}
	var out bytes.Buffer
	if err := writeJSON(&out, versionJSON{Schema: jsonSchema, Version: "x"}); err != nil || !strings.Contains(out.String(), `"schema": 1`) {
		t.Fatalf("schema field: %q, %v", out.String(), err)
	}
}
