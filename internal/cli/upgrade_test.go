package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChangelogNotes(t *testing.T) {
	src, _ := os.ReadFile("testdata/CHANGELOG.sample.md")
	got := changelogNotes(string(src), "v0.22.0", "v0.25.0")
	want := "## v0.24.0: Breaking changes\n\n- **The `GroupGET` family is removed.** Use `GET` with a group.\n\n" +
		"## v0.23.0: Security\n\n- **NUL bytes are refused** in bound strings."
	if got != want {
		t.Errorf("notes:\n%s\nwant:\n%s", got, want)
	}
	if got := changelogNotes(string(src), "v0.24.0", "v0.25.0"); got != "" {
		t.Errorf("nothing to read from v0.24.0 to v0.25.0, got:\n%s", got)
	}
}

// From 1.0 on, an API may be removed a year after its "Deprecated" note, and
// upgrade did not show that note.
func TestChangelogNotesShowDeprecations(t *testing.T) {
	src := "## [1.2.0] - 2027-05-01\n\n### Added\n\n- x\n\n### Deprecated\n\n- `Foo`: use `Bar`.\n\n### Fixed\n\n- y\n"
	if got, want := changelogNotes(src, "v1.1.0", "v1.2.0"), "## v1.2.0: Deprecated\n\n- `Foo`: use `Bar`."; got != want {
		t.Errorf("notes:\n%s\nwant:\n%s", got, want)
	}
}

func TestUpgradeTarget(t *testing.T) {
	for _, tc := range []struct{ project, to, want, err string }{
		{"v0.19.0", "", frameworkVersion, ""},
		{frameworkVersion, "", "", ""},
		{"v9.0.0", "", "", ""}, // never a downgrade
		{"v0.19.0", "v0.20.0", "v0.20.0", ""},
		{"v0.19.0", "latest", "", "not a version"},
	} {
		got, err := upgradeTarget(tc.project, tc.to)
		if got != tc.want || (tc.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("upgradeTarget(%q, %q) = %q, %v", tc.project, tc.to, got, err)
		}
	}
}

// fakeTools answers like the module proxy and records the commands.
func fakeTools(t *testing.T, latestFW, latestCLI string, fail string) *[]string {
	t.Helper()
	var ran []string
	src := t.TempDir()
	b, _ := os.ReadFile("testdata/CHANGELOG.sample.md")
	_ = os.WriteFile(filepath.Join(src, "CHANGELOG.md"), b, 0o644)
	old := tools
	t.Cleanup(func() { tools = old })
	tools = moduleTools{
		latest: func(_ context.Context, module string) (string, error) {
			if module == frameworkModule {
				return latestFW, nil
			}
			return latestCLI, nil
		},
		source: func(_ context.Context, module, version string) (string, error) { return src, nil },
		run: func(_ context.Context, _ string, out io.Writer, name string, args ...string) error {
			c := strings.Join(append([]string{name}, args...), " ")
			ran = append(ran, c)
			if c == fail {
				outln(out, "compile error")
				return errors.New("exit status 1")
			}
			return nil
		},
	}
	return &ran
}

func projectOn(t *testing.T, version string) string {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module app\n\ngo 1.27\n\nrequire github.com/naufalraism/aemeath "+version+"\n"), 0o644)
	return dir
}

// Without --apply nothing is run; the notes between the two versions are
// shown with the command that applies them.
func TestUpgradeCheckChangesNothing(t *testing.T) {
	ran := fakeTools(t, frameworkVersion, resolveVersion(), "")
	var out bytes.Buffer
	if err := runUpgrade(context.Background(), projectOn(t, "v0.22.0"), false, "", &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Framework  v0.22.0 in this project; newest " + frameworkVersion,
		"## v0.24.0: Breaking changes", "## v0.23.0: Security",
		"Run 'aemeath upgrade --apply' to upgrade the framework to " + frameworkVersion,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("lacks %q:\n%s", want, out.String())
		}
	}
	if len(*ran) != 0 {
		t.Errorf("check ran %v", *ran)
	}
}

func TestUpgradeApply(t *testing.T) {
	ran := fakeTools(t, frameworkVersion, resolveVersion(), "")
	var out bytes.Buffer
	if err := runUpgrade(context.Background(), projectOn(t, "v0.22.0"), true, "", &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	want := []string{"go get github.com/naufalraism/aemeath@" + frameworkVersion, "go mod tidy", "go build ./...", "go test ./..."}
	if strings.Join(*ran, "|") != strings.Join(want, "|") {
		t.Errorf("ran %v, want %v", *ran, want)
	}
	if !strings.Contains(out.String(), "✅ Upgraded to "+frameworkVersion) {
		t.Errorf("no success line:\n%s", out.String())
	}

	// A failed build stops before the tests and says how to undo.
	ran = fakeTools(t, frameworkVersion, resolveVersion(), "go build ./...")
	out.Reset()
	err := runUpgrade(context.Background(), projectOn(t, "v0.22.0"), true, "", &out)
	if err == nil || !strings.Contains(err.Error(), "go build ./... failed") || !strings.Contains(err.Error(), "undo with git") {
		t.Errorf("err = %v", err)
	}
	if len(*ran) != 3 {
		t.Errorf("ran %v after a failed build", *ran)
	}
}

func TestUpgradeSaysWhatElseToDo(t *testing.T) {
	for _, tc := range []struct {
		gomod, latestFW, latestCLI, want string
	}{
		{"require github.com/naufalraism/aemeath " + frameworkVersion, frameworkVersion, "v99.0.0", "A newer CLI exists"},
		{"require github.com/naufalraism/aemeath " + frameworkVersion, "v99.0.0", "v99.0.0", "upgrade the CLI first"},
		{"require github.com/naufalraism/aemeath " + frameworkVersion, frameworkVersion, resolveVersion(), "✅ The framework is up to date"},
		{"require github.com/naufalraism/aemeath v0.1.0\nreplace github.com/naufalraism/aemeath => ../fw", frameworkVersion, resolveVersion(), "replaced by a local checkout"},
	} {
		ran := fakeTools(t, tc.latestFW, tc.latestCLI, "")
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module app\n\ngo 1.27\n\n"+tc.gomod+"\n"), 0o644)
		var out bytes.Buffer
		if err := runUpgrade(context.Background(), dir, true, "", &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), tc.want) || len(*ran) != 0 {
			t.Errorf("%s: ran %v, output:\n%s", tc.want, *ran, out.String())
		}
	}
}
