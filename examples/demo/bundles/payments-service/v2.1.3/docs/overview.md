# Payments Service v2.1.3

Ships its software inventory and names the team's documentation.

## Changes from v2.1.2
- Ships an SPDX SBOM of the service image (`sbom/sbom.spdx.json`)
- Adds the team's documentation as a `url` contact

## Request flow

The gateway authenticates, then payments settles and records to the ledger:

```mermaid
flowchart LR
  gw[api-gateway] --> auth[auth-service]
  gw --> pay[payments-service]
  pay --> ledger[ledger]
```
