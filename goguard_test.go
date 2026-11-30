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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// guardRoot is an execution root with a package directory, a symbolic link that
// leaves it, and a sibling whose name starts with the root's.
func guardRoot(t *testing.T) (root, outside string) {
	t.Helper()
	root = realTempDir(t)
	outside = realTempDir(t)
	for _, d := range []string{"pkg/sub", "cmd/tool"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	sibling := root + "2"
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sibling) })
	if err := os.Symlink(sibling, filepath.Join(root, "linksibling")); err != nil {
		t.Fatal(err)
	}
	return root, outside
}

func TestCheckGoArgsAcceptsTheAllowedShapes(t *testing.T) {
	root, _ := guardRoot(t)
	for _, args := range [][]string{
		{"version"},
		{"env", "GOVERSION"},
		{"env", "GOROOT", "GOOS", "GOARCH"},
		{"list"},
		{"list", "-json", "./..."},
		{"list", "-m"},
		{"list", "-f", "{{.Dir}}", "./pkg/..."},
		{"build", "./..."},
		{"build", "-v", "-race", "-tags", "integration", "."},
		{"build", "--trimpath", "./cmd/tool"},
		{"vet", "./..."},
		{"test", "./...", "-race", "-run", "TestFoo"},
		{"test", "-run=TestFoo", "-count=1", "-timeout", "30s", "./pkg/..."},
		{"test", "-v", "-short", "-failfast", "-json", "-cover", "-shuffle", "on", "-parallel", "4", "-vet=off", "./pkg"},
		{"test", "-bench", ".", "-benchtime", "1x", "-skip", "Slow", "./..."},
		{"test", "./pkg/sub"},
		{"fmt", "./..."},
		{"fmt", "-n", "./pkg/..."},
		{"fmt", "./main.go"},
		{"doc", "fmt"},
		{"doc", "fmt.Println"},
		{"doc", "net/http.Client"},
		{"doc", "-all", "./pkg"},
		{"mod", "verify"},
		{"mod", "graph"},
		{"mod", "why", "fmt"},
		{"mod", "why", "-m"},
	} {
		if err := checkGoArgs(args, root, root); err != nil {
			t.Errorf("%v was refused: %v", args, err)
		}
	}
}

