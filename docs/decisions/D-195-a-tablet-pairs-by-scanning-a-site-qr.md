---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: [D-001, D-039, D-041]
amended_by: []
---
# D-195 - A tablet pairs by scanning a site QR and the issuer's Setujui; tablet accounts with passwords go
- **Status.** Accepted (2026-12-23, TAQ-157; owner answers relayed by the CEO the same day). Uses the pair token
  of D-194 with scope `site`. Amends the enrollment part of D-001 (tablet account, password login, pending
  approval), the bundled private CA of D-039 and the device-account part of D-041. The PIN lock, `X-Guard-ID` and
  guard tokens (D-001, D-036) stay as they are.
- **Context.** Today the owner creates a tablet account on the web. Then, on the tablet, someone types a server
  address, a realm name ("Kode organisasi"), a Keycloak URL, a username and a password, waits, and the owner
  approves the tablet on the web. Pak Agus gives up at this step (audit 2026-12-22).

## Decision

- **Web.** One button, "Pasangkan tablet baru", in two places: on the tablet list in Pengaturan > Lokasi &
  Perangkat > Tablet (`/settings/locations/devices`, D-192), and in the setup wizard's tablet step (D-188).
  - It opens a modal with the QR, the typed code and a 10-minute countdown.
  - Once a tablet scans, the modal shows "Samsung SM-T220 baru saja memindai" with **Setujui** and **Tolak**, and a
    5-minute countdown for the decision.
  - After Setujui, it shows "Terpasang" and "Selesai".
  - The tablet list shows each tablet's label, when it was last seen, and "Cabut".
- **Tablet, first launch.** One screen, "Pindai QR pemasangan", with "Ketik kode" below it.
  - After the scan it shows "Menunggu persetujuan di layar pemilik" and polls redeem (D-194).
  - The server is the origin of the scanned URL; the realm, the Keycloak token endpoint and the client id come back
    with the credential.
  - The server address, "Kode organisasi", Keycloak URL, username and password fields all go.
  - The old pending screen goes; "Menunggu persetujuan" replaces it, and it waits for one tap from the person
    standing next to the tablet rather than for an admin somewhere else.
- **Collection, scope `site`.** On the first poll after Setujui (D-194), the API:
  1. creates a Keycloak user in the site's realm through the admin client (D-041): username
     `device-<site-slug>-<4 random chars>`, e-mail `@device.invalid`, realm role `device` only, and the user
     attribute `pair_token_id`;
  2. sets a random 32-byte password, runs the password grant on `securepatrol-tablet` with `scope=offline_access`
     from inside the API, and forgets the password (it is never stored, sent or logged);
  3. inserts a `devices` row with `status = 'active'` and the token's `site_id`, and sets `pair_tokens.device_id`;
  4. answers `{kind:"tablet", device_id, realm, client_id, token_endpoint, refresh_token, site:{id, name}}`.

  When the same `install_id` collects again (a lost answer, D-194), the API repeats steps 2 and 4 for the same user.
  It first logs out the user's previous Keycloak sessions, so the old offline token stops working, then sets a new
  password and runs a new grant.
- **Credential on the tablet.** The offline refresh token goes into the existing secure storage key
  (`SecureKeys.refreshToken`, Android Keystore through `flutter_secure_storage`); `KeycloakService.refresh` is
  unchanged. Its lifetime is the realm's offline session idle timeout, 30 days: a tablet switched off for more than
  30 days must pair again.
- **Reinstall always pairs again.** Android deletes Keystore keys on uninstall and the app has `allowBackup=false`
  (D-039), so nothing can survive a reinstall, and nothing should: pairing again takes about 30 seconds. The old
  device row stays in the list ("terakhir terlihat 3 hari lalu") until someone revokes it. A site can have several
  tablets, so pairing a new tablet does not revoke the others.
- **Revoke.** "Cabut" calls the existing `PUT /devices/:id {status:"revoked"}`, which now also disables the
  Keycloak user and logs out its sessions. The API checks `devices.status` on every request, so the very next
  request gets 403. The refresh fails too, and the tablet shows its existing "revoked" screen.
- **Removed.**
  - `POST /device/register`, the `pending` status and its approve path;
  - the four `/device-accounts` routes and their web screens;
  - the tablet's password login;
  - the device account password as an alternative to the supervisor PIN for protected actions (D-039): the
    supervisor PIN is now the only way.
- **One APK for every customer.** Every install has a Let's Encrypt certificate (D-197), so the tablet trusts the
  system CAs only. Release builds no longer bundle a private CA (the `SECUREPATROL_CA_PEM` asset of D-039 goes).

## Sequence

```mermaid
sequenceDiagram
  actor Owner
  participant Web
  participant API
  participant KC as Keycloak
  participant Tab as Tablet app
  Owner->>Web: Pasangkan tablet baru (site)
  Web->>API: POST /pair-tokens {scope: site}
  API-->>Web: code, url, expires_at
  Web-->>Owner: QR + code, 10:00 countdown
  Tab->>Tab: scan https://host/pair/CODE
  Tab->>API: POST /pair/redeem {code, install_id, client: tablet}
  API->>API: UPDATE pair_tokens SET scanned_at ... (one winner)
  API-->>Tab: 202 awaiting_approval
  Web->>API: GET /pair-tokens/:id (poll)
  API-->>Web: scanned, "Samsung SM-T220"
  Owner->>Web: Setujui
  Web->>API: POST /pair-tokens/:id/approve
  Tab->>API: POST /pair/redeem (poll, same install_id)
  API->>KC: create user device-..., role device, random password
  API->>KC: password grant, scope offline_access
  KC-->>API: offline refresh token
  API->>API: INSERT devices (active, site)
  API-->>Tab: 200 realm, token endpoint, refresh token, site
  Tab->>Tab: store refresh token in Keystore
  Tab->>API: GET /device/roster (as today)
```

## State machine

The token, including the scanned / awaiting-approval state, Setujui, Tolak and the approval timeout, follows D-194's
chart. The tablet credential goes from active (paired) to revoked (by the owner, or after 30 days unused); collecting
a lost answer again replaces it with a new generation. Both are covered by the `Collect` and `IssuerRevokesDevice`
steps of [PairToken.tla](../models/pairing/PairToken.tla).

## Trust boundary

A paired tablet holds a Keycloak offline token for a user with only the `device` role, bound to one site through
`devices.site_id`. It still needs a guard (`X-Guard-ID`, PIN) for every field action, as today. The owner approved
it in person by name. The API's Keycloak admin client already has `manage-users` (D-041), so pairing adds no new
privilege. The random password exists only in API memory, for one request.

## Risks

- **Password grant stays enabled** on `securepatrol-tablet`, because the API uses it. Nobody knows a tablet
  account's password, so it cannot be used from outside, and nginx's token rate limit still applies.
- **Keycloak down during collection:** Setujui has been recorded, but the user creation fails; the tablet gets 503
  and keeps polling with the same `install_id` until it works, within 10 minutes of Setujui. After that the owner
  shows a new QR.
- **Orphan Keycloak users** appear when the API dies between creating the user and inserting the `devices` row.
  The next collection reuses the user it finds by `pair_token_id`, and a weekly job deletes `device-*` users that
  have no `devices` row.
