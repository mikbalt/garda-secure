---
status: Accepted
date: 2026-12-01
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-077 - Signer and chain hardening (TAQ-57, PR A)
- Status: accepted 2026-12-01. Follows D-071 (signer, roles) and D-075. Migration 016. No change to the verifier, the exit codes or the signer's refusal rules (one new warning line in `signer verify`, below).
- **High-water file.** Every line after the first carries `prev`, the sha256 of the previous accepted line; the first carries none. There is no "unlinked prefix": a file whose links were stripped, or a line
  that was removed, changed or reordered, is a hard error at load (the signer will not start). Files from before this change (no links) are refused the same way: recover as in the runbook (the signer was
  not yet in service when this was written; the database still holds every head). Every head is also checked against the keyring on load (`signer.Authenticate`): a line whose key is unknown or whose
  signature does not verify is **set aside** (logged, left in the file, not counted as a signed head, not exported, not restored) and does not stop the signer, so a writer of the volume cannot inject a high fake
  head to block signing. The next real line links to the last accepted line, so honest lines before and after a set-aside line keep loading across restarts. Garbage that is not JSON is a hard error (loud
  damage, not a plausible head).
- **Not detectable by the link, stated plainly:** deleting the newest lines (tail truncation), replacing the file with an older valid copy (replay), and any change by someone who also holds the key or writes
  `signed_heads` and `keyring`. Host root plus the signer volume still wins: it can edit the file to wedge the signer (a hard error at start), replay an old file, or rewrite the tail. What stays: the database
  still refuses a lower or different head (`signed_heads` and the trigger), and a copy taken off the box (`signer export`, TAQ-22) cannot be changed afterwards. This raises the bar, it does not remove the host.
- **Set-aside lines are an alert, not a log line.** `signer run` re-reads the file every tick (`CheckState`, read-only). `/health` (and so the container health) turns red when a line appears that this signer did
  not write while it runs (restarting acknowledges the lines found at start, which are logged then), when the file can no longer be read, or when set-aside lines of a site that has a chain are signed by a key the
  keyring lacks (an owner who wiped `signed_heads` and the keyring: `ErrHeadsLost` cannot fire then). The body names the problem. No Prometheus metric: the signer has no metrics endpoint.
- **Read-only means read-only.** `signer verify`, `export` and `restore-heads` never write the file. A half-written last line is ignored in memory and `Append` refuses until `signer run`
  starts (`Signer.Startup`: authenticate, cut the torn tail, check the key against the keyring). `New` no longer reads the file; first use loads it (read-only). `signer verify` now fails
  when the file cannot be read (before, it silently verified without it) and, as before, when the file holds a line that is not a head the keyring knows (forged: non-zero exit with the line named).
- **Keyring retirement.** A key is retired only by a successor the verifier trusts (a valid rotation from a trusted key, or a pinned new epoch). A junk or backdated self-signed `new_epoch`
  row can no longer retire real keys and stop every head from verifying. **Consequence, plainly: an unpinned `new_epoch` no longer retires the old key for that client.** After a key compromise the old key
  keeps verifying NEW heads (anyone holding it can sign them) until the client pins the new epoch's key; only then is the old key retired for that client. So the compromise steps are: new epoch, then every
  client pins the new fingerprint (runbook), and until they have, treat nothing signed after the leak as evidence. `signer verify` prints `WARNING: untrusted new_epoch present ...` (stderr, exit code unchanged) while
  an unpinned epoch exists; the online endpoint and `garda-verify` do not show it yet (follow-up).
- **Roles (migration 016).** `sp_runtime` loses UPDATE, DELETE and TRUNCATE on `flag_reviews` and `export_audit`; the app only inserts (`ON CONFLICT DO NOTHING`) and reads them.
  The triggers stay (they bind the owner). `garda_apply_role_grants()` is replaced, so `make db-roles` applies the same. `audit_log` is left as is (not in scope here).
- **Not done / known.** A volume restored from an older snapshot has no memory of the newest heads (the database still has them and still refuses lower or different heads); the signer does
  not backfill the file from the database. Tests: forged high head, junk keyring row, link stripping, torn line, older snapshot, two sites with one lost, quiet-site repair after a restart, hard error then recovery,
  a set-aside line in the middle across restarts, a line forged while running, a wiped keyring.
