package cli

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"
)

var errFull = errors.New("no space left on device")

// fullDisk makes every write fail until the test ends.
func fullDisk(t *testing.T) {
	old := writeTo
	t.Cleanup(func() { writeTo = old })
	writeTo = func(*os.File, []byte) (int, error) { return 0, errFull }
}

// deaf is an output that nobody reads any more.
type deaf struct{}

func (deaf) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestGenerateStepByStep(t *testing.T) {
	bin := filepath.Join(fakePath(t, map[string]string{"go": goScript}), "program")
	dir, out := t.TempDir(), filepath.Join(t.TempDir(), "ts")
	t.Chdir(t.TempDir())
	run := func(o genOptions) (genResult, error) { return generate(t.Context(), bin, dir, o) }

	// No folder asked for: nothing is copied anywhere.
	write(t, dir, "api.json", "{}")
	if res, err := run(genOptions{}); err != nil || string(res.openAPI) != "{}" || res.note != "" {
		t.Errorf("%+v %v", res, err)
	}
	if left := files(t, "."); left != "" {
		t.Errorf("left here: %s", left)
	}
	drop(dir, "api.json")
	if res, err := run(genOptions{outDir: out}); err != nil || res.openAPI != nil {
		t.Errorf("%+v %v", res, err)
	}
	real, _ := filepath.EvalSymlinks(dir)
	if b, _ := os.ReadFile(filepath.Join(out, "client.ts")); string(b) != "// client in "+real+"\n" {
		t.Errorf("the program did not run in the project: %s", b)
	}

	for name, c := range map[string]struct {
		files []string
		want  string
	}{
		"fails and says nothing of it": {[]string{"silent"}, "running the program to generate TypeScript failed: exit status 1"},
		"fails with a file missing":    {[]string{"log_fatal", "no_hooks"}, "running the program to generate TypeScript failed: exit status 1"},
		"leaves a file out":            {[]string{"no_hooks", "no_client"}, "the program did not write client.ts, hooks.ts."},
		"panics":                       {[]string{"panics"}, "running the program to generate TypeScript failed: exit status 2\npanic: boom"},
	} {
		for _, f := range c.files {
			write(t, dir, f, "")
		}
		if _, err := run(genOptions{outDir: out}); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("a program that %s: %v", name, err)
		}
		drop(dir, c.files...)
	}
	write(t, dir, "slow", "")
	if _, err := run(genOptions{timeout: 100 * time.Millisecond}); !errors.Is(err, errGenTimeout) || !strings.Contains(err.Error(), "within 100ms") {
		t.Errorf("a slow program: %v", err)
	}
	drop(dir, "slow")

	fullDisk(t)
	if _, err := run(genOptions{outDir: filepath.Join(out, "new")}); !errors.Is(err, errFull) {
		t.Errorf("a full disk: %v", err)
	}
	t.Setenv("TMPDIR", filepath.Join(dir, "gone"))
	if _, err := run(genOptions{}); !errors.Is(err, fs.ErrNotExist) || strings.Contains(err.Error(), "program") {
		t.Errorf("no room for the files: %v", err)
	}
	if _, err := buildAndRun(t.Context(), dir, ".", genOptions{}, io.Discard, io.Discard); !errors.Is(err, fs.ErrNotExist) || strings.Contains(err.Error(), "build") {
		t.Errorf("no room for the program: %v", err)
	}
	if f := checkGeneratedTS(t.Context(), dir); f.status != statusWarn || !strings.Contains(f.what, "client.ts is missing") {
		t.Errorf("%+v", f)
	}
	write(t, dir, "web/src/api/client.ts", "")
	if f := checkGeneratedTS(t.Context(), dir); f.status != statusSkip || !strings.Contains(f.what, "no such file") || strings.Contains(f.what, "does not build") {
		t.Errorf("%+v", f)
	}
}

func TestCopyingAnEmptyFile(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "new")
	write(t, src, "a.ts", "")
	if err := copyChanged(src, dst, []string{"a.ts"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "a.ts")); err != nil {
		t.Errorf("not copied: %v", err)
	}
}

func TestTheTailOfAnOutput(t *testing.T) {
	for n, want := range map[int]int{1: 1, 15: 15, 16: 16, 40: 16} { // 16: "..." and 15 lines
		got := strings.Split(tail(strings.Repeat("x\n", n)), "\n")
		if len(got) != want || (got[0] == "...") != (n > 15) {
			t.Errorf("%d lines: %q", n, got)
		}
	}
}

