# Changelog

## Unreleased

## [0.21.0] - 2026-12-30

`aemeath new` writes framework **v0.38.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.38.0** (was v0.37.0). An upload or a handler that took longer than 15 seconds was carried out, and the client got no answer. **Upgrade existing projects: `aemeath upgrade --apply`.**
- **`aemeath new` leaves nothing behind wherever the disk gets full.** When it happened while the first resource was written, half a project stayed, and the same command was then refused because the folder "already exists".
- **`aemeath new` keeps a link that has the name of the project**, when the folder it points to is not there. It was deleted.
- **`aemeath upgrade` says when the CHANGELOG cannot be read.** It said "No breaking changes or security notes".
- **`aemeath generate` finds the app in `app, port := aemeath.New(), 3000`** and registers what it writes there. It printed the lines to add instead.

## [0.20.0] - 2026-12-28

`aemeath new` writes framework **v0.37.0**; `aemeath generate` still needs **v0.19.0** or later. **Upgrade if you use `aemeath dev`.**

- **New projects start on framework v0.37.0** (was v0.36.0). It closes a hole that could give a role back that was just taken away. **Upgrade existing projects that use sessions.**
- **`aemeath dev` no longer takes all the memory of the computer** when a type that contains itself, such as a comment with replies, gets another name. The summary of API changes compared the two for ever. With many types that refer to each other it took minutes; now it does not.
- **The summary of API changes lists removed parameters in a fixed order**, not another one each time.
- **`aemeath dev` says when the server ended by itself**, for example because its port is in use. "Server running" stayed the last word.
- **`aemeath upgrade` and `aemeath doctor` keep to their time limits** when go or npm started another program that hangs, such as git asking for a password.
- **`aemeath dev` cleans up when you close its terminal** (Linux, macOS). It left the built program in the temporary folder each time, and could leave the server running.
- **`aemeath dev` and `aemeath ts` no longer wait for ever** when `main` starts another program before `app.Listen`, such as a CSS watcher. The server did not start, and nothing said why.
- **`aemeath generate api --db`: an id that no database can hold gets `400`.** With PostgreSQL, `GET /tasks/18446744073709551615` answered `500`. For handlers you have already: change `ID uint` to `ID int64` in the two inputs with `path:"id"`.
- **`aemeath generate` leaves `main.go` alone when what it adds would not compile**: a package imported under another name, a name used for something else, or `// aemeath:handlers` above the line that creates the app. It prints the lines to add instead.
- **`aemeath generate api --db --no-wire` prints the lines for the database you asked for**, not always those of SQLite.
- **`aemeath generate api --db --database mysql` is refused when `main.go` opens another database.** It said "already registers the database plugin", and the app went on using, for example, SQLite.
- **Every `aemeath generate` command needs a project.** `job`, `model`, `middleware` and `docker` wrote their files into any folder; now they say that there is no `go.mod`, as `api` and `test` did.
- **`aemeath generate docker` writes its three files or none.** With a `docker-compose.yml` of your own it stopped after the `Dockerfile`.
- **`aemeath generate api Doc` asks for a `--prefix`** when `main.go` has the API docs at `/docs`: with both on one path the server could not start.
- **`aemeath generate api` in a `fullstack` project says when the React app cannot reach the routes.** The project's README told to generate them without `--prefix /api`; in development every call then failed with "Invalid JSON response". The README has the prefix now, and a resource `Asset` without one is refused: its routes took the place of the built app's scripts, and the page stayed empty.
- **`aemeath generate` refuses names that Windows keeps for devices** (`Aux`, `Con`, `Com1`): the files could not be checked out there.
- **`aemeath doctor` says that `PORT=abc` is not a port number**, not that the port is in use.
- **`aemeath dev` skips a folder it may not read**, such as the data of a database in Docker (`./pgdata`). It ended with `watching .: permission denied`.
- **`aemeath dev` builds again when more files changed than the system could report**, as when git switches branches. It printed `Watcher error` and went on with the old code.
- **A full disk leaves nothing half done.** `aemeath new` and `aemeath generate` left an empty or half a project behind, and the same command was then refused because files "already exist"; `--force` had emptied the old file before it wrote the new one.

## [0.19.0] - 2026-12-27

