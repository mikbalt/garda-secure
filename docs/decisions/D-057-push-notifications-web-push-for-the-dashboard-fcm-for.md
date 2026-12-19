---
status: Accepted
date: 2026-10-14
supersedes: []
superseded_by: []
amends: []
amended_by: [D-058]
---
# D-057 - Push notifications: Web Push for the dashboard, FCM for tablets (backfilled)
- **Status.** accepted 2026-10-14; entry backfilled 2026-12-19 (TAQ-114) from the code, PROGRESS.md and the entries
  that cite it (D-058, `mobile/lib/core/services/push_service.dart`). The original rationale was not recorded; nothing
  below is new.
- **What shipped.** Web Push (VAPID) to the dashboard, with subscriptions, per-user preferences, the Notifications page
  and a service worker; an FCM sender for tablets; `sos_unacknowledged` reminders and the `attendance_review`,
  `device_pending` and `device_unhealthy` events; on the tablet an FCM client with local notifications and push-aware
  polling. Migration 008 holds subscriptions, preferences, device push tokens and SOS escalations. Code:
  `backend/internal/push/` (`webpush.go`, `fcm.go`), `mobile/lib/core/services/push_service.dart`.
- **FCM contract.** The backend sends through the FCM HTTP v1 API addressed by registration tokens; the tablet keeps
  `getToken()` until the backend contract moves to Firebase Installation IDs (D-058, docs/maintenance.md).
- **Toolchain.** The tablet app was pinned to Flutter 3.24 together with D-039; D-058 replaced those pins with
  Flutter 3.47.
