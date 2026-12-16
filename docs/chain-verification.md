# Checking that your records were not changed

*Bahasa Indonesia: [chain-verification.id.md](chain-verification.id.md)*

GARDA keeps every attendance, patrol scan and incident record of a site in a chain. Each entry
holds a fingerprint (a hash) of its record and of the entry before it, so changing or deleting
anything breaks the chain from that point on. A separate **signer** also signs the newest entry
of every site, on a key that the GARDA application cannot reach. You can check all of this
yourself, without trusting the vendor's word, with the tool `garda-verify`.

## What you need

1. **The signer key fingerprint.** 64 characters. You get it when the system is installed (on
   paper or in person). Keep it somewhere the vendor cannot change. This is the one thing you
   must hold yourself: it is what makes a forged signature useless.
2. **An export bundle** for the site and the dates you want checked (a `.zip`). Ask your GARDA
   administrator, or an admin or supervisor can download it in the dashboard API
   (`GET /api/v1/sites/<site>/chain/export?from=2026-11-01&to=2026-11-30`).
   The bundle holds the text of the records, so treat it like the records themselves.
3. **`garda-verify`**, one small file for Linux, macOS or Windows. It needs no installation, no
   internet and no account. It only reads the bundle.

## Run it

```
garda-verify --pin <fingerprint> --expect-from 2026-11-01 --expect-to 2026-11-30 garda-chain-1234abcd-2026-11-01_2026-11-30.zip
```

Always give `--expect-from` and `--expect-to` (the first and last day you asked for, in the site's
time zone). Without them the tool only knows the range the person who made the bundle *says* it
covers: the tool then ends with `RANGE NOT AUTHENTICATED` (exit 11), never with `VALID`. Use an end date that is
at least a day old: the bundle has to end at a signed head made after your range, so an expected range that ends
today or later can never pass (a head cannot be signed after the end of today). Only if you really cannot give a
range, add `--no-range-check`: the result is then printed as `VALID (range not checked)`.

Result and exit code:

