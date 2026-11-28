---
# Why the <h1 hidden> below: see the note beside the visible heading in
# overrides/home.html. Keep this note here, in the YAML front matter — an HTML
# comment in the body is served to every visitor.
template: home.html
# The left sidebar would list only this page; the hero spans the width above.
hide:
  - navigation
---

<h1 hidden>A contractual layer for agents over your platform.</h1>

## Two ways to run it { #two-ways-to-run-it }

Pacto sits on top of the platform you already run, public such as Port,
Humanitec or Backstage or one your organization built in house. When you have
no platform, IDP mode (`profile: idp`) provisions infrastructure through
Crossplane and Flux applies every version.

## A contract { #a-contract }

A contract is one YAML file per service. Two lines make a valid one:

```yaml title="pacto.yaml"
pactoVersion: "2.6"
service: {name: checkout}
```

Each dependency records the versions of it this service accepts:

```yaml title="pacto.yaml"
pactoVersion: "2.6"
service: {name: checkout, owner: {team: commerce}}
dependencies:
  - ref: oci://ghcr.io/acme/auth-pacto
    compatibility: "^2.0.0"            # the auth versions checkout accepts
```

## Who breaks when a dependency ships a new version

When auth is about to ship 3.0, `pacto impact` reads each consumer's range and
answers per consumer:

```console
$ pacto impact ./auth-2.1.0 ./auth-3.0.0 --local .
Impact: auth 2.1.0 -> 3.0.0
Classification: BREAKING
Breaking changes: 1
Potentially breaking changes: 0
Ranges: 2 declared and 0 accepted of 2 dependency edges (100%)
Affected consumers (2):
  checkout                     direct     confidence=contractual  compat=incompatible owner=commerce
    path: checkout > auth  provenance: declared  via: dependency
  reporting                    direct     confidence=contractual  compat=compatible   owner=analytics
    path: reporting > auth  provenance: declared  via: dependency
    note: compatible only means the range >=2.0.0 <4.0.0 accepts 3.0.0; this change is BREAKING, so check that reporting does not use what it removes or changes
By outcome: 1 incompatible, 0 unknown, 1 compatible
Most affected owners: commerce 1 (1 incompatible), analytics 1
Release gate: unverified
unverified: the change is BREAKING and 2 consumers depend on auth, but none is shown to be both incompatible and running. Review each consumer, and add a source that knows where services run (for example --target-state) to tell deployed impact apart
```

auth 3.0.0 removes or changes something 2.1.0 offered, so the change is
BREAKING and `pacto diff` lists what. `checkout` accepts `^2.0.0` and 3.0.0
falls outside it. `reporting` accepts `>=2.0.0 <4.0.0` and 3.0.0 is inside,
so check that reporting does not use what changed. `direct` means each one
declares auth itself, and `contractual` means the answer comes from the
declared ranges alone. Nothing in the folder says where the consumers run, so
the release gate is `unverified` and the command exits 2.
