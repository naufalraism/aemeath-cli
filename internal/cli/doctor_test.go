package cli

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorFrameworkVersion(t *testing.T) {
	for _, tc := range []struct {
		info projectInfo
		want status
		text string
	}{
		{projectInfo{Framework: frameworkVersion}, statusOK, "tested with"},
		{projectInfo{Framework: minFrameworkVersion}, statusWarn, "this CLI is tested with"},
		{projectInfo{Framework: "v0.1.0"}, statusFail, "generate refuses"},
		{projectInfo{Framework: "v99.0.0"}, statusWarn, "newer than this CLI knows"},
		{projectInfo{}, statusFail, "does not require"},
		{projectInfo{Framework: "v0.1.0", Replaced: true}, statusOK, "local checkout"},
	} {
		f := checkFrameworkVersion(tc.info)[0]
		if f.status != tc.want || !strings.Contains(f.what, tc.text) {
			t.Errorf("%+v: %v %q", tc.info, f.status, f.what)
		}
	}
}

func TestDoctorDotEnv(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".env.example", "PORT=3000\nJWT_SECRET=change-me\nDATABASE_URL=x\n")
	write(t, dir, ".env", "PORT=3000\nJWT_SECRET=short\n")
	got := checkDotEnv(dir, readEnvFile(filepath.Join(dir, ".env")))
	if len(got) != 2 || !strings.Contains(got[0].what, ".env lacks DATABASE_URL") || !strings.Contains(got[1].what, "JWT_SECRET in .env is shorter than 32") {
		t.Errorf("%+v", got)
	}
	write(t, dir, ".env", "this line is wrong\n")
	if got := checkDotEnv(dir, readEnvFile(filepath.Join(dir, ".env"))); got[0].status != statusFail {
		t.Errorf("unreadable .env: %+v", got)
	}
	_ = os.Remove(filepath.Join(dir, ".env"))
	if got := checkDotEnv(dir, nil); !strings.Contains(got[0].what, ".env does not") {
		t.Errorf("no .env: %+v", got)
	}
}

func TestDoctorGitignore(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".env", "PORT=1\n")
	if f := checkGitignore(context.Background(), dir); f.status != statusFail {
		t.Errorf("no .gitignore: %+v", f)
	}
	write(t, dir, ".gitignore", "/bin/\n.env\n")
	if f := checkGitignore(context.Background(), dir); f.status != statusOK {
		t.Errorf("listed: %+v", f)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		t.Skip(err)
	}
	if f := checkGitignore(context.Background(), dir); f.status != statusOK || !strings.Contains(f.what, "ignored by git") {
		t.Errorf("git repo, ignored: %+v", f)
	}
	write(t, dir, ".gitignore", "/bin/\n")
	if f := checkGitignore(context.Background(), dir); f.status != statusFail {
		t.Errorf("git repo, not ignored: %+v", f)
	}
}

func TestDoctorPortMarkersDockerfile(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	if f := checkPort(t.TempDir(), map[string]string{"PORT": port}); f.status != statusWarn {
		t.Errorf("port in use: %+v", f)
	}

	dir := t.TempDir()
	write(t, dir, "main.go", "package main\n\nfunc main() {\n\t// aemeath:plugins\n}\n")
	if f := checkMarkers(dir); f.status != statusWarn || !strings.Contains(f.what, "// aemeath:handlers") || strings.Contains(f.what, "plugins") {
		t.Errorf("one marker missing: %+v", f)
	}

	write(t, dir, "go.mod", "module x\n\ngo 1.27.4\n")
	for image, want := range map[string]status{"1.26": statusFail, "1.27": statusOK, "1.27.1": statusFail, "1.27.4": statusOK, "1.28": statusOK} {
		write(t, dir, "Dockerfile", "FROM golang:"+image+"-alpine AS builder\n")
		if f := checkDockerfile(dir); f.status != want {
			t.Errorf("golang:%s with go 1.27.4: %+v", image, f)
		}
	}
}

