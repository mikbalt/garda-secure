---------------------------- MODULE PairToken ----------------------------
(* One pair token (D-194), two devices that hold the QR: the device the
   issuer hands it to ("legit") and someone who got a WhatsApp screenshot
   ("copy"). The first scan binds the token to that device's install_id
   (one conditional UPDATE, the serialization point). The issuer then taps
   Setujui or Tolak within the approval window. Only after Setujui can the
   bound device collect its credential; a lost answer is collected again with
   the same install_id, which rotates the credential. For a guard-scoped
   token the guard's previous phone is revoked when the credential is issued
   (one active phone per guard). *)
EXTENDS Naturals

Installs == {"legit", "copy"}
None == "none"
NoTime == 99      \* scannedAt / approvedAt not set yet
TTL == 2          \* ticks a QR can be scanned; stands for 10 minutes
ApprovalWindow == 1 \* ticks for Setujui after the scan; stands for 5 minutes
CollectWindow == 1  \* ticks to collect the credential after Setujui
MaxClock == TTL + ApprovalWindow + CollectWindow
MaxGen == 2       \* credential generations (1 = first collect, 2 = one retry)

VARIABLES
  clock,       \* ticks since the QR was shown
  tok,         \* "open" | "scanned" | "approved" | "denied" | "cancelled"
               \* | "expired" | "approvalExpired"
  winner,      \* install bound by the first scan, or None
  scannedAt,   \* clock at the scan, or NoTime
  approvedAt,  \* clock at Setujui, or NoTime
  gen,         \* current credential generation, 0 = none issued
  cred,        \* "none" | "active" | "revoked"
  inflight,    \* [Installs -> 0..MaxGen] credential on the wire to that install
  held,        \* [Installs -> SUBSET 1..MaxGen] generations each device stores
  oldPhone     \* the guard's previous phone: "active" | "revoked"

vars == <<clock, tok, winner, scannedAt, approvedAt, gen, cred, inflight, held, oldPhone>>

Init ==
  /\ clock = 0 /\ tok = "open" /\ winner = None /\ scannedAt = NoTime /\ approvedAt = NoTime
  /\ gen = 0 /\ cred = "none"
  /\ inflight = [i \in Installs |-> 0] /\ held = [i \in Installs |-> {}]
  /\ oldPhone = "active"

\* UPDATE ... SET scanned_at = now(), install_id_hash = $2 WHERE scanned_at IS NULL
\* AND cancelled_at IS NULL AND expires_at > now(): exactly one caller gets the row.
Scan(i) ==
  /\ tok = "open" /\ clock < TTL
  /\ tok' = "scanned" /\ winner' = i /\ scannedAt' = clock
  /\ UNCHANGED <<clock, approvedAt, gen, cred, inflight, held, oldPhone>>

IssuerApproves ==
  /\ tok = "scanned" /\ clock < scannedAt + ApprovalWindow
  /\ tok' = "approved" /\ approvedAt' = clock
  /\ UNCHANGED <<clock, winner, scannedAt, gen, cred, inflight, held, oldPhone>>

IssuerDenies ==
  /\ tok = "scanned" /\ tok' = "denied"
  /\ UNCHANGED <<clock, winner, scannedAt, approvedAt, gen, cred, inflight, held, oldPhone>>

\* The bound device polls redeem with its install_id; after Setujui the poll
\* issues the credential (first time) or re-issues it (lost answer).
Collect(i) ==
  /\ tok = "approved" /\ winner = i /\ clock < approvedAt + CollectWindow
  /\ cred # "revoked" /\ gen < MaxGen /\ inflight[i] = 0
  /\ (gen = 0 \/ gen \notin held[i])
  /\ gen' = gen + 1 /\ cred' = "active"
  /\ inflight' = [inflight EXCEPT ![i] = gen + 1]
  /\ oldPhone' = "revoked"
  /\ UNCHANGED <<clock, tok, winner, scannedAt, approvedAt, held>>

Deliver(i) ==
  /\ inflight[i] # 0
  /\ held' = [held EXCEPT ![i] = @ \cup {inflight[i]}]
  /\ inflight' = [inflight EXCEPT ![i] = 0]
  /\ UNCHANGED <<clock, tok, winner, scannedAt, approvedAt, gen, cred, oldPhone>>

LoseResponse(i) ==
  /\ inflight[i] # 0
  /\ inflight' = [inflight EXCEPT ![i] = 0]
  /\ UNCHANGED <<clock, tok, winner, scannedAt, approvedAt, gen, cred, held, oldPhone>>

Tick ==
  /\ clock < MaxClock
  /\ clock' = clock + 1
  /\ tok' = CASE tok = "open" /\ clock + 1 >= TTL -> "expired"
              [] tok = "scanned" /\ clock + 1 >= scannedAt + ApprovalWindow -> "approvalExpired"
              [] OTHER -> tok
  /\ UNCHANGED <<winner, scannedAt, approvedAt, gen, cred, inflight, held, oldPhone>>

IssuerClosesModal ==
  /\ tok = "open" /\ tok' = "cancelled"
  /\ UNCHANGED <<clock, winner, scannedAt, approvedAt, gen, cred, inflight, held, oldPhone>>

IssuerRevokesDevice ==
  /\ cred = "active" /\ cred' = "revoked"
  /\ UNCHANGED <<clock, tok, winner, scannedAt, approvedAt, gen, inflight, held, oldPhone>>

\* A request is accepted only for the current generation of an active credential.
Accepted(i) == cred = "active" /\ gen \in held[i]

Done == clock = MaxClock /\ \A i \in Installs : inflight[i] = 0 /\ UNCHANGED vars

Next ==
  \/ \E i \in Installs : Scan(i) \/ Collect(i) \/ Deliver(i) \/ LoseResponse(i)
  \/ IssuerApproves \/ IssuerDenies \/ Tick \/ IssuerClosesModal \/ IssuerRevokesDevice
  \/ Done

Spec == Init /\ [][Next]_vars

\* ---- Rules ----
\* Only one device ever receives a credential for a QR: the one that scanned first.
OneDeviceGetsTheCredential ==
  \A i \in Installs : (held[i] # {} \/ inflight[i] # 0) => i = winner
\* No credential is ever issued without Setujui.
NoCredentialWithoutApproval == cred # "none" => tok = "approved" /\ approvedAt # NoTime
\* A QR is never scanned at or after its expiry.
NeverScannedLate == scannedAt # NoTime => scannedAt < TTL
\* Setujui counts only inside the approval window.
NeverApprovedLate == approvedAt # NoTime => approvedAt < scannedAt + ApprovalWindow
\* At most one active phone for the guard.
OneActivePhonePerGuard == ~(cred = "active" /\ oldPhone = "active")
\* A revoked credential never comes back.
RevokedStaysRevoked == [][cred = "revoked" => cred' = "revoked"]_vars
\* A scanned QR never reopens; denied, cancelled and expired QRs stay dead.
TokenNeverReopens == [][(tok # "open") => (tok' # "open")]_vars
DeadStaysDead ==
  [][(tok \in {"denied", "cancelled", "expired", "approvalExpired"}) => (tok' = tok)]_vars
==========================================================================
