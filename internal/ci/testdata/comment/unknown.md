<!-- pacto-ci -->
## ? Pacto cannot verify 1 service · `payments` 3.4.1 → 3.5.0

![impact](https://img.shields.io/badge/impact-unknown-9e9e9e) ![compliance](https://img.shields.io/badge/compliance-unknown-9e9e9e)

Pacto cannot verify every consumer of this change, so it does not mark it safe. Each service below says what is missing.

? `unverified: impact answer partial: target-state source stale`

### Who this affects

| Consumer | Verdict | Team | Environment | Confidence |
|---|---|---|---|---|
| `checkout` | `unknown` | `team-checkout` | `production` | ? unknown |
| `reports` | `unknown` | `team-data` | — | ? inferred |

```mermaid
flowchart LR
  P["payments 3.5.0"]:::changed
  C0["checkout"]:::unknown
  C0 -- "?" --> P
  C1["reports"]:::unknown
  C1 -- "?" --> P
  classDef changed fill:#f6e2d6,stroke:#9e4a24,color:#2b2722
  classDef broken fill:#fee2e2,stroke:#b91c1c,color:#450a0a
  classDef unknown fill:#fef9c3,stroke:#a16207,color:#422006
  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16
```

### What changed in the contract

- ✓ Compatible: `interfaces[api].operations[GET /v1/refunds/{id}]` added · `operation added`

**Readiness and compliance** · compliance unknown

**Vulnerabilities** · ? unknown in `1.4.0`: `noSbom`

<details>
<summary><b>Fix it with an agent</b></summary>

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service payments in services/payments:
1. Call pacto_impact from 3.4.1 to 3.5.0 and list the consumers it breaks or cannot verify; change pacto.yaml so every consumer (checkout, reports) keeps working, or name what to coordinate with their owners.
2. Compliance reads unknown: call pacto_check and fix what it reports, or say why the running service cannot be checked.
3. Run pacto_check until it passes, then push to this branch.
```

</details>

[Open in the dashboard](https://pacto.acme.io/#/services/payments/diff?from=3.4.1&to=3.5.0) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
