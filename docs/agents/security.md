# Security rules

## Encryption

- Follow `docs/file-format.md` exactly. Never invent an algorithm or a mode.
- Encrypt with `cipher.NewGCMWithRandomNonce`. It writes the nonce, ciphertext and tag in the order the format expects. One key encrypts at most 2^32 messages.
- The SQLite database is the only exception: `vfs/xts` encrypts it with AES-256 in XTS mode, which does not detect changes. Keep encrypting secrets such as TOTP secrets inside it, because Postgres has no such encryption.
- Derive keys with `crypto/hkdf` and a different `info` text for each purpose.
- Use `crypto/rand` for all randomness, never `math/rand`.

## Passwords and codes

- Hash with `argon2.IDKey`: 3 passes, 64 MiB, 4 lanes, a random 16-byte salt and a 32-byte result.
- Store account hashes with their parameters, and update them at login when the parameters change.
- Limit how many Argon2id calls run at once, since each one takes 64 MiB. File and album passwords leave one slot free for logins.
- Store album passwords as hashes too, with their parameters. They encrypt nothing: an album is a list in the database.
- Refuse a stored hash whose costs are 0 or above the maximum in `internal/password`.
- Invites, reset codes, recovery codes and deletion links come from `rand.Text`. Store only their SHA-256 hash.
- Compare secrets with `subtle.ConstantTimeCompare`.
- Encrypt TOTP secrets in the database with a key derived from the master key. Encrypt the credential and the name of passkeys with another one.
- The password cannot encrypt passkeys: a passkey login happens without it.
- Authenticate the field, the account ID and the passkey ID with each encrypted value of a passkey. A passkey moved to another account is then unreadable.
- The credential ID stays readable, because it must be unique in the database. Store no attestation.

## Tokens

| Token | `typ` | Lifetime |
|---|---|---|
| Anonymous session | `dxd-anon+jwt` | 5 minutes |
| Account session | `dxd-access+jwt` | 15 minutes |
| Refresh | `dxd-refresh+jwt` | 7 days from login |
| Login challenge | `dxd-challenge+jwt` | 5 minutes |
| API key | `dxd-apikey+jwt` | Until revoked |
| Upload | `dxd-upload+jwt` | 24 hours, or the configured `resume` time |
| File download | `dxd-file+jwt` | 5 minutes after the last use, 6 hours at most |
| Album | `dxd-album+jwt` | 6 hours |

- Sign with HS256. Each kind of token has its own 32-byte key, derived from `token_key`.
- Fix the algorithm in the code. Reject `none` and any other `alg`.
- Check the signature, `typ`, `aud` and `exp` before reading anything else. API keys have no `exp`.
- The database holds the ID and the creation date of an API key, never the key. dxd signs the same claims again when its owner asks for it, which gives the same key. That route needs sudo mode, since the key outlives the session.
- A login, a registration and a password reset start with the token of an anonymous session, and refuse the one of an account. Give a new route of this kind the `visitor` access, which also asks for the captcha.
- An anonymous session opens without a captcha. `POST /v1/auth/captcha` is the only place that checks one, and the cache keeps what it allows. When the provider gives no verdict, or when the cache lost its values, ask again. A captcha works once: Turnstile can accept the same token again for a few seconds, so dxd remembers the used ones.
- Never send the IP address of a visitor to the captcha provider, and never follow a redirect with the secret key.
- Every account route checks bans, blocks and revocation in the database. An upload checks its session at the start only.

### Refresh tokens

- A refresh token changes at each use. Using an old one closes the session.
- Two tabs can send the same refresh token together. For 10 seconds after its replacement, the old one returns the current tokens. The cache keeps this state under an HMAC of the token ID, and the browser key is still required.
- Login and refresh requests carry a DPoP proof (RFC 9449). Check `typ`, `alg`, the method, the URL, a short time window and the reuse of `jti`, kept in the cache.
- The refresh token only works with the browser key used at login.
- The browser keeps it in IndexedDB, encrypted with a non-extractable key. Use no cookie and no `localStorage`.

### Download tokens

- A JWT is readable by its holder. The token holds the file ID, the encrypted file key and an HMAC of the IP address, never the address itself.
- It also holds an HMAC of the password salt. Refuse it when the file has another salt: the file key stays the same after a password change, so the token would still open the content.
- Keep the last use in the cache. A download never reads or writes it in the database.
- A running transfer counts as use. Check the token when the request starts, not during the transfer.
- If the last use is unknown, for example after a restart, refuse a token issued more than 5 minutes ago.

### Album tokens

- The token holds the album ID and an HMAC of the password hash. Refuse it when the album has another hash, so a new password stops the tokens of the previous one.
- An album token never opens a file. Private files keep their own password.

