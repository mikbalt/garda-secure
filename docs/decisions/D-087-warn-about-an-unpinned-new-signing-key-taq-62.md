---
status: Accepted
date: 2026-12-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-087 - Warn about an unpinned new signing key (TAQ-62)
- Status: accepted 2026-12-07. Closes the follow-up of D-077. No migration, no change to the trust rules, results or exit codes.
- `chainproof.Verify` reports every `new_epoch` entry the caller did not pin, in new fields `key_warnings` and `unpinned_keys`, apart from `warnings`.
  `garda-verify` prints them on stderr and after any result (also a broken one); the online check adds `summary.warning` = `unpinned_new_key` and
  `summary.warning_message` (English, like `summary.message`). The web does not show the online check, so it has nothing to translate yet.
- The warning is raised for a forged self-signed row too: the verifier cannot tell it from a real new epoch. The text therefore says to confirm the
  fingerprint out of band before pinning it.
- A bundle's keyring is untrusted text, so a key id that is not a fingerprint is quoted before it is printed (also in `signer verify`).
- "Pinned" here is the caller's own `pin=` / `--pin`. The server's `CHAIN_KEY_PINS` (D-086) feeds only the per-record check, so the online check can warn
  about a key the server has pinned: the server's configuration is not the client's pin.
- Not done: the monthly proof pack does not show the warning.
