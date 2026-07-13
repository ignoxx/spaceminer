#!/usr/bin/env sh
set -eu
umask 077

database=${1:?usage: scripts/backup-release-data.sh DATABASE BACKUP.tar.gz}
archive=${2:?usage: scripts/backup-release-data.sh DATABASE BACKUP.tar.gz}
test -f "$database" || { echo "database not found: $database" >&2; exit 1; }
test ! -e "$database-wal" || { echo 'server must be stopped cleanly before backup (WAL still present)' >&2; exit 1; }
dir=$(CDPATH= cd -- "$(dirname -- "$database")" && pwd)
name=$(basename -- "$database")
tar -C "$dir" -czf "$archive" "$name"
echo "created $archive"
