---
"@pacto/core": minor
---

The live demo follows one agent change in three acts. An agent working for alice@acme.io proposes a payments-api release that removes an operation two production services call; Pacto refuses it with `DependencyRangeBroken`, the agent publishes a deprecation that breaks nobody, then asks for a database through the postgresql offering, which dev and staging apply on their own while production waits for a person. The docs landing button opens the story, every screen can be skipped or opened directly with `?frame=`, and the full dashboard opens at the end with the same data. The old guided tours are gone.

The dashboard gains what the story reads, for every deployment: a service's Changes compares a proposed contract no fleet source names yet with the version that runs (`?proposal=<oci ref>`), a blocked change lists the catalog refusals with their next command, and an Audit log row opens a proposal on that compare and names the code a refused event cites. Audit log events carry that refusal `code` (`io.pacto.code`), and the impact answer carries the catalog `refusals` of a blocked change from the same emitter `pacto ci` uses (POST `/api/fleet/impact` also takes `toRef`, a proposal's digest-pinned reference).
