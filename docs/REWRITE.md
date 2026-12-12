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
  - Not carried over yet:
    - bulk editing;
    - the contact-sheet workstation (moving to the browser, per the design record);
    - static-site export and restore rehearsal;
    - restoring an uploaded site archive from the dashboard (`restore-backup` covers it offline).
  - Snapshots hard-link the immutable originals, so they protect against deletion and replacement but not against the disk itself. Keep an off-host copy with `ops/backup.sh`.
- [x] M5 frontend rewired: public views read Witness views through
  `frontend/src/lib/flowerpress.js`; one `NodeEditor` edits every kind; the
  owner pages use the new endpoints. Retired with the backend features above:
  collections, bulk editing, the contact-sheet workstation, archive import at
  registration, restore rehearsal, repair and database-maintenance buttons.
- [x] M6 packaging: slimmer runtime image (fonts, Poppler and the contact-sheet
  settings gone; ImageMagick and ffmpeg stay, both optional), env examples, docs. End-to-end run against
  the built binary: setup, upload, publish, membrane checks (drafts 404,
  originals refused, `/uploads/` gone, working copy invisible), snapshot,
  verify and offline restore. The v81 design notes are kept in `docs/v81/`.
  - Not run here: the Docker build itself (base images could not be pulled in
    the build environment). The first Dendrophylax build is its first real run.
