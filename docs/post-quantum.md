# Post-quantum readiness

This page is for the platform team and security reviewers. It lists where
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

## What is protected today

### Key exchange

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

### Signatures

Every key a trust config lists can be an ML-DSA key (ML-DSA-44, ML-DSA-65 or
ML-DSA-87), next to Ed25519, ECDSA P-256 and RSA keys. That covers the
records the recorder signs, eval runner answers, golden paths, the delivery
policy, pins, provision intents and the keys passed with `--trust-key` and
`--sign-key`. Create a key with `pacto key generate`:

```bash
pacto key generate recorder --algorithm ml-dsa-65
```

It writes `recorder.key`, the PKCS#8 private key (mode 0600), and
`recorder.pub`, the public key a trust config lists. ML-DSA signing is opt-in:
the default algorithm stays `ecdsa-p256`, because ML-DSA signatures are 2.4 to
4.6 KB and not every verifier reads them yet.

### Requiring post-quantum signatures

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

### Evidence envelopes and the installation key

Evidence envelopes take an ML-DSA key too. Create one with
`pacto evidence keygen --algorithm ml-dsa-65`: the private key is a PKCS#8
PEM and the public key the base64 of its PKIX encoding, and both drop into
the same trust store as an Ed25519 key. The trusted key fixes the algorithm:
an envelope signed with another algorithm than its key's is refused.

The operator's installation key signs the target snapshot, the provider
adapter's reports and the member link hello. It stays Ed25519 by default. Set
the chart value `installationKeyAlgorithm` to `ml-dsa-44`, `ml-dsa-65` or
`ml-dsa-87` for a post-quantum key on a new installation. The operator never
replaces a key: when the Secret already holds a key of another algorithm, it
stops at start and says so. Delete the Secret and restart the operator to
rotate, then give readers and the hub the new key.

## What waits on upstream

| Where | Algorithm today | What Pacto does |
|---|---|---|
| Keyless Sigstore signing: `pacto publish` without a key, person signatures, signed approvals, join records | ECDSA P-256 certificates from Fulcio | Sigstore's post-quantum certificates and transparency log are experimental. Pacto adds them behind an option once sigstore-go and cosign release them |
| Flux and cosign checking what `pacto publish` signs | ECDSA or the key you sign with | Their ML-DSA support is experimental: sign artifacts Flux checks with `ecdsa-p256`. `pacto publish` notes an ML-DSA `--sign-key` on a deploy artifact, and refuses it with `FluxSignatureUnsupported` when `--propose` names a Stage that reads its candidates from a Flux OCIRepository. A Stage that reads the registry verifies ML-DSA |
| Dashboard session cookies and tokens | HMAC-SHA-256 and the cluster's own token signatures | Symmetric keys keep their margin. Kubernetes signs ServiceAccount tokens |
| OIDC ID tokens | the identity provider's algorithm, usually RS256 or ES256 | Pacto checks what the provider signs |

## Inventory

| Surface | Algorithm | Exposed to harvest now, decrypt later |
|---|---|---|
| TLS from Pacto clients and the operator's metrics server | X25519MLKEM768 hybrid | No |
| TLS at your ingress | what the ingress negotiates | Until you turn on the hybrid group |
| Trust config keys, `--sign-key`, `--trust-key` | ML-DSA, Ed25519, ECDSA P-256 or RSA | No: signatures carry no secret |
| Keyless Sigstore certificates | ECDSA P-256 | No: forgery needs a quantum computer at signing time |
| Evidence envelope keys | Ed25519 by default, ML-DSA with `--algorithm` | No |
| Installation key: target snapshots, adapter reports, member link hello | Ed25519 by default, ML-DSA with `installationKeyAlgorithm` | No |
| Digests | SHA-256 | No |

See [Record keys](integrations/kubernetes/delivery-record-keys.md) for the
rest of the trust config, and the
[refusal reference](refusal-reference.md#delivery) for
`PostQuantumSignatureRequired`.
