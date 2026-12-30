package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each thing that can go wrong in an upgrade ends it, with what to do.
func TestUpgradeStopsAtWhatFails(t *testing.T) {
	dir := projectOn(t, "v0.22.0")
	run := func(dir string, apply bool, to string) (string, error) {
		var out bytes.Buffer
		err := runUpgrade(t.Context(), dir, apply, to, &out)
		return out.String(), err
	}
	check := func(what string, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %s", what, err, want)
		}
	}
	ran := fakeTools(t, frameworkVersion, resolveVersion(), "go test ./...")
	out, err := run(dir, true, "")
	check("failing tests", err, "tests failed after the upgrade")
	if !strings.Contains(out, "some tests fail") || strings.Contains(out, "✅") || len(*ran) != 4 {
		t.Errorf("%v\n%s", *ran, out)
	}
	_, err = run(dir, false, "latest")
	check("--to latest", err, "not a version")
	_, err = run(t.TempDir(), false, "")
	check("no project", err, "no go.mod here")
	out, err = run(dir, false, "v0.24.0")
	if err != nil || !strings.Contains(out, "aemeath upgrade --apply --to v0.24.0'") {
		t.Errorf("%v\n%s", err, out)
	}

	broken := errors.New("proxy is down")
	tools.source = func(context.Context, string, string) (string, error) { return "", broken }
	_, err = run(dir, false, "")
	check("no source", err, "proxy is down")
	for _, module := range []string{frameworkModule, cliModule} {
		tools.latest = func(_ context.Context, m string) (string, error) {
			if m == module {
				return "", broken
			}
			return frameworkVersion, nil
		}
		_, err = run(dir, false, "")
		check("no versions of "+module, err, "are you online?")
	}

	// The TypeScript files of a full-stack project are written again; a
	// project that does not build there says so.
	fakeTools(t, frameworkVersion, resolveVersion(), "")
	write(t, dir, "main.go", "package main\n\nfunc main() { this is not go }\n")
	write(t, dir, "web/src/api/client.ts", "")
	_, err = run(dir, true, "")
	check("the client", err, "rewriting web/src/api failed")
}

func TestUpgradeSeesUncommittedChanges(t *testing.T) {
	dir := projectOn(t, "v0.22.0")
	if runQuiet(t.Context(), dir, "git", "init") == "" {
		t.Skip("no git")
	}
	fakeTools(t, frameworkVersion, resolveVersion(), "")
	var out bytes.Buffer
	if err := runUpgrade(t.Context(), dir, true, "", &out); err != nil || !strings.Contains(out.String(), "uncommitted changes") {
		t.Errorf("%v\n%s", err, out.String())
	}
}

// aemeathProgram writes what a program with the framework writes, after the
// code that setup is.
const aemeathProgram = `package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var _, _, _ = time.Now, fmt.Sprint, filepath.Join

func main() {
	if dir := os.Getenv("AEMEATH_TS_OUT"); dir != "" {
		%s
		for _, name := range []string{"client.ts", "schemas.ts", "hooks.ts"} {
			_ = os.WriteFile(filepath.Join(dir, name), []byte("// "+name), 0o644)
		}
		fmt.Println("AEMEATH_TS_OUT is set")
		%s
		return
	}
	_ = http.ListenAndServe("127.0.0.1:"+os.Getenv("PORT"), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "up") }))
}
`

func program(t *testing.T, dir, before, after string) {
	t.Helper()
	write(t, dir, "main.go", strings.Replace(strings.Replace(aemeathProgram, "%s", before, 1), "%s", after, 1))
}

// Why there is no summary, or what is odd about the program, is said once.
func TestDevSaysWhyThereIsNoSummary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	for name, c := range map[string]struct {
		before, after, want, not string
		tsOut                    bool
	}{
		"no document": {"", "", "the program wrote no OpenAPI document", "TypeScript files", false},
		"log.Fatal":   {"", "os.Exit(1)", "main exits with status 1 after app.Listen", "", true},
		"no files":    {"os.Exit(3)", "", "Could not update the TypeScript files", "up to date", true},
	} {
		dir := t.TempDir()
		_ = aemeathProject(t, dir, "{}")
		program(t, dir, c.before, c.after)
		port := freePort(t)
		t.Setenv("PORT", port)
		o := devOptions{dir: dir, summary: true}
		if c.tsOut {
			o.tsOut = filepath.Join(dir, "web", "api")
		}
		out, stop := startDev(t, o)
		waitFor(t, name, func() bool { return fetch(port) == "up" })
		write(t, dir, "other.go", "package main\n")
		waitFor(t, name+": the second build", func() bool { return strings.Count(out.String(), "Server running") == 2 })
		if err := stop(); err != nil {
			t.Error(err)
		}
		got := out.String()
		if n := strings.Count(got, c.want); n != 1 && name != "no files" || n == 0 {
			t.Errorf("%s: said %d times\n%s", name, n, got)
		}
		if c.not != "" && strings.Contains(got, c.not) {
			t.Errorf("%s:\n%s", name, got)
		}
		if name == "log.Fatal" && read(t, dir, "web/api/client.ts") != "// client.ts" {
			t.Errorf("%s: no client.ts", name)
		}
	}
}

