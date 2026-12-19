---
status: Accepted
date: 2026-12-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-090 - Mobile dark mode: setup and report screens (TAQ-63)
- Status: accepted 2026-12-07. Closes the follow-up of D-085 for `mobile/lib/features/setup/` and `features/incident/`. Display only.
- Those screens read `context.buku`. The onboarding brand panel is ink in both themes, so what sits on it uses `BukuColors.dark`.
- Severity: low = muted, medium = warn, high = overdue, critical = danger. High and critical show the escalation note in that status pair.
- The dialogs the setup screens open (supervisor approval, sign-out confirm, blocked by queued data) follow too. The last two moved from
  `device_info_screen.dart` to `features/device/sign_out.dart`; the supervisor picker is a `ChoiceRow` (a bare `ChoiceChip` was unreadable when selected).
- `test/screen_colors_test.dart` fails on `AppColors`, `BukuColors.light`, a colour literal or a Material `Colors.*` (except transparent) in
  `features/setup`, `features/incident`, `features/auth`, `shared/widgets` and `sign_out.dart`; deliberate lines are listed in the test. It also
  renders the screens and dialogs in light and dark: text at least 4.5:1, icons 3:1, disabled buttons exempt.
- Not done (follow-up): clock-in, outbox, SOS alerts and tablet info still use `AppColors`.
