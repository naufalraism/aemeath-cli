//go:build !windows

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// go starts git, npm starts node: a child that goes on held aemeath upgrade
// and doctor long after their time limits.
func TestCommandsDoNotWaitForAChild(t *testing.T) {
	bin := t.TempDir()
	slow := filepath.Join(bin, "slow.pid")
	script := "#!/bin/sh\nsleep 30 &\necho $! >> " + slow + "\ncase \"$1\" in\n--version) echo v9 ;;\n*) sleep 30 ;;\nesac\n"
	for _, name := range []string{"go", "npm", "git"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Cleanup(func() { _ = command(context.Background(), "sh", "-c", "kill $(cat "+slow+")").Run() })
	for name, run := range map[string]func(ctx context.Context){
		"go list":     func(ctx context.Context) { _, _ = goLatest(ctx, "x") },
		"go download": func(ctx context.Context) { _, _ = goSource(ctx, "x", "v1.0.0") },
		"go build": func(ctx context.Context) {
			_ = (&runner{dir: bin, pkg: ".", stdout: t.Output(), stderr: t.Output()}).build(ctx)
		},
		"go get":      func(ctx context.Context) { _ = runCommand(ctx, bin, t.Output(), "go", "get") },
		"go mod tidy": func(ctx context.Context) { checkTidy(ctx, bin) },
		"git":         func(ctx context.Context) { _, _ = gitTracks(ctx, bin, ".env") },
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		start := time.Now()
		run(ctx)
		cancel()
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s took %v", name, d)
		}
	}
	// The program itself ended well: that counts.
	if v := runQuiet(context.Background(), bin, "npm", "--version"); v != "v9" {
		t.Errorf("npm --version gave %q", v)
	}
}

// A new command goes through command() as well.
func TestEveryTimedCommandUsesTheHelper(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 10 {
		t.Fatal(files, err)
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if f != "stop.go" && !strings.HasSuffix(f, "_test.go") && strings.Contains(string(src), "exec.CommandContext(") {
			t.Errorf("%s calls exec.CommandContext: use command", f)
		}
	}
}

// What a command answered counts although a child of it goes on, and what it
// complained about reaches the message.
func TestAnswersOfACommandThatLeavesAChild(t *testing.T) {
	bin := t.TempDir()
	left := filepath.Join(bin, "left.pid")
	script := "#!/bin/sh\nsleep 30 &\necho $! >> " + left + "\n" + `case "$*" in
*bad*) echo 'no such module' >&2; exit 1 ;;
*odd*) echo '{}' ;;
*ls-files*) echo .env ;;
*) echo '{"Version":"v1.2.3","Dir":"/src"}' ;;
esac
`
	for _, name := range []string{"go", "git"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Cleanup(func() { _ = command(context.Background(), "sh", "-c", "kill $(cat "+left+")").Run() })
	ctx := context.Background()
	if v, err := goLatest(ctx, "x"); v != "v1.2.3" || err != nil {
		t.Errorf("the latest version: %q %v", v, err)
	}
	if d, err := goSource(ctx, "x", "v1.2.3"); d != "/src" || err != nil {
		t.Errorf("the source: %q %v", d, err)
	}
	if tracked, why := gitTracks(ctx, bin, ".env"); !tracked || why != "" {
		t.Errorf("git tracks .env: %v %q", tracked, why)
	}
	for module, want := range map[string]string{"bad": "no such module", "odd": "unexpected answer"} {
		if _, err := goLatest(ctx, module); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("go list of %s: %v", module, err)
		}
		if _, err := goSource(ctx, module, "v1.0.0"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("go mod download of %s: %v", module, err)
		}
	}
}
