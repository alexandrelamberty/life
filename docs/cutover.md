# Cut-over from Radicale

How to move every device from Radicale to `lifed` without losing data (spec
section 15, the M4 "done when" in section 17). Radicale keeps running, then
read-only, until the last step; nothing here deletes its data.

Commands assume the production server set up as in [setup.md](setup.md):
`lifed` as a systemd service, data in `/var/lib/lifed`, the nightly backup
enabled. Run `lifed` commands as the `lifed` user (`sudo -u lifed …`).

## 1. Rehearse on a test server

Done for M3 (see [dav-compat.md](dav-compat.md), *Results*). Repeat it if the
Radicale data changed a lot since:

```sh
export LIFED_DATA_DIR=$HOME/lifed-test
lifed import radicale --dry-run <copy of collection-root>/<user>
lifed import radicale <copy of collection-root>/<user>
lifed check
lifed collections list        # compare object counts with Radicale's folders
```

## 2. A backup you have restored once

Before real data goes in, prove the backup works:

1. Enable the nightly backup (setup.md, *Back up and restore*) and run it
   once: `sudo systemctl start lifed-backup`.
2. Restore drill on a scratch directory:

   ```sh
   export LIFED_DATA_DIR=$(mktemp -d)
   lifed restore /var/backups/lifed/lifed-<time>.db --yes
   lifed check
   lifed collections list
   ```

3. Point a test client at a scratch server on that directory (`lifed serve`
   with another `listen`), `life --db /tmp/drill.db login …`, and compare
   `life --db /tmp/drill.db cal agenda --days 30` with your real agenda.
4. Write the date and result in the table at the end.

## 3. Second account, one week

Add `lifed` as a **second account** beside Radicale on one phone (DAVx⁵) and
in Thunderbird, and log in with `life` on the laptop. Use Radicale as before;
look at `lifed` daily:

- `life cal agenda --days 14` and `life task list` against the phone's views;
- `lifed check` once a day;
- `life sync status` and `life conflicts`: no unexplained rejects or
  conflicts.

The data in `lifed` is the step-1 import plus what you create there. That is
fine: the final import in step 5 brings it up to date.

## 4. Compatibility matrix with writes

Run [dav-compat.md](dav-compat.md): `scripts/dav-smoke.sh`, and the hand
checks 1–9 on test collections (`lifed collections new test --kind calendar`).
Delete the test collections afterwards.

## 5. Freeze Radicale, final import, move devices

1. Make Radicale read-only: in its config set `[rights] type = from_file`
   and a rights file whose rules grant only `rR` (read). Restart Radicale and
   check that a client can no longer save an event there.
2. Back up, then import the frozen data. The import is idempotent: it adds
   what is new, replaces objects whose text changed, and lists objects that
   are only in `lifed` (it never deletes them):

   ```sh
   sudo systemctl start lifed-backup
   sudo -u lifed lifed import radicale --dry-run /var/lib/radicale/collections/collection-root/<user>
   sudo -u lifed lifed import radicale /var/lib/radicale/collections/collection-root/<user>
   sudo -u lifed lifed check
   ```

   Look at the "only in lifed" list: those are test objects (delete them) or
   things written to the second account (keep them).
3. Move each device. URLs change, so accounts are added again, not edited:
   - phone: remove the Radicale account in DAVx⁵, keep the `lifed` one, and
     re-select calendars, task lists and address books;
   - Thunderbird: remove the Radicale calendars and address book;
   - other DAV clients: `lifed devices add-dav <name>`, then add the account.
4. `life sync` on every machine with `life`; `life cal agenda` must match the
   phone.

## 6. Archive Radicale

Stop Radicale and keep its data folder for at least three months:

```sh
sudo systemctl disable --now radicale
sudo tar -C /var/lib/radicale -czf /var/backups/radicale-final-$(date +%F).tar.gz collections
```

## 7. Four weeks

M4 is done after four weeks of daily use without data loss. Check weekly:

- `lifed check` passes, and the nightly backup ran (`journalctl -u lifed-backup`);
- `life sync status` on each machine: no rejected changes;
- `life conflicts`: each one understood and resolved;
- spot-check a few events and contacts on the phone, in Thunderbird and in
  `life`.

If something is lost, stop, keep every copy (backups, the export repository,
each device's database), and restore the latest good backup (setup.md,
*Restore*).

## Log

| Date | Step | Result |
| --- | --- | --- |
| 2026-12-05 | 1. Test import of the real data | 284 objects, 0 rejects ([dav-compat.md](dav-compat.md)) |
