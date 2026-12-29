package cli

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

//go:embed templates/*
var templateFS embed.FS

// render executes an embedded template. Go output is run through gofmt, which
// also catches templates that would generate uncompilable code.
func render(tmplName string, data any) ([]byte, error) {
	content, err := templateFS.ReadFile("templates/" + tmplName)
	if err != nil {
		return nil, fmt.Errorf("reading template %s: %w", tmplName, err)
	}
	tmpl, err := template.New(tmplName).Option("missingkey=error").Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("parsing template %s: %w", tmplName, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("executing template %s: %w", tmplName, err)
	}
	if strings.HasSuffix(tmplName, ".go.tmpl") {
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			return nil, fmt.Errorf("template %s generated invalid Go code: %w", tmplName, err)
		}
		return formatted, nil
	}
	return buf.Bytes(), nil
}

// writeFile writes content to path, creating parent directories. It refuses
// to overwrite an existing file unless force is set, so re-running a
// generator can never destroy hand-written code.
func writeFile(path string, content []byte, force bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if force {
		return atomicWrite(path, content) // the old file stays when the new one cannot be written
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("%s already exists (use --force to overwrite)", path)
		}
		return err
	}
	_, err = writeTo(f, content)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path) // half a file would refuse the next try
	}
	return err
}

type newFile struct {
	path    string
	content []byte
}

// writeFiles writes all files, or leaves none of the new ones behind: the next
// try would be refused because of them.
func writeFiles(files []newFile, force bool) error {
	var created []string
	for _, f := range files {
		isNew := !fileExists(f.path)
		if err := writeFile(f.path, f.content, force); err != nil {
			for _, path := range created {
				_ = os.Remove(path)
			}
			return err
		}
		if isNew {
			created = append(created, f.path)
		}
	}
	return nil
}

// writeTo is (*os.File).Write (a variable so a test can fill the disk).
var writeTo = (*os.File).Write

// renderTo renders a template and writes it to dest.
func renderTo(tmplName, dest string, data any, force bool) error {
	content, err := render(tmplName, data)
	if err != nil {
		return err
	}
	return writeFile(dest, content, force)
}

var moduleLine = regexp.MustCompile(`(?m)^\s*module\s+("[^"]+"|\S+)`)

// modulePath returns the module path declared in dir/go.mod, or "" if there is none.
func modulePath(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	m := moduleLine.FindSubmatch(data)
	if m == nil {
		return ""
	}
	return strings.Trim(string(m[1]), `"`)
}

// goVersion returns the installed toolchain as "1.27" (major.minor), falling
// back to the version the CLI itself was built with.
func goVersion() string {
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	if err == nil {
		if v := parseGoVersion(strings.TrimSpace(string(out))); v != "" {
			return v
		}
	}
	return "1.27"
}

var goVersionRe = regexp.MustCompile(`^go(\d+\.\d+)`)

func parseGoVersion(s string) string {
	if m := goVersionRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

var projectNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// outf and outln write user-facing output. A failed write to the terminal
// (a closed pipe, for example) is not something the CLI can act on.
func outf(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
func outln(w io.Writer, a ...any)               { _, _ = fmt.Fprintln(w, a...) }

// renderRaw reads an embedded file and replaces the given tokens, without
// treating it as a Go template.
func renderRaw(name string, replacements map[string]string) ([]byte, error) {
	b, err := templateFS.ReadFile("templates/" + name)
	if err != nil {
		return nil, fmt.Errorf("reading template %s: %w", name, err)
	}
	s := string(b)
	for token, value := range replacements {
		s = strings.ReplaceAll(s, token, value)
	}
	return []byte(s), nil
}
