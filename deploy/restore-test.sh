#!/bin/sh
set -eu
umask 077
# The container is offline with only read-only access to completed backups.
latest=
for file in /backups/amigo-*.dump; do
    if [ -f "$file" ]; then latest=$file; fi
done
if [ -z "$latest" ]; then
    echo "No complete Amigo dump found" >&2
    exit 1
fi

export PGHOST=/tmp PGUSER=postgres PGDATABASE=postgres
export PGDATA=/tmp/verify
initdb -D "$PGDATA" --auth-local=trust --auth-host=reject >/dev/null
pg_ctl -D "$PGDATA" -o "-k /tmp -c listen_addresses=''" -w start
trap 'pg_ctl -D "$PGDATA" -m fast -w stop' EXIT
pg_restore --exit-on-error --no-owner --no-privileges -d postgres "$latest"
psql -X -v ON_ERROR_STOP=1 -c 'SELECT 1 FROM users, wishes, purchases LIMIT 0' >/dev/null
echo "Restore verified for $latest"
