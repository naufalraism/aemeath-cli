package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// With .env committed, the advice was to add it to .gitignore, where it
// already was: that changes nothing, and the secrets are out.
func TestDoctorSaysThatDotEnvIsCommitted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
	}
	for name, content := range map[string]string{".gitignore": ".env\n", ".env": "JWT_SECRET=x\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	if f := checkGitignore(t.Context(), dir); f.status != statusOK {
		t.Errorf("ignored and not committed: %+v", f)
	}
	git("add", "-f", ".env")
	f := checkGitignore(t.Context(), dir)
	if f.status != statusFail || !strings.Contains(f.fix, "git rm --cached .env") || !strings.Contains(f.fix, "replace every password") {
		t.Errorf("in git: %+v", f)
	}
	git("rm", "-q", "--cached", ".env")
	if f := checkGitignore(t.Context(), dir); f.status != statusOK {
		t.Errorf("after the fix: %+v", f)
	}
}
