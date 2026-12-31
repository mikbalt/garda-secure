---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-184 - The debug APK job caches Gradle dependencies
- **Status.** accepted (2026-12-22).
- **Context.** `Build APK (debug smoke)` in `ci-mobile.yml` failed on and off with `Received status code 429` from
  `repo.maven.apache.org` (runs on 2026-12-19 and on #276). The job had no Gradle cache, so each run downloaded the
  whole Android and Kotlin dependency tree anonymously from Maven Central, which rate-limits shared GitHub runner IPs
  (TAQ-155).
- **Decision.** The `build-apk` job sets `cache: gradle` on `actions/setup-java`, so it restores `~/.gradle/caches`
  and the wrapper, keyed on the Gradle files and the wrapper version. The signed `release-apk` job stays without a cache, so a
  release never builds from a restored cache.
- **Consequences.** Runs that hit the cache do not contact Maven Central for known artifacts. A change to a Gradle file
  or the wrapper version misses the cache once and downloads again, so a 429 is still possible on that run.
