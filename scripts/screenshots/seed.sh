#!/usr/bin/env bash
# Seeds the screenshot profile with invented data, dated around today, and
# fills the scratch server's feeds. Sourced by run.sh (needs $WORK, $BIN and
# the profile's environment); never point it at a real profile.
set -euo pipefail

life() { "$BIN/life" --offline "$@" </dev/null; }
id() { "$BIN/life" --offline "$@" | head -1; }
idof() { life "$1" list --format plain | awk -F'\t' -v t="$2" '$2==t{print $1; exit}'; }
day() { date -d "$TODAY $1 day" +%F; }        # day -3 → three days ago
TODAY=$(date +%F)
MON=$(date -d "$TODAY -$(( $(date +%u) - 1 )) day" +%F)   # this week's Monday
wd() { date -d "$MON $1 day" +%F; }            # wd 0 → Monday, wd 4 → Friday

# Collections
life collections new work --name Work >/dev/null
life collections new home --name Home >/dev/null
life collections new reading --name Reading >/dev/null
life collections new personal --kind calendar --name Personal --color '#4f8ff7' --components event >/dev/null
life collections new team --kind calendar --name Team --color '#f59e0b' --components event >/dev/null
life collections new todo --kind calendar --name "To do" --color '#10b981' --components task >/dev/null
life collections new work-tasks --kind calendar --name Work --color '#f59e0b' --components task >/dev/null
life collections new groceries --kind calendar --name Groceries --color '#ec4899' --components task >/dev/null
life collections new diy --kind calendar --name "DIY store" --color '#8b5cf6' --components task >/dev/null
life collections new journal --kind calendar --name Journal --color '#14b8a6' --components journal >/dev/null
life collections new contacts --kind addressbook --name Contacts >/dev/null
life collections default calendar personal >/dev/null 2>&1 || true

# Notes
go=$(printf '%s\n' \
'Notes from refactoring the sync worker.' '' \
'## Fan-out, fan-in' '' \
'Start one goroutine per job and collect the results on a single channel:' '' \
'```go' \
'results := make(chan Result)' \
'for _, job := range jobs {' \
'    go func() { results <- run(job) }()' \
'}' \
'```' '' \
'## Rules of thumb' '' \
'- Close a channel from the sender, never the receiver.' \
'- Pass a `context.Context` to anything that can block.' \
'- Prefer `errgroup` when the first error should cancel the rest.' \
| id note new "Go concurrency patterns" --collection work --tag go --tag programming)
srv=$(printf '%s\n' \
'The home server runs on a small fanless PC in the hallway cupboard.' '' \
'| Service | Port | Notes |' '| --- | --- | --- |' \
'| lifed | 8443 | sync and CalDAV |' '| Caddy | 443 | TLS for everything |' '| Backups | – | nightly, to the NAS |' '' \
"The sync worker follows the patterns in [[$go]]." \
| id note new "Home server setup" --collection work --tag homelab)
note() { local title=$1 coll=$2 tag=$3; shift 3; printf '%s\n' "$@" | "$BIN/life" --offline note new "$title" --collection "$coll" --tag "$tag" >/dev/null; }
note "Sourdough bread" home cooking 'A loaf for Sunday: start Saturday evening.' '' \
  '1. 500 g flour, 350 g water, 100 g starter, 10 g salt' '2. Stretch and fold four times, 30 minutes apart' \
  '3. Shape, then proof in the fridge overnight' '4. Bake at 250 °C: 20 minutes covered, 25 uncovered' '' \
  '> Lower the water to 330 g with fresh flour.'
note "Lisbon trip" home travel 'Five days in Lisbon in March.' '' '- [x] Book the flights' '- [x] Book the apartment in Alfama' \
  '- [ ] Train tickets to Sintra' '- [ ] Pack the rain jacket' '- [ ] Download offline maps'
note "Reading notes: Deep Work" reading books 'Cal Newport, *Deep Work*.' '' \
  '- Schedule every minute of the working day, then adjust.' '- Shut down completely at the end of the day.' \
  '- Boredom is a skill: do not reach for the phone at every pause.'
note "Network map" work homelab 'The home network: router in the hallway, switch under the desk, NAS in the cupboard.' '' \
  '- 192.168.1.1: router' '- 192.168.1.10: home server' '- 192.168.1.20: NAS' '' "Ports and services: see [[$srv]]."
