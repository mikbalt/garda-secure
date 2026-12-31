# Mutation gate

A small audit of the tests a PR adds. The PR ships up to four one-hunk patches that each break the
invariant the ticket is about; CI applies each patch, runs the test command it names and requires
that command to fail. A patch the tests do not notice ("survived") means the new test does not
guard what the ticket says it guards. Decision: [D-176](decisions/D-176-mutation-gate-ci-runner.md).

The job `Mutation gate` in [ci-text.yml](../.github/workflows/ci-text.yml) runs on every PR (that
workflow is the one with no path filter); the script is
[.github/scripts/mutation-gate.sh](../.github/scripts/mutation-gate.sh).

## Patch format

- Path: `tests/mutations/<TAQ-n>/<slug>.patch`. `TAQ-n` is the first `TAQ-<n>` in the branch
  name, else in the PR body, matched in any case and written in upper case (branch
  `mikbalt/taq-140-sos-retry` reads `tests/mutations/TAQ-140/`). A PR with neither fails the job.
- Exempt by PR author login, before the TAQ check: `dependabot[bot]` and `renovate[bot]`. The
  allowlist is the `case` in mutation-gate.sh; add another dependency bot there, by login, in a
  reviewed PR that also updates this line.
- At most 4 patches per PR; more fails the job ("split to a follow-up ticket"). They run in
  lexical order of file name.
- A unified diff from the repo root (`git diff` output) with exactly one `@@` hunk.
- Footer lines after the hunk:
  - `# target: <command>` (required): run with `bash -c` from the repo root; it must exit non-zero
    with the patch applied.
  - `# expect: <text>` (optional): a fixed string the target's output must contain, usually the
    test name, so a kill by an unrelated panic or compile error in another package does not count.
- The job's Go is the version in `backend/go.mod`; it has no Node or Flutter, so targets are Go
  tests for now.

Per patch the script runs `git apply --check`, applies it, checks the tree is dirty, runs the
target, restores the tree with `git checkout -- .` and checks it is clean again. Any failure stops
the job. A patch that creates a file or a target that leaves untracked files behind fails the
restore check. On success it prints `killed by mutation: <slug>` per patch and
`mutation-gate: N/N killed`. A PR with no patch folder passes ("no mutations declared").

Run it locally from a clean tree: `GITHUB_HEAD_REF=<branch> bash .github/scripts/mutation-gate.sh`.

## Example

`tests/mutations/TAQ-140/day-range-one-day.patch` (invented):

```diff
diff --git a/backend/internal/service/timeutil.go b/backend/internal/service/timeutil.go
--- a/backend/internal/service/timeutil.go
+++ b/backend/internal/service/timeutil.go
@@ -30,3 +30,3 @@ func DayRange(date string, loc *time.Location) (time.Time, time.Time, error) {
 	}
-	return d.UTC(), d.AddDate(0, 0, 1).UTC(), nil
+	return d.UTC(), d.AddDate(0, 0, 2).UTC(), nil
 }
# target: cd backend && go test ./internal/service -run TestDayRangeUsesSiteZone
# expect: TestDayRangeUsesSiteZone
```

## Scope

The gate applies to PRs whose branch contains `tests/mutations/.enforce-from-sha`, the marker that
landed with D-176. A branch cut from `init` before that has no marker and is skipped silently
until it is rebased. The waves in flight when the gate landed are not retrofitted: TAQ-119,
TAQ-120, TAQ-123, TAQ-125, TAQ-131, TAQ-132 and TAQ-133.

## Advisory window

Through **2027-01-05** (the merge date, 2026-12-22, plus 14 days) the job runs with
`continue-on-error` and PRs get the label `mutation-gate-advisory`. From 2027-01-06 (UTC) the
failure fails the check and PRs get `mutation-gate-required`. The switch is the date in the
`Advisory window` step of ci-text.yml and in
[mutation-gate-label.yml](../.github/workflows/mutation-gate-label.yml); nobody has to flip it.
The labels are information only; the failing check is what blocks the merge.