## Request limits and cache

- Apply the limits listed in `docs/features.md`. Check a limit before the Argon2id call, not after. A right password costs as much as a wrong one, so one limit counts both. The functions `Count` and `Try` of `internal/password` apply the limits of file and album passwords, with the same counters.
- Count failed logins on unknown usernames too, with the same answer. The limit must not reveal which accounts exist.
- Cache keys hold an HMAC of the IP address and of the username, never the values. Redis can write its data to disk.
- Count IPv6 addresses per `/64` block, since one connection has at least one full block.
- Never cache file contents, keys, passwords, tokens, usernames, bans or blocks. Cache the account ID, and read the username from the database.

## Files

- Check the ID format before using it. Open local files through `os.Root`, never with a joined path.
- Name the version that a write of the meta object replaces. Another process can change the password between a read and a write, and the write would remove it.
- Write the meta object to a temporary file, call `Sync`, then `Root.Rename`. Hold a file lock on the temporary file, because several processes can write the same one.
- Call `Sync` on the content object before recording a part in the database. A recorded part is never sent again, so a power failure would leave a hole in the file.
- Save a file in the database before its meta object has a valid expiry date. No file can then be downloaded without its row.
- Finish the content object before checking its type. A finished object refuses every write, including a part that was already being received.
- Scan a file after its content is finished and before it is saved in the database, so the content that clamd reads is the one that people download. Accept a file of the range only when clamd answers `OK`: a failure, a timeout or an unknown answer refuses it.
- Send a file to clamd from memory, with `INSTREAM`. Never give it a path or a name. The temporary file of clamd is the only plain copy allowed on the disk, and the docs put it in an encrypted folder or on an encrypted disk. Keep the name of the file out of the log when it is refused.
- Remove metadata by keeping a list of known fields, never by listing the ones to remove. When a list of fields cannot be read, empty all of it.
- A file can be made to take a long time. Every read and write of `internal/metadata` goes through `file.check`, which counts them.
- Make thumbnails from the plain content in memory. Check the memory that a decoder needs from the header of the image, before it decodes anything.
- Run ffmpeg through `internal/thumbnail` only. Give it the format of the file, the list of decoders, no other protocol than HTTP, an empty environment except for the proxy, and the limits of `restrict` before any content. Put nothing about the file in its arguments or in the log, and never log its error output: it holds titles and names.
- Forget the file key kept for a thumbnail at the end of the work, whatever its result. Nobody else can open a private file without its password.
- Send `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox` with every uploaded file. Take its type and its `Content-Disposition` from `upload.Display`, which announces every text as `text/plain`: HTML, XML, CSS and JavaScript too.
- The `Content-Security-Policy` of the page of private files only allows its own `assets/`, its icon and the API. Put no value of a request or of a file in its HTML: its script asks the API for them.
- The `Content-Security-Policy` of the site only allows its own `assets/`, its icon, the images of the address of the files, the API, and the addresses that the docs of the configured captcha provider ask for. Without a captcha, it names no other site.
- Send `Referrer-Policy: no-referrer`, and remove `token` from logged URLs.
- In a form, `visibility` and `password` come before the file. Refuse unknown fields and anything after the file: a file must never become public because its password was misspelled or came too late.
- Check blocked types against both the content and the extension. `mimetype` does not detect `.bat`, `.scr` or `.css` files.
- Check the extension of a new name too. Refuse names that end with a dot or a space: Windows removes them, so `a.exe.` becomes a program.

## Network

- CORS allows only the configured addresses of the site and of the private files, for the API and for the files.
- Trust `X-Forwarded-For` only from configured proxies. Otherwise anyone can bypass IP blocks.

## Sources

- Go: [security](https://go.dev/doc/security/best-practices), [crypto/cipher](https://pkg.go.dev/crypto/cipher), [argon2](https://pkg.go.dev/golang.org/x/crypto/argon2), [os.Root](https://go.dev/blog/osroot)
- RFC: [6750 (Bearer tokens)](https://www.rfc-editor.org/rfc/rfc6750), [8725 (JWT)](https://www.rfc-editor.org/rfc/rfc8725), [9106 (Argon2)](https://www.rfc-editor.org/rfc/rfc9106), [9449 (DPoP)](https://www.rfc-editor.org/rfc/rfc9449), [6177 (IPv6 blocks)](https://www.rfc-editor.org/rfc/rfc6177)
- Captcha: [Turnstile](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/) and its [content policy](https://developers.cloudflare.com/turnstile/reference/content-security-policy/), [hCaptcha](https://docs.hcaptcha.com/)
- Redis: [persistence](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/)
- OWASP: [file upload](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html), [password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
