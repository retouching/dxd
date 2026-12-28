# Architecture

dxd is one Go binary. It serves the site, the API and the files on one port, and picks the right one from the address and path of the request.

## Packages

| Package | Role |
|---|---|
| `cmd/dxd` | Entry point and commands |
| `internal/config` | Reads `dxd.toml`, then the environment variables, and checks both |
| `internal/server` | Builds every service from the config and runs them |
| `internal/httpapi` | The files of the site, routes of the API and the files, permissions, request limits |
| `internal/apierror` | Error codes and answers |
| `internal/auth` | Logins, sessions, TOTP, passkeys, sudo, API keys |
| `internal/captcha` | Checks captchas with Turnstile or hCaptcha |
| `internal/clamav` | Sends files to clamd, the daemon of ClamAV |
| `internal/account` | Accounts, invites, reset links, bans and blocks |
| `internal/upload` | Uploads in parts, ShareX, storage limits, file types, blocked IP addresses |
| `internal/metadata` | Removes the metadata of images, videos and sounds |
| `internal/thumbnail` | Makes the thumbnails in the background, with Go or with ffmpeg |
| `internal/files` | Renames, passwords of files, deletions, expiry changes, master key change |
| `internal/album` | Albums, their passwords and tokens |
| `internal/download` | Finds and opens stored files, download tokens |
| `internal/site` | Settings, pages, storages and statistics |
| `internal/password` | Argon2id, limits of file and album passwords |
| `internal/token` | Signs and checks tokens and single-use codes |
| `internal/fileformat` | Encryption and decryption of the [file format](file-format.md) |
| `internal/storage` | Local disks |
| `internal/database` | All SQL, models and migrations |
| `internal/cache` | Counters and cached values, in memory or in Redis |
| `internal/keylock` | Locks one file or upload at a time |
| `internal/cleanup` | Background deletion |
| `web` | The built site, for the binary. Its source is next to it |
| `tools/release` | The command that [publishes a version](development.md#release). It is not in the binary |

The [testing rules](agents/testing.md#files) describe the `test` folder.

`internal/download` never imports `internal/database`. A linter rule enforces it.

The URL path of a file gives its storage. The address of a private file only has its ID, so dxd looks for the meta object in each storage, in config order.

## Site

The site is a single page app that calls the API like any other program. `pnpm build` writes it to `web/dist`, and the next build of dxd puts these files in the binary. A binary built without them still serves everything else, and writes a warning in the log when it starts.

- `pnpm build` also writes a copy of each script and style compressed with Brotli. dxd sends it to the browsers that accept it. The others get gzip, because browsers accept Brotli only with HTTPS or on `localhost`.
- dxd reads the files once, at the start, and keeps them in memory with a copy compressed by gzip.
- It writes the configured addresses in the two pages, `index.html` and `private.html`. The same binary then works on any address.
- A path of the site without an extension gets `index.html`, whose script shows the page. A missing file gets a 404.
- The address of the private files gets `private.html` in the same way, and only the files that this page loads.
- Browsers keep the files of `assets/` for a year, because their names change with their content. They ask for the other files at each visit, with an `ETag`.

## Storage

Every storage offers the same operations:

- create a content object
- write at a position, until the object is finished
- change a content object one last time, then finish it
- read a range
- read a meta object, create it, or replace it if it did not change since it was read
- read a thumbnail, or write it if its file still exists
- delete a file, finished or not
- report the free and total space
- name the place that several servers must share to use the storage together

S3 will be another implementation of these operations.

A finished content object refuses every write, so its content is always the one whose type was checked. On local disks, each write takes a shared lock on the object and finishing takes an exclusive one. This also works between processes: the lock is a `flock`, or a `LockFileEx` on Windows. The unfinished object ends in `.part`, and finishing it renames it. The metadata of the file is removed under the same exclusive lock, so no other write can happen between this change and the end.

A meta object is written to a temporary file that ends in `.meta.tmp`, then renamed. The writer holds an exclusive lock on the temporary file, so two processes write one after the other. With this lock, it compares the stored object with the one it read. If they differ, it reads the object again and starts over, so it never erases the change of another process.

A thumbnail is written the same way, with a temporary file that ends in `.thumb.tmp`. Under the lock, the writer checks that the content object still exists. A deletion removes the content, then the temporary file, then the thumbnail, so a thumbnail made during the deletion of its file does not stay.

## Antivirus

When the config has a `[clamav]` section, the end of an upload has one more step: after the check of the type, and before the file is saved in the database and its link works. dxd decrypts the content by chunks of 64 KiB and sends them to clamd with its `INSTREAM` command. The answer is the name of a threat, or none. clamd writes what it receives to a plain temporary file, and deletes it after its answer. It is the only plain copy of a file that reaches the disk.

A scan belongs to the upload, not to a request. For an upload in parts, a request waits for 20 seconds, then answers that the scan goes on. The connection never stays silent for long enough for a reverse proxy to close it, and the next request finds the same scan. A form has one request only, which waits until the end. The scan stops when the upload is cancelled, when it expires, or with dxd.

- The process that runs the scan keeps its state and its verdict in memory. With several processes, a request that reaches another one starts a second scan of the same file.
- Without a verdict, nothing is saved and the upload stays unfinished. The next request scans the file again.
- A file with a threat is deleted like a cancelled upload.

## Database

| Group | Tables |
|---|---|
| Accounts | `accounts`, `sessions`, `passkeys`, `recovery_codes`, `api_keys`, `invites`, `password_resets` |
| Files | `files`, `uploads`, `upload_parts`, `pending_thumbnails`, `storages` |
| Albums | `albums`, `album_files` |
| Limits | `ip_blocks` |
| Site | `settings`, `pages`, `daily_uploads` |

## Cache

The cache is in the memory of the process or in Redis, depending on `cache.url`. Request limits always use the same place as the cache.

| Data | Kept for |
|---|---|
| Counters of the [request limits](features.md#request-limits) | The period of the limit |
| Last use of download tokens | 5 minutes |
| Used login challenges and DPoP proofs | Until they expire |
| Used captchas, as an HMAC of their token | 5 minutes |
| Anonymous sessions with a solved captcha, by the ID of their token | 5 minutes |
| Anonymous uploads that a captcha allows, by an HMAC of the IP address | 24 hours |
| Replaced refresh tokens, as an HMAC | 10 seconds |
| Settings, pages | 1 minute, or until an admin changes them |
| Admin statistics, with account IDs instead of usernames | 1 minute |

- File contents, keys, passwords, tokens and usernames are never cached.
- Bans, blocks and the state of storages are always read from the database, so they apply at once.
- Meta objects are read from the storage.
- With the cache in memory, a restart resets the counters.

If Redis does not answer at startup, dxd refuses to start. If it stops answering later, each process counts in its own memory and reads the settings from the database until Redis is back. A setting changed during the failure can then take up to 1 minute to reach the other processes.

## Several processes

One Go process already uses all CPU cores. Several processes allow updates without downtime.

Several `dxd serve` processes can run behind a reverse proxy when they use the same Postgres, the same Redis and the same storages. Otherwise, a second server refuses to start.

With a `local` storage, all processes run on the same machine and use the same folder. A server recognizes the machine by the number that Linux draws at each start, or by its installation number and its name on Windows. It recognizes the folder by its number on the disk, so two containers can give it different paths. On another system, a second server refuses to start. A folder shared on the network does not allow a second machine, because its file locks and renames are not reliable enough. The check is in Postgres, so it works from any machine.

A server that loses its lock on the database, after a restart of Postgres for example, takes it again. It stops if another process took the lock first.

- All processes use the same config. Only `DXD_SERVER_LISTEN` changes.
- Request limits, the last use of download tokens and the settings are shared through Redis.
- Storage limits lock their row with `SELECT ... FOR UPDATE`, so two uploads cannot take the same space.
- A Postgres advisory lock lets one process at a time run the background deletion.

## Background work

Every 5 minutes, dxd deletes expired files, abandoned uploads, and expired sessions, invites, reset codes and TOTP setups. It deletes the files of the closed accounts, then their rows. It also rewrites the meta objects that do not match the database, after an interrupted upload, rename, password change or expiry change. The database gives the name and the dates. The meta object gives the visibility, because only this object has the key that goes with it.

A request that deletes every file of an account only gives them an expiry date in the past, in one query. It then starts the background work without waiting for the 5 minutes. When another process is already doing this work, the next try comes 5 seconds later.

### Thumbnails

The end of an upload adds a row to `pending_thumbnails`, in the transaction that saves the file. The row has the encrypted key of the file, as the upload did: nothing else could open a private file without its password. It is deleted once the thumbnail is made, or with its file. `dxd keys rotate` encrypts these keys with the new master key.

Each process makes one thumbnail at a time. It starts at the end of an upload, and looks for forgotten ones every minute. It takes a row for 5 minutes before it works on it, so two processes never make the same thumbnail, and another try follows a crash. After 3 tries, the file stays without a thumbnail.

Go reads the JPEG, PNG, GIF, WebP and BMP images. It reads the size of an image before its pixels, to refuse the ones that need too much memory. ffmpeg reads the other files, when the config has its path. The work on one file stops after 1 minute.

ffmpeg gets the content from dxd over HTTP, on a free port of `127.0.0.1` that is open during the work. dxd decrypts the parts that ffmpeg asks for, so a large video is not read in full and nothing is written to the disk. A random password in the environment of ffmpeg protects this port from the other users of the machine. ffmpeg answers with one PNG of 512 pixels at most through a pipe, which Go turns into the thumbnail.

dxd chooses the format from the type of the file, and only allows common video and image decoders. On Linux, ffmpeg cannot write a file or leave a copy of its memory after a crash, can reserve 4 GiB of memory, and is the first program that the system stops when no memory is left.

## Commands

| Command | Role |
|---|---|
| `dxd serve` | Starts the server |
| `dxd migrate up`, `dxd migrate status` | Applies or lists migrations. The first one also encrypts an SQLite database that is not encrypted yet |
| `dxd keys generate`, `dxd keys rotate` | Creates keys, changes the master key |
| `dxd root create`, `dxd root password`, `dxd root totp` | Creates the root account with its TOTP, changes its password, sets up its TOTP again |
| `dxd healthcheck` | Checks the running server, for Docker |

## Dependencies

| Module | Version | Use |
|---|---|---|
| `uptrace/bun` | 1.3.0 | ORM |
| `modernc.org/sqlite` | 1.64.0 | SQLite without cgo |
| `jackc/pgx` | 5.14.0 | Postgres |
| `redis/go-redis` | 9.24.1 | Redis |
| `pressly/goose` | 3.30.2 | Migrations |
| `urfave/cli` | 3.16.3 | Commands |
| `pelletier/go-toml` | 2.4.3 | Config file |
| `golang-jwt/jwt` | 5.4.0 | Tokens |
| `pquerna/otp` | 1.5.0 | TOTP |
| `gabriel-vasile/mimetype` | 1.4.17 | File types |
| `golang.org/x/crypto` | 0.62.0 | Argon2id |
| `golang.org/x/term` | 0.49.0 | Hidden password input |
| `golang.org/x/sys` | 0.51.0 | File locks, disk space and the service on Windows, limits of ffmpeg on Linux |
| `golang.org/x/text` | 0.45.0 | Searches without case or accents |
| `golang.org/x/image` | 0.49.0 | WebP and BMP images, resizing |
| `go-webauthn/webauthn` | 0.18.2 | Passkeys |

`go-webauthn/webauthn` has no v1 yet. It is an approved exception to the [dependency rule](../AGENTS.md#mandatory-rules), pinned to one version and used only in `internal/auth`.
