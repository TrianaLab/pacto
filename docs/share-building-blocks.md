# Share building blocks between installations

One Pacto installation can reuse a [building block](building-blocks.md) that
another installation published, such as an offering or a golden path. The
block keeps the guarantees it has at its source. The consumer lists the
catalogs it reads, trusts only the publishers it names, pins every block by
digest and runs the conformance suite again before it uses the block. It may
narrow the block's parameters and never widen them. Both installations use
the same validator, the same refusal codes and the same `pacto block`
commands and `pacto_block_*` tools.

## Publish a block and a catalog

The publishing installation needs a registry and a signing identity; no
operator reads anything at the source. Push the block signed, then test it
and attach the signed verdict to its digest:

```bash
pacto push oci://ghcr.io/platform-a/offerings/team-cache:1.0.0 -p ./team-cache --sign-key a.key
pacto block test oci://ghcr.io/platform-a/offerings/team-cache:1.0.0@sha256:... --attach --sign-key a.key
```

A consumer that trusts the matching public key accepts the block.

`--attach` writes the report as a referrer of the block's digest, signed by
you. A consumer shows that verdict beside its own and never relies on it.

A catalog is a signed OCI artifact that lists blocks, each pinned by digest.
Push its JSON with the media type `application/vnd.pacto.catalog.v1+json`
and sign it keylessly from CI:

```json
{"name": "a", "version": "1.0.0", "entries": [
  {"name": "team-cache", "kind": "offering", "version": "1.0.0",
   "ref": "ghcr.io/platform-a/offerings/team-cache@sha256:..."}]}
```

A catalog holds at most 64 entries.

## Trust publishers and read catalogs

The consumer names what it trusts in the operator chart's `blocks` values:

```yaml
blocks:
  publishers:
    - identity: https://github.com/platform-a/blocks/.github/workflows/release.yml@refs/heads/main
      issuer: https://token.actions.githubusercontent.com
    - key: |
        -----BEGIN PUBLIC KEY-----
        ...
        -----END PUBLIC KEY-----
      kinds: [offering, producer]
  catalogs:
    - name: a
      ref: ghcr.io/platform-a/catalogs/a:1.0.0
      identity: https://github.com/platform-a/blocks/.github/workflows/catalog.yml@refs/heads/main
      issuer: https://token.actions.githubusercontent.com
```

A publisher is a keyless identity with its issuer, or a PEM public key. An
optional `kinds` list limits the block kinds it is trusted for. A producer
package installs controllers in the cluster, so Pacto trusts one only from
a publisher whose `kinds` lists `producer`; an interface or an adapter
decides what every portable consumer gets, so the same holds for
`interface` and `adapter`. A publisher that lists `attests: [adapter]` may
sign adapter conformance proofs; trust to publish an adapter never lets its
publisher attest it. A person accepts an unsigned
package once on a catalog start with `--accept-unsigned <digest>`: the
publish records that acceptance, signed by the person, and later runs read
it in place of the flag. An empty list trusts nobody, so
every import waits for a person. The chart
renders both lists into the ConfigMap `<release>-blocks`, at most 32
publishers and 16 catalogs; the
[Helm reference](integrations/kubernetes/helm-reference.md) list each
field. Without a cluster, `--trust-file <file>` reads the same shape to judge
imports, catalogs and sources. Only the lists Pacto reads from the cluster
(`--detected k8s:<namespace>/<name>`) make a key they list the
organization's publishing identity, as does the release identity of a
`pacto push` or `pacto publish`. A file on your machine, a trust file or a
detection file, never does: a key that only a file lists drafts its
publish for a person.

A catalog is a list, never an authority. Pacto verifies each catalog against
its own `identity` and `issuer`, then judges every entry by
`blocks.publishers`: a trusted catalog cannot vouch for a block an untrusted
publisher signed.

## Import a catalog as a block

To import a catalog without changing the chart, plan it as a `catalog`
block. The block is published signed to `<registry>/pacto-catalogs` and Pacto
reads it beside `blocks.catalogs`, up to 16 catalogs in all:

```bash
pacto block plan catalog/a --registry ghcr.io/acme --values catalog.yaml
```

