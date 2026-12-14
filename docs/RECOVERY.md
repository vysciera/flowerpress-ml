# Recovery runbook

## Restore on the existing host

1. Stop the application: `docker compose stop app`.
2. List snapshots in the data volume: `docker compose run --rm --no-deps app sh -c 'ls -1 /app/data/backups'`.
3. Verify the selected snapshot:
   `docker compose run --rm --no-deps app verify-backup /app/data/backups/<snapshot>`.
4. Restore it:
   `docker compose run --rm --no-deps app restore-backup /app/data/backups/<snapshot>`.
5. Start and check the installation: `docker compose up -d && ./ops/check-production.sh`.

The restore command creates a pre-restore snapshot when a current database exists.

## Restore after host loss

1. Provision a clean host with Docker, Docker Compose, and curl.
2. Copy `compose.yaml`, `Caddyfile`, `.env`, and the operations scripts to the host.
3. Create the volumes with `docker compose create`.
4. Restore the Restic repository into the `neworigami_data` volume:
   `docker compose --profile backup run --rm restic restore latest --target /`.
5. Verify and restore the newest application snapshot using the steps above.
6. Run `./deploy.sh` and `./ops/check-production.sh`.

## Secret rotation

After a suspected host or `.env` compromise, replace `SESSION_SECRET`, rotate any Restic/cloud credentials, revoke private review links, and redeploy. Changing `SESSION_SECRET` invalidates existing browser sessions.

## Restore after host loss, from an export ZIP

The export (archive health → download export) is a complete archive: the
database, every original and a manifest. On a fresh installation, before
anyone registers:

1. Deploy with a `SETUP_TOKEN`, open `/register`, enter the token and choose
   the export under "restore a site from an export"; or, with the server
   stopped, run `neworigami import /path/to/export.zip`.
2. Sign in with the exported owner's username and password.
3. Renditions are rebuilt in the background. Remove `SETUP_TOKEN`.

## Repair

Archive health → repair puts back missing originals from snapshots,
requeues renditions and re-derives references. "Verify originals and repair"
also hashes every original; damaged files move to `/app/data/damaged/`. What
it can't put back is listed: restore those from an off-host copy.

## Restore rehearsal

At least quarterly, rehearse: archive health → restore rehearsal, for the
newest snapshot and for the latest off-host export ZIP. It restores into a
scratch directory, checks everything a restore would, and changes nothing.
Offline: `neworigami rehearse <snapshot directory | export.zip>`. A backup
is not considered reliable until a rehearsal of it has passed.
