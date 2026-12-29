package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// main may start another program before app.Listen, such as a CSS watcher. It
// lives on and has the output open: "aemeath dev" waited for its end.
func TestGenerateDoesNotWaitForWhatMainStarted(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.25\n")
	write(t, dir, "main.go", `package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func main() {
	if len(os.Args) > 1 {
		time.Sleep(20 * time.Second)
		return
	}
	child := exec.Command(os.Args[0], "child")
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		panic(err)
	}
	if os.Getenv("FAIL") != "" {
		os.Exit(3)
	}
	for _, name := range []string{"client.ts", "schemas.ts", "hooks.ts"} {
		_ = os.WriteFile(filepath.Join(os.Getenv("AEMEATH_TS_OUT"), name), nil, 0o644)
	}
	_ = os.WriteFile(os.Getenv("AEMEATH_OPENAPI_OUT"), []byte("{}"), 0o644)
}
`)
	// Not in t.TempDir: Windows cannot delete a program that still runs.
	tmp, err := os.MkdirTemp("", "aemeath-child-")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, binaryName("app"))
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	run := t.TempDir() // the child's working folder may not be deleted either
	start := time.Now()
	res, err := generate(context.Background(), bin, os.TempDir(), genOptions{outDir: run})
	if err != nil || !bytes.Equal(res.openAPI, []byte("{}")) {
		t.Errorf("%s %v", res.openAPI, err)
	}
	// One that fails still says so.
	t.Setenv("FAIL", "1")
	if _, err := generate(context.Background(), bin, os.TempDir(), genOptions{}); err == nil || errors.Is(err, exec.ErrWaitDelay) || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("a program that failed: %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}
