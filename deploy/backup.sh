#!/bin/sh
set -eu
umask 077
chown postgres:postgres /backups
chmod 700 /backups

snapshot() {
    file="/backups/amigo-$(date -u +%Y%m%dT%H%M%SZ).dump"
    tmp=$(mktemp /backups/.partial.XXXXXX)
    trap 'rm -f "$tmp"' EXIT
    pg_dump -Fc -f "$tmp"
    pg_restore -l "$tmp" >/dev/null
    chown postgres:postgres "$tmp"
    mv "$tmp" "$file"
    trap - EXIT
    find /backups -type f -name 'amigo-*.dump' -mtime +6 -delete
    find /backups -type f -name '.partial.*' -mtime +0 -delete
    echo "Saved $file"
}

snapshot
if [ "${1:-}" = once ]; then exit 0; fi
trap 'exit 0' TERM INT
while true; do
    sleep 43200 &
    wait "$!"
    snapshot
done