func TestDoctorDatabase(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	pg := projectInfo{Database: "postgres"}
	if f := checkDatabase(pg, map[string]string{"DATABASE_URL": "postgres://app:secret@" + addr + "/app"}); f.status != statusOK || strings.Contains(f.what, "secret") {
		t.Errorf("answering: %+v", f)
	}
	_ = l.Close()
	if f := checkDatabase(pg, map[string]string{"DATABASE_URL": "postgres://app:secret@" + addr + "/app"}); f.status != statusWarn {
		t.Errorf("closed: %+v", f)
	}
	if got := databaseHost("mysql", "app:pw@tcp(db.local:3306)/app"); got != "db.local:3306" {
		t.Errorf("mysql host %q", got)
	}
	if got := databaseHost("postgres", "postgres://u@db.local/app"); got != "db.local:5432" {
		t.Errorf("default postgres port %q", got)
	}
	if f := checkDatabase(projectInfo{Database: "sqlite"}, nil); f.what != "" {
		t.Errorf("sqlite: %+v", f)
	}
}

// web/src/api is compared with what the app writes now.
func TestDoctorFindsStaleTypeScript(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	aemeathProject(t, dir, usersDoc(false, "name"))
	for _, f := range tsFiles {
		write(t, dir, "web/src/api/"+f, "// "+f+"\n") // what the fake program writes
	}
	if f := checkGeneratedTS(context.Background(), dir); f.status != statusOK {
		t.Errorf("up to date: %+v", f)
	}
	write(t, dir, "web/src/api/client.ts", "// an older client\n")
	f := checkGeneratedTS(context.Background(), dir)
	if f.status != statusWarn || !strings.Contains(f.what, "out of date") || !strings.Contains(f.what, "client.ts") {
		t.Errorf("stale: %+v", f)
	}
}

// A failed check makes the command fail; --online uses the module tools.
func TestDoctorCommand(t *testing.T) {
	fakeTools(t, "v99.0.0", "v99.0.0", "")
	dir := t.TempDir()
	write(t, dir, "go.mod", "module app\n\ngo 1.27\n\nrequire github.com/naufalraism/aemeath "+frameworkVersion+"\n")
	write(t, dir, ".env", "PORT=0\n") // not ignored by git: a failure
	var out bytes.Buffer
	failed, err := runDoctor(context.Background(), dir, true, &out)
	if err != nil {
		t.Fatal(err)
	}
	// "not in .gitignore", or "not ignored by git" where the temporary folder
	// lies in a repository, as with a home folder that is one.
	if failed != 1 || !strings.Contains(out.String(), "❌ .env is not i") || !strings.Contains(out.String(), "its secrets would be committed") {
		t.Errorf("failed = %d:\n%s", failed, out.String())
	}
	for _, want := range []string{"framework " + frameworkVersion + "; v99.0.0 is out", "; v99.0.0 is out\n   👉 go install"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("--online lacks %q:\n%s", want, out.String())
		}
	}
	t.Chdir(dir)
	root := newRootCmd()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"doctor"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "1 check(s) failed") {
		t.Errorf("doctor command: %v", err)
	}
}

// doctor looked at port 8080 while a new project uses 3000, and preferred
// .env where "aemeath dev" prefers the terminal: it checked another port, and
// another database, than the server would use.
func TestDoctorChecksWhatTheServerUses(t *testing.T) {
	for _, tc := range []struct{ name, shell, dotenv, main, want string }{
		{"a new project", "", "", "\tport := os.Getenv(\"PORT\")\n\tif port == \"\" {\n\t\tport = \"3000\"\n\t}\n", "port 3000 "},
		{"another default", "", "", "\tport := \"4100\"\n", "port 4100 "},
		{"no main.go to read", "", "", "", "port 3000 "},
		{".env", "", "4200", "\tport = \"3000\"\n", "port 4200 "},
		{"the terminal wins", "4300", "4200", "\tport = \"3000\"\n", "port 4300 "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.main != "" {
				write(t, dir, "main.go", "package main\n\nfunc main() {\n"+tc.main+"}\n")
			}
			t.Setenv("PORT", tc.shell)
			if tc.shell == "" {
				_ = os.Unsetenv("PORT") // t.Setenv puts it back
			}
			env := map[string]string{}
			if tc.dotenv != "" {
				env["PORT"] = tc.dotenv
			}
			if f := checkPort(dir, env); !strings.HasPrefix(f.what, tc.want) {
				t.Errorf("%q, want %q", f.what, tc.want)
			}
		})
	}
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1:1/shell")
	if f := checkDatabase(projectInfo{Database: "postgres"}, map[string]string{"DATABASE_URL": "postgres://u:p@127.0.0.1:2/dotenv"}); !strings.Contains(f.what, "127.0.0.1:1 ") {
		t.Errorf("database: %q, want the address from the terminal", f.what)
	}
}
