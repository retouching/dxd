# Development

## Requirements

- Go 1.27.5 or later
- Docker, for the integration and end-to-end tests. Containers must reach ports 28080 to 28082 of the host
- Chrome or Chromium, for the end-to-end tests
- golangci-lint, in the version pinned by the CI

## Run it locally

```bash
git clone https://github.com/retouching/dxd.moe.git
cd dxd.moe
cp dxd.example.toml dxd.toml
go run ./cmd/dxd keys generate   # copy the keys into dxd.toml
go run ./cmd/dxd migrate up
go run ./cmd/dxd root create      # asks for a password and a TOTP code
go run ./cmd/dxd serve
```

The example config uses SQLite and the in-memory cache, and serves everything on `http://localhost:8080`: the API under `/api`, the files under `/f`. Git ignores `dxd.toml`.

## Test it

```bash
# Unit tests, no service needed
go test -race ./...

# Fuzzing, one target at a time
go test -run '^$' -fuzz '^FuzzDecodeMeta$' -fuzztime 20s ./internal/fileformat
go test -run '^$' -fuzz '^FuzzFile$' -fuzztime 20s ./internal/upload
go test -run '^$' -fuzz '^FuzzRange$' -fuzztime 20s ./internal/httpapi

# Integration and end-to-end tests
docker compose -f test/compose.yaml up -d --wait
go test -race -tags=integration ./test/integration/...
go test -tags=e2e ./test/e2e
docker compose -f test/compose.yaml down -v
```

Unit tests are next to the code. The other tests and their Compose file are in `test/`. To run one test only, add `-run` and its name:

```bash
go test -tags=integration -run TestShareX ./test/integration/server
go test -tags=e2e -run TestUpload ./test/e2e
```

The [testing rules](agents/testing.md) describe what each level covers and where each test goes.

## Common changes

| To add | Do this |
|---|---|
| A table or column | Write one migration per engine, with the same number, then update the Bun model and the tests in `test/integration/database` |
| An API error | Add a code in `internal/apierror`, then a row in [api.md](api.md) |
| A setting | Update the struct in `internal/config`, `dxd.example.toml` and [configuration.md](configuration.md) |
| A storage type | Write a package that implements the storage operations and passes `testBackend`, in `internal/storage/storage_test.go` |
| A route | Write the handler, add it to `test/integration/server/permissions_test.go`, then update [api.md](api.md) |

## Before a commit

1. Keep one change per commit, and commit it as soon as it is complete.
2. Run the tests of the packages that it touches.
3. Update the docs that describe the changed behavior.
4. Write a [Conventional Commit](https://www.conventionalcommits.org/) message in English.

Before a push, run every command listed in [AGENTS.md](../AGENTS.md#commands).

## Release

A version tag has the form `v1.2.3`. Pushing one to GitHub starts `.github/workflows/release.yml`, which runs the CI, then builds dxd and publishes a release with two files:

| System | File |
|---|---|
| Linux, x86-64 | `dxd.v1.2.3.Linux.x86_64` |
| Windows, x86-64 | `dxd.v1.2.3.Win.x86_64.exe` |

```bash
git tag v1.2.3
git push origin v1.2.3
```

- Go writes the version in the program from the tag. Without a tag on the commit, the version has the form `v0.0.0-<date>-<commit>`.
- The release stops if the program does not have the version of the tag. From `v2.0.0`, Go only accepts the tag if the module path in `go.mod` ends with the major version, such as `github.com/retouching/dxd.moe/v2`.

## Code rules

| Topic | Rules |
|---|---|
| Go code, errors, HTTP, logs | [backend.md](agents/backend.md) |
| SQL, models, migrations | [database.md](agents/database.md) |
| Encryption, tokens, uploaded files | [security.md](agents/security.md) |
| Tests, linters, CI | [testing.md](agents/testing.md) |

The packages and their roles are listed in [architecture.md](architecture.md).
