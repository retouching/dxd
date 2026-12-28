# Installation

| Method | Best for | After a reboot |
|---|---|---|
| [Binary](#binary) | A single Linux server without Docker | Starts automatically |
| [Docker](#docker) | Most installs | Starts automatically |
| [Docker with Ansible](#docker-with-ansible) | Keeping the master key off the server's disk | Run the playbook again |
| [Windows](#windows) | A Windows machine | Run `dxd serve` again |

Every method needs HTTPS and a [reverse proxy](#reverse-proxy). The settings are described in [configuration](configuration.md).

## Binary

1. Download `dxd.<version>.Linux.x86_64` from the [latest release](https://github.com/retouching/dxd.moe/releases/latest) and install it.

   ```bash
   sudo install -m 0755 dxd.*.Linux.x86_64 /usr/local/bin/dxd
   ```

   For another processor, build it with Go 1.27.5 or later, Node.js 24 or later and [pnpm](https://pnpm.io/installation). The site comes first, because the program holds it.

   ```bash
   git clone https://github.com/retouching/dxd.moe.git
   cd dxd.moe
   (cd web && pnpm install --frozen-lockfile && pnpm build)
   CGO_ENABLED=0 go build ./cmd/dxd
   sudo install -m 0755 dxd /usr/local/bin/dxd
   ```

2. Create the user and the folders.

   ```bash
   sudo useradd --system --home-dir /var/lib/dxd dxd
   sudo install -d -o dxd -g dxd -m 0700 /etc/dxd /var/lib/dxd
   ```

3. Run `dxd keys generate`, write `/etc/dxd/dxd.toml` with these keys, and let only `dxd` read it.

   ```bash
   sudo chown dxd:dxd /etc/dxd/dxd.toml
   sudo chmod 0400 /etc/dxd/dxd.toml
   ```

4. Create the tables and the [root account](#root-account).

   ```bash
   sudo -u dxd /usr/local/bin/dxd migrate up --config /etc/dxd/dxd.toml
   sudo -u dxd /usr/local/bin/dxd root create --config /etc/dxd/dxd.toml
   ```

5. Create `/etc/systemd/system/dxd.service`. Add the path of every other storage to `ReadWritePaths`.

   ```ini
   [Unit]
   Description=dxd file host
   Wants=network-online.target
   After=network-online.target

   [Service]
   Type=exec
   User=dxd
   ExecStart=/usr/local/bin/dxd serve --config /etc/dxd/dxd.toml
   Restart=on-failure
   NoNewPrivileges=yes
   PrivateTmp=yes
   ProtectSystem=strict
   ReadWritePaths=/var/lib/dxd

   [Install]
   WantedBy=multi-user.target
   ```

6. Start the service.

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable --now dxd
   ```

## Docker

1. Get the source code.

   ```bash
   git clone https://github.com/retouching/dxd.moe.git
   cd dxd.moe
   ```

2. Check `compose.yaml`. Add a volume for every other storage.

   ```yaml
   services:
     dxd:
       image: dxd
       build: .
       command: ["serve"]
       working_dir: /etc/dxd
       user: "10001:10001"
       restart: unless-stopped
       read_only: true
       cap_drop: ["ALL"]
       security_opt: ["no-new-privileges:true"]
       environment:
         DXD_SERVER_LISTEN: "0.0.0.0:8080"
       ports:
         - "127.0.0.1:8080:8080"
       volumes:
         - type: bind
           source: ./dxd.toml
           target: /etc/dxd/dxd.toml
           read_only: true
           bind:
             create_host_path: false
         - type: bind
           source: ./data
           target: /var/lib/dxd
       healthcheck:
         test: ["CMD", "/dxd", "healthcheck"]
   ```

3. Build the image and create the keys.

   ```bash
   docker compose build
   docker run --rm dxd keys generate
   ```

4. Write `dxd.toml` with these keys. Set `trusted_proxies` to the address the container sees for the proxy, usually the gateway of the Docker network.

5. Set the permissions. The container runs as user `10001`.

   ```bash
   sudo install -d -o 10001 -g 10001 -m 0700 data
   sudo chown 10001:10001 dxd.toml
   sudo chmod 0400 dxd.toml
   ```

6. Create the tables and the [root account](#root-account), then start dxd.

   ```bash
   docker compose run --rm dxd migrate up
   docker compose run --rm dxd root create
   docker compose up -d
   ```

### Postgres and Redis

A single process works with SQLite and the cache in memory. Postgres and Redis are only needed to run [several processes](architecture.md#several-processes), which need both. With a `local` storage, all processes must be on the same machine.

1. Add these services to `compose.yaml`, and this `depends_on` to the `dxd` service.

   ```yaml
   services:
     dxd:
       depends_on:
         postgres:
           condition: service_healthy
         redis:
           condition: service_healthy

     postgres:
       image: postgres:19
       restart: unless-stopped
       environment:
         POSTGRES_USER: dxd
         POSTGRES_PASSWORD: "<password>"
       volumes:
         - postgres:/var/lib/postgresql
       healthcheck:
         test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "dxd"]

     redis:
       image: redis:8
       restart: unless-stopped
       healthcheck:
         test: ["CMD", "redis-cli", "ping"]

   volumes:
     postgres:
   ```

2. Set their addresses in `dxd.toml`. Neither has a published port, so only the containers of this Compose project can reach them.

   ```toml
   [database]
   url = "postgres://dxd:<password>@postgres:5432/dxd"

   [cache]
   url = "redis://redis:6379/0"
   ```

3. Create the tables and the root account in this database, as in step 6 above. dxd does not copy the content of an SQLite database to Postgres.

### ffmpeg in Docker

The default image does not have ffmpeg. The `ffmpeg` target of the `Dockerfile` adds the one of Alpine Linux.

1. In `compose.yaml`, replace `build: .`.

   ```yaml
   build:
     context: .
     target: ffmpeg
   ```

2. In `dxd.toml`, set the path.

   ```toml
   [thumbnails]
   ffmpeg = "/usr/bin/ffmpeg"
   ```

3. Build the image and start dxd again.

   ```bash
   docker compose build
   docker compose up -d
   ```

### ClamAV in Docker

1. Add this service and its volume to `compose.yaml`. Its three sizes and `max_size` go together, as the [configuration page](configuration.md#clamav) explains.

   ```yaml
   services:
     clamav:
       image: clamav/clamav:1.5_base
       restart: unless-stopped
       environment:
         CLAMD_CONF_StreamMaxLength: "500M"
         CLAMD_CONF_MaxFileSize: "500M"
         CLAMD_CONF_MaxScanSize: "1000M"
         CLAMD_CONF_AlertExceedsMax: "yes"
       volumes:
         - clamav:/var/lib/clamav

   volumes:
     clamav:
   ```

2. Set its address in `dxd.toml`. The service has no published port, so only the containers of this Compose project can reach it.

   ```toml
   [clamav]
   url = "tcp://clamav:3310"
   min_size = 0
   max_size = 500
   ```

3. Start both services. The first start of ClamAV downloads its signatures, and dxd refuses the files to scan until the end.

   ```bash
   docker compose up -d
   ```

clamd writes a plain copy of each file in the `/tmp` of its container during the scan, so on the disk of Docker. [Encrypt the disk](#disk-encryption) that has these copies.

clamd deletes each copy at the end of the scan. If the container is killed during a scan, the copy stays until the container is replaced:

```bash
docker compose up -d --force-recreate clamav
```

## Docker with Ansible

The config file, master key included, is encrypted with Ansible Vault on the admin's machine. On the server it only exists in `/run`, which is in memory.

A stolen disk or a full server backup cannot decrypt the files. The database, and the copies that [ClamAV](#clamav-in-docker) makes during its scans, still need an [encrypted disk](#disk-encryption). This setup does not protect against someone with root access while the server runs.

### Prepare the server

1. Turn swap off. Memory could otherwise be written to disk.
2. Clone the repository into `/opt/dxd`.
3. In `/opt/dxd/compose.yaml`, set the config `source` to `/run/dxd/dxd.toml` and `restart` to `on-failure`. After a reboot, the container then waits for the playbook.
4. In `/opt/dxd`, build the image and create the data folder.

   ```bash
   docker compose build
   sudo install -d -o 10001 -g 10001 -m 0700 data
   ```

### Prepare the playbook

1. On the admin's machine, write `files/dxd.toml`. Create its keys there too, so they never reach the server's disk.
2. Encrypt it.

   ```bash
   ansible-vault encrypt files/dxd.toml
   ```

3. Set `ansible_user` in the inventory and create `dxd.yml`. The last task needs Docker Compose 2.18 or later on the server.

   ```yaml
   - hosts: dxd
     become: true
     tasks:
       - name: Create the folders in memory
         ansible.builtin.file:
           path: "{{ item.path }}"
           state: directory
           owner: "{{ item.owner }}"
           mode: "0700"
         loop:
           - { path: /run/dxd, owner: "10001" }
           - { path: /run/dxd-ansible, owner: "{{ ansible_user }}" }
         tags: config

       - name: Send the config to memory
         ansible.builtin.copy:
           src: files/dxd.toml
           dest: /run/dxd/dxd.toml
           owner: "10001"
           mode: "0400"
         vars:
           ansible_remote_tmp: /run/dxd-ansible
         no_log: true
         diff: false
         tags: config

       - name: Start dxd
         community.docker.docker_compose_v2:
           project_src: /opt/dxd
   ```

Keep `ansible_remote_tmp`. By default, Ansible first writes the file to a temporary folder in the user's home, on the disk.

### First start

1. Send the config only.

   ```bash
   ansible-playbook -i inventory.ini dxd.yml --ask-vault-pass --tags config
   ```

2. On the server, in `/opt/dxd`, create the tables and the [root account](#root-account).

   ```bash
   docker compose run --rm dxd migrate up
   docker compose run --rm dxd root create
   ```

3. Run the full playbook. Repeat this step after every reboot.

   ```bash
   ansible-playbook -i inventory.ini dxd.yml --ask-vault-pass
   ```

The playbook never runs migrations. Keep the vault password and a copy of the master key outside the server. While it sends the config, Ansible can create a temporary decrypted copy on the admin's machine.

## Windows

dxd needs a 64-bit Windows 10 version 1809, Windows Server 2019, or later, and an NTFS disk.

1. In PowerShell, create a folder that only the current user can open.

   ```powershell
   mkdir C:\dxd
   icacls C:\dxd /inheritance:r /grant:r "${env:USERNAME}:(OI)(CI)F"
   cd C:\dxd
   ```

2. Download `dxd.<version>.Win.x86_64.exe` from the [latest release](https://github.com/retouching/dxd.moe/releases/latest) and save it as `C:\dxd\dxd.exe`.
3. Run `.\dxd.exe keys generate` and write `C:\dxd\dxd.toml` with these keys. Put the [Windows paths](configuration.md) between single quotes.

   ```toml
   [database]
   url = 'sqlite://C:\dxd\data\dxd.db'

   [[storages]]
   name = "main"
   type = "local"
   path = 'C:\dxd\data\files'
   url_path = "/"
   ```

4. Create the tables and the [root account](#root-account), then start dxd.

   ```powershell
   .\dxd.exe migrate up
   .\dxd.exe root create
   .\dxd.exe serve
   ```

Ctrl+C stops dxd, which first waits up to 30 seconds for the transfers in progress. dxd does not install a Windows service.

Selecting text in the console stops the display of the log until the end of the selection. dxd keeps answering, and up to 1 MiB of log then appears.

## ffmpeg

ffmpeg is optional. It gives a thumbnail to videos, sounds, and HEIC and AVIF images. dxd needs version 8.1 or later: `ffmpeg -version` prints it.

- **Linux:** install the package of the distribution if it is recent enough. Otherwise, the [download page of ffmpeg](https://ffmpeg.org/download.html) lists static builds. The user that runs dxd must be able to run the program.
- **Docker:** use the [image with ffmpeg](#ffmpeg-in-docker).
- **Windows:** the [download page of ffmpeg](https://ffmpeg.org/download.html) lists builds. Write the path between single quotes, such as `ffmpeg = 'C:\ffmpeg\bin\ffmpeg.exe'`.

ffmpeg reads files sent by strangers, so install its security updates.

## ClamAV

ClamAV is optional. It [scans the files](features.md#antivirus) of a range of sizes before their link works.

- **Linux:** install clamd, and freshclam to update its signatures, with the packages of the distribution.
- **Docker:** use the [service of ClamAV](#clamav-in-docker).
- **Windows:** the [download page of ClamAV](https://www.clamav.net/downloads) has an installer. Use a `tcp://` address.

Set these values in the config of clamd, for a `max_size` of 500:

```
LocalSocket /run/clamav/clamd.sock
TemporaryDirectory /var/tmp
StreamMaxLength 500M
MaxFileSize 500M
MaxScanSize 1000M
AlertExceedsMax yes
```

- clamd writes a plain copy of each file in `TemporaryDirectory`, and deletes it at the end of the scan. [Encrypt the disk](#disk-encryption) that has this folder.
- This folder needs room for 4 files at a time, each with the content of its archives: about 4 times `MaxScanSize`. When it is full, clamd gives no verdict and dxd refuses the files to scan.
- With systemd, run `sudo systemctl edit` on the service of clamd and add these lines. systemd then deletes the copies that a crash leaves in `/var/tmp`.

  ```ini
  [Service]
  PrivateTmp=yes
  ```

- The docs of ClamAV [recommend 3 to 4 GiB of memory](https://docs.clamav.net/#recommended-system-requirements).
- The user that runs dxd must be able to write to the socket.
- With TCP, set `TCPAddr 127.0.0.1`: clamd otherwise listens on every address.

An upload with ShareX or in one request has no answer before the end of its scan. nginx closes such a request after 60 seconds by default. To scan large files, add [`proxy_read_timeout`](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_read_timeout) to its `location`, with a value such as `600s`. The site sends its files in parts and does not need this.

## Root account

`dxd root create` asks for a password of at least 8 characters, then prints a TOTP secret to add to an authenticator app. It asks for a code from the app, then prints 10 recovery codes. The username is `root`. Use `--username` to choose another one.

The secret expires after 5 minutes. If the command stops before the code is accepted, run `dxd root totp` to get another one. This account can then change the [settings of a new site](features.md#new-site).

## Reverse proxy

### Caddy

```caddyfile
example.com, files.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

### nginx

Add `ssl_certificate` and `ssl_certificate_key` to this block.

```nginx
server {
    listen 443 ssl;
    server_name example.com files.example.com;

    client_max_body_size 0;
    access_log off;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_request_buffering off;
        proxy_buffering off;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

- Keep both `buffering off` lines. With the defaults, nginx can write files to its disk unencrypted.
- `access_log off` keeps download tokens out of the logs.
- dxd checks file sizes itself, so nginx does not need a limit.

### Cloudflare

- The Free and Pro plans refuse requests over 100 MB. Set `part_size` to 90 or less. ShareX uploads are limited to 100 MB.
- Configure the reverse proxy to restore the visitor's IP address. Otherwise, IP limits and download tokens apply to Cloudflare's addresses.

## Disk encryption

dxd encrypts the files that it stores. The disk also has data that dxd does not encrypt:

| Data | What it shows | Where |
|---|---|---|
| The database, SQLite or Postgres | Names of files and albums, usernames, IP addresses of anonymous uploads | The path of `database.url`, or the data folder of Postgres. In Docker, `./data` or the `postgres` volume |
| `dxd.toml` | The master key, which opens the public files, and the password of Postgres | `/etc/dxd`. In Docker, the folder of `compose.yaml` |
| The copies that clamd makes, with the [antivirus](#clamav) | The content of the files during their scan. A deleted copy can be recovered from the disk | `TemporaryDirectory`. In Docker, the container |

dxd has no setting to encrypt the database. Encrypt the disk under these data:

- **Linux:** LUKS. Most installers can encrypt the whole system, which covers everything, Docker included.
- **Windows:** [BitLocker](https://learn.microsoft.com/en-us/windows/security/operating-system-security/data-protection/bitlocker/).
- **Postgres on another machine:** encrypt the disk of that machine. The Postgres docs list the [encryption options](https://www.postgresql.org/docs/current/encryption-options.html).

On a Linux server that is already installed, use an empty partition, `/dev/sdb1` in this example. The first command erases it.

```bash
sudo cryptsetup luksFormat /dev/sdb1
sudo cryptsetup open /dev/sdb1 encrypted
sudo mkfs.ext4 /dev/mapper/encrypted
sudo mkdir /srv/encrypted
sudo mount /dev/mapper/encrypted /srv/encrypted
```

Without Docker:

1. Stop dxd and clamd, then move `dxd.toml` and the database, with its `-wal` and `-shm` files if there are any, to a folder of `/srv/encrypted` that only `dxd` can open.
2. Create another folder there for clamd, that only its user can open.
3. Set `database.url` and `TemporaryDirectory` to these folders, and add the one of dxd to `ReadWritePaths` in `dxd.service`. Change the path of `dxd.toml` in `ExecStart` too.
4. After each reboot, run `cryptsetup open` and `mount` again before dxd and clamd start.

With Docker, only the data of dxd have to move. The other containers and the folders of Docker stay where they are:

1. Run `docker compose down`, then move the folder of `compose.yaml` to `/srv/encrypted`, with `dxd.toml` and `data`.
2. With ClamAV, run `sudo install -d -m 1777 /srv/encrypted/clamav`, and add this folder to the `volumes` of the `clamav` service.

   ```yaml
   - type: bind
     source: /srv/encrypted/clamav
     target: /tmp
     bind:
       create_host_path: false
   ```

3. With Postgres, make a copy with `pg_dump` before the first step. Run `sudo mkdir /srv/encrypted/postgres`, replace the `postgres` volume with this folder in the same way, with the target `/var/lib/postgresql`, then restore the copy.
4. Run `docker compose up -d`. After each reboot, run `cryptsetup open` and `mount` first. Until then, `create_host_path: false` stops the containers from starting on an empty folder of the other disk.

- The old data stay readable on the previous disk until their space is overwritten. Create new [keys](configuration.md#master-key) if `dxd.toml` was on it.
- A crash of clamd can leave copies in its new folder. Delete them while clamd is stopped.
- Keep the passphrase, or the key file, outside the server. Next to the disk, it protects nothing.
- Encryption protects a disk that is stolen, sold or returned to a host. It does not protect against someone with root access while the server runs.
- A copy of the database is not encrypted. Encrypt the [backups](#backup) too.

## Update

1. Stop dxd and make a [backup](#backup).
2. Install the new version.
3. Run `dxd migrate up`, with the same options as during the installation.
4. Start dxd.

A migration cannot be undone. To go back to an older version, restore the backup.

## Backup

1. Stop dxd.
2. Copy the database and the folder of every storage. With Postgres, use `pg_dump`.
3. Start dxd.

Keep the master key in another place. Anyone who gets a backup that holds both can decrypt the public files. The copy of the database is [readable without a key](#disk-encryption), so encrypt it, or store it on an encrypted disk.
