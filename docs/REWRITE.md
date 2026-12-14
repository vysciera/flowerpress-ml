# Flowerpress rewrite

The backend is rebuilt from the Flowerpress design record (Sovereign / Witness
/ membrane; node-first graph; three media layers). The Vue frontend keeps its
visual language and is rewired to the new API. The branch starts from v81
(`canonical-v8`), which it replaces; there is no import from v81 data.

Constraints kept from the project:

- **Dependencies:** Go standard library only, with SQLite through cgo. The
  frontend stays Vue + Vite.
- **Runtime:** one process, one owner, and everything persistent under
  `DATA_DIR`.
- **Deployment:** the Dendrophylax runtime contract is unchanged (port 8080,
  `/healthz`, `/readyz`, `/app/data`, SIGTERM).

## Storage

SQLite (WAL, foreign keys, `synchronous=FULL`) at `DATA_DIR/flowerpress.db`.
Schema migrations are numbered and run at start.

| Table | Holds |
|---|---|
| `owner` | the single account: username, password hash, recovery-key hash, session version, avatar material |
| `nodes` | every resource: `id`, `kind`, `form`, `key` (route name), `slug`, `title`, `summary`, `body`, `date`, `attributes` (JSON, validated per kind), `cover` (→ photograph node), publication fields, `sort_order`, `published_revision`, timestamps |
| `node_aliases` | earlier keys and slugs → node, so old URLs keep resolving |
| `edges` | `source`, `target`, `kind` (`contains`, `precedes`, `derives`, `references`, `relates`), `label`, `directed`, `position`, `joined` (spread flag), `context` (JSON), `visibility`, `derived` |
| `materials` | content-addressed bytes, keyed by SHA-256, with facts derived from them: MIME, size, dimensions, duration, frames, pages, EXIF |
| `renditions` | per material and name (`w640`, `w1280`, `w1920`, `full`, `poster`, `playback`): status, MIME, dimensions, size |
| `links` | node → material with a role (`subject`, `audio`, `file`), `position` and `context` (per-use overrides) |
| `revisions` | numbered snapshots of a node's content (fields, attributes, its `contains` edges and links) |
| `published` | the Witness copy of each published node: the projected snapshot, plus the keys its text references |
| `review_links` | hashed tokens per node, with label, expiry, revocation and last use |
| `settings` | site, about, house, listening and showcase settings, as JSON per key |
| `listening_*` | Last.fm snapshot, publication history, MOTDs |
| `audit` | owner actions |
| `jobs` | durable rendition jobs |

Files are written to temp, hashed, fsynced, then renamed into
`DATA_DIR/objects/ab/cdef…` if absent. Renditions live under
`DATA_DIR/renditions/<sha>/<name>.<ext>` and can always be regenerated.

## Kinds

Kinds are a presentation contract: the frontend switches on `kind`, and each
kind keeps its own look.

| Kind | Forms | Attributes |
|---|---|---|
| `project` | `document`, `photographic` | photographic: `views.default`, `views.alternates`, `grid_columns` |
| `article` | `paged`, `continuous` | — |
| `artifact` | `image`, `audio`, `file` | `layout` (`single`, `diptych`, `diptych-stacked`, `triptych`), `hide_image_info` |
| `exhibition` | — | `starts_at`, `ends_at` |
| `photograph` | — | `caption`, `alt` (defaults for every use) |
| `application` | — | `deployment` (reference), `url`; status is a cached, timestamped snapshot that is never typed in, and reads `unknown` until a source exists |

Every kind also takes `hide_backlinks` and `discovery` (title, description,
canonical URL, social title, description and image, indexing).

Collections are gone. An ordered set of things is a node that `contains` them.

## Graph

