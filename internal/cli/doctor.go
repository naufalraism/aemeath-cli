package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// status of one check.
type status int

const (
	statusOK status = iota
	statusWarn
	statusFail
	statusSkip // could not be checked; says why
)

var statusIcon = map[status]string{statusOK: "✅", statusWarn: "⚠️ ", statusFail: "❌", statusSkip: "➖"}

// finding is the result of one check: what was found, and what to do.
type finding struct {
	status status
	what   string
	fix    string
}

func newDoctorCmd() *cobra.Command {
	var online bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check the project for common problems and say how to fix them",
		Long: `Checks the project in the current folder: Go and the framework version,
go.mod, .env against .env.example, short secrets, .env kept out of git, the
port, the markers "aemeath generate" needs in main.go, the Go version in the
Dockerfile, whether the database in DATABASE_URL answers, and for a project
with web/: Node, npm, the installed packages and whether web/src/api matches
the Go routes.

It changes nothing and, without --online, uses no internet. --online also asks
the Go module proxy for the newest framework and CLI. The exit status is 1
when a check fails (❌), so it can run in CI.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			failed, err := runDoctor(ctx, ".", online, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			if failed > 0 {
				cmd.SilenceErrors = true
				return fmt.Errorf("%d check(s) failed", failed)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&online, "online", false, "also look up the newest framework and CLI (uses the Go module proxy)")
	return cmd
}

// runDoctor prints the facts and the checks, and returns how many failed.
func runDoctor(ctx context.Context, dir string, online bool, w io.Writer) (int, error) {
	info := collectInfo(ctx, dir)
	if err := info.print(w); err != nil {
		return 0, err
	}
	outln(w)
	if !info.HasProject {
		outln(w, "❌ No go.mod here: run aemeath doctor in the project folder (or create one with aemeath new).")
		return 1, nil
	}
	env := readEnvFile(filepath.Join(dir, ".env"))

	var all []finding
	all = append(all, checkGo(info))
	all = append(all, checkFrameworkVersion(info)...)
	all = append(all, checkTidy(ctx, dir))
	all = append(all, checkDotEnv(dir, env)...)
	all = append(all, checkGitignore(ctx, dir))
	all = append(all, checkPort(dir, env))
	all = append(all, checkMarkers(dir))
	all = append(all, checkDockerfile(dir))
	all = append(all, checkDatabase(info, env))
	if info.NodeExpected {
		all = append(all, checkFrontend(ctx, dir, info)...)
	}
	if online {
		all = append(all, checkOnline(ctx, dir)...)
	}

	count := map[status]int{}
	for _, f := range all {
		if f.what == "" {
			continue
		}
		count[f.status]++
		outf(w, "%s %s\n", statusIcon[f.status], f.what)
		if f.fix != "" {
			outf(w, "   👉 %s\n", f.fix)
		}
	}
	outf(w, "\n%d ok, %d to look at, %d failed", count[statusOK], count[statusWarn], count[statusFail])
	if count[statusSkip] > 0 {
		outf(w, ", %d not checked", count[statusSkip])
	}
	outln(w, ".")
	return count[statusFail], nil
}

// readEnvFile returns the variables of a .env file (nil when there is none
// or it cannot be read).
func readEnvFile(path string) map[string]string {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	pairs, err := parseDotEnv(string(src))
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, p := range pairs {
		k, v, _ := strings.Cut(p, "=")
		m[k] = v
	}
	return m
}

func checkGo(info projectInfo) finding {
	if info.Go == "" {
		return finding{statusFail, "Go is not in PATH", "install Go from https://go.dev/dl and open a new terminal"}
	}
	return finding{statusOK, "Go " + info.Go, ""}
}

func checkFrameworkVersion(info projectInfo) []finding {
	switch v := info.Framework; {
	case info.Replaced:
		return []finding{{statusOK, "framework: a local checkout (replace in go.mod)", ""}}
	case v == "":
		return []finding{{statusFail, "go.mod does not require the Aemeath framework", "go get " + frameworkModule + "@" + frameworkVersion}}
	case versionLess(v, minFrameworkVersion):
		return []finding{{statusFail, fmt.Sprintf("framework %s is older than %s: aemeath generate refuses this project", v, minFrameworkVersion), "aemeath upgrade, then aemeath upgrade --apply"}}
	case versionLess(v, frameworkVersion):
		return []finding{{statusWarn, fmt.Sprintf("framework %s; this CLI is tested with %s", v, frameworkVersion), "aemeath upgrade shows what changed; --apply upgrades"}}
	case versionLess(frameworkVersion, v):
		return []finding{{statusWarn, fmt.Sprintf("framework %s is newer than this CLI knows (%s)", v, frameworkVersion), "go install " + cliModule + "/cmd/aemeath@latest"}}
	}
	return []finding{{statusOK, "framework " + info.Framework + ", the version this CLI is tested with", ""}}
}

// checkTidy runs "go mod tidy -diff" without the network: what it needs
// must already be in the module cache.
func checkTidy(ctx context.Context, dir string) finding {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "mod", "tidy", "-diff")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=-mod=mod")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	switch {
	case err == nil:
		return finding{statusOK, "go.mod and go.sum are tidy", ""}
	case strings.Contains(out.String(), "module lookup disabled") || strings.Contains(out.String(), "GOPROXY=off"):
		return finding{statusSkip, "go.mod tidiness not checked: some modules are not downloaded yet", "go mod download (needs internet), then run aemeath doctor again"}
	case ctx.Err() != nil:
		return finding{statusSkip, "go.mod tidiness not checked: go mod tidy took too long", ""}
	case strings.HasPrefix(out.String(), "diff ") || strings.Contains(out.String(), "\n+") || strings.Contains(out.String(), "\n-"):
		return finding{statusWarn, "go.mod or go.sum is not tidy", "go mod tidy"}
	}
	return finding{statusWarn, "go mod tidy -diff failed: " + firstLine(strings.TrimSpace(out.String())), "go mod tidy, and read its errors"}
}

var secretKeyRe = regexp.MustCompile(`(?i)(SECRET|_KEY$|^KEY$|PASSWORD|TOKEN)`)

func checkDotEnv(dir string, env map[string]string) []finding {
	example := readEnvFile(filepath.Join(dir, ".env.example"))
	_, statErr := os.Stat(filepath.Join(dir, ".env"))
	var out []finding
	switch {
	case example == nil && env == nil:
		return nil
	case env == nil && statErr == nil:
		out = append(out, finding{statusFail, ".env cannot be read (a line is not KEY=value)", "aemeath dev names the line; fix it"})
	case env == nil:
		out = append(out, finding{statusWarn, ".env.example exists but .env does not", "copy .env.example to .env and fill in your values"})
	default:
		var missing []string
		for _, k := range sortedEnvKeys(example) {
			if _, ok := env[k]; !ok {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			out = append(out, finding{statusWarn, ".env lacks " + strings.Join(missing, ", ") + " from .env.example", "add them to .env (the app may use their defaults)"})
		} else {
			out = append(out, finding{statusOK, ".env has every variable of .env.example", ""})
		}
	}
	var short []string
	for _, k := range sortedEnvKeys(env) {
		if secretKeyRe.MatchString(k) && k != "DATABASE_URL" && len(env[k]) > 0 && len(env[k]) < 32 {
			short = append(short, k)
		}
	}
	if len(short) > 0 {
		out = append(out, finding{statusWarn, strings.Join(short, ", ") + " in .env is shorter than 32 characters", "use a long random value, for example: openssl rand -base64 32"})
	}
	return out
}

func sortedEnvKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// checkGitignore makes sure .env (passwords, secrets) is not committed.
func checkGitignore(ctx context.Context, dir string) finding {
	_, errEnv := os.Stat(filepath.Join(dir, ".env"))
	_, errEx := os.Stat(filepath.Join(dir, ".env.example"))
	if errEnv != nil && errEx != nil {
		return finding{}
	}
	// Asked of git itself: the repository may start in a folder above. Without
	// git, or outside a repository, .gitignore decides.
	tracked, why := gitTracks(ctx, dir, ".env")
	if why != "" {
		return finding{statusSkip, ".env was not checked: git cannot read the repository (" + why + ")", "git status shows why, and what to do; then run aemeath doctor again"}
	}
	if tracked {
		// git ignores only files it does not have yet.
		return finding{statusFail, ".env is in git already: whoever can read the repository has its secrets", "git rm --cached .env, add a line .env to .gitignore if it has none, commit, and replace every password and key in it: the old ones stay in the history"}
	}
	cmd := exec.CommandContext(ctx, "git", "check-ignore", "-q", ".env")
	cmd.Dir = dir
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return finding{statusOK, ".env is ignored by git", ""}
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return finding{statusFail, ".env is not ignored by git: its secrets would be committed", "add a line .env to .gitignore"}
	}
	src, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	for _, line := range strings.Split(string(src), "\n") {
		switch strings.TrimSpace(line) {
		case ".env", "/.env", "*.env", ".env*":
			return finding{statusOK, ".env is listed in .gitignore", ""}
		}
	}
	return finding{statusFail, ".env is not in .gitignore: its secrets would be committed", "add a line .env to .gitignore"}
}

// gitTracks reports whether git has the file name in dir. why is the reason
// when there is a repository that git does not read, such as one of another
// user: what is in it is not known then.
func gitTracks(ctx context.Context, dir, name string) (tracked bool, why string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-files", "--", name)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C") // its messages in English
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		msg := strings.TrimPrefix(firstLine(strings.TrimSpace(string(exit.Stderr))), "fatal: ")
		if strings.HasPrefix(msg, "not a git repository") {
			return false, ""
		}
		return false, cmp.Or(msg, exit.Error())
	}
	return len(bytes.TrimSpace(out)) > 0, "" // without git: false
}

// envValue is the value the server gets when "aemeath dev" starts it: a
// variable set in the terminal wins over the one in .env (see serverEnv).
func envValue(env map[string]string, key string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return env[key]
}

// defaultPortRe finds the port main.go uses when PORT is not set.
var defaultPortRe = regexp.MustCompile(`\bport\s*:?=\s*"(\d+)"`)

// checkPort says whether the port the server will use is free.
func checkPort(dir string, env map[string]string) finding {
	port := envValue(env, "PORT")
	if port == "" {
		port = "3000" // what "aemeath new" writes
		src, _ := os.ReadFile(filepath.Join(dir, "main.go"))
		if m := defaultPortRe.FindSubmatch(src); m != nil {
			port = string(m[1])
		}
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return finding{statusWarn, "PORT is " + strconv.Quote(port) + ", which is not a port number", "set PORT to a number from 1 to 65535, such as 3000"}
	}
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return finding{statusWarn, "port " + port + " is in use: the server cannot start on it", "stop the program using it (another aemeath dev?), or set PORT in .env"}
	}
	_ = l.Close()
	return finding{statusOK, "port " + port + " is free", ""}
}

func checkMarkers(dir string) finding {
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		return finding{statusSkip, "main.go not found: the generator markers were not checked", ""}
	}
	var missing []string
	for _, m := range []string{markerPlugins, markerHandlers} {
		if !bytes.Contains(src, []byte("// "+m)) {
			missing = append(missing, "// "+m)
		}
	}
	if len(missing) > 0 {
		return finding{statusWarn, "main.go lacks " + strings.Join(missing, " and ") + ": aemeath generate cannot register new code there", "put the line(s) back in func main, where new plugins and handlers should go"}
	}
	return finding{statusOK, "main.go has the markers aemeath generate uses", ""}
}

var (
	goDirectiveRe = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+(?:\.\d+)?)`)
	dockerGoRe    = regexp.MustCompile(`(?mi)^FROM\s+golang:(\d+\.\d+(?:\.\d+)?)`)
)

