## v0.7.2 archive reconciliation hardening

- Site-archive restore now treats `uploads/` as replacement state rather than merging archive files into the existing upload tree. A stale local file therefore cannot conceal an original that is absent from the archive.
- Missing originals are reconciled into usable canonical state during restore and manual **repair archive**: project image/file references are detached, missing retained versions are removed, orphaned MediaAsset/Photograph identities are removed, and missing generated derivatives are cleared for regeneration.
- Archive health marks missing originals/project files as automatically repairable.
- **Delete all projects** now cascades through project-authored Photograph identities and removes their MediaAssets once no other archive surface uses them, preventing non-zero usage ghosts in Bulk Editing.
- Bulk Editing now has an explicit **delete selected images + all references** recovery action. It uses the same canonical reconciler to remove selected MediaAssets even when stale Photograph/reference usage prevents ordinary zero-usage deletion, while clearly warning that structured references will be detached.
- Site-archive and local-backup creation refuse to emit an archive with a missing required original and return a repair-first conflict instead of silently writing an internally broken ZIP.
- Restore clears an old owner avatar when the imported archive intentionally has none, matching exact upload-tree replacement semantics.
- Added regressions covering damaged archive restore, stale-upload masking, existing ghost repair, post-repair export, project-wide media cleanup, and empty-avatar restore.

## v0.7.1 release hardening

- Standard Document projects retain the compact floated-thumbnail reading layout even when prose contains unusually long unbroken tokens; Document `reader` presentation now uses the wider reader treatment rather than silently rendering as Standard.
- Project and Article descriptions remain metadata for indexes/discovery/editor use but are no longer duplicated into visitor detail views or their live previews.
- Verified SQLite backups are reopened through immutable URI mode, so restore rehearsals and pre-restore safety snapshots do not require WAL/SHM sidecars beside the staged database. This fixes the production `verify sqlite backup: ... unable to open database file` failure that blocked restore rehearsal, local-backup restore, and uploaded v7 archive restore.
- Database maintenance now finishes with a TRUNCATE checkpoint after recording its maintenance marker, so Analyze/Optimize (and the other explicit maintenance actions) do not leave WAL growth behind.
- Added regressions for isolated restore rehearsal, v7 archive round-trip restore, immutable backup verification, and zero-WAL maintenance completion.

# Image organization, recovery, and deployment revision

This revision consolidates collection sequencing and strengthens the single-user deployment workflow.

- PDF page inspection now resolves `PDFINFO_BIN`, Homebrew paths, and standard Linux paths. Docker sets the Poppler executable explicitly.
- The first-run profile workspace has larger inner and outer spacing so its controls no longer collide with the containing panels.
- Contact-sheet workstations recover saved collection images from the project API when prop data is not yet available. The sequence list now populates reliably, with additional preview/export spacing.
- Waveform hover and focus states use a very light translucent gray rather than the global black button hover.
- The supplied TEOD image is the default multi-resolution favicon. First-run registration accepts an optional, validated `favicon.ico`, which is persisted with uploads and included in site archives.
- Saved current images begin collapsed. Their cards no longer expose select, drag, or numeric position controls.
- The old image sort toolbar has been replaced by an `organize` workstation with selectable thumbnails, drag ordering, title/date/reverse sorting, and a live sequence preview.
- Embedded capture-date and camera/lens controls now use a dedicated, cleaner metadata panel.
- The account dashboard now includes a server-local backup panel with create/update and restore actions. Local restores run the normal verification and derivative-repair workflow.
- Site administration links now appear in the requested paired order.
- Disk, restore, and backup sizes are displayed as KB, MB, or GB where appropriate.

The default public favicon remains available even when the owner does not upload a custom icon during setup.

## Recovery/profile and contact-sheet correction

- Centered the recovery stage within the authenticated header width and kept the recovery-key confirmation on one aligned line.
- Converted first-run setup panels, controls, previews, and actions to dotted framing.
- Increased the profile stage's outer and inner padding.
- Moved custom favicon selection from account registration to the profile stage and added a live preview of the currently active favicon.
- Added an authenticated favicon update endpoint while retaining the bundled TEOD icon as the default.
- Prevented contact-sheet sequence rows from overlapping the saved-preset panel.
- Removed browser-local contact-sheet export history and moved JPEG/PDF actions to a dedicated far-right export footer.
- Contact-sheet JPEGs are now composed onto the requested Letter/A4/A3 portrait or landscape page canvas, so preview orientation and export orientation match.
- Added regression coverage for authenticated favicon updates and contact-sheet page orientation.

## Recovery, archive import, and image organization update

