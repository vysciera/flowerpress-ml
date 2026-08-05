# Implementation status

Implemented and validated:

- SQLite persistence and verified archive restoration
- server-local site backups with dashboard controls
- Poppler/PDF inspection path resilience
- default and owner-selected favicon support
- contact-sheet sequence fallback loading
- collection image organizer workstation
- collapsed current-image editor and simplified image controls
- cleaned EXIF publication controls
- human-readable storage reporting
- updated dashboard administration ordering
- first-run spacing and waveform hover corrections

Validation performed:

- `CGO_ENABLED=1 go test -count=1 ./...`
- `CGO_ENABLED=1 go test -race -count=1 ./...`
- `CGO_ENABLED=1 go vet ./...`
- production backend compilation
- frontend SFC/source check across 34 Vue components and 9 JavaScript modules
- CSS parse validation
- favicon and local-backup regression test

## Last.fm listening integration and dashboard expansion

Implemented:

- Last.fm-only recent listening integration; no Spotify routes, credentials, or OAuth flow
- server-side `user.getRecentTracks` client with an identifiable user agent and bounded request timeout
- owner-configured Last.fm username and environment-configured API key
- manual refresh, publish-newest, publish-selected, hide, show, clear, republish, and history deletion controls
- locally stored public listening snapshot with no visitor-time Last.fm requests
- public scrolling strip above the footer with solid top/bottom rules and fixed `𖧷 last.fm` link
- dedicated `/account/transmissions` workspace with operational diagnostics, recent scrobbles, weekly top-17 showcase, MOTDs, public modes, and bounded publication history
- expanded account dashboard totals and listening status summary
- archive export/restore support for Last.fm settings and listening publication history
- regression tests for normalization, persistence, API retrieval, publication, visibility, and public timestamp omission
- dedicated outbound Compose network for Last.fm while preserving Caddy as the sole inbound service
- dual normalized/literal release tags with mutable `latest` publication disabled
