#!/bin/sh
# lifed deb/rpm (decision 0050). The data in /var/lib/lifed, the backups and
# /etc/lifed stay: remove them by hand when you no longer need them.
set -e
if [ -d /run/systemd/system ]; then
	systemctl daemon-reload >/dev/null 2>&1 || true
fi
