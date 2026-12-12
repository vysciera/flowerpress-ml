# Flowerpress on Dendrophylax

Dendrophylax runs the container; Cypress is its web interface. The runtime
contract is the same as in [MICROGARDEN.md](MICROGARDEN.md). What differs is
how the application is described.

## Release

```sh
make dendrophylax-zip    # dist/flowerpress-dendrophylax.zip, Dockerfile at the root
```

Upload it in Cypress as a **source ZIP**. Dendrophylax builds it on the host.
The build fetches the Node, Go and Alpine base images and the npm packages,
and runs the Go tests. On a Raspberry Pi the first build takes a while;
Dendrophylax allows 45 minutes by default.

The alternative is an image release. Tagged pushes publish
`ghcr.io/<owner>/neworigami` for amd64 and arm64 (`.github/workflows/release.yml`).
A private package needs `DENDROPHYLAX_GHCR_USERNAME` and the token file on the host.

## Settings

| | |
|---|---|
| persistent path | `/app/data` |
| health path | `/readyz` |
| environment | `APP_ENV=production`, `HTTP_ADDR=:8080`, `DATA_DIR=/app/data`, `BASE_URL=https://<domain>`, `COOKIE_SECURE=true`, `TRUST_PROXY=true`, `TMPDIR=/app/data/tmp`, `MAGICK_TEMPORARY_PATH=/app/data/tmp` |
| secrets, as environment | `SESSION_SECRET` (32+ characters), `SETUP_TOKEN` (24+, until the owner exists), optionally `LASTFM_API_KEY` |
| limits | memory 1536 MiB, CPU 200, stop timeout 45 s |
| left out of snapshots | `backups`, `tmp` |

Why each of these is needed:

- **`TMPDIR`.** Containers get a small `/tmp` (64 MiB) that counts against
  memory. Flowerpress spools large uploads, export ZIPs and ImageMagick and ffmpeg
  scratch files to `TMPDIR`, so it is moved onto the
  data disk. Flowerpress empties it on start.
- **Memory.** ImageMagick may use 256 MiB plus 512 MiB of mapped memory (see
  `deploy/imagemagick-policy.xml`), above the host's default container limit.
- **Stop timeout.** Flowerpress drains for up to 30 seconds after SIGTERM.
- **Snapshot exclusions.** Dendrophylax snapshots the data before every deploy
  and on rollbacks. `backups/` holds Flowerpress's own snapshots, and `tmp/`
  is scratch space, so neither belongs in them. Restores leave both as they
  are. `renditions/` can be excluded too if snapshots are tight on space;
  Flowerpress rebuilds missing renditions in the background.

## In Cypress

1. Choose **new application** and pick **source ZIP**. Set the persistent path
   to `/app/data` and the health path to `/readyz`, and leave **start**
   unchecked: without its secrets, Flowerpress refuses to start.
2. On the application page:
   - add the environment above (an `.env` import works);
   - set the secrets as environment variables;
   - set the limits and the snapshot exclusions.
3. Add the domain and start the application.
4. Open `https://<domain>/register` and register with the setup token. Then
   delete the `SETUP_TOKEN` secret.

From the shell instead:

```sh
sudo dendrophylax release <app-id> source dist/flowerpress-dendrophylax.zip --version 1.0.0-rewrite
openssl rand -base64 48 | sudo dendrophylax secret <app-id> set SESSION_SECRET
openssl rand -base64 32 | sudo dendrophylax secret <app-id> set SETUP_TOKEN
sudo dendrophylax apply <app-id> deploy/dendrophylax-spec.example.json   # after editing it
```

## Moving from v81

The rewrite starts fresh: it does not read a v81 database or site archive.
Give it its own application (or a fresh `/app/data`) and keep the v81 data
until the new site has what you want from it. Pointing this version at a v81
data directory does no harm, since its files are named differently, but
nothing there is used.
