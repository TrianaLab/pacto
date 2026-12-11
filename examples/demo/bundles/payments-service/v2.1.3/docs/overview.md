# Payments Service v2.1.3

Hands the service to the payments team, under the one name the organization knows it by.

## Changes from v2.1.2
- `owner.team` moves from payments-team to payments, with its contacts

## Request flow

The gateway authenticates, then payments settles and records to the ledger:

```mermaid
flowchart LR
  gw[api-gateway] --> auth[auth-service]
  gw --> pay[payments-service]
  pay --> ledger[ledger]
```
