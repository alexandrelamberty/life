#!/bin/sh
# lifed deb/rpm (decision 0050): the lifed system user, before the files
# owned by it are unpacked. Also run by install.sh on other distributions.
set -e
if ! getent passwd lifed >/dev/null 2>&1; then
	nologin=/usr/sbin/nologin
	[ -x "$nologin" ] || nologin=/sbin/nologin
	useradd --system --user-group --home-dir /var/lib/lifed --no-create-home \
		--shell "$nologin" --comment "Life Suite server" lifed
fi
