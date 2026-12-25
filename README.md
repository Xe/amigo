# Amigo

A family gift registry in Canadian dollars. The requester sees the same
wish before and after someone buys it. Other shoppers can see that the gift is
taken. Only the buyer can undo a purchase.

## Run local HTTPS staging

See [the staging guide](docs/staging.md) for Docker Compose, WhatsApp
verification, versioned PostgreSQL migrations and scheduled backups.
Use a fresh database. The migration command rejects existing unversioned
demo schemas. Staging is private to this computer.

Run `make test-staging` with Docker running and port 8443 free for a disposable
test. It uses dummy credentials, checks the HTTPS login page and secure cookie,
restores a backup offline and removes the test volumes. It sends no OTP.

## Run the demo

Use Go 1.27.5. The repository includes generated templ code and compiled CSS.

```sh
make dev
```

Open [Amigo](http://127.0.0.1:8080) in three separate browser profiles.
Select Canada and enter a demo number. Expand the development inbox on the
verification page to get the six-digit code.

| Name | Phone | Try this |
| --- | --- | --- |
| Xe | 613 555 0101 | Mark Marina's mug purchased |
| Lucas | 613 555 0103 | Refresh and check that the mug has no buyer name |
| Marina | 613 555 0102 | Refresh and check that the mug still has edit controls |

Undo as Xe, then purchase as Lucas. Use the footer links for groups and account
settings. The seeded event is Christmas 2026 in the Silva family.

[Desktop feed](docs/desktop.png) and [Portuguese mobile feed](docs/mobile.png)

The app uses SQLite in amigo.db. For an empty demo run
`SEED_DEMO=false DATABASE_DSN=empty.db make dev`. Environment variables are
listed in .env.example. Export them in the shell. Existing sessions expire on
restart because the demo generates a new signing key at startup.

## Development

- Run `go run ./cmd/server` for a Go-only start. The app binds to loopback.
  Health and readiness are at /healthz and /readyz. Prometheus listens on
  127.0.0.1 port 9090.
- Run `make generate` after changing templates or CSS. Use the standalone
  Tailwind CLI v4.3.5. Make invokes templ v0.3.1118 with Go. Commit generated
  code and styles. Run `make build` for bin/amigo.
- Use stable English message IDs such as `wish.title` and `purchase.undo`.
  Edit both active TOML catalogs in internal/core. The catalog command scans
  literal IDs in Go, templ and inline HTML templates. Use `make i18n-extract`
  to list IDs, `make i18n-merge` to add missing entries, and
  `make i18n-check` to catch missing, stale and malformed messages.
- Run `make check` for generation, translations, vet, tests and race detection.
  Run `make test-e2e` for fresh and seeded HTTP sessions including invitation
  acceptance, RSVP, purchase privacy, export, undo and revocation.

## PostgreSQL

Use a disposable database. GORM runs AutoMigrate on startup and in tests.
The purchase race inserts test data. Wait for PostgreSQL readiness before testing.

```sh
docker run --rm -d --name amigo-test-pg -p 127.0.0.1:55432:5432 \
  -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=amigo_test postgres:17-alpine
docker exec amigo-test-pg pg_isready -U postgres
export TEST_POSTGRES_DSN='postgres://postgres@127.0.0.1:55432/amigo_test?sslmode=disable'
make test-postgres
docker stop amigo-test-pg
```

Set DATABASE_DRIVER=postgres and DATABASE_DSN to a separate local PostgreSQL
connection string to run the demo there.

## Boundaries

The inbox exposes demo codes to anyone using the local app. Use fictional data
and keep both listeners private. The development server rejects external providers. No external messages are sent. Buyers receive in-app alerts
for edits and withdrawals. Account erasure retains anonymous identifiers and
purchase markers. Owners cannot erase their accounts while responsible for a group.

Before hosting publicly, validate WhatsApp delivery with authorized test
numbers, plan off-host encrypted backups, and review localization,
accessibility and privacy. Use a single application instance for staging.
Pending OTPs and rate limits are in memory and reset when it restarts.
