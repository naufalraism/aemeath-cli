package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhichNotesOfAChangelogAreShown(t *testing.T) {
	const log = "## [Unreleased]\n\n### Breaking changes\n\n- unreleased\n\n## [0.5.0]\n\n### Breaking changes\n\n- five\n\n" +
		"## [0.4.0]\n\n### Upgrading\n\n- four\n\n### Fixed\n\n- not this\n\n### Security\n\n- four, too\n\n## [0.3.0]\n\nOnly text.\n\n" +
		"### Deprecated\n\n- three\n\n## Older\n\n- not this either\n\n### Security\n\n- nor this\n\n## [0.2.0]\n\n### Breaking changes\n\n- two\n\n## [0.1.0]\n\n### Security\n\n- one"
	five, four, three := "## v0.5.0: Breaking changes\n\n- five", "## v0.4.0: Upgrading\n\n- four\n\n## v0.4.0: Security\n\n- four, too", "## v0.3.0: Deprecated\n\n- three"
	two, one := "## v0.2.0: Breaking changes\n\n- two", "## v0.1.0: Security\n\n- one"
	for _, c := range []struct {
		from, to string
		want     []string
	}{
		{"v0.2.0", "v0.4.0", []string{four, three}},
		{"v0.4.0", "v0.5.0", []string{five}},
		{"v0.5.0", "v0.5.0", nil},
		{"", "v0.5.0", []string{five, four, three, two, one}},
	} {
		if got := changelogNotes(log, c.from, c.to); got != strings.Join(c.want, "\n\n") {
			t.Errorf("%s to %s:\n%s", c.from, c.to, got)
		}
	}
	if got, err := upgradeTarget("", ""); got != frameworkVersion || err != nil {
		t.Errorf("a project without the framework: %q %v", got, err)
	}
}

// Everything upgrade prints, and nothing else.
func TestUpgradeStepByStep(t *testing.T) {
	newer := "v9.0.0"
	cli := resolveVersion()
	fakePath(t, nil) // no git either
	head := func(project, latest, latestCLI string) string {
		return fmt.Sprintf("Framework  %s in this project; newest %s; this CLI is tested with %s\nCLI        %s; newest %s\n", project, latest, frameworkVersion, cli, latestCLI)
	}
	run := func(version, latest, latestCLI, to string, apply bool, failing string) (string, []string, error) {
		ran := fakeTools(t, latest, latestCLI, failing)
		var out bytes.Buffer
		err := runUpgrade(t.Context(), projectOn(t, version), apply, to, &out)
		return out.String(), *ran, err
	}
	check := func(name, got, want string, err error) {
		t.Helper()
		if got != want || err != nil {
			t.Errorf("%s: %v\n got %q\nwant %q", name, err, got, want)
		}
	}
	out, _, err := run(frameworkVersion, frameworkVersion, cli, "", false, "")
	check("up to date", out, head(frameworkVersion, frameworkVersion, cli)+"\n✅ The framework is up to date for this CLI ("+frameworkVersion+").\n", err)
	out, _, err = run(frameworkVersion, frameworkVersion, newer, "", false, "")
	check("a newer CLI", out, head(frameworkVersion, frameworkVersion, newer)+"👉 A newer CLI exists: go install "+cliModule+"/cmd/aemeath@latest\n\n✅ The framework is up to date for this CLI ("+frameworkVersion+").\n", err)
	out, _, err = run(frameworkVersion, newer, newer, "", false, "")
	check("a newer framework", out, head(frameworkVersion, newer, newer)+"👉 A newer framework than this CLI knows exists: upgrade the CLI first:\n   go install "+cliModule+"/cmd/aemeath@latest\n\n✅ The framework is up to date for this CLI ("+frameworkVersion+").\n", err)

	none := head("v0.24.0", frameworkVersion, cli) + "\nNo breaking changes or security notes between v0.24.0 and v0.25.0.\n"
	out, ran, err := run("v0.24.0", frameworkVersion, cli, "v0.25.0", false, "")
	check("nothing to read", out, none+"\nRun 'aemeath upgrade --apply --to v0.25.0' to upgrade the framework to v0.25.0.\n", err)
	if len(ran) != 0 {
		t.Errorf("ran %v", ran)
	}
	steps := "\n⬆️  Upgrading the framework to v0.25.0 ...\n$ go get github.com/naufalraism/aemeath@v0.25.0\n$ go mod tidy\n$ go build ./...\n$ go test ./...\n"
	out, ran, err = run("v0.24.0", frameworkVersion, cli, "v0.25.0", true, "")
	check("applied", out, none+steps+"\n✅ Upgraded to v0.25.0: it builds and the tests pass.\n", err)
	if strings.Join(ran, "; ") != "go get github.com/naufalraism/aemeath@v0.25.0; go mod tidy; go build ./...; go test ./..." {
		t.Errorf("ran %v", ran)
	}
	if out, _, err = run("v0.24.0", frameworkVersion, cli, "v0.25.0", true, "go test ./..."); err == nil || out != none+steps+"compile error\n\n⚠️  The framework is now v0.25.0, but some tests fail: see above and the CHANGELOG notes.\n" {
		t.Errorf("%v %q", err, out)
	}

	// With a frontend, and changes that git does not have yet.
	fakePath(t, map[string]string{"go": goScript, "git": "#!/bin/sh\necho ' M main.go'\n"})
	fakeTools(t, frameworkVersion, cli, "")
	dir := projectOn(t, "v0.24.0")
	write(t, dir, "web/src/api/client.ts", "old")
	var b bytes.Buffer
	err = runUpgrade(t.Context(), dir, true, "v0.25.0", &b)
	check("with a frontend", b.String(), none+"\n⚠️  There are uncommitted changes; git is the only undo for an upgrade.\n"+
		strings.Replace(steps, "$ go test", "$ aemeath ts --out web/src/api\ngo out\ngo err\n$ go test", 1)+"\n✅ Upgraded to v0.25.0: it builds and the tests pass.\n", err)
	if got := files(t, filepath.Join(dir, "web", "src", "api")); got != "/client.ts /hooks.ts" {
		t.Errorf("wrote %s", got)
	}
}

