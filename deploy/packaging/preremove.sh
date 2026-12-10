#!/bin/sh
# lifed deb/rpm (decision 0049): stop the units when the package is removed,
# not when it is upgraded. deb passes "remove"/"upgrade", rpm the number of
# versions left (0 = removal).
set -e
case "${1:-}" in
remove | purge | 0)
	if [ -d /run/systemd/system ]; then
		systemctl disable --now lifed-backup.timer lifed.service >/dev/null 2>&1 || true
	fi
	;;
esac