- Restored the visible recovery-key confirmation checkbox and enforced dotted first-run borders.
- Added first-run archive import to the environment-readiness stage using the existing protected restore endpoint.
- Unified existing, reused, and newly uploaded project images under the same collapsible current-images manager.
- Removed per-image position and arrow controls from project creation/editing and routed sequencing through the organizer workstation.
- Added persisted cross-source image sequence metadata so organizer order is preserved across existing, library, and new uploads.
- Changed account archive delivery to a verified ZIP attachment with an explicit filename, size, binary disposition, and no-sniff/no-store headers.
- Added regression coverage for new-upload sequencing and ZIP archive delivery.

## Upload/saving garden and first-run polish

- Removed the first-run stage rules above and beneath the account/recovery/profile/environment breadcrumb.
- Normalized the four deployment-summary cells to match the readiness cards.
- Added a global upload/save overlay with a randomly growing flower garden and progress indicator.
- Added a waveform-styled, keyboard-accessible volume control shared by all custom audio players.

## First-run, upload, audio, dashboard, and garden refinement

- Restored complete dotted framing around first-run setup panels while leaving the setup breadcrumb with only a dotted rule beneath it.
- Added a short reveal delay and minimum display duration to the uploading/saving garden overlay to avoid abrupt flashes.
- Changed the operation progress indicator and audio volume fill to solid black.
- Added draft, unlisted, archived, and exhibition quantities to site-administration links.
- Simplified the garden introduction and aligned the garden description with the seed generator at the top of the page.

## Transmission and operation refinements

- Normalized empty transmission collections in both the API and Vue views so fresh installations cannot render-crash on missing weekly, MOTD, or history arrays.
- Expanded the scroll laboratory with metadata ordering, custom tokens, six motion models, precise speed and cycle controls, shuffle-bag rotation, MOTD behavior, rule geometry, hover treatments, and link styles.
- Restored the descriptive site-administration cards while retaining transmissions and scroll laboratory entries.
- Replaced the archive filename field with a small download prompt and a timestamped `flowerpress-hh-mm-ss-ddmmyyyy.zip` fallback.
- Removed artificial upload-completion timing and the progress bar; the 5:4 operation garden now grows flowers only for the real operation lifetime.

## Rolling weekly showcase and transmission interaction

- Replaced the implicit `user.getWeeklyTrackChart` request with `user.getTopTracks`, using `period=7day`, `limit=17`, and `page=1`.
- Updated the weekly parser for the `toptracks.track` payload, including `artist.name`, weekly rank, and play count.
- Made the scrolling field and fixed Last.fm anchor invert independently on hover.
- Reordered the transmissions workspace so diagnostics, public mode, weekly showcase, and MOTDs precede recent scrobbles.
- Added an accessible collapse/expand control for populated recent-scrobble results.

## Final interface wrap-up

- Removed House graph zoom controls and wheel zoom; panning and reset-position remain.
- Replaced the exhibition information symbol with a half-filled square mark.
- Enlarged Artifact hosts to twice the visual size of their satellites and assigned satellites distinct elliptical orbital radii and speeds.
- Streamlined project create/edit setup into a full-width type/view section followed by publication and routing sections.
- Moved Artifact subtype selection directly below the project-type selector.
- Removed implicit label nesting around Markdown editors so editor interaction no longer activates the heading toolbar button.
- Centered Artifact audio controls, placed volume on its own row, and omitted empty Artifact description boxes.

## Final media-library cleanup

- Limited Current Images inversion to its header.
- Tightened spacing between project editor sections.
- Moved Relationships beneath Private Review Links.
- Added reusable project-file selection with format filtering.
- Removed the global uploading/saving overlay and project-save flash.
- Added the dashboard `houses` statistic for whole-word occurrences in authored site content.

## House orbital systems and dashboard refinement

- Replaced the inline House editor with a draggable floating dashboard divided into global orbit, artifact orbit, satellite orbit, binary-system, and node-card boards.
- Added live orbital previews with explicit save/discard behavior.
- Added global artifact and satellite defaults, a reset-all-to-global action, motion scale down to 0.1x, pause, reduced-motion override, trail controls, and depth/occlusion controls.
- Added per-artifact and per-satellite orbital editors with exact object selection, presets, elliptical path controls, trails, and depth.
- Added explicit binary-system creation/removal and a dedicated binary configuration board with independent member distances from the barycenter.
- Binary-system satellites now orbit the shared system barycenter rather than each artifact independently.
- Added synthetic binary-system nodes and draggable system cards containing both artifact cards and the combined satellite roster.
- Reworked full orbit paths as unfilled dotted circumference segments and split paths/trails into foreground/background rendering layers.
- Added draggable House node cards and retained button-only `[+]` / `[-]` magnification without scroll-wheel zoom.
- Artifact association headings now read `satellites`.
- House title overrides are explicit; otherwise project-title changes continue to flow into House nodes and cards.

