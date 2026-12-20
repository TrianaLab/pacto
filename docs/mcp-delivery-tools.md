# MCP publish and delivery tools

This page lists the tools `pacto mcp --publish` and `pacto mcp --delivery`
serve. The [MCP reference](mcp-reference.md) covers the other modes, how they
combine and the tool-call log.

## The publish server

`--publish` adds `pacto_publish_plan` (what publishing would write and which
checks refuse it, without writing) and `pacto_publish` (publishes the version
the same way `pacto publish` does, with this process's registry credentials,
always to a new tag) beside the authoring tools and `pacto_capabilities`,
which reports the `publish` mode with `writes` true. It runs over stdio
only. Both tools take `path` and `revision`; for a contract with no publish
section they also take `image`, `registry`, `sign_key` and
`no_transparency_log`, the flags of the same name on `pacto publish`.

## The delivery server

`--delivery` serves the delivery tools over the cluster your kubeconfig
points at: `pacto_delivery_status`, `pacto_delivery_operation_types`, `pacto_delivery_candidates`,
`pacto_delivery_operation_plan`, `pacto_delivery_get`, `pacto_delivery_explain`,
`pacto_delivery_history`, `pacto_delivery_blame`, `pacto_delivery_logs`, `pacto_delivery_undo_plan`,
`pacto_delivery_record_get`, `pacto_delivery_record_verify` and
`pacto_delivery_lifecycle` for everyone, plus
`pacto_delivery_operation_propose` and `pacto_delivery_cancel` only when the
cluster says the caller is an agent. Delivery mode has no approve tool on any
server: agents read approval records with `pacto_delivery_record_get` and
`pacto_delivery_record_verify`, and a person approves with
`pacto delivery approve` or the dashboard. Over stdio the two record tools
also take `ref`, a record reference (`<repository>:<tag>` or
`<repository>@<digest>`) read with your own registry credentials and no
kubeconfig, in place of `namespace`, `stage` and `record`; the HTTP server
has no `ref`. Over HTTP the server needs
[token exchange](integrations/kubernetes/delivery-agents.md#agents-over-the-network).

## The delivery read tools

Seven read tools answer what the dashboard's delivery views show, with the
route's own parameters and answer: `pacto_delivery_caller`,
`pacto_delivery_inbox`, `pacto_delivery_environments`,
`pacto_delivery_autonomy`, `pacto_delivery_published`,
`pacto_delivery_refusals` and `pacto_delivery_trust`. `pacto_delivery_trust`
answers which publishers each service accepts: the installation's rule or
signed policy, the signers a person pinned, the signers waiting for a person
and the newest verdicts, each naming its source
([which publishers Pacto accepts](integrations/kubernetes/delivery-security.md#which-publishers-pacto-accepts)). They run the dashboard's route code in the server
with the caller's identity, so the API server decides what each caller reads.
With `--fleet` they also follow the caller's fleet view, and the fleet
`--namespace` limits them to one namespace, as on the dashboard. A list answer
carries `asOf` and `completeness`. It covers the namespaces the caller may list
Stages in; namespaces outside the caller's permissions are left out without
being named. `unreadable` names a namespace that refused the list, and without
`--fleet` the inbox names `owners` there, since no owner is known and every
Stage is shown as the caller's.

### Delivery in other clusters

When the server reads more than one kubeconfig context, or a hub's approved
members, the inbox and environments answers read every one of those clusters
the caller may see. A member is read from the Stage records it signs.
Each item carries its `cluster`, `listing.clusters` says how completely each
cluster was read and `listing.hiddenClusters` counts the clusters the caller
may not see, never naming one. An item of another cluster is `readOnly`, with
`next`, the command that acts in its own cluster. Pass that `cluster` to
`pacto_delivery_get`, `pacto_delivery_explain`, `pacto_delivery_history`,
`pacto_delivery_blame`, `pacto_delivery_record_get` or
`pacto_delivery_undo_plan` to read one Stage or change there. A history walk
(no `stage`) reads the server's own cluster only.

## Provision plans

`pacto_delivery_operation_plan` and `pacto_delivery_operation_propose` take
`type: delivery.pacto.trianalab.io/provision`: the plan's `provision` lists the
resource changes the revision running on the Stage asks of its offerings, and
`pacto_delivery_refusals` lists refused provisions under `provision`, each
with its codes and `next`. A `Succeeded` provision means its signed intent was
recorded and handed to the provider's adapter; Resources shows what the
adapter reported. See [Provision with the first-party adapter](first-party-adapter.md).

## Plans over a hub's members

On a hub, `pacto_delivery_operation_plan` takes `service`, `environment` and
a `sha256:` digest in `to` in place of `namespace` and `stage`, and optionally
`members`. Its `members` answer is the placement over the hub's members (from
a signed placement rule, confirmed by a person's signed request or only the
environments they take requests for), each member's state with `asOf` and
completeness, and `next`, the command a person runs to sign the requests.
Only a person signs a member request: `pacto_delivery_operation_propose`
refuses member mode with `MemberRequestNeedsPerson` and that command.
`pacto_delivery_refusals` lists the requests members refused, or whose promote
their gates rejected, as rows with `check: member` and the member's name. See
[Deliver through a member](integrations/kubernetes/delivery-members.md#deliver-through-a-member).

## Candidates, plans and history

`pacto_delivery_candidates` lists the versions a Stage may take, with their
digests. The `to` input of plan and propose takes a version (`3.0.0`), a tag or
a digest; a version or a tag must name exactly one of those candidates, or the
tool refuses it and says why. A plan's `next` says what proposing it leads
to, as [plan, propose and approve](integrations/kubernetes/delivery-operations.md)
describes, and `pacto_delivery_get` repeats it while an operation is held.
Propose with the plan's intent digest and the same `reason` and `on_behalf_of`: the digest binds them,
and `PlanStale` names the one that differs when it can tell.

- `on_behalf_of` on plan and propose: the person an agent acts for, as the
  Kubernetes username the cluster authenticates them as, asserted and never
  verified. An agent must name one when it proposes, never itself,
  a service account, a system user or the promoter, and that person may not approve the
  change ([agents](integrations/kubernetes/delivery-agents.md#an-agent-names-the-person-it-acts-for)).
  Planning needs none.
- `correlation_id` on plan and propose: a ticket or incident id of at most 128
  printable ASCII characters, kept with the change and its record. The
  automatic rollback, freeze and step-down the promoter raises after the
  change inherit it. It does not change the intent digest.
- `cause_verdict` on plan and propose: a verdict you cite as the cause. The
  intent digest binds it, so a changed cause makes the plan stale.

`pacto_delivery_history` takes `since` and `until` (an RFC 3339 time or a
duration such as `2h`), `cause`, `correlation_id` and, without a `stage`,
`service` and `domain`. Each line carries `impact`, the `pacto.impact`
verdict its record signed, and the answer's `revisions` map each artifact
digest to its revision key. `at` (same time forms, without `since`, `until`,
`cause` or `correlation_id`) answers which revision each Stage ran at that
time instead, with each Stage `known`, `partial` or `unknown`.
`pacto_delivery_blame` adds the digest's `revision`. `pacto_delivery_history`,
`pacto_delivery_blame` and `pacto_delivery_undo_plan` take `cluster`, a
cluster id as the inbox names it, to read one Stage or change of another
cluster, reviewed for the caller there. Every revision key on
these tools is derived from the contract's digest and name, not checked
against a fleet.
[Status, progress and lifecycle](integrations/kubernetes/delivery-status.md)
covers the status, lifecycle and record tools.
