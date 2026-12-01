---
"@pacto/core": minor
"@pacto/starter-catalog": minor
---

An offering whose producer ships a web UI may declare a `ui` block in its parameters: `expose` plus four slots, `route` (an `http-route`), `tls` (a `certificate`), `hostname` (a `dns-record`) and `login` (an `oidc-auth`), each the name of another configuration of the service. The UI stays inside the cluster until `ui.expose` is on, and an exposed UI with no login slot is refused with `UIExposedWithoutLogin`, a new refusal code, by `pacto check`, the plan, MCP and the dashboard form. The starter secrets-store offering declares it for the OpenBao UI.

The dashboard's offering page gains an "Expose the UI" switch on a provider whose configuration declares the `ui` block: it fills the four slots from the catalog with a provider of each offering, shows the URL the team gets, what each slot adds and the labels on its objects, and turns the consume snippet into the composite as one declaration. The offering detail carries it as `consume.exposeUI`, so `pacto_fleet_get` answers the same.