## House graph/dashboard separation and nested satellite controls

- Split House into `HouseView.vue`, `HouseGraph.vue`, and `HouseDashboard.vue`.
- Isolated the graph's `requestAnimationFrame` clock from dashboard controls so animation no longer pauses while editing native form controls.
- Nested satellite orbit editors under single-Artifact and binary-system boards.
- Added named binary systems and persisted names on mirrored member settings.
- Added horizontal and vertical satellite barycenter offsets for both single-Artifact and binary-system satellites.
- Removed global path visibility; path visibility is authored per system or satellite.

## House smooth depth and barycenter controls

- Replaced threshold-based foreground/background switching with continuous depth appearance and a crossfade between rear and front rendering layers.
- Applied the same smooth depth treatment to Artifacts, satellites, binary-system markers, complete orbital paths, and trail segments.
- Added horizontal and vertical barycenter offsets to single Artifact orbits and binary-system outer orbits.
- Added binary inner eccentricity so both Artifact members can follow circular or elliptical paths around their shared barycenter.
- Extended House orbital persistence and tests for the new geometry fields.

## House archive portability

- Site archive manifests now use content-export version 6.
- Account and server-local site archives include House node-card overrides, hidden association preferences, global orbital defaults, per-Artifact and per-satellite orbital configurations, named binary systems, barycenter offsets, and binary inner eccentricity.
- Restoring a version-6 archive replaces the destination House configuration with the exported configuration.
- Version-5 and older archives remain compatible and leave any destination House configuration unchanged because those archive formats did not contain House settings.
- Added store-level export/restore round-trip coverage and ZIP-manifest version coverage.

## Fixed House scale, wider audio cards, and layout portability

- The public House topology is now fixed at 50% scale and no longer exposes zoom controls or graph panning; node information cards remain draggable.
- Media Library audio entries use a wider card grid so the complete waveform/time/volume player remains inside each card.
- Site archive manifests now use content-export version 7 and carry the selected public Projects index layout explicitly as `project_index_layout`, in addition to the normalized site-settings snapshot.
- Restoring version-7 archives restores the exported Projects index layout; earlier archives continue to normalize the layout stored in their site settings.

## `new-internal` resource consolidation first pass

- Added stable canonical resource identities for Projects, Articles, Artifacts, Exhibitions, and first-class Photographs.
- Added typed resource relationships and ordered resource memberships while retaining the current Project and Exhibition editing behavior as compatibility authoring surfaces.
- Added independent Project presentation-profile metadata; existing Collection views and specialized resource presentations map automatically without changing public rendering.
- Added Media Library promotion from image MediaAssets to Photograph resources without duplicating files.
- Site archive manifests now use content-export version 8 and preserve the resource registry, relationships, memberships, photographs, resource IDs, and presentation profiles.
- Version-7 and older archives remain restorable; the canonical ontology is reconstructed during restore.

## Discovery route hotfix

- Vite development now proxies `/robots.txt`, `/sitemap.xml`, `/feed.xml`, `/site.webmanifest`, and `/favicon.ico` to the Go application, matching production routing rather than returning development-server 404s.
- Added an end-to-end `Server.Handler()` regression test proving the four generated discovery documents and owner discovery APIs are actually mounted on the runtime router.
- Archive Operations now isolates discovery-diagnostics loading from the rest of archive health and identifies a stale/mismatched backend explicitly; discovery writes are disabled until the matching backend is running.
- `make dev` now refuses to launch the frontend when its newly started backend exits immediately, preventing an unnoticed older process on port 8080 from serving the new frontend.

## fp-dev schema v8 — explicit Project/Article media placement identity

- Added `media_placements` with foreign keys to canonical `resources` and `media_assets`.
- Added `ProjectImage.MediaID`; current Project and Article images now persist their media relationship by ID instead of path equality.
- Preserved stable ProjectImage IDs, including Article Markdown `::: image <id>` references and multiple placements of the same MediaAsset.
- Kept contextual title/description/alt/focal/layout/EXIF publication metadata on the placement while MediaAsset remains authoritative for technical file metadata.
- Added explicit `canonical-v7` -> `canonical-v8` migration with a verified `*.pre-v8-*` backup; startup does not perform the conversion.
- Added FK/deletion, duplicate-placement, reopen, and v7->v8 migration regressions.
- Deferred thumbnail, ProjectAsset, About-image, and derivative normalization to later media steps.
