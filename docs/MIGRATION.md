# Migration to canonical v8

Flowerpress fp-dev schema v8 adds explicit relational media placements for Project and Article images. A canonical-v7 database is already semantically canonical, but the v8 server will not mutate it during startup. Stop the application and run:

```bash
neworigami migrate /app/data/neworigami.sqlite
```

The migrator first creates a timestamped `*.pre-v8-*` SQLite backup, resolves each current ProjectImage path to its existing MediaAsset ID, creates `media_placements` rows, writes `media_id` into the current Project payload, verifies foreign keys/integrity, and changes the storage marker to `canonical-v8`. The path is retained for URLs and compatibility; it is no longer the relationship identity.

The original v7 cutover notes are retained below for older installations.

---

# Migration to canonical v7

Flowerpress v7 does not perform legacy migration during startup. Existing data must cross the compatibility boundary explicitly before the v7 server is started.

## Existing SQLite installation

Stop the application and run:

```sh
neworigami migrate /app/data/neworigami.sqlite
```

The migration command:

1. opens the historical SQLite database without starting the Flowerpress Store;
2. creates a timestamped `*.pre-v7-*` SQLite backup;
3. reads historical relational or `app_state` representations through migration-only decoders;
4. converts them to the canonical Resource/publication/composition vocabulary;
5. rebuilds the relational database as schema v7 with storage marker `canonical-v7`;
6. removes `app_state`;
7. validates canonical payload vocabulary, ontology integrity, and SQLite integrity.

If the migration fails, do not start v7 against the source. Restore the pre-v7 backup if the failed conversion changed the working file.

## Legacy JSON database

For an installation whose source is still `database.json`:

```sh
neworigami migrate /app/data/database.json
```

The JSON source is retained. A canonical `neworigami.sqlite` is created beside the historical `database.json`, matching the v7 server's default database path.

## Content archives

Runtime restore accepts content-export v12 only.

Convert v8-v11 exports with:

```sh
neworigami migrate-archive old-export.json canonical-export.json
```

For exports older than v8, use Flowerpress 6.2 to restore and re-export first. v7 intentionally has no runtime parser for those historical archive structures.

## Data transformations

The explicit migration boundary converts, where present:

- Collection Projects to Photographic Projects;
- Project `group` values to canonical owner Collections and memberships;
- legacy `status` values to lifecycle/visibility publication state;
- `sequence` to `slideshow`;
- `spreads`, `essay`, and `interspersed` to `vertical`;
- legacy relationship names to the canonical relationship vocabulary;
- `/project-id/N` and numeric internal Project references to canonical resource routes/names;
- old spread/note metadata to current composition metadata;
- `project:N`/`exhibition:N` House identities to Resource IDs;
- historical Project revisions and published Project snapshots to the same canonical Project vocabulary.

After conversion these representations are not retained as compatibility mirrors.

See `docs/CANONICAL_CUTOVER.md` for the complete v7 boundary and rollback rules.
