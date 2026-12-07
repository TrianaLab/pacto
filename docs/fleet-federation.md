# Read child installations

A parent installation reads the fleet of each child installation, so one
dashboard, `pacto fleet` command or MCP fleet tool answers for all of them.

## Connect a child

A parent installation reads each child that a `pacto-installation` data
source names under its registry, with the child's fleet-read token from
`PACTO_FEDERATION_TOKEN_<NAME>`, sent over plain `http://` only as the
OpenCost token is. Set `PACTO_FEDERATION_HOST_<NAME>` to the host[:port]
you approved the token for: the token goes to that host only.

A fleet read uses a data source, child or cost, only when a publisher
`blocks.publishers` lists with kind `source`, or a person the installation
signer policy allows, signed it, and `sources.allowedHosts` lists its host.
It dials an internal address only for a host an entry names exactly, never
for one a `*.<domain>` entry matches. Anything else is a row with
`BlockSignatureUnverified` or `HostNotAllowed`. List the catalogs this
installation reads from the child under the source's `catalogs`: deleting the
source names them to remove from `blocks.catalogs`.

## Give the parent a token

The token is a `pacto-viewer` token for the dashboard audience only, so the
read writes nothing to the child. Set the child's chart value
`dashboard.auth.tokenSignIn.fleetReadSecret` and its operator mints one into
that Secret, valid 24 hours and renewed at half its life; sync it to the
parent as you sync other Secrets. Without the value,
mint one by hand:

```bash
kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 24h
```

## Ask a child

`pacto_fleet_status` lists each child under `installations` with its `asOf`
and completeness; an unreadable child is listed with its error and makes
the answer `partial`. With `installation`, it pages one child's services
by domain, as `GET /api/fleet/installations` does. `pacto_fleet_search`,
`pacto_fleet_get`, `pacto_fleet_graph`, `pacto_fleet_explain` and
`--installation` on the matching `pacto fleet` commands take it too. Search
matches a child service's name or domain. A graph or an explain of a child
service is `partial`, because the parent reads only its status.

Each read names the installations it went through by installation key. A
child already on that path answers `FederationCycle`, and a read past four
installations answers `FederationDepthExceeded`.
