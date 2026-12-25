# Local staging

Use Docker Engine 25 or later with Compose v2.20.2 or later. This stack publishes
only https://localhost:8443 on IPv4 loopback. Caddy issues a local certificate
and forwards HTTPS traffic to the app. PostgreSQL and backup jobs share an
internal Docker network. The app can reach Twilio. Submitting a sign-in request
can send a real message and incur charges. Use only authorized test numbers.

## Prepare credentials

Use a private, gitignored `.env` in the repository root. For a new installation
without an existing `.env`, generate the database password and session key locally.

```sh
(
  set -euC
  umask 077
  {
    printf 'POSTGRES_PASSWORD=%s\n' "$(openssl rand -hex 32)"
    printf 'SESSION_KEY=%s\n' "$(openssl rand -hex 32)"
    printf '%s\n' TWILIO_ACCOUNT_SID= TWILIO_AUTH_TOKEN= TWILIO_VERIFY_SERVICE_SID=
  } > .env
)
```

Fill in the Twilio account SID, auth token and WhatsApp-enabled Verify service
SID privately. Keep the password hexadecimal for the database URL. Preserve the
credentials across restarts. Changing POSTGRES_PASSWORD in the file alone does
not update an initialized database. Replacing SESSION_KEY invalidates sessions.

Shell environment variables override `.env`. Keep Docker access restricted.
Container inspection and unredacted Compose output can reveal credentials.
Use `docker compose config --quiet` to validate configuration.

## Start and verify

```sh
docker compose up --build -d --wait
docker compose ps -a
mkdir -p secrets
docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt secrets/amigo-ca.crt
curl --ipv4 --cacert secrets/amigo-ca.crt --fail --show-error --silent \
  --write-out '%{http_code}\n' https://localhost:8443/readyz
```

The migration container exits successfully before the app starts. Expect HTTP
204. Check `docker compose logs migrate app` if startup fails. Caddy discards
request and error logs to protect private paths. For browser use, trust the
copied public certificate only in a separate local test profile. Keep the
Caddy data volume private. Never copy its CA private key into the browser.

Use `docker compose down` to stop the stack and retain data. Avoid `down -v`,
which also erases the database, backups and local CA.

## Back up and rehearse recovery

The backup service creates a custom-format PostgreSQL dump after migrations
and every 12 hours thereafter. Successful runs remove dumps at least seven
days old. Backups are private files inside a Docker volume. Protect the host
disk and use fictional family data. These snapshots share the database host
and cannot recover from loss of that host.

Run the following before a schema upgrade on an existing staging instance.

```sh
docker compose exec backup sh /backup.sh once
docker compose run --rm --no-deps restore-test
```

The second command reads the newest completed archive, starts a fresh
PostgreSQL cluster in temporary memory with networking disabled, restores
the archive, and verifies that core tables are readable. The backup volume
is read-only for this check. The command exits nonzero on failure and never
connects to the staging database. Allow enough temporary memory for the
restored database and indexes. Check `docker compose logs backup` if backups
are missing or the backup service is unhealthy.

## Migrations and upgrades

Use a fresh PostgreSQL database. The one-shot migrate service runs
`/amigo migrate` under a transaction advisory lock. The application checks
the migration history before accepting requests. If an applied file changes
or the database has a newer schema, startup fails. Always append a new
numbered SQL file and register it in internal/migrations. Never edit an
applied migration.

Before upgrading, take and verify a snapshot. Run the Compose startup
command again to apply the new migrations. If migration fails, inspect
`docker compose logs migrate` and correct the failure before retrying.
The database transaction rolls back on failure. For a rollback after a
successful migration, restore a verified compatible backup into a fresh
database before starting the corresponding application version.

Keep this stack private. The app trusts proxy headers on its unpublished
HTTP port. Never publish port 8080 or attach untrusted containers to the
Compose networks. Run one app instance. Restarting it clears pending
challenges and rate limits. Signed-in sessions survive with the same key.
Configure six-digit WhatsApp codes and verify English and Brazilian
Portuguese delivery with authorized test numbers before inviting anyone.