`aemeath new` writes framework **v0.36.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.36.0** (was v0.35.0).
- **`aemeath dev` rebuilds when a folder arrives with its files in it**, moved in or unzipped. It waited for the next change.
- **The commands it tells you to run work in Windows PowerShell**: one on a line. `cd my-app && aemeath dev` is a syntax error in the PowerShell that Windows comes with.
- **`aemeath upgrade --to v0.X.0` shows the command with `--to`.** The one it showed installed another version.

## [0.18.0] - 2026-12-27

`aemeath new` writes framework **v0.35.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.35.0** (was v0.34.0). It closes a hole that lets a small request fill the memory of a server whose input types contain themselves. **Upgrade existing projects**: `aemeath upgrade` shows what changes before you apply it.
- **`aemeath doctor` says so when git cannot read the repository**, for example one that belongs to another user. It said that `.env` was safe.
- **`aemeath doctor` finds a MySQL server whose address has no port** (`tcp(localhost)`): 3306, as the driver does.
- **The API summary of `aemeath dev`** says that a request without a new required parameter gets `422`. It said `400`.

## [0.17.0] - 2026-12-27

`aemeath new` writes framework **v0.34.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.34.0** (was v0.33.0). It closes a hole in the sessions that keep their data in memory. **Upgrade existing projects**: `aemeath upgrade` shows what changes before you apply it.
- **`aemeath doctor` finds the repository around the project.** In a folder of a larger repository it did not notice that `.env` was committed, and called a `.env` that the outer `.gitignore` covers a danger.
- CI tries again when a download of the `generate docker` check fails.

## [0.16.0] - 2026-12-27

`aemeath new` writes framework **v0.33.0**; `aemeath generate` still needs **v0.19.0** or later.

- **`aemeath generate api --db`: a deleted item stays deleted.** When somebody changed an item while another person deleted it, it could come back after the server had answered `204`. That is in the code of every project made with `-t db` or `-t fullstack` and with `generate api --db`: **change the `PUT` handlers of existing projects** as the notes of framework v0.33.0 show (`aemeath upgrade` prints them).
- **New projects start on framework v0.33.0** (was v0.32.0).
- **A registration that is commented out in `main.go` does not count.** `aemeath generate` said "already registers" and added nothing.
- **`.env`**: a comment after a quoted value may hold a quote, a tab starts a comment too, and files written by Notepad (with a byte order mark) or PowerShell 5 (UTF-16) are read.
- **`aemeath doctor` says so when `.env` is in git already**, and what to do. It advised a line in `.gitignore`, which changes nothing then.
- **`aemeath new --module` refuses a path Go cannot use**, such as `../x` or `/app`. It said "created", and nothing could be built.
- **A `main.go` that is a link stays one** when `aemeath generate` edits it.

## [0.15.0] - 2026-12-27

`aemeath new` writes framework **v0.32.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.32.0** (was v0.31.0). It closes holes in uploads, sessions and logins. **Upgrade existing projects**: `aemeath upgrade` shows what changes before you apply it.

## [0.14.0] - 2026-12-26

`aemeath new` writes framework **v0.31.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.31.0** (was v0.30.0). It closes a hole in the validation: `?page=0` passed `min=1`, and so did a zero in a form, a header or a path. Run `aemeath upgrade` in an existing project to read what changes before you apply it.

## [0.13.0] - 2026-12-26

`aemeath new` writes framework **v0.30.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.30.0** (was v0.29.0). It fixes the generated TypeScript, Zod schemas and OpenAPI document where they did not say what the server does. Run `aemeath upgrade` in an existing project to read what changes before you apply it.
- **The API summary of `aemeath dev` reads the documents of v0.30.0**: changes inside a field that is a pointer to a struct are found again. Use this version with framework v0.30.0.
- **`aemeath generate docker`: the app waits for the real PostgreSQL.** The health check called the server ready while it was still creating the database, so the first start could fail. In an existing project, change `pg_isready -U app -d app` in `docker-compose.yml` to `pg_isready -h 127.0.0.1 -U app -d app`.
- **`aemeath new simd` and `arena` are refused**: they are packages of Go's standard library, and the project could not be built.
- **The help of `new`, the README of a new PostgreSQL or MySQL project and `aemeath doctor`** say that `aemeath generate docker` writes the `docker-compose.yml` they talk about.
- CI builds and starts what `generate docker` writes, for five kinds of project.

## [0.12.0] - 2026-12-26

