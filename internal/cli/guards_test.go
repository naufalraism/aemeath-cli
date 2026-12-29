package cli

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNamesAtTheEdges(t *testing.T) {
	for raw, want := range map[string]Names{
		"  Note  ":     {"Note", "note", "note", "notes"},
		"product item": {"ProductItem", "productItem", "productitem", "product-items"},
		"v2Api":        {"V2Api", "v2Api", "v2api", "v2-apis"},
		"--":           {}, "a--b": {"AB", "aB", "ab", "a-bs"},
		"APIKey": {"ApiKey", "apiKey", "apikey", "api-keys"},
		"ABC":    {"Abc", "abc", "abc", "abcs"},
		"day":    {"Day", "day", "day", "days"},
		"city9":  {"City9", "city9", "city9", "city9s"},
		"y":      {"Y", "y", "y", "ys"},
		"\x7f":   {}, "a\x7f": {}, "aé": {}, "é": {}, "9": {}, "a9": {"A9", "a9", "a9", "a9s"},
	} {
		got, err := parseName(raw)
		if got != want || (err != nil) != (want == Names{}) {
			t.Errorf("%q: %+v %v", raw, got, err)
		}
	}
}

func TestDotEnvAtTheEdges(t *testing.T) {
	for src, want := range map[string]string{
		"A=b #c": "A=b", "A=b\t#c": "A=b", "A=b#c": "A=b#c", "A=#fff": "A=#fff", "A= #c": "A=", "A=": "A=",
		"export A=1": "A=1", "export\tA=1": "A=1", "exportA=1": "exportA=1", "export=1": "export=1",
		`A="b" #c`: "A=b", `A=""`: "A=", `A="`: "ERR", "A": "ERR", "9A=1": "ERR", "=1": "ERR", "\xff\xfeA\x00=\x001\x00": "A=1", "\xff\xfeA\x00=\x001\x00x": "A=1",
	} {
		got, err := parseDotEnv(src)
		if s := strings.Join(got, "|"); (err != nil) != (want == "ERR") || err == nil && s != want {
			t.Errorf("%q: %q %v", src, s, err)
		}
	}
	dir := t.TempDir()
	write(t, dir, ".env", "broken")
	if _, _, err := serverEnv(dir); err == nil {
		t.Error("a broken .env is no error")
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d", ".env"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := serverEnv(filepath.Join(dir, "d")); err == nil {
		t.Error("a .env that cannot be read is no error")
	}
}

func TestVersionsAtTheEdges(t *testing.T) {
	for _, c := range []struct {
		a, b string
		less bool
	}{
		{"v1.2.3", "v1.2.3", false}, {"v1.2.3-rc.1", "v1.2.3", true}, {"v1.2.3", "v1.2.3-rc.1", false}, {"v1.2.3-a", "v1.2.3-b", false},
		{"v1.2.3+x", "v1.2.4", true}, {"v1.2.4", "v1.2.3+incompatible", false}, {"v1.9.0", "v1.10.0", true}, {"v2.0.0", "v1.9.9", false},
	} {
		if got := versionLess(c.a, c.b); got != c.less {
			t.Errorf("%s < %s: %v", c.a, c.b, got)
		}
	}
}

