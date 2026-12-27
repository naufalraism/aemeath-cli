package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A main.go that is a link became a copy, and the file it pointed to stayed
// without the registration.
func TestALinkedMainStaysALink(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "shared", "server.go")
	if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(commentedMain, "LINE", "", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "main.go")
	if err := os.Symlink(filepath.Join("shared", "server.go"), link); err != nil {
		t.Skip("no links here: ", err) // Windows without developer mode
	}
	n, err := parseName("Task")
	if err != nil {
		t.Fatal(err)
	}
	if res, err := wireMain(dir, handlerWire("m", n)); err != nil || res.Outcome != wired {
		t.Fatalf("%+v, %v", res, err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("main.go is no link any more (%v)", err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "handlers.TaskHandler(app)") {
		t.Error("the file behind the link was not changed")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*", ".aemeath-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
