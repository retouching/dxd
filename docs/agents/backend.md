# Backend rules

Target: Go 1.27.5. `go.mod` and the `Dockerfile` name the same version. Move both when Go publishes a security fix. The `Dockerfile` also pins the version of Node.js that builds the site.

## Structure

- The entry point is `cmd/dxd`. The code is in `internal/`, the command that publishes a version is in `tools/release`, and the integration and end-to-end tests are in `test/`. The packages are listed in `docs/architecture.md`.
- Name packages after what they provide. Never use `util`, `common`, `helper`, `misc`, `model`, `types` or `api`.
- `main` reads the config once and passes it to constructors. Use no `init` and no mutable package variables.

## Systems

dxd runs on Linux and Windows. Code that depends on the system is in files that end in `_linux.go`, `_unix.go`, `_windows.go` or `_other.go`, behind one function with the same name everywhere.

- Build file paths with `filepath`, and paths of URLs with `path`.
- Windows refuses reads and writes in a locked range of a file, even to the process that holds the lock. Lock a byte past the end of the content.
- Windows refuses to sync a folder. Sync the renamed file.
- While a file is being deleted, Windows answers "access denied" to everything that uses its name. `internal/storage` repeats the action until the name is free.
- Windows starts a service in `System32`, without a terminal. `cmd/dxd/service_windows.go` moves it to the folder of its config and writes its log in the one of Windows. `dxd serve` in a terminal does not go through this file.
- Open files through `os.Root`. With `os.Open`, Windows refuses to rename or delete a file while it is open.

## Types and interfaces

- Define an interface in the package that uses it, once it has a real use. Constructors return concrete types.
- Use pointer receivers by default, and never mix both kinds on one type.
- Write `userID` and `fileURL`, not `userId` or `fileUrl`. Getters have no `Get` prefix.
- Every exported name has a doc comment that starts with that name.

## Errors

- Handle each error once: return it or log it, never both.
- Messages are lowercase, without final punctuation or "failed to".
- Wrap with `%w` when callers need the cause, otherwise use `%v`. Return `err` as is when there is nothing to add.
- Check with `errors.Is` and `errors.As`, never by comparing text.
- Only HTTP handlers turn errors into status codes.
- Never panic for an expected error.

## API errors

`internal/apierror` holds the `Code` type and its constants, the `Error` type (status, code, detail, data, headers), and shared constructors such as `NotFound` and `RateLimited`.

- Each feature returns its own Go errors, such as `ErrUsernameTaken`, which know nothing about HTTP. The `errors.go` file of its handlers turns them into API errors.
- Handlers return an `error`, the ones of the site and of the files too, and `fail` renders it. No handler writes an error itself. `http.Error` writes plain text and `http.Redirect` writes HTML, so use `sendContent` in the place of `http.ServeContent`, and set `Content-Type` to `nil` before a redirect.
- Write no HTML in Go code. The pages come from `web/`, the one of private files too, and the backend only sends the built files.
- Every answer is a file or JSON. The API answers in JSON, errors and actions without a result included, and the errors of the site and of the file downloads have the same format.

  | Error | Answer |
  |---|---|
  | `*apierror.Error` | As is |
  | `*http.MaxBytesError` | `file_too_large` |
  | Anything else | `internal_error` |

- A new error gets a new code, never a free string. A code always has the same status.
- `detail` starts with a capital, has no final period and says nothing technical. It never comes from `err.Error()`.
- Do not reveal details useful to an attacker. Missing, unknown and expired tokens all give `Invalid session`.
- `validation_failed` never repeats the refused value.
- Log a `500` once, with its cause and the request ID. The client gets the generic answer.
- Every `401` sends `WWW-Authenticate`.
- If the response has already started, log the error and close the connection.
- If the client left, close the connection with `panic(http.ErrAbortHandler)`. A handler that returns without writing sends an empty `200`.
- Replace the `404` and `405` of `http.ServeMux` with the same JSON, and keep the `Allow` header.
- A test checks that every code has one status and appears in `docs/api.md`.

A CLI command exits with `1` on error, and with `2` for an invalid config.

## Context and goroutines

- `ctx context.Context` is the first parameter and is never stored in a struct.
- Every goroutine has a clear end and stops when its context is cancelled.
- Prefer synchronous functions. The caller decides what runs in parallel.

## HTTP

- Route with `http.ServeMux` patterns such as `GET /files/{id}`.
- Set `ReadHeaderTimeout` and `IdleTimeout` on the server. Do not set `ReadTimeout` or `WriteTimeout`: they would cut large transfers.
- Set deadlines per request with `http.ResponseController`. For transfers, move both deadlines forward while data flows, before they expire.
- Lift the read deadline once the body has arrived. `net/http` keeps reading the connection while the handler runs, and a deadline that expires there cancels this request and the next ones of the connection.
- Limit every request body with `http.MaxBytesReader`.
- Read uploads with `Request.MultipartReader`. `ParseMultipartForm`, `FormFile` and `FormValue` are forbidden: they can write plain files to disk.
- Serve downloads with `http.ServeContent` and a decrypting `io.ReadSeeker`, which provides range requests. Set `Content-Type` first.
- Stop with `Server.Shutdown` and a time limit.

## Cache and request limits

- `internal/cache` has two implementations, memory and Redis, with the same behavior. The memory one uses the standard library only.
- It never imports `internal/database`. On a miss, the calling package reads the database and fills the cache.
- Every key has an expiry. The data and its lifetimes are listed in `docs/architecture.md`.
- Delete the cached value after the transaction that changes it, never before. `internal/site` also records the change, because a request that read the old value can write it to the cache afterwards.
- Memory uses the clock of the program, so tests can move it. Redis uses its own.
- In Redis, increment a counter and set its expiry in one Lua script. Two separate commands can leave a counter that never expires.
- When Redis does not answer, use the memory implementation and log it once, not on each request. Never answer with an error for that reason.

## Logs

- Use `log/slog` with constant messages, typed attributes and the `Context` variants.
- Secret types implement `slog.LogValuer` and return `[redacted]`.
- A terminal makes its writers wait while someone selects text in it, or after Ctrl+S. `cmd/dxd/terminal.go` writes the log of the server there, so no request waits. Files and pipes get each line at once.

## Sources

- [Module layout](https://go.dev/doc/modules/layout)
- [Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Google Go style](https://google.github.io/styleguide/go/)
- [net/http](https://pkg.go.dev/net/http)
- [slog](https://go.dev/blog/slog)
- [Errors](https://go.dev/blog/go1.13-errors)
- [Contexts](https://go.dev/blog/context-and-structs)
- [go-redis](https://pkg.go.dev/github.com/redis/go-redis/v9)
- [Redis counters](https://redis.io/docs/latest/commands/incr/)
