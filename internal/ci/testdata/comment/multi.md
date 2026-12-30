<!-- pacto-ci -->
## ✕ Breaks 2 consumers

![impact](https://img.shields.io/badge/impact-breaking-c0392b) ![compliance](https://img.shields.io/badge/compliance-noncompliant-c0392b)

This change breaks 2 consumers owned by `team-checkout` and `team-support`. Fix the contract or coordinate with their owners before merging.

### `payments` 3.4.1 → 4.0.0

✕ `blocked: 2 consumers break`

#### Who this affects

| Consumer | Verdict | Team | Environment | Confidence |
|---|---|---|---|---|
| `checkout` | `breaks` | `team-checkout` | `production`, `staging` | ✓ observed |
| `support-portal` | `breaks` | `team-support` | `production` | ✓ declared and observed |
| `ledger-sync` | `unknown` | `team-finance` | `staging` | ? declared only |

```mermaid
flowchart LR
  P["payments 4.0.0"]:::changed
  C0["checkout"]:::broken
  C0 -- "✕" --> P
  C1["support-portal"]:::broken
  C1 -- "✕" --> P
  C2["ledger-sync"]:::unknown
  C2 -- "?" --> P
  classDef changed fill:#f6e2d6,stroke:#9e4a24,color:#2b2722
  classDef broken fill:#fee2e2,stroke:#b91c1c,color:#450a0a
  classDef unknown fill:#fef9c3,stroke:#a16207,color:#422006
  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16
```

#### What changed in the contract

- ✕ **Breaking:** `interfaces[api].operations[POST /v1/refunds]` removed · `operation removed`
- ✕ **Breaking:** `interfaces[api].operations[GET /v1/payments/{id}].response.amount` modified · `type changed from number to string`
- ✓ Compatible: `interfaces[api].operations[GET /v1/refunds/{id}]` added · `operation added`
- ? Unknown: `configurations[retryPolicy]` modified · `moved to a file Pacto cannot read in this pull request`

<details>
<summary><b>Readiness and compliance</b> · readiness 84 → 81 (minimum 70) · compliance compliant</summary>

| Check | Before | After |
|---|---|---|
| `deprecation-notice` | — | `missing` |
| `slo` | `met` | `met-in-staging` |

</details>

<details>
<summary><b>Refusals</b> · 1</summary>

**`DependencyRangeBroken`** · `checkout`: `checkout runs and its range ^3.0.0 rejects payments 4.0.0`\
Next: `pacto impact oci://ghcr.io/acme/payments@sha256:abababababababababababababababababababababababababababababababab services/payments`

</details>

<details>
<summary><b>Fix it with an agent</b></summary>

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service payments in services/payments:
1. Call pacto_impact from 3.4.1 to 4.0.0 and list the consumers it breaks or cannot verify; change pacto.yaml so every consumer (checkout, support-portal, ledger-sync) keeps working, or name what to coordinate with their owners.
2. Fix DependencyRangeBroken at checkout: checkout runs and its range ^3.0.0 rejects payments 4.0.0. Next: pacto impact oci://ghcr.io/acme/payments@sha256:abababababababababababababababababababababababababababababababab services/payments. Over MCP: pacto_impact
3. Run pacto_check until it passes, then push to this branch.
```

</details>

### `ledger` new → 0.1.0

#### Who this affects

| Consumer | Verdict | Team | Environment | Confidence |
|---|---|---|---|---|
| `reports` | `compatible` | `team-data` | — | contractual |

```mermaid
flowchart LR
  P["ledger 0.1.0"]:::changed
  C0["reports"]:::ok
  C0 -- "✓" --> P
  classDef changed fill:#f6e2d6,stroke:#9e4a24,color:#2b2722
  classDef broken fill:#fee2e2,stroke:#b91c1c,color:#450a0a
  classDef unknown fill:#fef9c3,stroke:#a16207,color:#422006
  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16
```

**Readiness and compliance** · compliance noncompliant

<details>
<summary><b>Fix it with an agent</b></summary>

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service ledger in services/ledger:
1. Compliance reads noncompliant: call pacto_check and fix what it reports, or say why the running service cannot be checked.
2. Run pacto_check until it passes, then push to this branch.
```

</details>

[Open in the dashboard](https://pacto.acme.io/#/) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
