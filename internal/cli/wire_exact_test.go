package cli

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// wiredInto returns main.go with a handler registered in it, or why not.
func wiredInto(t *testing.T, src string, spec wireSpec) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "main.go", src)
	res, err := wireMain(dir, spec)
	if err != nil {
		t.Fatal(err)
	}
	switch res.Outcome {
	case notWired:
		if got := contents(t, dir); got != "/main.go\n"+src {
			t.Errorf("not wired, but changed:\n%s", got)
		}
		return "no: " + res.Reason
	case alreadyWired:
		return "already"
	}
	return strings.TrimPrefix(contents(t, dir), "/main.go\n")
}

func TestWhereARegistrationGoes(t *testing.T) {
	spec := handlerWire("shop", Names{Pascal: "Task"})
	const call = "\thandlers.TaskHandler(app)\n"
	const both = "import (\n\t\"github.com/naufalraism/aemeath\"\n\t\"shop/handlers\"\n)\n\n"
	const lone = "import \"github.com/naufalraism/aemeath\"\n\n"
	for name, c := range map[string]struct{ src, want string }{
		"before Listen": {
			"package main\n\n" + lone + "func main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"after the last one, and its comment": {
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n\thandlers.AHandler(app) // first\n\thandlers.BHandler(app) // second\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n\thandlers.AHandler(app) // first\n\thandlers.BHandler(app) // second\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"after the marker in main, not another": {
			"package main\n\n" + both + "// main has\n// aemeath:handlers\nfunc main() {\n\tapp := aemeath.New()\n\t// aemeath:handlers\n\n\tprintln()\n}\n\n// aemeath:handlers\n",
			"package main\n\n" + both + "// main has\n// aemeath:handlers\nfunc main() {\n\tapp := aemeath.New()\n\t// aemeath:handlers\n" + call + "\n\tprintln()\n}\n\n// aemeath:handlers\n"},
		"only a marker outside main": {
			"package main\n\n" + both + "// aemeath:handlers\nfunc main() {\n\tapp := aemeath.New()\n\tprintln(app)\n}\n\n// aemeath:handlers\n",
			"no: I could not find a place in main() (no `// aemeath:handlers` comment and no app.Listen call)"},
		"the marker above the app": {
			"package main\n\n" + both + "func main() {\n\t// aemeath:handlers\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"no: the `// aemeath:handlers` comment stands above the line that creates the app"},
		"the marker above the app, not indented": {
			"package main\n\n" + both + "func main() {\n// aemeath:handlers\napp := aemeath.New()\n_ = app.Listen(\":1\")\n}\n",
			"no: the `// aemeath:handlers` comment stands above the line that creates the app"},
		"a marker that touches the end of main": {
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n\t/* aemeath:handlers */}\n",
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n\t/* aemeath:handlers */\n}\n"},
		"in a comment only": {
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n\t// handlers.TaskHandler(app)\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n\t// handlers.TaskHandler(app)\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"there already": {
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n\thandlers.TaskHandler(app)\n}\n", "already"},
		"the first of two apps": {
			"package main\n\n" + both + "func main() {\n\tone := aemeath.New()\n\ttwo := aemeath.New()\n\t_ = two.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tone := aemeath.New()\n\ttwo := aemeath.New()\n\thandlers.TaskHandler(one)\n\t_ = two.Listen(\":1\")\n}\n"},
		"an app in a var": {
			"package main\n\n" + both + "func main() {\n\tvar app = aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tvar app = aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"a method called main": {
			"package main\n\n" + both + "type T struct{}\n\nfunc (T) main() { println() }\n\nfunc main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "type T struct{}\n\nfunc (T) main() { println() }\n\nfunc main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"no import yet": {
			"package main\n\nfunc main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\nimport (\n\t\"shop/handlers\"\n)\n\nfunc main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},

		"no import yet, but other declarations": {
			"package main // the server\n\nvar (\n\tport = \":1\"\n)\n\nfunc main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(port)\n}\n",
			"package main // the server\n\nimport (\n\t\"shop/handlers\"\n)\n\nvar (\n\tport = \":1\"\n)\n\nfunc main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(port)\n}\n"},
		"no import yet, and a function first": {
			"package main\n\nfunc one() {}\n\nfunc main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\nimport (\n\t\"shop/handlers\"\n)\n\nfunc one() {}\n\nfunc main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"a block of imports on one line": {
			"package main\n\nimport (\"github.com/naufalraism/aemeath\")\n\nfunc main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tapp := aemeath.New()\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"the first of a pair": {
			"package main\n\n" + both + "func main() {\n\tapp, port := aemeath.New(), 1\n\tprintln(port)\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tapp, port := aemeath.New(), 1\n\tprintln(port)\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"the first of a pair, in a var": {
			"package main\n\n" + both + "func main() {\n\tvar app, port = aemeath.New(), 1\n\tvar x int\n\tprintln(port, x)\n\t_ = app.Listen(\":1\")\n}\n",
			"package main\n\n" + both + "func main() {\n\tvar app, port = aemeath.New(), 1\n\tvar x int\n\tprintln(port, x)\n" + call + "\t_ = app.Listen(\":1\")\n}\n"},
		"a var of that name in another file": {
			"package main\n\n" + lone + "func main() {\n\tapp := aemeath.New()\n\tcount.x, handlers = 1, 2\n}\n",
			"no: main.go uses the name handlers for something else"},

		"main without a body":         {"package main\n\n" + lone + "func main()\n", "no: there is no func main() in main.go"},
		"no main":                     {"package main\n\n" + lone, "no: there is no func main() in main.go"},
		"all of main on one line":     {"package main\n\n" + both + "func main() { app := aemeath.New(); handlers.AHandler(app) }", "no: the edited main.go would not parse, so I did not touch it"},
		"an app in a field":           {"package main\n\n" + both + "func main() {\n\ts.app = aemeath.New()\n\t_ = s.app.Listen(\":1\")\n}\n", "no: I could not find where main.go creates the app (aemeath.New())"},
		"New of something else":       {"package main\n\n" + both + "func main() {\n\tapp := f().New()\n\tb := other.New()\n\tc := New()\n}\n", "no: I could not find where main.go creates the app (aemeath.New())"},
		"the name is a function here": {"package main\n\n" + lone + "func handlers() {}\n\nfunc main() {\n\tapp := aemeath.New()\n}\n", "no: main.go uses the name handlers for something else"},
	} {
		if got := wiredInto(t, c.src, spec); got != c.want {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", name, got, c.want)
		}
	}

	// When nothing is missing the imports stay as they are written.
	own := spec
	own.Imports = []importSpec{{Path: aemeathModule}}
	src := "package main\n\n" + lone + "func main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n"
	if got := wiredInto(t, src, own); got != strings.Replace(src, "New()\n", "New()\n"+call, 1) {
		t.Errorf("%s", got)
	}
	jobs := wiredInto(t, src, jobsRunnerWire())
	if !strings.Contains(jobs, "\taejobs \"github.com/naufalraism/aemeath/jobs\"\n\t\"log\"\n") {
		t.Errorf("%s", jobs)
	}
}

func TestCommentsAreBlankedOut(t *testing.T) {
	for src, want := range map[string]string{
		"a // b\nc":       "a     \nc",
		"a /* b */c":      "a        c",
		"a /* b\nc */ d":  "a     \n     d",
		"a // the end":    "a           ",
		"a /* not closed": "a              ",
		`a "// b" 'x'`:    `a "// b" 'x'`,
		"a // b\r\nc":     "a      \nc",
		"//\n//\nx":       "  \n  \nx",
	} {
		if got := string(withoutComments([]byte(src))); got != want {
			t.Errorf("%q: %q, want %q", src, got, want)
		}
	}
}

func TestWhatMainOpens(t *testing.T) {
	dir := t.TempDir()
	if got := projectDatabase(dir); got != "" {
		t.Errorf("no main.go: %q", got)
	}
	write(t, dir, "main.go", "package main\n\n// sqlite.Open(\"a.db\")\n// db.New(gdb)\n")
	if got := openedDatabases(dir); len(got) != 0 {
		t.Errorf("only in a comment: %v", got)
	}
	if got := projectDatabase(dir); got != "" {
		t.Errorf("only in a comment: %q", got)
	}
	write(t, dir, "main.go", "package main\n\nfunc main() {\n\tapp.MustRegisterPlugin(db.New(mysql.Open(dsn)))\n}\n")
	if got := projectDatabase(dir); got != dbMySQL {
		t.Errorf("mysql: %q", got)
	}
}

func TestFilesThatCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	if err := atomicWrite(filepath.Join(dir, "gone", "x"), nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("into a folder that is not there: %v", err)
	}
	write(t, dir, "folder/x", "")
	if err := atomicWrite(filepath.Join(dir, "folder"), nil); err == nil || !strings.HasPrefix(err.Error(), "replacing ") {
		t.Errorf("over a folder: %v", err)
	}
	if got := files(t, dir); got != "/folder/x" {
		t.Errorf("left %s", got)
	}
	if b, err := renderRaw("none", nil); b != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a template that is not there: %q %v", b, err)
	}
	if err := generateJob(io.Discard, dir, "not/a name", false, true); err == nil || strings.Contains(err.Error(), "go.mod") {
		t.Errorf("a job with a bad name: %v", err)
	}
	if err := runUpgrade(t.Context(), dir, false, "", io.Discard); err == nil || !strings.Contains(err.Error(), "no go.mod here") {
		t.Errorf("upgrade outside a project: %v", err)
	}
	docker := t.TempDir()
	write(t, docker, "go.mod", "module x\n\ngo 1.27\n")
	write(t, docker, "Dockerfile/x", "")
	if out, err := runCLI(t, docker, "generate", "docker", "--force"); err == nil || strings.Contains(out, "✨") {
		t.Errorf("a Dockerfile that is a folder: %v %s", err, out)
	}
	for version, old := range map[string]bool{"v0.18.9": true, minFrameworkVersion: false, "v0.18.9\n\nreplace github.com/naufalraism/aemeath => ../aemeath": false} {
		write(t, dir, "go.mod", "module x\n\nrequire github.com/naufalraism/aemeath "+version+"\n")
		if err := checkFramework(dir); (err != nil) != old {
			t.Errorf("%s: %v", version, err)
		}
	}
}

