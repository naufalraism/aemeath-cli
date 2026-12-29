package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

const plainServer = `package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	fmt.Println("says", %q, os.Getenv("GREETING"))
	_ = http.ListenAndServe("127.0.0.1:"+os.Getenv("PORT"), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, %[1]q, os.Getenv("GREETING")) }))
}
`

// startDev runs runDev until the test ends.
func startDev(t *testing.T, opts devOptions) (out *lockedBuffer, stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out = &lockedBuffer{}
	opts.pkg, opts.stdout, opts.stderr = ".", out, out
	if opts.debounce == 0 {
		opts.debounce = 50 * time.Millisecond
	}
	done := make(chan error, 1)
	go func() { done <- runDev(ctx, opts) }()
	var ended bool
	stop = func() error {
		if ended {
			return nil
		}
		ended = true
		cancel()
		return <-done
	}
	t.Cleanup(func() { _ = stop() })
	return out, stop
}

// Switching to another git branch can change more files than the system
// queues. What was dropped may hold the change, so dev has to build again.
func TestDevBuildsAgainWhenTheWatcherLostChanges(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.22\n")
	write(t, dir, "main.go", fmt.Sprintf(plainServer, "one"))
	port := freePort(t)
	t.Setenv("PORT", port)
	made := make(chan *fsnotify.Watcher, 1)
	defer func(f func() (*fsnotify.Watcher, error)) { newWatcher = f }(newWatcher)
	newWatcher = func() (*fsnotify.Watcher, error) {
		w, err := fsnotify.NewWatcher()
		made <- w
		return w, err
	}
	out, stop := startDev(t, devOptions{dir: dir})
	w := <-made
	waitFor(t, "the first build", func() bool { return fetch(port) == "one" })
	// Changes no event comes for: the folder is not watched for a moment.
	for _, d := range w.WatchList() {
		_ = w.Remove(d)
	}
	write(t, dir, "main.go", fmt.Sprintf(plainServer, "two"))
	w.Errors <- errors.New("some other error")
	time.Sleep(300 * time.Millisecond)
	if fetch(port) != "one" {
		t.Fatal("built without a reason")
	}
	w.Errors <- fsnotify.ErrEventOverflow
	waitFor(t, "the change that was lost", func() bool { return fetch(port) == "two" })
	write(t, dir, "main.go", fmt.Sprintf(plainServer, "three")) // watched again
	waitFor(t, "the next change", func() bool { return fetch(port) == "three" })
	if err := stop(); err != nil {
		t.Error(err)
	}
	if !strings.Contains(out.String(), "some other error") || !strings.Contains(out.String(), "Stopping the dev server") {
		t.Errorf("%s", out)
	}
}

// A .env that cannot be read stops the restart, not dev or the server that runs.
func TestDevWaitsForAReadableEnv(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.22\n")
	write(t, dir, "main.go", fmt.Sprintf(plainServer, "one"))
	write(t, dir, ".env", "GREETING=hi\n")
	port := freePort(t)
	t.Setenv("PORT", port)
	out, _ := startDev(t, devOptions{dir: dir, summary: true})
	waitFor(t, "the first build", func() bool { return fetch(port) == "onehi" })
	if s := out.String(); !strings.Contains(s, "1 variable(s) from .env") || strings.Contains(s, "API change") {
		t.Errorf("%s", s)
	}
	write(t, dir, ".env", "GREETING=\"not closed\n")
	waitFor(t, "what is wrong", func() bool { return strings.Contains(out.String(), "Fix .env and save again") })
	if fetch(port) != "onehi" {
		t.Error("the server that ran is gone")
	}
	write(t, dir, ".env", "GREETING=again\n")
	waitFor(t, "the fixed .env", func() bool { return fetch(port) == "oneagain" })
}

func TestDevThatCannotStart(t *testing.T) {
	err := runDev(t.Context(), devOptions{dir: filepath.Join(t.TempDir(), "nowhere"), pkg: ".", stdout: os.Stderr, stderr: os.Stderr})
	if err == nil || !strings.Contains(err.Error(), "watching") {
		t.Errorf("a folder that is not there: %v", err)
	}
	defer func(f func() (*fsnotify.Watcher, error)) { newWatcher = f }(newWatcher)
	newWatcher = func() (*fsnotify.Watcher, error) { return nil, errors.New("too many open files") }
	err = runDev(t.Context(), devOptions{dir: t.TempDir(), pkg: ".", stdout: os.Stderr, stderr: os.Stderr})
	if err == nil || !strings.Contains(err.Error(), "creating the file watcher: too many open files") {
		t.Errorf("no watcher: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := runDev(t.Context(), devOptions{dir: t.TempDir(), pkg: "."}); err == nil || !strings.Contains(err.Error(), "go command was not found") {
		t.Errorf("without go: %v", err)
	}
	r := &runner{dir: t.TempDir(), bin: filepath.Join(t.TempDir(), "app")}
	if err := r.start(nil); err == nil || r.cmd != nil {
		t.Errorf("a program that is not there: %v", err)
	}
	r.stop(time.Second) // nothing runs
}

// A folder of somebody else, such as the data of a database in Docker, ended
// aemeath dev with "permission denied".
func TestDevSkipsAFolderItMayNotRead(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"handlers", "pgdata/base", "web"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	closed := filepath.Join(dir, "pgdata")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(closed, 0o755) }()
	if _, err := os.ReadDir(closed); err == nil {
		t.Skip("this user may read everything (root, or Windows)")
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if err := addTree(w, dir); err != nil {
		t.Fatal(err)
	}
	if got := len(w.WatchList()); got != 3 {
		t.Errorf("%d folders watched: %v", got, w.WatchList())
	}
	if err := addTree(w, closed); err == nil {
		t.Error("the project folder itself cannot be read, and nobody says so")
	}
}