note "Garden plan" home garden 'Ideas for the garden next spring: a herb bed by the kitchen door, tomatoes along the south wall, and a bench under the apple tree.'
note "Giving better talks" work speaking 'Ten things that make a talk easy to follow: one idea per slide, big type, a story, and a clear ask at the end.'

# Memos, ideas, projects
life memo "Call the plumber about the kitchen tap" >/dev/null
life memo "Buy a birthday gift for Sam: a cookbook?" >/dev/null
life memo "Weekly review on Sunday evening" >/dev/null
printf '%s\n' 'Two days a week by bike: 25 minutes each way, no traffic.' | "$BIN/life" --offline idea new "Bike to work twice a week" --tag health >/dev/null
printf '%s\n' 'Pick 40 photos from this year and order a printed book for the family.' | "$BIN/life" --offline idea new "Family photo book" >/dev/null
printf '%s\n' 'A small board by the door: weather, bins day, the next train.' | "$BIN/life" --offline idea new "Hallway dashboard" --tag homelab >/dev/null
kitchen=$(printf '%s\n' 'New worktop and sink, paint the walls, better light over the counter.' '' 'Budget: 4,500 €. Contractor starts next month.' | id project new "Kitchen renovation" --tag home)
life project set "$kitchen" status=active pinned=true >/dev/null 2>&1 || true
pt=$(printf '%s\n' 'Enough Portuguese for the Lisbon trip: 15 minutes a day.' | id project new "Learn Portuguese")
life project set "$pt" status=active >/dev/null 2>&1 || true

# Tasks: some late, some today, some ahead
task() { life task add "$1" --list "$2" ${3:+--due "$3"} ${4:+--priority "$4"} >/dev/null; }
task "Renew the car insurance" todo "$(day -4)" 1
task "Choose the worktop" todo "$(day -2)" 2
task "Lesson 12: past tense" todo "$(day -1)"
task "Send the year-end report" todo "$TODAY" 1
task "Wrap the presents" todo "$TODAY"
task "Book the Sintra train" todo "$TODAY"
task "Get three quotes for the sink" todo "$(day 2)"
task "Pick a paint colour" todo "$(day 3)"
task "Back up the NAS" todo "$(day 4)"
task "Plan the photo book" todo "$(day 9)"
task "Clean the bike chain" todo
task "Answer Marie about the budget" work-tasks "$(day -1)"
task "Review the Q1 roadmap" work-tasks "$(day 2)"
task "Prepare the team retro" work-tasks "$(day 3)"
task "Update the on-call rota" work-tasks "$(day 4)"
task "Write the release notes" work-tasks
for t in "Coffee beans" "Oat milk" "Lemons" "Bread flour" "Parmesan" "Clementines"; do task "$t" groceries; done
for t in "Light bulbs E27" "Wood filler" "Masking tape"; do task "$t" diy; done

# Events: this week and today
ev() { life cal add "$1" --calendar "$2" --start "$3" ${4:+--duration "$4"} ${5:+--location "$5"} ${6:+--rrule "$6"} >/dev/null; }
ev "Team stand-up" team "$(wd 0) 09:30" 15m "" "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
ev "1:1 with Marie" team "$(wd 1) 11:00" 30m
ev "Planning: Q1 roadmap" team "$(wd 2) 13:00" 1h30m
ev "Climbing" personal "$(wd 2) 18:30" 2h "" "FREQ=WEEKLY;BYDAY=WE"
ev "Dentist" personal "$(wd 3) 14:00" 45m "Rue de la Loi 12"
ev "Team lunch" team "$(wd 4) 12:30" 1h30m "Chez Léon"
ev "Farmers' market" personal "$TODAY 09:00" 1h30m
ev "Christmas market with Sam" personal "$TODAY 15:00" 2h
ev "Dinner with Ana and Tom" personal "$TODAY 19:30" 2h30m "Ana's place"
ev "Sam's birthday" personal "$(day 1)"
ev "Long run" personal "$(day 1) 10:00" 1h30m

