# Support policy and changelog

This page says how long each contract version, CRD version and release line is
supported, which release each contract version needs and what each release is
signed with. A release gate checks its version lists and current majors against
the code and the release manifest on every pull request. To report a
vulnerability, follow
[SECURITY.md](https://github.com/TrianaLab/pacto/blob/main/SECURITY.md).

## Changelog

The [changelog](changelog.md) lists every release of every unit, newest
first. A version that was tagged but never published is listed under
[abandoned releases](maintainers/releases-abandoned.md).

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
[Versions](#versions).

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
See [Upgrade the operator](integrations/kubernetes/installation.md#upgrade-with-helm) and "Operator 7:
CRDs at v1" in
[Migration](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md).

## Release lines

| Line | What it ships | Current major | Security fixes |
|---|---|---|---|
| Pacto core | CLI, Go library, dashboard and demo images | `v4.x` | latest release only |
| Kubernetes integration | operator, chart, delivery image and Go module | `7.x` | latest release only |

[Versions](#versions) names the core module path.
Security fixes land on the latest release of each line, and older majors get
none. When a new major is pending, this table names it; until it ships, the
latest release of the previous major gets the fixes.
[Supply chain](#supply-chain-what-is-signed-and-what-is-not)
describes the signatures and provenance each release carries.

## Versions

| Version | What it versions | Current major |
|---|---|---|
| `pactoVersion` | The contract format, set in each `pacto.yaml` | `"2.0"`, `"2.1"`, `"2.2"`, `"2.3"`, `"2.4"`, `"2.5"` and `"2.6"` |
| Pacto core | The `pacto` CLI and the Go library `github.com/trianalab/pacto/v4` | 4.x |
| Kubernetes integration | The operator, its Helm chart and delivery | 7.x |

A contract with `pactoVersion: "2.1"` needs Pacto core 4.1.0 or later and
operator 6.1.0 or later. A contract with `pactoVersion: "2.2"` needs Pacto core
4.3.0 or later and operator 6.3.0 or later. A contract with `pactoVersion: "2.3"`
needs Pacto core 4.4.0 or later and operator 6.4.0 or later. A contract with
`pactoVersion: "2.4"` needs Pacto core 4.5.0 or later and operator 6.5.0 or
later. A contract with `pactoVersion: "2.5"` needs Pacto core 4.6.0 or later and
operator 6.6.0 or later. A contract with `pactoVersion: "2.6"` needs Pacto core
4.7.0 or later and operator 7.0.0 or later. Older releases reject it. The integration's
[version compatibility table](integrations/kubernetes/installation.md#version-compatibility)
lists the current releases, and [Contract versions](#contract-versions) says how
long each version is supported.

## Supply chain { #supply-chain-what-is-signed-and-what-is-not }

Each release artifact ships with these checks:

| Artifact | What ships with it |
| --- | --- |
| `ghcr.io/trianalab/pacto/operator` | Cosign signature (keyless) and SLSA build provenance |
| `ghcr.io/trianalab/pacto/charts/pacto-operator` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/delivery` | Cosign signature (keyless) and SLSA build provenance |
| `ghcr.io/trianalab/pacto/dashboard` | Cosign signature (keyless) and SLSA build provenance |
| `ghcr.io/trianalab/pacto/external-catalog` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/starter-catalog` | Cosign signature (keyless), and one on each entry under `ghcr.io/trianalab/pacto/catalog/` |
| CLI binaries on the GitHub release | `checksums.txt` (SHA-256), an SPDX SBOM and SLSA build provenance. **No Cosign signature.** |
| `ghcr.io/trianalab/pacto/dashboard-contract` | Nothing. **Unsigned.** |
| The demo contract bundles (`ghcr.io/trianalab/pacto/<service>`) | Nothing. **Unsigned.** |

The release workflow signs with [Cosign](https://docs.sigstore.dev/cosign/) keyless signing, which ties each signature to the workflow that built the artifact. Verify who built an image:

```bash
cosign verify \
  --certificate-identity-regexp '^https://github\.com/TrianaLab/pacto/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/trianalab/pacto/operator:<version>
```

Any output other than the certificate subject and workflow ref, such as `no signatures found`, means do not deploy it.

### Build provenance

SLSA build provenance names the workflow, run and commit that built an artifact. Verify it with the [GitHub CLI](https://cli.github.com/), passing the commit of the version's tag to `--source-digest`: `v<version>` for the CLI and the dashboard, `integrations/kubernetes/v<version>` for the operator and delivery images:

```bash
sha="$(git ls-remote https://github.com/TrianaLab/pacto refs/tags/v<version> | cut -f1)"
gh attestation verify pacto_darwin_arm64 --repo TrianaLab/pacto \
  --cert-identity https://github.com/TrianaLab/pacto/.github/workflows/release.yml@refs/heads/main \
  --source-digest "${sha:?tag not found}" --deny-self-hosted-runners
k8s_sha="$(git ls-remote https://github.com/TrianaLab/pacto refs/tags/integrations/kubernetes/v<version> | cut -f1)"
gh attestation verify oci://ghcr.io/trianalab/pacto/operator:<version> --repo TrianaLab/pacto \
  --cert-identity https://github.com/TrianaLab/pacto/.github/workflows/release.yml@refs/heads/main \
  --source-digest "${k8s_sha:?tag not found}" --deny-self-hosted-runners
```

`${sha:?tag not found}` stops the command when the tag lookup returns nothing, since an empty `--source-digest` turns the commit check off. The command exits 0 and prints `✓ Verification succeeded!` when the provenance verifies; any other status means do not run it. Scripts can add `--format json` and read `.[].verificationResult.statement.predicateType`, which is `https://slsa.dev/provenance/v1`. Core v4.5.0, Kubernetes v6.5.0 and earlier carry no attestation.

To check that a download matches the release page, use the checksum:

```bash
shasum -a 256 -c checksums.txt --ignore-missing
```

A checksum shows only that the download matches the release page. For a release without an attestation, build from source at the tag when who built it matters.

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