// checkDockerfile compares the Go image in the Dockerfile with go.mod: an
// older image cannot build the project.
func checkDockerfile(dir string) finding {
	df, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil {
		return finding{}
	}
	mod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	d := dockerGoRe.FindSubmatch(df)
	g := goDirectiveRe.FindSubmatch(mod)
	if d == nil || g == nil {
		return finding{}
	}
	if versionLess("v"+string(d[1]), "v"+string(g[1])) && !strings.HasPrefix(string(g[1]), string(d[1])+".") {
		return finding{statusFail, fmt.Sprintf("the Dockerfile builds with Go %s, but go.mod needs %s", d[1], g[1]), "raise the FROM golang: line, or run aemeath generate docker again"}
	}
	return finding{statusOK, fmt.Sprintf("the Dockerfile's Go %s can build go.mod's %s", d[1], g[1]), ""}
}

// checkDatabase tries to reach the database server in DATABASE_URL (a TCP
// connection only, 3 seconds).
func checkDatabase(info projectInfo, env map[string]string) finding {
	if info.Database != "postgres" && info.Database != "mysql" {
		return finding{}
	}
	dsn := envValue(env, "DATABASE_URL")
	if dsn == "" {
		return finding{statusWarn, "DATABASE_URL is not set: the app cannot reach " + info.Database, "set it in .env (see .env.example), or start the database with docker compose up -d db (aemeath generate docker writes the docker-compose.yml)"}
	}
	host := databaseHost(info.Database, dsn)
	if host == "" {
		return finding{statusSkip, "DATABASE_URL was not checked: its host could not be read", ""}
	}
	c, err := net.DialTimeout("tcp", host, 3*time.Second)
	if err != nil {
		return finding{statusWarn, "the database at " + host + " does not answer", "start it (docker compose up -d db; aemeath generate docker writes the docker-compose.yml), or fix DATABASE_URL in .env"}
	}
	_ = c.Close()
	return finding{statusOK, "the database at " + host + " answers", ""}
}

