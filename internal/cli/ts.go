package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// envTypeScriptOut is the variable that makes an Aemeath application write its
// TypeScript files and exit instead of serving (App.Listen checks it).
const envTypeScriptOut = "AEMEATH_TS_OUT"

// envOpenAPIOut asks the application (framework v0.25.0 and later) to write
// its OpenAPI document to the file it names, next to the TypeScript.
const envOpenAPIOut = "AEMEATH_OPENAPI_OUT"

// tsFiles are the files an application writes.
var tsFiles = []string{"client.ts", "schemas.ts", "hooks.ts"}

// errGenTimeout: the program did not reach app.Listen in time.
var errGenTimeout = errors.New("the program did not exit within")

// genOptions says what to do with what the application writes.
type genOptions struct {
	outDir  string        // where to copy the TypeScript files; "" copies none
	noZod   bool          // leave schemas.ts out (no "zod" package in the frontend)
	timeout time.Duration // how long the program may take (default 60 seconds)
}

// genResult is what one run of the application in generate mode gave.
type genResult struct {
	openAPI []byte // the OpenAPI document; nil from a framework older than v0.25.0
	note    string // a warning for the user, or ""
}

// copied returns the TypeScript files to copy.
func (o genOptions) copied() []string {
	if !o.noZod {
		return tsFiles
	}
	return []string{"client.ts", "hooks.ts"}
}

// generate runs the built application once in generate mode: it writes its
// TypeScript files and OpenAPI document and exits. The files are copied to
// o.outDir when it is set; the document is returned.
func generate(ctx context.Context, bin, dir string, o genOptions) (genResult, error) {
	var abs string
	if o.outDir != "" {
		var err error
		if abs, err = filepath.Abs(o.outDir); err != nil {
			return genResult{}, err
		}
	}
	// The program writes into an empty folder of its own: files it did not
	// write are then missing, even when an earlier run left them in outDir.
	stage, err := os.MkdirTemp("", "aemeath-ts-out-")
	if err != nil {
		return genResult{}, err
	}
	defer func() { _ = os.RemoveAll(stage) }()

	if o.timeout <= 0 {
		o.timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	env, _, err := serverEnv(dir)
	if err != nil {
		return genResult{}, err
	}
	docPath := filepath.Join(stage, "openapi.json")
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = dir
	cmd.Env = append(env, envTypeScriptOut+"="+stage, envOpenAPIOut+"="+docPath)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	// A program that main started (a CSS watcher, for example) keeps the output
	// open after main has ended. Waiting for that never ended: the server did
	// not start, and nothing was said.
	cmd.WaitDelay = 500 * time.Millisecond
	runErr := cmd.Run()
	if errors.Is(runErr, exec.ErrWaitDelay) {
		runErr = nil // main itself ended well
	}
	if runErr != nil && ctx.Err() == context.DeadlineExceeded {
		return genResult{}, fmt.Errorf("%w %v; does main do work before app.Listen that blocks?\n%s", errGenTimeout, o.timeout, tail(out.String()))
	}

	var missing []string
	for _, name := range tsFiles {
		if _, err := os.Stat(filepath.Join(stage, name)); err != nil {
			missing = append(missing, name)
		}
	}
	if runErr != nil && (len(missing) > 0 || !strings.Contains(out.String(), envTypeScriptOut)) {
		return genResult{}, fmt.Errorf("running the program to generate TypeScript failed: %w\n%s", runErr, tail(out.String()))
	}
	if len(missing) > 0 {
		return genResult{}, fmt.Errorf("the program did not write %s. Does main call app.Listen (or app.Serve), and is the Aemeath framework recent enough to support it?\n%s",
			strings.Join(missing, ", "), tail(out.String()))
	}
	if abs != "" {
		if err := copyChanged(stage, abs, o.copied()); err != nil {
			return genResult{}, err
		}
	}
	var res genResult
	if b, err := os.ReadFile(docPath); err == nil {
		res.openAPI = b
	}
	if runErr != nil {
		// Projects written as log.Fatal(app.Listen(...)) exit with status 1 even
		// though Listen returned nil. The program said it wrote the files and
		// they are there, so the generation worked: warn instead of failing.
		res.note = "main exits with status 1 after app.Listen returns nil (log.Fatal(nil) prints <nil>). Use `if err := app.Listen(addr); err != nil { log.Fatal(err) }` so a clean shutdown exits with status 0."
	}
	return res, nil
}

// copyChanged copies the named files from src to dst, creating dst, and
// leaves a file alone when its content is already the same, so a bundler
// watching dst does not reload for nothing.
func copyChanged(src, dst string, names []string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if old, err := os.ReadFile(filepath.Join(dst, name)); err == nil && bytes.Equal(old, b) {
			continue
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// tail keeps the last lines of program output for an error message.
func tail(s string) string {
	s = strings.TrimSpace(s)
	lines := strings.Split(s, "\n")
	if len(lines) > 15 {
		lines = append([]string{"..."}, lines[len(lines)-15:]...)
	}
	return strings.Join(lines, "\n")
}

// buildAndGenerate builds the project once into a temporary binary and asks it for its TypeScript.
func buildAndGenerate(ctx context.Context, dir, pkg, outDir string, stdout, stderr io.Writer) error {
	_, err := buildAndRun(ctx, dir, pkg, genOptions{outDir: outDir}, stdout, stderr)
	return err
}

// buildAndRun builds the project once into a temporary binary and runs it in
// generate mode.
func buildAndRun(ctx context.Context, dir, pkg string, o genOptions, stdout, stderr io.Writer) (genResult, error) {
	tmp, err := os.MkdirTemp("", "aemeath-ts-")
	if err != nil {
		return genResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	r := &runner{dir: dir, pkg: pkg, bin: filepath.Join(tmp, binaryName("app")), stdout: stdout, stderr: stderr}
	if err := r.build(ctx); err != nil {
		return genResult{}, fmt.Errorf("build failed (see the errors above): %w", err)
	}
	res, err := generate(ctx, r.bin, dir, o)
	if res.note != "" {
		outln(stderr, "⚠️  "+res.note)
	}
	return res, err
}
