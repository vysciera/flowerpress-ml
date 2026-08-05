#!/bin/sh
set -eu

[ -f .env ] || { echo "missing .env" >&2; exit 1; }
set -a
# shellcheck disable=SC1091
. ./.env
set +a

docker compose exec -T app neworigami backup /app/data/backups

if [ -z "${RESTIC_REPOSITORY:-}" ]; then
  echo "local verified snapshot created; RESTIC_REPOSITORY is not configured, so no off-site copy was made"
  exit 0
fi
if [ -z "${RESTIC_PASSWORD:-}" ] && [ -z "${RESTIC_PASSWORD_FILE:-}" ]; then
  echo "RESTIC_PASSWORD or RESTIC_PASSWORD_FILE is required" >&2
  exit 1
fi

restic() {
  docker compose --profile backup run --rm restic "$@"
}

if ! restic snapshots >/dev/null 2>&1; then
  echo "initializing restic repository..."
  restic init
fi

restic backup /data/backups --tag neworigami
restic forget --prune --keep-daily 7 --keep-weekly 4 --keep-monthly 6 --tag neworigami
restic check --read-data-subset=5%
echo "verified local and off-site backups complete"
