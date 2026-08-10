# Docker image and deployment audit

## Corrections included

### Last.fm egress

The application previously joined only the `private` Compose network, which is marked `internal: true`. That isolates Caddy-to-application traffic but also prevents the Go process from reaching the Last.fm API.

The application now joins a second `egress` bridge. This bridge provides outbound DNS/HTTPS access without publishing port 8080 to the host. Caddy remains the only service with host ports.

### Release-tag compatibility

The release workflow now publishes:

- the normalized semantic version, such as `0.1.3`;
- the literal Git tag, such as `v0.1.3`;
- the commit SHA tag.

Mutable `latest` publication is disabled to match `deploy.sh`, which already refuses to deploy `latest`.

## Preserved intentionally

The deployment command remains:

```sh
docker compose run --rm --no-deps caddy caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
```

This is retained as the known Apple Silicon-compatible validation path for this project.

## No conflict found

- Last.fm adds no frontend or Go module dependencies.
- `LASTFM_API_KEY` and `LASTFM_USER_AGENT` are supplied at runtime through `.env`; `.dockerignore` prevents `.env` from entering the image build context.
- The existing read-only root filesystem, non-root user, `/tmp` tmpfs, and `/app/data` volume remain compatible.
- Health and readiness checks do not depend on Last.fm availability.
- Existing SQLite state opens normally; the listening fields are repaired to safe defaults and require no manual migration.
- The multi-architecture release remains targeted at `linux/amd64` and `linux/arm64`.

## Required release step

The existing `v0.1.2` image cannot contain this new code. Publish a new Git tag, preferably `v0.1.3` or later, and update `APP_IMAGE` to either the resulting version tag or image digest.

Before deployment, add:

```env
LASTFM_API_KEY=
LASTFM_USER_AGENT=
```

`LASTFM_USER_AGENT` is optional. The Last.fm username is saved by the owner at `/account/transmissions` after deployment.

## Validation performed

- backend tests passed for `cmd/server`, `internal/auth`, `internal/httpapi`, and `internal/store`;
- `go vet ./...` passed;
- the frontend source checker passed across 37 Vue components and 10 JavaScript modules;
- Compose, workflow YAML, and the complete stylesheet parsed without errors;
- whitespace/error-marker validation passed.

A full local Vite/Docker build was not available in the execution environment because its internal npm mirror did not contain the newly pinned public packages. The lockfile versions exist in the public npm registry; the GitHub CI and release jobs remain the authoritative production image build checks.
