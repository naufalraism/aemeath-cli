package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"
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
