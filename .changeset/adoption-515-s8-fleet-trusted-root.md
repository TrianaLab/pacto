---
"@pacto/core": minor
---

The fleet commands (`pacto fleet`, `pacto impact`, `pacto ci`, `pacto mcp`, `pacto tui` and `pacto export`) take `--trusted-root`, the Sigstore trusted root JSON registry signatures are verified with, as an installation with a private Sigstore sets `delivery.publishers.trustedRoot`. A root that names no transparency log verifies signatures without one, as the promoter does.

An offering signed only with a public key, such as a starter catalog copied into your registry before your organization signs it, now reads not accepted in `pacto fleet offerings --consumable` instead of acceptance unknown: publisher rules, pins, policies and the release signer only name keyless identities, so no rule can accept a key.
