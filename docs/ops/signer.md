# Signer service (chain-head anchoring, TAQ-56, D-071)

The `signer` container signs the head of every site's record chain (migration 011) with an
Ed25519 key that only it can read, and stores the result in `signed_heads`. After a head is
signed, the past cannot be rewritten *and re-chained* without the signature check
(`repository.VerifyChain`) noticing. It does **not** stop the application role from
appending a false change: that appears as a new chain entry with its origin. The claim is
"tamper-evident history anchored outside the app".

* **What runs.** Own uid (10010), key file `0400` on its own volume `signer_keys` (`/keys`),
  DB role `sp_signer` (read chain tables, append to `signed_heads` and `keyring`, nothing
  else). Signs due heads every minute: *hourly*, *day_end* (first signature after the
  site's local midnight) and *on_demand*: `POST http://signer:9092/sign?site_id=<uuid>`
  from inside the compose network (for a proof-pack export). Refuses a lower seq, a different
  hash at a signed seq, a changed entry at the last signed seq and broken links since then
  (logged as errors; the signer stays up). `GET /health`, `GET /pubkey`, and `GET /heads/latest`
  (newest head per site from its own record, for the worker's hourly `chain_verify`; 503 until the
  first tick ran). While the worker cannot reach it, every site without a proven break reads `error`
  and "chain verification stale" fires after 3 hours (D-148).
* **Key generation (install time).** `make signer-key` (`make up` and `deploy.sh` run it):
  creates `/keys/signer.key` if missing, prints the **fingerprint**. Record the fingerprint
  somewhere that is not this server (owner's safe, the client contract): verifiers pin it.
  The key is never in an image, `.env`, a log or the repo. Without a key the signer exits.
* **Pin for the web's per-record check (D-086).** Set `CHAIN_KEY_PINS=<fingerprint>` in `.env` (the one `make signer-key` printed,
  from your own record of it, never read back from the database) and recreate the API (`docker compose up -d`). Several are
  comma-separated; Every pin must be a key in the keyring, else every record reads "Not checked": a typo, a fingerprint added before its key is there, or a removed keyring row. A value that is not 64 hex characters does the same and is logged as an error at start; the API and the worker (SOS delivery) still start. Without it the record drawer says "signed (key not
  pinned)": a database owner who swaps the keyring and heads would look the same. With it, heads under any other key read "Not checked".
  A rotation needs no change (the handover is followed from the pinned key). **After a new epoch for a lost key add the new fingerprint and keep the
  old one** (`CHAIN_KEY_PINS=<old>,<new>`): until the new one is pinned every signed record reads "Not checked", also with no pin at all.
  **After a key compromise, remove the old key** (`CHAIN_KEY_PINS=<new>`): while it stays pinned its holder can backdate a signature and
  the record still reads as signed (D-086); records signed only by the old key then read "Not checked".
  Host root can change this setting, so it is still not independent proof.
* **Backup.** Copy the key once, offline, to the owner's safe:
  `docker compose run --rm --no-deps -T --entrypoint cat signer /keys/signer.key`
  (prints the seed to the terminal: do it on the server console, not over a logged session).
  It is deliberately **not** part of `make backup-db` or the off-site backup: the vendor
  who holds database backups must not hold the key. The `keyring` and `signed_heads` rows
  are in the database dump.
* **Rotation (planned, e.g. yearly or staff change).** Generate the new key on a scratch
  volume/path, then, with both key files readable by the command:
  `signer rotate --old-key OLD --new-key NEW` (needs `SIGNER_DATABASE_URL`). Both keys sign
  the keyring entry (new key = possession, old key = handover). Put NEW at
  `/keys/signer.key` (remove OLD from the volume, keep it offline), restart the signer. Old
  heads stay valid; clients that pinned the old fingerprint follow the chain of handovers
  and need no new pin. Heads signed with the old key *after* the rotation are refused.
* **Loss or compromise.** The old key cannot vouch for a successor. Start a new epoch:
  `signer new-epoch --new-key NEW --reason "key leaked"` , install NEW, restart. Epoch n+1
  keys are **not** trusted until each client re-pins the new fingerprint out of band, **and the old key is not treated as retired by a client until it has pinned the new key**: until then the
  old (leaked) key still verifies heads signed after the new epoch began. Tell every client to pin the new fingerprint first; `signer verify` shows `WARNING: untrusted new_epoch present` while a client has not (`garda-verify` and the online check warn too, D-087);
  heads signed in epoch n stay verifiable under the old pin but a compromise means nothing
  signed by that key after the leak is evidence: note the date in the incident log. If the
  key is merely lost the same procedure applies (there is no recovery of a lost key).
