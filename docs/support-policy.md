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
| `"2.0"` | supported, migrated in memory | core 5.x, and at least until 2027-10-28 |
| `"2.1"` | supported, migrated in memory | core 5.x, and at least until 2027-10-29 |
| `"2.2"` | supported, migrated in memory | core 5.x, and at least until 2027-10-30 |
| `"2.3"` | supported, migrated in memory | core 5.x, and at least until 2027-11-16 |
| `"2.4"` | supported, migrated in memory | core 5.x, and at least until 2027-11-21 |
| `"2.5"` | supported, migrated in memory | core 5.x, and at least 12 months after core 5.0.0 |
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
| Pacto core | CLI, Go library, dashboard and demo images | `v5.x` | latest release only |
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
| Pacto core | The `pacto` CLI and the Go library `github.com/trianalab/pacto/v5` | 5.x |
| Kubernetes integration | The operator, its Helm chart and delivery | 7.x |

A contract with `pactoVersion: "2.1"` needs Pacto core 4.1.0 or later and
operator 6.1.0 or later. A contract with `pactoVersion: "2.2"` needs Pacto core
4.3.0 or later and operator 6.3.0 or later. A contract with `pactoVersion: "2.3"`
needs Pacto core 4.4.0 or later and operator 6.4.0 or later. A contract with
`pactoVersion: "2.4"` needs Pacto core 4.5.0 or later and operator 6.5.0 or
later. A contract with `pactoVersion: "2.5"` needs Pacto core 4.6.0 or later and
operator 6.6.0 or later. A contract with `pactoVersion: "2.6"` needs Pacto core
5.0.0 or later and operator 7.0.0 or later. Older releases reject it. The integration's
[version compatibility table](integrations/kubernetes/installation.md#version-compatibility)
lists the current releases, and [Contract versions](#contract-versions) says how
long each version is supported.

## Supply chain { #supply-chain-what-is-signed-and-what-is-not }

Each release artifact ships with these checks:

| Artifact | What ships with it |
| --- | --- |
| `ghcr.io/trianalab/pacto/operator` | Cosign signature (keyless), SLSA build provenance and a signed SPDX SBOM |
| `ghcr.io/trianalab/pacto/charts/pacto-operator` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/delivery` | Cosign signature (keyless), SLSA build provenance and a signed SPDX SBOM |
| `ghcr.io/trianalab/pacto/dashboard` | Cosign signature (keyless), SLSA build provenance and a signed SPDX SBOM |
| `ghcr.io/trianalab/pacto/external-catalog` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/starter-catalog` | Cosign signature (keyless), and one on each entry under `ghcr.io/trianalab/pacto/catalog/` |
| CLI binaries on the GitHub release | `checksums.txt` (SHA-256), an SPDX SBOM and SLSA build provenance. **No Cosign signature.** |
| `ghcr.io/trianalab/pacto/dashboard-contract`, `operator-contract`, `promoter-contract` and `evidence-contract` | Nothing. **Unsigned.** |
| The demo contract bundles (`ghcr.io/trianalab/pacto/<service>`) | Nothing. **Unsigned.** |

The release workflow signs with [Cosign](https://docs.sigstore.dev/cosign/) keyless signing, which ties each signature to the workflow that built the artifact. Verify who built an image:

```bash
cosign verify \
  --certificate-identity-regexp '^https://github\.com/TrianaLab/pacto/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/trianalab/pacto/operator:<version>
```

Any output other than the certificate subject and workflow ref, such as `no signatures found`, means do not deploy it.

### Image SBOMs

The release workflow attaches an SPDX SBOM to each of the three images as a Cosign attestation, signed with the same keyless identity as the image. The SBOM lists the packages of the image's `linux/amd64` variant. Check it and read it with:

```bash
cosign verify-attestation --type spdxjson \
  --certificate-identity-regexp '^https://github\.com/TrianaLab/pacto/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/trianalab/pacto/operator:<version> | jq -r '.payload | @base64d | fromjson | .predicate.name'
```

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

## Post-quantum readiness { #post-quantum }

This section is for the platform team and security reviewers. It lists where
Pacto uses public-key cryptography, what resists a future quantum computer
today and what waits on upstream projects. Pacto follows the NIST
post-quantum standards: ML-KEM (FIPS 203) for key exchange and ML-DSA
(FIPS 204) for signatures, both from the Go standard library.

Two threats matter, and they differ in urgency:

- **Harvest now, decrypt later.** Someone records encrypted traffic today and
  decrypts it once a quantum computer exists. Only the key exchange protects
  against this, so it comes first.
- **Forged signatures.** A quantum computer could forge a classical
  signature at the time it runs. Records signed today stay valid as long as
  the classical keys are retired before that happens.

SHA-256 digests stay: a quantum search only halves their security margin,
which leaves 128 bits.

### What is protected today { #what-is-protected-today }

#### Key exchange

Every TLS connection Pacto opens negotiates the hybrid X25519MLKEM768 group:
registry, OIDC, Sigstore, gate provider, source and update clients, and the
member link to the hub. The operator's metrics server offers it too. Pacto
leaves the group list to Go, whose default offers X25519MLKEM768,
SecP256r1MLKEM768 and SecP384r1MLKEM1024. A repository test fails any change
that sets `CurvePreferences` or a `GODEBUG` that turns ML-KEM off.

The dashboard, the Evidence Server and the HTTP MCP server serve plain HTTP
inside the cluster, and TLS terminates at the ingress or gateway in front of
them. The `pacto-dev-gateway` chart serves plain HTTP for local development
only. For your own ingress, turn on the hybrid group:

| Ingress | Setting |
|---|---|
| Envoy Gateway | a `ClientTrafficPolicy` with `spec.tls.ecdhCurves: [X25519MLKEM768, X25519]` |
| ingress-nginx | `ssl-ecdh-curve: X25519MLKEM768:X25519:prime256v1` in the controller ConfigMap, on a build with OpenSSL 3.5 or later |
| A Go-based proxy such as Traefik | the default when no curve list is set |

Check that your controller version supports X25519MLKEM768 before you set
it: an unknown group name stops some controllers from loading the
configuration.

#### Signatures

Every key a trust config lists can be an ML-DSA key (ML-DSA-44, ML-DSA-65 or
ML-DSA-87), next to Ed25519, ECDSA P-256 and RSA keys. That covers the
records the recorder signs, eval runner answers, golden paths, the delivery
policy, pins, provision intents and the keys passed with `--trust-key` and
`--sign-key`. Create a key with `pacto key generate`:

```bash
pacto key generate recorder --algorithm mlDsa65
```

It writes `recorder.key`, the PKCS#8 private key (mode 0600), and
`recorder.pub`, the public key a trust config lists. ML-DSA signing is opt-in:
the default algorithm stays `ecdsa-p256`, because ML-DSA signatures are 2.4 to
4.6 KB and not every verifier reads them yet.

#### Requiring post-quantum signatures

A trust config can require ML-DSA signatures for some kinds of record with
`requirePostQuantum`. It lists `record`, `runner`, `template`, `policy` or
`publisher`, the last for a trust config passed with `--trust-key` on an
import or a catalog:

```yaml
requirePostQuantum: [record, template]
keys:
  - name: recorder
    publicKey: |
      -----BEGIN PUBLIC KEY-----
      ...
      -----END PUBLIC KEY-----
```

Under the rule, a classical key or a keyless certificate verifies nothing of
a listed kind. Pacto refuses such a signature with
`PostQuantumSignatureRequired`, whether the config lists the classical key or
not, and the recorder refuses to start when it signs records with a classical
key. Rotate in this order: give the signer an ML-DSA key, list it next to the
old key, then turn on the rule. Records the old key signed read as unverified
once the rule is on. The rule is part of the trust config's digest, which
every record cites.

The same rule covers what a person imports. Set the chart value
`blocks.requirePostQuantum: true`, or pass `--require-post-quantum` to
`pacto block plan`, and Pacto accepts only an ML-DSA signature by a
publisher in `blocks.publishers`, a catalog, a `--trust-key` or the producer
of an offering contribution. A classical key or a keyless identity is
refused with `PostQuantumSignatureRequired`, on the CLI, the MCP tools and
the dashboard alike.

The delivery policy's signers (`delivery.publishers.policySigners`) are a
trust config: list `policy` in its `requirePostQuantum` and only an ML-DSA
policy key verifies the policy.

#### Evidence envelopes and the installation key

Evidence envelopes take an ML-DSA key too. Create one with
`pacto key generate --purpose evidence --algorithm mlDsa65`: the private key is a PKCS#8
PEM and the public key the base64 of its PKIX encoding, and both drop into
the same trust store as an Ed25519 key. The trusted key fixes the algorithm:
an envelope signed with another algorithm than its key's is refused.

The operator's installation key signs the target snapshot, the provider
adapter's reports and the member link hello. It stays Ed25519 by default. Set
the chart value `installationKeyAlgorithm` to `mlDsa44`, `mlDsa65` or
`mlDsa87` for a post-quantum key on a new installation. The operator never
replaces a key: when the Secret already holds a key of another algorithm, it
stops at start and says so. Delete the Secret and restart the operator to
rotate, then give readers and the hub the new key.

### What waits on upstream { #what-waits-on-upstream }

| Where | Algorithm today | What Pacto does |
|---|---|---|
| Keyless Sigstore signing: `pacto publish` without a key, person signatures, signed approvals, join records | ECDSA P-256 certificates from Fulcio | Sigstore's post-quantum certificates and transparency log are experimental. Pacto adds them behind an option once sigstore-go and cosign release them |
| Flux and cosign checking what `pacto publish` signs | ECDSA or the key you sign with | Their ML-DSA support is experimental: sign artifacts Flux checks with `ecdsa-p256`. `pacto publish` notes an ML-DSA `--sign-key` on a deploy artifact, and refuses it with `FluxSignatureUnsupported` when `--propose` names a Stage that reads its candidates from a Flux OCIRepository. A Stage that reads the registry verifies ML-DSA |
| Dashboard session cookies and tokens | HMAC-SHA-256 and the cluster's own token signatures | Symmetric keys keep their margin. Kubernetes signs ServiceAccount tokens |
| OIDC ID tokens | the identity provider's algorithm, usually RS256 or ES256 | Pacto checks what the provider signs |

### Inventory { #inventory }

| Surface | Algorithm | Exposed to harvest now, decrypt later |
|---|---|---|
| TLS from Pacto clients and the operator's metrics server | X25519MLKEM768 hybrid | No |
| TLS at your ingress | what the ingress negotiates | Until you turn on the hybrid group |
| Trust config keys, `--sign-key`, `--trust-key` | ML-DSA, Ed25519, ECDSA P-256 or RSA | No: signatures carry no secret |
| Keyless Sigstore certificates | ECDSA P-256 | No: forgery needs a quantum computer at signing time |
| Evidence envelope keys | Ed25519 by default, ML-DSA with `--algorithm` | No |
| Installation key: target snapshots, adapter reports, member link hello | Ed25519 by default, ML-DSA with `installationKeyAlgorithm` | No |
| Digests | SHA-256 | No |

See [Record keys](integrations/kubernetes/delivery-setup.md#delivery-record-keys) for the
rest of the trust config, and the
[refusal reference](refusal-reference.md#delivery) for
`PostQuantumSignatureRequired`.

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
