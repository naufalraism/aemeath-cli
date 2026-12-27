package cli

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func utf16Text(s string, big bool) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune("\ufeff" + s)) {
		hi, lo := byte(u>>8), byte(u&0xff)
		if big {
			b.WriteString(string([]byte{hi, lo}))
		} else {
			b.WriteString(string([]byte{lo, hi}))
		}
	}
	return b.String()
}

func TestDotEnvCommentsAndEncodings(t *testing.T) {
	const two = "PORT=3000\r\nNAME=\"é\"\r\n"
	for in, want := range map[string]string{
		// A quote in the comment was taken for the end of the value.
		`KEY="a" # say "hi"`:         "KEY=a",
		`KEY='a' # don't`:            "KEY=a",
		`KEY='a'# don't`:             "KEY=a",
		`KEY={"a":1}`:                `KEY={"a":1}`,
		`KEY="{"a":1}"`:              `KEY={"a":1}`,
		`KEY="{"a":1}" # "x"`:        `KEY={"a":1}`,
		`URL="postgres://u:p#1@h/d"`: "URL=postgres://u:p#1@h/d",
		`KEY=""`:                     "KEY=",
		"KEY=a\t# note":              "KEY=a",
		"KEY=a#b":                    "KEY=a#b",
		"KEY=#fff":                   "KEY=#fff",
		"KEY= # none":                "KEY=",
		"export\tKEY=a":              "KEY=a",
		"export  KEY=a":              "KEY=a",
		"exported=1":                 "exported=1",
		// Notepad's byte order mark, and PowerShell 5's UTF-16.
		"\ufeff" + two:        "PORT=3000|NAME=é",
		utf16Text(two, false): "PORT=3000|NAME=é",
		utf16Text(two, true):  "PORT=3000|NAME=é",
	} {
		got, err := parseDotEnv(in)
		if err != nil || strings.Join(got, "|") != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{`KEY="a`, `KEY="a" b`, `KEY='`, "\xff\xfe"[:1] + "K=1"} {
		if got, err := parseDotEnv(bad); err == nil {
			t.Errorf("%q: %q, want an error", bad, got)
		}
	}
}
