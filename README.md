# Hyper Stack

A Laragon/XAMPP-style local environment for Hyper Design developers on Windows and macOS. You pick **one folder** at install time. PHP 7.4 to 8.5, nginx, MySQL 8, phpMyAdmin, Composer and Node go inside it, plus a **`www`** folder: every project you put in `www` is served at `https://<folder>.test`, with trusted HTTPS and no configuration.

Status: **Windows and macOS are supported.** The macOS version is tested on every commit on a real GitHub macOS (Apple Silicon) machine: install, trusted HTTPS, PHP switching, moving the install and uninstall. See [macOS](#macos) for what differs.

Hyper Stack is open source and free to use. You do not need a GitHub account to install it: the installers below download the latest release from this repository's [Releases](https://github.com/HyperDesignCo/hyper-stack/releases) page and check its SHA-256 checksum before installing anything.

Current release: **v0.9.8**. The Windows and macOS programs are built by GitHub Actions from the tagged source.

## Install (Windows)

Open **PowerShell** and run:

```powershell
irm https://github.com/HyperDesignCo/hyper-stack/releases/latest/download/install.ps1 -OutFile install.ps1
powershell -ExecutionPolicy Bypass -File .\install.ps1 -Install
```

Options: `-Version v0.9.8` (install a specific release), `-Autostart` (start at sign-in), `-Install` (also run `hyper install`).

**Or download the program directly:** [hyper-windows-amd64.exe](https://github.com/HyperDesignCo/hyper-stack/releases/latest/download/hyper-windows-amd64.exe). Double-click it to set itself up and open the dashboard, or run `.\hyper-windows-amd64.exe self-install` in a terminal. It downloads the runtimes the first time a project starts. SmartScreen may warn about the unsigned exe: choose **More info, Run anyway**.

It puts `hyper.exe` on your PATH, adds a **Hyper Stack** Start menu entry, then asks **where to install**:

```
Install folder [C:\HyperStack]:
```

Choose a short folder with plain English letters (for example `C:\HyperStack` or `D:\Hyper`). It downloads about 300 MB and asks for administrator permission **once** (to trust the local certificate and allow hosts-file edits). Windows SmartScreen may warn about the unsigned exe: choose **More info, Run anyway**.

You can skip the question: `hyper install --dir D:\Hyper`.

**Running Laragon or XAMPP at the same time?** They own ports 80, 443 and 3306, and the installer will say so before downloading anything. Install next to them on other ports, or stop them first:

```powershell
hyper install --dir D:\Hyper --http-port 8080 --https-port 8443 --mysql-port 3307
```

## macOS

1. Download **[HyperStack-mac.dmg](https://github.com/HyperDesignCo/hyper-stack/releases/latest/download/HyperStack-mac.dmg)**.
2. Open it and drag **Hyper Stack** onto **Applications**.
3. Open Hyper Stack from Applications and press **Install** (about 400 MB). Its icon is in the menu bar.

The app is signed with Hyper Design's Apple Developer ID and notarized by Apple, and runs on Apple Silicon and Intel.

The app alone does not add the `hyper` command to Terminal. To get it as well, run once, then open a new Terminal window:

```bash
"/Applications/Hyper Stack.app/Contents/MacOS/hyper" self-install
```

### Install from Terminal instead

```bash
curl -fsSL https://github.com/HyperDesignCo/hyper-stack/releases/latest/download/install.sh -o install.sh
bash install.sh --install
```

Options: `--version v0.8.4` (install a specific release), `--autostart` (start at login), `--install` (also run `hyper install`, about 400 MB). Without `--install`, open a new Terminal and run `hyper install` yourself.

It puts `hyper` on your PATH (new Terminal windows), then asks where to install, like on Windows. macOS asks for your password **once** (to trust the local certificate and allow hosts-file edits).

What differs from Windows:

- **Caddy** is the web server and **php-fpm** runs PHP (one pool per PHP version). Everything else (MySQL 8, phpMyAdmin, Composer, Node, `www`, `*.test`, `hyper php`, `hyper db:import`, `hyper move`) works the same way.
- **PHP 8.0 to 8.4 only.** There is no PHP 7.4 on macOS, so a Laravel 5.8 project cannot run unchanged on a Mac. Do that upgrade on Windows, or get the project to PHP 8.0 first.
- The PHP builds are static and have no `pdo_sqlite`; MySQL projects are unaffected.
- Needs **macOS 14 or newer** (the MySQL build from Oracle is built for it). Tested on macOS 26 only.
- A native window with a menu bar icon, same screens as Windows (`hyper ui`). Closing the window keeps your sites running; **Quit** in the menu bar icon closes the app. The browser version is under **Open in the browser** there. `hyper self-install --autostart` starts it at login.
- Firefox keeps its own certificate list: import the Hyper Stack CA there once, or use Safari/Chrome.
- Tested on Apple Silicon. The Intel half of the app is built but not tested.

## Use

1. Open **Hyper Stack** from the Start menu or from Applications on a Mac (or run `hyper ui`). On Windows this is a normal desktop window with a tray icon: closing the window keeps your sites running, **Quit** in the tray menu closes the app. **Open www folder** opens the folder in Explorer. The tray menu also has **Open in the browser** for the web version of the same screens.
2. Put a project folder inside `www`, for example `www\blog`.
3. Click **Start** (or **Start all**), or run `hyper up --all`. Open `https://blog.test`.

What Hyper Stack works out from the folder alone (no `hyper.json` needed):

| | |
| --- | --- |
| Address | `<folder>.test` (`My Shop` becomes `my-shop.test`) |
| PHP version | the lowest of 7.4, 8.0, 8.1, 8.2, 8.3, 8.4 that satisfies `composer.json` and every package in `composer.lock`; otherwise 8.3 |
| Web root | `public/`, `public_html/` or `web/` if it contains an index file, else the folder itself |
| Database | created automatically, named after the folder (`my_shop`). If you point a started project's `.env` at another database on this MySQL, that one is used from then on |
| `.env` | for Laravel-style folders only: `APP_URL`, `DB_*` are filled in; everything else is kept |
| Redis | started if `.env` uses it (`CACHE_STORE`, `SESSION_DRIVER` or `QUEUE_CONNECTION` is `redis`), and `REDIS_HOST`/`REDIS_PORT` are filled in |
| Mail | if `.env` sends mail over SMTP to this machine, `MAIL_HOST`/`MAIL_PORT` point at Mailpit, so every email lands in **Mail inbox** instead of a real mailbox |

For plain PHP projects the connection is `127.0.0.1`, user `root`, **empty password** (`hyper db:info` shows host and port).

Add a `hyper.json` only when you need more control (a specific PHP version or extensions, first-time `setup` commands, background `workers`). Fields are in `schema/hyper.schema.json`:

```json
{
  "name": "bazooka",
  "php": "8.4",
  "extensions": ["gd", "intl", "zip"],
  "database": { "engine": "mysql", "name": "bazooka_gro" },
  "setup": ["composer install", "npm ci && npm run build", "php artisan key:generate", "php artisan migrate --seed --force"],
  "workers": ["php artisan queue:work"]
}
```

Redis and Mailpit are downloaded the first time a project needs them (or list them in `hyper.json`: `"services": ["redis", "mailpit"]`). Mailpit's inbox is at `http://127.0.0.1:8025` (`hyper mail`, or **Mail inbox** in the window).

First-time `setup` commands come from the project's own repository, so **Start all never runs them**. Start such a project on its own (the window shows the commands and asks you to confirm; on the command line `cd` into it and run `hyper up`).

PHP 8.5 comes with everything Laravel and its usual packages use, with nothing to list: `redis`, `imagick`, `apcu`, `pgsql`, `soap`, `sockets`, `gmp`, `bz2`, `ftp` and `xsl`, next to the ones every version has. `pdo_pgsql` is there on Windows only.

### Upgrading an old project (for example Laravel 5.8 to 12)

Old PHP versions are there for this. A project runs on the PHP it needs, and you move it up one step at a time:

| Laravel | PHP to use | |
| --- | --- | --- |
| 5.8, 6, 7, 8 | 7.4 | `hyper php 7.4` |
| 9 | 8.0 or 8.1 | `hyper php 8.1` |
| 10 | 8.1 or 8.2 | `hyper php 8.1` |
| 11, 12 | 8.2 or newer | `hyper php 8.3` |

`hyper php <version>` (or the PHP dropdown on the project card) saves the version in the project's `hyper.json`, keeps its other settings, and restarts it. `hyper php` alone shows what a project runs on. PHP 7.4, 8.0 and 8.1 are end-of-life and are meant for upgrades and old code, not new projects.

### PHP settings and Xdebug

**Settings** in the window (or the **PHP** card in the browser dashboard) changes the memory limit, largest upload, time limit and `max_input_vars` for every project, and restarts PHP. The web server's own upload limit follows. On the command line:

```
hyper php:config                               show the settings
hyper php:config --memory 1024 --upload 256    change some of them (MB)
hyper php:config --reset                       back to the original values
```

**Xdebug** (Windows only for now: the PHP used on macOS cannot load it) is downloaded from xdebug.org the first time you turn it on, and its checksum is verified:

- `hyper php:config --xdebug trigger` debugs only the requests that ask for it, with an "Xdebug helper" browser extension or `?XDEBUG_TRIGGER=1` in the address. For an artisan command, set `XDEBUG_TRIGGER=1` in the terminal first.
- `hyper php:config --xdebug always` debugs every request.
- `hyper php:config --xdebug off` when you are done: Xdebug slows PHP down.

Your editor listens on port 9003, the standard one (VS Code: the *PHP Debug* extension, **Listen for Xdebug**; PhpStorm: **Start Listening for PHP Debug Connections**).

### Who can open your projects

Only this computer, until you share a project. Other devices on the network get no answer, whatever the firewall allows. phpMyAdmin signs in without a password, so it never answers other devices.

Versions up to 0.9.1 answered the whole network, phpMyAdmin included. Updating closes this.

### Database snapshots

A snapshot is a saved copy of a project's database. Take one before a migration or an import, and go back to it in one step (**Snapshots...** on the project, or):

```
hyper db:snapshot "before migration"
hyper db:snapshots
hyper db:restore 20261222-101500-before-migration
```

Restoring first saves what is in the database now as a `before-restore` snapshot, so a restore can itself be undone. Snapshots are gzipped dumps in `snapshots\<database>\`.

### Sharing a project on your network

**Share**, **On this network** on a running project (or `hyper share --network` in its folder) lets the phones and computers on your local network work on it at `https://shop.local`. Everyone uses the same files and the same database. Only that project opens. It stays shared until you choose **Stop sharing** (`hyper share --stop`), and starts again when you sign in if it was running and Hyper Stack starts at sign-in. Anyone on the network can open it, so share only on a network you trust.

- **On the other device** scan the code in **Connect a device**, or open `http://shop.local`. That page has a certificate to install once per device, so the browser does not warn. The certificate can only vouch for `.local` names.
- **Your own computer** asks for permission once: to trust that certificate, and on Windows also to let devices of the same network through the firewall.
- **Hyper Stack must stay open** (its window or tray icon): it answers for the name.
- **Links inside the site** follow the `.local` name: values in `.env` that contain `shop.test` (such as `APP_URL` and `SESSION_DOMAIN`) are passed to PHP with `shop.local`. `.env` itself does not change. This does not work while Laravel's configuration is cached (`php artisan config:clear`).
- **Vite**: other devices cannot load files from `npm run dev`. Run `npm run build` first.
- Android phones older than Android 12, guest networks and some office networks do not find `.local` names. Share on the internet for those.

### Sharing a site on the internet

**Share**, **On the internet** on a running project (or `hyper share` in its folder) gives it a temporary public address such as `https://some-words.trycloudflare.com`, through a Cloudflare quick tunnel: no account, no router settings. Use it to show a client your work or to receive webhooks. **Anyone with the address can open the site** until you stop sharing (`hyper share --stop`) or stop the project. Every share gets a new address. cloudflared is downloaded the first time (about 40 MB).

### Start automatically

Two separate switches, in the window (**Settings** tab, and **Start with Hyper Stack** on each project) or on the command line:

- **Start Hyper Stack when I sign in to Windows**: the tray icon and dashboard start by themselves (`hyper autostart on` / `off`).
- **Start at login, per project**: at sign-in Hyper Stack also brings up every flagged project, and nginx, PHP and MySQL as they need (`hyper autostart add [folder]` / `remove [folder]`).

Projects whose `hyper.json` has first-time `setup` commands you have not reviewed are never started automatically: start them once yourself, then they can start at login. Both switches are off until you turn them on.

### Commands

| Command | What it does |
| --- | --- |
| `hyper ui` | The window and tray icon (native on both Windows and macOS) |
| `hyper up` / `hyper up --all` | Start the project in the current folder / every project in `www` |
| `hyper down` | Stop the project's workers (`--all` also stops nginx, PHP and MySQL) |
| `hyper www` | Open the `www` folder |
| `hyper status` | Services and projects |
| `hyper doctor [--fix]` | Check ports (it names Laragon/XAMPP/IIS), certificate trust and hosts entries |
| `hyper db:open` / `db:info` / `db:import dump.sql.gz` | phpMyAdmin / connection details / import with progress. Foreign keys are not checked while loading (like a normal restore). Add `--fresh` to empty the database first (its old contents are saved to `backups\`), for example after an import that stopped half way |
| `hyper db:snapshot [label]` / `db:snapshots [--delete name]` / `db:restore <name>` | Save, list, delete and restore copies of the project's database (see above) |
| `hyper share [--network] [--stop]` | Give the project a temporary public address, or with `--network` open it to your local network (see above) |
| `hyper mail` | Open the Mailpit inbox where every email the projects send lands |
| `hyper config set http_port 8080` | Move a port later (then `hyper down --all` and start again). Also `https_port`, `mysql_port`, `redis_port` (6379), `mail_smtp_port` (1025), `mail_ui_port` (8025) |
| `hyper php:config [--memory MB] [--upload MB] [--time s] [--vars n] [--xdebug off\|trigger\|always]` | PHP limits and Xdebug, for every project (see above) |
| `hyper autostart [on\|off\|add\|remove]` | What starts by itself at sign-in (see above) |
| `hyper update [--check]` | Install the newest Hyper Stack. The window also offers it by itself (**Update to vX**). Projects, databases and settings are kept |
| `hyper self-install [--autostart] [--remove]` | Put hyper.exe on PATH, Start menu, optional login start |
| `hyper move <folder>` | Move the whole install to another folder or drive (`--keep-old` keeps the old folder) |
| `hyper uninstall [--purge]` | Remove certificate trust and hosts changes; `--purge` also deletes the runtime and databases |

## Where things live

Everything is in the folder you chose, except `hyper.exe` itself (`%LOCALAPPDATA%\HyperStack\app`):

```
D:\Hyper\
  www\        your projects (never touched by uninstall)
  bin\        PHP, MySQL, nginx, phpMyAdmin, Composer, Node (and Redis, Mailpit, cloudflared when first used)
  data\       MySQL databases, Redis and Mailpit data
  snapshots\  database snapshots
  certs\ logs\ run\ sites\ cache\
```

`hyper uninstall --purge` removes everything above **except `www`**.

**Running low on space on that drive?** `hyper move E:\HyperStack` moves the whole install, projects and databases included, to another folder or drive. It copies first, checks that every file matches, starts the projects that were running from the new place, and only then deletes the old folder (if anything fails it switches back and the old one is untouched). No administrator prompt.

## Safety rules

- Admin rights are requested once, by a short-lived helper, never for the whole tool.
- Only the `# >>> hyper-stack >>>` block of the hosts file is touched. `.env` changes only the managed keys, and a backup is kept in `.env.hyper-backup`.
- Programs already using a port (Laragon, XAMPP, IIS) are never stopped; `hyper doctor` tells you what to do.
- The local certificate authority can only vouch for `*.test`, so it cannot be abused to impersonate real websites.
- MySQL listens on `127.0.0.1` only, and root has **no password**, exactly like Laragon and XAMPP, so `root` with an empty password just works for any project. That also means any program running as you on this machine can use the databases: do not keep production data in them. (Installs made by version 0.1.x keep the generated password they stored in Windows Credential Manager.)
- One broken project cannot take the others down: each site's web config is checked before it goes live.
- The dashboard listens on `127.0.0.1` only, behind a random token. Redis and Mailpit also listen on `127.0.0.1` only.
- Nothing is reachable from the internet unless you press **Share** on a project, and then only that project, until you stop sharing.

## Develop

```powershell
go test ./...
.\scripts\build.ps1 -Version 0.0.0-dev     # builds dist\ like the release job does
```

`internal/cli` is flags only, `internal/app` is the logic, `internal/runtime/direct` manages the downloaded binaries. `HYPER_HOME` points the tool at a throwaway home folder, which is how the install flow is tested without touching a real install. See `docs/RELEASING.md` to publish a version.

## License

MIT. See [LICENSE](LICENSE). Free to use, change and share, including for commercial work.
