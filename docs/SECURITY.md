# Security notes

- Production configuration fails closed for weak/missing session secrets, non-HTTPS `BASE_URL`, insecure cookies, and missing first-owner setup token.
- First-owner creation is atomic and then permanently closes public registration until the account is deleted and setup is deliberately re-enabled.
- Passwords and recovery keys are hashed; sessions are signed, expiring, versioned, HTTP-only, secure in production, and invalidated after credential changes.
- CSRF uses a strict same-site cookie and constant-time header comparison.
- Login, recovery, setup, and protected-project attempts are rate-limited per client address. Forwarded client addresses are honored only when `TRUST_PROXY=true` and the immediate peer is loopback/private/link-local; direct public callers cannot spoof them. Failures and rate-limit events enter the bounded owner audit log without secrets.
- Uploads are limited by total request bytes, per-image bytes, decoded pixel count, accepted image content types, and total archive storage. Names are generated server-side.
- ZIP restore rejects traversal, symlinks, excessive file counts, and excessive expanded size, and creates a pre-restore database backup.
- The container runs non-root with a read-only root filesystem, no capabilities, no-new-privileges, and only the data volume writable.
- Flowerpress sets HSTS and application security headers in production; Microgarden or the optional bundled Caddy deployment terminates HTTPS at ingress.

Never place `.env`, SQLite/WAL files, backups, recovery keys, cookies, review tokens, or private project contents in source control or application logs.