func TestRoutesTable(t *testing.T) {
	var out strings.Builder
	doc := `{"paths":{"/b":{"get":{"summary":"B"}},"/a":{"parameters":[],"delete":{},"post":{"security":[{"x":[]}],"summary":"P"},"get":{"deprecated":true,"summary":"G"},"put":{"deprecated":true}}}}`
	if err := printRoutes(&out, []byte(doc)); err != nil {
		t.Fatal(err)
	}
	want := `METHOD  PATH  LOGIN  SUMMARY
GET     /a           (deprecated) G
POST    /a    yes    P
PUT     /a           (deprecated)
DELETE  /a           
GET     /b           B

5 routes, 1 requires login (RequireAuth).
`
	if out.String() != want {
		t.Errorf("%s", out.String())
	}
	for _, bad := range []string{"{", `{"paths":{"/a":{"get":3}}}`} {
		if err := printRoutes(io.Discard, []byte(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	if err := printRoutes(brokenWriter{}, []byte(doc)); err == nil {
		t.Error("a table that cannot be written is no error")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// fakeGo puts a go command in PATH that prints out and ends with code.
func fakeGo(t *testing.T, out string, code string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$GOPROXY\" = off ] || { echo network; exit 9; }\n[ -f go.mod ] || { echo folder; exit 9; }\ncat <<'EOF'\n" + out + "\nEOF\nexit " + code + "\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDoctorTidy(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n")
	for _, c := range []struct {
		out, code string
		status    status
		what      string
	}{
		{"", "0", statusOK, "go.mod and go.sum are tidy"},
		{"go: x: module lookup disabled by GOPROXY", "1", statusSkip, "not downloaded yet"},
		{"go: cannot find, GOPROXY=off", "1", statusSkip, "not downloaded yet"},
		{"diff current/go.mod tidy/go.mod", "1", statusWarn, "is not tidy"},
		{"x\n+require a", "1", statusWarn, "is not tidy"},
		{"x\n-require a", "1", statusWarn, "is not tidy"},
		{"go: errors parsing go.mod:\nmore", "1", statusWarn, "go mod tidy -diff failed: go: errors parsing go.mod:"},
	} {
		fakeGo(t, c.out, c.code)
		f := checkTidy(t.Context(), dir)
		if f.status != c.status || !strings.Contains(f.what, c.what) || strings.Contains(f.what, "more") {
			t.Errorf("%q: %+v", c.out, f)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if f := checkTidy(ctx, dir); f.status != statusSkip || !strings.Contains(f.what, "took too long") {
		t.Errorf("stopped: %+v", f)
	}
}

func TestDoctorAtTheEdges(t *testing.T) {
	expect := func(what string, f finding, st status, text string) {
		t.Helper()
		if f.status != st || (text == "") != (f.what == "") || !strings.Contains(f.what, text) {
			t.Errorf("%s: %+v", what, f)
		}
	}
	dir := t.TempDir()
	expect("no Go", checkGo(projectInfo{}), statusFail, "not in PATH")
	expect("Go", checkGo(projectInfo{Go: "1.27"}), statusOK, "Go 1.27")
	expect("no main.go", checkMarkers(dir), statusSkip, "main.go not found")
	expect("no Dockerfile", checkDockerfile(dir), statusOK, "")
	write(t, dir, "main.go", "package main\n\nfunc main() {\n\t// "+markerPlugins+"\n\t// "+markerHandlers+"\n}\n")
	expect("both markers", checkMarkers(dir), statusOK, "has the markers")
	write(t, dir, "Dockerfile", "FROM golang:1.20\n")
	expect("no go.mod", checkDockerfile(dir), statusOK, "")
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
	write(t, dir, "Dockerfile", "FROM scratch\n")
	expect("no Go in it", checkDockerfile(dir), statusOK, "")
	expect("no .env at all", checkGitignore(t.Context(), dir), statusOK, "")

	secret := strings.Repeat("x", 32)
	write(t, dir, ".env", "A_SECRET="+secret+"\nB_SECRET="+secret[1:]+"\nC_SECRET=\nDATABASE_URL=x\nPLAIN=x\nZ_TOKEN=x\n")
	got := checkDotEnv(dir, readEnvFile(filepath.Join(dir, ".env")))
	if len(got) != 2 || got[0].status != statusOK || got[1].what != "B_SECRET, Z_TOKEN in .env is shorter than 32 characters" {
		t.Errorf("secrets: %+v", got)
	}
	write(t, dir, ".env", "A=1\n")
	if got := checkDotEnv(dir, readEnvFile(filepath.Join(dir, ".env"))); len(got) != 1 {
		t.Errorf("no secret: %+v", got)
	}
	if got := checkDotEnv(t.TempDir(), nil); got != nil {
		t.Errorf("no file: %+v", got)
	}

	t.Setenv("DATABASE_URL", "")
	_ = os.Unsetenv("DATABASE_URL")
	expect("no database", checkDatabase(projectInfo{Database: "sqlite"}, nil), statusOK, "")
	for _, db := range []string{"postgres", "mysql"} {
		expect("no URL", checkDatabase(projectInfo{Database: db}, nil), statusWarn, "DATABASE_URL is not set: the app cannot reach "+db)
	}
	expect("a URL of nothing", checkDatabase(projectInfo{Database: "postgres"}, map[string]string{"DATABASE_URL": "::"}), statusSkip, "could not be read")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "postgres://u:p@" + l.Addr().String() + "/x"
	expect("up", checkDatabase(projectInfo{Database: "postgres"}, map[string]string{"DATABASE_URL": url}), statusOK, "answers")
	_ = l.Close()
	expect("down", checkDatabase(projectInfo{Database: "postgres"}, map[string]string{"DATABASE_URL": url}), statusWarn, "does not answer")

	free := freePort(t)
	expect("a free port", checkPort(dir, map[string]string{"PORT": free}), statusOK, "is free")
	if !portFree(free) {
		t.Error("doctor keeps the port")
	}
}

// The numbers under the report, and the exit status that CI looks at.
func TestDoctorCountsAndExits(t *testing.T) {
	t.Setenv("PORT", freePort(t))
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n") // does not require the framework: one failure
	write(t, dir, "main.go", "package main\n\nfunc main() {\n\t// "+markerPlugins+"\n\t// "+markerHandlers+"\n}\n")
	t.Setenv("GOFLAGS", "-mod=mod")
	out, err := runCLI(t, dir, "doctor")
	if err == nil || err.Error() != "1 check(s) failed" || strings.Contains(out, "Error:") || !strings.Contains(out, "4 ok, 0 to look at, 1 failed.\n") {
		t.Errorf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "\n   👉 go get "+frameworkModule) || strings.Contains(out, "👉 \n") || strings.Contains(out, "  \n✅") {
		t.Errorf("the advice:\n%s", out)
	}
	_ = os.Remove(filepath.Join(dir, "main.go"))
	if out, _ := runCLI(t, dir, "doctor"); !strings.Contains(out, "3 ok, 0 to look at, 1 failed, 1 not checked.\n") {
		t.Errorf("one skipped:\n%s", out)
	}
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n\nrequire "+frameworkModule+" "+frameworkVersion+"\n\nreplace "+frameworkModule+" => ./fw\n")
	write(t, dir, "fw/go.mod", "module "+frameworkModule+"\n\ngo 1.27\n")
	write(t, dir, "main.go", "package main\n\nimport _ \""+frameworkModule+"\"\n\nfunc main() {\n\t// "+markerPlugins+"\n\t// "+markerHandlers+"\n}\n")
	write(t, dir, "fw/fw.go", "package aemeath\n")
	if out, err := runCLI(t, dir, "doctor"); err != nil || !strings.Contains(out, " 0 failed") {
		t.Errorf("nothing wrong: %v\n%s", err, out)
	}
	if out, err := runCLI(t, t.TempDir(), "doctor"); err == nil || !strings.Contains(out, "No go.mod here") || strings.Contains(out, "failed.\n") {
		t.Errorf("no project: %v\n%s", err, out)
	}
	if _, err := runDoctor(t.Context(), dir, false, brokenWriter{}); err == nil {
		t.Error("a report that cannot be written is no error")
	}
}

func TestDoctorOnline(t *testing.T) {
	for _, c := range []struct{ project, fw, cli, want string }{
		{"v0.22.0", "v0.30.0", "v99.0.0", "⚠️  framework v0.22.0; v0.30.0 is out|⚠️  CLI dev; v99.0.0 is out"},
		{"v0.30.0", "v0.30.0", "v0.0.0", "✅ framework v0.30.0 is the newest|✅ CLI dev is the newest"},
	} {
		fakeTools(t, c.fw, c.cli, "")
		var got []string
		for _, f := range checkOnline(t.Context(), projectOn(t, c.project)) {
			got = append(got, statusIcon[f.status]+" "+f.what)
		}
		if s := strings.ReplaceAll(strings.Join(got, "|"), resolveVersion(), "dev"); s != c.want {
			t.Errorf("%+v: %s", c, s)
		}
	}
}

// Nothing is left in the temporary folder, by dev, ts or doctor.
func TestNothingIsLeftBehind(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	left := func(what string) {
		t.Helper()
		m, _ := filepath.Glob(filepath.Join(tmp, "aemeath*"))
		if len(m) > 0 {
			t.Errorf("%s left %v", what, m)
		}
	}
	dir := t.TempDir()
	mainGo := aemeathProject(t, dir, usersDoc(false, "name"))
	write(t, dir, ".env", "A=1\nB=2\n")
	api := filepath.Join(dir, "web", "src", "api")
	if _, err := buildAndRun(t.Context(), dir, ".", genOptions{outDir: api}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	left("ts")
	if f := checkGeneratedTS(t.Context(), dir); f.status != statusOK {
		t.Errorf("%+v", f)
	}
	write(t, api, "client.ts", "old")
	_ = os.Remove(filepath.Join(api, "schemas.ts"))
	if f := checkGeneratedTS(t.Context(), dir); f.status != statusWarn || !strings.HasSuffix(f.what, ": client.ts") || !strings.Contains(f.fix, "--no-zod (") {
		t.Errorf("%+v", f)
	}
	_ = os.Remove(filepath.Join(api, "client.ts"))
	if f := checkGeneratedTS(t.Context(), dir); !strings.Contains(f.what, "is missing") {
		t.Errorf("%+v", f)
	}
	left("doctor")

	port := freePort(t)
	t.Setenv("PORT", port)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- runDev(ctx, devOptions{dir: dir, pkg: ".", tsOut: api, summary: true, stdout: &out, stderr: &out})
	}()
	waitFor(t, "the server", func() bool { return fetch(port) == "up" })
	src, _ := os.ReadFile(mainGo)
	write(t, dir, "sub/deep/note.txt", "x")
	write(t, dir, "x_test.go", "package main")
	if err := os.Chmod(mainGo, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond) // none of these is a change
	if n := strings.Count(out.String(), "🔨"); n != 1 {
		t.Errorf("built %d times:\n%s", n, out.String())
	}
	broken := bytes.Replace(src, []byte("package main"), []byte("package main\nvar x int = \"\""), 1)
	_ = os.WriteFile(mainGo, broken, 0o600)
	waitFor(t, "the failure", func() bool { return strings.Contains(out.String(), "The previous version keeps running") })
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	left("dev")
	text := out.String()
	at := -1
	for _, want := range []string{"⚡ Aemeath dev server", "🔨 Building", "📝 TypeScript files up to date in " + api, "📄 2 variable(s) from .env", "✅ Server running", "🔄 Change detected: " + mainGo, "❌ Build failed.", "👋 Stopping"} {
		i := strings.Index(text, want)
		if i <= at {
			t.Errorf("%q is missing or too early:\n%s", want, text)
		}
		at = i
	}
	for _, bad := range []string{"API change summary", "log.Fatal", "ended by itself"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q in:\n%s", bad, text)
		}
	}
}

func TestDevWithoutGo(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := runDev(t.Context(), devOptions{dir: t.TempDir(), stdout: io.Discard, stderr: io.Discard}); err == nil || !strings.Contains(err.Error(), "the go command was not found") {
		t.Error(err)
	}
}
