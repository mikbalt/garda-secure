---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-079 - Retention batches, proof pack limits, export log page (TAQ-57, PR B)
- Status: accepted 2026-12-02. No migration.
- **Retention.** `ClearAttendanceGPS` and `ClearScanGPS` pick and chain records ordered by site and handle 200 per transaction (500 batches per run, the same ~100k rows), so a site's chain head lock, held until commit, is held for a fraction of a second and sites are locked one after the other in one order. Notification and push clearing (no chain) keep 5000.
- **`record_chain.created_at` is not monotonic in `seq`.** `chain_append` takes the time before it waits for the head lock, so under concurrent writers a later `seq` can carry an earlier `created_at`. Left as is: the entry hash binds both, the verifier and the signer order by `seq`, and exports select by `created_at` range, which is why a bundle also runs on to the entries that amend its records (D-075). Do not use `created_at` order as chain order.
- **Proof pack.** The whole read (bundle and figures) has a deadline (endpoint: the export timeout; job: 5 min) on top of the per-statement timeout, and the PDF is rendered after the snapshot is released. A deadline counts as a timeout (`verify_too_large` / `not_proven`). Write-once of the final copy is tested against a real MinIO-compatible server (CI starts the stack's pinned image; skipped without `MINIO_TEST_ENDPOINT`), versioned bucket and a race included. A signed final copy is not replaced or shadowed by a later unsigned run (tested).
- **Export log page.** Reports > Export log (admin, supervisor; same capability as the proof pack) lists `GET /sites/:id/chain/exports`. Only `signed` is quiet; `reused` (a head signed a moment before) and `stored` (a read of the kept copy) are explained; `unreachable`, `refused`, `not_configured` and an empty value are warnings, with a notice above the table. The system's own rows are hidden unless asked for.
- **Signer follow-ups (D-077).** `CheckState` sends one query for all sites named by unknown-key lines, so a writer of the volume cannot make the tick cost grow with the number of forged lines.
- **Flaky `TestSignedQRCodes`.** Web responses carry a fresh windowed payload every time (`DecorateQR`); the test compared the text with the one from creation, which only matched inside the same second (about 10 percent of runs failed). It now checks the version and that the text verifies for the checkpoint, and counts only the audit rows it caused.
- **Review fixes (#87).** The whole-read deadline of the endpoint is twice the export timeout (bundle and figures can each use the statement timeout); the job keeps 5 min against 2. A pack made now with a status other than `signed` also downloads as `.open.pdf`. The export log's warning counts the rows of the page shown (the newest 50). A database error while `CheckState` looks up the sites of set-aside lines is returned and turns the health red (it no longer counts as "no known site"). The retention UPDATEs re-check that GPS is still to be cleared, so two overlapping runs chain each record once (tested); a row-lock conflict between two overlapping runs can still make Postgres abort one of them, and the next tick retries.
- **Untrusted `new_epoch` is shown only by `signer verify`.** The online check (`/chain/verify`) and `garda-verify` do not yet warn that an unpinned new epoch is present, so until a client pins the new key they do not tell it that the old key is not treated as retired (D-077). Follow-up.
