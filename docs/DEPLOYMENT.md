# Neworigami deployment

Flowerpress is shipped as one production application image. The Go binary serves the embedded Vue frontend, API, uploads, and media processing on port 8080. SQLite, uploads, and verified local snapshots live under `/app/data`.

Microgarden is the preferred production runtime for the current installation. The repository also retains the earlier standalone Docker Compose + Caddy deployment for independent installations.

## 1. Publish an image

Push a version tag such as `v0.5.0`. The release workflow publishes versioned `linux/amd64` and `linux/arm64` images to GitHub Container Registry. Deploy a fixed version or digest rather than `latest`.

Before publishing the first image, generate and commit the frontend lockfile once from a machine with normal npm registry access:

```sh
npm --prefix frontend install --package-lock-only --ignore-scripts --no-audit
```

Docker and CI use `npm ci` whenever `frontend/package-lock.json` is present.

## 2. Microgarden deployment

Configure the image as a single application with:

```text
port              8080
persistent mount  /app/data
health             /healthz
readiness          /readyz
```

Required production environment:

```dotenv
APP_ENV=production
HTTP_ADDR=:8080
DATA_DIR=/app/data
BASE_URL=https://www.example.com
COOKIE_SECURE=true
TRUST_PROXY=true
SESSION_SECRET=...
SETUP_TOKEN=...
```

`SETUP_TOKEN` is required only until the first owner exists. `SITE_ADDRESS` is not required when Microgarden owns ingress and TLS.

Microgarden should mount `/app/data` from persistent NVMe-backed storage, keep the application port private, and route the configured public hostname to port 8080. The image contains its own OCI health check and uses `SIGTERM` for graceful shutdown.

See `docs/MICROGARDEN.md` for the complete runtime contract.

## 3. Standalone deployment

For a host that is not using Microgarden, the repository still includes Caddy and Docker Compose:

```sh
cp .env.example .env
chmod 600 .env
```

Set `APP_IMAGE`, `SITE_ADDRESS`, `BASE_URL`, `SESSION_SECRET`, and `SETUP_TOKEN`, then run:

```sh
./deploy.sh
```

The standalone script creates a verified pre-upgrade snapshot when an installation is already running, pulls the specified image, starts it, checks liveness/readiness, starts Caddy, and verifies the public HTTPS endpoint. A failed replacement restores the previously running image.

`SITE_ADDRESS` is a standalone-Caddy setting and must match the hostname in `BASE_URL`. Flowerpress itself does not require it.

## 4. Health and readiness

```text
GET /healthz
GET /readyz
```

`/healthz` is a lightweight process check and includes the application version and commit. `/readyz` checks SQLite and writable storage, and returns `503` while an archive restore is active or graceful shutdown is underway.

The older `/api/healthz` and `/api/readyz` paths remain aliases for compatibility.

## 5. Backups

The application keeps two verified local snapshots by default. These are useful for immediate rollback but do not protect against loss of the host.

Application-consistent snapshots can be created with:

```sh
neworigami backup /app/data/backups
```

For the standalone Compose deployment, `make backup` runs the existing Restic-aware wrapper. Configure `RESTIC_REPOSITORY` and `RESTIC_PASSWORD` for encrypted off-host copies.

Runtime-level volume snapshots do not replace Flowerpress archives: the former preserve storage blocks; the latter preserve a verified application-consistent representation of the archive.

## 6. Minimal monitoring

A runtime manager can use the image health check plus `/readyz`. Standalone installations may continue scheduling:

```cron
*/15 * * * * cd /opt/neworigami && ./ops/check-production.sh >> /var/log/neworigami-health.log 2>&1
```

The checker verifies the public endpoint, database/storage readiness, and the age of the latest local backup. `ALERT_WEBHOOK_URL` remains optional.

## Operations

Standalone Compose commands:

```sh
docker compose ps
docker compose logs -f app caddy
make backup
make health
docker compose down
```

Microgarden-managed deployments should use Microgarden for container lifecycle/log access and use Flowerpress itself for content archives and backup verification.
