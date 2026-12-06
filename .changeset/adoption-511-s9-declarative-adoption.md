---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A platform team that runs Argo CD or Flux adopts Pacto one application at a
time, with declarations it commits next to the application and that removing
reverts. The chart profile `observe` installs Pacto read-only: get, list and
watch plus the reviews that persist nothing, the managed dashboard's
ClusterRole rendered by the chart, no delivery, node agent or created
namespace, and no reconcile of Pacto objects. It refuses `platform` and every value
that writes outside the release namespace. `pacto fleet overview`,
`pacto_fleet_overview` and a first-value card on My work name the first risks
(undeclared calls, dependencies outside their range, services with no owner)
with up to three real services each, or unknown with the reason.

`pacto.trianalab.io/gate: impact` on an Application, Kustomization or
HelmRelease, or the chart values `adoption.gate.selector` and
`adoption.gate.namespaceSelector`, declare the impact gate. The operator
publishes the declared objects and their verdicts in a signed adoptions
statement on `cluster-<uid>-adoptions`, beside the target snapshot, whose body
is unchanged. `pacto impact --gate-of` and the Argo CD plugin's
`PACTO_GATE_SCOPE=declared` judge only declared Applications, and judge as
before whenever the statement cannot be verified as complete and fresh. A
plugin image from core 4.6 or earlier ignores `PACTO_GATE_SCOPE` and keeps
gating every Application; `declared` needs this release's plugin image. On
Flux, `adoption.flux.gate` holds a declared object with `spec.suspend` and the
`pacto.trianalab.io/held` annotation while its impact reads blocked. On Argo
CD, when an Application's gate changes, the operator sets
`argocd.argoproj.io/refresh: hard` on the live object once per gate value;
with `registry` set its ClusterRole gains `patch` on Applications, narrowed by
an admission policy to that annotation and its own
`pacto.trianalab.io/gate-refreshed` mark.

`pacto.trianalab.io/delivery: oci` raises an `adopt` Operation that switches
the application's source to its signed deploy bundle after one person
approves, with Argo CD or Flux still applying; removing it raises a `release`
that restores the recorded Git source the same way. Both operation types are
raised only by the promoter, need a person whatever the Stage's autonomy, and
bind the source switch in the intent digest. Every promote, rollback, adopt
and release plan carries an objects diff. The delivery admission policies gain
narrow promoter exceptions for exactly these writes: on Argo CD only the
source fields and the `apply-ref` label of a declared Application, on Flux
only `sourceRef`, `chartRef`, the path and the pointer OCIRepository; a person
or agent adding `apply-ref` with an `oci://` source is still refused. The
delivery RBAC gains `patch` on Kustomizations and HelmReleases and `create`
and `delete` on OCIRepositories whenever Flux delivery is on. Thirteen refusal
codes join the catalog for adoption, among them `SourceOwnedByParent` (with the patch to
commit in the parent), `ApplierOutsideStageNamespace`, `NoSignedBundle`,
`SourceURLHasCredentials` and `SourceNotAllowedByProject`, and
`SettingNeedsPerson` for settings.

`pacto block plan adoption/<app>` and `pacto_block_plan` with
`kind: adoption` preview the declaration and the plan it produces and change
nothing; `pacto block plan settings` and `pacto block publish settings` plan
and sign Pacto's own settings, which the operator applies and, when Argo CD
or Flux applies Pacto's release, return as code instead. The `pacto adopt`
and `pacto settings` commands and the `pacto_adopt_plan` and
`pacto_settings_*` tools were never released and are replaced by the block
family. New guides: From GitOps to OCIOps, Pacto with Argo CD, Pacto with Flux
and Change Pacto's settings.

The platform map holds several named ladders over one set of environments.
`pacto block publish ladder` signs it to `<registry>/pacto-ladder` and
`pacto block publish policy` signs each gate to `<registry>/pacto-gates`.
Only a person publishes either. The promoter verifies the newest map and
promotes each service along its own ladder. The first rule that matches
picks it, in the order origin, domain, team, label, default; with none, a map
with one ladder uses it, then the ladder `default`. The chart ladder only
seeds the installation until a map is published. A step holds at most one gate of each type (GateAlreadyOnStep),
the same answer from the CLI, MCP and the dashboard.

`pacto block publish placement/<name>` signs where an environment runs to
`<registry>/pacto-placements`, and the promoter of the named cluster places
every service of that environment in its namespace. The platform map's
`limits.ingressClassName` must name an IngressClass the target cluster
serves, and its `maxLifetime` caps how long a temporary environment runs.