// What the commands print, with the programs they start, word for word.
func TestTSCommand(t *testing.T) {
	fakePath(t, map[string]string{"go": goScript})
	dir := t.TempDir()
	out, err := runCLI(t, dir, "ts", "--no-zod")
	want := "go out\ngo err\n📝 Wrote client.ts, hooks.ts to api-client\n👉 hooks.ts needs '@tanstack/react-query' (v5); client.ts needs nothing. A schemas.ts left by an earlier run is not removed.\n"
	if err != nil || out != want {
		t.Errorf("%v\n got %q\nwant %q", err, out, want)
	}
	if out, err = runCLI(t, dir, "ts", "-o", "x"); err != nil || !strings.Contains(out, "📝 Wrote client.ts, schemas.ts, hooks.ts to x\n👉 schemas.ts needs") {
		t.Errorf("%v %s", err, out)
	}
	write(t, dir, "log_fatal", "")
	if out, err = runCLI(t, dir, "ts"); err != nil || !strings.Contains(out, "⚠️  main exits with status 1") {
		t.Errorf("%v %s", err, out)
	}
}

func TestDevCommandWithoutGo(t *testing.T) {
	fakePath(t, nil)
	out, err := runCLI(t, t.TempDir(), "dev")
	if err == nil || strings.Contains(out, "Usage:") {
		t.Errorf("%v %s", err, out)
	}
}

func TestRoutesCommandStepByStep(t *testing.T) {
	fakePath(t, map[string]string{"go": goScript})
	dir := t.TempDir()
	if out, err := runCLI(t, dir, "routes"); err == nil || !strings.Contains(err.Error(), "this project uses an unknown version") {
		t.Errorf("without a document: %v %s", err, out)
	}
	write(t, dir, "api.json", `{"paths":{"/b":{"post":{},"get":{"security":[{}],"summary":"See"}},"/a":{"delete":{"deprecated":true}}}}`)
	want := "go out\ngo err\n" +
		"METHOD  PATH  LOGIN  SUMMARY\n" +
		"DELETE  /a           (deprecated)\n" +
		"GET     /b    yes    See\n" +
		"POST    /b           \n\n" +
		"3 routes, 1 requires login (RequireAuth).\n"
	if out, err := runCLI(t, dir, "routes"); err != nil || out != want {
		t.Errorf("%v\n got %q\nwant %q", err, out, want)
	}
	if out, err := runCLI(t, dir, "routes", "--json"); err != nil || !strings.HasSuffix(out, `{"deprecated":true}}}}`) {
		t.Errorf("%v %q", err, out)
	}
	for _, args := range [][]string{{"routes"}, {"routes", "--json"}, {"info"}} {
		c := newRootCmd()
		var errs bytes.Buffer
		c.SetOut(deaf{})
		c.SetErr(&errs)
		c.SetArgs(args)
		if err := c.Execute(); !errors.Is(err, io.ErrClosedPipe) || strings.Contains(errs.String(), "Usage:") {
			t.Errorf("%v into a closed pipe: %v %s", args, err, errs.String())
		}
	}
	write(t, dir, "api.json", `{"paths":5}`)
	if _, err := runCLI(t, dir, "routes"); err == nil || !strings.Contains(err.Error(), "reading the OpenAPI document") {
		t.Errorf("no OpenAPI: %v", err)
	}
	write(t, dir, "build_fails", "")
	if _, err := runCLI(t, dir, "routes"); err == nil || !strings.Contains(err.Error(), "build failed") {
		t.Errorf("no build: %v", err)
	}
}

func TestInfoCommand(t *testing.T) {
	where := "#!/bin/sh\necho \"%s in $(pwd -P)\"\n"
	bin := fakePath(t, map[string]string{
		"go":   "#!/bin/sh\necho go1.99.1\necho plan9\necho arm\n",
		"node": strings.ReplaceAll(where, "%s", "v22"), "npm": strings.ReplaceAll(where, "%s", "v10"),
	})
	dir := t.TempDir()
	head := "Aemeath CLI    " + resolveVersion() + "\n  tested with  framework " + frameworkVersion + " (accepts " + minFrameworkVersion + " and later)\n"
	check := func(step, want string) {
		t.Helper()
		if out, err := runCLI(t, dir, "info"); err != nil || out != want {
			t.Errorf("%s: %v\n got %q\nwant %q", step, err, out, want)
		}
	}
	check("no project", head+"Go             go1.99.1 plan9/arm\nProject        none (no go.mod in this folder)\n")
	write(t, dir, "go.mod", "// nothing yet\n")
	write(t, dir, "web", "a file")
	check("an empty go.mod", head+"Go             go1.99.1 plan9/arm\nProject        \n  framework    not required in go.mod\n  template     api, guessed from the files\n")
	drop(dir, "web")
	write(t, dir, "go.mod", "module shop\n\nrequire github.com/naufalraism/aemeath v0.30.0\n")
	write(t, dir, "main.go", "package main\n\nimport _ \"github.com/naufalraism/aemeath/db/mysql\"\n")
	check("a database", head+"Go             go1.99.1 plan9/arm\nProject        shop\n  framework    v0.30.0\n  template     db (mysql), guessed from the files\n")
	write(t, dir, "web/src/api/hooks.ts", "")
	real, _ := filepath.EvalSymlinks(dir)
	full := "Project        shop\n  framework    v0.30.0\n  template     fullstack (mysql), guessed from the files\n  TypeScript   web/src/api (hooks.ts)\n"
	check("a frontend", head+"Go             go1.99.1 plan9/arm\n"+full+"Node / npm     v22 in "+real+" / v10 in "+real+"\n")
	drop(bin, "node", "npm")
	write(t, bin, "go", "")
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\necho warning\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	check("a go that says something else", head+"Go             not found in PATH\n"+full+"Node / npm     node not found / npm not found\n")
	if got := goVersion(); got != "1.27" {
		t.Errorf("goVersion: %s", got)
	}
	drop(bin, "go")
	if got := goVersion(); got != "1.27" {
		t.Errorf("goVersion without go: %s", got)
	}
}

