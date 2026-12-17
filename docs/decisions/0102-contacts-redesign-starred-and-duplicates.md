# 0102 — Contacts redesigned; typed fields, starred and duplicates

2026-12-17 · v0.9.0 (redesign), phase H · Spec sections 4, 10, 12

## Context

The redesign's Contacts (`docs/mockups/contacts-redesign/contacts-annotated.png`,
decision 0098) asks for the following.

- Search by name, e-mail, phone or company; the count and New beside the
  title.
- Filters: All, Starred, and one per address book.
- An A–Z rail, letter headers, avatars with initials, favourites starred.
- One line under each name: the company, else the phone or the e-mail,
  never several joined with dots.
- A header with the avatar, the name, the role and company, the address
  book and the tags, and Call, Message, E-mail, Directions and Share.
- A duplicate check across address books, with Compare and Not the same.
- Fields grouped by kind with their type (mobile, work…), the primary one
  marked; on hover copy, message, call.
- The address with a map preview, the birthday with the age and a
  countdown, the notes, and Edit as text.
- What is linked to the contact (tasks, events, notes, journal days)
  instead of an empty "Linked from: None".
- The next birthday with its reminder, and the other people at the same
  company.

The user left the map preview out (*later*, decision 0098). The old screen
had a search, the address book chips, rows with company, e-mail and phone
joined, and a contact as a list of labelled values. `davdoc` read e-mail
addresses and phone numbers without their `TYPE` or preference, and no
`URL`.

## Decision

- **Typed and preferred values are read from the lines' parameters.**
  `davdoc` gives each e-mail address and phone number a label: its type and
  whether it is preferred (`EmailLabels`, `PhoneLabels`, by value).
  - The type is the first `TYPE` value that names a kind (`cell`, `home`,
    `work`, `fax`…), lower case. Qualifiers (`voice`, `internet`, `text`,
    `pref`…) are skipped. Without a `TYPE`, an Apple label of the line's
    group (`item1.X-ABLabel:_$!<Mobile>!$_`) gives it: `cell`, or a custom
    label as written.
  - Preferred is `PREF` (vCard 4.0) or `TYPE=pref` (3.0).
  - Writing, a line whose label changed gets new parameters in the card's
    version (`TYPE=work;PREF=1`, or `TYPE=WORK,PREF` in 3.0). Its other
    parameters (`VALUE=TEXT`) and qualifiers are kept, and an Apple label
    of its group goes, since it would override the type. Every other line
    keeps its bytes.
  - Labels are by value, and `nil` keeps them all. The Life Markdown
    document and the CLI have no labels, so editing as text never changes
    them. A label whose value went is ignored.
- **`URL` lines are read and written** as `urls` in Life Markdown, between
  `phones` and `addresses`, like the other lists.
- **Starred is the category `starred`** (any case) in `CATEGORIES`. It
  syncs to every CardDAV client as an ordinary category, and DAVx⁵ shows it
  as a group. The app shows the other categories as tags, and the star
  apart.
- **A pure duplicate finder** (`davdoc.Duplicates`) takes every card and
  gives the pairs that share:
  - a phone number: the last eight digits, so `+32 470 12 34 56` and
    `0470 12 34 56` match; numbers under six digits are left out;
  - an e-mail address, case ignored;
  - a name of two words or more, accents, case and word order ignored
    (`Dubois, Raphaël` is `Raphael Dubois`).

  Each pair comes once, with its strongest reason (phone, then e-mail, then
  name), sorted. It is table-tested.
- **"Not the same" is kept on the device**, in the app's local storage, as
  pairs of contact IDs. Syncing it, and merging two contacts, are *later*.
  Compare shows both contacts side by side and opens the other.
- **The app's contact service:**
  - `Search` also matches the company, and names and companies match
    without accents (`raphael` finds Raphaël). This is in `core/dav`, so
    `life contact find` does it too.
  - Rows carry the preferred e-mail and phone, the job title and the star.
  - `Get` carries the typed values, the websites, the tags, the star, the
    vCard version, the contact's `dav:` ref, its duplicates and the people
    at the same company (organisation equal, accents and case ignored).
  - `Save` takes typed values; only one can be preferred.
  - `Star(id, on)`; `VCard(id)` gives the card as stored, and
    `SaveVCard(id, file)` writes it, byte for byte.
- **The shell** gets `SaveVCard(id, name)`: a save dialog on the desktop.
  On Android the app copies the vCard to the clipboard instead.
- **The screen** (`screens/Contacts.svelte`, `components/contacts/`):
  - **The list:**
    - the title with the count and +, and the search;
    - the chips All (with the count), Starred, and the address books
      (`CollectionChips` takes extra chips; dropping contacts on a book
      still moves them);
    - letter headers and the A–Z rail (letters without contacts dimmed; a
      click goes to the letter or the next one);
    - avatars with initials, in a palette colour picked from the ID.
  - **The contact:**
    - the header and the actions. Call, Message and E-mail use the
      preferred value. Directions opens the first address: OpenStreetMap
      on the desktop, `geo:` (the maps app) on the phone. Share vCard
      saves or copies it.
    - ⋯ has Edit as text, Move to, and Delete.
    - The duplicate banner shows the first pair not dismissed.
  - **The fields card:** phone, e-mail, address, website, birthday (age and
    countdown) and note, with the type and "primary" when there are
    several. Hover shows call, message and copy. The footer has the address
    book, the last change, the vCard version and Edit as text.
  - **Beside it** (`ContactSide`):
    - Linked: links both ways, and a search that links a note or another
      item to the contact (it is written in that item's `links`);
    - Upcoming: the next birthday, with the age and the countdown;
    - Same company.
  - **The form** edits types and the primary value, websites and tags.
    Addresses are still edited as text.
  - The pure parts (initials, letters, filters, the line under a name,
    labels, birthday countdown, address lines, map links, the dismissed
    pairs) are in `lib/contacts.ts`, tested.

## Consequences

- A card from Apple, DAVx⁵ or Thunderbird shows its types as those apps
  set them. Changing a type in the app rewrites that one line.
- Starring a contact in the app adds `starred` to its categories on every
  device and in CardDAV clients; starring it elsewhere by adding that
  category shows the star here.
- The duplicate check reads every card each time a contact opens. That is
  cheap for hundreds of contacts; an index is *later* if address books grow
  large.
- *Later*: the map preview; the birthday's reminder (the mockup's "Reminder
  1 day before · Change"); merging duplicates; syncing "Not the same";
  photos (`PHOTO`) in avatars; editing addresses in the form.
- Not checked: the phone's layout (as for phases B–G).
