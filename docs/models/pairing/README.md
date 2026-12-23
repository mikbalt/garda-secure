# Pairing and installer models (D-194 to D-197)

TLA+ state machines behind the week 2 design. Each `.tla` has a `.cfg` (the rules TLC checks) and a
`*.view.mjs` (the words on the chart).

| Spec | Decision | What it checks |
|---|---|---|
| [PairToken.tla](PairToken.tla) | D-194, D-195, D-196 | one QR, the right device and a WhatsApp copy, the issuer's Setujui / Tolak / approval timeout, lost answers collected again, revoke, one active phone per guard |
| [Installer.tla](Installer.tla) | D-197 | install.sh steps (Let's Encrypt only, no private CA), crash at any step, Let's Encrypt failure, health time-out, re-runs |

Check and render a chart with pstack's statechart skill (TLC 1.7.4, Java 11 or later), into a folder outside the repo:

```sh
statechart PairToken.tla --config PairToken.cfg --view pairtoken.view.mjs --out /tmp/pair
statechart Installer.tla --config Installer.cfg --view installer.view.mjs --out /tmp/installer
```

Plain TLC works too: `java -cp tla2tools.jar tlc2.TLC -config PairToken.cfg PairToken.tla`.
