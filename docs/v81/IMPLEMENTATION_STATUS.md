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
- `CGO_ENABLED=1 go vet ./...`
- dependency-free Vue SFC/source checks
- Markdown renderer and article page-break assertions

## Last.fm listening integration and dashboard expansion

Implemented:

- Last.fm-only recent listening integration; no Spotify routes, credentials, or OAuth flow
- server-side `user.getRecentTracks` client with an identifiable user agent and bounded request timeout
- owner-configured Last.fm username and environment-configured API key
- manual refresh, publication, visibility, history, weekly showcase, and MOTD controls
- locally stored public listening snapshot with no visitor-time Last.fm requests
- public scrolling strip above the footer with a fixed Last.fm link
- dedicated `/account/transmissions` and `/account/scroll-laboratory` workspaces
- archive export/restore support for Last.fm settings and publication history
- regression tests for normalization, persistence, retrieval, publication, and visibility

## Editor, publication, Artifact, and House revision

Implemented:

- first-class animated GIF inspection with frame count, duration, preserved animation derivatives, reduced-motion poster frames, and cleanup/export coverage
- shared project/About Markdown editor with headings, alignment blocks, tables, task lists, footnotes, code, underline, previews, keyboard shortcuts, and reading statistics
- drafts may be saved without description or body; descriptions remain optional for publication
- publication validation requires body content for Articles/Collections and media for Artifacts
- capture-date metadata import defaults to off
- author-controlled Paged/Continuous Article reading mode with authored page breaks and no visitor mode selector
- optional public visibility for the `referenced by` section
- mint Article, baby-blue Collection, and vivid-red Artifact type labels
- media-first Artifact creation, editing, preview, and public views with explicit image/audio/file subtypes, subtype-specific controls, mutually exclusive media, optional public image information, untitled defaults, side-by-side/stacked diptychs, fixed triptychs, and favicon fallbacks
- restored earlier browser-local garden implementation
- removed the separate archive index/search route and visitor entry
- `/house` graph with a favicon-based central Flowerpress node, real semantic relationships, stable non-overlapping layout, ambient drift, clickable Artifact orbits, stationary enlarged node cards, and a bounded canvas
- Article double-circle, Collection empty-circle, and Exhibition `ⓘ` graph symbols
- independent slow Artifact host/satellite orbits with deterministic flower and satellite glyphs
- owner-only House dashboard for card metadata, visitor comments, card-only immediate-association visibility, and per-edge graph visibility, plus Flowerpress description/date settings
- automatic baby-blue, underlined `/house` links for textual instances of the word `house`
- protected content excluded from House output; compatibility aliases retained for the old topology route/API

Validation performed for this revision:

- full Go test suite
- `go vet ./...`
- Vue source-component validation across 40 components and 11 JavaScript modules
- Markdown renderer and page-break checks

A production Vite bundle requires installed npm dependencies. Run `npm install --legacy-peer-deps --include=optional && npm run build` in a networked development or CI environment before release when the bundle has not been regenerated locally.
