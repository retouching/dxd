# Configuration

dxd reads its settings from `dxd.toml` in the current folder. Use `--config` to give another path.

```toml
# Addresses. They can share a domain or not, path included.
[site]
url = "https://example.com"

[api]
url = "https://example.com/api"

[files]
url = "https://files.example.com"

[private]
url = "https://example.com/p"

[server]
listen = "127.0.0.1:8080" # where dxd waits for requests, not the address to open
trusted_proxies = ["127.0.0.1/32"]
log_level = "info" # debug, info, warn or error

# sqlite:// or postgres://
[database]
url = "sqlite:///var/lib/dxd/dxd.db"

# memory:// or redis://
[cache]
url = "memory://"

# Created with "dxd keys generate"
[security]
master_key = "<base64 key>"
token_key = "<base64 key>"

[upload]
part_size = 16 # MiB, from 8 to 100
parallel_parts = 4 # from 1 to 16
resume = "24h" # from 1h to 720h

# Path of ffmpeg, or "" to do without it
[thumbnails]
ffmpeg = "/usr/bin/ffmpeg"

# Optional: without this section, the site has no captcha
[captcha]
provider = "turnstile" # or hcaptcha
site_key = "<site key>"
secret_key = "<secret key>"
uploads = 10 # anonymous uploads that one captcha allows, from 1 to 1000

# Optional: without this section, no antivirus reads the files
[clamav]
url = "unix:///run/clamav/clamd.sock" # or tcp://127.0.0.1:3310
min_size = 0 # MiB
max_size = 500 # MiB, from 1 to 2047

# Storages, in order of use
[[storages]]
name = "main"
type = "local"
path = "/var/lib/dxd/files"
url_path = "/"

[[storages]]
name = "external"
type = "local"
path = "/mnt/external"
url_path = "/b"
```

- dxd refuses to start if a setting is missing, invalid or unknown, and names it. Only the `[captcha]` and `[clamav]` sections are optional.
- Only the user that runs dxd should be able to read the file.
- TOML reads a backslash between double quotes as the start of an escape. Write Windows paths between single quotes, such as `path = 'D:\files'` and `url = 'sqlite://C:\dxd\data\dxd.db'`.
- Admins set limits, durations, registration and blocked types on the site.

## Addresses

| | One domain | Separate domains |
|---|---|---|
| Site | `https://example.com` | `https://example.com` |
| API | `https://example.com/api` | `https://api.example.com` |
| Files | `https://example.com/f` | `https://files.example.com` |
| Private files | `https://example.com/p` | `https://private.example.com` |

- The site, the API, the files and the private files can each be on any domain, or in a folder of a domain. Two of them cannot have the same address.
- The address of the private files serves the page that asks for a password. The content of every file comes from the address of the files.
- A separate domain for files is recommended. Uploaded HTML and SVG files then never share the address of the site.
- dxd only answers on these addresses. A request for another host, such as `127.0.0.1` instead of `localhost`, gets a 404, and its line in the log has `unknown_host`. Behind a reverse proxy, this shows that the proxy does not send the `Host` header of the visitor.
- Every address needs HTTPS, except `localhost`. Browsers require it for passkeys and for the encrypted session storage.

## Environment variables

A variable named `DXD_<SECTION>_<KEY>` replaces the value in the file.

| Setting | Variable |
|---|---|
| `site.url` | `DXD_SITE_URL` |
| `private.url` | `DXD_PRIVATE_URL` |
| `database.url` | `DXD_DATABASE_URL` |
| `cache.url` | `DXD_CACHE_URL` |
| `server.trusted_proxies` | `DXD_SERVER_TRUSTED_PROXIES`, separated by commas |
| `security.master_key` | `DXD_SECURITY_MASTER_KEY` |
| `captcha.secret_key` | `DXD_CAPTCHA_SECRET_KEY` |
| `clamav.url` | `DXD_CLAMAV_URL` |
| `upload.part_size` | `DXD_UPLOAD_PART_SIZE` |