func TestCheckGoArgsRefusesEverythingElse(t *testing.T) {
	root, _ := guardRoot(t)
	for name, tc := range map[string]struct {
		args []string
		why  string // part of the message, so the agent is told what to correct
	}{
		"no arguments":             {nil, "no go command"},
		"a flag first":             {[]string{"-C", "/", "test"}, "must be a go command"},
		"run":                      {[]string{"run", "./cmd/tool"}, "not allowed"},
		"remote run":               {[]string{"run", "example.com/x@v1"}, "not allowed"},
		"generate":                 {[]string{"generate", "./..."}, "not allowed"},
		"tool":                     {[]string{"tool", "cover"}, "not allowed"},
		"install":                  {[]string{"install", "./..."}, "not allowed"},
		"get":                      {[]string{"get", "example.com/x"}, "not allowed"},
		"clean":                    {[]string{"clean", "-cache"}, "not allowed"},
		"work":                     {[]string{"work", "init"}, "not allowed"},
		"bug":                      {[]string{"bug"}, "not allowed"},
		"mod alone":                {[]string{"mod"}, "not allowed"},
		"mod tidy":                 {[]string{"mod", "tidy"}, "not allowed"},
		"mod download":             {[]string{"mod", "download"}, "not allowed"},
		"mod edit":                 {[]string{"mod", "edit", "-replace=a=b"}, "not allowed"},
		"mod vendor":               {[]string{"mod", "vendor"}, "not allowed"},
		"a command with a prefix":  {[]string{"testx"}, "not allowed"},
		"upper case":               {[]string{"Test", "./..."}, "not allowed"},
		"env bare":                 {[]string{"env"}, "must name"},
		"env json":                 {[]string{"env", "-json"}, "-json is not allowed"},
		"env write":                {[]string{"env", "-w", "GOFLAGS=-toolexec=x"}, "-w is not allowed"},
		"env unset":                {[]string{"env", "-u", "GOFLAGS"}, "-u is not allowed"},
		"env changed":              {[]string{"env", "-changed"}, "not allowed"},
		"env proxy":                {[]string{"env", "GOPROXY"}, "named variables"},
		"env auth":                 {[]string{"env", "GOAUTH"}, "named variables"},
		"env a name and an assign": {[]string{"env", "GOVERSION=x"}, "named variables"},
		"version argument":         {[]string{"version", "-m"}, "not allowed"},
		"exec":                     {[]string{"test", "-exec", "/bin/sh", "./..."}, "-exec is not allowed: it can run a program or write outside the project"},
		"exec equals":              {[]string{"test", "-exec=/bin/sh", "./..."}, "-exec is not allowed: it can run a program or write outside the project"},
		"double dash exec":         {[]string{"test", "--exec", "x", "./..."}, "-exec is not allowed: it can run a program or write outside the project"},
		"toolexec":                 {[]string{"build", "-toolexec", "/bin/sh", "./..."}, "-toolexec is not allowed: it can run a program or write outside the project"},
		"vettool":                  {[]string{"vet", "-vettool=/bin/sh", "./..."}, "-vettool is not allowed: it can run a program or write outside the project"},
		"vettool on test":          {[]string{"test", "-vettool=/bin/sh", "./..."}, "-vettool is not allowed: it can run a program or write outside the project"},
		"ldflags":                  {[]string{"build", "-ldflags=-extld=/bin/sh", "./..."}, "-ldflags is not allowed: it can run a program or write outside the project"},
		"ldflags separate":         {[]string{"build", "-ldflags", "-X main.x=1", "./..."}, "-ldflags is not allowed: it can run a program or write outside the project"},
		"gcflags":                  {[]string{"build", "-gcflags=all=-N", "./..."}, "-gcflags is not allowed: it can run a program or write outside the project"},
		"asmflags":                 {[]string{"build", "-asmflags=-trimpath", "./..."}, "-asmflags is not allowed: it can run a program or write outside the project"},
		"chdir":                    {[]string{"build", "-C", "/", "./..."}, "-C is not allowed: it can run a program or write outside the project"},
		"overlay":                  {[]string{"build", "-overlay", "x.json", "./..."}, "-overlay is not allowed: it can run a program or write outside the project"},
		"modfile":                  {[]string{"build", "-modfile=/x/go.mod", "./..."}, "-modfile is not allowed: it can run a program or write outside the project"},
		"output":                   {[]string{"build", "-o", "/etc/x", "./..."}, "-o is not allowed: it can run a program or write outside the project"},
		"args":                     {[]string{"test", "./...", "-args", "-x"}, "-args is not allowed: it can run a program or write outside the project"},
		"coverprofile":             {[]string{"test", "-coverprofile=/x", "./..."}, "-coverprofile is not allowed: it can run a program or write outside the project"},
		"cpuprofile":               {[]string{"test", "-cpuprofile", "/x", "./..."}, "-cpuprofile is not allowed: it can run a program or write outside the project"},
		"memprofile":               {[]string{"test", "-memprofile=/x", "./..."}, "-memprofile is not allowed: it can run a program or write outside the project"},
		"trace":                    {[]string{"test", "-trace=/x", "./..."}, "-trace is not allowed: it can run a program or write outside the project"},
		"outputdir":                {[]string{"test", "-outputdir=/x", "./..."}, "-outputdir is not allowed: it can run a program or write outside the project"},
		"test.coverprofile":        {[]string{"test", "-test.coverprofile=/x", "./..."}, "-test.coverprofile is not allowed: it can run a program or write outside the project"},
		"test.outputdir":           {[]string{"test", "-test.outputdir", "/x", "./..."}, "-test.outputdir is not allowed: it can run a program or write outside the project"},
		"test.testlogfile":         {[]string{"test", "-test.testlogfile=/x", "./..."}, "-test.testlogfile is not allowed: it can run a program or write outside the project"},
		"test.v":                   {[]string{"test", "-test.v", "./..."}, "-test.v is not allowed: it can run a program or write outside the project"},
		"terminator":               {[]string{"test", "./...", "--", "-x"}, "not parsed as flags"},
		"terminator first":         {[]string{"test", "--", "./..."}, "not parsed as flags"},
		"unknown flag":             {[]string{"test", "-nosuchflag", "./..."}, "not allowed for go test"},
		"flag of another command":  {[]string{"build", "-run", "x", "./..."}, "not allowed for go build"},
		"triple dash":              {[]string{"test", "---x", "./..."}, "not allowed"},
		"missing value":            {[]string{"test", "./...", "-run"}, "needs a value"},
		"list modules argument":    {[]string{"list", "-m", "all"}, "takes no arguments"},
		"list a module version":    {[]string{"list", "-m", "example.com/x@latest"}, "takes no arguments"},
		"mod why modules":          {[]string{"mod", "why", "-m", "example.com/x"}, "takes no arguments"},
		"module version":           {[]string{"test", "example.com/x@v1"}, "not a local pattern"},
		"module path":              {[]string{"test", "github.com/x/y"}, "not a local pattern"},
		"local with a version":     {[]string{"test", "./pkg@v1"}, "not a local pattern"},
		"absolute":                 {[]string{"test", "/etc"}, "not a local pattern"},
		"absolute under root":      {[]string{"test", root}, "not a local pattern"},
		"parent":                   {[]string{"test", "../x"}, "not a local pattern"},
		"parent inside":            {[]string{"test", "./pkg/../../x"}, "leaves the directory"},
		"url":                      {[]string{"test", "https://example.com/x"}, "not a local pattern"},
		"url after dot":            {[]string{"test", "./https://example.com/x"}, "not a local pattern"},
		"a bare name":              {[]string{"test", "pkg"}, "not a local pattern"},
		"a dash":                   {[]string{"test", "-"}, "not a local pattern"},
		"backslash":                {[]string{"test", `.\pkg`}, "not a local pattern"},
		"link out of the root":     {[]string{"test", "./linkdir"}, "outside the execution root"},
		"link out with a wildcard": {[]string{"test", "./linkdir/..."}, "outside the execution root"},
		"link to a sibling prefix": {[]string{"test", "./linksibling"}, "outside the execution root"},
		"through a link":           {[]string{"test", "./linkdir/x"}, "does not exist"},
		"sibling of the root":      {[]string{"test", "../" + filepath.Base(root) + "2"}, "not a local pattern"},
		"missing package":          {[]string{"test", "./nope"}, "does not exist"},
		"doc a module":             {[]string{"doc", "github.com/x/y"}, "names a module"},
		"doc a version":            {[]string{"doc", "fmt@v1"}, "not a standard-library package"},
		"doc absolute":             {[]string{"doc", "/etc"}, "not a standard-library package"},
		"doc a url":                {[]string{"doc", "https://x/y"}, "not a standard-library package"},
		"doc a shell word":         {[]string{"doc", "fmt;id"}, "not a standard-library package"},
		"doc a link out":           {[]string{"doc", "./linkdir"}, "outside the execution root"},
		"doc a parent":             {[]string{"doc", "../x"}, "not a local pattern"},
		"mod why a module":         {[]string{"mod", "why", "github.com/x/y"}, "names a module"},
		"mod graph argument":       {[]string{"mod", "graph", "x"}, "takes no arguments"},
		"fmt a file out":           {[]string{"fmt", "./linkdir/x.go"}, "does not exist"},
		"fmt flag":                 {[]string{"fmt", "-mod=mod"}, "not allowed"},
	} {
		err := checkGoArgs(tc.args, root, root)
		if err == nil {
			t.Errorf("%s: %v was accepted", name, tc.args)
			continue
		}
		if !strings.Contains(err.Error(), tc.why) {
			t.Errorf("%s: error %q does not say %q", name, err, tc.why)
		}
	}
}

