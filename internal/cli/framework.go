package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// frameworkVersion is the newest framework release this CLI's templates are
// tested with. "aemeath new" writes it into go.mod, and the version error
// below suggests it. Raise it with every framework release.
const frameworkVersion = "v0.26.0"

// minFrameworkVersion is the oldest release the generated code compiles
// against: "aemeath generate" refuses a project on an older one. Raise it
// only when the templates start to use an API that older releases lack, so
// existing projects are not made to upgrade for nothing.
const minFrameworkVersion = "v0.19.0"

var (
	requireAemeathRe = regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/naufalraism/aemeath\s+(v\S+)`)
	replaceAemeathRe = regexp.MustCompile(`(?m)^\s*(?:replace\s+)?github\.com/naufalraism/aemeath(?:\s+v\S+)?\s*=>`)
)

// checkFramework returns an error when root/go.mod requires a framework
// release older than minFrameworkVersion. A project that replaces the framework
// with a local checkout, or does not require it yet, is not checked.
func checkFramework(root string) error {
	src, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || replaceAemeathRe.Match(src) {
		return nil
	}
	m := requireAemeathRe.FindSubmatch(src)
	if m == nil {
		return nil
	}
	if v := string(m[1]); versionLess(v, minFrameworkVersion) {
		return fmt.Errorf("this project uses Aemeath %s, and the code this CLI generates needs %s or later; run: go get github.com/naufalraism/aemeath@%s (then go mod tidy), or use an older aemeath CLI", v, minFrameworkVersion, frameworkVersion)
	}
	return nil
}

// versionLess reports whether semantic version a is older than b. A version
// with a pre-release suffix (v1.2.0-rc.1, or a pseudo-version) is older than
// the same version without one.
func versionLess(a, b string) bool {
	pa, ra := splitVersion(a)
	pb, rb := splitVersion(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return ra && !rb
}

func splitVersion(v string) ([3]int, bool) {
	var n [3]int
	core, _, pre := strings.Cut(strings.TrimPrefix(v, "v"), "-") // pre: there is a pre-release part
	core, _, _ = strings.Cut(core, "+")
	for i, part := range strings.SplitN(core, ".", 3) {
		n[i], _ = strconv.Atoi(part)
	}
	return n, pre
}

// openAPIFramework is the first framework release that writes its OpenAPI
// document for the CLI (AEMEATH_OPENAPI_OUT), which "aemeath dev" and
// "aemeath routes" read.
const openAPIFramework = "v0.25.0"

// projectFramework reports the framework version root/go.mod requires
// ("" when it does not require it) and whether it is replaced by a local
// checkout (then its version says nothing).
func projectFramework(root string) (version string, replaced bool) {
	src, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", false
	}
	if replaceAemeathRe.Match(src) {
		replaced = true
	}
	if m := requireAemeathRe.FindSubmatch(src); m != nil {
		version = string(m[1])
	}
	return version, replaced
}
