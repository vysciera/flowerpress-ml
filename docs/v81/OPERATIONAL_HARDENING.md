# Operational hardening

`new-internal.6.x` completes the operational side of Flowerpress's relational SQLite migration. SQLite is the durable authority; the Store remains an in-memory read model, but ordinary mutations are persisted with scoped transactions rather than whole-database rewrites.

## Persistence model

- Ordinary Project, MediaAsset, Photograph, Exhibition, Collection, relationship, membership, publication, revision, settings, user, House, listening, and audit mutations use incremental SQL writes.
- Multi-row graph/order changes are synchronized by stable row ID inside one immediate transaction. Resequencing updates positions without deleting and rebuilding the graph.
- Persistence failures roll back SQLite and reload the last committed state into the in-memory Store.
- The full relational rebuild path is exceptional-only: explicit canonical migration, archive restore, rollback/recovery, and explicit reconstruction. Runtime startup never runs a legacy migration.
- Canonical schema v7 retains the MediaAsset column promotion introduced in v5 while removing runtime compatibility storage and requiring the `canonical-v7` marker.
- Canonical Project/Exhibition slugs and MediaAsset path/hash lookups use the relational indexes and then hydrate from the read model.

## SQLite runtime policy

Flowerpress applies the following policy when opening its database:

- WAL journal mode
- foreign-key enforcement enabled
- `synchronous=FULL`
- 5 second busy timeout
- 1000-page WAL autocheckpoint
- memory-backed temporary storage
- bounded SQLite page cache

Archive Operations exposes integrity/foreign-key checking, WAL checkpointing, `ANALYZE`/`PRAGMA optimize`, and an explicit `VACUUM`. VACUUM is never run automatically.

## Media durability

Registered media mutations use compensating filesystem operations around the SQLite transaction:

1. Existing originals, derivatives, and posters are atomically moved to a private quarantine when replacement/deletion begins.
2. Replacement bytes are validated and processed before the durable metadata mutation completes.
3. If SQL or processing fails, new files are removed and quarantined files are restored.
4. After the database mutation commits, the quarantine is purged.
5. Failed MediaAsset registration cleans the original and generated derivative/poster files.

Media garbage collection scans for unused MediaAsset records and untracked generated/uploaded image files. Recently created untracked files are protected to avoid racing another request. Cleanup quarantines files before deleting database records and restores them if the database mutation fails.

## Backups and restoration

`Store.Backup` no longer relies on copying a live SQLite file. It checkpoints WAL state, uses SQLite's online backup API to create a temporary snapshot, runs an integrity check on that snapshot, then atomically installs the verified backup.

Portable archive restore retains its preflight/fingerprint/rollback verification and uses the exceptional relational rebuild path intentionally.

## Diagnostics

Archive Operations reports:

- database, WAL, and shared-memory sizes
- journal/foreign-key runtime state
- page and freelist counts
- incremental write count and exceptional rebuild count
- last, maximum, and average incremental write latency
- last checkpoint and maintenance operation
- relational table counts
- unused MediaAsset records, untracked media files, and estimated recoverable bytes

The readiness endpoint also incorporates SQLite integrity, foreign-key enforcement, and foreign-key violation state.

## Testing

The HTTP test harness seeds authenticated owner/session fixtures directly for tests unrelated to authentication. Production PBKDF2 settings remain unchanged and real registration/recovery tests still exercise the production hash path.

Operational regression coverage includes:

- rollback of a deliberately failed compound incremental mutation
- close/reopen persistence after incremental writes
- explicit pre-v7 relational migration and MediaAsset column backfill
- batch MediaAsset deletion
- verified online backup/reopen
- SQLite runtime policy and every maintenance operation
- owner maintenance/media-GC HTTP routes
- quarantine rollback restoring original and derivative files
- race-detector coverage for the Store and targeted HTTP persistence/media/publication/archive paths

A benchmark named `BenchmarkIncrementalMediaMetadataUpdate` measures a single metadata edit with a 500-item Media Library so write-amplification regressions remain visible.