// The refusals say what is allowed, so a well-behaved agent can correct itself.
func TestCheckGoArgsNamesWhatIsAllowed(t *testing.T) {
	root, _ := guardRoot(t)
	err := checkGoArgs([]string{"run", "."}, root, root)
	if err == nil {
		t.Fatal("go run was accepted")
	}
	for _, want := range []string{"go run", "build", "test", "vet", "fmt", "doc", "list", "env", "version", "mod graph", "mod verify", "mod why"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not mention %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "tidy") || strings.Contains(err.Error(), "generate") {
		t.Errorf("the error lists a command that is not allowed: %v", err)
	}
}

// Only the commands the spec names are in the table, so adding one is a visible
// change to this test rather than a quiet one in the table.
func TestTheAllowedCommandsAreExactlyTheSpecifiedOnes(t *testing.T) {
	want := "build, doc, env, fmt, list, mod graph, mod verify, mod why, test, version, vet"
	if got := allowedGoCommands(); got != want {
		t.Errorf("allowed commands = %s, want %s", got, want)
	}
	for name, cmd := range goCommands {
		for flag := range cmd.flags {
			if refusedGoFlag(flag) {
				t.Errorf("go %s lists the flag -%s, which is refused by name", name, flag)
			}
		}
	}
}

func TestCheckGoArgsResolvesPackagesFromTheDirectoryTheCommandRunsIn(t *testing.T) {
	root, _ := guardRoot(t)
	dir := filepath.Join(root, "pkg")
	if err := checkGoArgs([]string{"test", "./sub"}, dir, root); err != nil {
		t.Errorf("./sub from pkg was refused: %v", err)
	}
	if err := checkGoArgs([]string{"test", "./cmd"}, dir, root); err == nil {
		t.Error("./cmd, which does not exist under pkg, was accepted")
	}
}

