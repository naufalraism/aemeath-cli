package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What the commands print, as a user sees it, from the first one to the
// mistakes. UPDATE_TRANSCRIPT=1 writes testdata/transcript.txt again: read the
// difference before you commit it.
func TestTranscript(t *testing.T) {
	file, err := filepath.Abs(filepath.Join("testdata", "transcript.txt")) // run changes the folder
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var got strings.Builder
	run := func(in, line string) {
		t.Helper()
		out, err := runCLI(t, filepath.Join(dir, in), strings.Fields(line)...)
		got.WriteString(in + "> aemeath " + line + "\n" + out)
		if err != nil {
			got.WriteString("ERROR " + err.Error() + "\n")
		}
		got.WriteString("\n")
	}
	run("", "new app --no-tidy")
	run("", "new app --no-tidy")
	run("", "new web -t fullstack --no-tidy")
	run("", "new nope -t nope --no-tidy")
	run("app", "generate api Note")
	run("app", "generate api Note")
	run("app", "generate api Note --force")
	run("app", "generate api ProductItem --prefix api/v1/ --auth --no-test")
	run("app", "generate api Tag --no-wire")
	run("app", "generate api Order --db --no-wire --database postgres")
	run("app", "generate api Book --db")
	run("app", "generate api Book --db --force")
	run("app", "generate api Shelf --db --database mysql")
	run("app", "generate api Cat --database mysql")
	run("app", "generate api Cat --db --database oracle")
	run("app", "generate api Cat --prefix /a/../b")
	run("app", "generate api Cat --prefix /./b")
	run("app", "generate api Cat --prefix /a?b")
	run("app", "generate api 9lives")
	run("app", "generate api é")
	run("app", "generate api --")
	run("app", "generate api -- -_-")
	run("app", "generate api con")
	run("app", "generate api "+strings.Repeat("a", 64)+" --no-wire --no-test")
	run("app", "generate api "+strings.Repeat("a", 65))
	run("app", "generate api")
	run("app", "generate job SendMail")
	run("app", "generate job SendMail")
	run("app", "generate job Clean --no-wire")
	run("app", "generate job Clean2")
	run("app", "generate job 9")
	run("app", "generate model Shelf --force")
	run("app", "generate model Car")
	run("app", "generate model Car")
	run("app", "generate model 9")
	run("app", "generate middleware Audit")
	run("app", "generate middleware Audit")
	run("app", "generate middleware 9")
	run("app", "generate test Tag --force")
	run("app", "generate test Tag")
	run("app", "generate test Zoo --auth --prefix /api")
	run("app", "generate test 9")
	run("app", "generate test Zoo2 --prefix /../x")
	run("app", "generate docker")
	run("app", "generate docker")
	run("web", "generate api Photo")
	run("web", "generate api Asset")
	run("web", "generate api Photo2 --prefix /api")
	run("web", "generate docker")
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"generate api Note", "generate job Mail", "generate model Car", "generate middleware Audit", "generate test Note", "generate docker", "upgrade"} {
		run("empty", line)
	}
	write(t, dir, "broken/go.mod", "module x\n\ngo 1.27\n")
	write(t, dir, "broken/main.go", "package main\n\nfunc main() {\n")
	run("broken", "generate api Note")
	run("broken", "generate job Mail")
	run("broken", "generate model Car")

	text := got.String()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		text = strings.ReplaceAll(text, real, "DIR")
	}
	text = strings.ReplaceAll(text, dir, "DIR")
	text = strings.ReplaceAll(text, `\`, "/") // paths on Windows
	text = strings.ReplaceAll(strings.ReplaceAll(text, frameworkVersion, "FRAMEWORK"), "\r\n", "\n")
	if os.Getenv("UPDATE_TRANSCRIPT") != "" {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	g, w := strings.Split(text, "\n"), strings.Split(strings.ReplaceAll(string(want), "\r\n", "\n"), "\n")
	command := ""
	for i := range max(len(g), len(w)) {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if strings.Contains(b, "> aemeath ") {
			command = b
		}
		if a != b {
			t.Fatalf("line %d, %s\nprints %q\nwant   %q", i+1, command, a, b)
		}
	}
}
