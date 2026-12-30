# Installation

| Method | Best for | After a reboot |
|---|---|---|
| [Linux](#linux) | A Linux server without Docker | Starts automatically |
| [Windows](#windows) | A Windows server | Starts automatically |
| [Docker](#docker) | Most installs | Starts automatically |
| [Docker with Ansible](#docker-with-ansible) | Keeping the master key off the server's disk | Run the playbook again |

Every method needs HTTPS and a [reverse proxy](#reverse-proxy). The settings are described in [configuration](configuration.md).

## Linux

1. Download `dxd.<version>.Linux.x86_64` from the [latest release](https://github.com/retouching/dxd/releases/latest) and install it.

   ```bash
   sudo install -m 0755 dxd.*.Linux.x86_64 /usr/local/bin/dxd
   ```

   For another processor, build it with Go 1.27.5 or later, Node.js 24 or later and [pnpm](https://pnpm.io/installation). The site comes first, because the program holds it.

   ```bash
   git clone https://github.com/retouching/dxd.git
   cd dxd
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

## Windows

dxd needs a 64-bit Windows 10 version 1809, Windows Server 2019, or later, and an NTFS disk. It runs as a Windows service. Open PowerShell as an administrator for these steps.

1. Create a folder that only administrators can open. `S-1-5-32-544` is their group and `S-1-5-18` is Windows itself, in every language.

   ```powershell
   mkdir C:\dxd
   icacls C:\dxd /inheritance:r /grant:r "*S-1-5-32-544:(OI)(CI)F" "*S-1-5-18:(OI)(CI)F"
   cd C:\dxd
   ```

2. Download `dxd.<version>.Win.x86_64.exe` from the [latest release](https://github.com/retouching/dxd/releases/latest) and save it as `C:\dxd\dxd.exe`.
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

4. Create the tables and the [root account](#root-account).

   ```powershell
   .\dxd.exe migrate up
   .\dxd.exe root create
   ```

5. Create the service. It runs as `NT SERVICE\dxd`, an account without a password that only this service uses. Let this account read the folder of dxd, and write in `data`. If there are other storages, give it the same access to their folders as to `data`.

   ```powershell
   .\dxd.exe service install
   icacls C:\dxd /grant "NT SERVICE\dxd:(OI)(CI)RX"
   icacls C:\dxd\data /grant "NT SERVICE\dxd:(OI)(CI)M"
   ```

6. Start the service.

   ```powershell
   Start-Service dxd
   ```

The service starts with Windows, before anyone logs in. After a failure, Windows starts it again: after 5 seconds the first two times in a day, then after a minute.

`Stop-Service dxd` and a shutdown of Windows wait up to 30 seconds for the transfers in progress.

The log is in the Event Viewer, in the Application log, with the source `dxd`. This command shows its last lines:

```powershell
Get-WinEvent -FilterHashtable @{LogName='Application'; ProviderName='dxd'} -MaxEvents 20
```

To delete the service, stop it and run `.\dxd.exe service remove`. The config and the files stay.

`.\dxd.exe serve` runs dxd in the terminal instead, until Ctrl+C. Selecting text there stops the display of the log until the end of the selection. dxd keeps answering, and up to 1 MiB of log then appears.

## Docker

The image is `ghcr.io/retouching/dxd`, for x86-64 processors. It has dxd and ffmpeg. For another processor, [build the image](#build-the-image).

| Tag | Version |
|---|---|
| `2.1.0` | Only 2.1.0 |
| `2.1` | The last one that starts with 2.1 |
| `2` | The last one that starts with 2 |
| `latest` | The last one |

1. In a new folder, create `compose.yaml` with this content. Add a volume for every other storage. The `clamav` service only starts with the [antivirus](#clamav-in-docker).

   ```yaml
   services:
     dxd:
       image: ghcr.io/retouching/dxd:2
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

     # Optional: the steps of "ClamAV in Docker", in docs/installation.md, start it
     clamav:
       image: clamav/clamav:1.5_base
       profiles: ["clamav"]
       restart: unless-stopped
       environment:
         CLAMD_CONF_StreamMaxLength: "500M"
         CLAMD_CONF_MaxFileSize: "500M"
         CLAMD_CONF_MaxScanSize: "1000M"
         CLAMD_CONF_AlertExceedsMax: "yes"
       volumes:
         - clamav:/var/lib/clamav
         - type: bind
           source: /run/clamav-scan
           target: /tmp
           bind:
             create_host_path: false

   volumes:
     clamav:
   ```

2. Create the keys.

   ```bash
   docker run --rm ghcr.io/retouching/dxd:2 keys generate
   ```

3. Write `dxd.toml` with these keys. Set `trusted_proxies` to the address the container sees for the proxy, usually the gateway of the Docker network. The path of [ffmpeg](#ffmpeg) is `/usr/bin/ffmpeg`.

4. Set the permissions. The container runs as user `10001`.

   ```bash
   sudo install -d -o 10001 -g 10001 -m 0700 data
   sudo chown 10001:10001 dxd.toml
   sudo chmod 0400 dxd.toml
   ```

5. Create the tables and the [root account](#root-account), then start dxd.

   ```bash
   docker compose run --rm dxd migrate up
   docker compose run --rm dxd root create
   docker compose up -d
   ```

### Postgres and Redis

A single process works with SQLite and the cache in memory. Postgres and Redis are only needed to run [several processes](architecture.md#several-processes), which need both. With a `local` storage, all processes must be on the same machine.

1. Add these services and this volume to `compose.yaml`, and this `depends_on` to the `dxd` service.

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

3. Create the tables and the root account in this database, as in step 5 above. dxd does not copy the content of an SQLite database to Postgres.

### ClamAV in Docker

clamd writes a plain copy of each file to the disk during its scan. These steps put the copies in an encrypted folder, which is a file of the server and needs no partition. The key is random, only exists in memory and changes at each start, so there is no password to type. After a crash or a shutdown, nobody can read the copies.

1. Install `cryptsetup`, then create `/etc/systemd/system/clamav-scan.service`.

   ```ini
   [Unit]
   Description=Encrypted folder for the copies of ClamAV
   RequiresMountsFor=/var/lib
   Before=docker.service

   [Service]
   Type=oneshot
   RemainAfterExit=yes
   UMask=0077
   ExecStart=fallocate --length 5G /var/lib/clamav-scan.img
   ExecStart=cryptsetup open --type plain --cipher aes-xts-plain64 --key-size 512 --key-file /dev/urandom /var/lib/clamav-scan.img clamav-scan
   ExecStart=mkfs.ext4 -q -m 0 /dev/mapper/clamav-scan
   ExecStart=mount --mkdir -o nodev,nosuid,noexec /dev/mapper/clamav-scan /run/clamav-scan
   ExecStart=chmod 1777 /run/clamav-scan
   ExecStopPost=-umount /run/clamav-scan
   ExecStopPost=-cryptsetup close clamav-scan

   [Install]
   WantedBy=multi-user.target
   ```

2. Start it. After a reboot, systemd starts it before Docker.

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable --now clamav-scan
   ```

3. Create a file named `.env` next to `compose.yaml`, with this line. It turns on the `clamav` service. Its three sizes in `compose.yaml` and `max_size` go together, as the [configuration page](configuration.md#clamav) explains.

   ```
   COMPOSE_PROFILES=clamav
   ```

4. Set its address in `dxd.toml`. The service has no published port, so only the containers of this Compose project can reach it.

   ```toml
   [clamav]
   url = "tcp://clamav:3310"
   min_size = 0
   max_size = 500
   ```

5. Start both services. The first start of ClamAV downloads its signatures, and dxd refuses the files to scan until the end.

   ```bash
   docker compose up -d --force-recreate
   ```

- Without the encrypted folder, `create_host_path: false` stops the container from starting, and dxd refuses the files to scan. No copy reaches the disk in plain.
- The folder needs room for 4 files at a time, each with the content of its archives: about 4 times `MaxScanSize`. When it is full, clamd gives no verdict and dxd refuses the files to scan.
- To make it larger, change `--length`, then run `docker compose stop clamav`, `sudo systemctl daemon-reload`, `sudo systemctl restart clamav-scan` and `docker compose up -d`.
- Turn swap off, or encrypt it. dxd and clamd have parts of the files in memory, which Linux could otherwise write to the disk.

### Config in memory

`dxd.toml` has the master key, which opens the files and the SQLite database. With the steps above, it is on the same disk as them. [Ansible Vault](https://docs.ansible.com/ansible/latest/vault_guide/index.html) can keep it encrypted there, with a password. The decrypted copy is then only in `/run`, which is in memory. No disk or partition has to be encrypted.

To send the config from another machine, follow [Docker with Ansible](#docker-with-ansible) instead.

1. Turn swap off, and install `ansible-core` on the server.
2. In the folder of `compose.yaml`, write the config in the editor that this command opens. It replaces steps 3 and 4 above. The variable keeps the temporary copy of the editor in memory.

   ```bash
   ANSIBLE_LOCAL_TEMP="$XDG_RUNTIME_DIR" ansible-vault create dxd.toml.vault
   ```

3. In `compose.yaml`, set the `source` of the config to `/run/dxd/dxd.toml` and `restart` to `on-failure`. After a reboot, the container then waits for the next step.
4. Decrypt the config. Repeat this step and `docker compose up -d` after every reboot.

   ```bash
   sudo install -d -o 10001 -g 10001 -m 0700 /run/dxd
   ansible-vault decrypt --output - dxd.toml.vault |
     sudo install -o 10001 -g 10001 -m 0400 /dev/stdin /run/dxd/dxd.toml
   ```

5. Create the `data` folder of step 4 above, then continue with step 5.

- To change the config, run the command of step 2 with `edit` instead of `create`, then step 4 and `docker compose restart`.
- Keep the password of the vault and a copy of the master key outside the server.
- If `dxd.toml` was already on this disk, it can be recovered until its space is overwritten. Create a new [master key](configuration.md#master-key).

### Build the image

1. Get the source code of a version and build its image. Without `--target ffmpeg`, the image does not have ffmpeg.

   ```bash
   git clone --branch v2.1.0 https://github.com/retouching/dxd.git
   cd dxd
   docker build --pull --no-cache --target ffmpeg -t dxd .
   ```

2. In `compose.yaml`, set the `image` of the `dxd` service to `dxd`.

To update dxd or ffmpeg, build the image again.

## Docker with Ansible

The config file, master key included, is encrypted with Ansible Vault on the admin's machine. On the server it only exists in `/run`, which is in memory.

A stolen disk or a full server backup can then open neither the files nor the SQLite database, and no disk or partition has to be encrypted. The copies that ClamAV makes during its scans are in their own [encrypted folder](#clamav-in-docker), which needs no password after a reboot. A Postgres database still needs an [encrypted disk](#disk-encryption). This setup does not protect against someone with root access while the server runs.

### Prepare the server

1. Turn swap off. Memory could otherwise be written to disk.
2. Create `/opt/dxd/compose.yaml` with the content of [step 1 above](#docker).
3. In this file, set the config `source` to `/run/dxd/dxd.toml` and `restart` to `on-failure`. After a reboot, the container then waits for the playbook.
4. In `/opt/dxd`, create the data folder.

   ```bash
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

## ffmpeg

ffmpeg is optional. It gives a thumbnail to videos, sounds, and HEIC and AVIF images. dxd needs version 8.1 or later: `ffmpeg -version` prints it.

- **Linux:** install the package of the distribution if it is recent enough. Otherwise, the [download page of ffmpeg](https://ffmpeg.org/download.html) lists static builds. The user that runs dxd must be able to run the program.
- **Docker:** the image has the one of Alpine Linux. Set `ffmpeg = "/usr/bin/ffmpeg"`.
- **Windows:** the [download page of ffmpeg](https://ffmpeg.org/download.html) lists builds. Write the whole path between single quotes, such as `ffmpeg = 'C:\ffmpeg\bin\ffmpeg.exe'`. The account `NT SERVICE\dxd` must be able to run the program.

ffmpeg reads files sent by strangers, so install its security updates. In Docker, they come with a new image.

## ClamAV

ClamAV is optional. It [scans the files](features.md#antivirus) of a range of sizes before their link works.

- **Linux:** install clamd, and freshclam to update its signatures, with the packages of the distribution.
- **Docker:** use the [service of ClamAV](#clamav-in-docker).
- **Windows:** the [download page of ClamAV](https://www.clamav.net/downloads) has an installer. Use a `tcp://` address. In the config of clamd, write `TCPSocket 3310` and `TCPAddr 127.0.0.1` in the place of `LocalSocket`, and give a folder of Windows to `TemporaryDirectory`.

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

dxd encrypts the files that it stores and the SQLite database. The disk can also have data that anyone who gets it can read:

| Data | What it shows | Where |
|---|---|---|
| `dxd.toml` | The master key, which opens the public files and the SQLite database, and the password of Postgres | `/etc/dxd`, or `C:\dxd` on Windows. In Docker, the folder of `compose.yaml` |
| A Postgres database | Names of files and albums, usernames, IP addresses of anonymous uploads | The data folder of Postgres. In Docker, the `postgres` volume |
| The copies that clamd makes, with the [antivirus](#clamav) | The content of the files during their scan. A deleted copy can be recovered from the disk | `TemporaryDirectory`. In Docker, an [encrypted folder](#clamav-in-docker) |

With Docker, only Postgres needs an encrypted disk. With SQLite, keep the [config in memory](#config-in-memory), by hand or [with Ansible](#docker-with-ansible).

Without Docker, or with Postgres, encrypt the disk under these data:

- **Linux:** LUKS. Most installers can encrypt the whole system, which covers everything.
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

Then move the data there:

1. Stop dxd and clamd, then move `dxd.toml` to a folder of `/srv/encrypted` that only `dxd` can open. Change its path in `ExecStart`, in `dxd.service`.
2. Create another folder there for clamd, that only its user can open, and set `TemporaryDirectory` to it.
3. With Postgres in Docker, make a copy with `pg_dump`, then run `docker compose down` and `sudo mkdir /srv/encrypted/postgres`. Replace the `postgres` volume with this folder, then start Postgres and restore the copy. `create_host_path: false` stops the container from starting on an empty folder of the other disk.

   ```yaml
   - type: bind
     source: /srv/encrypted/postgres
     target: /var/lib/postgresql
     bind:
       create_host_path: false
   ```

4. After each reboot, run `cryptsetup open` and `mount` again before dxd, clamd and Postgres start.

- The old data stay readable on the previous disk until their space is overwritten. Create new [keys](configuration.md#master-key) if `dxd.toml` was on it.
- A crash of clamd can leave copies in its new folder. Delete them while clamd is stopped.
- Keep the passphrase, or the key file, outside the server. Next to the disk, it protects nothing.
- Encryption protects a disk that is stolen, sold or returned to a host. It does not protect against someone with root access while the server runs.

## Update

1. Stop dxd and make a [backup](#backup).
2. Install the new version. With Docker, run `docker compose pull`.
3. Run `dxd migrate up`, with the same options as during the installation.
4. Start dxd. With Docker, run `docker compose up -d`.

A migration cannot be undone. To go back to an older version, restore the backup.

`dxd migrate up` also encrypts the SQLite database of a version that did not do it. The disk needs room for a second copy during the command. The previous file can be recovered from the disk until its space is overwritten, and older backups stay readable.

## Backup

1. Stop dxd.
2. Copy the database and the folder of every storage. With Postgres, use `pg_dump`.
3. Start dxd.

Keep the master key in another place. Anyone who gets a backup that holds both can decrypt the public files and the SQLite database. Without the master key, nobody can restore them. A copy made by `pg_dump` is not encrypted: encrypt it, or store it on an encrypted disk.
