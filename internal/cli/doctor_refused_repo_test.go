package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// git does not read a repository of another user, or one that is damaged.
// Doctor then looked into .gitignore and said that all was well, whatever had
// been committed.
func TestDoctorSaysWhenGitCannotReadTheRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	write(t, dir, ".env", "JWT_SECRET=x\n")
	write(t, dir, ".gitignore", ".env\n")
	if b, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1") // git's own switch for its tests
	f := checkGitignore(t.Context(), dir)
	if f.status != statusSkip || !strings.Contains(f.what, "dubious ownership") || !strings.Contains(f.fix, "git status") {
		t.Errorf("a repository of somebody else: %+v", f)
	}
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "")
	_ = os.Unsetenv("GIT_TEST_ASSUME_DIFFERENT_OWNER")
	write(t, filepath.Join(dir, ".git"), "config", "[core\n")
	if f := checkGitignore(t.Context(), dir); f.status != statusSkip || !strings.Contains(f.what, "was not checked") {
		t.Errorf("a damaged repository: %+v", f)
	}
	// No repository at all: .gitignore decides, as before.
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if f := checkGitignore(t.Context(), dir); f.status == statusSkip {
		t.Errorf("no repository: %+v", f)
	}
}
