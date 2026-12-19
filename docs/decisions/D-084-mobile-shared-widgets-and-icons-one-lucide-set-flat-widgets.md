---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-084 - Mobile shared widgets and icons: one Lucide set, flat widgets, text sync row (TAQ-52)
- **Icons.** One set: Lucide outline, weight 300 (about 1.5 stroke), package `lucide_icons_flutter` (pinned in `pubspec.yaml`), used only through `AppIcons` (`mobile/lib/theme/app_icons.dart`). Material `Icons.*` (filled and rounded) are gone from `lib/`; a test fails on any new one.
- **Flat widgets.** `SectionCard` is radius 10 with a 1 px token border and no shadow; `Pill` is radius 6 with the muted status pair of the active theme and always a word plus a dot or icon; `IconTile` is a plain icon without a tinted square; `ChoiceRow` chips are radius 6, ink when selected. `statusTone()` maps the old light-only `AppColors` status constants to the active theme's tokens, so screens that still pass them follow dark mode until they move to `context.buku`.
- **Brand.** `BrandMark` is drawn in code (single-colour seal, mono G), no image, no gradient, no shadow; `assets/brand/icon.png` is removed. `BrandBackdrop` is a flat ink panel (dark in both themes).
- **Sync.** `SyncIndicator` is a text row (icon, a word, mono `HH:mm` of the last successful send), at least 56 dp tall; colour only tints the icon. Outbox behaviour is unchanged.
- **SOS.** `SosButton` is a flat `sos` circle, at least 64 dp (`kSosMinSize`), white on `sos` at 4.5:1 in both themes, still press and hold for 2 s. `SosDeliveryBanner` stays one compact line (two lines at most) on any width; delivered state uses the ok pair, not white on green.
