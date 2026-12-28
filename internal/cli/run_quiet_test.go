//go:build !windows

package cli

import (
	"context"
	"os/exec"
	"testing"
)

// A command that fails has no answer, whatever it printed.
func TestRunQuietOfACommandThatFails(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip(err)
	}
	if out := runQuiet(context.Background(), t.TempDir(), "sh", "-c", "echo half; exit 1"); out != "" {
		t.Errorf("%q", out)
	}
	if out := runQuiet(context.Background(), t.TempDir(), "sh", "-c", "echo whole"); out != "whole" {
		t.Errorf("%q", out)
	}
}
