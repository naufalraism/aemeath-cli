package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const (
	frameworkModule = "github.com/naufalraism/aemeath"
	cliModule       = "github.com/naufalraism/aemeath-cli"
)

// moduleTools reach the module proxy through the go command, so GOPROXY,
// GOPRIVATE and GOFLAGS are honored as for any go get. Tests replace them.
type moduleTools struct {
	// latest returns the newest released version of a module.
	latest func(ctx context.Context, module string) (string, error)
	// source downloads a module version and returns the folder it is in.
	source func(ctx context.Context, module, version string) (string, error)
	// run runs a command in dir, writing its output to out.
	run func(ctx context.Context, dir string, out io.Writer, name string, args ...string) error
}

var tools = moduleTools{latest: goLatest, source: goSource, run: runCommand}

func goLatest(ctx context.Context, module string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var out, errs bytes.Buffer
	cmd := command(ctx, "go", "list", "-m", "-json", module+"@latest")
	cmd.Stdout, cmd.Stderr = &out, &errs
	// Outside a module: go list -m module@latest needs no go.mod.
	cmd.Dir = os.TempDir()
	if err := ended(cmd.Run()); err != nil {
		return "", fmt.Errorf("looking up the latest %s: %v: %s", module, err, firstLine(strings.TrimSpace(errs.String())))
	}
	var m struct{ Version string }
	if err := json.Unmarshal(out.Bytes(), &m); err != nil || m.Version == "" {
		return "", fmt.Errorf("looking up the latest %s: unexpected answer %q", module, firstLine(out.String()))
	}
	return m.Version, nil
}

func goSource(ctx context.Context, module, version string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var out, errs bytes.Buffer
	cmd := command(ctx, "go", "mod", "download", "-json", module+"@"+version)
	cmd.Stdout, cmd.Stderr = &out, &errs
	cmd.Dir = os.TempDir()
	if err := ended(cmd.Run()); err != nil {
		return "", fmt.Errorf("downloading %s@%s: %v: %s", module, version, err, firstLine(strings.TrimSpace(errs.String()+out.String())))
	}
	var m struct{ Dir string }
	if err := json.Unmarshal(out.Bytes(), &m); err != nil || m.Dir == "" {
		return "", fmt.Errorf("downloading %s@%s: unexpected answer %q", module, version, firstLine(out.String()))
	}
	return m.Dir, nil
}

