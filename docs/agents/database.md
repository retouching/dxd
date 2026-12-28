# Database rules

## Access

- Use Bun with one of these pairs, depending on the database URL.

  | Database | Dialect | Driver |
  |---|---|---|
  | SQLite | `sqlitedialect` | `modernc.org/sqlite` |
  | Postgres | `pgdialect` | `pgx/v5/stdlib`, with `QueryExecModeSimpleProtocol` |

- All database code is in `internal/database`. No other package imports Bun.
- Pass values with `?` and identifiers with `bun.Ident`. Never use `bun.Safe` or `fmt.Sprintf` to build SQL.
- Prefer the query builder. Use raw SQL only when Bun cannot express the query, and test it on both engines.
- Bun refuses a text with a null byte, and the query fails. The router refuses it in a path. Check every other text from a request before its query.
- Use `Returning` on inserts only.
- Write `name_key` with every `name` of a file or an album. Searches compare this form, made by `nameKey`, because SQLite and Postgres do not agree on case and accents.
- Escape `%`, `_` and the escape character in a `LIKE` pattern, and name this character with `ESCAPE`.
- Always give the conflict target: `On("CONFLICT (...) DO UPDATE")`.
- Never log a final query: Bun writes the values into it. The project's query hook logs slow and failed queries without values. `bundebug` is for local debugging only.
- Every query has an integration test on both engines, in `test/integration/database`.

## Transactions

- Use `RunInTx`. Inside it, use only its `tx`: SQLite has a single connection, so a call to the main database would wait forever.
- Functions that can run in a transaction accept `bun.IDB`.
- Change or lock rows in the same order everywhere: the settings, the account, the storage, then the files, sessions and other rows. In another order, two transactions can wait for each other on Postgres, which stops one of them with a `deadlock detected` error.
- Lock the rows of one table in the order of their IDs. A statement that changes several files or sessions takes them from `inOrder`: without it, Postgres locks them in the order of the index that it reads.
- Keep transactions short: no file transfer, password hashing or network call inside.
- A check before a write can be wrong by the time of the write. Turn the error of the unique constraint into `ErrDuplicate` too.
- `files.account_id` has no `ON DELETE`: an account row is deleted after its files, so no object stays without a row. `accounts.deleting` records a deletion that started. Lists, totals and `account.Service.Get` leave these accounts out.
- A deletion of many files does not run in a request. The request sets their `expires_at` to 1, then calls `Wake`.
- Check and reserve storage limits in the same transaction. On Postgres, lock the row with `SELECT ... FOR UPDATE`.
- To keep rows from being deleted, without changing them, use `SELECT ... FOR KEY SHARE`. It does not wait for other changes of these rows.

## SQLite

- Set these in the connection URL, so they apply to every connection: `foreign_keys(1)`, `busy_timeout(5000)`, `temp_store(2)`, `secure_delete(1)` and `_txlock=immediate`. With `temp_store(2)`, sorts stay in memory: the Docker container has no writable temporary folder.
- `vfs/xts` encrypts the file and its journal with a key derived from the master key. Each connection names it with `vfs=`, and it has no write-ahead log. Close it after the last connection.
- Register a key with `RegisterKey` only, never in a connection URL. `xts.Register` reads the list of VFS of SQLite without its lock, so two calls at the same time are a data race.
- To encrypt a file or to change its key, copy it with `VACUUM INTO`, change the copy, sync it, then rename it. SQLite does not sync the copy. An exclusive lock on the first file keeps other processes from writing to it in the meantime.
- With `secure_delete(1)`, SQLite writes zeros over deleted rows, so they are gone even for someone who has the key.
- Open a single connection. The timeout is still needed, because CLI commands can write while the server runs.
- Every table is `STRICT`.
- The database is on a local disk, not a network share.
- A second server refuses to start.

## Postgres

- Each server holds a session-level advisory lock while it runs: shared with Redis, exclusive with the cache in memory. If the lock is taken, the server refuses to start.
- With Redis, the server also takes a shared lock whose number comes from the place of its storages (`Backend.Place`). It reads `pg_locks` first, and refuses to start if a server with another number runs. A third lock lets one server at a time do this.
- Postgres drops the lock with its connection. Every 10 seconds, the server checks the lock and takes it again if needed. If another process has it by then, the server stops.
- Before it takes a lost lock again, the server ends its old session with `pg_terminate_backend`. After a network failure, Postgres can keep this session for hours.
- Another advisory lock lets one process at a time run the background deletion.
- A deleted row stays in the files of Postgres until a vacuum. Autovacuum decides when it runs.

## Migrations

- Use goose with embedded SQL files, in one folder per engine and with the same numbers in both.
- Bun never creates or changes tables.
- Migrations only run through `dxd migrate up`. `dxd migrate status` lists the pending ones.
- The server never migrates. It refuses to start if a migration is pending, or if the database is newer than the binary.
- goose creates its table when it reads the version. Check that the table exists first, so `dxd serve` and `dxd migrate status` change nothing.
- On Postgres, use the goose session lock.
- Never edit a released migration. Add a new one.
- When SQL cannot express a migration, write it in Go for both engines and add its name to `goMigrations`. Name its columns instead of using a model, because later migrations add columns to the models.
- SQLite cannot change a column type. Rebuild the table instead.
- Store dates as Unix seconds in both engines.

## Sources

- Bun: [drivers](https://bun.uptrace.dev/guide/drivers.html), [Postgres](https://bun.uptrace.dev/postgres/), [placeholders](https://bun.uptrace.dev/guide/placeholders.html), [transactions](https://bun.uptrace.dev/guide/transactions.html), [inserts](https://bun.uptrace.dev/guide/query-insert.html), [query hooks](https://bun.uptrace.dev/guide/query-hooks.html)
- Drivers: [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), [pgx stdlib](https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib)
- SQLite: [encryption](https://pkg.go.dev/modernc.org/sqlite/vfs/xts), [`VACUUM INTO`](https://www.sqlite.org/lang_vacuum.html), [locks](https://www.sqlite.org/lockingv3.html), [foreign keys](https://www.sqlite.org/foreignkeys.html), [STRICT tables](https://www.sqlite.org/stricttables.html), [temporary files](https://www.sqlite.org/tempfiles.html)
- Postgres: [advisory locks](https://www.postgresql.org/docs/current/functions-admin.html), [deadlocks](https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-DEADLOCKS), [vacuum](https://www.postgresql.org/docs/current/routine-vacuuming.html)
- goose: [SQLite](https://pressly.github.io/goose/databases/sqlite/), [embedded files](https://pressly.github.io/goose/run/embed/), [locking](https://pressly.github.io/goose/run/locking/)
