package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// What aemeath new says and leaves when go mod tidy works, and when it does
// not (no internet).
func TestNewWithTidy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	bin := t.TempDir()
	write(t, bin, "go", "#!/bin/sh\necho \"$@\" >> \"$GO_LOG\"\n[ \"$1\" = env ] && echo go1.27.5\n[ \"$1\" = mod ] && exit \"$TIDY\"\n[ \"$1\" = build ] && exit 1\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tidy := range []string{"0", "1"} {
		dir := t.TempDir()
		t.Setenv("TIDY", tidy)
		t.Setenv("GO_LOG", filepath.Join(dir, "log"))
		out, err := runCLI(t, dir, "new", "shop", "--template", "fullstack", "--replace", "../fw")
		if !strings.Contains(read(t, dir, "log"), "mod tidy") || !fileExists(filepath.Join(dir, "shop", "main.go")) {
			t.Errorf("tidy %s: %v\n%s", tidy, err, out)
		}
		abs, _ := filepath.Abs("../fw")
		if !strings.Contains(read(t, dir, "shop/go.mod"), "replace "+frameworkModule+" => \""+abs) {
			t.Errorf("no replace %s:\n%s", abs, read(t, dir, "shop/go.mod"))
		}
		if tidy == "1" {
			if err == nil || !strings.Contains(err.Error(), "'go mod tidy' failed") || !strings.Contains(err.Error(), "run it yourself inside shop") {
				t.Errorf("a tidy that fails: %v", err)
			}
		} else if err != nil || !strings.Contains(out, "Could not generate them now") || !strings.Contains(out, "aemeath ts --out web/src/api") {
			t.Errorf("a build that fails: %v\n%s", err, out)
		}
	}
	for _, name := range []string{"con", "aux"} {
		if out, err := runCLI(t, t.TempDir(), "new", name, "--module", "example.com/x", "--no-tidy"); err == nil || !strings.Contains(err.Error(), "Windows reserves it") {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}
