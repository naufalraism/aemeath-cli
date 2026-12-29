package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The generator adds code to main.go that uses packages by their names, and
// the app. When a name means something else there, or the app comes later, the
// result did not compile: main.go is left alone then and the lines printed.
func TestWireLeavesMainAloneWhenTheCodeWouldNotCompile(t *testing.T) {
	head := "package main\n\nimport (\n\t\"github.com/naufalraism/aemeath\"\n"
	for name, tt := range map[string]struct {
		src, reason string
		db          bool
	}{
		"a package under another name": {db: true, reason: "main.go imports log as l",
			src: head + "\tl \"log\"\n)\n\nfunc main() {\n\tapp := aemeath.New()\n\tl.Fatal(app.Listen(\":3000\"))\n}\n"},
		"another package with the name": {reason: "main.go uses the name handlers for x/internal/handlers",
			src: head + "\t\"x/internal/handlers\"\n)\n\nfunc main() {\n\tapp := aemeath.New()\n\thandlers.Reg(app)\n\tapp.Listen(\":3000\")\n}\n"},
		"a variable with the name": {db: true, reason: "main.go uses the name log for something else",
			src: head + "\t\"log/slog\"\n)\n\nfunc main() {\n\tlog := slog.Default()\n\tapp := aemeath.New()\n\tlog.Info(\"x\")\n\tapp.Listen(\":3000\")\n}\n"},
		"a function with the name": {reason: "main.go uses the name handlers for something else",
			src: head + ")\n\nfunc handlers() {}\n\nfunc main() {\n\tapp := aemeath.New()\n\tapp.Listen(\":3000\")\n}\n"},
		"the marker above the app": {reason: "stands above the line that creates the app",
			src: head + ")\n\nfunc main() {\n\t// aemeath:handlers\n\tapp := aemeath.New()\n\tapp.Listen(\":3000\")\n}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "main.go", tt.src)
			spec := handlerWire("x", Names{Pascal: "User"})
			if tt.db {
				spec = dbPluginWire(dbSQLite)
			}
			res, err := wireMain(dir, spec)
			if err != nil || res.Outcome != notWired || !strings.Contains(res.Reason, tt.reason) {
				t.Errorf("%+v %v, want the reason %q", res, err, tt.reason)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, "main.go")); string(got) != tt.src {
				t.Errorf("main.go was changed:\n%s", got)
			}
		})
	}
}

// net.Listen before the app exists is not where the app starts, and what
// other functions name their variables does not matter.
func TestWireAfterTheAppThatServesAListener(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "main.go", `package main

import (
	"net"

	"github.com/naufalraism/aemeath"
)

func other() { handlers := 1; _ = handlers }

func main() {
	ln, _ := net.Listen("tcp", ":0")
	app := aemeath.New()
	app.Serve(ln)
}
`)
	res, err := wireMain(dir, handlerWire("x", Names{Pascal: "User"}))
	if err != nil || res.Outcome != wired {
		t.Fatalf("%+v %v", res, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "main.go"))
	if !strings.Contains(string(got), "aemeath.New()\n\thandlers.UserHandler(app)\n\tapp.Serve(ln)") {
		t.Errorf("%s", got)
	}
}
