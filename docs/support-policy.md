# Support policy

This page says how long each contract version, CRD version and release line is
supported. A release gate checks its version lists and current majors against
the code and the release manifest on every pull request. To report a
vulnerability, follow
[SECURITY.md](https://github.com/TrianaLab/pacto/blob/main/SECURITY.md).

## Contract versions

| pactoVersion | Status | Read and migrated by `pacto ci` |
|---|---|---|
| `"2.0"` | supported, migrated in memory | core 4.x, and at least until 2027-10-28 |
| `"2.1"` | supported, migrated in memory | core 4.x, and at least until 2027-10-29 |
| `"2.2"` | supported, migrated in memory | core 4.x, and at least until 2027-10-30 |
| `"2.3"` | supported, migrated in memory | core 4.x, and at least until 2027-11-16 |
| `"2.4"` | supported, migrated in memory | core 4.x, and at least until 2027-11-21 |
| `"2.5"` | supported, migrated in memory | core 4.x, and at least 12 months after core 4.7.0 |
| `"2.6"` | current | current |
| `1.x` | manual, see [Migration](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md) | not read |

A `pactoVersion` stays readable for the whole core major in which its successor
ships, and for at least 12 months after that successor's release. It is
dropped only in a core major. A dropped version keeps its row, with the status
`dropped in core N.0`. "Migrated in memory" means `pacto ci` reads the
contract and, when the raise adds no validation finding, publishes it at the
current version the next time it changes, leaving your file as written.
Otherwise `pacto ci` publishes it as written, or fails the row when it has no
publish section; see [older contracts](ci.md#older-contracts). `pacto migrate`
rewrites the file; see "Raising pactoVersion with pacto migrate" in
[Migration](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md). The
core and operator release each version needs are listed under
[Versions](installation.md#versions).

## CRD versions

| Group | Version | Served | Storage | Deprecated | Removed in |
|---|---|---|---|---|---|
| `pacto.trianalab.io` | `v1` | yes | yes | no | — |
| `pacto.trianalab.io` | `v1alpha1` | yes | no | yes | chart 8.0 |
| `delivery.pacto.trianalab.io` | `v1` | yes | yes | no | — |
| `delivery.pacto.trianalab.io` | `v1alpha1` | yes | no | yes | chart 8.0 |

The `pacto.trianalab.io` group holds pactos, pactorevisions and
noderuntimeobservations. The `delivery.pacto.trianalab.io` group holds stages,
operations and approvals.

A deprecated CRD version is served for at least 2 chart minors and 6 months
after its successor ships, and is removed only in a chart major: chart 8.0
comes no earlier than chart 7.2.0 and 6 months after chart 7.0.0. Both versions
share one schema, so a client reads the same object through either. The
operator and the delivery promoter migrate stored objects to `v1` at startup.
See [Upgrade the operator](integrations/kubernetes/upgrade.md) and "Operator 7:
CRDs at v1" in
[Migration](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md).

## Release lines

| Line | What it ships | Current major | Security fixes |
|---|---|---|---|
| Pacto core | CLI, Go library, dashboard and demo images | `v4.x` | latest release only |
| Kubernetes integration | operator, chart, delivery image and Go module | `7.x` | latest release only |

[Versions](installation.md#versions) names the core module path.
Security fixes land on the latest release of each line, and older majors get
none. When a new major is pending, this table names it; until it ships, the
latest release of the previous major gets the fixes.
[Supply chain](installation.md#supply-chain-what-is-signed-and-what-is-not)
describes the signatures and provenance each release carries.

## How this project is maintained

One maintainer reviews and releases Pacto. A release gate keeps the version
lists and current majors on this page equal to the code and the pending
release, refuses dropping a released `pactoVersion` outside a core major or
before its date, and holds chart 8.0 until chart 7.2.0 has shipped; the other
dates are commitments the maintainer keeps. Security reports follow the
response times in
[SECURITY.md](https://github.com/TrianaLab/pacto/blob/main/SECURITY.md#what-to-expect).
A window is extended, never shortened, within a major. A change to this policy
ships in a changeset and is listed in the changelog.
