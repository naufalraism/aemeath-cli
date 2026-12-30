package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/naufalraism/aemeath-cli/internal/apidiff"
)

type devOptions struct {
	dir      string
	pkg      string
	tsOut    string // if set, the TypeScript files are regenerated here after every successful build
	noZod    bool   // with tsOut: leave schemas.ts out
	summary  bool   // after every successful build, say what changed in the API
	debounce time.Duration
	stdout   io.Writer
	stderr   io.Writer
}

// runner builds the project into a temporary binary and runs that binary
// directly. Running the binary itself (instead of "go run", which starts the
// server as a child process) means stopping it really stops the server, so
// the port is free again for the next start.
type runner struct {
	dir, pkg, bin string
	stdout        io.Writer
	stderr        io.Writer
	cmd           *exec.Cmd
	done          chan struct{}
}

func (r *runner) build(ctx context.Context) error {
	cmd := command(ctx, "go", "build", "-o", r.bin, r.pkg)
	cmd.Dir = r.dir
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	return ended(cmd.Run())
}

func (r *runner) start(env []string) error {
	cmd := exec.Command(r.bin)
	cmd.Dir = r.dir
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	cmd.Env = env
	prepareServer(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	r.cmd, r.done = cmd, done
	return nil
}

// stop asks the server to shut down gracefully and kills it if it does not
// exit within the grace period. It always waits for the process to be gone.
func (r *runner) stop(grace time.Duration) {
	if r.cmd == nil {
		return
	}
	if err := askToStop(r.cmd.Process); err != nil {
		_ = r.cmd.Process.Kill()
	}
	select {
	case <-r.done:
	case <-time.After(grace):
		_ = r.cmd.Process.Kill()
		<-r.done
	}
	r.cmd, r.done = nil, nil
}

// binaryName adds the platform's executable suffix.
func binaryName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// ignoredDir reports whether a directory should not be watched.
func ignoredDir(name string) bool {
	if name == "." || name == ".." {
		return false
	}
	switch name {
	case "node_modules", "vendor", "tmp", "uploads":
		return true
	}
	return strings.HasPrefix(name, ".")
}

// relevant reports whether a file event should trigger a rebuild.
func relevant(ev fsnotify.Event) bool {
	if !ev.Has(fsnotify.Write) && !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Rename) && !ev.Has(fsnotify.Remove) {
		return false
	}
	return sourceFile(filepath.Base(ev.Name))
}

// sourceFile reports whether the server is built from, or reads, such a file.
func sourceFile(base string) bool {
	switch base {
	case "go.mod", "go.sum", ".env":
		return true
	}
	return strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go")
}

// holdsSource reports whether there is a source file in or below root.
func holdsSource(root string) bool {
	found := false
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if path != root && ignoredDir(d.Name()) {
				return filepath.SkipDir
			}
		case sourceFile(d.Name()):
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// addTree watches root and every directory below it that is not ignored. One
// that cannot be read, such as the data of a database in Docker, or that is
// gone meanwhile, is skipped.
func addTree(w *fsnotify.Watcher, root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return passable(root, path, err)
		}
		if d.IsDir() {
			if path != root && ignoredDir(d.Name()) {
				return filepath.SkipDir
			}
			return passable(root, path, w.Add(path))
		}
		return nil
	})
}

// passable returns err, unless it only keeps dev from a folder below root.
func passable(root, path string, err error) error {
	if path != root && (errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist)) {
		return nil
	}
	return err
}

