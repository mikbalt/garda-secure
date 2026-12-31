---------------------------- MODULE Installer ----------------------------
(* install.sh phases (D-197). Every install has a public DNS name and a
   Let's Encrypt certificate; there is no private-CA or self-signed path.
   The certificate is obtained before the stack starts (certbot standalone
   on port 80), so nginx only ever serves the Let's Encrypt certificate.
   Every step checks the real artifact first and acts only when it is
   missing, so a re-run after a crash, a failed order or a failed health
   check resumes instead of redoing work. *)
EXTENDS Naturals

Steps == <<"env", "acme", "up", "health", "owner", "end">>
MaxRuns == 3

VARIABLES
  pc,          \* index into Steps of the running step; 0 = not running
  env,         \* "absent" | "written"   (infra/.env with generated secrets)
  secretsMade, \* how many times secrets were generated
  cert,        \* "none" | "le"
  stack,       \* "down" | "up"
  healthy,     \* last health check passed
  owner,       \* "absent" | "seeded"  (the owner's realm admin account)
  ownerMade,   \* how many times the account was created
  ordersAfterLe, \* production ACME orders after a certificate is in place
  exit,        \* "none" | "ok" | "failed"
  runs

vars == <<pc, env, secretsMade, cert, stack, healthy, owner, ownerMade, ordersAfterLe, exit, runs>>

Init ==
  /\ pc = 1 /\ env = "absent" /\ secretsMade = 0 /\ cert = "none" /\ stack = "down"
  /\ healthy = FALSE /\ owner = "absent" /\ ownerMade = 0 /\ ordersAfterLe = 0
  /\ exit = "none" /\ runs = 1

At(s) == pc # 0 /\ Steps[pc] = s
Advance == pc' = pc + 1

StepEnv ==
  /\ At("env") /\ Advance
  /\ IF env = "absent" THEN env' = "written" /\ secretsMade' = secretsMade + 1
                       ELSE UNCHANGED <<env, secretsMade>>
  /\ UNCHANGED <<cert, stack, healthy, owner, ownerMade, ordersAfterLe, exit, runs>>

\* Staging dry run, then the production order. Skipped when a valid
\* Let's Encrypt certificate for the host is already on disk.
AcmeOk ==
  /\ At("acme") /\ cert = "none" /\ Advance /\ cert' = "le"
  /\ UNCHANGED <<env, secretsMade, stack, healthy, owner, ownerMade, ordersAfterLe, exit, runs>>

AcmeFails ==
  /\ At("acme") /\ cert = "none" /\ pc' = 0 /\ exit' = "failed"
  /\ UNCHANGED <<env, secretsMade, cert, stack, healthy, owner, ownerMade, ordersAfterLe, runs>>

AcmeSkip ==
  /\ At("acme") /\ cert = "le" /\ Advance
  /\ UNCHANGED <<env, secretsMade, cert, stack, healthy, owner, ownerMade, ordersAfterLe, exit, runs>>

StepUp ==
  /\ At("up") /\ Advance /\ stack' = "up"
  /\ UNCHANGED <<env, secretsMade, cert, healthy, owner, ownerMade, ordersAfterLe, exit, runs>>

HealthOk ==
  /\ At("health") /\ Advance /\ healthy' = TRUE
  /\ UNCHANGED <<env, secretsMade, cert, stack, owner, ownerMade, ordersAfterLe, exit, runs>>

\* Bounded wait ran out: stop with the failing URL; the re-run is the retry.
HealthFails ==
  /\ At("health") /\ pc' = 0 /\ healthy' = FALSE /\ exit' = "failed"
  /\ UNCHANGED <<env, secretsMade, cert, stack, owner, ownerMade, ordersAfterLe, runs>>

StepOwner ==
  /\ At("owner") /\ Advance
  /\ IF owner = "absent" THEN owner' = "seeded" /\ ownerMade' = ownerMade + 1
                         ELSE UNCHANGED <<owner, ownerMade>>
  /\ UNCHANGED <<env, secretsMade, cert, stack, healthy, ordersAfterLe, exit, runs>>

Finish ==
  /\ At("end") /\ pc' = 0 /\ exit' = "ok"
  /\ UNCHANGED <<env, secretsMade, cert, stack, healthy, owner, ownerMade, ordersAfterLe, runs>>

\* Power cut, Ctrl-C or a dropped SSH session at any step.
Crash ==
  /\ pc # 0 /\ pc' = 0 /\ exit' = "failed"
  /\ UNCHANGED <<env, secretsMade, cert, stack, healthy, owner, ownerMade, ordersAfterLe, runs>>

Rerun ==
  /\ pc = 0 /\ runs < MaxRuns /\ pc' = 1 /\ runs' = runs + 1 /\ exit' = "none"
  /\ UNCHANGED <<env, secretsMade, cert, stack, healthy, owner, ownerMade, ordersAfterLe>>

Idle == pc = 0 /\ runs = MaxRuns /\ UNCHANGED vars

Next ==
  \/ StepEnv \/ AcmeOk \/ AcmeFails \/ AcmeSkip \/ StepUp \/ HealthOk \/ HealthFails
  \/ StepOwner \/ Finish \/ Crash \/ Rerun \/ Idle

Spec == Init /\ [][Next]_vars

\* ---- Rules ----
SecretsGeneratedOnce == secretsMade <= 1
OwnerCreatedOnce == ownerMade <= 1
NginxOnlyServesLetsEncrypt == stack = "up" => cert = "le"
NoNewOrderOnceLe == ordersAfterLe = 0
OkMeansEverythingIsThere ==
  exit = "ok" => healthy /\ owner = "seeded" /\ env = "written" /\ cert = "le"
==========================================================================
