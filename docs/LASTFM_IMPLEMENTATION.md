# Last.fm listening implementation

## Configuration

Set the server-side API key:

```env
LASTFM_API_KEY=
LASTFM_USER_AGENT=
```

`LASTFM_USER_AGENT` is optional. The application otherwise emits an identifiable user agent containing the application version and `BASE_URL`.

The owner signs in and opens `/account/transmissions` to save the Last.fm username. No OAuth callback, Last.fm secret, or user session token is required for reading public recent scrobbles.

## Publication model

The integration is deliberately editorial and bounded:

1. The owner retrieves recent scrobbles or a rolling seven-day top-track chart from `user.getTopTracks` (`period=7day`, `limit=17`).
2. The owner publishes one recent result or atomically replaces the weekly showcase with its top seventeen tracks.
3. The owner may maintain up to fifty MOTDs and choose recent, weekly, MOTD-only, or hidden mode.
4. Visitors read only the saved transmission from `/api/listening`.
5. Last.fm is never called during a visitor page load.

The separate `/account/scroll-laboratory` view controls field order, presets, custom token templates, scrolling and station modes, direction, exact passage duration, rotation order, one-to-1,440-minute track cycles, MOTD probability, line treatment, hover behavior, and Last.fm-link presentation.

The public response contains only track, artist, album, source, and the Last.fm catalogue URL. Listening and publication timestamps remain private to the dashboard.

## Routes

Public:

- `GET /api/listening`

Owner UI:

- `/account/transmissions`
- `/account/scroll-laboratory`

Owner API:

- `GET /api/account/listening`
- `PUT /api/account/listening/settings`
- `POST /api/account/listening/refresh`
- `POST /api/account/listening/publish-latest`
- `POST /api/account/listening/publish`
- `PUT /api/account/listening/visibility`
- `DELETE /api/account/listening`
- `POST /api/account/listening/history/{id}/publish`
- `DELETE /api/account/listening/history/{id}`
- `POST /api/account/transmissions/diagnostics`
- `PUT /api/account/transmissions/mode`
- `POST /api/account/transmissions/weekly/preview`
- `POST /api/account/transmissions/weekly/replace`
- `DELETE /api/account/transmissions/weekly`
- MOTD create, update, delete, and clear routes under `/api/account/transmissions/motds`
- `GET|PUT /api/account/scroll-laboratory`

All mutating routes use the existing CSRF and owner-session middleware.

## Public treatment

The strip appears immediately above the footer with configurable top and bottom rules. Depending on the saved composition, it may contain track metadata, weekly rank, and an enabled MOTD:

```text
Track — Artist · Album 𖧷 message of the day
```

The fixed `𖧷 last.fm` link opens the active Last.fm catalogue page. Hover does not stop the transmission. The moving field and the fixed Last.fm anchor invert independently, so hovering one does not alter the other. Reduced-motion preferences remove continuous motion.

## Stored data

The SQLite application state retains:

- Last.fm username
- last check timestamp and private error state
- current recent publication or bounded weekly top-17 showcase
- MOTDs and transmission mode
- scroll-laboratory composition and timing
- up to fifty publication-history entries

The API key remains in the environment and is not stored or included in backups. Site content exports include the username and publication state so the listening strip can be restored with the archive.
