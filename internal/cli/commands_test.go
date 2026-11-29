package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The ts command as a user runs it: from the project directory, with --out.
// buildAndGenerate has its own tests; this checks the command around it
// (flags, the directory it builds, what it prints).
func TestTheTSCommandWritesTheFilesAndSaysWhatToInstall(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	dir := writeProject(t, fmt.Sprintf(tsProgram, "v1"))
	t.Chdir(dir)
	out := filepath.Join(t.TempDir(), "api")
	root := newRootCmd()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"ts", "--out", out})
	if err := root.Execute(); err != nil {
		t.Fatalf("aemeath ts: %v\n%s%s", err, stdout.String(), stderr.String())
	}
	for _, name := range tsFiles {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
	for _, want := range []string{"Wrote client.ts, schemas.ts, hooks.ts to " + out, "'zod'", "@tanstack/react-query"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, stdout.String())
		}
	}

	// Without a Go project there is nothing to build: an error, not a panic.
	t.Chdir(t.TempDir())
	root = newRootCmd()
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"ts"})
	if err := root.Execute(); err == nil {
		t.Error("aemeath ts outside a project did not fail")
	}
}

// Execute is what main calls: 0 when the command worked, 1 when it failed.
func TestExecuteReturnsTheExitCode(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	stdout, stderr := os.Stdout, os.Stderr
	devnull, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	os.Stdout, os.Stderr = devnull, devnull
	t.Cleanup(func() { os.Stdout, os.Stderr = stdout, stderr; _ = devnull.Close() })

	for args, want := range map[string]int{"--version": 0, "--help": 0, "no-such-command": 1, "new": 1} {
		os.Args = append([]string{"aemeath"}, strings.Fields(args)...)
		if got := Execute(); got != want {
			t.Errorf("aemeath %s: exit code %d, want %d", args, got, want)
		}
	}
}

// When a file cannot be replaced (a directory has its name), atomicWrite
// reports it and leaves no temporary file in the user's project.
func TestAtomicWriteReportsAFailedReplaceAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := atomicWrite(path, []byte("package main\n"))
	if err == nil || !strings.Contains(err.Error(), "replacing "+path) {
		t.Fatalf("atomicWrite onto a directory: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temporary file %s left behind", e.Name())
		}
	}
}
