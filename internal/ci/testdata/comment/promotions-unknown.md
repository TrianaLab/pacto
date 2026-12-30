<!-- pacto-ci -->
## ✓ Safe to merge · `payments` 3.4.1 → 3.5.0

![impact](https://img.shields.io/badge/impact-safe-2e7d32) ![compliance](https://img.shields.io/badge/compliance-compliant-2e7d32) ![readiness](https://img.shields.io/badge/readiness-86-2e7d32) ![production](https://img.shields.io/badge/production-unknown-9e9e9e)

2 services checked. Every consumer Pacto found stays compatible.

### Who this affects

| Consumer | Verdict | Team | Environment | Confidence |
|---|---|---|---|---|
| `checkout` | `compatible` | `team-checkout` | `production` | contractual |

```mermaid
flowchart LR
  P["payments 3.5.0"]:::changed
  C0["checkout"]:::ok
  C0 -- "✓" --> P
  classDef changed fill:#f6e2d6,stroke:#9e4a24,color:#2b2722
  classDef broken fill:#fee2e2,stroke:#b91c1c,color:#450a0a
  classDef unknown fill:#fef9c3,stroke:#a16207,color:#422006
  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16
```

### What changed in the contract

- ✓ Compatible: `interfaces[api].operations[GET /v1/refunds/{id}]` added · `operation added`

### What merging triggers

? Pacto could not read the installation ladder: `no verified target snapshot or cluster to read the installation ladder from`: this comment cannot say which environments merging promotes into; confirm them with the platform team

**Readiness and compliance** · readiness 84 → 86 (minimum 70) · compliance compliant

<details>
<summary><b>Fix it with an agent</b></summary>

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service payments in services/payments:
1. Pacto could not read the installation ladder (no verified target snapshot or cluster to read the installation ladder from): confirm with the platform team which environments merging promotes into.
2. Run pacto_check until it passes, then push to this branch.
```

</details>

[Open in the dashboard](https://pacto.acme.io/#/services/payments/diff?from=3.4.1&to=3.5.0) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
