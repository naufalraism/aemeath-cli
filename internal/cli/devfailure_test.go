package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// A build whose program fails at startup (a panic before app.Listen) skips
// the summary once; the next good build compares with the last API that
// worked.
func TestDevSummarySurvivesAStartupFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	mainGo := aemeathProject(t, dir, usersDoc(false, "name"))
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

	_ = os.WriteFile(mainGo, []byte("package main\n\nfunc main() { panic(\"broken at startup\") }\n"), 0o644)
	waitFor(t, "the skipped summary", func() bool { return strings.Contains(out.String(), "No API change summary for this build") })

	_ = os.WriteFile(mainGo, fmt.Appendf(nil, openAPIProgram, usersDoc(false, "name", "phone")), 0o644)
	waitFor(t, "the summary after the fix", func() bool { return strings.Contains(out.String(), `new required request field "phone"`) })
	cancel()
	<-finished
}
