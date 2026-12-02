<!-- pacto-ci -->
## ✕ Refused: `a pull request pipeline never publishes`

![impact](https://img.shields.io/badge/impact-refused-c0392b) ![compliance](https://img.shields.io/badge/compliance-unknown-9e9e9e)

Pacto refused this run before it built, signed or published anything.

<details>
<summary><b>Fix it with an agent</b></summary>

```text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service payments in services/payments:
1. The run reads refused for this service: pull request pipeline. Fix the cause and push again.
2. Run pacto_check until it passes, then push to this branch.
```

</details>

[Open in the dashboard](https://pacto.acme.io/#/services/payments/diff?from=3.4.1&to=4.0.0) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
