---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-179 - Tests build garda-verify with the host's executable suffix
- **Status.** accepted (2026-12-22).
- **Context.** Five integration tests built `cmd/garda-verify` to a path without an extension and then ran it. Windows
  only runs a file by path when it has an executable extension, so on a Windows PC every run failed to start and the
  tests failed with exit -1 (TAQ-140). CI runs on Linux, so it never showed.
- **Decision.** One helper, `buildVerifier` in `internal/integration/helpers_test.go`, builds the binary and adds
  `.exe` when `runtime.GOOS == "windows"`. All five tests call it.
- **Consequences.** Test code only. A new test that runs garda-verify uses `buildVerifier` and works on Windows
  too.