func TestGenerateThatCannotFinish(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	_ = aemeathProject(t, dir, "{}")
	try := func(o genOptions) error {
		_, err := buildAndRun(t.Context(), dir, ".", o, io.Discard, io.Discard)
		return err
	}
	program(t, dir, "time.Sleep(time.Minute)", "")
	start := time.Now()
	if err := try(genOptions{timeout: 300 * time.Millisecond}); !errors.Is(err, errGenTimeout) || time.Since(start) > 30*time.Second {
		t.Errorf("a program that waits: %v after %v", err, time.Since(start))
	}
	program(t, dir, "return", "")
	if err := try(genOptions{}); err == nil || !strings.Contains(err.Error(), "did not write client.ts, schemas.ts, hooks.ts") {
		t.Errorf("a program that writes nothing: %v", err)
	}
	program(t, dir, "", "")
	write(t, dir, "taken", "a file where the folder should be")
	if err := try(genOptions{outDir: filepath.Join(dir, "taken")}); err == nil {
		t.Error("the output folder is a file, and nobody says so")
	}
	write(t, dir, ".env", "A=\"not closed\n")
	if err := try(genOptions{}); err == nil || !strings.Contains(err.Error(), ".env") {
		t.Errorf("a broken .env: %v", err)
	}
	if err := copyChanged(dir, filepath.Join(dir, "out"), []string{"nothing.ts"}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}

// Every way to make the app in main() is found.
func TestAppVariables(t *testing.T) {
	for line, want := range map[string]string{
		"app := aemeath.New()": "app", "var app = aemeath.New()": "app", "var app *aemeath.App = aemeath.New()": "app",
		"var (\n\t\tx = 1\n\t\tsrv = aemeath.New()\n\t)\n\t_ = x": "srv", "var srv *aemeath.App\n\tsrv = aemeath.New()": "srv",
		"x := 1\n\t_ = x\n\tapi := aemeath.New()": "api", "app, n := aemeath.New(), 1\n\t_ = n": "app", "n, app := 1, aemeath.New()\n\t_ = n": "", "app := other.New()": "", "f(aemeath.New())": "", "app := aemeath.Old()": "", "app := New()": "", "app := f()()": "",
	} {
		dir := t.TempDir()
		write(t, dir, "main.go", "package main\n\nimport \"github.com/naufalraism/aemeath\"\n\nfunc main() {\n\t"+line+"\n\t// "+markerHandlers+"\n\t_ = app\n}\n")
		names, err := parseName("Note")
		if err != nil {
			t.Fatal(err)
		}
		res, err := wireMain(dir, handlerWire("x", names))
		got := read(t, dir, "main.go")
		if err != nil || (res.Outcome == wired) != (want != "") || (want != "") != strings.Contains(got, "handlers.NoteHandler("+want+")") {
			t.Errorf("%s: %+v %v\n%s", line, res, err, got)
		}
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "main.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := wireMain(dir, jobsRunnerWire()); err == nil {
		t.Error("main.go is a folder, and nobody says so")
	}
}

func TestTemplatesThatAreNotThere(t *testing.T) {
	if _, err := render("nothing.tmpl", nil); err == nil {
		t.Error("render")
	}
	if _, err := renderRaw("nothing", nil); err == nil {
		t.Error("renderRaw")
	}
	if err := renderTo("nothing.tmpl", filepath.Join(t.TempDir(), "x"), nil, false); err == nil {
		t.Error("renderTo")
	}
	if _, err := render("handler.go.tmpl", map[string]string{}); err == nil || !strings.Contains(err.Error(), "executing template") {
		t.Errorf("missing values: %v", err)
	}
	if _, err := render("model.go.tmpl", genData{Names: Names{Pascal: "not a name"}}); err == nil || !strings.Contains(err.Error(), "invalid Go code") {
		t.Errorf("a bad name: %v", err)
	}
	if _, err := parseName("---"); err == nil {
		t.Error("a name of dashes")
	}
	for title, want := range map[string]string{"___": "app-web", "My Shop!": "my-shop-web", ".a.": "a-web", "日本": "app-web"} {
		if got := npmName(title); got != want {
			t.Errorf("npmName(%q) = %q, want %q", title, got, want)
		}
	}
}