- **`contains`:** ordered by `position`, with per-item `context` (a caption,
  a width, and the spread note on a run's first member). `joined` marks an
  item as part of the previous item's spread. A run is at most three items,
  and runs are contiguous by construction.
- **`precedes`** is read backwards as "follows". **`derives`** is read
  backwards as "source of".
- **`references`** come only from text (`[[project:key]]`, `[[image:key]]`).
  They are stored as `derived` and never overwrite authored edges.
- **`relates`** is symmetric, unless `directed` is set (for labels like
  "haunts").
- **Labels** are free text. A console offers rename, merge and usage counts.
- **Visibility** is per node and per edge. An edge from a visible node to a
  hidden one shows the Witness a placeholder that reveals nothing: no id, kind
  or date.
- **The central Flowerpress node** in House is drawn by the frontend and is
  not stored.

## Publication and the membrane

- **Lifecycle** is `draft`, `published` or `archived`. **Visibility** is
  `public`, `unlisted` or `private`. Publishing and unpublishing can be
  scheduled, and a password (with a hint) is optional.
- **Published versions are locked.** Publishing a node snapshots it into
  `published`, and the Witness reads only that copy. Edits after that are a
  working copy until the node is published again.
- **The Witness sees a node** only when it is published, inside its schedule,
  and not private. A password-protected node also needs that node's unlock
  cookie or a valid review token.
- **Bytes are served only through a visible node.** A material is reachable
  if a visible node links to it, contains a photograph that does, uses one as
  its cover, or references one.
  - Every request is checked.
  - Responses support Range, and checked content-addressed responses are
    cached forever.
- **The Witness never receives originals.** Full-size views use the `full`
  rendition, which has its EXIF stripped. Originals are for the owner only.
- **Photographs have no publication state of their own.** A photograph is
  visible exactly where a published node shows it.

## Media

- **Upload.** Bytes are sniffed against an allowlist: JPEG, PNG, GIF, WebP,
  MP3, WAV, FLAC, PDF, TXT, ZIP and ODT. Uploads are size-limited and
  deduplicated by hash.
- **Inspection** is done in Go:
  - image dimensions from the headers;
  - EXIF date, camera, lens, exposure, ISO and orientation;
  - GIF frame count and duration;
  - PDF page count and WAV duration.
- **Renditions** are made by a background worker with a durable queue.
  - JPEG, PNG and GIF are decoded with the standard library, oriented,
    resampled in Go, and encoded as JPEG (or PNG when there is transparency).
  - Animated GIFs get a poster frame.
  - Formats Go can't decode (WebP, for example) and audio playback copies
    (WAV and FLAC to MP3) use ImageMagick or ffmpeg when they are present.
    When they aren't, the rendition is marked unsupported.
  - This seam is where orichrome will plug in.
- **Deleting a material** quarantines it, then commits. Garbage collection
  removes objects and renditions that nothing links to.

## API

Owner endpoints need a session. Unsafe methods need the CSRF cookie and
header pair.

| Area | Endpoints |
|---|---|
| Session | `GET /api/session`, `POST /api/setup`, `POST /api/login`, `POST /api/logout`, `POST /api/recover`, `PUT /api/account` |
| Nodes (owner) | `GET/POST /api/nodes`, `GET/PUT/DELETE /api/nodes/{id}`, `POST /api/nodes/{id}/publish`, `…/unpublish`, `…/archive`, `GET /api/nodes/{id}/revisions`, `POST …/revisions/{n}/restore`, review links under `…/review-links` |
| Edges (owner) | `GET/POST /api/edges`, `PUT/DELETE /api/edges/{id}`, `PUT /api/nodes/{id}/contents` (replaces the ordered `contains` list), `GET /api/labels`, `POST /api/labels/rename` |
| Media (owner) | `POST /api/materials` (upload), `GET /api/materials`, `GET/DELETE /api/materials/{sha}`, `PUT /api/nodes/{id}/links` |
| Witness | `GET /api/w/nodes?kind=…`, `GET /api/w/nodes/{key}` (by key, slug or alias), `POST /api/w/nodes/{key}/unlock`, `GET /api/w/house`, `GET /api/w/about`, `GET /api/w/site`, `GET /api/w/listening` |
| Bytes | `GET /m/{sha}/{rendition}`; `original` is owner-only |
| Site | `/feed.xml`, `/sitemap.xml`, `/robots.txt`, `/site.webmanifest`, `/favicon.ico`, `/healthz`, `/readyz` |
| Operations | `POST /api/backups`, `GET /api/backups`, `GET /api/export` (ZIP of originals + database rows), `GET /api/health/archive`, `GET /api/audit` |

## Status

Kept up to date as milestones land.

- [x] M1 foundation: SQLite binding, migrations, config, owner auth, sessions and CSRF, health, settings
- [x] M2 graph: nodes, edges, kinds, publication, revisions, aliases, review links, membrane projection
- [x] M3 media: materials, renditions, links, gated bytes
- [x] M4 features (backend): photographic, articles, exhibitions, artifacts, applications, House, About and site, feeds, Last.fm, backups and export
  - Not carried over: bulk editing and collections.
  - Snapshots hard-link the immutable originals, so they protect against deletion and replacement but not against the disk itself. Keep an off-host copy with `ops/backup.sh`.
- [x] M5 frontend rewired: public views read Witness views through
  `frontend/src/lib/flowerpress.js`; one `NodeEditor` edits every kind; the
  owner pages use the new endpoints. Collections and bulk editing are retired.
- [x] M6 packaging: slimmer runtime image (fonts, Poppler and the contact-sheet
  settings gone; ImageMagick and ffmpeg stay, both optional), env examples, docs. End-to-end run against
  the built binary: setup, upload, publish, membrane checks (drafts 404,
  originals refused, `/uploads/` gone, working copy invisible), snapshot,
  verify and offline restore. The v81 design notes are kept in `docs/v81/`.
  - Not run here: the Docker build itself (base images could not be pulled in
    the build environment). The first Dendrophylax build is its first real run.
- [x] M7 operations brought back from v81, rebuilt:
  - **Operations runner.** Repair, database maintenance and rehearsals run in
    the background, one at a time; archive health polls `GET /api/operations`
    and shows the last result of each kind (kept in settings).
  - **Database maintenance.** check (full integrity and foreign keys),
    checkpoint, analyze, optimize, vacuum. Nothing runs on its own.
  - **Repair.** Missing originals come back from any snapshot that holds a
    good copy; with *verify*, every original is hashed and damaged ones move
    to `damaged/` before the same search. Lost, failed or stalled renditions
    are requeued, `references` edges are re-derived from text, and stale
    upload leftovers removed. What can't be put back is listed by title.
    Hard-linked snapshots share the library's files, so a file damaged in
    place is damaged in them too; only a copied snapshot or the export helps.
  - **Exports carry a manifest** (format, schema, database checksum, the
    originals). Older exports without one still import, with a note.
  - **Import at registration.** Instead of creating an account, the first
    page takes the setup token and an export ZIP (`POST /api/setup/import`,
    token in `X-Setup-Token`). It unpacks on the data volume, checks every
    checksum, that this version opens the database, its integrity, an owner
    and an original for every material, then moves the originals in by hard
    link and copies the database in one transaction. The owner and their
    password come from the export. Refused once an owner exists, and for
    damaged, incomplete or foreign archives (v81 site archives included),
    leaving nothing behind. `neworigami import <zip>` does the same offline.
  - **Restore rehearsal** of a snapshot or of an uploaded export: the same
    checks in a scratch directory, nothing live touched.
    `neworigami rehearse <snapshot|zip>` offline.
  - **Static-site export.** `GET /api/export/static` (and `neworigami
    static-export`) writes plain HTML built from the Witness views as an
    anonymous visitor: published, open pages only; renditions only (never an
    image original); files and audio where the Witness may have them; links
    relative, so it works from a folder or `file://`; a manifest with
    checksums. `internal/markdown` ports the editor's Markdown for it.
  - **Contact sheet workstation**, in the browser as the design record
    planned (`lib/contactsheet.js`): select, order and proof photographs,
    v81's presets (sequence, darkroom, archive, review, study), Letter, A4
    or A3 at 200 dpi, several pages when needed, labels including file name
    and dimensions, annotation rules. Exports PDF (one JPEG per page),
    JPEG pages or a PNG (transparent paper), or saves the sheet to media.
    Presets are kept at `/api/settings/contact-sheet`. No server image tools.
  - Checked in a real browser against two servers: workstation preview and
    PDF, repair, check, both rehearsals, import into a fresh server and
    sign-in with the imported account, and the static site from disk.
