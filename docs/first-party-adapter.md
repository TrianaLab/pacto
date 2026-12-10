# Provision with the first-party adapter

Under profile `platform`, the operator can run Pacto's own provider adapter for
Crossplane. A developer declares a configuration reference to an accepted
offering and the values its parameters allow, per environment. The revision
running in an environment then gets its resource created, updated and finally
deleted through a gated delivery Operation of type `provision`: infrastructure
only through offerings, every change planned and checked before it applies.

The adapter is one implementation of the two seams any adapter uses, signed
intents from the registry and signed reports to the Evidence Server. See
[Write an adapter](provision-infrastructure.md#write-an-adapter) for the seams
and [Provision infrastructure through contracts](provision-infrastructure.md)
for the request itself.

## Turn it on

The operator runs the adapter as its own Deployment, with its own
ServiceAccount and signing key, when all of these hold:

- the chart runs `profile: platform` and `crossplane.adapter.enabled` is left `true`;
- the cluster serves `apiextensions.crossplane.io/v1`;
- the [Evidence Server](integrations/kubernetes/evidence-server.md#under-profile-platform)
  runs;
- the delivery recorder runs and has published its identity.

The `Provisioner` row of Detected providers on Data sources,
`pacto fleet providers` and `pacto_fleet_status.providers` says whether the
adapter runs and why. With the Evidence Server off, the row and every
Resources status nobody reported on name the Evidence Server's reason.

The adapter writes only the XRs and Claims of installed XRDs. Its ClusterRole
aggregates the per-XRD aggregate-to-edit ClusterRoles Crossplane creates; the
chart README lists every rule under Privileges. The operator writes the trust
entry that lets the adapter's key report `ResourceProvisioned` about the
repositories in `crossplane.adapter.providerRepositories` (the installation
registry by default), and mounts it into the Evidence Server with
`--trust-managed`.

## Read the plan

The promoter raises one Operation, named `<stage>-provision-<10 hex>`, on the
Stage of the consumer in that environment whenever the revision running there
asks for a change. It reads the running revision from the Stage's pointer when
Pacto delivers the service, else from the Pacto target labelled with the
environment, whoever deploys it. Plan it yourself with:

```bash
pacto delivery plan --type provision --stage invoices-staging -n team-billing
```

```text
type:      provision  invoices sha256:7c1e... (0.3.0) in staging
provision: delete  PostgreSQLInstance team-billing/invoices-database-staging-1f2e3d4c  offering postgresql class small  stateful (deletionPolicy Orphan)
gates:     pacto.provisionTarget Pass; pacto.offering Pass; pacto.parameters Pass; pacto.impact Pass; pacto.destructive Unknown (DestructiveNeedsPerson)
predicted: Held
```

Each line names the action, the kind the adapter last reported (or "set by
the provider's adapter" before its first report), the resource, the offering
and its class. `pacto_delivery_operation_plan` returns the same plan, and the
dashboard folds it under **Provisioning** in the plan panel. Every promote
also previews the provisioning it would cause.

| Gate | Passes when | Code when it fails |
|---|---|---|
| `pacto.provisionTarget` | The revision to provision is the one running in the environment; a sandbox instance runs outside production and expires within 24 hours | `ProvisionNotRunning`, `SandboxInProduction` |
| `pacto.offering` | The reference or the consumer's `pacto.lock` pins a digest, and the offering is declared, accepted, in the dependency's range and meets what the dependency requires | `OfferingNotAccepted`, `ProviderCannotSatisfy` |
| `pacto.parameters` | Every value is inside the offering's parameters | `ParameterOutOfRange` and the other parameter codes, for a tiered or an untiered offering |
| `pacto.impact` | No other consumer's current report names the resource; a delete or replace also needs a current report of the resource itself | none: it asks the other consumer's owners |
| `pacto.destructive` | No change deletes, replaces or shrinks a stateful resource | `DestructiveNeedsPerson` (Unknown) |

A gate that cannot tell reads Unknown and asks a person. A destructive change
or a production environment always asks a person, at any autonomy level.
Production is a rung that ends the installation ladder, or any environment
whose name has a `prod` or `production` part, such as `eu-prod`. With no ladder to read, or in an environment the
ladder does not name, any environment other than development, staging or a temporary one asks a person too. A
refused provision is kept as a signed `provision-refusal/v1` record, listed by
`pacto delivery refusals`, `pacto_delivery_refusals` and the refused list on
the dashboard's Publish page, each with its code and a `Next:` command.

## Approve and apply

An approved provision Operation plans again before it concludes; a different
plan or a gate that no longer passes stops it. It then concludes `Succeeded`
with verification `Unverified`: the recorder pushed a signed provision intent,
and the change is handed off, not yet reported. The adapter verifies the
intent with the recorder's provision-scoped key and applies it:

- it creates only objects that do not exist yet, and updates or deletes only
  objects that carry its labels for this exact use and its field manager
  `pacto-crossplane-adapter`;
- it writes nothing an Argo CD, Flux, Helm or other manager owns, and reports
  `Insufficient` with that manager instead;
- it refuses an intent older than the one that last wrote the object.

The Resources section then shows the signed phase it reported and the
consumption line reads "not reported by crossplane-adapter", since the adapter
reports no usage.

A composition can say more through two status conventions the adapter reads
into its report: `status.expiresAt` (RFC 3339) says when the resource stops
being usable unless renewed, such as a certificate's end of validity, and a
condition of the composition's own that is `False` beside a `False` `Ready`
says why, reported as `<reason>: <message>`. An expiry within 14 days raises
`PROVISIONING_EXPIRING`, and a resource that is not ready with such a reason,
such as `Composed` `False` with `SecurityPolicyNotServed`,
`PROVISIONING_NOT_READY` naming it. A resource Crossplane is only creating
reports no reason.

## Delete a resource

Publishing never deletes anything. A delete is planned only when the revision
running in an environment no longer uses the offering, or when the environment
is retired, and it always waits for a person. A retiring environment keeps its
Stage until that delete is decided. A stateful resource keeps its
data: the adapter deletes its XR with an orphaning delete, so the composed
resources stay. A legacy Claim of a stateful offering cannot keep them, so
the adapter refuses that delete and asks you to delete it in Crossplane.
Uninstalling the adapter or Pacto deletes no resource.

A resource someone deletes outside Pacto, for example with `kubectl delete`,
reads `Deleting` with the reason `the resource no longer exists on the
cluster` after the adapter's next tick, even when the adapter was down when
it happened. See
[Resources deleted outside Pacto](provider-reports.md#resources-deleted-outside-pacto).

## Check conformance

After a resource reads Ready, the adapter compares the values it was asked for
with the spec it observes and reports the paths that differ, never their
values. A difference raises `PROVISIONING_NONCONFORMANT` in the provisioning
attention category and shows under the status on the Resources section.

## Adopt a wrapped workload

A workload that ran before Pacto, such as a Helm release or a group of plain
Kubernetes objects, can become an offering that renders what runs today. Its
composition renders a Helm `Release` or one `Object` per manifest with
`managementPolicies: ["Observe"]`, so adopting it changes nothing that runs.

The adapter compares what the composition would apply with what the provider
observed. A difference stays observe-only and the adapter's report lists the
paths, never the values, which raises `WrapWouldChangeWorkload` in the
provisioning attention. Once the render matches on three reads in a row, the
report says `ready-to-manage`.

The switch to managed is a planned `provision` update with `wrap: manage`. It
passes the same gates and approval floor as any other update, so a production
environment waits for a person. The adapter checks the render once more,
annotates the composite and the composition moves each resource to
`["Observe", "Create", "Update", "LateInitialize"]`. No policy lists `Delete`
and the adapter deletes a wrapped composite with an orphaning delete, so the
workload outlives its offering (`deletionPolicy: Orphan`).

### Adopt a wrapped Helm release

provider-helm reports no values, and an observe-only `Release` reads synced
whatever they are. Its report says `values-unobservable` and never
`ready-to-manage`. Its paths are where the values the wrap renders differ from
the ones the draft captured from what ran: evidence from when the draft was
made. With no such path, the plan offers the switch to managed as unknown
(`WrapValuesUnobservable`): a person confirms that the release runs these
values and approves. With a path, the plan does not offer the switch, and the
hold names the way forward: capture the draft again from what runs now, or
edit the wrap's values to match. The switch is then offered for a person.

## Replace it

Set `crossplane.adapter.enabled=false` to remove the Deployment. Every XR and
the adapter's key and state stay. Another adapter takes over by reading the
`provision-intent/v1` records on the stream `provisions/<cluster uid>` of the
records repository and reporting with its own scoped key. It must report
[resources deleted outside Pacto](provider-reports.md#resources-deleted-outside-pacto).
The provider-adapter
conformance fixture in `tests/provideradapter` checks an adapter against both
seams. The Evidence Server and the adapter ship in the same release: an older
Evidence Server refuses the `usageNotReported` and `mismatches` fields.
