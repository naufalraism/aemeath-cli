package cli

import (
	"context"
	"strings"
	"testing"
	"time"
)

// "Server running" stayed the last word when the server could not start, for
// example because its port is in use.
func TestDevSaysThatTheServerEnded(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.25\n")
	write(t, dir, "main.go", "package main\n\nimport \"os\"\n\nfunc main() { os.Exit(3) }\n")
	out := &lockedBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runDev(ctx, devOptions{dir: dir, pkg: ".", debounce: 50 * time.Millisecond, stdout: out, stderr: out})
	}()
	defer func() { cancel(); <-done }()
	waitFor(t, "the message", func() bool { return strings.Contains(out.String(), "The server ended by itself (exit status 3)") })

	// One that dev itself stops is not reported, and saving starts it again.
	write(t, dir, "main.go", "package main\n\nimport \"time\"\n\nfunc main() { time.Sleep(time.Hour) }\n")
	waitFor(t, "the second start", func() bool { return strings.Count(out.String(), "✅ Server running") == 2 })
	write(t, dir, "main.go", "package main\n\nimport \"time\"\n\nfunc main() { time.Sleep(2 * time.Hour) }\n")
	waitFor(t, "the third start", func() bool { return strings.Count(out.String(), "✅ Server running") == 3 })
	if n := strings.Count(out.String(), "ended by itself"); n != 1 {
		t.Errorf("said %d times:\n%s", n, out.String())
	}
}
