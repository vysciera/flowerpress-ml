# Flowerpress on Microgarden

Flowerpress is packaged so Microgarden can treat it as an ordinary single-container web application. The integration is intentionally one-way: Microgarden manages the runtime; Flowerpress manages its own content and persistent application state.

## Runtime contract

| Setting | Value |
| --- | --- |
| Container port | `8080/tcp` |
| Persistent mount | `/app/data` |
| Liveness | `GET /healthz` |
| Readiness | `GET /readyz` |
| Stop signal | `SIGTERM` |
| Graceful shutdown budget | 30 seconds inside Flowerpress; allow at least 45 seconds at the runtime layer |
| Runtime user | UID/GID `10001` |

The image also includes an OCI `HEALTHCHECK`, so a runtime that honors image health checks can use it without additional Flowerpress-specific probing.

`/healthz` is deliberately lightweight and reports process health plus the built application version and commit. `/readyz` verifies the database and writable storage. It returns `503` during archive restoration and as soon as graceful shutdown begins, allowing the ingress layer to stop routing new work before the process exits.

## Container ZIP release

Current Microgarden/Microflower releases can build Flowerpress directly from a source ZIP; a registry is not required. The repository includes a clean packaging target:

```sh
make microgarden-zip
```

The resulting `dist/flowerpress-microgarden.zip` keeps `Dockerfile` at the archive root and deliberately omits `.env`, runtime `data`, `frontend/node_modules`, generated frontend output, macOS metadata, logs, and nested ZIP files. Upload it as a **container ZIP** release rather than a static ZIP release.

The host Docker build needs outbound access to fetch the pinned Node, Go, and Alpine base images plus npm packages. Microflower should then route and health-gate the candidate using the runtime contract below.

## Required environment

```dotenv
APP_ENV=production
HTTP_ADDR=:8080
DATA_DIR=/app/data
BASE_URL=https://www.example.com
COOKIE_SECURE=true
TRUST_PROXY=true
SESSION_SECRET=<at least 32 random characters>
```

A ready-to-copy version of this environment is included at `deploy/microgarden.env.example`.

Until the first owner account has been created, also configure:

```dotenv
SETUP_TOKEN=<at least 24 random characters>
```

`SITE_ADDRESS` is not required when Flowerpress is behind Microgarden. It exists only for compatibility with Flowerpress's optional standalone Caddy deployment.

`HTTP_ADDR` is the preferred listen-address variable. The older `ADDR` variable remains supported for development and existing installations.

## Persistent storage

Everything that must survive replacement of the container lives below `/app/data`:

```text
/app/data/
  flowerpress.db     (+ -wal, -shm)
  objects/           originals, content-addressed, read-only
  renditions/        derived; regenerated if lost
  backups/           Flowerpress snapshots
  tmp/               scratch, when TMPDIR points here
```

Microgarden should bind or volume-mount that directory from durable storage. On the Raspberry Pi deployment this can live beneath the NVMe application root, for example `/srv/nvme/apps/flowerpress/data`, while the container continues to see `/app/data`.

Do not persist the rest of the container filesystem. The image is replaceable and runs read-only, with `/tmp` as tmpfs or `TMPDIR=/app/data/tmp`.

## Ingress and proxy trust

Flowerpress derives its canonical public identity from `BASE_URL`; it does not derive it from arbitrary incoming `Host` or forwarded headers. Secure cookies remain explicitly enabled with `COOKIE_SECURE=true`.

Set `TRUST_PROXY=true` only when ingress is provided by Microgarden or another local reverse proxy. When enabled, Flowerpress accepts `X-Forwarded-For`/`X-Real-IP` for rate limiting and audit records only when the immediate TCP peer is loopback, link-local, or a private-network address. A direct public client cannot spoof its address by supplying those headers.

The ingress proxy should provide a clean forwarded client address and terminate TLS. Flowerpress itself does not need certificate files or access to the proxy configuration.

## Lifecycle

Microgarden should send `SIGTERM` when replacing or stopping Flowerpress. On receipt Flowerpress:

1. marks `/readyz` unavailable;
2. stops its automatic-backup loop;
3. gracefully drains the HTTP server for up to 30 seconds;
4. closes SQLite during process teardown.

Do not run multiple Flowerpress replicas against the same `/app/data` directory. The application is deliberately designed for one active owner-facing process.

## Backups

Microgarden should preserve the storage mount, but Flowerpress remains responsible for application-consistent archives and verified snapshots. A raw runtime volume copy and a Flowerpress archive serve different purposes.

The existing commands remain valid inside the managed container:

```sh
neworigami backup /app/data/backups
neworigami verify-backup /app/data/backups/<snapshot>
```

Off-host Restic backup remains optional and independent of Microgarden.

## What Flowerpress does not need from Microgarden

Flowerpress intentionally has no environment variables or APIs for Microgarden application IDs, container IDs, image management, Caddy routes, TLS state, restart controls, or Docker access. This keeps the deployable image portable: the same image can run under Microgarden, Docker Compose, or another compatible container runtime.
