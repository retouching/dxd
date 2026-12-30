# Testing rules

## Levels

| Level | Build tag | Uses | Covers |
|---|---|---|---|
| Unit | None | No Docker, database or network. Hand-written fakes and `t.TempDir` | One package |
| Integration | `integration` | Real SQLite, Postgres, Redis, nginx, Caddy, clamd and ffmpeg. Other services are emulated in Docker | Queries, migrations, sessions, permissions, every route, cache, reverse proxies |
| End-to-end | `e2e` | The built app, over HTTP, with SQLite, the memory cache and one domain, then with Postgres, Redis, two storages, and a different domain for the site, the API, the files and the private files | Exit codes, root account, registration, login, password reset, upload, the site in a browser, resumed upload, ShareX, download, private files and their page, albums, PDF display, storages, deletion, bans |

The site has its own tests, in `web/tests`. They use Vitest, Testing Library and happy-dom, without a browser or a network. They find elements by role and name, as a person does. `openSite`, in `web/tests/support`, opens the whole site on the mock API of `web/mock`.

A test of the site gives the same result on a fast machine and on a busy one:

- Preact runs its effects and the next render a moment after it shows an answer of the API. `web/tests/support/latePreact.ts` makes this moment last 8 milliseconds, so a test that does not wait for them fails on every machine.
- For the same reason, the mock of `openSite` answers after 100 milliseconds. Wait with `findBy` or `waitFor` for everything that comes from the API.
- Wait with `findBy` or `waitFor` for everything that follows an answer: a text, the title of the page, its address, and a window that closes. `getBy` is for what came at the same time as something that the test already waited for.
- A request that no test connects to a mock fails, even one that comes after the end of its test.

## Files

Unit tests are next to the code they test, because Go requires it to reach unexported names. The other levels are in `test/`.

| Path | Content |
|---|---|
| `test/compose.yaml` | Postgres and Redis for both levels, nginx, Caddy and clamd for the integration tests |
| `test/proxies` | The config of nginx and Caddy. A test compares it with `docs/installation.md` |
| `test/clamav` | The config of clamd, and its only signature, which finds a harmless text. Nothing is downloaded |
| `test/integration/<package>` | Integration tests of one package of `internal/` |
| `test/e2e` | End-to-end tests |
| `test/authtest` | The part of a browser: DPoP proofs, TOTP codes, passkeys |
| `test/databasetest` | An empty SQLite or Postgres database for each test |
| `test/cachetest` | The cache tests shared by memory and Redis, and a Redis that can stop and come back |
| `test/storagetest` | A storage in memory, which passes the same tests as the local disks |
| `test/proxytest` | A proxy that cuts the connections to Postgres or Redis |
| `test/servicetest` | `Need`, which skips a test on Windows when it uses a service of `test/compose.yaml` |
| `test/linktest` | `Symlink`, which skips a test when Windows does not let the person create a link |
| `test/waittest` | `Until`, which waits for something that another program does |

Unit tests can use `test/authtest`, `test/storagetest`, `test/linktest` and the shared cache tests. Everything else in `test/` needs a build tag.

### Integration tests

- They use the exported names of a package only. `internal/server/integration.go` gives them the parts of a running server. Its build tag keeps it out of the released program.
- A new route needs a line in `test/integration/server/permissions_test.go`. A test fails when a route is missing there.
- Most server tests run inside `each`, which repeats them on SQLite and Postgres.
- The thumbnail tests need ffmpeg 8.1 or later in the `PATH`. They fail without it, except on Windows, where they are skipped.
- `withCaptcha` starts a server with a captcha and a fake provider. `server.Options.CaptchaAddress` replaces the address of the real one.
- `withClamAV` starts a server that sends the files from 1 to 2 MiB to clamd, or to `slowClamd`, which answers when the test says so. `server.Options.ScanWait` shortens the wait of each request.
- The test server has two short pages in the place of the built site, which CI builds after these tests. A test that needs the real site is an end-to-end test.
- The test server has the timeouts of the real one. `advance` moves its clock, and the one of the memory cache.