func TestWithinRoot(t *testing.T) {
	for _, tc := range []struct {
		root, p string
		want    bool
	}{
		{"/work/app", "/work/app", true},
		{"/work/app", "/work/app/pkg", true},
		{"/work/app", "/work/app2", false},
		{"/work/app", "/work", false},
		{"/work/app", "/work/app/../x", false}, // cleaned to /work/x, which is outside
		{"/work/app", "/elsewhere", false},
		{"/work/app", "/work/app..x", false},
	} {
		if got := withinRoot(tc.root, tc.p); got != tc.want {
			t.Errorf("withinRoot(%q, %q) = %v, want %v", tc.root, tc.p, got, tc.want)
		}
	}
}

func TestResolveExecutionRoot(t *testing.T) {
	home := realTempDir(t)
	t.Setenv("HOME", home)
	project := filepath.Join(home, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(project, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(realTempDir(t), "link")
	if err := os.Symlink(project, link); err != nil {
		t.Fatal(err)
	}
	inWorkDir := func(dir string) string {
		old, _ := os.Getwd()
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(old)
		got, err := resolveExecutionRoot("")
		if err != nil {
			return "error: " + err.Error()
		}
		return got
	}

	if got, err := resolveExecutionRoot(project); err != nil || got != project {
		t.Errorf("a given root = %q, %v", got, err)
	}
	if got, err := resolveExecutionRoot(link); err != nil || got != project {
		t.Errorf("a symbolic link was not resolved: %q, %v", got, err)
	}
	if got := inWorkDir(project); got != project {
		t.Errorf("the root defaults to the working directory: got %q", got)
	}

	for name, tc := range map[string]struct{ given, why string }{
		"relative":     {"project", "absolute"},
		"missing":      {filepath.Join(home, "nope"), "not an existing directory"},
		"a file":       {file, "not an existing directory"},
		"the root":     {"/", "too broad"},
		"the home":     {home, "too broad"},
		"a home link":  {homeLink(t, home), "too broad"},
		"empty string": {"", ""},
	} {
		if name == "empty string" {
			continue // covered below: it means "the working directory"
		}
		_, err := resolveExecutionRoot(tc.given)
		if err == nil || !strings.Contains(err.Error(), tc.why) {
			t.Errorf("%s: %q gave %v, want an error saying %q", name, tc.given, err, tc.why)
			continue
		}
		if code := exitStatus(err); code != 2 {
			t.Errorf("%s: exit status %d, want 2 (a usage error)", name, code)
		}
	}

	for name, dir := range map[string]string{"the home": home, "the root": "/"} {
		got := inWorkDir(dir)
		if !strings.Contains(got, "needs --execution-root") {
			t.Errorf("a working directory that is %s: %q, want an error that says to pass --execution-root", name, got)
		}
	}
}

func homeLink(t *testing.T, home string) string {
	t.Helper()
	l := filepath.Join(realTempDir(t), "home-link")
	if err := os.Symlink(home, l); err != nil {
		t.Fatal(err)
	}
	return l
}
