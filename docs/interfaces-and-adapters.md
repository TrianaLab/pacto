# Interfaces and adapters

A canonical interface publishes a closed core that every implementation
honours. An adapter implements one interface on one platform, and an
offering binds adapters per environment in its `producers.yaml`
([Producers](producers.md#an-offering-that-implements-an-interface)).

## How a provision picks the offering

A configuration can reference the interface instead of an offering. The
provision then reads the platform map: the offering named under the
environment's `interfaces` serves it, at its newest published version.
An environment with no offering for the interface fails with
`InterfaceNotServed`, and an offering of another interface or major fails
with `AdapterInterfaceMismatch`. The provision intent renders the offering
digest the approved plan names, even after a newer version is published.

The promoter reads the platform map it verifies and each offering's newest
release at `<registry>/<offering>`. `pacto delivery plan --detected` reads
the same map and offerings under the registry the operator advertises, so
its plan predicts the promoter's. Without `--detected` the configuration
stays unknown and the plan asks a person.

## How a provision picks the adapter

A provision records the adapter bound for the Stage's environment and class
in the change's `adapter` and `adapterDigest`, and its `class` becomes that
adapter's Composition, or its `default` Composition when the interface has
no class. The rendered values keep the consumer's extensions for that
adapter and add the platform values the binding sets there. The change
lists the consumer's other extension keys in `droppedExtensions`, so a
reviewer sees what this environment renders without.

The workload reads the XR's own connection Secret, the one the platform's
Composition writes. When the adapter's `outputs.keyMap` renames a key, such
as `user` from the platform's `username`, the connection patch reads each
key by name: an env var per canonical key through
`valueFrom.secretKeyRef`, and a volume named like the Secret whose `items`
put each platform key at its canonical path. Pacto writes no Secret of its
own.

The offering gate runs the conformance kit's static leg again and requires
a proof signed by an identity the trust policy lists with
`attests: [adapter]`. A missing, untrusted, stale or self-attested proof is
`AdapterNotConformant`. A proof Pacto could not read asks a person.

The offering plan applies the same rule before a binding is published: it
refuses to bind an adapter, or to move to an interface digest, while the
adapter has no current proof against that core. A proof attested only by
the adapter's own publisher needs a person to sign the binding.

## Rebinding and migration

A rebinding applies to new resources. An existing resource keeps the
adapter digest it was provisioned with: the change that moves it lists
`adapter` in its fields, is destructive and waits for a person's approval.
The provision intent refuses a revision that renders through another
adapter than the approved one.
