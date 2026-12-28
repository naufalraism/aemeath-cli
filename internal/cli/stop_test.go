//go:build !windows

package cli

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

// A closed terminal sends SIGHUP. It ended the command before it could stop
// the server and remove the built program.
func TestClosedTerminalStopsTheCommand(t *testing.T) {
	if os.Getenv("AEMEATH_TEST_HUP") == "" {
		if signal.Ignored(syscall.SIGHUP) {
			t.Skip("the tests run under nohup")
		}
		for _, c := range []struct{ mode, want string }{{"open", "stopped"}, {"nohup", "went on"}} {
			cmd := exec.Command(os.Args[0], "-test.run=^TestClosedTerminalStopsTheCommand$")
			cmd.Env = append(os.Environ(), "AEMEATH_TEST_HUP="+c.mode)
			out, err := cmd.Output()
			if err != nil || len(out) < len(c.want) || string(out[:len(c.want)]) != c.want {
				t.Errorf("%s: %q, %v; want %q", c.mode, out, err, c.want)
			}
		}
		return
	}
	if os.Getenv("AEMEATH_TEST_HUP") == "nohup" {
		signal.Ignore(syscall.SIGHUP) // what nohup does for the programs it starts
	}
	ctx, stop := untilStopped()
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
		_, _ = os.Stdout.WriteString("stopped\n")
	case <-time.After(time.Second):
		_, _ = os.Stdout.WriteString("went on\n")
	}
}
