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
	// A safe.directory of the machine (a CI runner may trust every folder)
	// would let git read the repository anyway: only this test's config counts.
	empty := filepath.Join(t.TempDir(), "gitconfig")
	write(t, filepath.Dir(empty), "gitconfig", "")
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1") // git's own switch for its tests
	// A git built without that switch reads the repository anyway.
	if exec.Command("git", "-C", dir, "status").Run() == nil {
		t.Log("this git does not know GIT_TEST_ASSUME_DIFFERENT_OWNER: another owner is not tested")
	} else if f := checkGitignore(t.Context(), dir); f.status != statusSkip || !strings.Contains(f.what, "dubious ownership") || !strings.Contains(f.fix, "git status") {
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
