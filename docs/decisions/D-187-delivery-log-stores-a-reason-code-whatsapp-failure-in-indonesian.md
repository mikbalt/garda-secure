---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-187 - The delivery log stores a reason code; a WhatsApp failure reads in Indonesian
- **Status.** accepted (2026-12-22, TAQ-146). API change: `last_error` of an e-mail/WhatsApp row in
  `/notifications/log` is a reason code, not free text.
- **Context.** With WhatsApp not configured, an SOS delivery sat in *Riwayat notifikasi* as *Antre* with the raw
  Go error `channel is not configured: WhatsApp token and phone number ID are required`. The owner, who reads
  Indonesian and cannot configure channels, did not learn that nobody was told or what to do.
- **Decision.** The worker stores `notification.FailureReason(err)` for rule channels (e-mail, WhatsApp), the
  same code set the channel test already returns (moved from the handler into `notification`). It logs the raw
  error with `reason`, `provider_status` and `provider_code` (WhatsApp Cloud `error.code`), never the token or
  the message body. Push rows keep free text (best effort, not shown as rule failures). The web log shows a
  WhatsApp failure as "Pengiriman WhatsApp gagal. Coba lagi atau hubungi vendor." plus the translated reason,
  and never shows raw text for a WhatsApp row (old rows show the headline only). The SOS ops alert body keeps
  the raw error for the operator. `docs/ops/install.md` gains the vendor's WhatsApp token setup.
- **Not done.** Warning or blocking in the add form when a recipient is added on an unconfigured channel; the tablet
  does not show the provider delivery state to the guard.
- **Test.** `TestWorkerRecordsWhatsAppFailureReason` (stored code + log fields, no token/body in the log);
  `web/src/pages/settings/LogTab.test.tsx` (Indonesian message, no raw English).
