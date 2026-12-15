# Access and security

Every person sees only what their Kubernetes RBAC lets them read, and every change passes checks on who made it.

The dashboard and its MCP endpoint answer with each caller's own RBAC.
Delivery admits a change only from a trusted publisher and through admission
policies that know who acts, and only a person sets a service owner.

How a person or an agent reaches the fleet:

```mermaid
flowchart LR
    %% caption: Every view and every action runs as the caller, filtered by the cluster's RBAC.
    accTitle: Who sees what
    accDescr: A person signs in to the dashboard and an agent sends a bearer token to MCP. Both ask the Kubernetes API, whose RBAC decides what each caller sees. The operator holds only the rights it needs.
    person(["Person"]):::actor -- "signs in" --> dash("Dashboard"):::core
    agent(["Agent"]):::agent -- "bearer token" --> mcp("MCP at /mcp"):::core
    dash -- "asks RBAC" --> api("Kubernetes API"):::cluster
    mcp --> api
    api --> views("Your views"):::service
    op("Operator rights"):::core --> api
```

- A shared dashboard shows nothing until you sign in.
- Each view follows your RBAC, and each action runs with your token, so the audit log names you.
- A hidden service is never named: answers say some services are hidden.
- The operator reads no Secret across the cluster and pushes to two repositories only.

<div class="pd-details" markdown>
<section data-for="person" data-kicker="People" markdown>

## A person

A shared dashboard shows only its sign-in screen, and every API endpoint and
`/metrics` answer `401` (`LoginRequired`) until you sign in. `pacto dashboard`
on loopback without sign-in acts as your kubeconfig user.

### Sessions {#sessions}

Tokens live in a server-side session behind an `HttpOnly`, `Secure` cookie,
and the refresh token renews the ID token. A session lasts
until `idleTimeout` (default `1h`) passes without a request or `maxAge`
(default `12h`) after sign-in. Some providers need `offline_access` in
`extraScopes` for refresh tokens. A restart signs everyone out.

</section>
<section data-for="person-to-dash" data-kicker="Sign in" markdown>

## Sign in

Sign in with your identity provider (OpenID Connect), paste a Kubernetes token
or open the sign-in link the install notes print:

```yaml
dashboard:
  auth:
    oidc:
      issuerURL: https://idp.example.com
      clientID: pacto-dashboard
      clientSecretRef: {name: dashboard-oidc, key: client-secret}
      redirectURL: https://pacto.example.com/auth/callback
      extraScopes: [offline_access]
    tokenSignIn:
      enabled: true
```

### Token sign-in {#token-sign-in}

Token sign-in is on by default. A ServiceAccount token minted with
`--audience pacto-dashboard` reads the fleet as that ServiceAccount and never
acts; one without the audience is refused with `TokenAudienceRequired`. Your
own token (OIDC, EKS, GKE) reads and acts as you. The install notes print a
10-minute sign-in link for the read-only `pacto-viewer`:

```bash
kubectl -n <namespace> port-forward svc/pacto-dashboard 3000:3000
TOKEN=$(kubectl -n <namespace> create token pacto-viewer --audience pacto-dashboard --duration 10m) && echo "http://127.0.0.1:3000/#token=$TOKEN"
```

A link with any other token is refused with `SignInLinkNeedsDashboardToken`.

</section>
<section data-for="dash" data-kicker="Dashboard" markdown>

## The dashboard

