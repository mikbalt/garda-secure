---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: [D-021]
amended_by: []
---
# D-031 — Toolchain policy (supersedes the gosec pin in D-021)
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-S7)
- Backend targets the oldest *supported* Go release (now 1.26); CI reads it
  from `go.mod`. golangci-lint v2, gosec 2.29, govulncheck (fails on reachable
  vulns), Trivy image scans, `npm audit --audit-level=high`, Dependabot. All
  GitHub Actions pinned by commit SHA.