func TestTheSwitchesOfUpgrade(t *testing.T) {
	for _, args := range [][]string{{"upgrade"}, {"upgrade", "--check"}, {"upgrade", "--apply"}} {
		fakeTools(t, frameworkVersion, resolveVersion(), "")
		if out, err := runCLI(t, projectOn(t, frameworkVersion), args...); err != nil || !strings.Contains(out, "up to date") {
			t.Errorf("%v: %v %s", args, err, out)
		}
	}
	if _, err := runCLI(t, projectOn(t, frameworkVersion), "upgrade", "--check", "--apply"); err == nil || !strings.Contains(err.Error(), "use one of them") {
		t.Errorf("%v", err)
	}
}

// How the go command is asked, and what is made of its answers.
func TestAskingTheModuleProxy(t *testing.T) {
	bin := fakePath(t, map[string]string{"go": goScript})
	asked, answer := filepath.Join(bin, "asked"), filepath.Join(bin, "answer")
	t.Setenv("ASKED", asked)
	t.Setenv("ANSWER", answer)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Chdir(t.TempDir()) // the project, whose go.mod plays no part
	real, _ := filepath.EvalSymlinks(tmp)
	check := func(name, content, want, wantErr, wantAsked string, ask func() (string, error)) {
		t.Helper()
		write(t, bin, "answer", content)
		got, err := ask()
		if got != want || (err == nil) != (wantErr == "") || (err != nil && !strings.Contains(err.Error(), wantErr)) {
			t.Errorf("%s: %q %v", name, got, err)
		}
		if b, _ := os.ReadFile(asked); strings.TrimSpace(string(b)) != wantAsked+" in "+real {
			t.Errorf("%s: asked %s", name, b)
		}
	}
	latest := func() (string, error) { return goLatest(t.Context(), "x/y") }
	source := func() (string, error) { return goSource(t.Context(), "x/y", "v1.0.0") }
	check("a version", `{"Version":"v1.2.3"}`, "v1.2.3", "", "list -m -json x/y@latest", latest)
	check("no version", `{"Path":"x"}`, "", "unexpected answer", "list -m -json x/y@latest", latest)
	check("no JSON", `oops`, "", `unexpected answer "oops"`, "list -m -json x/y@latest", latest)
	check("a folder", `{"Dir":"/d"}`, "/d", "", "mod download -json x/y@v1.0.0", source)
	check("no folder", `{}`, "", "unexpected answer", "mod download -json x/y@v1.0.0", source)

	dir := t.TempDir()
	real, _ = filepath.EvalSymlinks(dir)
	var out bytes.Buffer
	if err := runCommand(t.Context(), dir, &out, "go", "mod", "tidy"); err != nil || out.String() != "tidy in "+real+"\ntidy says\n" {
		t.Errorf("%v %q", err, out.String())
	}
	write(t, bin, "fails", "")
	t.Setenv("TIDY_FAILS", filepath.Join(bin, "fails"))
	if err := runCommand(t.Context(), dir, io.Discard, "go", "mod", "tidy"); err == nil {
		t.Error("a command that failed")
	}
}

