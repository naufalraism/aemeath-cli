package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A folder that appears with its files in it (a git checkout, an unzipped
// folder, one moved into the project) is a change: its files were there
// before dev watched the folder, so no event came for them.
func TestDevSeesAFolderThatArrivesWithItsFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.25\n")
	write(t, dir, "main.go", "package main\n\nimport \"time\"\n\nfunc main() { time.Sleep(time.Hour) }\n")
	ready := filepath.Join(t.TempDir(), "handlers")
	if err := os.MkdirAll(filepath.Join(ready, "admin"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(ready, "admin"), "admin.go", "package admin\n")

	out := &lockedBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runDev(ctx, devOptions{dir: dir, pkg: ".", debounce: 50 * time.Millisecond, stdout: out, stderr: out})
	}()
	defer func() { cancel(); <-done }()
	builds := func() int { return strings.Count(out.String(), "🔨 Building") }
	waitFor(t, "the first start", func() bool { return strings.Contains(out.String(), "✅ Server running") })
	if err := os.Rename(ready, filepath.Join(dir, "handlers")); err != nil {
		t.Skip("the temporary folders are on two disks: ", err)
	}
	waitFor(t, "a build for the new folder", func() bool { return builds() == 2 })

	// And it is watched from now on.
	waitFor(t, "the second start", func() bool { return strings.Count(out.String(), "✅ Server running") == 2 })
	write(t, filepath.Join(dir, "handlers", "admin"), "more.go", "package admin\n")
	waitFor(t, "a build for a file in it", func() bool { return builds() >= 3 })
}