Every view follows the signed-in person's RBAC. Propose, approve, cancel, roll
back and unfreeze go to the API server with your own token, and the dashboard
offers an action only where your RBAC allows it. Approving a held change needs
your own identity ([approvals](delivery-setup.md#who-may-decide)).

### Without sign-in {#without-sign-in}

On loopback nothing is filtered. A shared dashboard without sign-in shows
everything its ServiceAccount reads to anyone who reaches it.

### Serve without sign-in {#serve-without-sign-in}

It starts only when you allow that: `pacto dashboard --allow-anonymous`, or
`dashboard.auth.tokenSignIn.enabled=false` with
`dashboard.auth.allowAnonymous=true`. The install notes then warn about it.

</section>
<section data-for="dash-to-api" data-kicker="RBAC" markdown>

## The dashboard asks your RBAC

You see a namespace's services, revisions, targets and evidence only if you
may list Pactos there, in every view and MCP fleet tool. An inferred service
also needs the right to list its workload kind. A service known only from a registry shows only to
people who may list Pactos in every namespace, or in the namespace of a Stage
that delivers it. A removed RoleBinding hides its
namespace within a minute.

### Match the API server's claim mapping {#match-the-api-servers-claim-mapping}

The API server decides who a token is. Set `usernameClaim`, `usernamePrefix`,
`groupsClaim` and `groupsPrefix` to the same values as its `claimMappings`.
To check, compare the dashboard header with `kubectl auth whoami`.

</section>
<section data-for="agent" data-kicker="Agents" markdown>

## An agent

An agent connects to the managed dashboard's MCP endpoint
([connect an agent](../../mcp-integration.md#connect-to-an-installed-pacto)).
Nobody approves over MCP.

</section>
<section data-for="agent-to-mcp" data-kicker="Bearer token" markdown>

## A bearer token on every request

Writes use the caller's own token, so admission records who acted; nothing is
impersonated.

</section>
<section data-for="mcp" data-kicker="MCP" markdown>

## MCP at /mcp {#mcp-at-mcp}

`dashboard.mcp.enabled` is on by default. `scope: namespace` has no managed
dashboard and so no `/mcp`.

| Token | The agent may |
|---|---|
| A person's own token (OIDC ID, EKS, GKE) | Read the fleet and delivery as the person |
| A ServiceAccount token for `pacto-dashboard` only | Read the fleet as that ServiceAccount's RBAC allows |
| A ServiceAccount token for `pacto-dashboard` and the cluster's audience | Also propose and cancel, as that ServiceAccount |
| A token from the dashboard's issuer, with `dashboard.mcp.exchangeAudience` | Act as the exchanged identity |

</section>
<section data-for="api" data-kicker="Kubernetes" markdown>

## The Kubernetes API

The API server answers every review, exactly as for `kubectl`. A dashboard
that reads several clusters reviews each person in each cluster
([several clusters](../../multi-cluster.md)).

</section>
<section data-for="views" data-kicker="What you see" markdown>

## Your views

### Metrics {#metrics}

The Metrics page reads run records from `dashboard.stats.registry`. Signed in,
you see the records of services in your view and coverage computed from your
view, with no history. Delivery-derived metrics need sign-in.

</section>
<section data-for="op" data-kicker="Least privilege" markdown>

## The operator's own rights

The operator reads a pull secret or a configuration Secret only in the release
namespace, the watched namespaces and each `controller.secretGrants` entry.
With `registry` set it pushes only to `<registry>/pacto-targets` and
`<registry>/pacto-inferred`. To watch a list of namespaces:

```bash
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set 'controller.watchNamespaces={payments,ledger}'
```

Every fleet answer is then `partial`. [RBAC](rbac.md) lists every rule.

The [change recorder](delivery-operations.md#change-recorder) pushes its
records to the same `<registry>/pacto-targets` with the same credential and
installation key. It adds no Role, ClusterRole or binding: it reads an object
back only with the reads the operator already holds, and its webhook
configuration always allows and fails open.

### What detection reads and writes {#what-detection-reads-and-writes}

| Rule | Where |
|---|---|
| `nodes` `list` | Cluster-wide ClusterRole only |
| `configmaps` `create`, plus `get` and `patch` on `<fullname>-detected` only | Release namespace Role |
| `deployments` `get` on `<fullname>` only | Release namespace Role |
| `validatingadmissionpolicies` and bindings `get` on `<fullname>-offering-only` only | Operator ClusterRole, with the namespace guard |

### The producer installer {#producer-installer}

Under `profile: platform`, with `registry` set and Crossplane's package API
served, the chart runs the [producer installer](../../contract-reference/index.md#install-a-producer)
under the ServiceAccount `<fullname>-producer-installer`. It alone writes
Crossplane packages, XRDs and Compositions, and it reads composite resources
to hold a Configuration update that drops a Composition one still names. Two
admission policies
bound it. `<fullname>-producer-installer-accepted` admits only labelled
objects, packages with dependency resolution off and packages the operator
saw verified for this cluster. `<fullname>-producer-installer-composed-access`
refuses any RBAC, admission, CRD, certificate signing, Namespace or
ServiceAccount object that Crossplane composes or that a provider Pacto
installed writes. `producers.installer.enabled=false` removes the Deployment
and keeps every package.

### Environment namespaces { #environment-namespaces }

Each environment Pacto provisions runs its cluster in its own namespace,
`pacto-env-<environment>`, which the promoter creates and deletes only on a
[temporary retire](delivery-setup.md#what-retires-and-what-orphans). Its admin kubeconfig
stays there, where Pacto reads no Secret. The composition's releases run as
`pacto-composition-installer`, which the promoter binds there to the
`<release>-composition-installer` ClusterRole, so no environment's installer
or vcluster reaches another's kubeconfig. Only Crossplane core and Pacto make
that account act; anyone else's release, Pod or token for it is refused with
`InstallerAccountRefused`, as is any write the one-writer rule below refuses.

| Namespace | Who writes | What only they write |
|---|---|---|
| `pacto-env-<environment>` | Crossplane core, Pacto, the installer, the vcluster it installs and `delivery.identities.breakGlassGroups` | Every Flux source, release, ConfigMap and Secret |
| Each of `platform.compositionInstaller.namespaces` (Cache and PactoInstallation composites) | The same writers; teams keep their own Flux objects | A release that runs as the installer, a composed object and a source named `pacto-installer-*` (the starter compositions use `pacto-installer-<name>-<chart>`). An installer release reads its chart from such a source and no `valuesFrom` or `postBuild.substituteFrom` |
| `pacto-environments` | The organization | The shared member Secrets. The chart refuses it in `controller.watchNamespaces`, `clusterInventory.secretNamespaces` and `platform.compositionInstaller.namespaces`, and an environment namespace in the first two |

[Troubleshooting](troubleshooting.md#a-composition-stays-unready-with-installeraccountrefused)
covers a composite the rule holds back.

</section>
</div>

Who may change what:

```mermaid
flowchart LR
    %% caption: A version, an operation and an owner change each meet their own check.
    accTitle: Who may change what
    accDescr: A CI pipeline signs a version that passes the publisher check. People and agents raise operations that admission policies check. Both reach a Stage. A declaration signer sets an owner only through the owner rule.
    ci("CI pipeline"):::external -- "signs a version" --> pubcheck{{"Publisher check"}}:::gate
    who(["People and agents"]):::actor -- "raise operations" --> admission{{"Admission policies"}}:::gate
    pubcheck --> stage[["Stage"]]:::stage
    admission --> stage
    signer(["Declaration signer"]):::actor -- "sets an owner" --> ownerrule{{"Owner rule"}}:::gate
    ownerrule --> owner("Service owner"):::service
    stage ~~~ signer
```

- A version joins a Stage only when a trusted CI identity signed it.
- Agents propose; only people approve, and every policy fails closed.
- Only a person who belongs to the current owner, or a default approver, sets an owner.

<div class="pd-details" markdown>
<section data-for="ci" data-kicker="Publisher" markdown>

## A CI pipeline

`pacto publish` signs each version keyless in CI.

</section>
<section data-for="ci-to-pubcheck" data-kicker="Signature" markdown>

## The version's signature

Unsigned, unreadable or unreachable is `unknown` and never passes.

</section>
<section data-for="pubcheck" data-kicker="Publishers" markdown>

## Which publishers Pacto accepts {#which-publishers-pacto-accepts}

A digest joins `status.published` only when its signer passes one check:

| Source | Accepts |
|---|---|
| `rule` | On `ghcr.io/<org>` a GitHub Actions workflow of `<org>`, on `registry.gitlab.com/<group>` a GitLab CI pipeline of `<group>`, on the default branch |
| `pin` | One CI identity a person confirmed for one service |
| `policy` | The rules of a signed delivery policy |

`pacto delivery trust <service>` and `pacto_delivery_trust` show the rule, the
pins and the newest verdicts.

### Confirm a new signer {#confirm-a-new-signer}

A CI identity no rule, pin or policy covers is a `new-signer`. The delivery
inbox asks whether it may publish the service; **Confirm identity** or
`pacto delivery approve -n <namespace> <operation>` answers. An agent never
decides, and confirming a signer marks no digest verified.

### The signed delivery policy {#the-signed-delivery-policy}

A security owner signs explicit publisher and signer rules with a
`role: policy` key of `delivery.publishers.policySigners`.
`delivery.publishers.policy` names it. Every pattern is anchored (`^...$`),
and a policy that never verified accepts only pinned signers. The same key
signs the placement policy (`delivery.pacto.trianalab.io/placement/v1`, tag
`placement`), whose first matching rule names a service's namespace in each
environment, such as `{service}-{environment}`.

</section>
<section data-for="who" data-kicker="Actors" markdown>

## People and agents

Admission sorts each identity into a class: the promoter, break-glass
(`delivery.identities.breakGlassGroups`), an agent (any other ServiceAccount)
or a person. A CI job under a ServiceAccount counts as an agent.

</section>
<section data-for="who-to-admission" data-kicker="Operations" markdown>

## Every change is an Operation

A person, a CI job and an agent each create an Operation, and the promoter
plans and checks it.

</section>
<section data-for="admission" data-kicker="Admission" markdown>

## Admission policies

| Policy | Checks |
|---|---|
| `operation` | The actor is the user who creates it; agents may not freeze or unfreeze |
| `approval` | The author is the user who creates it; agents and ServiceAccounts may not approve |
| `pointer` | Only the promoter or break-glass moves a labelled pointer's digest |
| `status` | Only the promoter writes a Stage's or an Operation's status |
| `stage-writes` | Only the promoter writes a Stage, from its [Stage block](delivery-setup.md#publish-a-stage) or a placement (`WrittenOutsideBlock`); break-glass and `system:masters` may too, and the GitOps controllers, the namespace controller, the garbage collector and the uninstall hook may only delete one |
| `pacto-writes` | Only what applies a published service version writes a Pacto resource: the GitOps controllers, Flux's helm-controller, a Pacto-created applier's `<service>-deployer` and the operator. An inline contract is refused unless `delivery.admissionPolicies.allowInlineContracts` is `true`, for development |
| `composite-writes`, `block-composite-writes` | Where the Crossplane provider adapter runs, only the adapter, Crossplane core, the promoter and break-glass write a composite of the Pacto catalog group, or one of any group the adapter labels `pacto.trianalab.io/block` (`WrittenOutsideBlock`). A GitOps tool delivers blocks, never the objects a block owns |

### When a policy is missing {#when-a-policy-is-missing}

If a policy is missing, fails open or is narrowed, the promoter holds every
operation and counts no approval. Without `--admission-policies` every Stage
shows `Unguarded`.

</section>
<section data-for="stage" data-kicker="Stage" markdown>

## A Stage

The policies match only objects with the `delivery.pacto.trianalab.io/apply-ref`
label. Close the rest with RBAC on workloads, Stages and pointers.

</section>
<section data-for="signer" data-kicker="Declarations" markdown>

## A declaration signer

### Sign declarations {#sign-declarations}

People declare an inferred service from the dashboard, signed with a second
OIDC client (`dashboard.auth.oidc.signClientID`) whose audience the API server
does not accept. Without it they save an unsigned draft that someone accepts
with `pacto block publish --from-draft`. With the push credential, each
`pacto_block_plan` an agent runs over `/mcp` waits in `<registry>/pacto-drafts`
(at most 50 per author and 500 in all) until a person signs it or
`dashboard.declare.draftsTTL` (`168h`, at most `744h`) expires it.

</section>
<section data-for="signer-to-ownerrule" data-kicker="Owner change" markdown>

## An owner change

A declaration that sets, changes or removes `service.owner` is checked before
anything is pushed.

</section>
<section data-for="ownerrule" data-kicker="Owner rule" markdown>

## The owner rule

The chart's `declare` block names default approvers and team members. An
agent never sets an owner.

| Code | Meaning |
|---|---|
| `OWNER_SIGNER_NOT_PERSON` | An agent, CI or workload signer never sets `service.owner` |
| `OWNER_SIGNER_NOT_ALLOWED` | The person is no member of the current owner and no default approver |
| `OWNER_POLICY_UNVERIFIED` | No verified owner policy was read |

### The OwnerVerified condition {#the-ownerverified-condition}

The operator judges a bundle that changes the owner and sets `OwnerVerified`
to `True` (`OwnerSignerAllowed`), `False` (`OwnerSignerNotPerson`,
`OwnerSignerNotAllowed`) or `Unknown` (`OwnerSignerUnverified`). On anything
but `True` the fleet ignores the owner.

</section>
<section data-for="owner" data-kicker="Owner" markdown>

## The service owner

### Attested owners {#attested-owners}

An owner read from CODEOWNERS or `catalog-info.yaml` becomes attested when the
bundle carries a verified signature of an accepted CI identity for the
record's commit. An attested owner routes reviews and never clears a gate; a
declared owner outranks it.

</section>
</div>

## Try it

Check who the dashboard sees you as, then compare it with the API server:

```bash
kubectl auth whoami
```

## Next

[Check what runs against each contract](../../runtime-conformance.md).
