# File format

Every upload is stored as two objects, or three with a thumbnail. Downloads never query the database.

| Object | Example | Content | Rewritten |
|---|---|---|---|
| Meta | `k2m9x4qd7a.meta` | Header and metadata, 2,204 bytes | On rename, expiry change, password change or master key change |
| Content | `k2m9x4qd7a` | Encrypted chunks | Never |
| Thumbnail | `k2m9x4qd7a.thumb` | A small encrypted image | Never |

The meta and content objects are separate because some storages, such as S3, cannot change part of an object. A rename rewrites 2 KB, whatever the size of the file.

## File ID

An ID has 10 random lowercase letters and digits, unique across all storages. The URL path of a file tells the app which storage holds it.

## Header

The first 128 bytes of the meta object. Integers are big-endian.

| Offset | Size | Field | Value |
|---|---|---|---|
| 0 | 3 | `magic` | `DXD` |
| 3 | 1 | `version` | `1` |
| 4 | 1 | `visibility` | `0` public, `1` private |
| 5 | 3 | `reserved` | Zeros |
| 8 | 8 | `expires_at` | Unix time in seconds, `0` for permanent files |
| 16 | 4 | `master_key_id` | First 4 bytes of an HKDF-SHA256 of the master key, `dxd/v1/key-id` |
| 20 | 4 | `reserved` | Zeros |
| 24 | 16 | `password_salt` | Random for private files, zeros for public files |
| 40 | 12 | `wrap_nonce` | Random, renewed on every header write |
| 52 | 76 | `wrapped_key` | Encrypted file key and its tag |

Bytes 0 to 39 are readable but authenticated, together with the file ID. Editing them, or swapping two meta objects, makes decryption fail.

Example, for a public file that expires on January 3, 2027:

```text
00000000  44 58 44 01 00 00 00 00  00 00 00 00 6b 39 8f 80  |DXD.........k9..|
00000010  9c 41 e7 2b 00 00 00 00  00 00 00 00 00 00 00 00  |.A.+............|
00000020  00 00 00 00 00 00 00 00  5e d3 07 b8 62 f1 9a 3c  |........^...b..<|
00000030  e4 18 cd 76 a9 0f 83 d5  2e 91 fa 47 bc b0 1d e8  |...v.......G....|
```

## Metadata

A JSON object, padded with spaces to 2,048 bytes and encrypted with the metadata key. It is stored as a 12-byte random nonce, the ciphertext and a 16-byte tag. The file ID is authenticated with it. No password is needed, even for private files.

| Field | Example | Notes |
|---|---|---|
| `name` | `holiday photo.png` | 255 bytes at most |
| `extension` | `png` | Lowercase, without the dot, empty if none |
| `type` | `image/png` | Set during the upload |
| `size` | `100000` | Original size in bytes |
| `uploaded_at` | `1798329600` | Unix time in seconds |

The padding hides the length of the name.

## Content

Files are split into 64 KiB chunks (65,536 bytes), each encrypted with the content key.

| Part | Size |
|---|---|
| Nonce | 12 bytes, random |
| Ciphertext | Up to 65,536 bytes |
| Tag | 16 bytes |

- Each encryption draws a new nonce, including when a chunk is sent again.
- The chunk index and a final-chunk flag are authenticated. Missing, reordered or truncated chunks are detected.
- Chunk `i` starts at `i * 65564`, so chunks can be written in parallel and read from any position.
- An empty file has one empty chunk.
- Once the upload ends, content never changes. New content needs a new file key.

Example: a 100,000-byte file has 2 chunks and a content object of 100,056 bytes.

## Thumbnail

A JPEG or PNG image of at most 2 MiB, encrypted in one piece with the thumbnail key.

| Offset | Size | Field | Value |
|---|---|---|---|
| 0 | 3 | `magic` | `DXT` |
| 3 | 1 | `version` | `1` |
| 4 | 12 | `nonce` | Random |
| 16 | Size of the image | `ciphertext` | The encrypted image |
| End - 16 | 16 | `tag` | |

- The type of the image is in its own first bytes.
- The thumbnail key comes from the file key. A private file needs its password for its thumbnail too, and a password or master key change leaves the thumbnail as it is.
- The object only exists for the files that have a thumbnail.

## Keys

