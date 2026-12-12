---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/starter-catalog": patch
---

No building block can carry a secret. The block kernel scans every file and value a block carries, with archives opened and SBOMs skipped, before a plan is accepted and again at publish: private keys, AWS, Google Cloud and Azure keys, GitHub, GitLab and Slack tokens, signed JWTs, bearer tokens, kubeconfig credentials, passwords in connection strings, `.env` lines with a secret-named key and high-entropy values on secret-named fields. A hit is refused with the new code `SecretInBlock`, which names the file, line, detector and a fingerprint of the value, never the value. `pacto block plan` and `publish`, `pacto push`, `pacto publish` and `pacto ci`, the `pacto_block_*` tools and the dashboard all go through it, and the same scan runs as suite check 15, so an import, a catalog copy and the starter catalog refuse such a block too (a kind's own check moves from 15 to 16). The operator refuses to apply a signed declaration, a contract bundle, an offering or an adapter that fails the scan. A false positive takes a person's exception in the block's `secret-exceptions.yaml` (file, fingerprint, a last day at most 30 days ahead and a reason): the plan lists `SecretInBlock` among the codes that need a person and an agent's publish is refused. The bundle file check that refused a URL carrying a credential with `ParameterSensitive` is now part of this scan.

The OIDC adapter's conformance fixture sets its client Secret with `stringData`, so the starter catalog passes the scan as published.
