package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// goScript stands in for the go command, so that a build takes no time and does
// what files in the project say. The program it "builds" is $PROGRAM.
const goScript = `#!/bin/sh
case "$1 $2" in
"env GOVERSION") cat "$GOENV" 2>/dev/null; exit ;;
"mod tidy") echo "tidy in $(pwd -P)"; echo "tidy says" >&2; [ ! -e "$TIDY_FAILS" ]; exit ;;
"mod download"|"list -m") echo "$* in $(pwd -P)" >"$ASKED"; cat "$ANSWER"; exit ;;
"test ./...") echo "tested in $(pwd -P)"; exit ;;
esac
[ "$1" = build ] || { echo "fake go: $*" >&2; exit 9; }
echo "go out"
echo "go err" >&2
[ -e build_sleeps ] && sleep 5
[ -e build_fails ] && exit 1
cp "$PROGRAM" "$3.new" 2>/dev/null || { echo "no program" >&2; exit 1; }
if [ -e no_program ]; then chmod -x "$3.new"; else chmod +x "$3.new"; fi
mv -f "$3.new" "$3"
`

// programScript is what an Aemeath application does, as files in its folder say.
const programScript = `#!/bin/sh
if [ -n "$AEMEATH_TS_OUT" ]; then
	echo asked >>asked
	[ -e slow ] && sleep 5
	[ -e panics ] && { echo "panic: boom"; exit 2; }
	for f in client schemas hooks; do
		[ -e no_$f ] || { echo "// $f in $(pwd -P)" >"$AEMEATH_TS_OUT/$f.ts"; }
	done
	[ -e api.json ] && cat api.json >"$AEMEATH_OPENAPI_OUT"
	[ -e silent ] && exit 1
	[ -e log_fatal ] && { echo "AEMEATH_TS_OUT is set: wrote the files"; exit 1; }
	exit 0
fi
echo "server out $GREETING"
echo "server err" >&2
trap 'echo bye; exit 0' TERM
while [ ! -e die ]; do sleep 0.02; done
`

// fakePath leaves only the given programs, and what their scripts need, in
// PATH, and returns the folder they are in. The tests that use it look at every
// word that is said, and the events of a file system differ between systems.
func fakePath(t *testing.T, scripts map[string]string) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("word for word on Linux")
	}
	bin := t.TempDir()
	for _, tool := range strings.Fields("sh cat sleep cp chmod mv pwd") {
		if at, err := exec.LookPath(tool); err == nil {
			_ = os.Symlink(at, filepath.Join(bin, tool))
		}
	}
	for name, src := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(src), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	program := filepath.Join(bin, "program")
	if err := os.WriteFile(program, []byte(programScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROGRAM", program)
	t.Setenv("PATH", bin)
	return bin
}

// put moves a finished file to its place, which is one event for a watcher.
func put(t *testing.T, dir, name, content string) {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func drop(dir string, names ...string) {
	for _, n := range names {
		_ = os.Remove(filepath.Join(dir, n))
	}
}

// lines splits output into its lines, sorted: a server and dev write at once.
func lines(s string) []string {
	out := strings.FieldsFunc(s, func(r rune) bool { return r == '\n' })
	slices.Sort(out)
	return out
}

// session is one run of dev whose output is checked step by step.
type session struct {
	t    *testing.T
	dir  string
	out  *lockedBuffer
	seen int
	stop func() error
}

// says waits until dev has written these lines since the last call, and
// nothing else.
func (s *session) says(step string, want ...string) {
	s.t.Helper()
	slices.Sort(want)
	var got []string
	for range 200 {
		text := s.out.String()
		got = lines(strings.ReplaceAll(text[s.seen:], s.dir, "DIR"))
		if slices.Equal(got, want) {
			time.Sleep(200 * time.Millisecond) // and no more comes
			if again := s.out.String(); len(again) == len(text) {
				s.seen = len(text)
				return
			}
			continue
		}
		time.Sleep(25 * time.Millisecond)
	}
	s.seen = len(s.out.String())
	s.t.Errorf("%s:\n got %q\nwant %q", step, got, want)
}

var (
	devBuilds = []string{"🔨 Building ...", "go err", "go out"}
	devServes = []string{"server err", "server out ", "✅ Server running. Watching for changes (Ctrl+C to stop)."}
	devTitle  = "⚡ Aemeath dev server (hot reload)"
)

func changed(name string) string { return "🔄 Change detected: DIR/" + name }

func newSession(t *testing.T, gomod string, opts devOptions) *session {
	t.Helper()
	fakePath(t, map[string]string{"go": goScript})
	s := &session{t: t, dir: t.TempDir()}
	write(t, s.dir, "go.mod", gomod)
	opts.dir = s.dir
	s.out, s.stop = startDev(t, opts)
	return s
}
