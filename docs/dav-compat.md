# DAV client compatibility

How to check a CalDAV/CardDAV client against `lifed` (the compatibility
matrix in spec section 7), and how to turn what the client sent into a
regression test. Do this before Radicale is switched off, and again after
changes to `server/dav` or `core/ical`.

## A test server

Use a separate data directory, never the production one. Clients need HTTPS
with a certificate they trust, so serve TLS directly, for example with a
Tailscale certificate (see [setup.md](setup.md), *Configure*):

```sh
export LIFED_DATA_DIR=$HOME/lifed-test
export LIFED_LISTEN=100.64.0.1:8443          # this machine's Tailscale address
export LIFED_TLS_MODE=files LIFED_TLS_CERT_FILE=… LIFED_TLS_KEY_FILE=…
export LIFED_DAV_TRACE_DIR=$HOME/lifed-test/trace
lifed migrate
lifed import radicale <copy of collection-root/me>   # optional: real data
lifed devices add-dav davx5                          # one password per client
lifed serve
```

`dav_trace_dir` writes one file per request (`<time>-<n>-<METHOD>.txt`) with
the request, its headers and body, and the response. Authorization and Cookie
headers are left out, but the bodies hold calendar and contact data: keep
traces private and delete them when you are done.

Add each client as a **second account** beside Radicale. Account settings for
each client are in [setup.md](setup.md), *Calendars and contacts over DAV*.
Behind a proxy on another machine, see *Behind a proxy on another machine*
there.

## Automated check: `scripts/dav-smoke.sh`

Run this first: it checks the server as a client sees it, through the proxy if
there is one, in about ten seconds.

```sh
ssh <server> "lifed --config <file> devices add-dav smoke" | awk 'NR==2{print $1}' > ~/.lifed-smoke-pw
scripts/dav-smoke.sh https://<host> ~/.lifed-smoke-pw
# … 70 passed, 0 failed
```

Use `CURL_OPTS=-sk` for a self-signed certificate. The script works in its own
collections (`smoke-test`, `smoke-test-2`) and deletes them at the end; the rest
is only read. It covers discovery, creating, renaming and colouring
collections, ETags and preconditions, refused writes (UID conflict, wrong
component, invalid data), recurrence with a deleted and a moved occurrence, a
series across the change to summer time, all-day and other-time-zone events,
tasks, multiget, MOVE, contacts with a photo and groups, and sync-collection
(only changes listed, deletions as 404, bad tokens refused). Revoke the
password afterwards.

## Clients: what to check by hand

The matrix has two clients ([decision 0024](decisions/0024-dav-client-matrix.md)):
DAVx⁵ on Android (calendar and contacts apps, Tasks.org for tasks) and
Thunderbird. Journals have no free Android app; they are checked with curl
(create, read back byte for byte, refused duplicate, delete) and by the
automated tests. Other clients (macOS, jtx Board) are not tested.

The script covers the protocol, so the hand checks are about what only a real
client shows: that it finds everything, displays it right, and that a change
made in one client reaches the other. After each change, sync the client
(*Sync now* in DAVx⁵).

| # | Check | Where | Expected |
| --- | --- | --- | --- |
| 1 | Account set up from the server URL alone | DAVx⁵; Thunderbird (calendars, then the CardDAV address book) | All calendars, task lists and address books found |
| 2 | Imported data looks as in Radicale | Phone calendar, Tasks.org, contacts; Thunderbird | Same events, tasks, contacts and groups; right days and times |
| 3 | Create an event | Thunderbird | Appears on the phone |
| 4 | Edit that event | Phone | Change appears in Thunderbird |
| 5 | Delete it | Thunderbird | Disappears from the phone |
| 6 | Create a task, then complete it | Tasks.org | Appears, then completed, in Thunderbird |
| 7 | Create and edit a contact | Phone | Appears in Thunderbird |
| 8 | Rename a collection or change its colour | DAVx⁵ | Name or colour changes in Thunderbird |
| 9 | `life cal add` an event, edit its title on the phone and its location with `life cal edit --no-sync`, then `life sync` | `life`, phone | Both changes in `life cal show --raw`, on the phone and in Thunderbird; the phone's other lines (alarms, attendees) kept byte for byte |

When a check fails, look at the `dav` lines in the server log (method, path,
status) and at the client's requests in the trace folder.

## Results

| Date | Server | What | Result |
| --- | --- | --- | --- |
| 2026-12-05 | test `lifed` in an LXC container behind Traefik | `lifed import radicale` of the real data | 284 objects, 0 rejects; counts equal Radicale's |
| 2026-12-05 | same | DAVx⁵ 4.5.21: account set-up and first sync | passed |
| 2026-12-06 | same | Journals with curl | passed |
| 2026-12-06 | same | Thunderbird: calendars and address book | passed |
| 2026-12-06 | same | `scripts/dav-smoke.sh` through Traefik | 70 passed, 0 failed |
| 2026-12-06 | same | Hand checks 1–8 (DAVx⁵ with Tasks.org, Thunderbird) | passed |

## Turning a recording into a session test

`server/dav/testdata/sessions/*.txt` are replayed by `TestClientSessions`
(format in `server/dav/replay_test.go`). The sessions there now are written by
hand after each client's known behaviour; replace each with a real recording
once its client passes the checklist.

1. Start from an empty test server with `dav_trace_dir` set, and do the
   client's usual steps: set up the account, list collections, sync, create,
   edit and delete one object of each kind.
2. Join the trace files in order into one session file. Put a `### <title>`
   line before each exchange; text before the first `###` is a comment saying
   which client and version it came from:

   ```sh
   for f in trace/*.txt; do printf '### %s\n' "$(basename "$f" .txt)"; cat "$f"; echo; done \
     > server/dav/testdata/sessions/davx5.txt
   ```

3. Edit the file so it replays on a fresh server:
   - drop exchanges that depend on the data you had (or create that data with
     an earlier `PUT` in the session);
   - in `If-Match` headers, replace a recorded ETag with `{{etag:/dav/…/x.ics}}`,
     which replay fills with the resource's current ETag;
   - sync tokens may stay as recorded: replay puts the new server's epoch in
     them, but the revision must match what the session has written so far;
   - under a `--- response NNN ---` line, add `X-Expect:` lines for what the
     client relies on (a property, a precondition), and `X-Absent:` for what
     must not appear. Every `<href>` of a recorded response body is checked
     automatically.
4. Run `go test ./server/dav -run TestClientSessions` and commit the file.

Every bug a client shows becomes an exchange in its session, or a case in
`server/dav/dav_test.go`.
