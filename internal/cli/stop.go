package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// untilStopped returns a context that ends when the command is asked to stop:
// Ctrl+C, a termination, or its terminal closing. The last one ended the
// command on the spot, which left the built program in the temporary folder
// and could leave the server running. Under nohup the terminal may close.
func untilStopped() (context.Context, context.CancelFunc) {
	stop := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		stop = append(stop, syscall.SIGHUP)
	}
	return signal.NotifyContext(context.Background(), stop...)
}

// command is exec.CommandContext for a program that may start others: git, a
// CSS watcher that main starts, the node behind npm. Such a child keeps the
// output open after the program has ended or was killed, and waiting for that
// never ended.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 500 * time.Millisecond
	return cmd
}

// ended is the result of a command: its child going on is no failure.
func ended(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}
