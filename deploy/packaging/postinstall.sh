#!/bin/sh
# lifed deb/rpm (decision 0049): folders and units. The service is not
# started: it needs a TLS setup first (docs/setup.md, "Install the server").
set -e
install -d -m 0750 -o lifed -g lifed /var/lib/lifed /var/backups/lifed
install -d -m 0750 -o root -g lifed /etc/lifed
if [ -d /run/systemd/system ]; then
	systemctl daemon-reload >/dev/null 2>&1 || true
	# An upgrade restarts a running server on the new binary.
	if systemctl is-active --quiet lifed; then
		systemctl restart lifed || true
	fi
fi
if ! systemctl is-enabled --quiet lifed 2>/dev/null; then
	cat <<'MSG'

lifed is installed. Next:
  1. Configure TLS in /etc/lifed/lifed.toml (docs/setup.md, "Install the server")
  2. sudo systemctl enable --now lifed
  3. sudo -u lifed lifed pair     (a pairing code for your first device)
  Nightly backups: sudo systemctl enable --now lifed-backup.timer

MSG
fi
