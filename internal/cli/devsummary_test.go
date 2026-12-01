package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naufalraism/aemeath-cli/internal/apidiff"
)

// A program that honors the framework's contract (v0.25.0): with
// AEMEATH_TS_OUT it writes the TypeScript files and, with
// AEMEATH_OPENAPI_OUT, its OpenAPI document, then exits.
const openAPIProgram = `package main

import (
	"net/http"
	"os"
	"path/filepath"
)

const doc = ` + "`%s`" + `

func main() {
	if dir := os.Getenv("AEMEATH_TS_OUT"); dir != "" {
		for _, f := range []string{"client.ts", "schemas.ts", "hooks.ts"} {
			_ = os.WriteFile(filepath.Join(dir, f), []byte("// "+f+"\n"), 0o644)
		}
		if p := os.Getenv("AEMEATH_OPENAPI_OUT"); p != "" {
			_ = os.WriteFile(p, []byte(doc), 0o644)
		}
		return
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("up")) })
	_ = http.ListenAndServe(":"+os.Getenv("PORT"), nil)
}
`

func usersDoc(secure bool, fields ...string) string {
	props := []string{}
	for _, f := range fields {
		props = append(props, fmt.Sprintf(`"%s":{"type":"string"}`, f))
	}
	sec := ""
	if secure {
		sec = `,"security":[{"bearerAuth":[]}]`
	}
	return fmt.Sprintf(`{"openapi":"3.0.3","paths":{"/users":{"post":{"requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{%s},"required":["%s"]}}}},"responses":{"201":{"description":"OK"}}%s}}}}`,
		strings.Join(props, ","), strings.Join(fields, `","`), sec)
}

// aemeathProject writes a project whose go.mod uses a local framework
// checkout (so dev trusts it to honor the variables) and returns its main.go.
func aemeathProject(t *testing.T, dir, doc string) string {
	t.Helper()
	fw := filepath.Join(dir, "fw")
	_ = os.MkdirAll(fw, 0o755)
	_ = os.WriteFile(filepath.Join(fw, "go.mod"), []byte("module github.com/naufalraism/aemeath\n\ngo 1.22\n"), 0o644)
	gomod := "module devsum\n\ngo 1.22\n\nrequire github.com/naufalraism/aemeath v0.0.0\n\nreplace github.com/naufalraism/aemeath => ./fw\n"
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644)
	mainGo := filepath.Join(dir, "main.go")
	_ = os.WriteFile(mainGo, fmt.Appendf(nil, openAPIProgram, doc), 0o644)
	return mainGo
}

// After a rebuild, dev says what changed in the API; the first build only
// remembers it.
func TestDevSaysWhatChangedInTheAPI(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	mainGo := aemeathProject(t, dir, usersDoc(true, "name"))
	port := freePort(t)
	t.Setenv("PORT", port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out lockedBuffer
	finished := make(chan error, 1)
	go func() {
		finished <- runDev(ctx, devOptions{dir: dir, pkg: ".", summary: true, debounce: 100 * time.Millisecond, stdout: &out, stderr: &out})
	}()
	waitFor(t, "the first build to be served", func() bool { return fetch(port) == "up" })
	if strings.Contains(out.String(), "API changes") {
		t.Fatalf("the first build printed a summary:\n%s", out.String())
	}

	_ = os.WriteFile(mainGo, fmt.Appendf(nil, openAPIProgram, usersDoc(false, "name", "phone")), 0o644)
	waitFor(t, "the summary", func() bool { return strings.Contains(out.String(), "API changes") })
	waitFor(t, "the whole summary", func() bool { return strings.Contains(out.String(), "(1 security, 1 breaking)") })
	for _, want := range []string{
		"🔓 POST /users: no longer requires login (RequireAuth was removed)",
		`❌ POST /users: new required request field "phone": requests without it get 422`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the summary lacks %q:\n%s", want, out.String())
		}
	}
	cancel()
	<-finished
}

// A project on a framework older than v0.25.0 is told once why there is no
// summary, and its program is not run for it.
func TestDevExplainsWhyThereIsNoSummary(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module old\n\ngo 1.22\n\nrequire github.com/naufalraism/aemeath v0.24.0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() { this is not go }\n"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	var out lockedBuffer
	done := make(chan error, 1)
	go func() { done <- runDev(ctx, devOptions{dir: dir, pkg: ".", summary: true, stdout: &out, stderr: &out}) }()
	waitFor(t, "the build to fail", func() bool { return strings.Contains(out.String(), "Build failed") })
	cancel()
	<-done
	if got := strings.Count(out.String(), "No API change summary"); got != 1 {
		t.Errorf("the reason was given %d times:\n%s", got, out.String())
	}
	if !strings.Contains(out.String(), "uses Aemeath v0.24.0; it needs v0.25.0 or later") {
		t.Errorf("no reason:\n%s", out.String())
	}
}

// --no-zod leaves schemas.ts out of the output folder.
func TestTSWithoutZodWritesNoSchemas(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	aemeathProject(t, dir, usersDoc(false, "name"))
	out := filepath.Join(t.TempDir(), "api")
	var log lockedBuffer
	res, err := buildAndRun(context.Background(), dir, ".", genOptions{outDir: out, noZod: true}, &log, &log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	for name, want := range map[string]bool{"client.ts": true, "hooks.ts": true, "schemas.ts": false} {
		if _, err := os.Stat(filepath.Join(out, name)); (err == nil) != want {
			t.Errorf("%s written = %v, want %v", name, err == nil, want)
		}
	}
	if !strings.Contains(string(res.openAPI), `"/users"`) {
		t.Errorf("the OpenAPI document was not returned: %q", res.openAPI)
	}
}

// "new --no-zod" is refused with the way to get a client without Zod.
func TestNewNoZodExplainsWhereItBelongs(t *testing.T) {
	for tmpl, want := range map[string]string{
		"fullstack": "uses Zod in web/src/App.tsx",
		"api":       "the api template writes no TypeScript",
	} {
		dir := t.TempDir()
		root := newRootCmd()
		var out lockedBuffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs([]string{"new", filepath.Join(dir, "x"), "-t", tmpl, "--no-zod", "--no-tidy"})
		if err := root.Execute(); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "aemeath ts") {
			t.Errorf("%s: %v", tmpl, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
			t.Errorf("%s: a project was created", tmpl)
		}
	}
}

// The summary shown in the README is what dev prints for that change.
func TestReadmeSummaryIsReal(t *testing.T) {
	before := usersDoc(true, "name")
	after := strings.Replace(usersDoc(false, "name", "phone"), `"paths":{`, `"paths":{"/stats":{"get":{"responses":{"200":{"description":"OK"}}}},`, 1)
	changes, err := apidiff.Compare([]byte(before), []byte(after))
	if err != nil {
		t.Fatal(err)
	}
	got := apidiff.Summary(changes, 15)
	readme, _ := os.ReadFile(filepath.Join("..", "..", "README.md"))
	_, rest, _ := strings.Cut(string(readme), "```text\n📋")
	block, _, _ := strings.Cut(rest, "```")
	if want := "📋" + block; got != want {
		t.Errorf("dev prints:\n%s\nthe README shows:\n%s", got, want)
	}
}
