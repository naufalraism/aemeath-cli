package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func files(t *testing.T, dir string) string {
	t.Helper()
	var names []string
	if err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, filepath.ToSlash(strings.TrimPrefix(path, dir)))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return strings.Join(names, " ")
}

// A database that is not the one main.go opens was accepted, and the app went
// on using the other one without a word.
func TestGenerateRefusesASecondDatabase(t *testing.T) {
	for _, c := range []struct {
		has, asked string
		noWire, ok bool
	}{
		{"sqlite", "mysql", false, false}, {"sqlite", "postgres", false, false}, {"postgres", "sqlite", false, false}, {"mysql", "postgres", false, false},
		{"sqlite", "sqlite", false, true}, {"postgres", "postgres", false, true}, {"mysql", "", false, true}, {"", "mysql", false, true},
		{"sqlite", "mysql", true, true}, // the user edits main.go
		{"own", "mysql", false, true},   // not known which one it is
		{"both", "sqlite", false, true}, {"both", "postgres", false, true}, {"both", "mysql", false, false},
	} {
		dir := t.TempDir()
		write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
		main := "package main\n\nfunc main() {\n\tapp := aemeath.New()\n\t// " + markerPlugins + "\n\t// " + markerHandlers + "\n}\n"
		opens := ""
		switch c.has {
		case "":
		case "own":
			opens = "\t_ = app.RegisterPlugin(db.New(gormDB))\n"
		case "both": // one in production, the other on this machine
			opens = "\tif url == \"\" {\n\t\t_, _ = sqlite.Open(\"app.db\")\n\t} else {\n\t\t_, _ = postgres.Open(url)\n\t}\n"
		default:
			opens = "\t" + dbManualLine(c.has) + "\n"
		}
		main = strings.Replace(main, "\t// "+markerPlugins, opens+"\t// "+markerPlugins, 1)
		write(t, dir, "main.go", main)
		before := files(t, dir)
		var out strings.Builder
		err := generateResource(&out, resourceOpts{Root: dir, Name: "Note", DB: true, Database: c.asked, NoWire: c.noWire})
		if c.ok {
			if err != nil {
				t.Errorf("%+v: %v", c, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "main.go opens "+strings.Replace(c.has, "both", "postgres", 1)) || files(t, dir) != before {
			t.Errorf("%+v: %v\n%s\n%s", c, err, files(t, dir), out.String())
		}
	}
}

// In a folder that is no project, nothing is written by any of them.
func TestGenerateNeedsAProject(t *testing.T) {
	for _, line := range []string{"api Note", "test Note", "job Mail", "model Car", "middleware Audit", "docker"} {
		dir := t.TempDir()
		_, err := runCLI(t, dir, append([]string{"generate"}, strings.Fields(line)...)...)
		if err == nil || !strings.Contains(err.Error(), "go.mod not found") || files(t, dir) != "" {
			t.Errorf("generate %s: %v, wrote %q", line, err, files(t, dir))
		}
	}
}

// generate docker writes its three files or none.
func TestGenerateDockerWritesAllOrNothing(t *testing.T) {
	for _, has := range []string{"Dockerfile", "docker-compose.yml", ".dockerignore"} {
		dir := t.TempDir()
		write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
		write(t, dir, has, "mine")
		before := files(t, dir)
		if _, err := runCLI(t, dir, "generate", "docker"); err == nil || !strings.Contains(err.Error(), has+" already exist") || files(t, dir) != before {
			t.Errorf("with a %s: %v; now %s", has, err, files(t, dir))
		}
		if _, err := runCLI(t, dir, "generate", "docker", "--force"); err != nil {
			t.Error(err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, has)); string(b) == "mine" {
			t.Errorf("--force left %s", has)
		}
	}
}
