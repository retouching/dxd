<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/changelog-night.png">
    <img src=".github/assets/changelog-day.png" width="760" alt="Changelog">
  </picture>
</h1>

Every change that people who use or host dxd can notice is listed here. The format is the one of [Keep a Changelog](https://keepachangelog.com/en/2.0.0/), and version numbers follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.1.1] - 2026-12-30

### Fixed

- The config for ShareX has a `Version`. ShareX 22.5.0 refuses a config without one: download the config again.

## [2.1.0] - 2026-12-30

### Added

- A Docker image for each version, `ghcr.io/retouching/dxd`, for x86-64. It has ffmpeg.
- The service of ClamAV in `compose.yaml`. `COMPOSE_PROFILES=clamav` in the `.env` file turns it on.
- A "Log out" button in the links of the site, below the pages outside of the panel.

### Changed

- `compose.yaml` uses the published image in the place of one built on the server.
- The `ffmpeg` target of the `Dockerfile` has ffmpeg 9.1 in the place of 8.1.
- The site links to the page that creates an account when registration needs an invite, not only when it is open to everyone.
- This page has a field for the code of an invite. The link of the invite fills it in.

### Fixed

- The window that creates an album opens at once. It waited for the list of albums, and never opened when this list did not load.

## [2.0.0] - 2026-12-28

The first version written in Go. It replaces dxd.moe, the Python app, and does not read its files.

### Added

- A site to upload files without an account and to open deletion links. The program holds it.
- A login page with a password, a TOTP or recovery code, or a passkey. Files sent after a login belong to the account.
- A page to create an account, which opens the links of invites.
- A page to choose a new password, which opens the reset links of admins.
- A panel for people who are logged in, to search, rename, protect and delete their files, and to sort them in albums. Each page and each window has its own link.
- A page to change the password, two-factor login, the passkeys and the API key of the account, and to delete its files or the account.
- Pages for admins, to see the numbers of the site, to create, edit, block, ban and delete accounts, to see and delete the files and the albums of everyone or of one account, to create invites, to block addresses, to turn storages on and off, to write the FAQ, Privacy and Terms pages, and to change the settings of the site.
- A page that opens the links of albums and shows the thumbnails of their files.
- Uploads in one request, or in parallel parts that can resume for 24 hours by default.
- Encryption of each file with its own key, with AES-256-GCM.
- Encryption of the SQLite database with a key that comes from the master key. `dxd migrate up` encrypts the database of an earlier build.
- Short direct links for public files, and a page that asks for the password of private ones.
- Images, texts and PDF files open in the browser. The other files are downloaded.
- A duration for each file, or none if admins allow permanent files.
- Secret deletion links for uploads made without an account or with ShareX.
- Removal of the metadata of images, videos and audio files, if the uploader asks for it.
- Encrypted thumbnails of images. With ffmpeg, also of videos, audio files, HEIC and AVIF images.
- Albums, public or with a password.
- Accounts with a password, TOTP, recovery codes and passkeys. Registration can be closed, by invite or open.
- An API key for each account, to send files from other programs. The site shows it at any time and can replace it.
- A config for ShareX, which holds the API key of the account and creates it if there is none.
- A page for everyone that explains how a program sends files with an API key, with examples for curl, JavaScript and Python.
- Search by name in files, albums and accounts.
- Limits for storage, file sizes, durations and requests.
- Blocks and bans for accounts, and blocked IP addresses for uploads without an account.
- FAQ, Privacy and Terms pages that admins can edit, and statistics about the site.
- An optional captcha, Cloudflare Turnstile or hCaptcha, for logins, registrations and password resets, and every 10 uploads without an account.
- An optional antivirus, ClamAV, which reads the files of a range of sizes before their link works.
- Several local storages, SQLite or Postgres, and a cache in memory or in Redis.
- Programs for Linux and Windows, and a Dockerfile.
- A Windows service, which `dxd service install` creates. It starts with Windows, and its log is in the Event Viewer.

[Unreleased]: https://github.com/retouching/dxd/compare/v2.1.1...master
[2.1.1]: https://github.com/retouching/dxd/releases/tag/v2.1.1
[2.1.0]: https://github.com/retouching/dxd/releases/tag/v2.1.0
[2.0.0]: https://github.com/retouching/dxd/releases/tag/v2.0.0