### End-to-end tests

| File in `test/e2e` | Content |
|---|---|
| `command_test.go`, `root_test.go`, `account_test.go`, `upload_test.go`, `private_test.go`, `album_test.go`, `display_test.go`, `site_test.go`, `login_test.go`, `panel_test.go`, `settings_test.go`, `admin_test.go` | Tests, by subject |
| `main_test.go` | Builds dxd once, then runs each test with both setups |
| `app_test.go` | Config, commands, start and stop of the server, check of its log |
| `process_windows_test.go`, `process_other_test.go` | How to ask the server to stop |
| `service_windows_test.go` | The commands of the Windows guide in `docs/installation.md`, up to the end of the service. Change both together |
| `person_test.go` | Requests, login and uploads of one person |
| `chrome_test.go` | Control of Chrome |

- Each test starts its own server with its own database, so tests run in parallel and any of them can run alone.
- Pass every password, token, key and code to `secret`. When the server stops, the test fails if its log holds one of them.

### Redis databases

Packages run at the same time, and two tests that empty the same Redis database break each other. Give a new test an unused number, from 0 to 31. For the same reason, never run the tests of a level twice at the same time: both runs use the same numbers.

| Number | Used by |
|---|---|
| 0, 1 | `test/integration/cache` |
| 2 to 6 | `test/integration/server` |
| From 7 | `test/e2e`, one per test, listed in `main_test.go` |

## Services

- Pin Docker images to exact versions.
- A missing service fails the test. It never skips it.
- Windows does not replace the file of an open database. A test that encrypts a database or changes its key prepares it with `databasetest.Migrate`, which closes it, in the place of `databasetest.Open`.
- The Windows machines of the CI cannot run Linux containers. A test that uses a service calls `servicetest.Need`, which skips it on Windows only. The empty databases of Postgres and Redis already do.
- nginx and Caddy reach the test server on ports 28080 to 28082 of the host. The test listens on every address, because containers do not reach `127.0.0.1`.
- No test calls a real external service.

## Style

- Use the standard `testing` package only, without an assertion or mock library.
- Use table-driven tests when cases share the same logic, separate tests otherwise.
- Failures show the input, the result and the expected value: `Parse(%q) = %v; want %v`.
- Use `t.Context`, `t.TempDir` and `t.Cleanup`. Call `t.Parallel` unless the test cannot share its resources.
- Never wait with a real `time.Sleep`. Test expiry with `testing/synctest`, without real I/O inside, or with a clock that the test moves.
- Redis, Postgres, Chrome and the built app have their own clock. Wait for them with `waittest.Until`, which fails after 30 seconds. Every loop that waits needs such a limit.

## Required tests

**Unit**

- File format: sample files of every version still open. Changing any byte of the header or of a chunk makes decryption fail.
- Encryption and token rules.
- Every request limit, including the moment it ends.
- Fuzzing of the meta parser, upload input, range requests, metadata removal and image headers. CI runs each target for 20 seconds. `-fuzzminimizetime 100x` keeps this time for new inputs: by default, Go spends up to 60 seconds shortening each interesting one. Commit the failing inputs.

**Integration**

- Every query and migration, on both engines.
- Each route as anonymous, user, admin, blocked and banned.
- A public download while the database is closed.
- The same cache tests on memory and Redis, from `test/cachetest`. The memory part runs with the unit tests.
- Redis stopping and coming back while the server runs.
- A captcha that is right, wrong, used twice, or that the provider cannot check. What it allows, and the moment this ends.
- The antivirus: a threat in a file of each end of the range and in an archive, files outside the range, a clamd that starts after dxd, and a scan longer than a request.
- Postgres dropping the lock of the server, with and without another server that takes it.
- A second server, refused without Postgres, without Redis, or with other folders. Servers of two places that start at the same time.
- A download longer than the timeouts of the server, behind nginx and Caddy, then other requests on the same connection.

