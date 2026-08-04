# Archive studio reference

## Owner routes

- `/account/media` — deduplicated originals, metadata, derivatives, reuse, and replacement
- `/account/exhibitions` — exhibition editor
- `/account/bulk` — bulk project and media operations
- `/account/health` — archive health/repair, deployment state, and audit history

## Access modes

- `Published` — listed and readable
- `Unlisted` — readable by direct URL but absent from the archive
- `Scheduled` — public at the configured time
- `Archived` — readable but excluded from the primary archive
- `Draft` — owner or valid private-review URL only

Password protection is independent of publication state. Owner sessions and valid private-review links bypass the password gate.

## Images

Originals are retained. ImageMagick creates responsive derivatives when available and archive health can retry incomplete processing. Fit and inspect lightbox modes center the image; metadata appears in a dismissible overlay.

## Garden

Seeds, annotations, and pressed specimens belong to the seed notebook. Projects do not own specimens. Garden growth advances naturally every five seconds; there are no pause or manual-advance controls.
