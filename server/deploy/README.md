# Linux API deployment starter

These examples prepare the Go API for a Linux host that uses systemd and Caddy. They do not select a host, create cloud resources, provision PostgreSQL or Redis, configure DNS, or deploy the site.

## Build and install the API

Use Go 1.26.11 or a newer supported security-patched release, matching `server/README.md`.

```sh
cd server
mkdir -p dist
CGO_ENABLED=0 go build -trimpath -o dist/qracon ./cmd/qracon
```

Install the binary as `/opt/qracon/qracon`, owned by root and not writable by the service account. Create a dedicated `qracon` system user and group with no interactive shell. Install `qracon.service` as `/etc/systemd/system/qracon.service`.

Copy `qracon.env.example` to `/etc/qracon/qracon.env`. Replace every placeholder. Make the directory readable only by root and the `qracon` group, and make the file `root:qracon` with mode `0640`. Generate `RATE_LIMIT_HMAC_KEY` from at least 32 random bytes, for example with `openssl rand -hex 32`; keep it stable for the lifetime of the deployment and out of logs and source control.

Set `DATABASE_URL` and `REDIS_URL` to the provisioned services. Percent-encode reserved characters in database URL credentials. Use TLS and certificate verification when either service is remote. `CORS_ALLOWED_ORIGINS` must contain the exact browser origin without a path; update it if the static site moves to a custom domain. `TRUSTED_PROXY_CIDRS` is limited to the local Caddy listener address in this example. Do not add client or internet address ranges.

Before the first start, verify that the target database is empty or has an explicitly reviewed migration baseline. The current migration set is intended for a blank database; the API applies migrations automatically during startup. Back up any existing database before changing its schema.

After the configuration and services are ready:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now qracon
curl --fail --silent --show-error http://127.0.0.1:8080/health/ready
```

The API binds to loopback by default. Keep it behind the reverse proxy instead of opening port 8080 to the internet.

## HTTPS reverse proxy

Replace `api.example.com` in `Caddyfile.example` with the API hostname, then install it as `/etc/caddy/Caddyfile`. Point that hostname's DNS to the host and allow inbound TCP ports 80 and 443 so Caddy can obtain and renew its HTTPS certificate. Validate and reload Caddy:

```sh
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
sudo systemctl reload caddy
```

The proxy forwards requests to the loopback-only API. The matching loopback entry in `TRUSTED_PROXY_CIDRS` lets the API use Caddy's forwarded client address for IP rate limiting. Keep this trust list limited to proxies that the operator controls.

## Build the static site

Build the Astro site with the API's public HTTPS URL so login and admin requests do not target the GitHub Pages origin:

```sh
PUBLIC_API_BASE_URL=https://api.example.com npm run build
```

Publish the resulting `dist/` using the already selected static hosting setup. The browser origin must match an entry in `CORS_ALLOWED_ORIGINS`.

## Not yet ready for live scoring

Starting the API and serving the static site does not make scoring operational by itself. Before enabling event use, the project still needs the verified participant QR credential format and resolver, authoritative attendee import mapping, approved task and scoring data, a real PostgreSQL/Redis deployment, and end-to-end plus mobile-browser rehearsal. Do not create substitute participant, task, or QR data to bypass those prerequisites.

## 2026 年實際使用的方式：Docker Compose

2026 年正式環境沒有用上面的 systemd＋Caddy，而是在自架主機上用 Docker Compose 跑 PostgreSQL、Redis、API 和一個小型 gateway。
設定在 [`docker/compose.example.yaml`](docker/compose.example.yaml)，gateway 在 [`docker/gateway.mjs`](docker/gateway.mjs)。
部署、還原和注意事項見 [`docs/18-handover-2026.md`](../../docs/18-handover-2026.md) 第 3 節。