`aemeath new` writes framework **v0.29.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.29.0** (was v0.28.0). It fixes a crash that browsers saw as `200 OK` with an empty page, in every project made by this CLI, and several security problems. **Upgrade existing projects**: `aemeath upgrade` shows what changes, `aemeath upgrade --apply` does it.
- **`.gitignore` of a new project covers `.env.production`, `.env.local` and SQLite's side files** (`app.db-wal`, `app.db-journal`), and so does `.dockerignore`. `git add .` used to take them along. In an existing project, add `.env.*`, `!.env.example` and `*.db-*` to `.gitignore`, and check with `git ls-files` that none is committed already.
- **`aemeath new time` is refused**, like every name of a Go standard library package, `vendor` and the names Windows keeps for devices (`con`). It said "Project created", and the project could not be built.
- **`aemeath doctor` checks the port the server would use**: 3000 in a new project instead of 8080, and `PORT` from the terminal before `.env`, as `aemeath dev` does. The same for `DATABASE_URL`.
- **`aemeath upgrade` shows the "Deprecated" notes too**: from 1.0 on, a deprecated API may be removed after a year.
- The README says which framework `generate` accepts (v0.19.0 or later), and has badges.

## [0.11.0] - 2026-12-26

`aemeath new` writes framework **v0.28.0**; `aemeath generate` still needs **v0.19.0** or later.

- **Reloading a page of a fullstack project works.** Once you add pages of your own (`/tasks/7`), opening such an address directly was a `404`, because the server looked for a file with that name. New projects use `app.SPA("/", "web/dist")`. In an existing project, upgrade to framework v0.28.0 and change `app.Static("/", "web/dist")` in `main.go` to that.
- **New projects start on framework v0.28.0** (was v0.27.0): an empty list is `[]` instead of `null`, a `PATCH` can clear a field (`c.Sent`), and there is `password.Hash`, `validate:"date"` and `queryKeys` for React Query. Run `aemeath upgrade` in an existing project to read what changes before you apply it.

## [0.10.0] - 2026-12-26

`aemeath new` writes framework **v0.27.0**; `aemeath generate` still needs **v0.19.0** or later.

- **`aemeath generate api` says when anyone can use the routes, and `--auth` closes them.** The generated routes had no login check and nothing said so, so an app could go online with data that any visitor could read, change and delete. The command now warns, the generated file has a comment, and `--auth` gives every route `aemeath.RequireAuth()` with a test that each one answers `401` without a login. `generate test` has `--auth` too.
- **New projects start on framework v0.27.0** (was v0.26.1): the logs can say who sent a request, and a password change can log the user out on every other device.

## [0.9.1] - 2026-12-25

`aemeath new` writes framework **v0.26.1**; `aemeath generate` still needs **v0.19.0** or later.

- **Fixed: with sessions and CSRF, every login in a fullstack project was refused during development** (`csrf: cross-origin request rejected`). Vite's proxy replaced the browser's `Host`. New projects get `changeOrigin: false` in `web/vite.config.ts`. In an existing project, change each proxy line there from `"/api": api` to `"/api": { target: api, changeOrigin: false }`.
- **New projects start on framework v0.26.1** (was v0.26.0): SQLite transactions that read and then write no longer fail with `database is locked` when two run at once.
- **The CLI is built and released with Go 1.27.5** (was 1.27.4, which has known vulnerabilities in `net/http` and `encoding/json`).

## [0.9.0] - 2026-12-06

`aemeath new` writes framework **v0.26.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.26.0** (was v0.25.1): every entry of a `422` carries the rule's value as `param` (`"param":"50"` for `max=50`; `param?: string` in the generated TypeScript), so a frontend can write its own messages, and `SecurityHeaders()` sends `Cross-Origin-Resource-Policy: same-origin`. `aemeath upgrade --apply` takes a project to v0.26.0, and `aemeath doctor` no longer calls v0.26.0 newer than it knows. `aemeath generate` still accepts v0.19.0 and later.

## [0.8.1] - 2026-12-02

`aemeath new` writes framework **v0.25.1**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.25.1** (was v0.25.0): go-redis 9.24.1, which no longer lets a Redis server or proxy make the client allocate a large amount of memory up front, and MySQL driver 1.11.0, which needs MySQL 8.0+ or MariaDB 10.11+. `aemeath upgrade --apply` takes a project to v0.25.1, and `aemeath doctor` no longer calls v0.25.1 newer than it knows. `aemeath generate` still accepts v0.19.0 and later.
- The SQL attack test of the generated `--db` handlers no longer fails when the first write to a database that just started is slow (MySQL in CI took 2.1s): only the payloads that ask to sleep are timed, against the 3 seconds they ask for, after one warm-up row.

