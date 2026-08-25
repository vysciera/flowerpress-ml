# Flowerpress v7 canonical cutover

`new-internal.7` is a compatibility boundary. The running application accepts one current domain model and one current storage format. Historical Flowerpress representations can be converted explicitly, but they are not interpreted, repaired, aliased, or normalized during ordinary startup or requests.

## Runtime invariants

A v7 database uses:

- database schema version `7`;
- storage marker `canonical-v7`;
- content-export version `12`;
- canonical Resource IDs for the graph and House;
- `PublicationState` as the only publication authority;
- canonical Project types: `Document`, `Photographic`, `Artifact`, `Application`, and `Article`;
- canonical photographic presentations: `slideshow`, `contact_sheet`, `vertical`, `grid`, and `field`;
- canonical relationship and membership vocabularies;
- `spread_id`, `spread_note`, and current composition metadata only.

Runtime code does not understand the removed `Collection` Project type, Project `group`, legacy publication `status`, old photographic presentation aliases, `/project-id/:id`, numeric internal Project references, old House `project:N`/`exhibition:N` identities, old relationship aliases, old composition metadata, `app_state`, or pre-v12 archive shapes.

Unknown/removed Project form fields are rejected rather than ignored. A canonical-v7 database containing removed serialized vocabulary is treated as invalid rather than silently repaired.

## Database migration

Stop Flowerpress before converting an existing database. Then run:

```sh
neworigami migrate /app/data/neworigami.sqlite
```

When the path is omitted, the command uses `DATA_DIR/neworigami.sqlite`.

For a legacy JSON database:

```sh
neworigami migrate /app/data/database.json
```

For the historical `database.json` filename, JSON migration creates `neworigami.sqlite` in the same data directory; it does not overwrite the JSON source. SQLite migration first creates a timestamped `*.pre-v7-*` verified backup and then rewrites the source database as canonical v7.

The migrator is the only code allowed to understand historical storage. It converts old Project/Exhibition publication state, Collection Projects, presentation aliases, Project groups, relationship aliases, composition metadata, old internal Project links, legacy House identities, Project revisions, and published Project snapshots before writing canonical rows. The old `app_state` table is dropped after successful conversion.

After migration, normal startup requires both the `canonical-v7` marker and schema version 7. A pre-v7 database produces an explicit migration-required error instead of being upgraded automatically.

## Archive migration

The running restore path accepts content-export v12 only. Convert supported older resource-graph exports separately:

```sh
neworigami migrate-archive old-export.json canonical-export.json
```

Versions 8 through 11 can be converted directly. Archives older than v8 predate enough of the canonical Resource graph that v7 will not guess at their meaning. Restore those with Flowerpress 6.2, export them again, and then run `migrate-archive` on that newer export.

Migration computes a new ontology fingerprint and validates the resulting v12 export before writing it.

## Removed runtime compatibility

The following are deliberately gone from the running server and frontend:

- automatic JSON/`app_state`/older-relational startup migration;
- `Project.Type == Collection`;
- Project `group`;
- publication `status` compatibility fields and filters;
- photographic presentations `sequence`, `spreads`, `essay`, and `interspersed`;
- legacy composition keys `spread`, `note`, and `essay_note`;
- `/project-id/:id` and numeric Project-link resolution;
- `/archive` and `/internal-topology` software-era route aliases;
- `/api/healthz` and `/api/readyz` aliases;
- old House `project:N` and `exhibition:N` graph identities;
- relationship aliases such as `previous`, `next`, `child-of`, and `related`;
- runtime support for pre-v12 content exports.

Permanent URL history created by an actual owner rename is retained. Those redirects are content history, not software compatibility.

## Rollback

The cutover is intentionally one-way for a running v7 instance. Roll back by restoring the pre-v7 database backup and running the older Flowerpress binary. Do not point an older binary at a database after it has been converted to canonical v7.
