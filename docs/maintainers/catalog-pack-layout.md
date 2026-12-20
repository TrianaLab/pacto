---
# Contributor-internal: the starter catalog pack layout and how a release publishes it.
search:
  boost: 0.5
---

# Catalog pack layout

`go run ./cmd/gencatalogpack` builds a catalog pack from its source tree
(`catalog/starter`). `catalog.yaml` lists every entry with its kind, its
directory and the version it is published under. A published entry version
is immutable: change an entry and raise its version.

## Entry kinds and paths

Each entry lands under `<registry>/catalog/` at its pack path:

| kind | pack path | holds |
|---|---|---|
| `interface` | `interfaces/<name>` | a canonical interface: its core, outputs, guarantees, conformance fixtures and embedded XRD |
| `adapter` | `adapters/<interface>/<kebab adapter key>` | one adapter of an interface: its extensions schema, `producers.yaml`, Compositions and `conformance/platform.yaml` |
| `offering` | `<name>` | an organization's offering, standalone or implementing an interface |
| `template` | `<name>` | a golden path |
| `package` | `crossplane/<name>` | a Crossplane Configuration package |

An adapter entry names its interface and its lowerCamelCase adapter key
(`interface: postgresql`, `adapter: awsRds`); its contract implements the
same pair. An interface publishes its XRD as the package of its own name, and
the embedded XRD file of the interface bundle is byte for byte a file of that
package. An adapter's `producers.yaml` names its package, which depends on
the interface's package.

## Build

The build pins every reference to an entry of the tree to the digest it was
built with, under the base it builds for:

1. Packages build first. A package that depends on another package of the
   tree (an adapter package on its interface package) builds after it, with
   the dependency pinned to that package's digest.
2. Bundles build in the order interfaces, adapters, offerings, golden paths.
   An adapter's `implements` ref and `producer`, and an offering's interface
   and bound adapters, are pinned in `pacto.yaml` and `producers.yaml`.
3. Pack entries list their references as pack paths.

## Conformance

`gencatalogpack check` runs the block suite on every bundle entry. For an
adapter, check 15 runs the static leg of the conformance kit and check 9 its
render leg: each core-only fixture of the interface, one fixture setting
every consumer-owned extension and one with core values drawn from a seed
(the adapter's canonical digest), each with the adapter's platform values
and the installation objects its Compositions read
(`conformance/required.yaml`, such as an allowed-lists ConfigMap), render
through `crossplane render` and must pass the kit's assertions. The render
pulls function packages from a live registry, so a TLS handshake timeout,
i/o timeout, client timeout or reset or refused connection is retried twice,
after 5 and then 15 seconds; a render or validation error, or a renderer that
cannot run (no `crossplane` CLI or no Docker daemon), still fails at once.

`gencatalogpack build` writes each adapter's conformance proof predicate to
`proofs/<adapter>.json`. The release job attests each one keyless as a
referrer of its adapter (`cosign attest --type
pacto.trianalab.io/adapter-conformance/v1`), signed by the release identity a
trust lists with `attests: [adapter]`. The release dry run signs the proofs
with a throwaway key, and `gencatalogpack check --sign-key` fails unless it
reads a proof back for every adapter.
