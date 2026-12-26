package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// "aemeath new time" said "Project created", and no build of it worked: Go
// has a package of that name.
func TestNewRefusesNamesThatCannotBuild(t *testing.T) {
	create := func(target string) (string, error) { // like runNewForTest, but the module gets the folder's name
		var out bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := runNew(cmd, target, "", "", "api", "", true)
		return out.String(), err
	}
	for name, want := range map[string]string{
		"time": "standard library", "net": "standard library", "go": "standard library", "simd": "standard library", "vendor": "vendored", "toolchain": "Go keeps",
		"con": "Windows", "NUL": "Windows", "com1.app": "Windows",
	} {
		target := filepath.Join(t.TempDir(), name)
		out, err := create(target)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("new %s: error %v, want one about %q\n%s", name, err, want, out)
		}
		if _, err := os.Stat(target); err == nil && want != "Windows" { // there, a device always exists
			t.Errorf("new %s: the folder was created", name)
		}
	}
	for _, name := range []string{"timer", "network", "my.app", "test", "internal", "console"} {
		if out, err := create(filepath.Join(t.TempDir(), name)); err != nil {
			t.Errorf("new %s: %v\n%s", name, err, out)
		}
	}
	if why := badModule("github.com/you/time"); why != "" {
		t.Errorf("a path of your own is refused: %s", why)
	}
}

// The list follows the Go that runs the test.
func TestStdPackagesIsComplete(t *testing.T) {
	out, err := exec.Command("go", "list", "std").Output()
	if err != nil {
		t.Fatal(err)
	}
	pkgs := strings.Fields(string(out))
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(strings.TrimSpace(string(root)), "src")
	files, _ := filepath.Glob(filepath.Join(src, "*", "*.go")) // experiments too
	if len(files) == 0 {
		t.Fatalf("no packages in %s", src)
	}
	for _, f := range files {
		pkgs = append(pkgs, filepath.Base(filepath.Dir(f)))
	}
	for _, pkg := range pkgs {
		first, _, _ := strings.Cut(pkg, "/")
		if first != "internal" && first != "vendor" && !slices.Contains(stdPackages, first) {
			t.Errorf("stdPackages lacks %q", first)
		}
	}
}