func runCommand(ctx context.Context, dir string, out io.Writer, name string, args ...string) error {
	cmd := command(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	return ended(cmd.Run())
}

// versions is what "upgrade" and "doctor --online" compare.
type versions struct {
	project, latestFramework string // the framework the project requires, and the newest release
	cli, latestCLI           string
}

// lookUpVersions asks the module proxy for the newest framework and CLI.
func lookUpVersions(ctx context.Context, dir string) (versions, error) {
	v := versions{cli: resolveVersion()}
	v.project, _ = projectFramework(dir)
	var err error
	if v.latestFramework, err = tools.latest(ctx, frameworkModule); err != nil {
		return v, err
	}
	v.latestCLI, err = tools.latest(ctx, cliModule)
	return v, err
}

// upgradeTarget is the framework version --apply goes to: the one this CLI
// is tested with, unless --to names another, and never a downgrade.
func upgradeTarget(project, to string) (string, error) {
	target := frameworkVersion
	if to != "" {
		if !semverRe.MatchString(to) {
			return "", fmt.Errorf("--to %q is not a version like v0.25.0", to)
		}
		target = to
	}
	if project != "" && !versionLess(project, target) {
		return "", nil
	}
	return target, nil
}

var semverRe = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

// changelogNotes returns the parts of CHANGELOG.md that matter when going
// from one version to another: for each release after from, up to and
// including to, its "Breaking changes", "Security", "Upgrading" and
// "Deprecated" sections. A deprecated API may be removed after a year, so its
// notes are the time to change.
func changelogNotes(changelog, from, to string) string {
	release := regexp.MustCompile(`^## \[(\d+\.\d+\.\d+[^\]]*)\]`)
	var sections []string
	var cur *strings.Builder
	flush := func() {
		if cur != nil {
			sections = append(sections, strings.TrimSpace(cur.String()))
			cur = nil
		}
	}
	inRange := false
	var version string
	for _, line := range strings.Split(changelog, "\n") {
		if m := release.FindStringSubmatch(line); m != nil {
			flush()
			version = "v" + m[1]
			inRange = (from == "" || versionLess(from, version)) && !versionLess(to, version)
			continue
		}
		if title, ok := strings.CutPrefix(line, "### "); ok {
			flush()
			if inRange && (strings.HasPrefix(title, "Breaking") || strings.HasPrefix(title, "Security") || strings.HasPrefix(title, "Upgrading") || strings.HasPrefix(title, "Deprecated")) {
				cur = &strings.Builder{}
				fmt.Fprintf(cur, "## %s: %s\n", version, title)
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			flush() // [Unreleased] and anything else that is not a release
			inRange = false
			continue
		}
		if cur != nil {
			cur.WriteString(line)
			cur.WriteByte('\n')
		}
	}
	flush()
	return strings.Join(sections, "\n\n")
}

func newUpgradeCmd() *cobra.Command {
	var apply, check bool
	var to string
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Show newer framework and CLI versions; --apply upgrades the framework",
		Long: `Without --apply (or with --check, which is the same) nothing changes: it asks
the Go module proxy for the newest framework and CLI, and shows the
"Breaking changes", "Security", "Upgrading" and "Deprecated" notes of the
framework releases between the project's version and the one --apply would
install.

--apply upgrades the project's framework to the version this CLI is tested
with (or --to vX.Y.Z), runs go mod tidy, builds, runs the tests and rewrites
web/src/api when the project has it. Commit your work first: git is the undo.

To upgrade the CLI itself:
  go install github.com/naufalraism/aemeath-cli/cmd/aemeath@latest`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if apply && check {
				return errors.New("--check only shows; --apply upgrades: use one of them")
			}
			ctx, stop := untilStopped()
			defer stop()
			return runUpgrade(ctx, ".", apply, to, cmd.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "upgrade the framework in this project")
	cmd.Flags().BoolVar(&check, "check", false, "only show what is available (the default)")
	cmd.Flags().StringVar(&to, "to", "", "with --apply: the framework version to install (default: the one this CLI is tested with)")
	return cmd
}

func runUpgrade(ctx context.Context, dir string, apply bool, to string, out io.Writer) error {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return errors.New("no go.mod here: run aemeath upgrade in the project folder")
	}
	v, err := lookUpVersions(ctx, dir)
	if err != nil {
		return fmt.Errorf("%w (are you online? GOPROXY is used, as for go get)", err)
	}
	target, err := upgradeTarget(v.project, to)
	if err != nil {
		return err
	}
	_, replaced := projectFramework(dir)

	outf(out, "Framework  %s in this project; newest %s; this CLI is tested with %s\n", orUnknown(v.project), v.latestFramework, frameworkVersion)
	outf(out, "CLI        %s; newest %s\n", v.cli, v.latestCLI)
	if versionLess(frameworkVersion, v.latestFramework) {
		outf(out, "👉 A newer framework than this CLI knows exists: upgrade the CLI first:\n   go install %s/cmd/aemeath@latest\n", cliModule)
	} else if versionLess(v.cli, v.latestCLI) {
		outf(out, "👉 A newer CLI exists: go install %s/cmd/aemeath@latest\n", cliModule)
	}
	switch {
	case replaced:
		outln(out, "\nThe framework is replaced by a local checkout in go.mod: upgrade that checkout instead.")
		return nil
	case target == "":
		outf(out, "\n✅ The framework is up to date for this CLI (%s).\n", orUnknown(v.project))
		return nil
	}

	src, err := tools.source(ctx, frameworkModule, target)
	if err != nil {
		return err
	}
	changelog, err := os.ReadFile(filepath.Join(src, "CHANGELOG.md"))
	if err != nil {
		outf(out, "\n⚠️  The CHANGELOG of %s could not be read (%v): look for breaking changes and security notes at https://%s/releases\n", target, err, frameworkModule)
	} else if notes := changelogNotes(string(changelog), v.project, target); notes != "" {
		outf(out, "\nRead before upgrading from %s to %s (from the framework's CHANGELOG):\n\n%s\n", orUnknown(v.project), target, notes)
	} else {
		outf(out, "\nNo breaking changes or security notes between %s and %s.\n", orUnknown(v.project), target)
	}
	if !apply {
		flags := "--apply"
		if to != "" {
			flags += " --to " + to // without it --apply goes to another version
		}
		outf(out, "\nRun 'aemeath upgrade %s' to upgrade the framework to %s.\n", flags, target)
		return nil
	}

	if dirty := runQuiet(ctx, dir, "git", "status", "--porcelain"); dirty != "" {
		outln(out, "\n⚠️  There are uncommitted changes; git is the only undo for an upgrade.")
	}
	outf(out, "\n⬆️  Upgrading the framework to %s ...\n", target)
	steps := [][]string{
		{"go", "get", frameworkModule + "@" + target},
		{"go", "mod", "tidy"},
		{"go", "build", "./..."},
	}
	for _, s := range steps {
		outf(out, "$ %s\n", strings.Join(s, " "))
		if err := tools.run(ctx, dir, out, s[0], s[1:]...); err != nil {
			return fmt.Errorf("%s failed: %w; fix the errors above (the CHANGELOG notes say what changed), or undo with git", strings.Join(s, " "), err)
		}
	}
	if api := filepath.Join(dir, "web", "src", "api"); fileExists(filepath.Join(api, "client.ts")) {
		noZod := !fileExists(filepath.Join(api, "schemas.ts"))
		outln(out, "$ aemeath ts --out web/src/api")
		if _, err := buildAndRun(ctx, dir, ".", genOptions{outDir: api, noZod: noZod}, out, out); err != nil {
			return fmt.Errorf("rewriting web/src/api failed: %w", err)
		}
	}
	outln(out, "$ go test ./...")
	if err := tools.run(ctx, dir, out, "go", "test", "./..."); err != nil {
		outf(out, "\n⚠️  The framework is now %s, but some tests fail: see above and the CHANGELOG notes.\n", target)
		return errors.New("tests failed after the upgrade")
	}
	outf(out, "\n✅ Upgraded to %s: it builds and the tests pass.\n", target)
	return nil
}
