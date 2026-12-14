# flowerpress

`flowerpress - neworigami` is a self-hosted, single-owner archive for
photographic projects, writing, exhibitions, artifacts and applications, with
the House map tying them together.

This branch is the rewrite to the Flowerpress design record: one owner (the
Sovereign) edits a graph of nodes; visitors (the Witness) see only what has
been published, through the membrane. [docs/REWRITE.md](docs/REWRITE.md)
describes the design, the storage and the API, and what was left out. The v81
design notes are kept in [docs/v81/](docs/v81/) for reference; they describe
the system this one replaces.

One non-root Go process serves the embedded Vue application and the API on
port 8080. Everything persistent lives under `/app/data`:

```text
/app/data/
  flowerpress.db     SQLite (WAL)
  objects/           originals, content-addressed by SHA-256, read-only
  renditions/        derived images and playback copies; rebuilt if lost
  backups/           snapshots
  tmp/               scratch, emptied at start (when TMPDIR points here)
```

## Production

For Dendrophylax and Cypress, see [docs/DENDROPHYLAX.md](docs/DENDROPHYLAX.md)
(`make dendrophylax-zip`). The runtime contract, which any container manager
can meet, is in [docs/MICROGARDEN.md](docs/MICROGARDEN.md). The standalone
Docker Compose + Caddy deployment is in [DEPLOYMENT.md](DEPLOYMENT.md).

```text
internal port     8080
persistent path   /app/data
health            GET /healthz
readiness         GET /readyz
```

The minimum environment:

```dotenv
APP_ENV=production
HTTP_ADDR=:8080
DATA_DIR=/app/data
BASE_URL=https://www.example.com
COOKIE_SECURE=true
TRUST_PROXY=true
SESSION_SECRET=<at least 32 random characters>
SETUP_TOKEN=<at least 24 random characters, until the owner exists>
```

Optional: `SESSION_DURATION` (720h), `MAX_UPLOAD_REQUEST_BYTES`,
`BACKUP_INTERVAL` (24h; `0` turns automatic snapshots off), `BACKUP_RETENTION`
(2), `LASTFM_API_KEY`, `IMAGEMAGICK_BIN`, `FFMPEG_BIN`, `LOG_FORMAT` (`json`
or text), `TMPDIR`. `ALLOW_INSECURE_BASE_URL=1` lets production run over
plain HTTP, for a trial on a LAN.

Open `https://<domain>/register` and register with the setup token. The
recovery key is shown once; keep it. Then remove `SETUP_TOKEN`.

## Local development

Requirements: Go 1.24+ with a C compiler and the SQLite library and headers
(`libsqlite3-dev`, `sqlite-dev`, or Homebrew `sqlite`), Node.js 22 or 24. ImageMagick (WebP, TIFF, HEIC) and ffmpeg
(WAV/FLAC playback copies) are optional; without them JPEG, PNG and GIF are
rendered in Go and audio plays from the original.

```bash
make install
make dev          # backend on :8080, Vite on :5173
```

`make dev` seeds a development owner, `dev` / `flowerpress123`, so a fresh
database needs no registration.

```bash
make test         # gofmt, go test, go vet, frontend checks
make build        # frontend into the binary: backend/bin/neworigami
```

## Commands

```text
neworigami serve                     the default
neworigami backup [dir]              a snapshot (default DATA_DIR/backups)
neworigami verify-backup <path>      checks the manifest against the files
neworigami restore-backup <path>     offline; snapshots the current state first
neworigami rehearse <snapshot|zip>   checks that it would restore; changes nothing
neworigami import <export.zip>       fills a new archive (no owner yet) from an export
neworigami static-export <out.zip>   the site as plain HTML, as a visitor sees it
neworigami version
```

Snapshots hard-link the originals, which never change, so they are cheap; they
protect against deletion and replacement but not against loss of the disk.
Keep an off-host copy (`ops/backup.sh` with Restic, or the export ZIP from
archive health). Restore is covered in [docs/RECOVERY.md](docs/RECOVERY.md).

## What the Witness can reach

- Published nodes only. Drafts, archived nodes, and anything behind an
  unexpired password are 404 or locked; a reference to one renders as plain
  text, and the House shows a placeholder that reveals nothing.
- Images only as renditions (`/m/<sha>/w640|w1280|w1920|full`, EXIF removed).
  Originals are served to the owner, and to the Witness only for published
  files and audio.
- The published version. Edits after publishing are a working copy until the
  owner publishes again.

Security notes are in [docs/SECURITY.md](docs/SECURITY.md).