// databaseHost returns host:port from a PostgreSQL URL or a MySQL DSN.
func databaseHost(db, dsn string) string {
	if db == "mysql" {
		return mysqlHost(dsn)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	if u.Port() == "" {
		return net.JoinHostPort(u.Hostname(), "5432")
	}
	return u.Host
}

// mysqlHost reads user:password@protocol(address)/database, as the driver
// does: from the last slash and the last @ before it, since a password may have
// both. The protocol, the address and the port may be left out.
func mysqlHost(dsn string) string {
	head := dsn[:max(strings.LastIndexByte(dsn, '/'), 0)]
	protocol, addr, _ := strings.Cut(head[strings.LastIndexByte(head, '@')+1:], "(")
	addr = strings.TrimSuffix(addr, ")")
	if protocol != "" && protocol != "tcp" {
		return "" // a socket on this machine
	}
	if addr == "" {
		return "127.0.0.1:3306"
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return net.JoinHostPort(strings.Trim(addr, "[]"), "3306")
	}
	return addr
}

func checkFrontend(ctx context.Context, dir string, info projectInfo) []finding {
	var out []finding
	if info.Node == "" || info.NPM == "" {
		out = append(out, finding{statusFail, "Node or npm is not in PATH: the frontend in web/ cannot run", "install Node.js LTS from https://nodejs.org"})
	}
	web := filepath.Join(dir, "web")
	if !fileExists(filepath.Join(web, "node_modules")) {
		return append(out, finding{statusWarn, "web/node_modules is missing: the frontend's packages are not installed", "npm install, in web/"})
	}
	var missing []string
	for _, pkg := range []string{"zod", "@tanstack/react-query"} {
		file := map[string]string{"zod": "schemas.ts", "@tanstack/react-query": "hooks.ts"}[pkg]
		if fileExists(filepath.Join(web, "src", "api", file)) && !fileExists(filepath.Join(web, "node_modules", filepath.FromSlash(pkg))) {
			missing = append(missing, pkg+" (for "+file+")")
		}
	}
	if len(missing) > 0 {
		out = append(out, finding{statusWarn, "not installed in web/: " + strings.Join(missing, ", "), "npm install, in web/"})
	} else {
		out = append(out, finding{statusOK, "the frontend's packages are installed", ""})
	}
	return append(out, checkGeneratedTS(ctx, dir))
}

// checkGeneratedTS builds the app and compares what it writes with
// web/src/api: files left behind after a change to the Go routes.
func checkGeneratedTS(ctx context.Context, dir string) finding {
	api := filepath.Join(dir, "web", "src", "api")
	if !fileExists(filepath.Join(api, "client.ts")) {
		return finding{statusWarn, "web/src/api/client.ts is missing", "aemeath ts --out web/src/api (or aemeath dev --ts-out web/src/api)"}
	}
	tmp, err := os.MkdirTemp("", "aemeath-doctor-")
	if err != nil {
		return finding{statusSkip, "web/src/api was not compared: " + err.Error(), ""}
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	noZod := !fileExists(filepath.Join(api, "schemas.ts"))
	o := genOptions{outDir: tmp, noZod: noZod}
	if _, err := buildAndRun(ctx, dir, ".", o, io.Discard, io.Discard); err != nil {
		return finding{statusSkip, "web/src/api was not compared: the app does not build or run (" + firstLine(err.Error()) + ")", "go build ./... shows why"}
	}
	var stale []string
	for _, f := range o.copied() {
		want, _ := os.ReadFile(filepath.Join(tmp, f))
		got, _ := os.ReadFile(filepath.Join(api, f))
		if !bytes.Equal(want, got) {
			stale = append(stale, f)
		}
	}
	if len(stale) > 0 {
		fix := "aemeath ts --out web/src/api"
		if noZod {
			fix += " --no-zod"
		}
		return finding{statusWarn, "web/src/api is out of date with the Go routes: " + strings.Join(stale, ", "), fix + " (aemeath dev --ts-out web/src/api keeps it up to date)"}
	}
	return finding{statusOK, "web/src/api matches the Go routes", ""}
}

func checkOnline(ctx context.Context, dir string) []finding {
	v, err := lookUpVersions(ctx, dir)
	if err != nil {
		return []finding{{statusSkip, "newest versions not checked: " + firstLine(err.Error()), "check the internet connection, or GOPROXY"}}
	}
	var out []finding
	switch {
	case v.project != "" && versionLess(v.project, v.latestFramework):
		out = append(out, finding{statusWarn, fmt.Sprintf("framework %s; %s is out", v.project, v.latestFramework), "aemeath upgrade shows what changed"})
	case v.project != "":
		out = append(out, finding{statusOK, "framework " + v.project + " is the newest", ""})
	}
	if versionLess(v.cli, v.latestCLI) {
		out = append(out, finding{statusWarn, fmt.Sprintf("CLI %s; %s is out", v.cli, v.latestCLI), "go install " + cliModule + "/cmd/aemeath@latest"})
	} else {
		out = append(out, finding{statusOK, "CLI " + v.cli + " is the newest", ""})
	}
	return out
}