- Storages can only be set in the file. dxd refuses to start if a `DXD_STORAGES_...` variable exists.
- Prefer the file for secrets. Environment variables can end up in logs.

## Database

`database.url` chooses where dxd keeps the accounts, the settings and the list of files. The files themselves are in the [storages](#storages).

| | `sqlite://` | `postgres://` |
|---|---|---|
| Needs | Nothing | A Postgres server |

- The full form is `postgres://<user>:<password>@<host>:<port>/<database>`. Add `?sslmode=verify-full` when Postgres is on another machine.
- dxd encrypts the SQLite file with a key that comes from the [master key](#master-key). Only its size and the times of its changes are visible.
- dxd does not encrypt a Postgres database, except for the TOTP secrets, the passkeys and the keys of files. Put it on an [encrypted disk](installation.md#disk-encryption).
- dxd does not copy the content of one database to the other. Choose before the first start.
- [Several processes](architecture.md#several-processes) need Postgres and Redis. With a `local` storage, they also need to be on the same machine.
- dxd holds a lock in its Postgres session for as long as it runs. Connect it to Postgres directly, or through a pooler that gives each connection its own session.

## Cache

`cache.url` chooses where dxd keeps its cache and the counters of its [request limits](features.md#request-limits).

| | `memory://` | `redis://` |
|---|---|---|
| After a restart of dxd | Counters start again from zero | Counters are kept |
| Needs | Nothing | Redis 8.0 or later |

- The full form is `redis://<user>:<password>@<host>:<port>/<database>`. Use `rediss://` for TLS.
- Two sites must not share the same Redis database.
- [Several processes](architecture.md#several-processes) need Redis and Postgres. With a `local` storage, they also need to be on the same machine.
- If Redis has a `maxmemory` limit, set `maxmemory-policy` to `noeviction`. The other policies can delete counters before they expire.
- dxd refuses to start if Redis does not answer. If Redis stops later, the site stays online and each process counts in memory until Redis is back.

## Storages

- Add as many storages as needed, of the same type or not. New files go to the first enabled one with enough space, in file order.
- `name`, `path` and `url_path` must be different for each storage, and a `path` cannot be inside another one, symbolic links included.
- On Windows, the folder of a storage must be on an NTFS disk. dxd replaces and deletes files while people download them, which FAT32 and exFAT refuse.
- Do not change `name` or `url_path` once a storage has files: its links would stop working.
- To stop using a storage, disable it on the site. Removing it from the file makes its files unavailable.
- dxd refuses to start if the folder of a storage is empty while the storage has files. A disk that is not mounted looks like an empty folder.

## Thumbnails

`thumbnails.ffmpeg` is the path or the name of the ffmpeg program. dxd uses it for the [thumbnails](features.md#thumbnails) of videos, of sounds, and of HEIC and AVIF images. With `""`, these files have no thumbnail, and the other images still have theirs. The [installation page](installation.md#ffmpeg) explains how to get it.

- dxd needs ffmpeg 8.1 or later. Older versions can show one tile of a HEIC photo instead of the whole photo.
- dxd runs ffmpeg when it starts, and refuses to start if the program is missing or too old.
- One ffmpeg runs at a time, for 1 minute at most. It took 140 MiB of memory for a HEIC photo of 12 megapixels, 200 MiB for a 4K video and 560 MiB for an 8K video.

## Captcha

The `[captcha]` section turns on a captcha for logins, registrations, password resets and anonymous uploads. Remove the section to turn it off.

| `provider` | Where to create the keys |
|---|---|
| `turnstile` | [Cloudflare Turnstile](https://developers.cloudflare.com/turnstile/get-started/), as a widget for the domain of the site |
| `hcaptcha` | [hCaptcha](https://docs.hcaptcha.com/), as a sitekey and the secret of the account |

- The four settings are then required.
- `uploads` is the number of anonymous uploads after which the site asks for a new [captcha](features.md#captcha). With `1`, it asks before each file.
- dxd sends each token to the provider to check it, over HTTPS: to `challenges.cloudflare.com` for Turnstile, to `api.hcaptcha.com` for hCaptcha. The server must be able to reach this address.
- dxd sends the token and the keys, never the IP address or the username of the visitor. The browser of the visitor loads the captcha from the provider, which then sees its IP address.
- If the provider does not answer within 10 seconds, or refuses the secret key, nobody can log in, register or upload without an account. The log has the reason. The sessions of the accounts keep working, and so do the uploads that a solved captcha still allows.
- Both providers publish keys for tests: [Turnstile](https://developers.cloudflare.com/turnstile/troubleshooting/testing/), [hCaptcha](https://docs.hcaptcha.com/#integration-testing-test-keys). They check nothing, so never use them on a public site.

## ClamAV

The `[clamav]` section turns on the [antivirus](features.md#antivirus). dxd sends the content of each file to clamd, the daemon of [ClamAV](https://www.clamav.net/), at the end of its upload. Remove the section to turn it off. The [installation page](installation.md#clamav) explains how to set clamd up.

| Setting | Value |
|---|---|
| `url` | `unix://` and the path of the socket of clamd, or `tcp://<host>:<port>` |
| `min_size` | Size of the smallest file to scan, in MiB, from 0 to `max_size` |
| `max_size` | Size of the largest file to scan, in MiB, from 1 to 2047. ClamAV does not scan files of 2 GiB |

- The three settings are then required. Files of exactly `min_size` or `max_size` are scanned. The smaller and larger ones are accepted without a scan.
- The connection to clamd is neither encrypted nor protected by a password. Use a socket, or TCP on the same machine or between containers of the same machine.
- clamd writes a plain copy of each file in its `TemporaryDirectory` during the scan. Put it in an [encrypted folder](installation.md#clamav-in-docker), which needs no partition, or on an [encrypted disk](installation.md#disk-encryption).
- `StreamMaxLength`, `MaxFileSize` and `MaxScanSize`, in the config of clamd, must be at least `max_size`. clamd refuses to read a file larger than `StreamMaxLength`, so its upload cannot end.
- By default, clamd calls a file clean when one of its other limits stops the scan: `MaxFileSize`, or `MaxScanTime`, which is 2 minutes. With `AlertExceedsMax yes` in its config, it reports these files as a threat, and dxd refuses them.
- If clamd does not answer, the files to scan are refused with an error, and the log has the reason. An upload in parts keeps its content, and can end once clamd is back. The other files, the downloads and the rest of the site keep working.
- dxd sends 4 files at a time, and the next ones wait. A scan stops after 10 minutes, wait included.
- When dxd starts and clamd does not answer, it writes an error in the log and starts anyway.

## Master key

Without the master key, nobody can decrypt the files or open the SQLite database. Keep a copy outside the server.

`dxd migrate up` encrypts a new SQLite database with the master key of the config. From then on, change this key with the steps below only.

To change it:

1. Run `dxd keys generate` and save the new master key outside the server.
2. Stop the server.
3. Run `dxd keys rotate --new-key-file <path>`. It reads the current key from the config.
4. Put the new key in the config and start the server.

- The command rewrites the meta objects and the secrets encrypted in the database: TOTP secrets and passkeys. File contents do not change.
- It ends with the SQLite database, which it copies to a new file with the new key. The disk needs room for this second copy.
- It refuses to run while a server is running, and cancels unfinished uploads.
- If it stops halfway, run it again: it continues with the remaining files.
- It does not stop for a file whose meta object is missing or damaged. It logs the ID of the file, leaves the object as it is, and gives the number of these files at the end. The server cannot open such a file, before or after the change. To restore its meta object from a backup, do it before the change: a backup needs the old key.
- The new key comes from a file, because other users of the machine could see it on the command line.
- The server refuses to start if its key is not the one used by the files or the SQLite database, or if a change is not finished.
- Someone who already copied the files or the SQLite database, and the old key, can still decrypt their copy.