* **The signer's own record.** `/keys/signed-heads.jsonl` (same volume, 0600) lists every head it signed, written
  before the database insert. If `signed_heads` loses rows (wiped, restored from an old dump) the signer logs `SIGNED
  HEADS LOST FROM THE DATABASE`, refuses to sign the affected sites and goes unhealthy: look at who changed the
  database, then `docker compose exec signer /app/signer restore-heads`. Each line links to the previous one (hash) and carries a signature.
  * **A line that is not a head this signer wrote** (unknown key, bad signature) is set aside and logged at start (`high-water file: line set aside`); it does
    not stop signing. If such a line shows up *while the signer runs*, or lines of a real site are signed by a key the keyring lacks (the keyring was wiped), the
    signer's health (`/health`, `docker compose ps`) turns red and says so: someone wrote to the signer volume or to the database. Find out who, keep the file as
    evidence, then restart the signer (that acknowledges the lines found at start). Lines of a real site signed by a key the keyring lacks keep the health red even after a restart: once the cause is understood, move the file aside as in the hard-error steps below.
  * **A hard error** (a line removed, changed or reordered, links stripped, text that is not JSON) stops the signer from starting, and `restore-heads` and `export` read the
    same file and stop too. Recovery: stop the signer; move the file aside (`mv /keys/signed-heads.jsonl /keys/signed-heads.jsonl.damaged`, keep it, it is evidence);
    put the newest offline backup of the file in its place (or leave it absent: the signer then starts with an empty record); start the signer; run
    `restore-heads` if the database lacks heads the backup has. What is lost without a backup is only the signer's memory beyond the database: the database still
    refuses a lower or a different head. Compare the moved-aside file with `signer export` copies taken off the box to see what was changed.
  * A crash in the middle of a write leaves a torn last line; only `signer run` cuts it at start (nothing was signed from it; `verify`, `export` and `restore-heads`
    never write the file).
  * **Limits of the file, plainly.** The link and the signatures do not detect: deleting the newest lines, replacing the file with an older valid copy, or any
    change by someone who also has the key or can write `signed_heads` and `keyring`. Host root plus the signer volume can wedge the signer (a hard error at start),
    replay an old file or rewrite the tail. Heads already copied off the box (`signer export`) cannot be changed by them; that is what the offline copy is for.
  Back this file up with the key (offline); it is small. Losing it removes the signer's memory, not the evidence already in the database.
* **Export for offline anchoring.** `docker compose exec -T signer /app/signer export > heads.json` (all sites, or
  `--site`): heads from the signer's own record plus the keyring, JSON, verifiable with the public key and the
  `garda-head:v1|site|seq|entry_hash|signed_at|key_id` payload. Copy it off the box (daily delivery is TAQ-22).
* **Check.** `docker compose exec signer /app/signer verify --site <uuid> --pin <fingerprint> --max-age 26h`: exit 1 with
  `BROKEN`, `UNSIGNED` (entries, no signed head) or `STALE` (entries after a head older than the limit).
* **Verification for clients (TAQ-18, D-073).** `GET /api/v1/sites/<id>/chain/verify?from=&to=&pin=` answers valid or the first
  broken record; `GET .../chain/export?from=&to=` gives the bundle that the client checks on their own machine with
  `garda-verify --pin <fingerprint> --expect-from <day> --expect-to <day> bundle.zip` (no database, no network; static binary, also at `/app/garda-verify` in the
  image; build: `CGO_ENABLED=0 GOOS=linux|darwin|windows GOARCH=amd64|arm64 go build -trimpath -o garda-verify ./cmd/garda-verify`).
  Hand the client the fingerprint printed by `make signer-key` in person or on paper, not in the same mail as the bundle.
  Guide and bundle format: [chain-verification.md](../chain-verification.md) / [chain-verification.id.md](../chain-verification.id.md).
  An UNSIGNED, UNSIGNED TAIL or STALE result is an operations problem (since D-075 an export asks the signer first: the bundle's `manifest.json` names why it did not sign, and `SIGNER_URL` must reach the signer from the API and worker) (the signer is not running or cannot sign: see "Check" above), not tampering.
* **Monitoring.** `docker compose ps signer` (healthy), `docker compose logs signer` (`sign
  due heads` errors = a site's chain does not verify: treat as an incident).
