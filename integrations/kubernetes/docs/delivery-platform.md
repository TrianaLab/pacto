# Delivery reference: platform mode

<!-- TODO(494-rebase): 511-S9 renames profile idp to platform; write profile: platform (and its values) here once it lands. -->

This page covers what the promoter creates under `profile: idp`, on top of the
placement and Stages in
[Delivery reference: environments](delivery-environments.md).

Under `profile: idp` with Flux (`idp.flux.install`), a service no applier runs
yet gets, in each placed environment, an `OCIRepository` and a Kustomization
or HelmRelease named `<service>-<environment>`. They are created suspended,
and the pointer has no `spec.ref`, so nothing applies before a person.

The first promote waits for a person, and its question starts with the
placement, such as "deploy payments to namespace staging?". Approving it
confirms the placement under that person's name, creates the
`<service>-deployer` ServiceAccount with a RoleBinding to the chart's
`pacto-operator-delivery-deployer` ClusterRole, which holds only namespaced
workload kinds, and unsuspends the objects. Flux then applies every version as
that account. An agent's approval confirms nothing, and a declared placement
needs no confirmation.

## Trusted root on created pointers

With `delivery.publishers.trustedRoot` set, every `OCIRepository` Pacto
creates verifies signatures against it through
`spec.verify.trustedRootSecretRef`. The promoter copies the root into a Secret
`pacto-trusted-root` (key `trusted_root.json`) in each namespace it creates a
pointer in. No ClusterRole names Secrets, so list those namespaces in
`delivery.publishers.trustedRootNamespaces`: each gets a Role and RoleBinding
for that one Secret. In a namespace not listed, the promoter creates no
pointer and its reason names the namespace to add. Only the promoter or
break-glass writes that Secret. On every pass
the promoter puts back a root that differs from the configured one, and a
`pacto-trusted-root` it did not create stops it from creating a pointer in
that namespace. The Secret stays until the last pointer Pacto created in the
namespace is retired.

To rotate the root, run `helm upgrade` with the new
`--set-file delivery.publishers.trustedRoot=<file>`. On its next pass the
promoter updates `pacto-trusted-root` in each namespace, and Flux verifies the
next version against the new root. Check it with
`kubectl get secret pacto-trusted-root -n <namespace>`. Setting the root on an
existing install adds `trustedRootSecretRef` to the pointers Pacto created,
and removing it clears the reference. Keep a namespace in
`trustedRootNamespaces` until its last pointer is retired, so the promoter can
delete the copy.

The `verify.secretRef` Secret of a pointer you label yourself stays the
namespace's responsibility. Rotate a public key in place in that Secret: a
change to `spec.verify` itself needs break-glass (see
[What only break-glass may change](delivery-setup.md#what-only-break-glass-may-change)).

## Namespaces

With `delivery.environments.createNamespaces=true` in platform mode, the promoter
creates a missing namespace at once for a declared or observed placement. Any
other waits until a person runs
`pacto delivery ladder confirm --create-namespaces`, which signs the list of
candidates that person may read. Pacto labels the namespaces it creates and
deletes one only on `helm uninstall` with
`delivery.uninstall.deleteNamespaces=true`, and only when its private state
records it ([Leave Pacto delivery](delivery-operations.md#leave-pacto-delivery)). `profile: hardened`
refuses the value.
