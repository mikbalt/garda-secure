---
status: Accepted
date: 2026-12-11
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-124 - Go toolchain bumped to 1.26.12, golang.org/x/net to v0.64.0 (stdlib CVE sweep)
- Status: accepted 2026-12-11.

Security Scan (govulncheck) on `init` fails five stdlib vulnerabilities (GO-2026-7037, 7039, 7049, 7051, 7052) reachable from `internal/push/fcm.go`, `internal/export/export.go`, `internal/middleware/auth.go`, `internal/storage/minio.go`, `cmd/securepatrol/main.go` and `kcadmin/kcfake/fake.go`. All are fixed in Go 1.26.12 + `golang.org/x/net` v0.64.0.

- **Change.** `backend/go.mod` `toolchain go1.26.11 -> go1.26.12`; `golang.org/x/net v0.63.0 -> v0.64.0`; `go mod tidy`. `backend/Dockerfile` and `infra/backup-offsite/Dockerfile` pin `ENV GOTOOLCHAIN=go1.26.12` on the builder stage so the floating `golang:1.26-alpine` tag cannot resolve to an older patch. No source code change: new x/net is wire-compatible for the HTTP/2 and IDNA paths we call.
- **Policy fit.** Same shape as D-091 (Node 24 LTS) and the React 19 / Vite 8 bumps under TAQ-40: toolchain-only, isolated PR, no feature work. Supersedes the Go row in `docs/maintenance.md` (still "1.26") on the next sweep.
- **Verification.** `go build ./...` and `go vet ./...` green locally on Windows with Go 1.26.11 (`GOTOOLCHAIN=local`). CI Security Scan on the PR branch must flip green on the merge commit; that is the acceptance gate.
