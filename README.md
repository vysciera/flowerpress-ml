# flowerpress

`flowerpress - neworigami` is a self-hosted, single-owner archive for photographic projects, writing, exhibitions, media, and a deterministic flower garden.

The production image is deliberately runtime-manager friendly: one non-root Go process serves the embedded Vue application and API on port 8080, while SQLite, uploads, and local snapshots live under the persistent `/app/data` mount. Microgarden can own hostname routing, TLS, lifecycle, and resource limits without Flowerpress needing to know that Microgarden exists.

## Production with Microgarden

Publish or select a versioned Flowerpress image, then configure the Microgarden application with:

```text
internal port     8080
persistent path   /app/data
health check      GET /healthz
readiness check   GET /readyz
```

The minimum production environment is:

```dotenv
APP_ENV=production
HTTP_ADDR=:8080
DATA_DIR=/app/data
BASE_URL=https://www.example.com
COOKIE_SECURE=true
TRUST_PROXY=true
SESSION_SECRET=<at least 32 random characters>
SETUP_TOKEN=<at least 24 random characters until first registration>
```

`BASE_URL` is the canonical public origin. Flowerpress does not need Microgarden credentials, its deployment ID, Caddy configuration, Docker socket access, or a shared database. Microgarden should mount `/app/data` from durable storage and route the public hostname to port 8080.

See [MICROGARDEN.md](docs/MICROGARDEN.md) for the runtime contract and [DEPLOYMENT.md](docs/DEPLOYMENT.md) for upgrades, backups, and the optional standalone deployment.

## Standalone production

The existing Caddy + Docker Compose deployment remains available for installations that do not use Microgarden:

```bash
cp .env.example .env
openssl rand -base64 48   # SESSION_SECRET
openssl rand -base64 32   # SETUP_TOKEN
# edit APP_IMAGE, SITE_ADDRESS, BASE_URL, SESSION_SECRET, and SETUP_TOKEN
chmod 600 .env
./deploy.sh
```

In standalone mode Caddy obtains and renews HTTPS certificates. `SITE_ADDRESS` is only required by this bundled proxy path; Flowerpress itself requires only `BASE_URL` in production.

## Local development

Requirements: Go 1.26+, a C compiler and SQLite development library, Node.js 22 or 24, npm, and optionally ImageMagick, FFmpeg, and Poppler for local media processing.

```bash
cp backend/.env.example backend/.env
npm --prefix frontend install --no-audit --no-fund
make dev
```

`make dev` enables an idempotent development-only seed account so a fresh local database does not require first-run registration. Sign in at `http://localhost:5173/login` with `dev` / `flowerpress123`. If that user already exists, startup leaves it unchanged. The seed is rejected unless `APP_ENV=development`. Vite proxies `/api` and `/uploads` to `http://localhost:8080`.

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

Projects support Article, Collection, and Artifact structures; generated resource names; optional custom slugs; permanent URL aliases; draft/published/unlisted/scheduled/archived states; password protection; expiring review links; revisions; published-version locking; optional public backlinks; groups; exhibitions; and several collection presentation modes. Drafts may be saved without a description or body. Descriptions remain optional when publishing, while Articles and Collections require body content and Artifacts require at least one media object. Project and About text use a shared Markdown editor with headings, lists, tables, blockquotes, fenced code, task lists, footnotes, underline syntax, stable internal project references, alignment blocks, previews, and article page breaks. Article reading mode is selected by the author. Images support titles, dates, descriptions, alt text, focal points, responsive derivatives, deduplication, opt-in embedded capture dates, contact sheets, deep links, numeric/drag sequencing, and fit/actual/inspect lightbox modes.

Projects can also host protected assets. ZIP and ODT files remain download-only; PDF files open in an authorization-gated viewer; TXT files can be shown inline or in a viewer; MP3, WAV, and FLAC files use a native in-browser audio player. Originals are preserved, WAV/FLAC uploads receive bounded MP3 playback derivatives, byte-range requests enable seeking, and every asset inherits the project’s publication, password, and review-link rules.

