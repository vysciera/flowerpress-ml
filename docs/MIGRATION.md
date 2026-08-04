# JSON-to-SQLite migration

The application now uses `data/neworigami.sqlite`.

When startup finds `data/database.json` and no SQLite database, it:

1. opens and normalizes the JSON state;
2. creates SQLite with WAL, foreign keys, full synchronous writes, and schema version 1;
3. commits the complete state transactionally;
4. renames the source to `database.json.migrated`.

Keep the migrated JSON file until a verified SQLite snapshot and a restore test have succeeded. Upload paths remain unchanged.

For a container deployment, place the legacy `database.json` and existing `uploads/` directory in the persistent data volume before first startup. Do not start two migrators concurrently.

Sessions require a fresh login after migration. Existing project routes, historical aliases, media paths, exhibitions, revisions, audit entries, and garden browser data remain compatible.