| Result | Exit code | What it means |
|---|---|---|
| `VALID` | 0 | The entries in the bundle link to each other, the records it carries match their entries, and its signed heads are genuine and match the chain. Read "What VALID does not prove" below before you rely on it. |
| `BROKEN` (record or chain) | 1 | A record or a chain entry was changed, deleted or reordered. The output names the **first** one: sequence number, kind (`attendance`, `scan`, `incident`, `incident_amendment`), record id and the reason. |
| *(usage error)* | 2 | Wrong arguments, for example no `--pin`. |
| bundle problem | 3 | The file is not a GARDA bundle, is damaged, does not match its own file hashes, or its range does not fit its entries. (The file hashes only catch damage and careless edits.) |
| `BROKEN` (signed head) | 4 | A signature does not hold, the signing key is not the one you pinned (**wrong fingerprint**), or the chain no longer matches what the signer signed (the past was rewritten). |
| `UNSIGNED` | 5 | The chain has entries but no signed head at all. Nothing anchors it. |
| `STALE` | 6 | There are entries after the newest signed head and that head is older than `--max-age` (default 26 hours). Usually the signer stopped. This is not proof of tampering; ask the vendor why. |
| `UNSIGNED TAIL` | 7 | The last entries of the bundle come after the newest signed head, so no signature vouches for them. A bundle that was cut short looks exactly like this. Since D-075 an export asks the signer for a fresh head first, so an honest bundle ends on a signed head and this is **rare**: it now means the signer did not answer or refused (the output and `manifest.json` say why: `signing`, `signing_reason` = `signer_unreachable`, `signer_refused`, `signer_unconfigured` or `signer_error`), or entries were made in the last seconds. Export again once the signer is healthy. **Not valid.** |
| `UNVERIFIED RECORDS` | 8 | A record in the bundle is said to have changed again, and the entry that changed it is not in the bundle, so its text cannot be checked. Since D-075 an export runs on to the first signed head (or the chain's end) that covers every amending entry, so for an honest export this no longer happens; it is left for a bundle that was cut back, or whose label "superseded" nothing in the bundle proves. `--allow-unverified-records` changes the answer to exit 12 (`UNVERIFIED RECORDS ACCEPTED`), which is **still not valid**: the output says how many entries, and what share, were not checked. |
| `NO ENTRIES` | 9 | The bundle has no entry. It proves nothing about the range: a signature cannot show that a site had no entries. **Not valid.** |
| `RANGE MISMATCH` | 10 | The bundle does not cover the range you gave with `--expect-from` / `--expect-to`: it was made for other dates, it starts from a head signed after your range began, or its newest signed head is older than the end of your range. **Not valid.** |
| `RANGE NOT AUTHENTICATED` | 11 | The chain and the signatures hold, but you gave no `--expect-from` / `--expect-to`, so the range is only what the exporter says (a bundle cut at an older signed head, started late, or an old genuine one looks the same). Give the range, or accept it knowingly with `--no-range-check` (exit 0, printed as `VALID (range not checked)`). **Not valid.** |
| `UNVERIFIED RECORDS ACCEPTED` | 12 | As 8, but you passed `--allow-unverified-records`. Not exit 0 on purpose: a flag added out of habit must not turn it into a pass. |
| `ANCHOR MISMATCH` | 13 | The bundle contradicts an anchor email you gave with `--anchor`: the entry at that number is a different one (the past was rewritten), the chain is now shorter than it was, or the anchor is for another site, was edited, or was signed by a key you did not pin. **Not valid.** |
| `ANCHOR NOT COVERED` | 14 | Everything in the bundle holds, but it does not reach the anchor's entry (made for earlier or later days). Export a range that includes the anchor's date. **Not valid.** |

Besides the result the tool prints when the newest signed head was signed and when the bundle was exported
(by the exporter's clock), and warns when the bundle is older than `--max-age`: an old bundle is still
"valid" for what it holds, but it says nothing about what happened after it was made. Other options: `--json` (machine-readable result), `--max-age 48h` (or `0` to switch the check off),
`--trust-first-use` (accept the first key in the bundle when you hold no fingerprint; weaker,
because then the bundle vouches for itself).

**Today's records.** An export is signed at the moment it is made, so it vouches for entries up to that moment. A range that has not ended yet
(`--expect-to` today) cannot be authenticated, because no signature can vouch for entries made after it: the tool says `RANGE MISMATCH` (exit 10).
Check a day once it is over (export again after midnight: the new head is signed after the day ended), or use `--no-range-check` knowingly.

Write down the **bundle sha256** that the tool prints. If you later get the same range again,
the same hash means the same bundle.

## The daily anchor email

Once a day, from 06:00 in the site's time zone, GARDA can email the **anchor** of a site to the addresses you choose: the newest
signed head of its record chain (site, entry number, hash, signing time, signer key fingerprint, signature). It is a copy that
lives in your mailbox, outside the server. Email only. Turn it on under *Settings -> Notification rules -> Daily anchor email*,
per site.

**Keep the emails** (a mailbox folder is enough). To compare later:

1. Ask for the export bundle of the site that includes **the date the email names in its check instructions**: the day the anchored
   record was entered. It is not necessarily the date of the email: on a quiet site the last record can be days older. (An email with
   a `WARNING` can only name the day the entry was signed, and says so.)
2. Save the email as a file (`.eml`, "download original"), or copy its text from `-----BEGIN GARDA ANCHOR-----` to
   `-----END GARDA ANCHOR-----` into a text file.
3. Run (this is the command in the email):

```
garda-verify --pin <fingerprint> --no-range-check --anchor anchor.eml garda-chain-...zip
```

**It passes only with both** `RESULT: VALID (range not checked)` **and** `Anchor ... MATCH`. One is not enough: a chain that breaks
after the anchored entry prints `MATCH` and `RESULT: BROKEN`.

**What this checks, and what it does not.** `MATCH` shows that the chain up to the email's entry number is the one that existed when
the email was sent. It does not check older records: an export starts at a signed head before its first day, and only the records
in it are compared with their hashes. A record of an earlier day edited in the database passes the command above.

**To check older records,** ask for an export that **starts on the day they were entered and ends on the date the email names**, and
run the same command; it must pass the same way. One export covers at most 93 days. For a longer period, take as many exports as
it needs, with no day left out (let each start on the last day of the one before): the one that holds the email's date is checked
with the command above, the others without `--anchor` (`garda-verify --pin <fingerprint> --no-range-check older.zip`), and every one
must say `RESULT: VALID (range not checked)`. Only the export that reaches the email's entry is compared with the email, and the
tool does not check that two exports join.

A correction made in GARDA is added as a newer entry after the email's, so it does not turn `MATCH` into anything else.

To prove a period as well, replace `--no-range-check` with the dates, for example:

```
garda-verify --pin <fingerprint> --expect-from 2026-11-01 --expect-to 2026-11-30 --anchor anchor.eml garda-chain-...zip
```

The expected range can only pass when the bundle holds a head signed **after** `--expect-to` ended. On a site that recorded nothing
since, no such head exists and the answer is `RANGE MISMATCH` although the anchor says `MATCH`: end the range a day earlier, or use
`--no-range-check`. With an expected range the passing line is `RESULT: VALID`.

`--anchor` can be repeated, one per email. Each is reported on its own `Anchor` line as `MATCH`, `MISMATCH`, `NOT COVERED` or
`NOT CHECKED` (the bundle is unusable, or its chain breaks at or before the anchored entry, so no match can be claimed).
Use the fingerprint you were given at installation, **not** the one written in the email.

What it adds: a chain that was cut, or rewritten up to the email's entry, **after the email left**, even by someone who holds the
signer key and signed it again, no longer matches the email. What it does not add:

* Records made after the last anchor you hold are not covered by it.
* An email that does not arrive proves nothing by itself, but it is worth asking about: a stopped worker, a mail problem, or someone
  who changed the recipients all look the same. A day without new records still gets an email, with the same entry number.
* A note in the email says when entries newer than the anchor were not signed yet (usually the signer was down).
* If the database is restored from a backup, records made after that backup are gone and anchors sent in between show
  `MISMATCH`. That is correct: ask the vendor to explain it in writing.
* A message can arrive twice (the server stopped between handing it to the mail server and noting it).
* A deactivated site or client, or a removed recipient, gets nothing, also for an email that was already waiting to be retried.
* Recipients are plain addresses. **Deactivating a user account does not stop the email**: only removing the rule, or deactivating
  the site or the client, does.
* If the signed entry is no longer in the records as signed (removed or changed), the email says so with a `WARNING`.
* A day on which the server's worker was down from 06:00 to midnight gets no email, and none is sent later.

## What a valid result tells you

* In this bundle, no entry was changed, removed or reordered after it was signed, as far as the signer's key and the
  chain can show. A record that was changed in the database and then re-chained (so that it looks normal) is still caught,
  because the signed heads of the past no longer match.
* A record changed **through the application** (a supervisor's override, a clock-out) is not tampering: it adds a new entry and
  the old entries stay. The chain shows that history instead of hiding it.
* Older states of a record are not kept, so for a record that changed again inside the bundle, the
  tool checks its old entry as a link of the chain only.
* If the signer's key itself was lost or leaked, the vendor starts a new epoch and you must pin the new
  fingerprint (given to you again out of band). Until then the tool reports exit code 4.

## What VALID does NOT prove

`VALID` is a strong statement about the entries that are in the bundle. It is not a statement about everything that
happened. In particular it does **not** prove:

* **That nothing is missing.** A bundle that ends early, or leaves out the last records, can still be `VALID` if it
  ends exactly at a signed head. Give `--expect-to` (the tool then needs a signed head made *after* your range) and
  check that the entry counts look right for the period. Entries after the newest signed head are reported as
  `UNSIGNED TAIL`, never as valid.
* **That the dates are the ones you asked for.** The range written in the bundle is the claim of whoever made it.
  Only `--expect-from` and `--expect-to` check it against signing times.
* **Records that changed again outside the bundle.** A bundle runs on to cover the entries that amend its records, so
  this is only left for a bundle that was cut back; for those the text is not checked (exit 8 unless you opt out).
* **That the bundle is current.** An old, genuine bundle stays valid forever. Look at "Exported" and "newest signed head".
* **That nobody with full access to the server and to the signer's machine acted.** Someone who controls the host as
  root *and* the signer's key volume can sign a rewritten history. Pinning the fingerprint, keeping your own earlier
  bundles and signing key handovers in the presence of the client are what limit this.
* **That a site that has no entries had none.** An empty bundle is exit 9, not valid.
* **That no one saw the data.** Every export (bundle or proof pack) writes a row to the export audit (who, site, range, time,
  size, how it was signed), but the log lives in the same database as the records, and it says nothing about what was done with the file afterwards.
* **That the file hashes in the manifest protect the bundle.** They only show damage or a careless edit. The chain and
  the signed heads are what protect it.

## Online check (no tool needed)

`GET /api/v1/sites/<site>/chain/verify?from=2026-11-01&to=2026-11-30&pin=<fingerprint>` answers
`{"valid": true, "valid_pinned": true, "summary": {...}, ...}` or the first broken record, for admin, supervisor and client-readonly users. It
starts from the last signed head before your range, so a month is quick. If the range is too big or the check
takes too long it answers `verify_too_large`: use the bundle and `garda-verify` instead. The online check trusts the
server you ask; the offline check does not, which is why you should use it for anything serious. It never asks the signer to sign.

**Read `summary.state`** (with `summary.tone`: `ok`, `notice` or `broken`). Only `broken` is a failure:

| `summary.state` | `valid` | tone | Meaning |
|---|---|---|---|
| `valid_pinned` | `true` | ok | Holds, and the key you pinned vouches for it. |
| `unverified_trust` | `null` | notice | Holds, but no `pin` was given: the server vouches for itself. |
| `unsigned_tail` | `null` | notice | Nothing is wrong so far; the newest entries are not covered by a signed head yet (also: no signed head yet, or the newest one is old). Check again later. |
| `unverified_records` | `null` | notice | Holds; some records changed again after the range and could not be checked against their text. |
| `no_entries` | `null` | notice | Nothing in the range. |
| `broken` | `false` | broken | An entry, a record or a signed head does not hold. `first_break` names the first. |

`status` is still the raw verifier status. A UI shows `summary.state` and never paints anything but `broken` as a failure.
A user can have one check running and a few per minute. The online check takes the requested dates as given, so it does not run the expected-range check.

## Export audit

Every bundle and proof pack (made on request, read from the kept copies, or kept by the schedule) appends one row to `export_audit`
(migration 015, append-only like the audit log): who, site, range, when, size in bytes, the result (`ok`, `too_large`, `failed`),
`signing` (how the fresh head was got: `signed`, `reused`, `unreachable`, `refused`, `not_configured`, or `stored`) and a short detail. It holds no record
content, and never the signer's own error text. Requests turned away because the user already has an export running or started too many in a minute are not exports and are not recorded. The monthly job's rows (kind `scheduled`, actor `system`) are the final kept proof pack and failures only; they are left out of the list unless asked for (`kind=scheduled` or `include_system=true`; `actor` and `kind` also filter). `GET /api/v1/sites/<site>/chain/exports` lists the rows (admin, supervisor of the site's realm; another realm's site is 404). A bundle is not
sent unless its row was written.

Every delivery attempt of the daily anchor email is a row too (kind `anchor`, actor `system`, result `ok` or `failed`), with the
recipient, entry number, hash and attempt number in the detail. A failed attempt is retried after 30 s, 2, 10 and 30 minutes, then
hourly, 24 attempts in all (about 20 hours). Like the monthly job's rows they are listed with `kind=anchor` or `include_system=true`.

## Bundle format (`garda-chain-bundle/v1`)

A zip with these files:

| File | Content |
|---|---|
| `manifest.json` | `format`, `site_id`, `site_timezone`, `from`/`to` (requested range, UTC, end not included), `exported_at`, `anchor_seq` (0 = starts at the first entry of the site; otherwise the seq of a signed head in `heads.json` that the first entry continues from), `first_seq`, `last_seq`, `entries`, `heads`, `chain_tip_seq`/`chain_tip_hash` (the chain's head when exported), `signing` and `signing_reason` (what came of asking the signer for a fresh head when the bundle was made; only an explanation, the verdict comes from the signed heads), `files` (sha256 of the three files below). The sha256 of `manifest.json` itself is the bundle's integrity hash. |
| `entries.jsonl` | one entry per line: `seq`, `kind`, `record_id`, `record_hash`, `prev_hash`, `entry_hash` (hex), `hash_version` (1), `origin`, `created_at` (UTC, microseconds), `record_state` (`latest`, `superseded` with `next_seq`, or `deleted`), and for `latest` the exact `record` text. |
| `heads.json` | signed heads from `anchor_seq` to `last_seq`, the same fields as `signer export`: `site_id`, `seq`, `entry_hash`, `signed_at`, `reason`, `key_id`, `signature`. |
| `keyring.json` | the signer's public keys with their handover signatures, as in `signer export`. **No private key is ever in a bundle.** |

How to recompute (any language):

* `record_hash = sha256("<kind>:" + record)`, for `record_state = latest`.
* `entry_hash = sha256(version|site_id|seq|kind|record_id|record_hash|prev_hash|origin|created_at)` with the
  hashes as lowercase hex and `created_at` as `YYYY-MM-DDTHH:MM:SS.ffffff` (UTC, no `Z`), parts joined with `|`.
* The first entry links to `sha256("garda-record-chain:v1:" + site_id)` (or to the signed head at `anchor_seq`); every other entry's `prev_hash` is the
  `entry_hash` before it, and `seq` has no gaps.
* A head is `ed25519` over `garda-head:v1|site|seq|entry_hash hex|signed_at|key_id` (times UTC with 6 decimals, `Z`).
  A key counts only if its `key_id` (sha256 of the public key) is the fingerprint you pinned, or is reached from it by
  valid handovers in `keyring.json`.

A range starts at the newest signed head that was signed before the range began and ends at the first signed head
that was signed after the range ended (or at the chain's end), so that both ends are anchored by a signature and
nothing can be missing in between. When a record of the range was changed again by an entry after that head, the bundle runs on to the first signed
head (or the chain's end) that covers the amending entry, so the old entry can be checked against it. Before it is made, the export asks the signer
(inside the server's network, `SIGNER_URL`) to sign the current head, so the end is a signature made now; the signer's refusal rules are not
bypassed, and if it does not answer or refuses the bundle is still made, ends on an unsigned tail and says why. A head signed in the last 10 seconds
is reused for the next export of the same site. See "What VALID does NOT prove" for what that still leaves open.

## Monthly proof pack (PDF)

`GET /api/v1/sites/<site>/proof-pack?month=2026-11&lang=en` (admin, supervisor, client-readonly; Reports → Proof pack in the web app) returns a
PDF with the month's summaries, the chain head, the newest signed head, the key fingerprint and, on its last page, the steps
above. The scheduler also keeps the pack of the previous month from the first day of the month. It is built from the same
checks as `garda-verify` and says so plainly: **UNSIGNED TAIL** when no signature made after the month ended covers the last
records, **CHAIN CHECK FAILED** when something does not hold, **NO ACTIVITY** for a month without records. A "passed" pack is
the server checking itself: run `garda-verify` on the export bundle with the fingerprint you hold. A client user's pack leaves
out the warning-flag totals and says in one plain line when the month is not final or the chain check failed. See D-074, D-143.

## Warning: an unknown new signing key

After a key was lost or compromised, the operator starts a new epoch: a new key that vouches for itself only. **Until you
pin it, the old key still counts**, so heads that anyone holding the old key signs still verify for you. Both checks say so:

- `garda-verify` prints `WARNING: untrusted new_epoch present: epoch N key <fingerprint> ...` on stderr and at the end of its
  report (`key_warnings` and `unpinned_keys` with `--json`).
- The online check adds `summary.warning` (`unpinned_new_key`) and `summary.warning_message`.
- The monthly proof pack prints the warning on its first page, and the web shows it after you download the pack. The pack
  takes no pins, so it keeps warning after you have pinned the key. A copy kept before this was added has no warning.

The warning changes neither the result nor the exit code, so do not rely on exit 0 alone. **Confirm the new fingerprint out of
band** (from the vendor, by a channel that is not this server or the bundle), then add it as a `--pin` (`pin=`) beside any
pin you already have. If the vendor started no new epoch, do not pin it: anyone who can write the database can add such a key.
After a compromise, a signature made with the old key can be backdated to before the new epoch and still verifies while you
keep the old pin (D-077).
The monthly proof pack and the `--trust-first-use` mode are not a substitute: the pack does not show this warning, and first
use pins nothing. See D-077, D-087.
