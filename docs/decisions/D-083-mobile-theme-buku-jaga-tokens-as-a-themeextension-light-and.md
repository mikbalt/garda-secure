---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-083 - Mobile theme: Buku Jaga tokens as a ThemeExtension, light and dark (TAQ-51)
- **Tokens.** `mobile/lib/theme/app_theme.dart` holds the TAQ-42 palette (same values as the web tokens) as `BukuColors`, a `ThemeExtension` registered on both `AppTheme.light()` and `AppTheme.dark()`; widgets read it with `context.buku`. No `ColorScheme.fromSeed`. `MaterialApp` gets `darkTheme` and `themeMode: system`; there is no in-app toggle.
- **Type and shape.** IBM Plex Sans (UI) and IBM Plex Mono (`BukuText.mono`: hash, time, GPS, counts, tabular figures) replace Inter (OFL text in `assets/fonts/OFL-IBMPlex.txt`). Body 16, captions 14; radius 6 (inputs, buttons, chips) and 10 (cards, dialogs); flat cards, 1 px border, no shadow; ink filled buttons (paper in dark); buttons and icon buttons at least 56 dp high.
- **Legacy `AppColors`.** Kept as light-only constants with the new values so screens not yet migrated compile and look right in the light theme. They do not follow dark mode: until a screen moves to `context.buku` (TAQ-52 shared widgets, TAQ-53 home/patrol/scan/PIN, the rest in a follow-up), it can show light-on-dark mismatches when the tablet is in dark mode.
- **Tested.** `mobile/test/theme_test.dart`: palette values, wiring, fonts, sizes, radii, 4.5:1 for text, status and SOS pairs in both themes.
