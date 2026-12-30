# Instructions for agents

dxd is a self-hosted file host with a Go backend, encrypted files, SQLite or Postgres, and a cache in memory or in Redis. The site is in `web/`: Preact, TypeScript, Vite and Tailwind CSS, built to static files that the binary holds.

## Read before starting

| Task | File |
|---|---|
| Any behavior visible to users | `docs/features.md` |
| Any Go code | `docs/agents/backend.md`, `docs/architecture.md` |
| Cache, request limits | `docs/agents/backend.md`, `docs/agents/security.md` |
| The site, its texts and pictures | `docs/agents/frontend.md` |
| SQL, models, migrations, transactions | `docs/agents/database.md` |
| Login, tokens, encryption, uploads, downloads, logs | `docs/agents/security.md` |
| Tests, linters, CI | `docs/agents/testing.md` |
| Routes and errors | `docs/api.md` |
| Stored files | `docs/file-format.md` |
| Settings | `docs/configuration.md` |
| `README.md`, `CHANGELOG.md` and their pictures | `docs/agents/frontend.md` |

## Commands

```bash
CGO_ENABLED=0 go build ./cmd/dxd
golangci-lint fmt
golangci-lint run ./...
GOOS=windows golangci-lint run ./...
govulncheck ./...
go mod tidy -diff

# Unit tests: no Docker, no database, no network
go test -race ./...
go test -race -run TestName ./internal/<package>

# Fuzzing, one target at a time
go test -run '^$' -fuzz '^FuzzDecodeMeta$' -fuzztime 20s -fuzzminimizetime 100x ./internal/fileformat
go test -run '^$' -fuzz '^FuzzFile$' -fuzztime 20s -fuzzminimizetime 100x ./internal/upload
go test -run '^$' -fuzz '^FuzzRange$' -fuzztime 20s -fuzzminimizetime 100x ./internal/httpapi
go test -run '^$' -fuzz '^FuzzClean$' -fuzztime 20s -fuzzminimizetime 100x ./internal/metadata
go test -run '^$' -fuzz '^FuzzHeaders$' -fuzztime 20s -fuzzminimizetime 100x ./internal/thumbnail

# Integration and end-to-end tests
docker compose -f test/compose.yaml up -d --wait
go test -race -tags=integration ./test/integration/...
go test -tags=e2e ./test/e2e   # needs "pnpm build" in web/ first
go test -tags=integration -run TestName ./test/integration/<package>
docker compose -f test/compose.yaml down -v

# Docker image
docker build --target ffmpeg -t dxd .

# Site, in web/
pnpm install --frozen-lockfile
pnpm check
pnpm test
pnpm build
pnpm audit
```

## Mandatory rules

1. A file download never queries the database.
2. dxd never writes plain file content to the disk, not even in a temporary file. The approved exception is the temporary file of clamd, during the scan of the antivirus.
3. Passwords, tokens, keys and codes never appear in logs or errors.
4. The file format only changes with approval and a new version number.
5. Every SQL change covers both SQLite and Postgres.
6. Tests and scripts never call a real external service.
7. Checks are never skipped or weakened to make CI pass.
8. The standard library comes first. A new dependency needs approval and a stable release: no beta and no v0. The approved exceptions are the `golang.org/x` modules and `go-webauthn/webauthn`.
9. Check how a library or tool behaves in its official docs, never from memory. If the docs do not say, write a test or ask.
10. Fix every problem found during the work, even one that the task did not cause. Give each fix a test and its own commit. Never leave a known problem for the final report. If the fix needs an approval required by another rule, ask for it at once.

## Definition of done

- Every command above passes.
- New behavior and fixed bugs have a test.
- The docs are updated in the same change.
- A change that people who use or host dxd can notice has a line under `Unreleased` in `CHANGELOG.md`.

## Writing

These rules cover the docs, the site, errors and commit messages.

- Write in English, in a neutral and factual tone. Use the imperative for steps.
- Refer to people as "they". Never assume a gender.
- Prefer numbers, names and mechanisms to adjectives. Use no marketing words.
- Do not write rhetorical questions, dramatic reveals, closing summaries, or decorative emoji and bold text.
- Avoid em dashes.
- State only what the code does or the sources say. Keep working notes out of the docs and the site: nothing about what is untested, unconfirmed or left to do. Report those points to the user instead.
- Use `example.com` for addresses. The project is called dxd. Its docs never assume a domain.
- The only repository address to mention is `https://github.com/retouching/dxd`.
- The slogan "Kawaii encrypted file hosting~" stays as it is.

## Git

- Commit during the work, without being asked: as soon as one change is complete, commit it before starting the next one. Never keep several changes for one commit at the end.
- A commit holds one change with its tests and docs. It compiles, and the tests of the packages it touches pass. Run the full list of commands once, at the end of the task.
- Push only when asked.
- Publish a version only when asked, with `go run ./tools/release 2.0.0`. It writes the changelog, commits, tags and pushes, then GitHub publishes the release. Never create a version tag by hand.
- Use small Conventional Commits in English, with `!` for breaking changes.
- Add no co-author or "generated by" lines.
- Never commit `dxd.toml`, `.env` files, keys or tokens.