## [0.8.0] - 2026-12-01

`aemeath new` writes framework **v0.25.0**; `aemeath generate` still needs **v0.19.0** or later. The API change summary of `dev` and `aemeath routes` need v0.25.0.

- **New projects start on framework v0.25.0** (was v0.24.0), which writes the OpenAPI document that `dev`'s change summary and `routes` read. `aemeath generate` still accepts v0.19.0 and later; `aemeath upgrade --apply` takes a project to v0.25.0.
- **`aemeath doctor`** checks the project and says how to fix each problem: Go in PATH; the framework version against what this CLI is tested with and accepts; `go mod tidy` (without the network); `.env` against `.env.example`; secrets shorter than 32 characters; `.env` kept out of git; the port being free; the markers `aemeath generate` needs in `main.go`; the Go version in the `Dockerfile` against `go.mod`; whether the database in `DATABASE_URL` answers (PostgreSQL and MySQL, 3 seconds); and for a project with `web/`, Node and npm, the installed packages, and whether `web/src/api` matches the Go routes. It starts with the facts of `aemeath info`, changes nothing, exits with 1 when a check fails, and with `--online` also looks up the newest framework and CLI.
- **`aemeath upgrade`** shows the newest framework and CLI (asked from the Go module proxy, as `go get` does) and the "Breaking changes", "Security" and "Upgrading" notes of the framework releases in between; it changes nothing (`--check` is the same). `--apply` upgrades the project's framework to the version this CLI is tested with (or `--to vX.Y.Z`; never a downgrade), runs `go mod tidy`, builds, rewrites `web/src/api` when the project has it, and runs the tests. It warns about uncommitted changes, and tells you to upgrade the CLI first when a newer framework exists than the CLI knows.
- **`aemeath info`** shows the facts for a bug report: the CLI version and the framework versions it is tested with, Go, the framework version the project requires (or that it is a local checkout), its template and database, the generated TypeScript files and, for a project with `web/`, Node and npm. It checks and fetches nothing.
- **`aemeath version`**, the same as `--version` and `-v`, for those used to `go version`.
- **`aemeath routes`** lists the API: method, path, whether the route requires login (`RequireAuth`) and its summary, with a count. `--json` prints the OpenAPI document. Routes registered with `app.Handle` are not in the document and not listed. Needs framework v0.25.0 or later.
- **`aemeath dev` says what changed in the API.** After each rebuild it compares the app's OpenAPI document with the previous build's and prints what changed, most serious first: a route that no longer requires login, a change that breaks clients (a new required field, a stricter rule, a removed response field or endpoint), what to check, and what is new. Nothing is printed when the API did not change. It needs framework v0.25.0 or later, which writes the document (`AEMEATH_OPENAPI_OUT`); with an older framework `dev` says so once. `--no-summary` turns it off.
- **`--no-zod` for `aemeath ts` and `aemeath dev --ts-out`:** `schemas.ts` is not written, for a frontend without the `zod` package (Vue, Svelte, plain TypeScript); `client.ts` and `hooks.ts` do not need it. `aemeath new --no-zod` is refused with where to use it instead: the fullstack template uses Zod for its form.
- **`internal/apidiff`: what changed in the API between two builds.** It compares two OpenAPI documents written by the framework and lists, most serious first, what breaks clients (a new required field, a stricter rule, a field removed from a response, a changed type, a removed endpoint), what changes security (login removed), what to check, and what is only new. It reads the subset of OpenAPI the framework writes, with no dependency. `oracle/`, a module of its own, checks it against oasdiff on 2,000 mutated documents in CI.
- **The database handlers are attacked with SQL injection in CI.** `TestGeneratedProjectsBuild` adds a test to every project with a `generate api --db` resource: 19 payloads (quotes, comments, `UNION`, stacked queries, `pg_sleep`/`SLEEP`, placeholders) sent as a name are stored and read back exactly, without delay, and the same payloads in the id, `limit` and `offset` are refused with a 400 or 404 while the table stays intact. It runs on SQLite and, in CI, on real PostgreSQL and MySQL.
- **The CLI docs show the real output, checked by a test.** The framework's `docs/cli` pages now show the files of a new project for every template and what each kind of `generate` prints and writes. `TestFrameworkDocsShowTheRealOutput` runs the commands and fails when the docs differ, show something the commands do not produce, or leave an example out; `-update-framework-docs` rewrites them. CI runs it against the framework's `main`.

