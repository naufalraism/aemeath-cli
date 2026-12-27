package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Every switch is off until it is asked for: "generate api" must not turn
// into "generate api --db", nor "new" skip go mod tidy.
func TestEverySwitchIsOffByDefault(t *testing.T) {
	n := 0
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		n++
		if u := c.LocalFlags().FlagUsages(); strings.Contains(u, "(default true)") {
			t.Errorf("%s has a switch that is on by default:\n%s", c.CommandPath(), u)
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(newRootCmd())
	if n < 12 {
		t.Errorf("only %d commands found", n)
	}
}

// runCLI runs the CLI as main does, in dir.
func runCLI(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	var out bytes.Buffer
	c := newRootCmd()
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetArgs(args)
	err := c.Execute()
	return out.String(), err
}

// An error of a command that was used correctly comes without the page of
// help, which would push the error out of sight.
func TestErrorsComeWithoutTheHelp(t *testing.T) {
	for _, args := range [][]string{
		{"new", "../x!"}, {"ts"}, {"routes"}, {"upgrade"}, {"upgrade", "--apply", "--check"}, {"doctor"},
		{"generate", "api", "1x"}, {"generate", "test", "1x"}, {"generate", "job", "1x"}, {"generate", "model", "1x"},
		{"generate", "api", "Note", "--database", "oracle"}, {"generate", "api", "Note", "--database", "mysql"},
	} {
		out, err := runCLI(t, t.TempDir(), args...)
		if err == nil {
			t.Errorf("%v: no error", args)
		}
		if strings.Contains(out, "Usage:") {
			t.Errorf("%v: the help is printed:\n%s", args, out)
		}
	}
}

// The commands as a user types them, with nothing but a name.
func TestGenerateFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	if out, err := runCLI(t, dir, "new", "app", "--no-tidy"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	app := filepath.Join(dir, "app")
	out, err := runCLI(t, app, "generate", "api", "Note")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	src, err := os.ReadFile(filepath.Join(app, "handlers", "note.go"))
	if err != nil || strings.Contains(string(src), "gorm") {
		t.Errorf("handlers/note.go: %v, uses a database: %v", err, strings.Contains(string(src), "gorm"))
	}
	if _, err := os.Stat(filepath.Join(app, "handlers", "note_test.go")); err != nil {
		t.Errorf("no test was generated: %v", err)
	}
	if main, _ := os.ReadFile(filepath.Join(app, "main.go")); !strings.Contains(string(main), "NoteHandler(app)") {
		t.Errorf("main.go does not register the handler:\n%s", main)
	}
	if out, err := runCLI(t, app, "generate", "api", "Note"); err == nil {
		t.Errorf("an existing file was overwritten without --force:\n%s", out)
	}
	if out, err := runCLI(t, app, "generate", "docker"); err != nil || !strings.Contains(out, "Dockerfile created") {
		t.Errorf("generate docker: %v\n%s", err, out)
	}
}

// "a && b" is a syntax error in Windows PowerShell 5.1, which Windows comes
// with: the next steps have one command on a line.
func TestHintsWorkInEveryShell(t *testing.T) {
	var out bytes.Buffer
	printNextSteps(&out, "my-app", projectTemplates["api"])
	if !strings.Contains(out.String(), "\n     cd my-app\n     aemeath dev\n") {
		t.Errorf("api:\n%s", out.String())
	}
	out.Reset()
	printNextSteps(&out, "my-app", projectTemplates["fullstack"])
	for _, line := range []string{"cd my-app", "aemeath dev --ts-out web/src/api", "cd my-app/web", "npm install", "npm run dev "} {
		if !strings.Contains(out.String(), "\n     "+line) {
			t.Errorf("fullstack has no line %q:\n%s", line, out.String())
		}
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, bad := range []string{"%s && ", "web && ", " && npm", " && aemeath"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s prints a line with %q", f, bad)
			}
		}
	}
}

// The command upgrade shows is the one that installs what it talks about.
func TestUpgradeHintKeepsTheVersionAskedFor(t *testing.T) {
	fakeTools(t, frameworkVersion, resolveVersion(), "")
	var out bytes.Buffer
	if err := runUpgrade(context.Background(), projectOn(t, "v0.22.0"), false, "v0.24.0", &out); err != nil {
		t.Fatal(err)
	}
	if want := "Run 'aemeath upgrade --apply --to v0.24.0' to upgrade the framework to v0.24.0."; !strings.Contains(out.String(), want) {
		t.Errorf("lacks %q:\n%s", want, out.String())
	}
}

// Every check of doctor is in its report, with the numbers under it.
func TestDoctorReportsEveryCheck(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.25\n\nrequire github.com/naufalraism/aemeath v0.20.0\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	write(t, dir, ".env.example", "PORT=3000\nJWT_SECRET=\n")
	write(t, dir, ".env", "JWT_SECRET=short\nPORT="+freePort(t)+"\n")
	write(t, dir, "Dockerfile", "FROM golang:1.20 AS build\n")
	if err := os.MkdirAll(filepath.Join(dir, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	var out bytes.Buffer
	if _, err := runDoctor(context.Background(), dir, false, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"framework v0.20.0; this CLI is tested with", "tid", ".env has every variable", "JWT_SECRET in .env is shorter than 32",
		".gitignore", "is free", "aemeath:", "Dockerfile", "web/node_modules is missing", " ok, ", " to look at, ", " failed",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
	icons := 0
	for _, icon := range statusIcon {
		icons += strings.Count(out.String(), "\n"+icon+" ")
	}
	var sum int
	for _, part := range strings.Split(strings.TrimSuffix(out.String()[strings.LastIndex(strings.TrimSpace(out.String()), "\n")+1:], ".\n"), ", ") {
		n := 0
		for _, r := range part {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		sum += n
	}
	if sum != icons || icons < 9 {
		t.Errorf("%d findings, and the numbers add up to %d:\n%s", icons, sum, out.String())
	}
}

func TestDoctorFrontend(t *testing.T) {
	dir := t.TempDir()
	web := filepath.Join(dir, "web")
	has := func(fs []finding, st status, what string) bool {
		for _, f := range fs {
			if f.status == st && strings.Contains(f.what, what) {
				return true
			}
		}
		return false
	}
	ok := projectInfo{Node: "v24", NPM: "11"}
	mk := func(parts ...string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(append([]string{web}, parts...)...), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk("src", "api")
	if fs := checkFrontend(t.Context(), dir, ok); len(fs) != 1 || !has(fs, statusWarn, "node_modules is missing") {
		t.Errorf("nothing installed: %+v", fs)
	}
	for _, info := range []projectInfo{{Node: "v24"}, {NPM: "11"}} {
		if fs := checkFrontend(t.Context(), dir, info); !has(fs, statusFail, "Node or npm is not in PATH") {
			t.Errorf("%+v: %+v", info, fs)
		}
	}
	mk("node_modules", "zod")
	write(t, filepath.Join(web, "src", "api"), "schemas.ts", "")
	if fs := checkFrontend(t.Context(), dir, ok); !has(fs, statusOK, "packages are installed") {
		t.Errorf("only zod is needed: %+v", fs)
	}
	write(t, filepath.Join(web, "src", "api"), "hooks.ts", "")
	if fs := checkFrontend(t.Context(), dir, ok); !has(fs, statusWarn, "not installed in web/: @tanstack/react-query (for hooks.ts)") || has(fs, statusWarn, "zod (") {
		t.Errorf("no react-query: %+v", fs)
	}
}
