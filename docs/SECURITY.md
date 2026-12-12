# Security notes

- **Production fails closed.** It refuses to start with a `SESSION_SECRET`
  under 32 characters, a non-HTTPS `BASE_URL`, `COOKIE_SECURE=false`, or
  (before the owner exists) a `SETUP_TOKEN` under 24 characters.
  `ALLOW_INSECURE_BASE_URL=1` lifts the HTTPS checks for a trial on a LAN.
- **One owner.** Setup is atomic and closes for good once the owner exists.
- **Credentials.** Passwords and the recovery key are hashed with
  PBKDF2-SHA256 (600,000 iterations). Sessions are signed, expiring and
  HTTP-only, and carry a version, so changing the password or signing out
  everywhere ends every other session.
- **CSRF.** Cookies are `SameSite=Lax`; every owner write must also echo the
  `flowerpress_csrf` cookie in `X-CSRF-Token`, compared in constant time.
- **Rate limits** apply to login, recovery, setup and password-protected
  nodes, per client address. Forwarded addresses are honoured only with
  `TRUST_PROXY=true` and a loopback, private or link-local peer.
- **Unlock cookies** for password-protected nodes are bound to the node's
  password hash, so changing the password locks everyone out again.
- **Review links** are random tokens stored hashed, with expiry and
  revocation.
- **Uploads.** The total request size is limited, and types come from an
  allowlist checked against the bytes, not the name. Stored names are content
  hashes. Originals are written read-only and never change.
- **The membrane.** Witness responses are built from published snapshots
  only, and hidden targets come back as placeholders with no title, key or
  URL. There is no `/uploads/` tree; `/m/` decides per request what may be
  served.
- **Audit.** Owner actions, failed logins and recoveries, and the first
  rate-limit refusal of each window are logged without secrets (archive
  health → audit log, the latest 5,000 entries).