The metadata panel appears as a dismissible overlay above the lightbox image. Fit and inspect modes keep images centered. Adjacent images are preloaded.

The garden retains its earlier browser-local presentation and the visible origin symbols `ꕥ`, `𖧷`, and `𖤓`. Seeds are reproducible; environmental traits, lineages, seasons, specimen states, annotations, and pressed notebook specimens add variation. Natural growth remains a five-second tick; manual pause/advance controls are not exposed.

The account workspace includes media management, bulk editing, a featured archive arrangement, archive-wide health/repair, deployment status, immutable manifests, static-site export, verified restore rehearsal, and an audit log.

## Storage

Application state is stored transactionally in SQLite using WAL mode, foreign keys, full synchronous writes, and a busy timeout. A legacy `data/database.json` is imported once when no SQLite database exists, then renamed to `database.json.migrated`.

Uploaded originals remain under `data/uploads`. Animated GIF originals retain every frame, receive animation metadata and a static PNG poster, and use animation-preserving derivatives when ImageMagick is available. ImageMagick generates bounded 640, 1280, and 1920 pixel derivatives when available. FFmpeg generates browser playback copies for WAV and FLAC audio, while `pdfinfo` records PDF page counts. Uploads are signature-checked, size-limited, randomly named, deduplicated by SHA-256, and constrained by a total archive quota. ODT files are retained unchanged and are never converted or unpacked for display.

## Public routes

- `/projects` — visual archive
- `/projects/:key` — canonical resource, custom slug, or permanent historical alias
- `/exhibitions` and `/exhibitions/:slug`
- `/about/`
- `/flowers/` — browser-local deterministic garden
- `/login`, `/register`, `/reset-password`
- `/account` and owner administration routes

`/archive` remains a compatibility redirect to `/projects`; the header label is aesthetic only.

The `/house` route is the archive's visual relationship map. Every rendered instance of the word `house` is styled in baby blue, underlined, and linked to this route; it is otherwise absent from the standard navigation. A central Flowerpress node connects the ordinary public graph, while Artifact nodes and their media move on independent elliptical orbits. The route uses `noindex`, and protected project contents are excluded. The owner can edit the Flowerpress node description and date in site settings and use a House-only node-card dashboard to override card information, add comments, hide the immediate-associations section without changing the graph, and hide selected graph associations. `/internal-topology` remains only as a compatibility redirect.

## Flowerpress Markdown extensions

In addition to the supported CommonMark-style and selected GFM syntax, Flowerpress provides underline syntax, stable archive references, and authored layout directives:

```markdown
++underlined text++

[[project:42|link label]]
[[project:current-resource-key|link label]]
[[image:project-image-id|image label]]

::: align-center
A centered paragraph or block.
:::

::: pagebreak
```

Numeric project references resolve through `/project-id/:id`, so changing a public slug does not break the link. Article page breaks create stable `?page=N` reading routes when the author selects Paged mode. Continuous mode renders one document without exposing a visitor-side mode switch. Printing always renders the complete article.

## Operations

Machine endpoints:

```text
GET /healthz   process health plus application version/commit
GET /readyz    SQLite/storage readiness; returns 503 while restoring or shutting down
```

The legacy `/api/healthz` and `/api/readyz` aliases remain available for compatibility.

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

The owner interface includes collection sequence review and undo, an expanded contact-sheet workstation, audio waveform playback, isolated restore rehearsal, a deployment-readiness report, seed-notebook lineage, and read-only garden snapshots. Artifact editing begins with an explicit `image`, `audio`, or `file` subtype and exposes only the relevant media controls. It supports up to three image subjects or one protected audio/file asset, never both at once. Diptychs can be side by side or stacked, triptychs use three vertical panels, image information can be omitted from the public Artifact surface while remaining available in the lightbox, and a dedicated thumbnail can act as an audio cover or file icon with favicon fallback. First-run setup configures the sole owner, recovery key, site title, optional avatar, and environment checks.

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
