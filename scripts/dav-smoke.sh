#!/usr/bin/env bash
# DAV smoke test against a running lifed, as a client sees it (through a
# proxy if there is one): discovery, collections, ETags and preconditions,
# recurrence, time zones, tasks, multiget, MOVE, contacts, sync-collection.
#
#   scripts/dav-smoke.sh https://lifed.example.org <file holding an app password>
#
# It works only in its own collections (smoke-test, smoke-test-2, and an
# address book smoke-test), deletes them at the end, and only reads the rest.
# Create a password for it with `lifed devices add-dav smoke` and revoke it
# afterwards. Exit status: 0 when every check passes. See docs/dav-compat.md.
set -u
if [ $# -ne 2 ]; then echo "usage: $0 <server-url> <password-file>" >&2; exit 2; fi
H=${1%/}
PW=$(head -1 "$2" | tr -d '[:space:]')
CAL=$H/dav/calendars/me/smoke-test
CAL2=$H/dav/calendars/me/smoke-test-2
BOOK=$H/dav/addressbooks/me/smoke-test
CURL_OPTS=${CURL_OPTS:--s}   # CURL_OPTS=-sk for a self-signed certificate
pass=0; fail=0
c() { curl $CURL_OPTS -u "me:$PW" "$@"; }
code() { c -o /dev/null -w '%{http_code}' "$@"; }
t() { # name expected actual
  if [ "$2" = "$3" ]; then pass=$((pass+1)); printf 'PASS  %-58s %s\n' "$1" "$3"
  else fail=$((fail+1)); printf 'FAIL  %-58s got %s, want %s\n' "$1" "$3" "$2"; fi; }
has() { grep -q -- "$2" <<<"$1" && echo yes || echo no; }
etag() { c -I "$1" | awk 'tolower($1)=="etag:"{print $2}' | tr -d '\r'; }
ics() { printf '%s\r\n' "BEGIN:VCALENDAR" "VERSION:2.0" "PRODID:-//smoke-test//EN" "$@" "END:VCALENDAR"; }
put() { # url file [extra headers...]
  local u=$1 f=$2; shift 2; code -X PUT -H 'Content-Type: text/calendar; charset=utf-8' "$@" --data-binary @"$f" "$u"; }
query() { # collection comp start end -> response
  c -X REPORT -H 'Depth: 1' -H 'Content-Type: application/xml' --data "<c:calendar-query xmlns:d=\"DAV:\" xmlns:c=\"urn:ietf:params:xml:ns:caldav\"><d:prop><d:getetag/></d:prop><c:filter><c:comp-filter name=\"VCALENDAR\"><c:comp-filter name=\"$2\"><c:time-range start=\"$3\" end=\"$4\"/></c:comp-filter></c:comp-filter></c:filter></c:calendar-query>" "$1/"; }
T=$(mktemp -d)

# 0. The password works (stop before the lockout counts failures).
r=$(code -X PROPFIND -H 'Depth: 0' "$H/dav/")
t "password accepted" 207 "$r"; [ "$r" = 207 ] || { echo "stopping: wrong password"; exit 1; }

echo "== discovery"
t "well-known caldav redirects" 301 "$(curl $CURL_OPTS -o /dev/null -w '%{http_code}' $H/.well-known/caldav)"
t "well-known carddav redirects" 301 "$(curl $CURL_OPTS -o /dev/null -w '%{http_code}' $H/.well-known/carddav)"
r=$(c -X PROPFIND -H 'Depth: 0' -d '<propfind xmlns="DAV:"><prop><current-user-principal/></prop></propfind>' $H/)
t "principal found from the server root" yes "$(has "$r" '/dav/principals/me/')"
r=$(c -X PROPFIND -H 'Depth: 0' -d '<propfind xmlns="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:a="urn:ietf:params:xml:ns:carddav"><prop><c:calendar-home-set/><a:addressbook-home-set/></prop></propfind>' $H/dav/principals/me/)
t "calendar home set" yes "$(has "$r" '/dav/calendars/me/')"
t "address book home set" yes "$(has "$r" '/dav/addressbooks/me/')"
r=$(c -i -X OPTIONS $H/dav/calendars/me/ | tr -d '\r' | grep -i '^dav:')
t "OPTIONS advertises calendar-access and addressbook" yes "$( [[ $r == *calendar-access* && $r == *addressbook* ]] && echo yes || echo no)"

echo "== collections"
code -X DELETE $CAL/ >/dev/null; code -X DELETE $CAL2/ >/dev/null; code -X DELETE $BOOK/ >/dev/null
mk='<?xml version="1.0"?><c:mkcalendar xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:set><d:prop><d:displayname>Smoke test</d:displayname><c:supported-calendar-component-set><c:comp name="VEVENT"/><c:comp name="VTODO"/></c:supported-calendar-component-set></d:prop></d:set></c:mkcalendar>'
t "MKCALENDAR (events + tasks)" 201 "$(code -X MKCALENDAR -d "$mk" $CAL/)"
t "MKCALENDAR second calendar" 201 "$(code -X MKCALENDAR $CAL2/)"
t "MKCALENDAR on an existing calendar refused" 405 "$(code -X MKCALENDAR $CAL2/)"
pp='<d:propertyupdate xmlns:d="DAV:" xmlns:i="http://apple.com/ns/ical/"><d:set><d:prop><d:displayname>Smoke test renamed</d:displayname><i:calendar-color>#33AA55FF</i:calendar-color></d:prop></d:set></d:propertyupdate>'
t "PROPPATCH rename + colour" 207 "$(code -X PROPPATCH -d "$pp" $CAL/)"
r=$(c -X PROPFIND -H 'Depth: 0' -d '<propfind xmlns="DAV:" xmlns:i="http://apple.com/ns/ical/"><prop><displayname/><i:calendar-color/></prop></propfind>' $CAL/)
t "new name stored" yes "$(has "$r" 'Smoke test renamed')"
t "new colour stored (#RRGGBBAA)" yes "$(has "$r" '#33AA55FF')"
mkb='<d:mkcol xmlns:d="DAV:" xmlns:a="urn:ietf:params:xml:ns:carddav"><d:set><d:prop><d:resourcetype><d:collection/><a:addressbook/></d:resourcetype><d:displayname>Smoke test contacts</d:displayname></d:prop></d:set></d:mkcol>'
t "extended MKCOL address book" 201 "$(code -X MKCOL -d "$mkb" $BOOK/)"

echo "== sync token before changes"
sq='<d:sync-collection xmlns:d="DAV:"><d:sync-token>TOKEN</d:sync-token><d:sync-level>1</d:sync-level><d:prop><d:getetag/></d:prop></d:sync-collection>'
r=$(c -X REPORT -H 'Content-Type: application/xml' -d "${sq/TOKEN/}" $CAL/)
tok0=$(grep -o '<d:sync-token>[^<]*' <<<"$r" | sed 's/<d:sync-token>//')
t "initial sync-collection gives a token" yes "$( [ -n "$tok0" ] && echo yes || echo no)"
ctag0=$(c -X PROPFIND -H 'Depth: 0' -d '<propfind xmlns="DAV:" xmlns:cs="http://calendarserver.org/ns/"><prop><cs:getctag/></prop></propfind>' $CAL/ | grep -o 'getctag>[^<]*')

echo "== events"
ics "BEGIN:VEVENT" "UID:smoke-ev1" "DTSTAMP:20261206T120000Z" "DTSTART;TZID=Europe/Brussels:20270201T100000" "DTEND;TZID=Europe/Brussels:20270201T110000" "SUMMARY:Test event" "END:VEVENT" > $T/ev1.ics
t "create event (If-None-Match: *)" 201 "$(put $CAL/ev1.ics $T/ev1.ics -H 'If-None-Match: *')"
t "read back byte for byte" yes "$(c $CAL/ev1.ics | cmp -s - $T/ev1.ics && echo yes || echo no)"
t "create again refused" 412 "$(put $CAL/ev1.ics $T/ev1.ics -H 'If-None-Match: *')"
e1=$(etag $CAL/ev1.ics)
sed -i 's/SUMMARY:Test event/SUMMARY:Test event edited/; s/T100000/T140000/; s/T110000/T150000/' $T/ev1.ics
t "edit with the current ETag" 204 "$(put $CAL/ev1.ics $T/ev1.ics -H "If-Match: $e1")"
t "edit with a stale ETag refused" 412 "$(put $CAL/ev1.ics $T/ev1.ics -H "If-Match: $e1")"
t "edit stored" yes "$(has "$(c $CAL/ev1.ics)" 'Test event edited')"
t "edited event found at its new time (13:00Z)" yes "$(has "$(query $CAL VEVENT 20270201T130000Z 20270201T133000Z)" ev1.ics)"
t "edited event gone from its old time (09:00Z)" no "$(has "$(query $CAL VEVENT 20270201T090000Z 20270201T093000Z)" ev1.ics)"
ics "BEGIN:VEVENT" "UID:smoke-ev1" "DTSTAMP:20261206T120000Z" "DTSTART:20270301T100000Z" "SUMMARY:dup" "END:VEVENT" > $T/dup.ics
r=$(c -X PUT -H 'Content-Type: text/calendar' --data-binary @$T/dup.ics $CAL/dup.ics)
t "same UID under another name refused (no-uid-conflict)" yes "$(has "$r" 'no-uid-conflict')"
ics "BEGIN:VJOURNAL" "UID:smoke-j1" "DTSTAMP:20261206T120000Z" "DTSTART;VALUE=DATE:20270301" "SUMMARY:j" "END:VJOURNAL" > $T/j.ics
t "journal into an events+tasks calendar refused" 403 "$(put $CAL/j.ics $T/j.ics)"
printf 'not a calendar\r\n' > $T/bad.ics
t "invalid iCalendar refused" 403 "$(put $CAL/bad.ics $T/bad.ics)"

echo "== recurring event (weekly, one deleted, one moved)"
ics "BEGIN:VEVENT" "UID:smoke-rec" "DTSTAMP:20261206T120000Z" "DTSTART;TZID=Europe/Brussels:20270104T090000" "DTEND;TZID=Europe/Brussels:20270104T100000" "RRULE:FREQ=WEEKLY;COUNT=6" "EXDATE;TZID=Europe/Brussels:20270111T090000" "SUMMARY:Weekly" "END:VEVENT" \
    "BEGIN:VEVENT" "UID:smoke-rec" "DTSTAMP:20261206T120000Z" "RECURRENCE-ID;TZID=Europe/Brussels:20270118T090000" "DTSTART;TZID=Europe/Brussels:20270120T150000" "DTEND;TZID=Europe/Brussels:20270120T160000" "SUMMARY:Weekly (moved)" "END:VEVENT" > $T/rec.ics
t "create recurring event" 201 "$(put $CAL/rec.ics $T/rec.ics)"
t "normal week matches (Jan 4, 08:00Z)" yes "$(has "$(query $CAL VEVENT 20270104T073000Z 20270104T083000Z)" rec.ics)"
t "deleted week does not match (Jan 11)" no "$(has "$(query $CAL VEVENT 20270111T000000Z 20270112T000000Z)" rec.ics)"
t "moved week's old slot does not match (Jan 18)" no "$(has "$(query $CAL VEVENT 20270118T000000Z 20270119T000000Z)" rec.ics)"
t "moved occurrence matches (Jan 20, 14:00Z)" yes "$(has "$(query $CAL VEVENT 20270120T133000Z 20270120T143000Z)" rec.ics)"
t "last occurrence matches (Feb 8)" yes "$(has "$(query $CAL VEVENT 20270208T000000Z 20270209T000000Z)" rec.ics)"
t "nothing after COUNT ends (Feb 15)" no "$(has "$(query $CAL VEVENT 20270215T000000Z 20270216T000000Z)" rec.ics)"
ics "BEGIN:VEVENT" "UID:smoke-dst" "DTSTAMP:20261206T120000Z" "DTSTART;TZID=Europe/Brussels:20270322T090000" "DTEND;TZID=Europe/Brussels:20270322T100000" "RRULE:FREQ=WEEKLY;COUNT=2" "SUMMARY:Across summer time" "END:VEVENT" > $T/dst.ics
t "create a weekly event across the change to summer time" 201 "$(put $CAL/dst.ics $T/dst.ics)"
t "before the change: 09:00 Brussels is 08:00Z" yes "$(has "$(query $CAL VEVENT 20270322T080000Z 20270322T083000Z)" dst.ics)"
t "after the change: 09:00 Brussels is 07:00Z" yes "$(has "$(query $CAL VEVENT 20270329T070000Z 20270329T073000Z)" dst.ics)"
t "after the change: not at 08:00Z" no "$(has "$(query $CAL VEVENT 20270329T080000Z 20270329T083000Z)" dst.ics)"

echo "== all-day and other time zone"
ics "BEGIN:VEVENT" "UID:smoke-allday" "DTSTAMP:20261206T120000Z" "DTSTART;VALUE=DATE:20270310" "DTEND;VALUE=DATE:20270311" "SUMMARY:All day" "END:VEVENT" > $T/ad.ics
t "create all-day event" 201 "$(put $CAL/ad.ics $T/ad.ics)"
t "all-day matches on its day" yes "$(has "$(query $CAL VEVENT 20270310T110000Z 20270310T120000Z)" ad.ics)"
t "all-day does not match the next day" no "$(has "$(query $CAL VEVENT 20270311T120000Z 20270311T130000Z)" ad.ics)"
ics "BEGIN:VEVENT" "UID:smoke-ny" "DTSTAMP:20261206T120000Z" "DTSTART;TZID=America/New_York:20270210T090000" "DTEND;TZID=America/New_York:20270210T100000" "SUMMARY:New York" "END:VEVENT" > $T/ny.ics
t "create New York event" 201 "$(put $CAL/ny.ics $T/ny.ics)"
t "New York 09:00 matches 14:00Z" yes "$(has "$(query $CAL VEVENT 20270210T140000Z 20270210T143000Z)" ny.ics)"
t "New York 09:00 does not match 09:00Z" no "$(has "$(query $CAL VEVENT 20270210T090000Z 20270210T093000Z)" ny.ics)"

echo "== tasks"
ics "BEGIN:VTODO" "UID:smoke-task" "DTSTAMP:20261206T120000Z" "SUMMARY:Test task" "DUE:20270305T170000Z" "PRIORITY:1" "STATUS:NEEDS-ACTION" "END:VTODO" > $T/task.ics
ics "BEGIN:VTODO" "UID:smoke-sub" "DTSTAMP:20261206T120000Z" "SUMMARY:Subtask" "RELATED-TO:smoke-task" "END:VTODO" > $T/sub.ics
t "create task with due date" 201 "$(put $CAL/task.ics $T/task.ics)"
t "create subtask" 201 "$(put $CAL/sub.ics $T/sub.ics)"
t "task found by due date" yes "$(has "$(query $CAL VTODO 20270305T160000Z 20270305T180000Z)" task.ics)"
et=$(etag $CAL/task.ics)
sed -i 's/STATUS:NEEDS-ACTION/STATUS:COMPLETED\r\nCOMPLETED:20270304T100000Z\r\nPERCENT-COMPLETE:100/' $T/task.ics
t "complete the task" 204 "$(put $CAL/task.ics $T/task.ics -H "If-Match: $et")"
t "completed task stored" yes "$(has "$(c $CAL/task.ics)" 'STATUS:COMPLETED')"

echo "== multiget"
r=$(c -X REPORT -H 'Depth: 1' -H 'Content-Type: application/xml' -d "<c:calendar-multiget xmlns:d=\"DAV:\" xmlns:c=\"urn:ietf:params:xml:ns:caldav\"><d:prop><d:getetag/><c:calendar-data/></d:prop><d:href>/dav/calendars/me/smoke-test/ev1.ics</d:href><d:href>/dav/calendars/me/smoke-test/task.ics</d:href><d:href>/dav/calendars/me/smoke-test/missing.ics</d:href></c:calendar-multiget>" $CAL/)
t "multiget returns both objects" yes "$( [[ $r == *"Test event edited"* && $r == *"Test task"* ]] && echo yes || echo no)"
t "multiget reports the missing one as 404" yes "$(has "$r" '404')"

echo "== move"
t "MOVE event to the second calendar" 201 "$(code -X MOVE -H "Destination: $CAL2/ny.ics" $CAL/ny.ics)"
t "gone from the first" 404 "$(code $CAL/ny.ics)"
t "present in the second" 200 "$(code $CAL2/ny.ics)"

echo "== contacts"
printf '%s\r\n' "BEGIN:VCARD" "VERSION:3.0" "UID:smoke-contact" "FN:Smoke Tester" "N:Tester;Smoke;;;" "TEL;TYPE=CELL:+32 470 00 00 01" "TEL;TYPE=WORK:+32 2 000 00 02" "EMAIL:tester@example.org" "CATEGORIES:Friends,Test group" "PHOTO;ENCODING=b;TYPE=PNG:iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==" "END:VCARD" > $T/ct.vcf
t "create contact (photo, 2 numbers, groups)" 201 "$(code -X PUT -H 'Content-Type: text/vcard' -H 'If-None-Match: *' --data-binary @$T/ct.vcf $BOOK/ct.vcf)"
t "contact read back byte for byte" yes "$(c $BOOK/ct.vcf | cmp -s - $T/ct.vcf && echo yes || echo no)"
r=$(c -X REPORT -H 'Depth: 1' -H 'Content-Type: application/xml' -d '<a:addressbook-query xmlns:d="DAV:" xmlns:a="urn:ietf:params:xml:ns:carddav"><d:prop><d:getetag/></d:prop><a:filter><a:prop-filter name="FN"><a:text-match collation="i;unicode-casemap" match-type="contains">tester</a:text-match></a:prop-filter></a:filter></a:addressbook-query>' $BOOK/)
t "contact found by name" yes "$(has "$r" 'ct.vcf')"
ec=$(etag $BOOK/ct.vcf)
sed -i 's/FN:Smoke Tester/FN:Smoke Tester Edited/' $T/ct.vcf
t "edit contact" 204 "$(code -X PUT -H 'Content-Type: text/vcard' -H "If-Match: $ec" --data-binary @$T/ct.vcf $BOOK/ct.vcf)"
t "event refused in an address book" 403 "$(code -X PUT -H 'Content-Type: text/calendar' --data-binary @$T/ad.ics $BOOK/ad.ics)"

echo "== sync between clients"
ctag1=$(c -X PROPFIND -H 'Depth: 0' -d '<propfind xmlns="DAV:" xmlns:cs="http://calendarserver.org/ns/"><prop><cs:getctag/></prop></propfind>' $CAL/ | grep -o 'getctag>[^<]*')
t "getctag changed after writes" yes "$( [ "$ctag0" != "$ctag1" ] && echo yes || echo no)"
t "delete the all-day event" 204 "$(code -X DELETE $CAL/ad.ics)"
t "deleted event is gone" 404 "$(code $CAL/ad.ics)"
r=$(c -X REPORT -H 'Content-Type: application/xml' -d "${sq/TOKEN/$tok0}" $CAL/)
t "sync since the first token lists new objects" yes "$( [[ $r == *ev1.ics* && $r == *task.ics* && $r == *rec.ics* ]] && echo yes || echo no)"
tok1=$(grep -o '<d:sync-token>[^<]*' <<<"$r" | sed 's/<d:sync-token>//')
e1=$(etag $CAL/ev1.ics)
sed -i 's/Test event edited/Test event edited twice/' $T/ev1.ics
put $CAL/ev1.ics $T/ev1.ics -H "If-Match: $e1" >/dev/null
code -X DELETE $CAL/sub.ics >/dev/null
r=$(c -X REPORT -H 'Content-Type: application/xml' -d "${sq/TOKEN/$tok1}" $CAL/)
t "next sync lists only the edited object" yes "$( [[ $r == *ev1.ics* && $r != *task.ics* && $r != *rec.ics* ]] && echo yes || echo no)"
t "next sync reports the deletion as 404" yes "$( [[ $r == *sub.ics*404* ]] && echo yes || echo no)"
t "unknown sync token refused (valid-sync-token)" yes "$(has "$(c -X REPORT -H 'Content-Type: application/xml' -d "${sq/TOKEN/https://life.local/sync/bogus/1}" $CAL/)" 'valid-sync-token')"

echo "== existing collections are listed"
r=$(c -X PROPFIND -H 'Depth: 1' $H/dav/calendars/me/)
t "calendar home lists collections" yes "$(has "$r" '/dav/calendars/me/smoke-test-2/')"
r=$(c -X PROPFIND -H 'Depth: 1' $H/dav/addressbooks/me/)
t "address book home lists collections" yes "$(has "$r" '/dav/addressbooks/me/smoke-test/')"

echo "== cleanup"
t "delete test calendar" 204 "$(code -X DELETE $CAL/)"
t "delete second test calendar" 204 "$(code -X DELETE $CAL2/)"
t "delete test address book" 204 "$(code -X DELETE $BOOK/)"
rm -rf $T
echo; echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
