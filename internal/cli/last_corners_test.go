package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The commands as they are typed, through their flags.
func TestTSAndInfoAsTyped(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	_ = aemeathProject(t, dir, "{}")
	program(t, dir, "", "")
	for flag, files := range map[string]string{"": "client.ts hooks.ts schemas.ts", "--no-zod": "client.ts hooks.ts"} {
		out := filepath.Join(t.TempDir(), "api")
		args := []string{"ts", "--out", out}
		if flag != "" {
			args = append(args, flag)
		}
		said, err := runCLI(t, dir, args...)
		if err != nil {
			t.Fatalf("%v\n%s", err, said)
		}
		var got []string
		entries, _ := os.ReadDir(out)
		for _, e := range entries {
			got = append(got, e.Name())
		}
		if strings.Join(got, " ") != files || strings.Contains(said, "Use --no-zod") != (flag == "") {
			t.Errorf("%q wrote %v:\n%s", flag, got, said)
		}
	}
	said, err := runCLI(t, dir, "info")
	if err != nil || !strings.Contains(said, "Aemeath CLI") || !strings.Contains(said, "replaced by a local checkout") {
		t.Errorf("info: %v\n%s", err, said)
	}
}

// A folder in the way of what is written is an error, and the rest stays.
func TestSomethingInTheWay(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
	write(t, dir, "handlers", "a file where the folder goes")
	if _, err := runCLI(t, dir, "generate", "api", "Note"); err == nil || files(t, dir) != "/go.mod /handlers" {
		t.Errorf("%v, left %s", err, files(t, dir))
	}
	if err := os.Mkdir(filepath.Join(dir, "main.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "handlers")); err != nil {
		t.Fatal(err)
	}
	said, err := runCLI(t, dir, "generate", "api", "Note")
	if err != nil || !strings.Contains(said, "Could not edit main.go") || !strings.Contains(said, "handlers.NoteHandler(app)") {
		t.Errorf("main.go is a folder: %v\n%s", err, said)
	}
	if err := atomicWrite(filepath.Join(dir, "main.go"), nil); err == nil {
		t.Error("a file written over a folder")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".aemeath-*")); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
	if err := copyChanged(dir, filepath.Join(dir, "go.mod", "x"), nil); err == nil {
		t.Error("a folder below a file")
	}
}

// A server that cannot be started, or asked to stop, does not hold dev up.
func TestDevWithAServerThatDoesNotListen(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.22\n")
	write(t, dir, "main.go", "package main\n\nimport \"time\"\n\nfunc main() { time.Sleep(time.Hour) }\n")
	r := &runner{dir: dir, pkg: ".", bin: filepath.Join(t.TempDir(), binaryName("app")), stdout: io.Discard, stderr: io.Discard}
	if err := r.build(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.start(os.Environ()); err != nil {
		t.Fatal(err)
	}
	if err := r.cmd.Process.Kill(); err != nil { // gone before it is asked
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	r.stop(5 * time.Second)
	if r.cmd != nil || time.Since(start) > 4*time.Second {
		t.Errorf("stop took %v", time.Since(start))
	}
}
