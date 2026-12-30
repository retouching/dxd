# Development

## Requirements

- Go 1.27.5 or later
- Docker, for the integration and end-to-end tests. Containers must reach ports 28080 to 28082 of the host
- Chrome or Chromium, for the end-to-end tests
- golangci-lint, in the version pinned by the CI
- Node.js 24 or later and [pnpm](https://pnpm.io/installation), for the site

## Run it locally

```bash
git clone https://github.com/retouching/dxd.git
cd dxd
pnpm -C web install
pnpm -C web build
cp dxd.example.toml dxd.toml
go run ./cmd/dxd keys generate   # copy the keys into dxd.toml
go run ./cmd/dxd migrate up
go run ./cmd/dxd root create      # asks for a password and a TOTP code
go run ./cmd/dxd serve
```

The example config uses SQLite and the in-memory cache, and serves everything on `http://localhost:8080`: the site at the root, the API under `/api`, the files under `/f`. `http://127.0.0.1:8080` answers with a 404, because dxd only answers on the addresses of its config. Git ignores `dxd.toml`.

The program holds the site as it was at the last `pnpm build`. Without it, the pages answer with a 404, the one of private files too, and everything else works.

## Work on the site

The development server of Vite shows each change at once. It works in two ways.

With the API of a local dxd:

```bash
DXD_SITE_URL=http://localhost:5173 go run ./cmd/dxd serve
pnpm -C web dev        # in another terminal, then open http://localhost:5173
```

dxd only lets the address of `site.url` call its API from a browser, hence the variable. In PowerShell, set it with `$env:DXD_SITE_URL = "http://localhost:5173"` before `go run`. The API must be on `http://localhost:8080/api`, as in the example config.

With a mock in the place of the API, where no file leaves the browser:

```bash
pnpm -C web mock    # http://localhost:5174
```

The mock is in `web/mock`, and the tests of the site use the same one. These addresses choose what it shows:

| Address | Shows |
|---|---|
| `/?mascot=akeno` | A chosen mascot. The keys are in `web/src/mascots.ts` |
| `/?example=uploads` | Four uploads: refused, online, in progress and waiting |
| `/?example=antivirus` | A site with an antivirus, which reads each file for 5 seconds and refuses the names that contain `virus` |
| `/?example=closed` | A site without anonymous uploads and without registration |
| `/?example=captcha` | A site with a captcha, which comes back every 3 files and accepts everyone |
| `/?example=open` | A site where everyone can create an account |
| `/?delay=500` | A server that waits 500 milliseconds before each answer, on every page until the next reload |
| `/login` | The login page, for the accounts below. The passkey is the one of `issei`. This page takes `mascot` and `example` too |
| `/register#example` | The page of an invite. `/register#expired` answers that the invite does not work, and `/register?example=open` needs no invite. The mock forgets the new account when the page reloads |
| `/reset#example` | The page of a reset link, for the account `issei`. `/reset#expired` answers that the link does not work. The mock forgets the new password when the page reloads |
| `/p/example004` | The page of a private file, with the password `password`. `/p/example002` is a sound, which has no link to open it. `/p/example000` is a public file, and `/p/nothing` does not exist. This page takes `mascot` and `delay` too |
| `/faq`, `/privacy` | The pages that admins write. `/terms` is hidden, so it does not exist |
| `/upload-api` | The page that explains how to send files with an API key |
| `/delete#example` | The page of a deletion link. `/delete#expired` answers that the link does not work |
| `/nothing?scene=novel&mascot=asia` | The page of an address that does not exist. The scenes are `novel`, `puzzle` and `trail` |

These accounts exist in the mock. Each one has the password `password`, and the code of its app is `123456`. The mock forgets the changes when the page reloads.

| Username | Account |
|---|---|
| `issei` | A user with files, albums and two passkeys, who uses more than 75% of their storage |
| `rias` | An admin with two-factor login |
| `akeno` | An admin who has to set up two-factor login first |
| `sirzechs` | The root account, with two-factor login |
| `gasper`, `raynare` | A user whose uploads are blocked and whose storage is full, and one who is banned |
| `asia`, `irina`, `koneko`, `xenovia`, `Kiba_Yuuto` | Other users, who have a few files and albums |

The checks of the site, in `web/`:

```bash
pnpm check   # format and lint
pnpm test
pnpm build   # checks the types, then writes web/dist
```

## Test it

```bash
# Unit tests, no service needed
go test -race ./...

# Fuzzing, one target at a time
go test -run '^$' -fuzz '^FuzzDecodeMeta$' -fuzztime 20s -fuzzminimizetime 100x ./internal/fileformat
go test -run '^$' -fuzz '^FuzzFile$' -fuzztime 20s -fuzzminimizetime 100x ./internal/upload
go test -run '^$' -fuzz '^FuzzRange$' -fuzztime 20s -fuzzminimizetime 100x ./internal/httpapi
go test -run '^$' -fuzz '^FuzzClean$' -fuzztime 20s -fuzzminimizetime 100x ./internal/metadata
go test -run '^$' -fuzz '^FuzzHeaders$' -fuzztime 20s -fuzzminimizetime 100x ./internal/thumbnail

# Integration and end-to-end tests
docker compose -f test/compose.yaml up -d --wait
go test -race -tags=integration ./test/integration/...
pnpm -C web install
pnpm -C web build   # the end-to-end tests open the site
go test -tags=e2e ./test/e2e
docker compose -f test/compose.yaml down -v
```

Unit tests are next to the code. The other tests and their Compose file are in `test/`. To run one test only, add `-run` and its name:

```bash
go test -tags=integration -run TestShareX ./test/integration/server
go test -tags=e2e -run TestUpload ./test/e2e
```

The integration tests need [ffmpeg](installation.md#ffmpeg) 8.1 or later in the `PATH`.

On Windows, the tests that need a container or ffmpeg are skipped, and the others use SQLite and the memory cache. Remove `-race` if there is no C compiler.

The [testing rules](agents/testing.md) describe what each level covers and where each test goes.

## Common changes

| To add | Do this |
|---|---|
| A table or column | Write one migration per engine, with the same number, then update the Bun model and the tests in `test/integration/database` |
| An API error | Add a code in `internal/apierror`, then a row in [api.md](api.md) |
| A setting | Update the struct in `internal/config`, `dxd.example.toml` and [configuration.md](configuration.md) |
| A storage type | Write a package that implements the storage operations and passes `testBackend`, in `internal/storage/storage_test.go` |
| A mascot | Follow [Mascots](agents/frontend.md#mascots) |
| A route | Write the handler, add it to `test/integration/server/permissions_test.go`, then update [api.md](api.md) |

## Before a commit

1. Keep one change per commit, and commit it as soon as it is complete.
2. Run the tests of the packages that it touches.
3. Update the docs that describe the changed behavior. If people who use or host dxd can notice the change, add a line to `Unreleased` in `CHANGELOG.md`.
4. Write a [Conventional Commit](https://www.conventionalcommits.org/) message in English.

Before a push, run every command listed in [AGENTS.md](../AGENTS.md#commands).

## Release

Releases are made from `master`, and their numbers start at `v2.0.0`. One command publishes a version, once the checks pass on Linux and Windows:

```bash
go run ./tools/release 2.0.0
```

It refuses a branch other than `master`, changes without a commit, commits of `origin` that are not here, a number that is not after the last one, and an empty `Unreleased` section in `CHANGELOG.md`. Then it does these steps:

1. It gives the notes under `Unreleased` their version and their date, leaves an empty section above them, and updates the links at the end of `CHANGELOG.md`.
2. For a new major version, it changes the path of the module in `go.mod` and in every import, such as `github.com/retouching/dxd/v3`. Go only uses a tag that has the major version of this path.
3. It commits, and puts the tag on this commit.
4. It pushes the branch and the tag together. The CI runs once, for the tag: `ci.yml` skips a commit whose message starts with `chore: release`.

To publish without the checks of GitHub, put `[skip ci]` in the last commit before the release. This commit can be empty:

```bash
git commit --allow-empty -m "chore: skip the CI [skip ci]"
```

On GitHub, a tag of the form `v2.0.0` starts `.github/workflows/release.yml`. It runs the checks of the CI, builds the site, then dxd, and publishes a Docker image and a release. The notes of the release are the section of this version in `CHANGELOG.md`, and the release stops if there is none. It has two files:

| System | File |
|---|---|
| Linux, x86-64 | `dxd.v2.0.0.Linux.x86_64` |
| Windows, x86-64 | `dxd.v2.0.0.Win.x86_64.exe` |

The image is the `ffmpeg` target of the `Dockerfile`, for x86-64. It goes to `ghcr.io/retouching/dxd` with the tags `2.0.0`, `2.0`, `2` and `latest`.

Go writes the version in the program, and the release stops if the one of a file or of the image is not the one of the tag. `dxd --version` shows:

| Commit | Version |
|---|---|
| With the tag `v2.0.0` | `v2.0.0` |
| After `v2.0.0`, without a tag | `v2.0.1-0.<date>-<commit>` |

## Code rules

| Topic | Rules |
|---|---|
| Go code, errors, HTTP, logs | [backend.md](agents/backend.md) |
| SQL, models, migrations | [database.md](agents/database.md) |
| The site | [frontend.md](agents/frontend.md) |
| Encryption, tokens, uploaded files | [security.md](agents/security.md) |
| Tests, linters, CI | [testing.md](agents/testing.md) |

The packages and their roles are listed in [architecture.md](architecture.md).