**End-to-end**

- On Windows, as an administrator like in the CI: the service starts with its own account, answers, stores a file, starts again after a crash, and writes its log in the one of Windows.
- The journeys of the table above, with both setups.
- The site, built before the tests, uploads a file in two parts and deletes it. Its scripts give no error, and its content policy blocks nothing.
- The site logs in with a password, a recovery code and a passkey of a virtual authenticator, uploads with the account, stays logged in after a reload, and logs out from the panel and from the home page.
- The link of an invite creates an account with the site. The same code, typed by hand, is then refused.
- The panel renames a file, adds it to a new album, protects the album and deletes a file. The link of the album then shows it to a visitor who has the password.
- The page of the account changes the password, turns on two-factor login, adds a passkey, gets a ShareX config that creates an API key, uploads files in one request and in parts with this key and the examples of the page of the API, replaces the key, deletes the files, then deletes the account. An admin without two-factor login sees the page that asks for it.
- An admin creates an account with the pages of the site, blocks the uploads of another one, gives it a reset link, bans it, then deletes it.
- A reset link changes a password with the site, once, and closes the session of the browser.
- The page of a private file takes its password and gives its links, and PDF files and CSV tables display with the security headers, in Chrome or Chromium. A missing browser or site fails the test. Windows skips the tests in Chrome, because Go cannot give a pipe to Chrome there.

## Linters

Use golangci-lint v2, pinned to one version and installed as a binary. Set `run.build-tags` so it checks the three levels.

| Group | Linters |
|---|---|
| Default | `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused` |
| Added | `bodyclose`, `contextcheck`, `depguard`, `errorlint`, `exhaustive`, `forbidigo`, `gochecknoglobals`, `gochecknoinits`, `gosec`, `nilerr`, `noctx`, `nolintlint`, `paralleltest`, `revive`, `rowserrcheck`, `sloglint`, `sqlclosecheck` |
| Formatters | `gofmt`, `goimports` |

- `depguard` blocks `math/rand`, assertion libraries, and `internal/database` from `internal/download` and `internal/cache`.
- `forbidigo` blocks `ParseMultipartForm`, `FormFile`, `FormValue` and `fmt.Print`.
- A `//nolint` names the linter and gives a reason.

## CI

- The jobs of the CI are in `.github/workflows/checks.yml`. `ci.yml` runs them for each push and each pull request, and `release.yml` for each version tag.
- CI runs every command from `AGENTS.md` on Linux.
- The `web` job checks, tests, builds and audits the site on Linux.
- The `image` job builds the Docker image that the release publishes, and makes the thumbnails of the integration tests with its ffmpeg. The `test` job uses the oldest ffmpeg that dxd accepts.
- The end-to-end tests and the release build the site first, with the action in `.github/actions/site`.
- On Windows, it builds dxd and the site, and runs govulncheck and the tests of the three levels, with SQLite and the memory cache only.
- After `golangci-lint fmt`, it fails if `git diff --exit-code` finds a change.
- `ci.yml` skips the commit of a release, because its tag runs the same jobs. Nothing is published if one of them fails. With `[skip ci]` in the commit before the release, `release.yml` publishes without these jobs.
- The race detector needs cgo and a C compiler. The release build does not use cgo.

## Sources

- Go: [testing](https://pkg.go.dev/testing), [synctest](https://go.dev/blog/testing-time), [fuzzing](https://go.dev/doc/security/fuzz/), [race detector](https://go.dev/doc/articles/race_detector), [govulncheck](https://go.dev/doc/security/vuln/)
- golangci-lint: [linters](https://golangci-lint.run/docs/linters/), [formatters](https://golangci-lint.run/docs/formatters/), [config file](https://golangci-lint.run/docs/configuration/file/)