## [0.7.2] - 2026-11-30

`aemeath new` writes framework **v0.24.0**; `aemeath generate` still needs **v0.19.0** or later.

- **New projects start on framework v0.24.0** (was v0.19.0), with the security fixes of v0.19.1 to v0.23.0: NUL and invalid UTF-8 are a 400 instead of a PostgreSQL 500, request smuggling through `Transfer-Encoding`, more PHP upload extensions, a cap on the clients `RateLimiter` tracks, and more. v0.24.0 removes only deprecated APIs that the generated code never used.
- **`aemeath generate` keeps accepting projects on v0.19.0 and later.** The version written by `new` and the oldest version `generate` accepts were one constant; raising it would have made every project on v0.19.0 to v0.23.0 upgrade before it could generate code, though the generated code compiles there. The templates have not changed since 0.7.1, which was tested against v0.19.0.
- **CI runs on Node.js 24 actions.** `actions/checkout` v7, `goreleaser/goreleaser-action` v7 and `golangci/golangci-lint-action` v9 replace the versions that ran on Node.js 20, which GitHub marks deprecated in every run. `actions/setup-go` v6 already ran on Node.js 24.

## [0.7.1] - 2026-11-29

Needs framework **v0.19.0** or later for `aemeath generate`; `aemeath new` writes it into `go.mod`.

- **New projects require framework v0.19.0** (was v0.17.0). v0.18.0 and v0.19.0 keep the values of SQL statements (e-mail addresses, password hashes) out of the database log, which a project with a database writes when a statement fails; v0.19.0 also refuses an `example` tag that does not fit its field. In an existing project: `go get github.com/naufalraism/aemeath@v0.19.0`, then `go mod tidy`.

- Tests for code no test ran: the `ts` command as a user runs it (flags, the directory it builds, what it prints), the exit code of `Execute`, a failed replace in `atomicWrite` leaving no temporary file, and `aemeath dev` killing a server that ignores the request to stop once the grace period is over. Each test was checked by breaking the code. Coverage 83.4% → 85.0% of statements.

## [0.7.0] - 2026-11-26

Needs framework **v0.17.0** or later: `aemeath new` now writes it into `go.mod`; in an existing project run `go get github.com/naufalraism/aemeath@v0.17.0` before `aemeath generate`, which now checks it.

- **The `RealIP` example in the generated `main.go` calls `aemeath.PrivateNetworks()`**, a function since framework v0.16.0; uncommenting the old `PrivateNetworks...` gave code that did not compile. The project build test now compiles every `app.*` example that `main.go` shows in a comment.

- **`aemeath dev` and `aemeath ts` read `.env`.** A generated project ships `.env.example` saying "copy to .env", and `aemeath dev` restarted on every change to `.env`, but nothing read the file: the server never saw `PORT` or `DATABASE_URL` from it. They are now passed to the server; a variable already set in the shell wins, and a line that is not `KEY=value` stops the restart with its line number. The generated README no longer tells PostgreSQL and MySQL users to run `DATABASE_URL=... aemeath dev`, which does not work in PowerShell, and shows the PowerShell way to set `TEST_DATABASE_URL`.

- **`.dockerignore` leaves out `node_modules` and `web/dist`.** The Dockerfile of a fullstack project runs `npm install` in Linux and then copies `web/` over the result, so the `node_modules` installed on your machine (with Windows or macOS builds of esbuild and rollup) replaced the Linux ones and `npm run build` inside Docker could fail. Run `aemeath generate docker --force` in an existing project to get the new file (it also rewrites `Dockerfile` and `docker-compose.yml`).

- **SQLite data survives `docker compose up --build`.** The SQLite file was written inside the container, which compose replaces on every rebuild, so the data was lost. The generated `main.go` now opens `sqlite.Open(cmp.Or(os.Getenv("DATABASE_PATH"), "app.db"))`, and `aemeath generate docker` sets `DATABASE_PATH=/app/data/app.db` with a volume on `/app/data`, which the image lets the app user write. Outside Docker nothing changes: without `DATABASE_PATH` the file is still `app.db`. A project without a database gets no volume. In an existing SQLite project, change the `sqlite.Open("app.db")` line the same way, then run `aemeath generate docker --force`.

