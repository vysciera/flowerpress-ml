# Neworigami deployment

Neworigami is intentionally deployed as two containers: the application and Caddy. SQLite, uploads, and verified local snapshots live in one named Docker volume. No database server, Redis instance, worker service, or monitoring stack is required.

## 1. Publish an image

Push a version tag such as `v0.5.0`. The release workflow publishes a versioned image to GitHub Container Registry. Set `APP_IMAGE` in `.env` to that version or to the digest shown by the workflow.

Before publishing the first image, generate and commit the frontend lockfile once from a machine with normal npm registry access:

```sh
npm --prefix frontend install --package-lock-only --ignore-scripts --no-audit
```

Docker and CI automatically use `npm ci` whenever `frontend/package-lock.json` is present.

For a local-only build, use:

```sh
make compose-up
```

## 2. Configure the host

Install Docker Engine, Docker Compose, and curl. Copy the repository's deployment files to the host, then:

```sh
cp .env.example .env
chmod 600 .env
```

Set `APP_IMAGE`, `SITE_ADDRESS`, `BASE_URL`, `SESSION_SECRET`, and `SETUP_TOKEN`. Point DNS at the host. Caddy obtains and renews TLS certificates automatically.

`SITE_ADDRESS` must be the same hostname used by `BASE_URL`. Production startup fails on malformed limits, durations, insecure cookies, placeholder secrets, or an unwritable data volume.

## 3. Deploy or upgrade

```sh
./deploy.sh
```

The command creates a verified pre-upgrade snapshot when an installation is already running, pulls the specified image, starts it, performs lightweight and deep readiness checks, starts Caddy, and verifies the public HTTPS endpoint. A failed replacement restores the previously running image.

Do not use `latest` for `APP_IMAGE`.

## 4. Backups

The application keeps two verified local snapshots by default. These are useful for an immediate rollback but do not protect against loss of the host.

Configure `RESTIC_REPOSITORY` and `RESTIC_PASSWORD` in `.env`, then schedule:

```sh
./ops/backup.sh
```

A daily cron entry is sufficient for most individual installations:

```cron
15 3 * * * cd /opt/neworigami && ./ops/backup.sh >> /var/log/neworigami-backup.log 2>&1
```

The script creates and verifies a local application-consistent snapshot, copies snapshots to the encrypted Restic repository, applies a small retention policy, and checks a subset of stored data.

## 5. Minimal monitoring

No monitoring service is required. Schedule the included checker every 15 minutes:

```cron
*/15 * * * * cd /opt/neworigami && ./ops/check-production.sh >> /var/log/neworigami-health.log 2>&1
```

It checks the public endpoint, database/storage readiness, and the age of the latest local backup. Set `ALERT_WEBHOOK_URL` to receive failures in a compatible chat or notification endpoint.

## Operations

```sh
# Status and logs
docker compose ps
docker compose logs -f app caddy

# Verified local snapshot plus optional off-site copy
make backup

# Public, database/storage, and backup-age checks
make health

# Stop without deleting data
docker compose down

# Print the deployed image
docker inspect --format '{{.Config.Image}}' "$(docker compose ps -q app)"
```

The application port is available only on the private Compose network. Only Caddy exposes host ports 80 and 443.