func TestTheTemplatesAreListedInOrder(t *testing.T) {
	for range 30 { // a map has another order each time
		if got := templateNames(); got != "api, db, fullstack" {
			t.Fatal(got)
		}
	}
}

func TestVersionOfTheCLI(t *testing.T) {
	at := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	for _, c := range []struct {
		built string
		info  *debug.BuildInfo
		want  string
	}{
		{"v1.0.0", at("v2.0.0"), "v1.0.0"}, {"dev", at("v2.0.0"), "v2.0.0"},
		{"dev", at("(devel)"), "dev"}, {"dev", at(""), "dev"}, {"dev", nil, "dev"},
	} {
		if got := versionOf(c.built, c.info); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestNewCommandStepByStep(t *testing.T) {
	bin := fakePath(t, map[string]string{"go": goScript})
	write(t, bin, "goenv", "go1.99.1\n")
	t.Setenv("GOENV", filepath.Join(bin, "goenv"))
	fails := filepath.Join(bin, "fails")
	t.Setenv("TIDY_FAILS", fails)
	base := t.TempDir()
	real, _ := filepath.EvalSymlinks(base)
	check := func(want string, args ...string) {
		t.Helper()
		out, err := runCLI(t, base, append([]string{"new"}, args...)...)
		if out = strings.ReplaceAll(out, real, "BASE"); err != nil || out != want {
			t.Errorf("%v: %v\n got %q\nwant %q", args, err, out, want)
		}
	}
	const tidy = "📦 Running go mod tidy ...\ntidy in BASE/%s\ntidy says\n"
	const help = "💡 All commands: aemeath help   (details: aemeath <command> --help)\n"
	check("✨ Project \"one\" created in one (template: api)\n"+strings.ReplaceAll(tidy, "%s", "one")+"👉 Next:\n     cd one\n     aemeath dev\n"+help, "one")
	if src, _ := os.ReadFile(filepath.Join(base, "one", "go.mod")); !strings.Contains(string(src), "\ngo 1.99\n") || strings.Contains(string(src), "replace") {
		t.Errorf("go.mod:\n%s", src)
	}
	web := "👉 Next, in one terminal:\n     cd %s\n     aemeath dev --ts-out web/src/api\n   and in a second one:\n     cd %s/web\n     npm install\n     npm run dev      (then open http://localhost:5173)\n"
	full := func(name, middle string) string {
		out, err := runCLI(t, t.TempDir(), "new", name, "-t", "db", "--no-tidy") // for what it says of the resource
		if err != nil {
			t.Fatal(err)
		}
		resource := out[strings.Index(out, "\n")+1 : strings.Index(out, "👉 Next:")]
		resource = strings.ReplaceAll(resource, "/tasks", "/api/tasks")
		return "✨ Project \"" + name + "\" created in " + name + " (template: fullstack)\n" + resource + strings.ReplaceAll(tidy, "%s", name) + middle + strings.ReplaceAll(web, "%s", name) + help
	}
	const generating = "📝 Generating the TypeScript client, Zod schemas and hooks ...\ngo err\n"
	check(full("two", generating), "two", "-t", "fullstack")
	if got := files(t, filepath.Join(base, "two", "web", "src", "api")); got != "/client.ts /hooks.ts /schemas.ts" {
		t.Errorf("wrote %s", got)
	}
	drop(bin, "program")
	check(full("three", generating+"no program\n⚠️  Could not generate them now: build failed (see the errors above): exit status 1\n👉 Then generate them:\n     cd three\n     aemeath ts --out web/src/api\n"), "three", "-t", "fullstack")

	write(t, bin, "fails", "")
	if out, err := runCLI(t, base, "new", "four"); err == nil || !strings.Contains(err.Error(), "the project was created, but 'go mod tidy' failed") || strings.Contains(out, "Next") {
		t.Errorf("%v %s", err, out)
	}
	if out, _ := runCLI(t, base, "new", "--help"); strings.Contains(out, "--no-zod") {
		t.Errorf("--no-zod is only there to say where it belongs:\n%s", out)
	}

	// sqlite is what a project gets without --database.
	for _, name := range []string{"a", "b"} {
		args := []string{"new", "shop", "-t", "db", "--no-tidy"}
		if name == "b" {
			args = append(args, "--database", "sqlite")
		}
		dir := filepath.Join(base, name)
		_ = os.Mkdir(dir, 0o755)
		if _, err := runCLI(t, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	if a, b := contents(t, filepath.Join(base, "a")), contents(t, filepath.Join(base, "b")); a != b {
		t.Errorf("not the same:\n%s\n%s", a, b)
	}
}

func contents(t *testing.T, dir string) string {
	t.Helper()
	var all strings.Builder
	for _, f := range strings.Fields(files(t, dir)) {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		all.WriteString(f + "\n" + string(b))
	}
	return all.String()
}

func TestWritingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := writeFile(filepath.Join(dir, strings.Repeat("n", 300)), nil, false); err == nil || strings.Contains(err.Error(), "already exists") {
		t.Errorf("a name no disk takes: %v", err)
	}
	write(t, dir, "mine", "old")
	if err := writeFile(filepath.Join(dir, "mine"), nil, false); err == nil || !strings.Contains(err.Error(), "already exists (use --force") {
		t.Errorf("%v", err)
	}
	// With --force, a file that was there stays when a later one fails.
	n := 0
	old := writeTo
	defer func() { writeTo = old }()
	writeTo = func(f *os.File, b []byte) (int, error) {
		if n++; n == 3 {
			return 0, errFull
		}
		return f.Write(b)
	}
	err := writeFiles([]newFile{{filepath.Join(dir, "mine"), []byte("new")}, {filepath.Join(dir, "x"), nil}, {filepath.Join(dir, "y"), nil}}, true)
	if got := files(t, dir); !errors.Is(err, errFull) || got != "/mine" {
		t.Errorf("%v, left %s", err, got)
	}
}

func TestSmallQuestionsAboutAProject(t *testing.T) {
	dir := t.TempDir()
	if servesDocs(dir) || detectDatabase(dir) != dbSQLite || openedDatabases(dir) != nil || projectDatabase(dir) != "" || modulePath(dir) != "" || checkFramework(dir) != nil {
		t.Error("a folder without files")
	}
	if v, replaced := projectFramework(dir); v != "" || replaced {
		t.Errorf("%q %v", v, replaced)
	}
	for kind, want := range map[string]bool{"sqlite": true, "postgres": true, "mysql": true, "": false, "oracle": false} {
		if validDatabase(kind) != want {
			t.Errorf("%q: %v", kind, !want)
		}
	}
	var out bytes.Buffer
	write(t, dir, "web/vite.config.ts", "export default {}\n")
	if printNotForwarded(&out, dir, "/tasks"); out.Len() > 0 {
		t.Errorf("no proxy to say anything about: %s", out.String())
	}
	write(t, dir, "web/vite.config.ts", "proxy: { '/api': 'x' }\n")
	if printNotForwarded(&out, dir, "/tasks"); !strings.Contains(out.String(), "cannot reach /tasks") {
		t.Errorf("%s", out.String())
	}
	for in, want := range map[string]string{"APIKey": "api-keys", "a1B": "a1-bs", "HTMLParser": "html-parsers", "aB": "a-bs", "AB": "abs", "ABc": "a-bcs"} {
		if n, err := parseName(in); err != nil || n.Route != want {
			t.Errorf("%s: %s %v, want %s", in, n.Route, err, want)
		}
	}
	for src, want := range map[string]string{"exported=1": "exported=1", "export A=1": "A=1", "export\tA=1": "A=1", "export=1": "export=1"} {
		if got, err := parseDotEnv(src); err != nil || !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q %v", src, got, err)
		}
	}
}

func TestAFileThatCannotBeReplacedStays(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "main.go", "package main\n\nimport \"github.com/naufalraism/aemeath\"\n\nfunc main() {\n\tapp := aemeath.New()\n\t_ = app.Listen(\":1\")\n}\n")
	before := contents(t, dir)
	fullDisk(t)
	if res, err := wireMain(dir, dbPluginWire(dbSQLite)); !errors.Is(err, errFull) {
		t.Errorf("%+v %v", res, err)
	}
	if after := contents(t, dir); after != before {
		t.Errorf("%s", after)
	}
}
