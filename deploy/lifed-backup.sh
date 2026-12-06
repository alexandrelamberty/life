#!/bin/sh
# Nightly backup of lifed (spec section 14, docs/setup.md "Back up and restore"):
#   1. a consistent copy of the database (lifed backup), checked with lifed check;
#      the attachment files in <data_dir>/blobs/ are not in it: back that folder
#      up with your file backup (restic, borg) after this script;
#   2. a readable export committed to git (lifed export --git);
#   3. copies older than KEEP_DAYS days are removed.
# Safe while lifed serves. Install: sudo install -m 0755 deploy/lifed-backup.sh /usr/local/bin/lifed-backup
set -eu

BACKUP_DIR=${BACKUP_DIR:-/var/backups/lifed}
EXPORT_DIR=${EXPORT_DIR:-$BACKUP_DIR/export}
KEEP_DAYS=${KEEP_DAYS:-14}
LIFED=${LIFED:-lifed}

umask 077
mkdir -p "$BACKUP_DIR"
stamp=$(date -u +%Y%m%dT%H%M%SZ)
file="$BACKUP_DIR/lifed-$stamp.db"

"$LIFED" backup "$file"
# Check the copy, not the live database: a backup that does not pass is useless.
# The copy has no blob folder next to it, hence --no-files.
LIFED_DATA_DIR=$(mktemp -d) || exit 1
trap 'rm -rf "$LIFED_DATA_DIR"' EXIT
cp "$file" "$LIFED_DATA_DIR/lifed.db"
LIFED_DATA_DIR=$LIFED_DATA_DIR "$LIFED" check --no-files >/dev/null || {
	echo "lifed-backup: $file fails lifed check; run: LIFED_DATA_DIR=<copy> lifed check" >&2
	exit 1
}

"$LIFED" export --git "$EXPORT_DIR"

find "$BACKUP_DIR" -maxdepth 1 -name 'lifed-*.db' -mtime +"$KEEP_DAYS" -delete
echo "lifed-backup: $file"