func TestDoctorStepByStep(t *testing.T) {
	bin := fakePath(t, map[string]string{
		"go":  strings.Replace(goScript, `"mod tidy")`, "\"env GOVERSION\") ;;\n\"mod tidy\")", 1),
		"git": "#!/bin/sh\n[ \"$1\" = ls-files ] && { echo \"fatal: odd ($LC_ALL)\" >&2; exit 128; }\nexit 9\n",
	})
	if tracked, why := gitTracks(t.Context(), t.TempDir(), ".env"); tracked || why != "odd (C)" {
		t.Errorf("a repository git cannot read: %v %q", tracked, why)
	}
	drop(bin, "git")
	dir := t.TempDir()
	port := freePort(t)
	t.Setenv("PORT", port)
	_ = os.Unsetenv("DATABASE_URL")
	write(t, dir, "go.mod", "module shop\n\ngo 1.27\n\nrequire github.com/naufalraism/aemeath "+frameworkVersion+"\n")
	write(t, dir, "main.go", "package main\n\nimport _ \"github.com/naufalraism/aemeath/db/postgres\"\n\n// aemeath:plugins\n// aemeath:handlers\n")
	write(t, dir, ".env.example", "Z=1\nB=1\nD=1\nA=1\nC=1\n")
	var out bytes.Buffer
	failed, err := runDoctor(t.Context(), dir, false, &out)
	want := "\n✅ framework " + frameworkVersion + ", the version this CLI is tested with\n" +
		"✅ go.mod and go.sum are tidy\n" +
		"⚠️  .env.example exists but .env does not\n   👉 copy .env.example to .env and fill in your values\n" +
		"❌ .env is not in .gitignore: its secrets would be committed\n   👉 add a line .env to .gitignore\n" +
		"✅ port " + port + " is free\n✅ main.go has the markers aemeath generate uses\n" +
		"⚠️  DATABASE_URL is not set: the app cannot reach postgres\n   👉 set it in .env (see .env.example), or start the database with docker compose up -d db (aemeath generate docker writes the docker-compose.yml)\n" +
		"\n4 ok, 2 to look at, 2 failed.\n"
	got := out.String()
	const goMissing = "❌ Go is not in PATH\n   👉 install Go from https://go.dev/dl and open a new terminal\n"
	facts, checks, ok := strings.Cut(got, "\n"+goMissing)
	if !ok || !strings.HasSuffix(facts, ", guessed from the files\n") || "\n"+checks != want || failed != 2 || err != nil {
		t.Errorf("%d %v\n got %q\nwant %q", failed, err, got, want)
	}
	write(t, dir, ".env", "Z=1\n")
	if f := checkDotEnv(dir, readEnvFile(filepath.Join(dir, ".env"))); len(f) != 1 || f[0].what != ".env lacks A, B, C, D from .env.example" {
		t.Errorf("%+v", f)
	}
	if f := checkMarkers(t.TempDir()); f.status != statusSkip {
		t.Errorf("without a main.go: %+v", f)
	}
	if _, err := runDoctor(t.Context(), dir, false, deaf{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("into a closed pipe: %v", err)
	}
	c := newRootCmd()
	c.SetOut(deaf{})
	c.SetErr(io.Discard)
	c.SetArgs([]string{"doctor"})
	t.Chdir(dir)
	if err := c.Execute(); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("the command, into a closed pipe: %v", err)
	}

	// The TypeScript in web/.
	write(t, dir, "web/src/api/client.ts", "old")
	write(t, dir, "web/src/api/schemas.ts", "old")
	real, _ := filepath.EvalSymlinks(dir)
	write(t, dir, "web/src/api/hooks.ts", "// hooks in "+real+"\n")
	if f := checkGeneratedTS(t.Context(), dir); !strings.HasSuffix(f.what, ": client.ts, schemas.ts") || !strings.HasPrefix(f.fix, "aemeath ts --out web/src/api (") {
		t.Errorf("%+v", f)
	}
	drop(filepath.Join(dir, "web/src/api"), "schemas.ts")
	if f := checkGeneratedTS(t.Context(), dir); !strings.HasSuffix(f.what, ": client.ts") || !strings.HasPrefix(f.fix, "aemeath ts --out web/src/api --no-zod (") {
		t.Errorf("%+v", f)
	}
	write(t, dir, "build_fails", "")
	if f := checkGeneratedTS(t.Context(), dir); f.status != statusSkip || !strings.Contains(f.what, "does not build or run") {
		t.Errorf("%+v", f)
	}
}

func TestDoctorComparesWithTheNewest(t *testing.T) {
	const project = "module x\n\nrequire github.com/naufalraism/aemeath v0.30.0\n"
	for name, c := range map[string]struct {
		gomod, latest string
		fail          error
		want          []string
	}{
		"newer":         {project, "v0.31.0", nil, []string{"framework v0.30.0; v0.31.0 is out"}},
		"newest":        {project, "v0.30.0", nil, []string{"framework v0.30.0 is the newest"}},
		"no framework":  {"module x\n", "v0.31.0", nil, nil},
		"not connected": {project, "", errors.New("no network\nand more"), []string{"newest versions not checked: no network"}},
	} {
		fakeTools(t, c.latest, resolveVersion(), "")
		if c.fail != nil {
			tools.latest = func(context.Context, string) (string, error) { return "", c.fail }
		}
		dir := t.TempDir()
		write(t, dir, "go.mod", c.gomod)
		var got []string
		for _, f := range checkOnline(t.Context(), dir) {
			if !strings.HasPrefix(f.what, "CLI ") {
				got = append(got, f.what)
			}
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
