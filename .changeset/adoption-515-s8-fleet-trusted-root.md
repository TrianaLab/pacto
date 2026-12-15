---
"@pacto/core": minor
"@pacto/operator-chart": minor
---

The fleet commands (`pacto fleet`, `pacto impact`, `pacto ci`, `pacto mcp` and `pacto export`) take `--trusted-root`, the Sigstore trusted root JSON registry signatures are verified with, as an installation with a private Sigstore sets `delivery.publishers.trustedRoot`. The dashboard verifies the signatures it shows with its own `--trusted-root` (`PACTO_DASHBOARD_TRUSTED_ROOT`, the root the operator mounts from `delivery.publishers.trustedRoot`), so the CLI and the UI read the same signature; the chart passes that root whenever `delivery.publishers.trustedRoot` is set, with or without `registry`. Delivery plans check offering signatures with the same root, from `pacto delivery --trusted-root`, a remote `pacto mcp --trusted-root` and the dashboard's root, so they agree with the promoter. A root that names no transparency log verifies signatures without one, as the promoter does.

An offering signed only with a public key, such as a starter catalog copied into your registry before your organization signs it, now reads not accepted in `pacto fleet offerings --consumable` instead of acceptance unknown: publisher rules, pins, policies and the release signer only name keyless identities, so no rule can accept a key.
