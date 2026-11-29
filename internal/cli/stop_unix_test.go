//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A server that ignores the request to stop (a stuck shutdown hook) must not
// keep aemeath dev waiting: after the grace period it is killed, and stop
// only returns once the process is gone, so the port is free.
func TestStopKillsAServerThatIgnoresTheRequestAfterTheGracePeriod(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "stubborn")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ntrap '' TERM\ntouch \"$0.ready\"\nwhile :; do sleep 1; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &runner{dir: dir, bin: bin, stdout: os.Stdout, stderr: os.Stderr}
	if err := r.start(os.Environ()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the script to start", func() bool { _, err := os.Stat(bin + ".ready"); return err == nil })
	done, proc := r.done, r.cmd.Process
	t.Cleanup(func() { _ = proc.Kill() })
	start := time.Now()
	returned := make(chan struct{})
	go func() { r.stop(300 * time.Millisecond); close(returned) }()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not return: the server that ignores the request was never killed")
	}
	took := time.Since(start)
	select {
	case <-done:
	default:
		t.Fatal("stop returned while the process was still running")
	}
	if took < 300*time.Millisecond || took > 5*time.Second {
		t.Errorf("stop took %v; want the 300ms grace period, then a kill", took)
	}
	if r.cmd != nil || r.done != nil {
		t.Error("the runner still refers to the stopped process")
	}
	r.stop(time.Second) // a second stop does nothing
}
