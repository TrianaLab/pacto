<!-- pacto-ci -->
## ✓ Safe to merge · `payments` 3.4.1 → 3.5.0

![impact](https://img.shields.io/badge/impact-safe-2e7d32) ![compliance](https://img.shields.io/badge/compliance-compliant-2e7d32) ![readiness](https://img.shields.io/badge/readiness-62-c0392b)

1 service checked. Every consumer Pacto found stays compatible.

### What changed in the contract

- ✓ Compatible: `interfaces[api].operations[GET /v1/refunds/{id}]` added · `operation added`

<details>
<summary><b>Readiness and compliance</b> · readiness 84 → 62 (minimum 70) · compliance compliant</summary>

| Check | Before | After |
|---|---|---|
| `runbook` | `met` | `missing` |
| `slo` | `met` | `met` |

</details>

<details>
<summary><b>Fix it with an agent</b></summary>

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service payments in services/payments:
1. Raise readiness from 62 to the minimum 70. Checks not met: runbook. Call pacto_check and fix what it reports.
2. Run pacto_check until it passes, then push to this branch.
```

</details>

[Open in the dashboard](https://pacto.acme.io/#/services/payments/diff?from=3.4.1&to=3.5.0) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
