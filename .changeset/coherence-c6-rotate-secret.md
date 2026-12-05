---
"@pacto/core": patch
---

A rotate-secret reads the revision the Stage runs and is refused `ParameterOutOfRange` when the claim's producers give the workload a cloud identity and no keys (there is no secret to rotate) or when the key is not one the producers output. A running revision Pacto cannot read, a claim that names no offering and an offering with no producers file refuse nothing, as before.
