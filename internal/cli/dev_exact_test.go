package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

const localFramework = "module x\n\ngo 1.22\n\nrequire github.com/naufalraism/aemeath v0.0.0\n\nreplace github.com/naufalraism/aemeath => ./fw\n"

// Everything dev says, from the first build to the last, and nothing twice.
func TestDevStepByStep(t *testing.T) {
	made := make(chan *fsnotify.Watcher, 1)
	defer func(f func() (*fsnotify.Watcher, error)) { newWatcher = f }(newWatcher)
	newWatcher = func() (*fsnotify.Watcher, error) {
		w, err := fsnotify.NewWatcher()
		made <- w
		return w, err
	}
	s := newSession(t, localFramework, devOptions{summary: true, debounce: 100 * time.Millisecond})
	step := func(name string, more ...string) {
		t.Helper()
		s.says(name, more...)
	}
	all := func(parts ...[]string) []string { return slices.Concat(parts...) }
	restart := all(devBuilds, []string{"bye"}, devServes)

	// The first build has no API yet, so it says so, once.
	step("the first build", all([]string{devTitle, "ℹ️  No API change summary: the program wrote no OpenAPI document (Aemeath " + openAPIFramework + " or later writes it)."}, devBuilds, devServes)...)
	put(t, s.dir, "main.go", "1")
	step("a change", all([]string{changed("main.go")}, restart)...)

	// Files the server is not made of.
	put(t, s.dir, "note.txt", "1")
	put(t, s.dir, "a_test.go", "1")
	_ = os.Mkdir(filepath.Join(s.dir, "empty"), 0o755)
	other := filepath.Join(t.TempDir(), "node_modules")
	write(t, other, "x.go", "1")
	if err := os.Rename(other, filepath.Join(s.dir, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(s.dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	step("other files")

	// Folders that come later.
	put(t, filepath.Join(s.dir, "empty"), "x.go", "1")
	step("a file in a new folder", all([]string{changed("empty/x.go")}, restart)...)
	other = filepath.Join(t.TempDir(), "handlers")
	write(t, other, "x.go", "1")
	if err := os.Rename(other, filepath.Join(s.dir, "handlers")); err != nil {
		t.Fatal(err)
	}
	step("a folder with a file", all([]string{changed("handlers")}, restart)...)
	if err := os.Chmod(filepath.Join(s.dir, "handlers"), 0o700); err != nil {
		t.Fatal(err)
	}
	step("only its mode")

	// Many changes at once are one build.
	for _, f := range []string{"a.go", "b.go", "c.go", "d.go"} {
		put(t, s.dir, f, "1")
		time.Sleep(40 * time.Millisecond)
	}
	step("four files", all([]string{changed("a.go"), changed("b.go"), changed("c.go"), changed("d.go")}, restart)...)

	// Builds and servers that fail.
	write(t, s.dir, "build_fails", "")
	put(t, s.dir, "main.go", "2")
	step("a build that fails", all([]string{changed("main.go"), "❌ Build failed. The previous version keeps running. Fix the error and save again."}, devBuilds)...)
	drop(s.dir, "build_fails")
	write(t, s.dir, "die", "")
	step("a server that ends", "❌ The server ended by itself (exit status 0): see what it wrote above. It starts again when you save a file.")
	drop(s.dir, "die")
	write(t, s.dir, "build_fails", "")
	put(t, s.dir, "main.go", "3")
	step("a build that fails, without a server", all([]string{changed("main.go"), "❌ Build failed. Fix the error and save again."}, devBuilds)...)
	drop(s.dir, "build_fails")
	write(t, s.dir, "no_program", "")
	put(t, s.dir, "main.go", "4")
	waitFor(t, "a server that cannot start", func() bool { return strings.Contains(s.out.String(), "❌ Could not start the server: ") })
	time.Sleep(200 * time.Millisecond)
	s.seen = len(s.out.String())
	drop(s.dir, "no_program")
	put(t, s.dir, ".env", "GREETING=hi\nMORE=1\n")
	step("a .env", all([]string{changed(".env"), "📄 2 variable(s) from .env", "server out hi", "server err", devServes[2]}, devBuilds)...)

	// The watcher lost something.
	w := <-made
	w.Errors <- fsnotify.ErrEventOverflow
	step("an overflow", all([]string{"🔄 Many changes detected", "📄 2 variable(s) from .env", "server out hi", "bye", "server err", devServes[2]}, devBuilds)...)

	if err := s.stop(); err != nil {
		t.Error(err)
	}
	step("the end", "👋 Stopping the dev server ...", "bye")
	if err := w.Add(s.dir); !errors.Is(err, fsnotify.ErrClosed) {
		t.Errorf("the watcher is still open: %v", err)
	}
}

func TestDevTellsWhatChangedInTheAPI(t *testing.T) {
	fakePath(t, map[string]string{"go": goScript})
	s := &session{t: t, dir: t.TempDir()}
	write(t, s.dir, "go.mod", localFramework)
	write(t, s.dir, "api.json", usersDoc(false, "name"))
	s.out, s.stop = startDev(t, devOptions{dir: s.dir, summary: true})
	s.says("the first build", slices.Concat([]string{devTitle}, devBuilds, devServes)...)
	restart := slices.Concat([]string{changed("main.go")}, devBuilds, []string{"bye"}, devServes)

	write(t, s.dir, "api.json", usersDoc(true, "name"))
	put(t, s.dir, "main.go", "1")
	s.says("a login", append([]string{"📋 API changes since the last build:", "   ❌ POST /users: now requires login: callers without a token get 401", "   (1 breaking)"}, restart...)...)
	put(t, s.dir, "main.go", "2")
	s.says("nothing new", restart...)

	write(t, s.dir, "panics", "")
	write(t, s.dir, "api.json", usersDoc(false, "name"))
	put(t, s.dir, "main.go", "3")
	s.says("a panic", append([]string{"ℹ️  No API change summary for this build: the program failed before app.Listen (running the program to generate TypeScript failed: exit status 2)."}, restart...)...)
	drop(s.dir, "panics")
	put(t, s.dir, "main.go", "4")
	s.says("compared with the last that worked", append([]string{"📋 API changes since the last build:", "   🔓 POST /users: no longer requires login (RequireAuth was removed)", "   (1 security)"}, restart...)...)

	defer func(d time.Duration) { summaryWait = d }(summaryWait)
	_ = s.stop()
	summaryWait = 200 * time.Millisecond
	write(t, s.dir, "slow", "")
	s.seen = 0
	s.out, s.stop = startDev(t, devOptions{dir: s.dir, summary: true})
	s.says("a slow program", slices.Concat([]string{devTitle, "ℹ️  No API change summary from now on: the program takes too long to reach app.Listen (more than 200ms); --no-summary hides this."}, devBuilds, devServes)...)
	put(t, s.dir, "main.go", "5")
	s.says("not asked again", restart...)
}

func TestDevWritesTheTypeScript(t *testing.T) {
	defer func(d time.Duration) { summaryWait = d }(summaryWait)
	summaryWait = time.Millisecond // only for the summary
	ts := filepath.Join(t.TempDir(), "api")
	// An old framework: without a summary nobody needs to know.
	s := newSession(t, "module x\n\nrequire github.com/naufalraism/aemeath v0.20.0\n", devOptions{tsOut: ts, noZod: true})
	write(t, s.dir, "api.json", usersDoc(false, "name"))
	upToDate := "📝 TypeScript files up to date in " + ts
	s.says("the first build", slices.Concat([]string{devTitle, upToDate}, devBuilds, devServes)...)
	if got := files(t, ts); got != "/client.ts /hooks.ts" {
		t.Errorf("wrote %s", got)
	}
	restart := slices.Concat([]string{changed("main.go")}, devBuilds, []string{"bye"}, devServes)
	write(t, s.dir, "log_fatal", "")
	put(t, s.dir, "main.go", "1")
	s.says("log.Fatal", append([]string{upToDate, "⚠️  main exits with status 1 after app.Listen returns nil (log.Fatal(nil) prints <nil>). Use `if err := app.Listen(addr); err != nil { log.Fatal(err) }` so a clean shutdown exits with status 0."}, restart...)...)
	write(t, s.dir, "api.json", usersDoc(true, "name")) // no summary was asked for
	put(t, s.dir, "main.go", "2")
	s.says("said once", append([]string{upToDate}, restart...)...)
	write(t, s.dir, "panics", "")
	put(t, s.dir, "main.go", "3")
	waitFor(t, "the failure", func() bool {
		return strings.Contains(s.out.String(), "⚠️  Could not update the TypeScript files (the server still restarts): running the program")
	})
}

func TestDevWithoutASummary(t *testing.T) {
	for gomod, want := range map[string]string{
		"module x\n\nrequire github.com/naufalraism/aemeath v0.20.0\n": "ℹ️  No API change summary: this project uses Aemeath v0.20.0; it needs " + openAPIFramework + " or later (go get github.com/naufalraism/aemeath@" + frameworkVersion + ").",
		"module x\n": "",
	} {
		s := newSession(t, gomod, devOptions{summary: true})
		first := slices.Concat([]string{devTitle}, devBuilds, devServes)
		if want != "" {
			first = append(first, want)
		}
		s.says("the first build", first...)
		if _, err := os.Stat(filepath.Join(s.dir, "asked")); err == nil {
			t.Error("a program that would start to serve was asked for its API")
		}
		_ = s.stop()
	}
}

func TestDevStopsInTheMiddleOfABuild(t *testing.T) {
	fakePath(t, map[string]string{"go": goScript})
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n")
	write(t, dir, "build_sleeps", "")
	out, stop := startDev(t, devOptions{dir: dir})
	waitFor(t, "the build", func() bool { return strings.Contains(out.String(), "go err") })
	if err := stop(); err != nil || strings.Contains(out.String(), "failed") {
		t.Errorf("%v %s", err, out)
	}
}

// Without --delay, or with 0, dev waits a moment: editors write in steps.
func TestDevWaitsAMomentByDefault(t *testing.T) {
	s := newSession(t, "module x\n", devOptions{debounce: -1})
	s.says("the first build", slices.Concat([]string{devTitle}, devBuilds, devServes)...)
	start := time.Now()
	put(t, s.dir, "main.go", "1")
	waitFor(t, "the second build", func() bool { return strings.Count(s.out.String(), "Building") == 2 })
	if took := time.Since(start); took < 250*time.Millisecond {
		t.Errorf("built after %v", took)
	}
}

func TestDevWhenTheFolderGoesAway(t *testing.T) {
	made := make(chan *fsnotify.Watcher, 1)
	defer func(f func() (*fsnotify.Watcher, error)) { newWatcher = f }(newWatcher)
	newWatcher = func() (*fsnotify.Watcher, error) {
		w, err := fsnotify.NewWatcher()
		made <- w
		return w, err
	}
	fakePath(t, map[string]string{"go": goScript})
	base := t.TempDir()
	dir := filepath.Join(base, "a", "b")
	write(t, dir, "go.mod", "module x\n")
	out, _ := startDev(t, devOptions{dir: dir})
	w := <-made
	waitFor(t, "the server", func() bool { return strings.Contains(out.String(), "Server running") })
	if err := os.Rename(filepath.Join(base, "a"), filepath.Join(base, "z")); err != nil {
		t.Fatal(err)
	}
	write(t, base, "a", "a file now")
	w.Errors <- fsnotify.ErrEventOverflow
	waitFor(t, "a warning", func() bool { return strings.Contains(out.String(), "⚠️  Changes in "+dir+" may go unnoticed: ") })

	// A watcher that is closed ends dev, and does not make it run in circles.
	done := make(chan error, 1)
	other := t.TempDir()
	write(t, other, "go.mod", "module x\n")
	go func() {
		done <- runDev(context.WithoutCancel(t.Context()), devOptions{dir: other, pkg: ".", stdout: out, stderr: out})
	}()
	w = <-made
	time.Sleep(300 * time.Millisecond)
	_ = w.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("dev goes on without a watcher")
	}

	t.Setenv("TMPDIR", filepath.Join(base, "gone"))
	if err := runDev(t.Context(), devOptions{dir: other, pkg: ".", stdout: out, stderr: out}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no room for the program: %v", err)
	}
}

func TestWhatIsWatched(t *testing.T) {
	for name, want := range map[string]bool{".": false, "..": false, ".git": true, "tmp": true, "uploads": true, "vendor": true, "web": false} {
		if ignoredDir(name) != want {
			t.Errorf("ignoredDir(%q) = %v", name, !want)
		}
	}
	for op, want := range map[fsnotify.Op]bool{fsnotify.Write: true, fsnotify.Create: true, fsnotify.Rename: true, fsnotify.Remove: true, fsnotify.Chmod: false, fsnotify.Chmod | fsnotify.Write: true} {
		if got := relevant(fsnotify.Event{Name: "a/main.go", Op: op}); got != want {
			t.Errorf("%v of main.go: %v", op, got)
		}
		if relevant(fsnotify.Event{Name: "a/note.txt", Op: op}) {
			t.Errorf("%v of note.txt", op)
		}
	}

	root := filepath.Join(t.TempDir(), "node_modules") // the project may have such a name itself
	write(t, root, "vendor/x.go", "1")
	write(t, root, "vendor/deeper/x.go", "1")
	write(t, root, "sub/note.txt", "1")
	if holdsSource(root) {
		t.Error("what is vendored is no source of the project")
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	if err := addTree(w, root); err != nil {
		t.Fatal(err)
	}
	got := w.WatchList()
	slices.Sort(got)
	if want := []string{root, filepath.Join(root, "sub")}; !slices.Equal(got, want) {
		t.Errorf("watched %v, want %v", got, want)
	}
	write(t, root, "sub/x.go", "1")
	if !holdsSource(root) {
		t.Error("sub/x.go is a source")
	}
	if err := addNewTree(w, filepath.Join(root, "gone")); err != nil {
		t.Errorf("a folder that is gone already: %v", err)
	}
	_ = w.Close()
	if err := addNewTree(w, root); !errors.Is(err, fsnotify.ErrClosed) {
		t.Errorf("a closed watcher: %v", err)
	}
	other := errors.New("too many")
	for _, c := range []struct {
		path string
		err  error
		pass bool
	}{{"r", fs.ErrPermission, false}, {"r/a", fs.ErrPermission, true}, {"r/a", fs.ErrNotExist, true}, {"r/a", other, false}, {"r/a", nil, true}} {
		if err := passable("r", c.path, c.err); (err == nil) != c.pass {
			t.Errorf("%s %v: %v", c.path, c.err, err)
		}
	}
}