- **New projects no longer call `aemeath.CORS()`**, which allows every origin. No generated project needs CORS (the React app reaches the API through Vite's proxy, on the same origin), and on an internal network `*` lets any web page an employee opens read the API's answers. `main.go` shows, in a comment, how to allow one origin: `aemeath.CORS(aemeath.CORSConfig{AllowOrigins: []string{"https://app.example.com"}})`; the project build test compiles that line. Existing projects are not changed.

- **`aemeath new` writes the framework version into `go.mod`** (`require github.com/naufalraism/aemeath v0.17.0` for this release), the one the templates are tested with. Before, `go mod tidy` took whatever framework was newest, so a later breaking framework release could break projects this CLI creates.

- **`aemeath generate` checks the framework version of the project.** On a release older than the one above it writes nothing and prints `go get github.com/naufalraism/aemeath@v0.17.0`, because the code it writes uses the current API (`sqlite.Open` needs v0.12.0, for example) and would not compile. Projects that `replace` the framework with a local checkout, or do not require it yet, are not checked.

- **The list route of `generate api` is paged:** `?limit=` (1 to 100, default 50) and `?offset=`; other values answer 422. It returned every row, so one request could read a whole table. The generated tests check the paging, also against a real PostgreSQL or MySQL database. The generated TypeScript hook takes the paging as optional input, so `useGetApiTasks()` keeps working.

- **`aemeath ts` and `aemeath dev --ts-out` no longer report old files as new.** The program now writes into an empty folder of its own, and only files whose content changed are copied to the output folder. Before, a program that wrote nothing (because `main` returned before `app.Listen`, for example) passed whenever the files of an earlier run were still there.

- **The comments of a generated job** no longer mention Aemeath v0.3, and the scheduling example checks `Lookup's` result and `Every's` error instead of dropping them.

- Corrected in the README: on Windows, `aemeath dev` has stopped the server with Ctrl+Break since v0.4.4, so its shutdown code runs; the README still said the process was killed at once.

- **`golang.org/x/sys` v0.50.0** (was v0.13.0, from 2023), used through fsnotify. `govulncheck` reported [GO-2026-5024](https://pkg.go.dev/vuln/GO-2026-5024) (Windows) in a package the CLI imports, in code it does not call. The `go.mod` and `go.sum` changes come from `go get` and `go mod tidy` on Go 1.27.4, where the tests pass and `govulncheck` finds nothing.

- **The CLI is built and released with Go 1.27.4**, the version in the new `toolchain` line of `go.mod`, through `actions/setup-go@v6`, which reads that line. The release binaries were built with Go 1.27.0, whose standard library has known vulnerabilities. CI also runs `govulncheck` now, so a new Go security release shows up as a red build.

## [0.6.0] - 2026-11-25

Needs framework **v0.12.0** or later: `aemeath new` fetches the latest framework, so a project created now gets it; in an existing project run `go get github.com/naufalraism/aemeath@v0.12.0` and change `db.Open("app.db")` to `sqlite.Open("app.db")` (import `github.com/naufalraism/aemeath/db/sqlite`) before `aemeath generate`.

- **SQLite projects open the database with `sqlite.Open("app.db")`** from `github.com/naufalraism/aemeath/db/sqlite`, instead of `db.Open`, which framework v0.12.0 removed so that PostgreSQL and MySQL projects no longer compile SQLite. Generated tests use it too. `aemeath generate api --db` still recognises a project that opens SQLite with the old `db.Open` and does not register a second database plugin.

- **The generated `main.go` says the API docs are public**, in the comment above `app.EnableDocs`, and shows how to serve them only to admins with `admin.EnableDocs` (framework v0.10.0 or later), with a link to the guide. Nothing changes in what the server does.

## [0.5.0] - 2026-11-24

Needs framework **v0.6.0** or later: `aemeath new` fetches the latest framework, so a project created now gets it; in an existing project run `go get github.com/naufalraism/aemeath@v0.6.0` before `aemeath generate`.

- **Generated handlers register routes with `aemeath.GET(group, …)`** instead of `GroupGET`, which the framework deprecated in v0.6.0. Needs framework v0.6.0 or later.

- **How to contribute:** `CONTRIBUTING.md`, `SECURITY.md` (report vulnerabilities privately), `CODE_OF_CONDUCT.md`, and templates for issues and pull requests. The new-issue page lists the private security report once (GitHub adds it).

## [0.4.4] - 2026-11-23

- **`aemeath dev` on Windows lets the server shut down** on reload and on exit, so its `OnShutdown` hooks run (closing the database, flushing traces). It used to kill the process because Windows has no SIGTERM; the server now runs in its own process group and receives Ctrl+Break, which Go programs see as `os.Interrupt`. Without a console it still falls back to killing the process.

- **README: the CLI's logo** (the framework's A with a terminal cursor `_` in place of the caret) and links to the website, the CLI documentation and the framework.

## [0.4.3] - 2026-11-22

- **`generate docker`: `# env_file: .env` was inside the `environment:` block.** Removing the `#`, as the comment says, made `env_file` an environment variable instead of the service option, so `.env` was never read and its secrets never reached the app, without any error (proven with `docker compose config` on Windows). The two comment lines are now at the service level.

## [0.4.2] - 2026-11-22

- **`aemeath new` ends with `💡 All commands: aemeath help`**, for every template. Nothing in the output or the README told a new user that `aemeath help` lists the commands.
- **README: "Help and tab completion"**: `aemeath help`, `aemeath <command> --help`, and how to turn on tab completion in PowerShell (including the `$PROFILE` line that keeps it).

## [0.4.1] - 2026-11-18

- **`GET /` of the api and db templates answers `/` only** (`"/{$}"`). It was registered as `"/"`, which net/http reads as "every path": `/does-not-exist`, `/admin/.env` and `/tasks/` answered `200 Hello from Aemeath!` instead of `404`.
- **The api and db templates have a `main_test.go`**, so `go test ./...` in a new api project tests something (it printed `[no test files]`): `GET /` answers the greeting and other paths `404`. The route moved into a `hello(app)` function that the test can register.
- **Handler tests of PostgreSQL and MySQL projects can run against that database:** with `TEST_DATABASE_URL` set they open it with `postgres.Open` or `mysql.Open` instead of the temporary SQLite file, so the code path the app uses in production is tested too (before, `go test` only ever used SQLite). The tests use the id of the row they created instead of assuming `1`, so they pass on a database that already has rows, and never delete rows they did not create. CI runs the generated projects against PostgreSQL 16 and MySQL 8.4 services.

## [0.4.0] - 2026-11-18

- `internal/cli` now tests the claims the README makes about the commands (every documented flag, the name forms, that nothing is written when a destination exists, that `main.go` is never edited twice or left half-edited, and what `dev` watches).
- Corrected in the README: `dev` cannot send `SIGTERM` on Windows, where it kills the server process at once.
- Generated jobs have a time limit of 5 minutes per attempt (`Timeout()`), so a job that hangs no longer keeps its worker forever. It takes effect with the Aemeath release that has `jobs.Timeouter`; older releases ignore the method.
- `main.go` of a new project shows where to add `aemeath.RealIP` (behind a proxy) and `app.SetShutdownDelay` (behind a load balancer).
- `docker-compose.yml` has a health check on `/readyz` for the app.
- New projects no longer ignore `web/src/api/client.ts`.
- A test builds, vets and tests a project from every template against a checkout of the framework (`AEMEATH_FRAMEWORK_DIR`), and CI runs it.

## [0.3.0] - 2026-11-12

### Added (databases)

- **`aemeath new --database sqlite|postgres|mysql`** for the `db` and `fullstack` templates. PostgreSQL and MySQL register `postgres.Open(os.Getenv("DATABASE_URL"))` / `mysql.Open(...)`, add a `DATABASE_URL` example to `.env.example`, a health-checked database service and volume to `docker-compose.yml`, and a matching README section. The generated handler tests still use a temporary SQLite file, so they need no server.
- `generate api --db` keeps using the database `main.go` already registers (it never adds a second plugin) and accepts `--database` for a project that has none yet; `generate docker` detects it too.
- **Requires a framework release that contains `aemeath/db/postgres` and `aemeath/db/mysql`** (publish the framework first).

### Added (templates, wiring, jobs, releases)

- **`aemeath new --template api|db|fullstack`.** `db` adds SQLite and a `Task` CRUD resource with tests that run against a real database; `fullstack` adds a Vite + React + TypeScript app in `web/` that uses the generated client, Zod schemas and hooks (generated for you), with a dev proxy and Go serving `web/dist` in production.
- **`generate` now registers what it creates in `main.go`**, at the `// aemeath:plugins` and `// aemeath:handlers` comments of a new project (or before `app.Listen`). It only inserts lines, only into a `main.go` that parses, and leaves the file untouched and prints what to add when it cannot do it safely. `--no-wire` skips it.
- `generate api` also writes the test file (`--no-test` skips it) and accepts `--db` (GORM + SQLite, a model, the database plugin) and `--prefix`.
- **`generate job`** now works: jobs implement `Run(ctx)` and the command registers the framework's retrying job runner (`aemeath/jobs`).
- `generate` checks every destination first and writes nothing if one already exists, instead of stopping half way.
- GoReleaser configuration and a release workflow that publish `aemeath` binaries for Windows, macOS and Linux (amd64 and arm64) when a tag is pushed.
- `aemeath --version` reports the module version when installed with `go install ...@v0.1.0`.
- The Dockerfile builds `web/` for fullstack projects and lets the non-root user write the SQLite file.

### Changed

- **The command moved to `cmd/aemeath`**, so `go install github.com/naufalraism/aemeath-cli/cmd/aemeath@latest` installs a command named `aemeath` (it used to be `aemeath-cli`). The code lives in `internal/cli`; the old `go install github.com/naufalraism/aemeath-cli@latest` no longer works.
- Generated tests and handlers use a route prefix when asked, and a database test uses a temporary SQLite file that it closes (Windows cannot delete an open database).

### Fixed


- **`aemeath dev` left the server running** after a reload: it killed the `go run` process but not the server it had started, so the next restart failed with `address already in use` (the very problem the README promised to solve). It now builds a binary and runs it directly, and stops it with `SIGTERM`.
- `aemeath dev` could crash with a nil pointer when a directory was unreadable, missed files saved by editors that write through a rename, restarted several times for one save, never noticed directories created later (for example `handlers/` after `generate api`), and always ran only `main.go` (`go run main.go`), which breaks as soon as the package has a second file.
- **Generated projects did not build for anyone but the author:** `go.mod` contained `replace ... => "../../Aemeath Go"`. It is gone; `go mod tidy` picks the real version (use `--replace` for a local checkout).
- **`generate` silently overwrote existing files**, including hand-written handlers. It now refuses unless `--force` is passed.
- **Generated tests failed out of the box** (they requested `/product` while the handler used `/products`, and never registered the handler). They now exercise the generated CRUD handlers and pass.
- `generate api` produced only two routes although the README promised CRUD; it now generates list, create, get, update and delete.
- Names such as `product-item` produced invalid Go code and names such as `../../x` wrote files outside the project. Names are now normalized (`ProductItem`) and anything unsafe is rejected.
- Every error exited with status 0, so scripts and CI could not detect failures. Errors now exit with status 1.
- A template rendering error left a truncated file behind. Output is rendered and gofmt-ed in memory before anything is written.
- The Dockerfile ran as root, used `alpine:latest` and a Go version unrelated to your toolchain; the compose file required a `.env` that did not exist.

### Added (TypeScript)

- **`aemeath ts [--out dir]`** writes the typed client, Zod schemas and React Query hooks, and **`aemeath dev --ts-out dir`** rewrites them after every successful build (a failed build keeps the previous files). It works by running your program with `AEMEATH_TS_OUT`, which Aemeath's `app.Listen` honors, so `main.go` needs no change.
- A project whose `main` is `log.Fatal(app.Listen(...))` exits with status 1 even when it wrote the files; the CLI accepts that and warns once.
- The generated `main.go` checks the error returned by `app.Listen`, so a clean shutdown exits with status 0.

### Added

- `aemeath new --module`, `--replace`, `--no-tidy`; `.gitignore`, `.env.example` and `README.md` in new projects; `PORT` support.
- `aemeath dev --pkg`, `--delay`.
- `generate --force`, `aemeath --version`, and a `.dockerignore`.
- Tests (names, templates, safe writing, hot reload) and CI on Linux, macOS and Windows.

### Changed

- Everything user-facing (messages, templates, README) is now in English.
- Build failures during `aemeath dev` keep the previous version running.