# Journal
j() { printf '%s\n' "$3" | "$BIN/life" --offline journal new "$2" --journal journal --date "$1" >/dev/null; }
j "$(day -5)" "Back to it" "Cold, bright morning. Cleared the inbox and sketched the kitchen layout on paper."
j "$(day -4)" "Small wins" "Finally answered the contractor. Portuguese lesson on the train."
j "$(day -3)" "A good Wednesday" "Finished the Q1 plan draft and went climbing in the evening: finally sent the blue route."
j "$(day -1)" "Team lunch" "Long lunch with the team. Everyone is tired and ready for the holidays."

# Contacts
ct() { life contact new "$@" --addressbook contacts --no-edit >/dev/null; }
ct "Ana Ribeiro" --email ana.ribeiro@example.org --phone "+32 470 12 34 56"
ct "Tom Peeters" --email tom@example.org --org "Peeters Kitchens"
ct "Marie Dubois" --email marie.dubois@example.com --org "Acme" --phone "+32 2 555 01 23"
ct "Sam Janssens" --phone "+32 499 98 76 54"
ct "Lucas Martin" --email lucas@example.net --org "Climbing club"
ct "Noor Haddad" --email noor@example.org

# Bookmarks, in folders
while IFS='|' read -r url title coll tag folder; do
  life bookmark add "$url" --title "$title" --collection "$coll" --tag "$tag" >/dev/null
  life bookmark set "$(idof bookmark "$title")" "category=$folder" >/dev/null
done <<'L'
https://go.dev/doc/effective_go|Effective Go|work|go|Dev / Go
https://pkg.go.dev/golang.org/x/sync/errgroup|errgroup package|work|go|Dev / Go
https://sqlite.org/lang.html|SQL As Understood By SQLite|work|sqlite|Dev / Databases
https://svelte.dev/docs|Svelte documentation|work|svelte|Dev / Web
https://developer.mozilla.org/en-US/docs/Web/CSS/grid|CSS grid layout|work|css|Dev / Web
https://www.rfc-editor.org/rfc/rfc5545|RFC 5545: iCalendar|work|standards|Dev / Standards
https://www.kingarthurbaking.com/recipes|Baking recipes|home|cooking|Home / Cooking
https://en.wikipedia.org/wiki/Sintra|Sintra|home|travel|Travel / Lisbon
https://www.visitlisboa.com/|Visit Lisboa|home|travel|Travel / Lisbon
https://www.gutenberg.org/|Project Gutenberg|reading|books|Reading
https://openstreetmap.org/|OpenStreetMap|reading|maps|Reading
L

# Feeds: text-only public blogs (no third-party artwork in the pictures)
while IFS='|' read -r url folder; do
  life feed add "$url" --collection work >/dev/null
done <<'L'
https://go.dev/blog/feed.atom|Dev
https://blog.rust-lang.org/feed.xml|Dev
https://svelte.dev/blog/rss.xml|Dev
https://hacks.mozilla.org/feed/|Web
L
for f in "The Go Blog|Dev" "Rust Blog|Dev" "Svelte blog|Dev" "Mozilla Hacks – the Web developer blog|Web"; do
  id_=$(idof feed "${f%|*}"); [ -n "$id_" ] && life feed set "$id_" "category=${f#*|}" >/dev/null
done

# Pins
for n in "Lisbon trip" "Sourdough bread" "Home server setup"; do life note set "$(idof note "$n")" pinned=true >/dev/null; done
life idea set "$(idof idea "Hallway dashboard")" pinned=true >/dev/null

# Today's shopping lists are a device setting (Settings → Tasks).
shop=$("$BIN/life" --offline collections list --json | python3 -c '
import json, sys
d = json.load(sys.stdin); d = d if isinstance(d, list) else d.get("collections", d)
ids = {c["slug"]: c["id"] for c in d}
print(json.dumps([ids["groceries"], ids["diy"]]))')
python3 - "$XDG_DATA_HOME/life/life.db" "$shop" <<'PY'
import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
db.execute("INSERT INTO settings(key, value) VALUES ('today.shopping', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", (sys.argv[2],))
db.commit()
PY

# Send everything to the server, let it read the feeds, and pull the entries.
"$BIN/life" sync >/dev/null
"$BIN/life" feed refresh >/dev/null 2>&1 || true
sleep 8
"$BIN/life" sync >/dev/null
echo "seeded: $("$BIN/life" --offline feed entries --format plain | wc -l) feed entries"
