---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

Delivery is out of Alpha: the docs, the chart description, `pacto --help` and
the MCP instructions no longer label it Alpha, and `pkg/deliveryrecord`, the
signed record format followers verify, is now covered by semantic versioning.
A new page, Leave Pacto delivery, says what stays after `helm uninstall`, how
to point Flux or Argo CD at a version yourself and how to keep Flux verifying
signatures (`spec.verify` with `trustedRootSecretRef` for a private Sigstore).

A promote into a production Stage now runs the `pacto.readiness` gate. A
declared readiness at or above `minScore` that has not expired passes. A lower
or expired one fails with `READINESS_BELOW_MINIMUM` and names the missing or
expired claims, and a readiness that cannot be read is Unknown with
`READINESS_UNKNOWN` and `GATE_UNVERIFIED` and waits for a person. A Stage is
production when its environment is `production` or `prod`, the last rung of
the installation ladder or the end of its service's chain. A hand-written
automatic production Stage whose service declares no readiness now asks a
person. Raising a production Stage to an automatic level needs a passing
readiness too.

Once every Stage Pacto created for a service has earned it, the promoter
opens one `autonomy-ramp` operation: one inbox item and one approval set
`approval.always: false` on the service's non-production Stages, and
production keeps asking a person. The promoter checks it again before it
applies. Records of an `autonomy-ramp` need core release C or later to read:
an older CLI or follower refuses them.

The promoter renews the heartbeat Lease `pacto-delivery` and writes the Stage
condition `DeliveryPaused` (`RegistryUnreachable`, `WatchFailed`). When it is
down or cannot reach the registry or a watch, `pacto delivery status`, MCP and
the dashboard show the Stage as `paused` with an `asOf`, because what they show
may be stale. A promoter that is down moves nothing. When the cluster serves another tool's promoter CRD
(`fingerprints.promoters`), delivery only gates and writes nothing.

`helm uninstall` runs a pre-delete hook that waits `delivery.uninstall.wait`
(default `2m`) for the recorder, releases the record finalizers and logs the
operations it could not record. The namespaces Pacto created are kept unless
`delivery.uninstall.deleteNamespaces=true`, and then only those its private
state records are deleted.
