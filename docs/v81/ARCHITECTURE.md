# Architecture

```text
Browser
  -> Caddy (TLS, compression, body boundary, access log)
  -> one Go process
       embedded Vue assets and SPA fallback
       authentication, CSRF, API, uploads
       synchronous bounded image pipeline
       backup/verification commands
  -> SQLite + local originals/derivatives
```

## Backend

- `cmd/server`: environment validation, embedded frontend, lifecycle, backups, graceful shutdown.
- `internal/auth`: password/recovery hashing, signed versioned sessions, CSRF cookies.
- `internal/httpapi`: routes, authorization, rate limits, upload validation, media processing, archive diagnostics, export/restore.
- `internal/store`: normalized domain state, route invariants, revisions, audits, SQLite transactions and live backups.

SQLite now stores Flowerpress as relational domain rows rather than one serialized application-state document. Canonical resources, typed relationships, ordered memberships, Photographs, Collections, users, and review access are columnar tables with foreign-key/index support. Projects, Exhibitions, and MediaAssets have independently keyed/queryable rows while their wide nested presentation payloads remain per-row JSON during the staged migration. Historical snapshots and presentation-heavy settings also remain JSON inside dedicated rows where relational decomposition would not improve current queries.

Canonical databases do not contain or read `app_state`. Historical JSON, serialized SQLite, older relational schemas, and canonical-v7 are understood only by the explicit `neworigami migrate` command. Normal Store startup now requires storage marker `canonical-v8` and schema version 8. v8 adds `media_placements`, which gives Project/Article image placements an explicit foreign-key link to `media_assets`; runtime no longer uses path equality as the canonical identity for those placements. SQLite remains WAL-backed and uses full synchronous writes, integrity checks, transactionally consistent live backups, and a one-process application design.

Publication/access state is relational and orthogonal to content type. `resource_publication` records lifecycle, visibility, availability, publish/unpublish scheduling, and publication/archive timestamps by canonical resource ID. Public route policy distinguishes viewability from discoverability, while owner/review capability access is evaluated separately. There is no legacy Project/Exhibition status authority or runtime projection in v7.

## Frontend

Vue remains source-separated for development but is compiled and embedded in the production Go binary. The UI is desktop-only. Route state, sessions, previews, confirmations, and the lightbox use small local modules rather than a large router/store dependency.

## Media

Originals are random-named and content-validated. SHA-256 detects duplicate bytes. Technical metadata and responsive derivatives are associated with media records. ImageMagick execution is timed, policy-constrained, and serialized.

## Trust boundary

Caddy is the only service with published host ports. The application remains on the private Caddy-to-app network and also joins an outbound-only bridge for Last.fm API access; joining that bridge does not publish the application port. Unsafe same-origin requests require a signed session where applicable and a matching CSRF cookie/header pair. Public password/review access is narrowly scoped to the requested project.

## Incremental relational writes (`new-internal.6.1`)

SQLite is the durable canonical store while the Go `Store` remains the in-memory read/domain model. Runtime mutations commit through domain-specific transactions and update only the affected rows or small relational subgraph. Complete relational reconstruction is reserved for explicit migration and archive restore/recovery boundaries.

This means a Media metadata edit updates its `media_assets` row; a Project save updates its Project/resource/publication/revision rows plus affected graph state; Collection and composition reordering updates membership state; House and listening systems persist only their own tables. Runtime persistence errors restore the in-memory Store from the last committed SQLite state before returning.
