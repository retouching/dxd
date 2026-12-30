# API

Paths are relative to the configured API address. Requests send `Authorization: Bearer <token>`, except on public routes.

## Responses and errors

```json
{"data": {"id": "k2m9x4qd7a"}}
```

```json
{"error": {"code": "not_found", "detail": "File not found"}}
```

- Every route answers in JSON. An action that creates something answers `201`. An action with nothing to return answers `200` with `{"data": null}`.
- The lists of files, albums, accounts, invites and IP blocks take `page` and `per_page` (50 by default, 100 at most). They return both in `meta`, with `total`.
- The lists of files, albums and accounts also take `q`, up to 100 characters. They then return the names that have every word of `q`, in any order. Case and accents do not count: `ete` finds `Été.png`.
- JSON bodies need `Content-Type: application/json` and are limited to 64 KiB, or 1 MiB for a page. Unknown fields are refused.
- Clients branch on `code`. Adding a code is safe, changing one is a breaking change.
- `detail` is a short English phrase for people.
- Browsers can call the API and the file address from the configured addresses of the site and of the private files only.
- `error.data` is present only when the client needs more than the code. Otherwise it is absent, never `null`.
- Every response carries an `X-Request-ID`, which names the request in the logs.
- Every `401` carries a `WWW-Authenticate` header.
- Every `429` carries a `Retry-After` header, in seconds. The limits are listed in [features](features.md#request-limits).

| Code | Status | When | `data` |
|---|---|---|---|
| `not_found` | 404 | No such route, file, album, account or invite | |
| `method_not_allowed` | 405 | Wrong method, `Allow` lists the right ones | |
| `validation_failed` | 422 | Invalid parameters or body | `errors` |
| `rate_limited` | 429 | Too many requests or wrong passwords | |
| `service_unavailable` | 503 | The database, a storage, the captcha provider or the antivirus does not answer | |
| `internal_error` | 500 | Unexpected error | |
| `unauthenticated` | 401 | Missing, invalid or expired token | |
| `captcha_required` | 403 | A login, a registration, a password reset or an anonymous upload needs a [captcha](#captcha) first | |
| `captcha_refused` | 403 | The captcha is wrong, expired or already used | |
| `invalid_credentials` | 401 | Unknown username or wrong password, same answer | |
| `challenge_invalid` | 401 | Login step expired or already used | |
| `invalid_code` | 401 | Wrong or used TOTP or recovery code | |
| `passkey_refused` | 401 | Passkey login refused | |
| `too_many_passkeys` | 409 | The account has 20 passkeys | |
| `refresh_refused` | 401 | Refresh token expired, reused or badly signed | |
| `two_factor_required` | 403 | An admin has not set up TOTP yet | |
| `two_factor_already_set_up` | 409 | TOTP is already active | |
| `two_factor_setup_missing` | 409 | TOTP not set up, or its setup expired | |
| `sudo_required` | 403 | The action needs sudo mode | |
| `permission_missing` | 403 | The account type cannot do this | |
| `root_protected` | 403 | The root account is managed from the CLI | |
| `account_banned` | 403 | Banned account, told only after a valid login | `until` |
| `username_taken` | 409 | The username already exists | |
| `registration_closed` | 403 | Registration is disabled or needs an invite | |
| `link_invalid` | 404 | Invite, reset or deletion link unknown, used or expired | |
| `anonymous_upload_disabled` | 403 | Anonymous uploads are turned off | |
| `upload_blocked` | 403 | The account or IP address cannot upload | `until` |
| `permanent_files_disabled` | 403 | Users cannot upload permanent files | |
| `file_too_large` | 413 | The file is over the size limit | `limit` |
| `file_type_blocked` | 422 | The file type is blocked, or the extension of a new name | |
| `file_infected` | 422 | The [antivirus](features.md#antivirus) found a threat in the file | |
| `quota_exceeded` | 403 | The account has no storage left | `limit`, `used` |
| `storage_full` | 507 | The site has no room for this upload | |
| `upload_refused` | 401 | Upload token expired, cancelled or already used | |
| `upload_incomplete` | 409 | Parts are missing when the upload ends | `missing` |
| `file_password_wrong` | 403 | Wrong password for a private file | |
| `file_password_already_set` | 409 | A password was added to a private file | |
| `file_password_not_set` | 409 | The password of a public file was removed | |
| `file_token_invalid` | 401 | The token of a private file is wrong, expired, or belongs to another IP address | `page` |
| `range_not_satisfiable` | 416 | The file does not have the range of the `Range` header. `Content-Range` gives its size | |
| `file_not_media` | 422 | A file added to an album is not an image, a video or an audio file | |
| `too_many_albums` | 409 | The account has 1,000 albums | |
| `album_full` | 409 | The album would have more than 1,000 files | |
| `album_password_required` | 401 | A private album was opened without a valid album token | |
| `album_password_wrong` | 403 | Wrong password for a private album | |

`until` is `null` for a permanent ban or block. `page` is the address of the [page of the file](#private-files), which gives a new token.

Each entry of `errors` describes one invalid value. `loc` starts with `body`, `query`, `path` or `header`.

```json
{"type": "length", "loc": ["body", "password"], "msg": "Must have at least 8 characters"}
```

## Values

| Value | Rule |
|---|---|
| Dates | Unix time in seconds |
| Durations | Seconds, at least 86400 |
| Sizes | Bytes |
| `username` | 3 to 32 letters, digits, hyphens or underscores. Two usernames cannot differ only by case |
| `password` | At least 8 characters |
| File `name` | 1 to 255 bytes, without slashes, control characters or characters that change the text direction. It cannot end with a dot or a space |
| Album `name` | 1 to 100 characters, not only spaces, without control characters or characters that change the text direction |
| `role` | `user`, `admin` or `root` |
| `registration_mode` | `disabled`, `invite` or `open` |
| `visibility` | `public` or `private` |

A `null` limit means no limit. A `null` `duration`, `expires_at` or `until` means permanent.

## Public

| Route | What it does |
|---|---|
| `GET /health` | Tells whether the server is running |
| `GET /v1/config` | Limits, durations, part size, registration mode, captcha, enabled pages |
| `GET /v1/pages/{name}` | FAQ, privacy or terms page |
| `POST /v1/auth/anonymous` | Opens a 5-minute anonymous session |
| `POST /v1/auth/captcha` | `captcha` → solves the [captcha](#captcha) of an anonymous session |
| `POST /v1/auth/register` | `username`, `password`, `invite` if required → `id`, `username` |
| `POST /v1/auth/login` | `username`, `password` → a session, or a TOTP challenge |
| `POST /v1/auth/login/two-factor` | `challenge_token`, `code` → a session |
| `POST /v1/auth/passkey/options` | Starts a passkey login → `challenge_token`, `options` |
| `POST /v1/auth/passkey` | `challenge_token`, `credential` → a session |
| `POST /v1/auth/refresh` | `refresh_token` → a new session |
| `POST /v1/auth/password-reset` | `code`, `password` → a new password |
| `POST /v1/deletions` | `code` → deletes the file of a secret link |
| `GET /v1/files/{id}` | Describes a [file](#files), public or private |
| `POST /v1/files/{id}/token` | `password` → `token`, `url`, `thumbnail_url`, `expires_at`, for a [private file](#private-files) |
| `GET /v1/albums/{id}` | Opens an [album](#albums) with its files. A private one needs an album token |
| `POST /v1/albums/{id}/token` | `password` → `token`, `expires_at`, for a private album |

These routes need the token of an anonymous session, and answer `unauthenticated` to any other token: `POST /v1/auth/captcha`, `POST /v1/auth/register`, `POST /v1/auth/login`, `POST /v1/auth/passkey/options` and `POST /v1/auth/password-reset`. The next steps of a login only need their `challenge_token`.

A session has four fields: `access_token`, `access_expires_at`, `refresh_token` and `refresh_expires_at`. An anonymous session only has the first two. A TOTP challenge has `challenge_token` and `challenge_expires_at`, and lasts 5 minutes.

For passkeys, `options.publicKey` is the input of [`parseRequestOptionsFromJSON()`](https://developer.mozilla.org/en-US/docs/Web/API/PublicKeyCredential/parseRequestOptionsFromJSON_static) to log in, or of [`parseCreationOptionsFromJSON()`](https://developer.mozilla.org/en-US/docs/Web/API/PublicKeyCredential/parseCreationOptionsFromJSON_static) to add a passkey. `credential` is the credential from the browser, serialized as JSON.

Login and refresh requests carry a `DPoP` header ([RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)) signed by the browser key. The refresh token only works with the key used at login.

Each refresh replaces the refresh token. For 10 seconds, the replaced one still works and returns a session with the current one, so two tabs can refresh together. After that, its use closes the session.

`GET /v1/config` returns:

```json
{
  "captcha": {"provider": "turnstile", "site_key": "<site key>", "uploads": 10},
  "registration_mode": "invite",
  "anonymous_uploads": true,
  "limits": {
    "anonymous": {"max_size": 250000000, "min_duration": 86400, "max_duration": 604800, "permanent": false},
    "user": {"max_size": 5000000000, "min_duration": 86400, "max_duration": 31536000, "permanent": true}
  },
  "upload": {"part_size": 16777216, "parallel_parts": 4},
  "pages": ["faq", "privacy"]
}
```

`captcha` is `null` when the site has none. Its `provider` is `turnstile` or `hcaptcha`, and `uploads` is the number of anonymous uploads that one captcha allows.

A page has `name` (`faq`, `privacy` or `terms`), `content` and `updated_at`.

### Captcha

An anonymous session opens without a captcha. On a site that has one, an action that needs it answers `captcha_required`. The page then shows the widget of the [provider](configuration.md#captcha), sends the token that it gives, and starts the action again.

```bash
curl -X POST "https://api.example.com/v1/auth/captcha" \
  -H "Authorization: Bearer <token of the anonymous session>" \
  -H "Content-Type: application/json" -d '{"captcha": "<token of the widget>"}'
```

Each token of the widget works once. A solved captcha allows:

- logins, registrations and password resets in this anonymous session, until it expires
- the next `uploads` anonymous uploads of the IP address, for 24 hours. They replace the ones that a previous captcha still allowed

Without a captcha on the site, this route answers `not_found`.

## Account

| Route | Sudo | What it does |
|---|---|---|
| `GET /v1/me` | No | Account, limits and storage used |
| `DELETE /v1/me` | Yes | Deletes the account, then its files in the [background](#deletions-in-the-background) |
| `POST /v1/auth/logout` | No | Ends the session |
| `POST /v1/auth/sudo` | No | `code` with TOTP, otherwise `password` → `sudo_until` |
| `POST /v1/me/password` | Yes | `password` → changes it and closes the other sessions |
| `POST /v1/me/two-factor/setup` | Yes | Starts the TOTP setup, valid for 5 minutes → `secret`, `url`, `expires_at` |
| `POST /v1/me/two-factor/confirm` | Yes | `code` → turns TOTP on and returns `recovery_codes` |
| `POST /v1/me/two-factor/recovery-codes` | Yes | Replaces the recovery codes → `recovery_codes` |
| `DELETE /v1/me/two-factor` | Yes | Turns TOTP off, users only |
| `GET /v1/me/passkeys` | No | Lists passkeys |
| `POST /v1/me/passkeys/options` | Yes | Starts the creation of a passkey → `challenge_token`, `options` |
| `POST /v1/me/passkeys` | Yes | `challenge_token`, `name`, `credential` → adds the passkey |
| `PATCH`, `DELETE /v1/me/passkeys/{id}` | Yes | Changes its `name`, or removes it |
| `GET /v1/me/api-key` | Yes | Returns the current API key → `api_key`, or `not_found` without one |
| `POST /v1/me/api-key` | Yes | Creates or replaces the API key → `api_key` |
| `DELETE /v1/me/api-key` | Yes | Revokes the API key |
| `GET /v1/me/files` | No | Lists own files |
| `PATCH /v1/files/{id}` | No | `name` → renames a file |
| `DELETE /v1/files/{id}` | No | Deletes a file |
| `POST /v1/files/{id}/password` | No | `password` → makes a public file private |
| `POST /v1/files/{id}/password/remove` | No | `password`, the current one → makes a private file public |
| `DELETE /v1/me/files` | Yes | Deletes all own files in the [background](#deletions-in-the-background) |
| `GET /v1/me/albums` | No | Lists own albums, without their files |
| `GET /v1/me/albums/{id}` | No | Opens an own album with its files, without its password |
| `POST /v1/albums` | No | `name`, `visibility`, and `password` for a private album → creates an album |
| `PATCH /v1/albums/{id}` | No | Changes `name` or `password` |
| `DELETE /v1/albums/{id}` | No | Deletes an album and keeps its files |
| `POST /v1/albums/{id}/files` | No | `files`, from 1 to 100 file IDs → adds them to the album |
| `DELETE /v1/albums/{id}/files/{file}` | No | Takes a file out of the album |

`GET /v1/me` returns the following fields. `blocked` and `api_key` are `null` when there is none. `limits` has the same fields as in `GET /v1/config`.

```json
{
  "id": "MFRGGZDFMZTWQ2LKNNWG23TPOB",
  "username": "alex",
  "role": "user",
  "two_factor": true,
  "sudo": false,
  "storage": {"used": 100000, "limit": 10000000000},
  "limits": {"max_size": 5000000000, "min_duration": 86400, "max_duration": 31536000, "permanent": true},
  "blocked": {"until": 1798934400},
  "api_key": {"created_at": 1798329600},
  "created_at": 1798329600
}
```

A passkey has `id`, `name`, `created_at` and `last_used_at`, which is `null` before its first use. Its name has 1 to 64 characters, without null characters.

### Files

Every route that returns a file uses this form. In lists, the most recent files come first.

```json
{
  "id": "k2m9x4qd7a",
  "url": "https://files.example.com/k2m9x4qd7a.png",
  "thumbnail_state": "ready",
  "thumbnail_url": "https://files.example.com/k2m9x4qd7a.png?thumbnail=1",
  "name": "holiday photo.png",
  "extension": "png",
  "type": "image/png",
  "category": "image",
  "size": 100000,
  "visibility": "public",
  "inline": true,
  "uploaded_at": 1798329600,
  "expires_at": 1798934400
}
```

`url` is the direct address of a public file, or the [page](#private-files) of a private one. It changes with `visibility`.

`thumbnail_state` tells whether the file has a [thumbnail](features.md#thumbnails):

| State | Meaning |
|---|---|
| `ready` | The file has a thumbnail |
| `pending` | The server must still make it. It does so a moment after the end of the upload, and tries again for a few minutes after a failure |
| `none` | The file has no thumbnail and will not get one |

`thumbnail_url` is the address of the thumbnail, a JPEG or PNG image, when the state is `ready`. It is `null` in the other states. It is also `null` for a private file: its address comes with the download token.

`GET /v1/files/{id}` works while the database is down. It then answers `none` for a thumbnail that the server must still make.

`inline` tells whether browsers [show the file](features.md#files-in-the-browser). They download the other ones.

`category` is `image`, `video`, `audio`, `document` or `other`. Uploads with an anonymous session or an API key also return `deletion_url`, once.

### Albums

Every route that returns an album uses this form. In lists, the most recent albums come first.

```json
{
  "id": "p7w3n8rt5c",
  "url": "https://example.com/album/p7w3n8rt5c",
  "name": "Summer 2026",
  "visibility": "private",
  "file_count": 12,
  "created_at": 1798329600
}
```

- `GET /v1/albums/{id}` and `GET /v1/me/albums/{id}` add `files`, a list of [files](#files) in the order they were added. This list takes `page` and `per_page`.
- To open a private album, get a token with its password, then send it as `Authorization: Bearer <token>`. It works for this album only and expires after 6 hours, or when the password changes.
- In a `PATCH`, a text `password` replaces the current one or makes a public album private. `null` makes the album public. A field left out keeps its value.
- Files are added all together or not at all. A file that is already in the album keeps its place.
- `file_count` and `files` leave out expired files.

### Deletions in the background

Deleting an account, or all its files, answers before the files are gone. The files leave the lists at once, then the server deletes them one by one. Until its turn, a file still opens and counts in `storage.used`. A deleted account no longer exists for the API, and its username can be used again.

## Uploads

| Route | Token | What it does |
|---|---|---|
| `POST /v1/uploads`, JSON | Session or API key | `name`, `size`, `visibility`, `duration`, `password` for a private file, and `remove_metadata`, `false` by default → `id`, `upload_token`, `part_size`, `part_count`, `parallel_parts`, `expires_at` |
| `POST /v1/uploads?duration=86400&remove_metadata=true`, form | Session or API key | Sends a whole file in one request, as a `multipart/form-data` body → the [file](#files) |
| `PUT /v1/uploads/{id}/parts/{number}` | Upload | Sends one part as raw bytes |
| `GET /v1/uploads/{id}` | Upload | To resume → `id`, `part_size`, `part_count`, `parts` (numbers of the received parts), `expires_at` |
| `POST /v1/uploads/{id}/complete` | Upload | Ends the upload, checks the type of the file and returns it, with its deletion link if it has one. It can answer `202` during a [scan](#antivirus) |
| `DELETE /v1/uploads/{id}` | Upload | Cancels the upload |

- `size` is at most 2^60 bytes, even for an account without a size limit.
- A form has the file in `file`, and before it `visibility`, `public` by default, and `password` for a private file. `file` comes last. Unknown fields are refused. `duration` and `remove_metadata` are in the query.
- A file is stored exactly as it was sent. With `remove_metadata` at `true`, the server removes the [metadata](features.md#metadata-of-images-videos-and-sounds) of an image, a video or a sound at the end of the upload.
- A form is enough for a file up to `part_size`. Send larger ones in parts: they can resume, and some proxies refuse large requests.
- `duration` is required in JSON, with `null` for a permanent file. With a form, it is left out for a permanent file.
- An API key can only upload. Every other route that needs a session refuses it.
- Parts are numbered from 1. They all have `part_size` bytes, except the last one, which has the rest. An empty file has one empty part.
- `Content-Length` is required and must be the exact size of the part. A part can be sent again until the upload is completed.
- The session or the API key is checked when the upload starts. The upload token is then enough until the end.

### Antivirus

On a site with an [antivirus](features.md#antivirus), the end of an upload can take minutes. `POST /v1/uploads/{id}/complete` waits for 20 seconds at most, then answers `202` while the scan goes on:

```json
{"data": {"scanning": true}}
```

Send the same request again at once, until it answers `201` with the file, or an error. It waits for the scan in progress and does not start another one. dxd keeps the verdict for 10 minutes. After that, the next request starts a new scan.

After `service_unavailable`, the upload still has its content: send the same request again later. After `file_infected`, the upload no longer exists.

A form has a single answer, which comes at the end of the scan. If a reverse proxy closes the request before, the upload is cancelled.

### ShareX

The site generates this config with the choices of the account. `duration` is left out for a permanent file, and `remove_metadata` for files stored exactly as they were sent. The files are always public. `Version` is the version of ShareX that the config is written for: ShareX refuses a config without it.

```json
{
  "Version": "17.0.0",
  "DestinationType": "ImageUploader, TextUploader, FileUploader",
  "RequestMethod": "POST",
  "RequestURL": "https://api.example.com/v1/uploads",
  "Parameters": {"duration": "86400", "remove_metadata": "true"},
  "Headers": {"Authorization": "Bearer <API key>"},
  "Body": "MultipartFormData",
  "FileFormName": "file",
  "URL": "{json:data.url}",
  "DeletionURL": "{json:data.deletion_url}",
  "ErrorMessage": "{json:error.detail}"
}
```

## Admin

Every route needs an admin account. Routes that change an account also need sudo mode. In a `PATCH`, the fields left out keep their value.

| Route | What it does |
|---|---|
| `GET`, `PATCH /v1/admin/settings` | Reads or changes the [settings](#settings) |
| `GET /v1/admin/accounts`, `GET /v1/admin/accounts/{id}` | Lists or reads accounts |
| `POST /v1/admin/accounts` | `username`, `password`, `role`, `storage_limit` → creates an account |
| `PATCH /v1/admin/accounts/{id}` | Changes `username`, `role` or `storage_limit` |
| `DELETE /v1/admin/accounts/{id}` | Deletes the account, then its files in the [background](#deletions-in-the-background) |
| `PUT`, `DELETE /v1/admin/accounts/{id}/block` | Blocks uploads with `until`, or allows them again |
| `PUT`, `DELETE /v1/admin/accounts/{id}/ban` | Bans with `until` and `delete_files`, or ends the ban. The files are deleted in the [background](#deletions-in-the-background) |
| `DELETE /v1/admin/accounts/{id}/files` | Deletes all files of the account in the [background](#deletions-in-the-background) |
| `POST /v1/admin/accounts/{id}/password-reset` | Creates a reset link |
| `DELETE /v1/admin/accounts/{id}/two-factor`, `/passkeys`, `/api-key` | Removes TOTP, passkeys or the API key |
| `GET`, `POST /v1/admin/invites`, `DELETE /v1/admin/invites/{id}` | Lists, creates (`count`, from 1 to 100) and cancels invites |
| `GET /v1/admin/files`, `DELETE /v1/admin/files/{id}` | Lists and deletes any file. With `account`, the ID of an account, lists only its files |
| `GET /v1/admin/albums`, `DELETE /v1/admin/albums/{id}` | Lists the albums of everyone and deletes any of them. With `account`, the ID of an account, lists only its albums |
| `GET`, `POST /v1/admin/ip-blocks`, `DELETE /v1/admin/ip-blocks/{id}` | Lists, creates (`range`, `until`) and removes blocks. `range` is an address or a range such as `192.0.2.0/24` |
| `GET /v1/admin/storages`, `PATCH /v1/admin/storages/{name}` | Lists storages, enables or disables one with `enabled` |
| `GET /v1/admin/pages` | Lists the pages, including the disabled ones |
| `PUT /v1/admin/pages/{name}` | `content` (100,000 bytes at most, without null characters), `enabled` → replaces a page |
| `GET /v1/admin/stats` | [Statistics](#statistics) |

`until` is required to block or ban. It is a date in the future, or `null` for a permanent block or ban.

| Object | Fields |
|---|---|
| Account | `id`, `username`, `role`, `two_factor`, `storage_used`, `storage_limit`, `blocked`, `banned`, `created_at` |
| File | The fields of a [file](#files), `storage`, `account` (`id`, `username`), `ip`. `account` is `null` for an anonymous file, `ip` is `null` for the others |
| Album | The fields of an [album](#albums), `account` (`id`, `username`) |
| New invite | `id`, `url`, `created_at`, `expires_at` |
| Listed invite | `id`, `created_at`, `expires_at` |
| Reset link | `url`, `created_at`, `expires_at` |
| IP block | `id`, `range`, `until`, `created_at` |
| Storage | `name`, `url_path`, `enabled`, `used`, `anonymous_used`, `disk_free`, `disk_total` |
| Page | `name`, `content`, `enabled`, `updated_at` |

- With a `null` `storage_limit`, a user has the default limit and an admin has no limit.
- `disk_free` and `disk_total` are `null` when the storage does not answer.
- The URL of an invite or a reset link is returned once. Only a hash of its code is stored.

### Settings

| Field | Values |
|---|---|
| `registration_mode` | `disabled`, `invite` or `open` |
| `anonymous_uploads`, `user_permanent_files` | `true` or `false` |
| `anonymous_max_duration` | From 86400 to 604800 |
| `user_max_duration`, `admin_max_duration` | From 86400 to 3153600000 |
| `anonymous_max_size`, `user_max_size`, `admin_max_size` | Bytes per file, or `null` |
| `total_storage`, `user_storage`, `anonymous_storage` | Bytes, or `null` |
| `anonymous_upload_limit` | Uploads per hour and IP address, from 1 to 1000000 |
| `blocked_types` | At most 500 extensions such as `exe`, or types such as `image/png` |

### Statistics

| Field | Content |
|---|---|
| `version` | Version of dxd |
| `storage` | `used`, `capacity`, `percentage`, `anonymous_used`, `total_limit`, `anonymous_limit`, `user_limit`, `storages` |
| `files` | `total`, `public`, `private`, `temporary`, `permanent`, and `categories` with one entry per category. Each one has `count` and `size` |
| `accounts` | `total`, `blocked`, `banned`, and `top`: the 10 accounts that use the most storage, with `id`, `username`, `storage_used` |
| `daily` | The last 30 days, with `day` (midnight UTC), `count` and `size` |

## Links

Links start with the address of the site. A code is in the fragment, which browsers do not send to the server, so it never reaches a log. The ID of an album is not a secret and is in the path.

| Link | Path | Where the code or the ID goes |
|---|---|---|
| Invite | `/register#<code>` | `POST /v1/auth/register` with `invite` |
| Password reset | `/reset#<code>` | `POST /v1/auth/password-reset` |
| Deletion | `/delete#<code>` | `POST /v1/deletions` |
| Album | `/album/<id>` | `GET /v1/albums/{id}` |

## File addresses

Paths are relative to the configured file address and the URL path of the storage.

| Route | What it does |
|---|---|
| `GET /{id}.{extension}` | Sends a public file |
| `GET /{id}.{extension}?token=...` | Sends a private file |
| `GET /{id}.{extension}?thumbnail=1` | Sends the thumbnail of a file, with `token` for a private one |

- Images, texts and PDF files are sent with `Content-Disposition: inline`, and [the other files](features.md#files-in-the-browser) with `attachment`. Add `download=1` to send any file as a download. Range requests are supported.
- Errors have the same [format](#responses-and-errors) as the ones of the API.
- A missing or expired file answers with `not_found`, and so does the thumbnail of a file that has none.
- A private file redirects to its [page](#private-files) when the address has no token. With an invalid or expired token, it answers with `file_token_invalid`.
- Texts are sent as `text/plain`, HTML, CSS and JavaScript too. Browsers then refuse to load them as the style or the script of a page.
- A file without an extension has no `.{extension}` in its address.

## Private files

Paths are relative to the configured address of the private files.

| Route | What it does |
|---|---|
| `GET /{id}` | Page of the site that shows the name, type and size of the file, asks for its password, then gives its links |

The page is the same for every ID, and says when the file does not exist. It reads the file with `GET /v1/files/{id}`, sends the password to `POST /v1/files/{id}/token`, and opens the `url` of the answer.

A download token works for one file and one IP address. It expires 5 minutes after its last use, and after 6 hours at most. It stops working when the password of the file is removed. To download from another machine, request the token from that machine. The `url` of the answer is the file address with the token, and `thumbnail_url` is the one of its thumbnail, or `null` when it is not ready. If the thumbnail becomes ready after the token was given, its address is the `url` of the answer followed by `&thumbnail=1`.

```bash
curl -X POST "https://api.example.com/v1/files/k2m9x4qd7a/token" \
  -H "Content-Type: application/json" -d '{"password": "<password>"}'

curl -o photo.png "https://files.example.com/k2m9x4qd7a.png?token=<token>"
```
