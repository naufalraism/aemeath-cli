package cli

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
)

var envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parseDotEnv reads the KEY=VALUE lines of a .env file. Blank lines and lines
// starting with # are skipped, "export " before a key is allowed, a value in
// single or double quotes is taken as it is, and in an unquoted value " #"
// starts a comment. A comment may follow a quoted value too. Nothing is
// expanded. A line it cannot read is an error
// that names the line, so a typo never silently drops a setting.
func parseDotEnv(src string) ([]string, error) {
	var out []string
	for i, line := range strings.Split(plainText(src), "\n") {
		line = strings.TrimSpace(line) // also drops the \r of CRLF files
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && strings.TrimLeft(rest, " \t") != rest {
			line = rest
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || !envKeyRe.MatchString(key) {
			return nil, fmt.Errorf(".env line %d: expected KEY=value", i+1)
		}
		if v := strings.TrimLeft(value, " \t"); v != value && strings.HasPrefix(v, "#") {
			value = "" // KEY= # a comment; KEY=#fff is a value
		}
		value = strings.TrimSpace(value)
		if q := value[:min(1, len(value))]; q == `"` || q == `'` {
			end := closingQuote(value, q)
			if end < 0 {
				return nil, fmt.Errorf(".env line %d: the value of %s has no closing %s at its end", i+1, key, q)
			}
			value = value[1:end]
		} else {
			for j := 1; j < len(value); j++ {
				if value[j] == '#' && (value[j-1] == ' ' || value[j-1] == '\t') {
					value = strings.TrimSpace(value[:j])
					break
				}
			}
		}
		out = append(out, key+"="+value)
	}
	return out, nil
}

// closingQuote returns where the quote that value starts with is closed: at
// the first one that has nothing but a comment after it. A value may hold the
// quote itself (JSON), and so may the comment. It is -1 when there is none.
func closingQuote(value, q string) int {
	for i := 1; i < len(value); i++ {
		if value[i] != q[0] {
			continue
		}
		if rest := strings.TrimSpace(value[i+1:]); rest == "" || rest[0] == '#' {
			return i
		}
	}
	return -1
}

// plainText returns the text of a file as Windows programs write it: with a
// byte order mark (Notepad), or in UTF-16 (PowerShell 5's echo ... > .env).
func plainText(src string) string {
	if s, ok := strings.CutPrefix(src, "\xef\xbb\xbf"); ok {
		return s
	}
	var order binary.ByteOrder
	switch {
	case strings.HasPrefix(src, "\xff\xfe"):
		order = binary.LittleEndian
	case strings.HasPrefix(src, "\xfe\xff"):
		order = binary.BigEndian
	default:
		return src
	}
	b := []byte(src[2:])
	units := make([]uint16, 0, len(b)/2)
	for ; len(b) >= 2; b = b[2:] {
		units = append(units, order.Uint16(b))
	}
	return string(utf16.Decode(units))
}

// serverEnv is the environment for the project's program: this process's
// environment plus the variables of dir/.env that it does not already set
// (the shell wins, so "PORT=4000 aemeath dev" still works). It also returns
// how many variables came from .env. A missing .env is not an error.
func serverEnv(dir string) ([]string, int, error) {
	env := os.Environ()
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if errors.Is(err, os.ErrNotExist) {
		return env, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	vars, err := parseDotEnv(string(b))
	if err != nil {
		return nil, 0, err
	}
	n := 0
	for _, kv := range vars {
		key, _, _ := strings.Cut(kv, "=")
		if _, set := os.LookupEnv(key); !set {
			env = append(env, kv)
			n++
		}
	}
	return env, n, nil
}