func TestCommandsWithoutARoom(t *testing.T) {
	fakePath(t, map[string]string{"go": "#!/bin/sh\necho \"in $(pwd -P)\" >&2\n[ \"$1\" = mod ] && exit 1\npwd -P\n"})
	dir := t.TempDir()
	real, _ := filepath.EvalSymlinks(dir)
	if got := runQuiet(t.Context(), dir, "go"); got != real {
		t.Errorf("ran in %q", got)
	}
	if _, err := goSource(t.Context(), "x/y", "v1"); err == nil || !strings.HasPrefix(err.Error(), "downloading x/y@v1: exit status 1: in ") {
		t.Errorf("%v", err)
	}
	t.Setenv("TMPDIR", filepath.Join(dir, "gone"))
	var out bytes.Buffer
	if _, err := buildAndRun(t.Context(), dir, ".", genOptions{}, &out, &out); !errors.Is(err, fs.ErrNotExist) || out.String() != "" {
		t.Errorf("no room for the program: %v, but %s", err, out.String())
	}

	// How a command is used is no answer to an error of the terminal.
	c, said := newRootCmd(), &failsOnce{}
	c.SetOut(said)
	c.SetErr(said)
	c.SetArgs([]string{"info"})
	t.Chdir(dir)
	if err := c.Execute(); err == nil || strings.Contains(said.String(), "Usage") {
		t.Errorf("%v %s", err, said)
	}
}

type failsOnce struct {
	bytes.Buffer
	failed bool
}

func (f *failsOnce) Write(b []byte) (int, error) {
	if !f.failed {
		f.failed = true
		return 0, io.ErrClosedPipe
	}
	return f.Buffer.Write(b)
}
