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

SQLite deliberately stores the normalized application state as one transactional document inside an `app_state` table. This preserves the existing domain/store API while replacing unsafe whole-file JSON writes with database transactions, WAL recovery, integrity checks, schema migrations, and consistent live backups. It remains a one-process design.

## Frontend

Vue remains source-separated for development but is compiled and embedded in the production Go binary. The UI is desktop-only. Route state, sessions, previews, confirmations, and the lightbox use small local modules rather than a large router/store dependency.

## Media

Originals are random-named and content-validated. SHA-256 detects duplicate bytes. Technical metadata and responsive derivatives are associated with media records. ImageMagick execution is timed, policy-constrained, and serialized.

## Trust boundary

Caddy is the only service with published host ports. The application remains on the private Caddy-to-app network and also joins an outbound-only bridge for Last.fm API access; joining that bridge does not publish the application port. Unsafe same-origin requests require a signed session where applicable and a matching CSRF cookie/header pair. Public password/review access is narrowly scoped to the requested project.
