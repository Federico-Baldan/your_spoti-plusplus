# Install without Docker

This guide installs your_spoti-plusplus directly on a Linux server (Debian/Ubuntu commands; other distributions work the same way with their package manager). The result is a single program file that runs as a systemd service, plus a PostgreSQL database.

With Docker it is less work: see the [quick start](../README.md#quick-start).

## What you need

| Software | Version | Needed for |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.27.5 or newer | building the app |
| [Node.js](https://nodejs.org/) | 26 (with npm) | building the web UI |
| [PostgreSQL](https://www.postgresql.org/download/) | 16 or newer | the database |
| git | any | downloading the code |

Go and Node.js are only needed for building. The finished program file has no dependencies, you can also build it on another computer and copy it to the server.

You also need the Spotify app from [the README](../README.md#1-create-your-spotify-app).

## Step 1: Set up PostgreSQL

```sh
sudo apt install postgresql
```

Create a database user and a database. Replace `A_SECURE_PASSWORD` (letters and digits only, e.g. from `openssl rand -hex 24`):

```sh
sudo -u postgres psql -c "CREATE USER your_spoti WITH PASSWORD 'A_SECURE_PASSWORD';"
sudo -u postgres createdb -O your_spoti your_spoti
```

The app creates its tables itself on the first start, including the PostgreSQL extension `pg_trgm` (part of the normal PostgreSQL packages).

## Step 2: Build the app

```sh
git clone https://github.com/Federico-Baldan/your_spoti-plusplus.git
cd your_spoti-plusplus

# web UI (ends up inside the program file)
cd web
npm ci
npm run build
cd ..

# program file
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi.Version=$(git describe --tags --always)" -o your_spoti-plusplus ./cmd/app
```

The result is the file `your_spoti-plusplus`. To build for another system, set e.g. `GOOS=linux GOARCH=arm64` in front of `go build` (Raspberry Pi 4/5).

## Step 3: Install

```sh
# system user without login
sudo useradd --system --home /var/lib/your_spoti-plusplus --shell /usr/sbin/nologin your_spoti

# program file
sudo install -m 755 your_spoti-plusplus /usr/local/bin/your_spoti-plusplus
```

## Step 4: Settings

The app reads its settings from environment variables. Create the file `/etc/your_spoti-plusplus.env`:

```env
DATABASE_URL=postgres://your_spoti:A_SECURE_PASSWORD@localhost:5432/your_spoti?sslmode=disable
SPOTIFY_CLIENT_ID=your_client_id
SPOTIFY_CLIENT_SECRET=your_client_secret
SESSION_KEY=a_long_random_string
BASE_URL=https://music.example.com
TZ=Europe/Rome
HTTP_ADDR=127.0.0.1:8080
IMPORT_DIR=/var/lib/your_spoti-plusplus/imports
```

- `SESSION_KEY`: at least 32 characters, create one with `openssl rand -hex 32`.
- `BASE_URL`: the address you open the app with, without `/` at the end. It must match the redirect URI of your Spotify app.
- `HTTP_ADDR=127.0.0.1:8080`: the app only listens locally, a reverse proxy makes it reachable (step 6). Without a reverse proxy use `:8080`.
- All other settings: [`.env.example`](../.env.example).

The file contains your credentials, so only root may read it:

```sh
sudo chown root:root /etc/your_spoti-plusplus.env
sudo chmod 600 /etc/your_spoti-plusplus.env
```

## Step 5: systemd service

Create the file `/etc/systemd/system/your_spoti-plusplus.service`:

```ini
[Unit]
Description=your_spoti-plusplus
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=your_spoti
EnvironmentFile=/etc/your_spoti-plusplus.env
ExecStart=/usr/local/bin/your_spoti-plusplus serve
StateDirectory=your_spoti-plusplus
Restart=on-failure
RestartSec=5
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

`StateDirectory` creates `/var/lib/your_spoti-plusplus` for the user `your_spoti`; uploaded Spotify data exports are stored there until the import is done.

Start the service and turn on autostart:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now your_spoti-plusplus
sudo systemctl status your_spoti-plusplus
```

Logs: `sudo journalctl -u your_spoti-plusplus -f`

## Step 6: HTTPS with a reverse proxy

Claude and ChatGPT need a public HTTPS address. An easy way is [Caddy](https://caddyserver.com/), which gets the certificate itself. `/etc/caddy/Caddyfile`:

```
music.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Nginx, Traefik or a Cloudflare Tunnel work too. The paths `/mcp`, `/oauth/` and `/.well-known/` must reach the app unchanged, and so must the `Host` header: Caddy and Traefik pass it on by themselves, nginx needs `proxy_set_header Host $host;`. With `REPORTS_URL` the app tells the two sites apart by it.

## Step 7: Log in

Open `BASE_URL` and continue with [the README](../README.md#4-log-in). The first account that logs in becomes admin.

## Update

```sh
cd your_spoti-plusplus
git pull
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi.Version=$(git describe --tags --always)" -o your_spoti-plusplus ./cmd/app
sudo install -m 755 your_spoti-plusplus /usr/local/bin/your_spoti-plusplus
sudo systemctl restart your_spoti-plusplus
```

Database changes run automatically on start.

## Backup

Everything is in the database:

```sh
(umask 077; sudo -u postgres pg_dump -Fc your_spoti > your_spoti-$(date +%F).dump)
```
