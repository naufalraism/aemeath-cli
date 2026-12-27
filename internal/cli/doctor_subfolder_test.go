package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The project may be a folder of a larger repository. Only a .git in the
// project itself was looked for, so with .env committed there doctor said all
// was well, and it called one that the outer .gitignore covers a danger.
func TestDoctorFindsTheRepositoryAroundTheProject(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
	}
	dir := filepath.Join(root, "services", "shop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, ".env", "JWT_SECRET=x\n")
	git("init", "-q")
	if f := checkGitignore(t.Context(), dir); f.status != statusFail {
		t.Errorf("not ignored: %+v", f)
	}
	write(t, root, ".gitignore", ".env\n")
	if f := checkGitignore(t.Context(), dir); f.status != statusOK {
		t.Errorf("ignored by the .gitignore of the repository: %+v", f)
	}
	write(t, dir, ".gitignore", ".env\n")
	git("add", "-f", "services/shop/.env")
	if f := checkGitignore(t.Context(), dir); f.status != statusFail || !strings.Contains(f.what, "in git already") {
		t.Errorf("in git: %+v", f)
	}
}
