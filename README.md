# neworigami

`neworigami` is a self-hosted, single-owner archive for photographic projects, writing, exhibitions, media, and a deterministic flower garden. The browser title is `new origami.`; the visible masthead remains `flowerpress`.

The production deployment is intentionally small: one Go application, one Caddy reverse proxy, one SQLite database, and one persistent data volume.

## Production quick start

Requirements: a Linux host with Docker Engine, Docker Compose, a domain pointed at the host, and ports 80/443 available.

```bash
cp .env.example .env
openssl rand -base64 48   # SESSION_SECRET
openssl rand -base64 32   # SETUP_TOKEN
# edit APP_IMAGE, SITE_ADDRESS, BASE_URL, SESSION_SECRET, and SETUP_TOKEN
chmod 600 .env
./deploy.sh
```

Open `https://<SITE_ADDRESS>/register` and create the first owner with the setup token. Registration closes atomically after that account is created. `SETUP_TOKEN` may then be removed from `.env`.

Caddy obtains and renews HTTPS certificates. The Go binary serves the embedded Vue build and all API/upload routes; no separate frontend container is used.

See [DEPLOYMENT.md](DEPLOYMENT.md) for backup, restore, upgrade, storage, and recovery procedures.

## Local development

Requirements: Go 1.26+, a C compiler and SQLite development library, Node.js 22 or 24, npm, and optionally ImageMagick, FFmpeg, and Poppler for local media processing.

```bash
cp backend/.env.example backend/.env
npm --prefix frontend install --no-audit --no-fund
make dev
```

Open `http://localhost:5173/register`. Vite proxies `/api` and `/uploads` to `http://localhost:8080`.

### Local ImageMagick setup

On macOS, install the processing tools with Homebrew:

```bash
brew install imagemagick ffmpeg poppler
```

The backend checks Homebrew and standard system paths automatically. An explicit override can be placed in `backend/.env` when required:

```dotenv
IMAGEMAGICK_BIN=/opt/homebrew/bin/magick
CONTACT_SHEET_FONT=/System/Library/Fonts/Courier.ttc
```

Intel Homebrew commonly installs `magick` under `/usr/local/bin/magick`. When Courier cannot be resolved, the backend falls back to Liberation Mono or DejaVu Sans Mono. Contact-sheet generation also clears inherited ImageMagick labels so a missing default font does not abort an otherwise valid montage.

## Validation

```bash
make test              # Go tests/vet and dependency-free Vue source checks
make build             # frontend checks/build and embedded Go binary

docker compose -f compose.yaml -f compose.dev.yaml config --quiet
docker compose -f compose.yaml -f compose.dev.yaml build
```

The Go backend requires CGO because it links directly to SQLite.

## Runtime layout

```text
internet
  -> Caddy: HTTPS, compression, request-size boundary, access logs
  -> neworigami: embedded Vue SPA, API, uploads, image processing
  -> /app/data/
       neworigami.sqlite
       uploads/
       backups/
```

The application is designed for one active process and individual use. It does not require PostgreSQL, Redis, object storage, a separate worker, or multiple replicas.

## Core functionality

Projects support generated resource names, optional custom slugs, permanent URL aliases, draft/published/unlisted/scheduled/archived states, password protection, expiring review links, revisions, published-version locking, backlinks, groups, exhibitions, and several collection presentation modes. Images support titles, dates, descriptions, alt text, focal points, responsive derivatives, deduplication, EXIF controls, contact sheets, deep links, numeric/drag sequencing, and fit/actual/inspect lightbox modes.

Projects can also host protected assets. ZIP and ODT files remain download-only; PDF files open in an authorization-gated viewer; TXT files can be shown inline or in a viewer; MP3, WAV, and FLAC files use a native in-browser audio player. Originals are preserved, WAV/FLAC uploads receive bounded MP3 playback derivatives, byte-range requests enable seeking, and every asset inherits the project’s publication, password, and review-link rules.

The metadata panel appears as a dismissible overlay above the lightbox image. Fit and inspect modes keep images centered. Adjacent images are preloaded.