| Key | Source | Purpose |
|---|---|---|
| Master key | 32 random bytes, in the server config | Source of the wrap, metadata and database keys |
| Wrap key | HKDF-SHA256 of the master key, `dxd/v1/wrap` | Encrypts file keys |
| Metadata key | HKDF-SHA256 of the master key, `dxd/v1/metadata` | Encrypts metadata |
| Database key | HKDF-SHA256 of the master key, `dxd/v1/sqlite` | Encrypts the [SQLite database](#sqlite-database) |
| File key | 32 random bytes per file | Source of the content and thumbnail keys |
| Content key | HKDF-SHA256 of the file key, `dxd/v1/content` | Encrypts chunks |
| Thumbnail key | HKDF-SHA256 of the file key, `dxd/v1/thumbnail` | Encrypts the thumbnail |
| Password key | Argon2id of the password and salt | Private files only |

All encryption uses AES-256-GCM, except for the SQLite database. HKDF has no salt, and the text in the table is its `info`. Argon2id uses 64 MiB of memory, 3 passes and 4 lanes.

- **Public files:** the file key is padded with zeros to 60 bytes, then encrypted with the wrap key.
- **Private files:** the file key is encrypted with the password key, which gives 60 bytes (nonce, key, tag), then encrypted again with the wrap key.

Each encryption authenticates the following data with its ciphertext.

| Encrypted | Authenticated data |
|---|---|
| File key in the header | Bytes 0 to 39 of the header, then the file ID |
| File key of a private file, with the password key | None |
| File key in the database, during an upload and until the thumbnail is made | `upload/`, then the file ID |
| Metadata | The file ID |
| Chunk | Its index as 8 big-endian bytes, then one byte: `1` for the last chunk, `0` otherwise |
| Thumbnail | Bytes 0 to 3 of its object, then the file ID |

## Upload

1. Choose a storage, then generate the file ID and file key.
2. Encrypt each chunk as it arrives and write it at its position in a temporary object. dxd never writes plain content to the disk. Record a part as received once its chunks are on the disk.
3. Once all parts are there, if the uploader asked for it, remove the metadata of an image, a video or a sound: decrypt the chunks that have some, change them in memory and write them again with a new nonce. Then finish the content object. From then on, it refuses every write. Check the file type after this step. With an [antivirus](features.md#antivirus), then decrypt the content in memory and send it to clamd, which keeps a plain copy on the disk during the scan.
4. Write the meta object with an expiry date in the past. It keeps the file key, and downloads still answer that the file does not exist.
5. Save the file in the database.
6. Replace the meta object with the one that has the real dates. If this step fails, the background work does it later.
7. For an image, a video or a sound that can have a thumbnail, make it in the background. Decrypt the content in memory, and write the thumbnail object.

During the upload, the file key is kept in the database, encrypted with the wrap key, so the upload can resume. When the file can have a thumbnail, the key stays there until the end of that work. For a private file, the version encrypted with the password is prepared at the start, and the password is not kept.

## Download

1. Find the storage from the URL path and read the meta object. If it does not exist, return 404.
2. Decrypt the wrap layer, which also authenticates the header. If the file has expired, return 404.
3. Decrypt the metadata. If the URL extension does not match, return 404.
4. If the file is private, check the download token, which only works with the current salt, and take the file key from it. Without a valid token, send nothing of the content.
5. Decrypt and send the requested chunks one by one.

## Changes and deletion

| Change | Rewrites | Requires |
|---|---|---|
| Rename | Metadata | Master key |
| Expiry | Header | Master key |
| Password added | Header | Master key |
| Password removed | Header | Master key and password |
| Master key | Header and metadata | Old and new master keys |

A password only changes how the file key is encrypted: the file key and the content stay the same. Each password has a new salt.

The meta object is replaced in one operation, so a crash leaves either the old or the new version. Deletion removes the meta object first, then the content, then the thumbnail. A thumbnail is only written while the content exists, so none is left after a deletion.

## SQLite database

The [`vfs/xts`](https://pkg.go.dev/modernc.org/sqlite/vfs/xts) module of `modernc.org/sqlite` encrypts the file and its journal with AES-256 in XTS mode, in its format 1. It gives the protection of an encrypted disk:

- Without the key, only the size of the file and the times of its changes are visible.
- Two copies of the file show which blocks of 16 bytes changed between them.
- A change made to the file from outside is not detected, and can damage the database.

## Limits

- Losing the master key makes every file and the SQLite database unreadable.
- Losing the password of a private file makes its content unreadable, even for admins. They can still delete it.
- Stolen files alone expose IDs, sizes, expiry dates and visibility. A stolen Postgres database also exposes file names, usernames and the IP addresses of anonymous uploads. So does a stolen SQLite database, with the master key. The [disk encryption](installation.md#disk-encryption) section explains how to protect the key and Postgres.
- Anyone with the files and the master key can decrypt public files.
- A password does not protect the copies of the meta object made while the file was public. With the master key, they still open the content.
- Someone who controls the running server can read public files, and private files when their password is entered.
- Until its upload ends and its thumbnail is made, the key of a private file is protected by the master key only.

## Versions

Any change to the layout, algorithms or parameters gets a new version number. The app must keep reading older versions.