// addNewTree is addTree for a folder an event told of, which may be gone.
func addNewTree(w *fsnotify.Watcher, root string) error {
	if err := addTree(w, root); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// summaryWait is how long the program may take to write its API when it is only
// for the summary: a slow one should not hold up the restart for long. (A
// variable for the tests.)
var summaryWait = 10 * time.Second

// newWatcher is fsnotify.NewWatcher (a variable so a test can report errors).
var newWatcher = fsnotify.NewWatcher

// runDev builds and runs the project, and rebuilds when relevant files change.
// A failed build keeps the previous version running. It returns when ctx is done.
func runDev(ctx context.Context, opts devOptions) error {
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("the go command was not found in PATH")
	}
	tmp, err := os.MkdirTemp("", "aemeath-dev-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	bin := filepath.Join(tmp, binaryName("app"))

	watcher, err := newWatcher()
	if err != nil {
		return fmt.Errorf("creating the file watcher: %w", err)
	}
	defer func() { _ = watcher.Close() }()
	if err := addTree(watcher, opts.dir); err != nil {
		return fmt.Errorf("watching %s: %w", opts.dir, err)
	}

	r := &runner{dir: opts.dir, pkg: opts.pkg, bin: bin, stdout: opts.stdout, stderr: opts.stderr}
	defer r.stop(5 * time.Second)

	say := func(format string, a ...any) { outf(opts.stdout, format+"\n", a...) }
	warnedLogFatal := false // say it once, not after every change
	var lastAPI []byte      // the OpenAPI document of the last build, to compare with
	summaryOff := ""        // why there is no summary (said once), or ""
	if opts.summary {
		// Only an Aemeath program knows the variables that make it write its
		// API and exit; anything else would start serving.
		switch v, replaced := projectFramework(opts.dir); {
		case replaced:
		case v == "":
			summaryOff = "not an Aemeath project"
		case versionLess(v, openAPIFramework):
			summaryOff = "framework older than " + openAPIFramework
			say("ℹ️  No API change summary: this project uses Aemeath %s; it needs %s or later (go get github.com/naufalraism/aemeath@%s).", v, openAPIFramework, frameworkVersion)
		}
	}

	rebuild := func() {
		say("🔨 Building ...")
		if err := r.build(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			if r.cmd != nil {
				say("❌ Build failed. The previous version keeps running. Fix the error and save again.")
			} else {
				say("❌ Build failed. Fix the error and save again.")
			}
			return
		}
		wantSummary := opts.summary && summaryOff == ""
		if opts.tsOut != "" || wantSummary {
			o := genOptions{outDir: opts.tsOut, noZod: opts.noZod}
			if opts.tsOut == "" {
				o.timeout = summaryWait
			}
			res, err := generate(ctx, r.bin, r.dir, o)
			switch {
			case ctx.Err() != nil:
				return
			case err != nil && opts.tsOut != "":
				say("⚠️  Could not update the TypeScript files (the server still restarts): %v", err)
			case errors.Is(err, errGenTimeout):
				// A slow startup would delay every restart: stop trying.
				summaryOff = "the program takes too long to reach app.Listen"
				say("ℹ️  No API change summary from now on: %s (more than %v); --no-summary hides this.", summaryOff, o.timeout)
			case err != nil:
				// Usually a panic at startup, shown again below by the server;
				// the next build compares with the last API that worked.
				say("ℹ️  No API change summary for this build: the program failed before app.Listen (%s).", firstLine(err.Error()))
			default:
				if opts.tsOut != "" {
					say("📝 TypeScript files up to date in %s", opts.tsOut)
				}
				if res.note != "" && !warnedLogFatal {
					say("⚠️  %s", res.note)
					warnedLogFatal = true
				}
				if wantSummary && res.openAPI == nil {
					summaryOff = "the program wrote no OpenAPI document"
					say("ℹ️  No API change summary: the program wrote no OpenAPI document (Aemeath %s or later writes it).", openAPIFramework)
				} else if wantSummary {
					if lastAPI != nil {
						changes, _ := apidiff.Compare(lastAPI, res.openAPI)
						outf(opts.stdout, "%s", apidiff.Summary(changes, 15))
					}
					lastAPI = res.openAPI
				}
			}
		}
		env, fromFile, err := serverEnv(r.dir)
		if err != nil {
			say("❌ %v. Fix .env and save again.", err)
			return
		}
		r.stop(5 * time.Second)
		if fromFile > 0 {
			say("📄 %d variable(s) from .env", fromFile)
		}
		if err := r.start(env); err != nil {
			say("❌ Could not start the server: %v", err)
			return
		}
		say("✅ Server running. Watching for changes (Ctrl+C to stop).")
	}

	watch := func(dir string) {
		if err := addNewTree(watcher, dir); err != nil {
			say("⚠️  Changes in %s may go unnoticed: %v", dir, err)
		}
	}

	say("⚡ Aemeath dev server (hot reload)")
	rebuild()

	trigger := make(chan struct{}, 1)
	var timer *time.Timer
	schedule := func() {
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(cmp.Or(max(opts.debounce, 0), 300*time.Millisecond), func() {
			select {
			case trigger <- struct{}{}:
			default:
			}
		})
	}
	for {
		select {
		case <-ctx.Done():
			say("\n👋 Stopping the dev server ...")
			return nil

		case ev, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			// Directories created later (for example by "aemeath generate") must be watched too.
			if ev.Has(fsnotify.Create) {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() && !ignoredDir(info.Name()) {
					watch(ev.Name)
					// One that was moved in, or filled before it was watched,
					// has files no event comes for.
					if holdsSource(ev.Name) {
						say("🔄 Change detected: %s", ev.Name)
						schedule()
					}
				}
			}
			if relevant(ev) {
				say("🔄 Change detected: %s", ev.Name)
				schedule()
			}

		case <-r.done: // nil, so never ready, when no server runs
			if ctx.Err() != nil {
				continue // Ctrl+C in a terminal reaches the server too
			}
			// Said here, under what the server wrote: "Server running" is
			// printed before a server that cannot start has ended.
			say("❌ The server ended by itself (%v): see what it wrote above. It starts again when you save a file.", r.cmd.ProcessState)
			r.cmd, r.done = nil, nil

		case <-trigger:
			rebuild()

		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				// More changed at once than the system queues, as when git
				// switches branches: any file may have, and new folders.
				watch(opts.dir)
				say("🔄 Many changes detected")
				schedule()
				continue
			}
			say("⚠️  Watcher error: %v", err)
		}
	}
}

// firstLine keeps the first line of a message.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
