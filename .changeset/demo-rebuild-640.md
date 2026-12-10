---
"@pacto/core": minor
---

The live demo follows one agent change in three acts. An agent working for alice@acme.io proposes a payments-api release that removes an operation two production services call; Pacto refuses it with `DependencyRangeBroken`, the agent publishes a deprecation that breaks nobody, then asks for a database through the postgresql offering, which dev and staging apply on their own while production waits for a person. The docs landing button opens the story, every screen can be skipped or opened directly with `?frame=`, and the full dashboard opens at the end with the same data. The old guided tours are gone.

The dashboard gains what the story reads, for every deployment: an actor line that names who made a change (an agent is shown as "an agent on behalf of" its person), an Audit log card on entity pages, a proposal line on the service page, a removed-operation marker on the contract's interfaces and a refusal header on Change analysis. Audit log events carry the refusal `code` they cite (`io.pacto.code`), and the impact answer carries the catalog `refusals` of a blocked change from the same emitter `pacto ci` uses.
