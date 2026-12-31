#!/usr/bin/env bash
# Mutation gate (D-176, docs/mutation-gate.md): every patch in tests/mutations/<TAQ-n>/
# must make its "# target:" command fail. Env: GITHUB_HEAD_REF or GITHUB_REF_NAME,
# PR_BODY (else gh pr view), PR_HEAD_SHA (default HEAD), PR_AUTHOR (default GITHUB_ACTOR).
set -euo pipefail
export LC_ALL=C
cd "$(git rev-parse --show-toplevel)"

# A PR whose head never saw the marker branched before the gate landed: grandfathered.
if ! git cat-file -e "${PR_HEAD_SHA:-HEAD}:tests/mutations/.enforce-from-sha" 2>/dev/null; then
  exit 0
fi

# Dependency bots open PRs with no ticket. Add further dep bots here by login (docs/mutation-gate.md).
case "${PR_AUTHOR:-${GITHUB_ACTOR:-}}" in
  'dependabot[bot]' | 'renovate[bot]')
    echo "mutation-gate: exempt dependency bot ${PR_AUTHOR:-$GITHUB_ACTOR}"
    exit 0 ;;
esac

body="${PR_BODY-$(gh pr view --json body -q .body 2>/dev/null || true)}"
# The branch name wins over the body; branches are usually lower case (taq-94-...).
taq=$(printf '%s\n%s\n' "${GITHUB_HEAD_REF:-${GITHUB_REF_NAME:-}}" "$body" |
  grep -oiE 'TAQ-[0-9]+' | head -1 | tr '[:lower:]' '[:upper:]' || true)
if [[ -z $taq ]]; then
  echo "mutation-gate: no TAQ-<n> in the branch name or the PR body" >&2
  exit 1
fi

shopt -s nullglob
patches=(tests/mutations/"$taq"/*.patch)
if (( ${#patches[@]} == 0 )); then
  echo "mutation-gate: no mutations declared for $taq"
  exit 0
fi
if (( ${#patches[@]} > 4 )); then
  echo "mutation-gate: max 4 patches per PR; split to a follow-up ticket" >&2
  exit 1
fi
# The restore below is git checkout -- . ; never run it over someone's uncommitted work.
if [[ -n $(git status --porcelain) ]]; then
  echo "mutation-gate: the working tree is dirty; commit or stash first" >&2
  exit 1
fi

restore() {
  if ! git checkout -- . || [[ -n $(git status --porcelain) ]]; then
    echo "mutation-gate: could not restore a clean tree after $1; halting" >&2
    git status --porcelain >&2
    exit 1
  fi
}

for p in "${patches[@]}"; do
  slug=$(basename "$p" .patch)
  if ! git apply --check "$p"; then
    echo "mutation-gate: $p does not apply" >&2
    exit 1
  fi
  if [[ $(grep -c '^@@' "$p") != 1 ]]; then
    echo "mutation-gate: $p must have exactly one hunk" >&2
    exit 1
  fi
  target=$(sed -n 's/^# target: \(.*\)$/\1/p' "$p" | head -1)
  expect=$(sed -n 's/^# expect: \(.*\)$/\1/p' "$p" | head -1)
  if [[ -z $target ]]; then
    echo "mutation-gate: $p has no '# target: <command>' footer" >&2
    exit 1
  fi
  git apply "$p"
  if [[ -z $(git status --porcelain) ]]; then
    echo "mutation-gate: $p left the tree unchanged" >&2
    exit 1
  fi
  if out=$(bash -c "$target" 2>&1); then
    restore "$p"
    echo "mutation-gate: $slug survived: '$target' still passes with the mutation applied" >&2
    exit 1
  fi
  restore "$p"
  if [[ -n $expect ]] && ! grep -qF -- "$expect" <<<"$out"; then
    printf '%s\n' "$out" >&2
    echo "mutation-gate: patch killed tests but not the expected one - looks like a false kill from an unrelated panic ($slug, expected: $expect)" >&2
    exit 1
  fi
  echo "  killed by mutation: $slug (target: $target)"
done
[[ -z $(git status --porcelain) ]] || { echo "mutation-gate: tree dirty after run" >&2; exit 1; }
echo "mutation-gate: ${#patches[@]}/${#patches[@]} killed"
