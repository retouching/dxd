# Features

dxd is a self-hosted file host, similar to pomf. Each upload gets a short direct link, and stored files are encrypted.

## Accounts

| | Anonymous | User | Admin |
|---|---|---|---|
| Upload | If enabled | Yes | Yes |
| Temporary files | 1 to 7 days | From 1 day | From 1 day |
| Permanent files | No | If enabled | Yes |
| Private files | Yes | Yes | Yes |
| Default max file size | 250 MB | 5 GB | No limit |
| List own files, search them by name | No | Yes | Yes |
| Rename own files | No | Yes | Yes |
| Add or remove the password of own files | No | Yes | Yes |
| Delete own files | Secret link | One or all | One or all |
| [Albums](#albums) | No | Yes | Yes |
| [API key](#api-key-and-sharex), ShareX | No | Yes | Yes |
| TOTP | No | Optional | Required |
| Manage the site | No | No | Yes |

Users can delete their own account. It closes at once, its albums are deleted, and its username is free again.

The files of a deleted account, and all the files of an account when their owner or an admin deletes them together, leave the lists at once. The server then deletes them in the background, and their links stop working one after the other. If it stops before the end, it continues after its next start. The space is free once each file is deleted.

The root account has admin rights. It is created and edited from the CLI only, including its TOTP, and has no passkey. The site cannot edit, block, ban or delete it.

## New site

A new site starts with these settings. Admins can change them.

| Setting | Value |
|---|---|
| Registration | Disabled |
| Anonymous uploads | Off |
| Permanent files for users | On |
| Maximum duration | 7 days for anonymous uploads, 1 year for users and admins |
| Maximum file size | 250 MB for anonymous uploads, 5 GB for users, no limit for admins |
| Storage limits | None |
| Anonymous uploads per IP address | 30 per hour |
| Blocked types | Programs, installers and scripts for Windows, such as `exe`, `msi`, `bat` and `ps1`, Java archives, and programs for Linux and macOS |
| FAQ, Privacy and Terms pages | Empty and disabled |

## Registration

- Admins choose a mode: disabled, invite only or open.
- Only admins create invites, one or several at a time. Each one is valid for one registration and expires after 15 days. Admins can cancel it earlier.
- The site links to the page that creates an account, unless registration is disabled. With an invite only, this page asks for the code of the invite. The link of the invite opens this page and fills in the code.
- Admins can create accounts by hand in every mode.

## Login and sessions

- Accounts use a username and a password, without an email address.
- TOTP comes with 10 single-use recovery codes. Its setup expires if no code confirms it within 5 minutes.
- Passkeys are optional, up to 20 per account. A passkey login needs no password or TOTP code.
- Account sessions renew every 15 minutes. After 7 days, people must log in again.
- People can log out from the panel, or from the links at the bottom of the other pages. A page with these links stays open, without the account. The home page also stops the uploads that still run, and clears its list.
- Anonymous sessions last 5 minutes and are replaced, not renewed. The site opens one by itself for an upload without an account, a login, a registration or a password reset.
- The server config can add a [captcha](#captcha) to logins, registrations and password resets.
- Sensitive actions need sudo mode: a TOTP code if enabled, otherwise the password. It lasts 10 minutes. It covers changes to passwords, TOTP, passkeys and API keys, account deletion, the deletion of all files, and account management by admins.

## Captcha

The server config can add a [captcha](configuration.md#captcha), Cloudflare Turnstile or hCaptcha.

| Action | Captcha |
|---|---|
| Anonymous upload | Before the first one, then every 10 uploads. The server config changes this number |
| Login, registration, password reset | One, valid for 5 minutes at most. A wrong password does not ask for another one |
| Upload with an account or with ShareX, download, private file, album | None |

- Anonymous uploads are counted per IP address. The ones that a captcha allows expire after 24 hours.
- An upload that is refused for its size, its duration or its type does not count.

## Uploads

- Uploaders choose public or private, and how long the file stays online, from 1 day up to the maximum for their account type. The maximum for anonymous uploads cannot go over 7 days. Accounts can [change the visibility](#private-files) later.
- A file can be sent in one request, or in parallel parts for large ones. Part size is configurable from 8 to 100 MiB (default 16), with 4 parts at a time by default. An interrupted upload in parts can resume for 24 hours by default.
- A new maximum duration only applies to new uploads.
- If admins turn off permanent files for users, existing ones get the current maximum duration, counted from the change.
- Renaming keeps the link, extension and type. The new name cannot have a blocked extension, because browsers save the file under this name.
- The file type comes from the content, or from the extension when the content is ambiguous. Both are checked against the list of blocked types, which admins can edit.
- Expired files are deleted. Their link answers with a 404.

## Antivirus

The server config can add an [antivirus](configuration.md#clamav), ClamAV, for the files of a range of sizes.

- It reads each file at the end of the upload, before the link works, whoever sends it and with any visibility. The site shows that the check is in progress.
- A file with a threat is refused and deleted. The log has the name of the threat and the IDs of the file and of the account, not the name of the file.
- During the scan, ClamAV keeps a copy of the file on the server, without the encryption of dxd. It deletes this copy at the end.
- A file outside the range is accepted without a scan.
- A file is scanned once. The ones sent before the antivirus was added are not, and a new signature does not lead to another scan.
- When the antivirus does not answer, the files of the range are refused until it does.

## Files in the browser

The link of a file shows it in the browser, or downloads it.

| Files | Link |
|---|---|
| JPEG, PNG, GIF, WebP, AVIF, BMP, SVG and ICO images | Shown |
| Texts: TXT, Markdown, CSV, JSON, YAML, XML, HTML, subtitles, source code and others | Shown, as plain text |
| PDF files | Shown |
| Videos, sounds, other images such as HEIC, and everything else | Downloaded |

## Metadata of images, videos and sounds

- By default, a file is stored exactly as it was sent, with all its metadata.
- Uploaders can ask the server to remove what tells about the person who made the file: place, dates, device, account, comments, and every field that it does not know. The server does so once it has the whole file, before the link works.
- An image then keeps its orientation and its colors only. It loses anything that follows the end of the picture, such as the short video of a motion photo.
- A video or a sound then keeps its rotation, title, artist, album, genre, date, cover, lyrics, volume, chapters and the names of its tracks. A date with a time keeps its year only. A cover loses its own metadata.
- In a video, the server also empties the tracks of measures, such as the position of a camera over time, and removes the fields that phones and cameras write under their own names.
- The size stays the same. The pictures and the sound are not encoded again.

| Kind | Formats |
|---|---|
| Images | JPEG, PNG, GIF, WebP, HEIC, AVIF |
| Videos | MP4, MOV, MKV, WebM, AVI |
| Sounds | MP3, M4A, AAC, FLAC, Ogg, Opus, WAV |

Files in other formats keep their metadata.

## Thumbnails

- The server makes a small image of these files, in the background, once they are online. Its longest side has 512 pixels at most.

| Files | Thumbnail | Needs [ffmpeg](configuration.md#thumbnails) |
|---|---|---|
| JPEG, PNG, GIF, WebP and BMP images | The image | No |
| HEIC and AVIF images | The main image of the file | Yes |
| MP4, MOV, 3GP, WebM, MKV, AVI, MPEG, TS, FLV, WMV and Ogg videos | One of the 50 frames that follow the first second, or of the first ones when the video is shorter | Yes |
| MP3, FLAC, M4A and Ogg sounds | Their cover, if they have one | Yes |

- A thumbnail has no metadata, even when its file keeps them. It shows the image upright. An animation gives its first frame.
- A thumbnail is encrypted like its file. The one of a private file needs its password too.
- It leaves with its file, and does not count in the storage limits.
- A file that cannot be read has no thumbnail.
- A JPEG, PNG, GIF, WebP or BMP image has none if it needs more than 300 MiB of memory: about 200 megapixels for a JPEG photo, 50 for a PNG, and 40 for a progressive JPEG or a WebP. A HEIC photo has none above about 100 megapixels. A video has none above 67 megapixels per frame, which is twice 8K.
- A file sent before ffmpeg was set up gets no thumbnail later.

## Private files

- They need a password of at least 8 characters.
- Their link starts with an [address of its own](configuration.md#addresses). It opens a page that shows the name, type and size of the file and asks for the password. The page then gives a link to download the file, and another one to open it if the browser shows it.
- The account that sent a file can add a password to a public file, which makes it private, or remove the password of a private one, which makes it public. The link changes. The public link of a file that became private leads to its page, and the page of a file that became public gives its public link.
- Removing a password needs this password. Admins cannot do it for someone else. To change a password, remove it and add another one.
- The visibility of an anonymous upload cannot change.
- The right password gives a download token for this file and this IP address. It works in a browser, with curl or with any other client.
- The token expires 5 minutes after its last use, and after 6 hours at most. It also stops working when the password is removed.
- Requests for a download token and wrong passwords are [limited](#request-limits) per IP address.
- The password protects the content only. Anyone with the link can see the name, type, size and dates.

## Albums

- An album groups images, videos and audio files of the account that creates it. Files of another type and files of other people are refused.
- An account can have 1,000 albums, and an album 1,000 files. A file can be in several albums.
- Anyone with the link of a public album can open it.
- A private album needs a password of at least 8 characters. The right password gives a token for this album, valid for 6 hours.
- The owner sees their albums without a password. They can change the password or remove it, which makes the album public, without the current one. A token given for the previous password stops working.
- The password of an album protects its list of files only. A public file still opens with its own link.
- A private file can be in any album. The album shows its name and size, and the file still needs its own password.
- Files stay in the order they were added. New ones go to the end.
- Deleting an album, or removing a file from it, keeps the files. A file that expires or is deleted leaves its albums.
- An album has no expiry date. It stays when it is empty.
- The site has no public list of albums, and an album does not show who created it.

## API key and ShareX

Users and admins have one API key per account, which they or an admin can revoke. ShareX and other programs upload files with it, and it can do nothing else. The site shows the key to its owner at any time, and replaces it with a new one if they ask. The old key then stops working.

The site has a page for everyone that explains how a program sends files with the key: the request with examples for curl, JavaScript and Python, the options, the answer and the errors. It also explains each step of an upload in parts, with a program in JavaScript and in Python. The links of the home page lead to it with "API".

The site also gives a ShareX config that holds the key, with the chosen duration, and with or without the removal of the [metadata](#metadata-of-images-videos-and-sounds). The first config creates the key of an account that has none, and a config can also come with a new key. ShareX uploads are always public.

## Secret deletion links

An upload with an anonymous session or an API key, such as a ShareX upload, returns a secret deletion link. It opens a page with a confirmation button, so a program that follows the link does not delete the file.

## Request limits

| Action | Limit | Counted per |
|---|---|---|
| Failed logins and wrong TOTP codes | 10 in 15 minutes | Account and IP address |
| Failed logins on all accounts | 50 in 15 minutes | IP address |
| Wrong passwords of files and albums, together | 10, then blocked for 15 minutes | IP address |
| Requests for a download or album token, with a right or wrong password, and passwords set on a file or an album, or removed from a file | 60 per minute | IP address |
| Registrations and password resets | 10 per hour | IP address |
| Anonymous sessions | 60 per hour | IP address |
| Captchas, right or wrong | 60 per hour | IP address |
| Anonymous uploads | 30 per hour, admins can change it | IP address |
| Other API requests | 300 per minute | Account, or IP address without an account |

- Public file downloads and the parts of an upload have no request limit.
- IPv6 addresses are counted per `/64` block.
- An anonymous upload that is refused for its size, its duration or its type, or that needs a captcha, does not count.

## Storages

- Several storages can be connected, of the same type or not. Local disks, including external ones, come first. S3 is planned.
- Storages are declared in the server config, each with its own URL path. Admins can only enable or disable them from the site.
- New uploads go to the first enabled storage with enough space, in config order. The unfinished uploads of every storage on the same disk reserve their space.
- A disabled storage gets no new uploads, but its files stay available.

## Storage limits

- Admins can set a total limit, a limit per user, both or neither. The per-user limit has a default value and can be changed for one account.
- Anonymous uploads share their own limit.
- Limits count the original size of files. Encryption adds less than 0.1% on the disk, and 2 KB per file.
- When a limit is reached, new uploads are refused. No file is deleted to make room.

## Moderation

- **Block:** the account can log in but cannot upload.
- **Ban:** the account cannot log in. Its files stay online unless the admin chooses to delete them.
- Blocks and bans are permanent or timed. They apply at once and cancel uploads in progress.
- **Flush:** delete all files of an account, in the background. Its albums stay, empty.
- Admins can search accounts, files and albums by name, and list the files or the albums of one account.
- Admins can list the albums of everyone, with their owner, and delete any of them. They cannot open a private album without its password.
- Admins can delete any file, and edit or delete any account except root.
- Admins can create a single-use password reset link, valid for 24 hours. It does not turn off TOTP. Admins can turn off TOTP and remove passkeys separately.
- Admins can block an IP address or range, permanently or for a set time. This only stops anonymous uploads.
- IP addresses are stored for anonymous uploads only, and erased with the file. Blocked addresses are kept until the block ends.

## Pages

Admins can edit, enable or disable the FAQ, Privacy and Terms pages. The site shows their text at `/faq`, `/privacy` and `/terms`: an empty line starts a paragraph, a line that starts with `#` is a title, a line that starts with `-` is an item of a list, and web and e-mail addresses become links. HTML stays plain text. A contact address for reports can go there: the site has no report form.

## Statistics

- **App:** version.
- **Storage:** total size and percentage, share used by anonymous uploads, usage of each storage and each limit.
- **Files:** count and size, by category (image, video, audio, document, other), by visibility, and temporary or permanent.
- **Accounts:** total, blocked, banned, and those using the most storage.
- **Activity:** uploads per day over the last 30 days, including deleted files.

Statistics are refreshed every minute. The storage percentage is based on the total limit, or on the disk size when no limit is set. A disk with several storages counts once. Each subvolume of btrfs counts as a disk.
