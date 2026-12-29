package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// On a full disk a new file was left behind empty, and the same command was
// then refused because it "already exists"; --force had emptied the old file
// before it wrote the new one.
func TestAFullDiskLeavesTheProjectAsItWas(t *testing.T) {
	full := errors.New("no space left on device")
	defer func(w func(*os.File, []byte) (int, error)) { writeTo = w }(writeTo)
	for room := range 3 { // the disk is full at the nth file
		dir := t.TempDir()
		write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
		write(t, dir, "main.go", "package main\n\nfunc main() {\n\tapp := aemeath.New()\n\t// "+markerPlugins+"\n\t// "+markerHandlers+"\n}\n")
		write(t, dir, "handlers/old.go", "package handlers // mine\n")
		main := read(t, dir, "main.go")
		n := 0
		writeTo = func(f *os.File, b []byte) (int, error) {
			if n++; n > room {
				half, _ := f.Write(b[:len(b)/2])
				return half, full
			}
			return f.Write(b)
		}
		var out strings.Builder
		if err := generateResource(&out, resourceOpts{Root: dir, Name: "Note", DB: true}); !errors.Is(err, full) {
			t.Fatalf("room for %d: %v", room, err)
		}
		if read(t, dir, "main.go") != main {
			t.Errorf("room for %d: main.go changed", room)
		}
		if err := writeFile(filepath.Join(dir, "handlers", "old.go"), []byte("package handlers // new and longer\n"), true); !errors.Is(err, full) || read(t, dir, "handlers/old.go") != "package handlers // mine\n" {
			t.Errorf("room for %d: %v, --force left %q", room, err, read(t, dir, "handlers/old.go"))
		}
		writeTo = (*os.File).Write
		if got := files(t, dir); got != "/go.mod /handlers/old.go /main.go" {
			t.Errorf("room for %d: %s", room, got)
		}
		err := generateResource(&out, resourceOpts{Root: dir, Name: "Note", DB: true})
		if err != nil {
			t.Errorf("room for %d, a second try: %v", room, err)
		}
	}
}

func TestAFullDiskLeavesNoHalfProject(t *testing.T) {
	full := errors.New("no space left on device")
	defer func(w func(*os.File, []byte) (int, error)) { writeTo = w }(writeTo)
	for _, command := range [][]string{{"new", "shop", "--template", "fullstack", "--no-tidy"}, {"generate", "docker"}, {"generate", "job", "Mail"}} {
		for room := range 3 {
			dir := t.TempDir()
			write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
			n := 0
			writeTo = func(f *os.File, b []byte) (int, error) {
				if n++; n > room {
					return 0, full
				}
				return f.Write(b)
			}
			_, err := runCLI(t, dir, command...)
			writeTo = (*os.File).Write
			if command[1] == "job" && room > 0 {
				continue // one file: there was room for it
			}
			if err == nil || !strings.Contains(err.Error(), "no space left") || files(t, dir) != "/go.mod" {
				t.Errorf("%v, room for %d: %v, left %s", command, room, err, files(t, dir))
			}
			if _, err := runCLI(t, dir, command...); err != nil {
				t.Errorf("%v, room for %d, a second try: %v", command, room, err)
			}
		}
	}
}