The garden retains `ꕥ`, `𖧷`, and `𖤓` as its three visible origin symbols. Seeds are reproducible; environmental traits, lineages, seasons, specimen states, annotations, and pressed notebook specimens add variation. Natural growth remains a five-second tick; manual pause/advance controls are not exposed.

The account workspace includes media management, bulk editing, a featured archive arrangement, archive-wide health/repair, deployment status, immutable manifests, static-site export, verified restore rehearsal, and an audit log.

## Storage

Application state is stored transactionally in SQLite using WAL mode, foreign keys, full synchronous writes, and a busy timeout. A legacy `data/database.json` is imported once when no SQLite database exists, then renamed to `database.json.migrated`.

Uploaded originals remain under `data/uploads`. ImageMagick generates bounded 640, 1280, and 1920 pixel derivatives when available. FFmpeg generates browser playback copies for WAV and FLAC audio, while `pdfinfo` records PDF page counts. Uploads are signature-checked, size-limited, randomly named, deduplicated by SHA-256, and constrained by a total archive quota. ODT files are retained unchanged and are never converted or unpacked for display.

## Public routes

- `/projects` — archive
- `/projects/:key` — canonical resource, custom slug, or permanent historical alias
- `/exhibitions` and `/exhibitions/:slug`
- `/about/`
- `/flowers/`
- `/login`, `/register`, `/reset-password`
- `/account` and owner administration routes

`/archive` remains a compatibility redirect to `/projects`; the header label is aesthetic only.

## Operations

Machine endpoints:

```text
GET /api/healthz   process health
GET /api/readyz    SQLite integrity, migrations, and writable storage
```

Backup commands:

```bash
docker compose exec -T app neworigami backup /app/data/backups
docker compose exec -T app neworigami verify-backup /app/data/backups/<snapshot>

# Full snapshot restore; the app must be stopped while files are replaced.
docker compose stop app
docker compose run --rm --no-deps app restore-backup /app/data/backups/<snapshot>
docker compose start app
```

Snapshots contain a live SQLite backup, original uploads, and a SHA-256 manifest. Automatic snapshots are controlled by `BACKUP_INTERVAL` and `BACKUP_RETENTION`; production defaults to two local snapshots, with optional encrypted off-host copies through `ops/backup.sh`.

## Archive workstation additions

The owner interface includes collection sequence review and undo, an expanded contact-sheet workstation, audio waveform playback, isolated restore rehearsal, a deployment-readiness report, seed-notebook lineage, and read-only garden snapshots. First-run setup configures the sole owner, recovery key, site title, optional avatar, and environment checks.

## Local recovery point

The account dashboard can create one server-local site archive at `DATA_DIR/backups/local-site-archive.zip`. Updating it replaces the prior local recovery point atomically. Restoring it uses the same integrity verification and media-repair process as an uploaded site archive.

## PDF inspection

`pdfinfo` is discovered through `PDFINFO_BIN`, the process `PATH`, Homebrew locations, and standard Linux locations. Docker installs Poppler and sets `PDFINFO_BIN=/usr/bin/pdfinfo`.

## Favicon

The bundled favicon is derived from the TEOD image supplied for the project. During first-run registration, the owner may optionally upload a valid `.ico` file up to 2 MB; custom favicons are stored under the persistent uploads directory and included in archive exports.

## Last.fm listening strip

The optional listening integration uses Last.fm rather than Spotify. It reads public recent scrobbles through `user.getRecentTracks`; there is no OAuth flow and no Last.fm session token stored by the application.

1. Create a Last.fm API account and place its API key in `LASTFM_API_KEY`.
2. Restart the application.
3. Open `account/transmissions`, save the Last.fm username, and retrieve recent scrobbles.
4. Publish a recent scrobble, replace the weekly top-17 showcase, or use MOTDs alone.
5. Open `account/scroll-laboratory` to adjust composition, motion, rule treatment, hover behavior, and cycle duration.

Publication is manual. Visitor page loads read a bounded local snapshot and never call Last.fm. Weekly tracks rotate using the saved laboratory strategy, while the fixed `𖧷 last.fm` link opens the active catalogue page.