`catalog.yaml` holds `name`, `ref`, `identity` and `issuer`. The plan reads
the catalog and refuses one whose signature does not carry that identity
(`BlockSignatureUnverified`). A person publishes it with
`pacto block publish`. On MCP, call `pacto_block_plan` with
`{kind: "catalog", name, values}`. Removing it
(`pacto block plan catalog/a --action delete`) is refused with
`CatalogInUse` while a block imported from it is in use.

## List the catalogs you read

| CLI | MCP |
|---|---|
| `pacto block list --source catalogs` | `pacto_block_list {source: "catalogs"}` |

Each entry shows its catalog, its publisher, its trust state (`trusted`, or
the code an import would be held with) and the publisher's verdict when one
is attached. A catalog that cannot be read or whose signature does not
verify is named, its entries are hidden and the page reads `partial`. With
no catalogs configured the list is empty and says why.

## Import with an overlay

Plan the import, review it, then publish exactly that plan:

```bash
pacto block plan offering/team-cache --start import:a/team-cache \
  --registry ghcr.io/acme/offerings --overlay narrow.json -o json > import.plan.json
pacto block publish --plan import.plan.json
```

An agent plans the same import with `pacto_block_plan` and the start
`{import: "a/team-cache"}` on `pacto mcp --transport stdio`; the CLI and MCP
answer the same intent digest. Over HTTP it is refused `ExecuteNeedsStdio`:
it would borrow the server's registry credentials.
`import:<ref>` names a block by reference, not by catalog entry.
A golden path or an environment offering imports the same way
(`golden-path/go-http --start import:a/go-http`). A gate imports as a
template: `policy/freeze --start import:<registry>/pacto-gates:freeze-1`
plans its signed declaration as your own gate. Other kinds are refused.

The plan resolves the reference to a digest, verifies the signature, judges
the signer against `blocks.publishers` and runs `pacto block test` locally.
Each failed check refuses with its own code.

`pacto block publish` copies the block by digest with its signature
referrers, so the publisher's signature still verifies on
your copy. It then writes the overlay and, last, your acceptance, both
signed by the person who publishes. A block is consumable only once both exist.

The overlay is a JSON Schema that may only refuse more. Pacto checks values
against the publisher's schema and the overlay together:

```json
{"properties": {"sizeGi": {"maximum": 20}}}
```

An overlay that adds a property the publisher lacks, moves a field from
`contract` to `tunable`, removes a `required` field or sets a default that
fails either schema is refused with `OverlayWidens`. An overlay may raise a
field from `tunable` to `contract`. Overlays are at most 64 KiB and 32
schemas deep.

## Set up with your own credentials

An imported block carries no credentials and no cluster facts from the
publisher. `pacto block get <ref> --setup <provider>` prints the setup steps
the block ships; you follow them in your installation with your own
credentials and ProviderConfigs. Pacto checks the block's requirements
against your installation, so an instance stays not Ready until they exist.

## Run the suite again

`pacto block test` runs on every import, and you can run it at any time on
your copy. A check that does not run keeps the verdict incomplete, never
passed: without a renderer, check 9 (the render against the committed
golden render) reads `not-run` and the verdict is `partial`.

## Upgrades

Check 7 compares a block with the previous version in the same repository
and grades the change as `pacto diff` does. A breaking change without a new
major version fails with `VersionBumpRequired`. A field grades by the tier
it inherits, so the publisher's `pacto diff` and the consumer's import plan
give the same grade.

## Codes

| Code | When |
|---|---|
| `BlockSignatureUnverified` | No signature on the block or the catalog verifies; the import is held for a person |
| `BlockPublisherNotTrusted` | The signer is not on `blocks.publishers`, or the trust list could not be read; a person decides |
| `OverlayWidens` | The overlay would widen the publisher's parameter space |
| `VersionBumpRequired` | A breaking change ships without a new major version |
| `SecretInBlock` | The block carries a credential ([Secrets in building blocks](block-secrets.md)) |

A failed suite check refuses with that check's own code. The
[refusal reference](refusal-reference.md) lists every code with its next
step.

To trust a publisher for one run, a person passes `--trust-publisher` and
`--trust-issuer`, or `--trust-key`, to `pacto block plan` and
`pacto block publish`. The acceptance records it. MCP has no such argument:
an agent's import of an untrusted block waits for a person. The `catalog`
start of the [starter catalog](starter-catalog.md) takes the same flags.
