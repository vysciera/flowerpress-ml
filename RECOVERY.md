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

## Restore rehearsal

At least quarterly, restore the newest off-site snapshot to a temporary volume or separate host and confirm that login, projects, media, and downloads work. A backup is not considered reliable until restoration has been tested.
