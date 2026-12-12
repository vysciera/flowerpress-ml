# Canonical media placements (schema v8)

Schema v8 makes the relationship between a Project/Article image and its stored MediaAsset explicit.

## Identity

The three media concepts remain separate:

- `MediaAsset` is the stored file and owns technical facts: path, dimensions, SHA-256, derivatives, animation state, and processing state.
- `ProjectImage` is a contextual placement inside a Project. Articles are Projects with `Type == Article`, so the same placement model covers article images.
- `Photograph` is a first-class archival Resource and already references `MediaAsset` through `photographs.media_id`.

A current ProjectImage now carries `media_id`. SQLite persists the contextual relationship in `media_placements`:

```text
resources(Project/Article)
        1
        |
        *
media_placements
        *
        |
        1
media_assets
```

`media_placements` uses `(container_resource_id, placement_id)` as its primary key. This preserves the existing stable image ID used by Article Markdown (`::: image <placement-id>`) while allowing the same MediaAsset to be placed multiple times, even in the same Project, with independent title, alt text, focal point, and article layout.

## Compatibility boundary

`ProjectImage.Path` is retained because URLs, archive storage checks, thumbnails, and published/revision snapshots still use it. It is no longer the canonical identity for current Project/Article image usage. When `media_id` exists, the MediaAsset row is authoritative and the technical ProjectImage fields are hydrated from it.

Canonical-v7 databases are migrated explicitly with `neworigami migrate`. The migration resolves the historical path relationship exactly once and writes FK-backed placement rows. Runtime startup refuses canonical-v7 rather than performing that conversion implicitly.

## Deliberately deferred

Schema v8 does not yet relationalize:

- project thumbnails (`ThumbnailPath` / `ThumbnailImageID`),
- protected ProjectAsset files,
- About-page images,
- MediaAsset derivatives.

Those remain separate follow-up steps so this change can preserve the existing API/frontend behavior while correcting image identity first.
