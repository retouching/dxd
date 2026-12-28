<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-night.gif">
    <img src=".github/assets/banner-day.gif" width="760" alt="dxd">
  </picture>
</p>

<p align="center"><b>Kawaii encrypted file hosting~</b></p>

<p align="center">
  A self-hosted file host, similar to pomf.<br>
  Each upload gets a short direct link, and stored files are encrypted.
</p>

<p align="center">
  <a href="#install"><img src=".github/assets/button-install.png" height="40" alt="Install"></a>
  <a href="#docs"><img src=".github/assets/button-docs.png" height="40" alt="Docs"></a>
  <a href="docs/api.md"><img src=".github/assets/button-api.png" height="40" alt="API"></a>
  <a href="CHANGELOG.md"><img src=".github/assets/button-changelog.png" height="40" alt="Changelog"></a>
</p>

<p align="center">
  <img src=".github/assets/screens.webp" width="830" alt="The site on three devices: the list of files of an account on a laptop, an album with its thumbnails on a tablet, and an upload at 42% on a phone">
</p>

<a name="features"></a>

<h2>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/features-night.png">
    <img src=".github/assets/features-day.png" width="360" alt="Features">
  </picture>
</h2>

<table>
  <tr>
    <td width="131"><img src=".github/assets/rias.png" width="131" alt=""></td>
    <td><b>Short links</b><br>The link of a public file opens the file itself. Uploaders choose how long it stays online. Without an account, a secret link deletes it earlier.</td>
  </tr>
  <tr>
    <td width="131"><img src=".github/assets/akeno.png" width="131" alt=""></td>
    <td><b>Encryption</b><br>Each file has its own key, and AES-256-GCM encrypts it before it reaches the disk. A private file also needs its password.</td>
  </tr>
  <tr>
    <td width="131"><img src=".github/assets/asia.png" width="131" alt=""></td>
    <td><b>Metadata removal</b><br>If the uploader asks for it, the server removes the location, dates, device and author from images, videos and audio files. It does not encode them again.</td>
  </tr>
  <tr>
    <td width="131"><img src=".github/assets/koneko.png" width="131" alt=""></td>
    <td><b>Albums and thumbnails</b><br>An album puts images, videos and audio files behind one link, with or without a password. Thumbnails are encrypted like their files.</td>
  </tr>
  <tr>
    <td width="131"><img src=".github/assets/xenovia.png" width="131" alt=""></td>
    <td><b>Accounts and limits</b><br>Registration is closed, by invite or open. Accounts can use TOTP and passkeys. Admins limit sizes, durations and storage, and ban accounts.</td>
  </tr>
  <tr>
    <td width="131"><img src=".github/assets/irina.png" width="131" alt=""></td>
    <td><b>ShareX and API</b><br>Each account can create a ShareX config with its own key. The JSON API is documented, for other programs.</td>
  </tr>
</table>

[All the features](docs/features.md)

<a name="install"></a>

<h2>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/install-night.png">
    <img src=".github/assets/install-day.png" width="312" alt="Install">
  </picture>
</h2>

dxd is one program, for Linux and Windows. SQLite is enough for one process. Several processes need Postgres and Redis.

| Guide | How dxd runs |
|---|---|
| [Linux](docs/installation.md#linux) | A systemd service |
| [Windows](docs/installation.md#windows) | A Windows service |
| [Docker](docs/installation.md#docker) | A container |
| [Docker with Ansible](docs/installation.md#docker-with-ansible) | A container, with the master key kept off the disk of the server |

To run it from its source code, install Go 1.27.5 or later, Node.js 24 or later and [pnpm](https://pnpm.io/installation). The commands are the same on Linux and on Windows, in PowerShell:

```bash
git clone https://github.com/retouching/dxd.git
cd dxd
pnpm -C web install
pnpm -C web build
cp dxd.example.toml dxd.toml
go run ./cmd/dxd keys generate   # copy the keys into dxd.toml
go run ./cmd/dxd migrate up
go run ./cmd/dxd root create     # asks for a password and a TOTP code
go run ./cmd/dxd serve
```

The site is then on `http://localhost:8080`.

<a name="docs"></a>

<h2>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/docs-night.png">
    <img src=".github/assets/docs-day.png" width="252" alt="Docs">
  </picture>
</h2>

| Page | Content |
|---|---|
| [Features](docs/features.md) | What each account can do, private files, albums, limits |
| [Installation](docs/installation.md) | Install, reverse proxy, updates and backups |
| [Configuration](docs/configuration.md) | Every setting of `dxd.toml` |
| [API](docs/api.md) | Routes, errors and downloads |
| [Architecture](docs/architecture.md) | Packages, storage, database and cache |
| [File format](docs/file-format.md) | How files are encrypted on the disk |
| [Development](docs/development.md) | Run it, test it and release it |
| [Changelog](CHANGELOG.md) | What changed in each version |

<a name="license"></a>

<h2>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/license-night.png">
    <img src=".github/assets/license-day.png" width="320" alt="License">
  </picture>
</h2>

dxd is under the [GNU AGPL v3](LICENSE). Its site also contains parts made from other projects:

| Part | Made from | License |
|---|---|---|
| Pixel fonts, letters of the ring and of the magic circle | [DejaVu Sans](https://github.com/dejavu-fonts/dejavu-fonts) | [Bitstream Vera and Arev](https://github.com/dejavu-fonts/dejavu-fonts/blob/master/LICENSE) |
| Title font, icon | [Jacquard 24](https://github.com/scfried/soft-type-jacquard) | [SIL OFL 1.1](https://openfontlicense.org) |
| Base styles | [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) | [MIT](https://github.com/tailwindlabs/tailwindcss/blob/main/LICENSE) |
| JavaScript | [React](https://github.com/react/react) | [MIT](https://github.com/react/react/blob/main/LICENSE) |
| JavaScript | [TanStack Router](https://github.com/TanStack/router) | [MIT](https://github.com/TanStack/router/blob/main/LICENSE) |
| JavaScript | [TanStack Store](https://github.com/TanStack/store) | [MIT](https://github.com/TanStack/store/blob/main/LICENSE) |
