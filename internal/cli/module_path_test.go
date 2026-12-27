package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// "aemeath new --module ../x" said "created", and the go command could not
// read the project. What the CLI accepts must be what Go accepts.
func TestModulePathsAsGoSeesThem(t *testing.T) {
	for _, module := range []string{
		"app", "my-app", "a.b_c", "example.com/app", "github.com/you/app", "github.com/you/app/v2", "x/~y", "a/b.c/d-e", "App",
		"../x", "/abs", "-x", "a//b", "a/", ".", "..", "a/../b", "a/./b", "github.com/you/.x", "example.com/x.", "a/con", "a/NUL.txt", "a/x~1", "a/x~12.y", "x~1y",
	} {
		// The verdict of Go: does such a module build, with a package of its
		// own in it, as handlers/ is?
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.27\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nimport _ \""+module+"/sub\"\n\nfunc main() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sub", "sub.go"), []byte("package sub\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("go", "build", "-o", os.DevNull, ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		goAccepts := err == nil

		root := filepath.Join(t.TempDir(), "demo")
		root2 := newRootCmd()
		var b bytes.Buffer
		root2.SetOut(&b)
		root2.SetErr(&b)
		root2.SetArgs([]string{"new", root, "--no-tidy", "--module=" + module})
		err = root2.Execute()
		if (err == nil) != goAccepts {
			t.Errorf("--module %q: the CLI says %v, Go says %v %s", module, err, goAccepts, out)
		}
		if err != nil && fileExists(root) {
			t.Errorf("--module %q was refused, but files were written", module)
		}
	}
}
