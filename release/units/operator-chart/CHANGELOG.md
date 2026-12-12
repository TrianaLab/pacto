# @pacto/operator-chart

## 7.0.0

### Minor Changes

- 106769d: Every admission refusal of a write outside a block names `WrittenOutsideBlock`, and the new `block-composite-writes` policy holds a composite of any group the Crossplane provider adapter labelled `pacto.trianalab.io/block` to the same writers, in any namespace. A Stage block sets the `startLevel` it declares when it creates the Stage; over a Stage that already runs the start level stays as it started, the rest of the block still applies and the promoter names the autonomy operation that moves the level.
  
  Migration: a Stage written by hand keeps running, places nothing and is no longer edited by hand (only break-glass may). Plan it as a block from a context that reaches the cluster (`pacto block plan stage/<name>`), copy the uid the `STAGE_HAND_WRITTEN` note names into `adopts` and publish it; the promoter then owns it. A script that wrote Pacto resources or adapter composites directly does it from a published service version or offering instead, or under break-glass.
- 106769d: Every object the installation reconciles from OCI is guarded by admission (`WrittenOutsideBlock`). `stage-writes` lets only the promoter write a Stage, through any served version (break-glass and `system:masters` aside); a Stage written by hand is adopted by a Stage block plan. The promoter owns every field of a Stage block's Stage, so a direct write to its gates, approval or deadlines is put back; on a Stage it creates from a placement it puts back the fields the placement derives and keeps the approval the autonomy ramp lifts. `pacto-writes` lets only what applies a published service version (the GitOps controllers, Flux's helm-controller, the `<service>-deployer` identity), the operator and break-glass write a Pacto resource, and refuses `spec.contractRef.inline` unless `delivery.admissionPolicies.allowInlineContracts` is set. `composite-writes` lets only the Crossplane provider adapter, Crossplane core and the promoter write a composite of the Pacto catalog group, such as a PactoInstallation, and `block-composite-writes` does the same for a composite of any other group the adapter labelled `pacto.trianalab.io/block`, in any namespace. A Stage block no longer published retires its Stage, `helm uninstall` deletes the Stages blocks created, and deleting or retiring a Stage block with an open operation on its Stage is refused with `BlockInUse`. A `--set`-only plan of the platform map publishes the map it produced.
- 106769d: A service's Kubernetes bindings live in its service block. `set_bindings` (on `pacto_edit`, `pacto_block_plan` with kind `service` and `edit`, and `pacto block plan service/<name> --set set_bindings=...`) writes the bundle's `bindings.yaml`: the Service, the workload, each interface's Service port and the ConfigMap or Secret behind each configuration. `pacto check` refuses one that binds what the contract does not declare (`BINDINGS_INVALID`). For a service with no deploy artifact, the promoter writes the Pacto resource of each environment it is placed in from those bindings, against the accepted version, and removes it when the bindings or the placement go; it creates no Stage for such a service. Admission lets the promoter write only the Pacto resources it labels `managed-by=pacto`, never take over a hand-written one, and a hand edit of one it wrote is refused `WrittenOutsideBlock`. The `kubectl apply` path in "Bind your first contract" is gone.
- 106769d: A Stage is a building block. `pacto block plan stage/<name>` (and `pacto_block_plan`, `POST /api/block/plan`) takes the Stage's namespace and spec, or one gate set over the newest declaration such as `--set spec.gates.vulnerabilities.minSeverity=critical`; a person publishes it, signed, to `<registry>/pacto-stages`, and an agent writes a draft. The promoter applies the newest declaration of each Stage block, labelled with the block and its version: it creates the Stage, applies newer declarations over it and deletes it on a person's delete. A Stage written by hand stays as it is unless the document's `adopts` names its uid, which the plan says (`STAGE_HAND_WRITTEN`, or `STAGE_UNREAD` when it cannot read the cluster). The platform map's gates gain the type `vulnerability` (`minSeverity`, `maxScanAge`), judged as a Stage's `gates.vulnerabilities` is, so the vulnerability gate can sit on a ladder step or on one Stage. The chart's `blocks.publishers[].kinds` takes `stage`.
  
  Under profile platform, a Stage block named `<service>-<environment>` whose `applyRef` names that same applier gets its Flux objects from the promoter, derived from the accepted deploy artifact and created suspended; the first promote unsuspends them and the block's retirement deletes them.
- 21f959b: A cluster that already runs an OpenTelemetry Collector, Tempo or Jaeger now
  gives the operational graph observed calls between services with no chart
  value. The operator detects each backend, plus a Datadog Agent, from the pods
  and Services it already reads. The dashboard reads the calls of the last 15
  minutes from Jaeger's `/api/dependencies` and from the service graph that
  Tempo's metrics-generator or the Collector's `servicegraph` connector writes to
  Prometheus, all read-only. For a Collector with no Prometheus, the dashboard
  receives OTLP/HTTP JSON traces on port 4318 (`--otlp-receiver`, set by the
  operator), keeps no span, serves nothing else there and turns off while
  another source proves complete coverage. The chart adds a NetworkPolicy that
  admits 4318 from pods in the cluster only. Receiver calls never corroborate a
  declared dependency and never clear a gate. Each backend is one Detected
  providers row with its own status, the reason it is partial and the Collector
  configuration to fix it. Pacto reads no Datadog Secret and holds no Datadog
  client.
- 37afd43: Pending agent drafts stay bounded and publish from the dashboard whatever their kind.
  
  - A repository keeps at most 50 pending drafts per author besides the 500 in all; past either, `pacto_block_plan` answers `NotAllowed` with the next step.
  - An expired, published or withdrawn draft stops counting at once. The registry deletes its tags where it allows DELETE, and a listing reads only the drafts that expire from today on, so it stays bounded on a registry that keeps every tag.
  - The chart's `dashboard.declare.draftsTTL` sets how long a draft stays pending in the cluster (default `168h`, at most `744h`).
  - `POST /api/block/drafts/plan` plans a pending draft of any kind for the person, with the ticket of their signing login, and `POST /api/block/drafts/publish` publishes it as `pacto block publish --pending` does, signed by their fresh login on a shared dashboard.
  - `pacto block drafts --withdraw` records the identity the apiserver names, never the local user name.
  - `pacto_block_drafts` has its row in the budget table, 20 drafts a page.
- afb8709: The Evidence Server accepts signed evidence for every immutable revision
  published under a registry prefix, set with `pacto evidence serve
  --subject-prefix` or the chart value `evidence.registry.subjectPrefixes`,
  including revisions published after install, with no Helm edit and no
  restart. Refs must still be `@sha256` digests, exact subjects keep working and
  the trust config still narrows each key. The server records each subject in
  the `<prefix>pacto-evidence` repository, so a restart loses nothing. Where the
  registry serves the OCI Referrers API evidence stays a referrer of the
  revision; on GHCR and CNCF distribution each record is a write-once tag in
  `<prefix>pacto-evidence`, so a `ResourceProvisioned` report reads `Ready`
  there too. The server never writes the shared `sha256-<digest>` referrers tag.
- fad8b63: Under `profile: platform`, infrastructure in a namespace Pacto manages (labelled `delivery.pacto.trianalab.io/managed-by=pacto`) comes only through offerings. The chart renders the ValidatingAdmissionPolicy `<fullname>-offering-only` and its binding: a create, or an update that changes `spec` or a `crossplane.io/` annotation, of any namespaced kind the Crossplane adapter's ServiceAccount may create there (today the claims and namespaced XRs of installed XRDs) is refused with the new refusal code `NamespaceNotOwned` and its next step, unless the adapter, a ServiceAccount in the Crossplane namespace or break-glass writes it. A second policy, `<fullname>-offering-only-label`, lets only the promoter or break-glass change the managed label on a namespace. The guard is on by default under profile platform (`platform.namespaceGuard.enabled`) and needs `crossplane.adapter.enabled` and a known Crossplane namespace: the release namespace with `platform.crossplane.install`, else the new `platform.namespaceGuard.crossplaneNamespace`, which has no default. It never renders under profile default or hardened, and turning it off or uninstalling Pacto removes the policies and bindings and leaves every resource in place. A new `Namespace guard` row in `pacto fleet providers`, `pacto_fleet_status.providers` and Detected providers on Data sources reads `on` only while the operator reads a binding that denies and a policy that fails closed (new flags `--idp-namespace-guard` and `--idp-namespace-guard-binding`; the operator gains `get` by name on that policy and binding). The trusted root now reaches pointers that already run: on every pass the promoter keeps `pacto-trusted-root` at the configured root in each namespace and adds `spec.verify.trustedRootSecretRef` to each pointer it created that still verifies; removing `delivery.publishers.trustedRoot` removes the reference and deletes its copies, and a break-glass drop of `spec.verify` stays final. The promoter may set or remove only that one reference, the `trusted-root` policy renders whenever the promoter creates pointers and lets only the promoter or break-glass write a `pacto-trusted-root` Secret that carries the managed label or sits in a namespace Pacto manages, and the promoter writes it only as type `Opaque` with the one key `trusted_root.json`. The per-namespace `<fullname>-trusted-root` Role keeps `get` and `delete` on that Secret after the root is removed. No contract schema field changes.
- fad8b63: Declare environments as offerings that produce a cluster. A 2.6 contract names the offering behind a preview with `environments[].offering`, and the chart builds ladder rungs from `delivery.environments.offerings`. `pacto block plan environment-offering/<name>` (and `pacto_block_plan` with kind `environment-offering`) plans the environment as one provision Operation with the offering pinned, its closed parameters and targets checked and a person asked for production, unlisted targets and every delete that is not a declared expiry. A target's ProviderConfig must exist with federated identity (`ProviderConfigMissing`, `StaticCredentialsRefused`, `TargetNotAllowed`), an offering is accepted only with the cluster interface (`ClusterInterfaceMissing`) and a non-expiry delete waits for a person (`EnvironmentDeleteNeedsPerson`). Once the produced cluster reports Ready it joins the hub as a member with no manual step, deliveries into it wait until it is ready and it retires when `expires` passes. `pacto ci --publish --environment <name>` (the GitHub Action's `environment` input) publishes a pull request into any declared environment. The fleet reads environments as entities on every surface, the dashboard shows them with their offering's targets, and the starter catalog gains a vcluster environment offering. Pacto writes only claims and never holds a cloud credential.
- fad8b63: Each release now publishes a starter catalog, a new release unit `starter-catalog` at `ghcr.io/trianalab/pacto/starter-catalog`, signed keyless like the external catalog, with every entry signed under `ghcr.io/trianalab/pacto/catalog/`. It holds the offerings `postgresql`, `bucket`, `queue`, `http-route` (served by Envoy Gateway), `certificate` (its validity tunable with `durationDays`, default 90, and `renewBeforeDays` kept below it), `oidc-auth`, `dns-record` and `vcluster`, each with its Crossplane Configuration package, and the golden paths `http-postgres` and `worker-queue`. Every offering schema is closed and tiered and lists its classes as an enum. A published entry version never changes: a pull request that changes one without a new version fails.
  
  `pacto block plan offering --start catalog[:<ref>] --registry <registry>` plans copying a signed catalog into your registry, and `pacto block publish --plan` copies it. The catalog's signature is checked first, against the Pacto release workflow or `--trust-publisher`, `--trust-issuer` or `--trust-key`, and its version must equal the tag named. Each entry is copied by digest with its signatures, never over a repository that holds a tag; golden paths that reference other entries are pointed at your copies and signed by you. Copied offerings are ordinary bundles: discovered, accepted and provisioned like your own. `pacto fleet offerings` gains a `PUBLISHER` column, and the dashboard's Offerings list shows the publisher under each offering name.
  
  Offering schemas gain four keywords: `x-pacto-allowed` closes a field against an installation list (`domains`, `issuers` or `identity-providers`), `x-pacto-dependency` makes a field name another configuration of the same consumer that provides an offering, `x-pacto-below` keeps a numeric field below a sibling, each read with its default when unset, and `x-pacto-refusal` gives a `then` subschema its own refusal code. The refusal catalog gains `HostNotAllowed`, `IssuerNotAllowed`, `IdentityProviderNotAllowed`, `PublicRouteWithoutTLS` and `ParameterNotBelow`, plus `DefaultOutOfRange`, `SchemaTooLarge` and `OfferingRefNotPinned`, and the notes `ALLOWED_LIST_UNCHECKED`, `DEPENDENCY_OFFERING_UNCHECKED` and `SECRET_VALUE_UNCHECKED` (a Secret reference on a field whose value is constrained), which never pass. `pacto validate` and `pacto_check` now refuse an offering whose schema is open (`OfferingSchemaOpen`), nests deeper than 32 schemas or declares more than 256 properties (`SchemaTooLarge`) or has a default outside its own field (`DefaultOutOfRange`), and a value written inline for a sensitive field (`ParameterSensitive`). An offering reference without a digest is `OfferingRefNotPinned`: an error with the new `--profile platform` flag of `pacto validate` and `pacto block check` and a warning otherwise; the provision gate holds such a change for a person. The consume snippet pins the digest and writes a Secret reference for a sensitive field, and a sensitive field set to `{secretKeyRef: {name, key}}` passes the check. A node carries more than one coded rule through an `allOf` of `if`/`then` members. The provision gate checks the allowed lists of the installation each environment targets and refuses a host another service already holds. A golden path whose signature is unknown or unverified holds the create for a person with `BlockSignatureUnverified`.
  
  Provisioning evidence gains two optional fields, `expiresAt` and `reason`, sent with `pacto evidence provisioned --expires-at` and `--reason`; a resource that expires within 14 days raises `PROVISIONING_EXPIRING`, a warning that becomes an error once past. An Evidence Server older than this release refuses the two fields, and a fleet older than this release reads such a report as Unknown, so upgrade the Evidence Server and the fleet with the adapter. A current `Requested` or `Provisioning` report with a reason raises `PROVISIONING_NOT_READY` naming it, a warning, in the fleet, the CLI, MCP and the dashboard. The first-party adapter fills them from an XR's `status.expiresAt` and, when `Ready` is `False`, a `False` condition of the composition's own as `<reason>: <message>` (such as `Composed` `False` with `SecurityPolicyNotServed`), or the `Ready` message of a resource that also reads `Synced` `False`, and resolves an XRD's offering from the annotation `pacto.trianalab.io/offering` before its kind, as the inferred offering mapper does.
  
  Services created from a golden path with `pacto init --from` or `pacto block plan golden-path` start with the golden path's readiness claims as required checks, `not-done` until their owner adds evidence. `pacto block get <kind>/<name> --registry <registry> --setup <provider>` prints the setup steps a block ships for `aws`, `gcp`, `azure` or `generic`.
  
  The operator chart gains, under profile platform and off by default, `platform.gateway.install` (Envoy Gateway and the GatewayClasses `pacto` and `pacto-internal`), `platform.certManager.install` and `platform.externalDNS.install`, each installed through Flux from a chart pinned by digest by the ServiceAccount `<fullname>-idp-installer`, plus the allowed lists `platform.allowed.domains`, `platform.allowed.issuers` and `platform.allowed.identityProviders`, which the operator advertises, the promoter's provision gate checks and the chart renders into the ConfigMap `<fullname>-idp-allowed`, and `platform.member.*`, the operator chart a vcluster environment installs. The operator gains RBAC for OCIRepositories, HelmReleases and EnvoyProxies in the release namespace and for the two GatewayClasses only. No contract schema field changes.
- fad8b63: An offering field can close against a fourth installation list, `x-pacto-allowed: models`, set through the chart value `platform.allowed.models` (the operator and the promoter take `--allowed-models`). The model starter closes its `class` with it, so each environment allows only the models its installation lists; the provision gate refuses any other with `ClassNotOffered` and the model Compositions check the same list again. The cache starter now installs the official Valkey Helm chart, pinned by OCI digest, through Flux, and ships setup steps and an agent prompt for it.
- fad8b63: A restore is now a governed delivery operation, `delivery.pacto.trianalab.io/restore`. It brings back the backup of one configuration, at a snapshot or a point in time, into the namespace the backup came from or a new namespace a person names. Plan and propose it with `pacto delivery plan|propose --type restore --configuration --snapshot|--point-in-time --target-namespace`, or with the `restore_*` fields of `pacto_delivery_operation_plan` and `pacto_delivery_operation_propose`. The new `pacto.restore` gate refuses any other namespace, or a restore the offering does not offer, with `RestoreNotAllowed`, a new refusal code. A restore that replaces objects lists them and waits for a person (`DestructiveNeedsPerson`), and a target Pacto cannot read is Unknown, never a pass. The promoter records a signed intent for the adapter, as it does for a provision, and the Crossplane adapter writes it on the claim as `spec.restore` and keeps it on later updates. Offerings list what they restore under `x-pacto-restore`. The starter `backup` composition restores a Velero backup with a namespace mapping, and the `postgresql` compositions create a new database beside the running one: a CloudNativePG recovery to `recoveryTarget.targetTime` or a named Backup, or an RDS restore to a point in time or from a snapshot.
- afb8709: `pacto export backstage --index <registry>/pacto-index` writes Backstage
  entities for every service the organization index lists, offline: it pulls
  each newest entry's bundle by digest with the same provenance and owner checks
  as `--oci`, and reads the inferred contracts those bundles name under
  `<registry>/pacto-inferred`. Add `--target-snapshot` for the inferred services
  the clusters published. `pacto fleet`, `pacto mcp` and
  `pacto reconcile` read `--index` the same way, up to 2000 services; scripts
  that passed `--index` to them and want the old behaviour drop it or pass
  `--index none`. `pacto impact` and `pacto ci` keep reading only consumers from
  it, so the index alone never clears a gate.
  
  `pacto dashboard --index` (`PACTO_DASHBOARD_INDEX`) serves the same entities at
  `/api/backstage/entities`. The operator-managed dashboard reads
  `<registry>/pacto-index` when `registry` is set; opt out with
  `dashboard.index: none`. On a private registry it needs a pull credential in
  `dashboard.ociSecrets`, or the route answers 503. A missing index on a
  long-running dashboard reads empty until it has once listed entries, then
  partial.
  
  Backstage entities carry three new annotations: `pacto.trianalab.io/source`,
  `pacto.trianalab.io/workload` and `pacto.trianalab.io/inferred-contract`.
- afb8709: Pacto reads the owners, systems and component dependencies a Backstage catalog
  already holds. `--backstage-url` on `pacto fleet`, `pacto impact`,
  `pacto mcp --fleet`, `pacto export backstage` and `pacto dashboard`
  (`PACTO_DASHBOARD_BACKSTAGE_URL`) names the catalog, and the reader token comes
  only from `PACTO_BACKSTAGE_TOKEN`. Each value is inferred, with its source,
  entity and read time: it never fills `owner` or the business domain, never
  becomes an owner claim, never clears a gate and never changes an impact
  verdict. The `backstage-catalog` source is advisory, so an unreachable or
  capped catalog shows as its own state and never makes an answer partial or
  blocks the Backstage export. Entities Pacto exported are never read back.
  
  Fleet answers and `pacto_fleet_get` carry the new keys `inferredOwner` and
  `inferredBusinessDomain`, the dashboard detail carries `ownership.inferred`
  and `inferredBusinessDomain`, and `ownerProvenance` reads `inferred` when no
  other owner exists. A name that matches several services raises
  `SERVICE_FACT_AMBIGUOUS`. `pacto export backstage` writes the inferred owner
  and domain only to the `pacto.trianalab.io/inferred-owner` and
  `pacto.trianalab.io/inferred-business-domain` annotations, with their
  `-source` annotations, and keeps `spec.owner: unknown`.
  
  The chart adds `dashboard.backstage.url` and `dashboard.backstage.tokenSecret`
  (the operator flags `--dashboard-backstage-url`,
  `--dashboard-backstage-token-secret` and `--dashboard-backstage-token-key`).
  Every dashboard user sees the owners, systems and dependencies the reader
  token can read, so give it catalog read on the entities every dashboard user
  may see. Detection proposes an in-cluster Backstage on port 7007, and with no
  URL set the dashboard reads it without a token.
- 37afd43: The platform map is the one store of the ladders. The chart value `delivery.environments.ladder` only seeds an installation: until a person publishes a platform map the promoter follows it and offers it, as `seed` in the `pacto-delivery-environments` view, as the first map to sign with `pacto block plan ladder --values`. Once a map is published, the view's declared ladder, the readiness gate and every production check read the map alone, and the published policy's `productionEnvironments` no longer adds the chart ladder's last rung.
- 37afd43: With no installation `vulnerabilities.scanMaxAge`, the `pacto.vulnerabilities` gate compares a Stage's `maxScanAge` against the 168h default, so a Stage never loosens past it. The operator advertises `vulnerabilities.scanMaxAge` in its detected ConfigMap (`--vulnerability-scan-max-age`), and `pacto fleet affected`, `pacto_fleet_affected` and `GET /api/fleet/affected` apply it when a query names no scan age; every answer names the age it applied in `maxScanAge`.
- 37afd43: The `pacto.vulnerabilities` gate reads installation defaults from the new chart values `vulnerabilities.severityThreshold` (`critical`, `high`, `medium` or `low`, default `critical`) and `vulnerabilities.scanMaxAge` (a Go duration, default `168h`), published in the delivery policy so the promoter, the CLI, MCP and the dashboard plan alike. A Stage's `gates.vulnerabilities.minSeverity` and `maxScanAge` are now optional overrides that apply only where they are stricter: a looser value is ignored and named in the verdict, whose citation names the `minSeverity` and `maxScanAge` it applied. Changing the defaults needs a person (`SettingNeedsPerson`).
- fad8b63: `delivery.environments.provision` (default `true`) turns off, under profile platform, the provision operations the promoter raises for environments declared on an offering. The vcluster compositions set it to `false` in the member they produce, so the member never provisions its own environment and never supersedes the hub's provisioning report with one of its own.
- 106769d: A person's retire of an environment created with `lifetime: temporary` now also deletes its namespace `pacto-env-<environment>`, which Pacto created, once the adapter reports the composite deleting. That removes the volume claims the vcluster compositions retain (`retentionPolicy: Retain`). Before the person approves, the plan names the namespace and the volume claims in it, or says they could not be read, and keeps the change destructive; a provision change that deletes a namespace carries `deletesNamespace: true`. The promoter deletes only the namespace whose UID its private state records, and a namespace still terminating ten minutes after its delete is reported on every pass as a `NamespaceNotRetired` Warning event. An expiry, and a retire of an environment created `persistent` or with no lifetime, never delete the namespace. Where the promoter provisions environments, the operator chart grants it `delete` on namespaces and `list` on persistent volume claims, and the new `<release>-delivery-promoter-namespace-delete` ValidatingAdmissionPolicy refuses any namespace delete by the promoter but one named `pacto-env-*` and labelled `delivery.pacto.trianalab.io/managed-by=pacto` (`ControllerOutOfBounds`).

### Patch Changes

- fad8b63: The `pacto.contract` and `pacto.runtime` verify gates now read the workloads the operator's linker evaluated with no Pacto, so a service delivered with no Pacto object gets a verdict instead of staying Unknown. The promoter reads the `linked.json` key of the operator's detection ConfigMap (new flag `--linked-configmap`, set by the chart, which grants `get` on that one ConfigMap) only when the linker's field manager owns it and it is no older than three link cycles, and counts only workloads linked by image digest: a link by annotation names a contract but does not prove the running image is the published one, so it never verifies.
- afb8709: Pacto finds golden paths and offerings in the registry they are published to.
  `pacto fleet`, `pacto mcp`, `pacto export` and `pacto stats` take
  `--discover <registry>[/<path>]` (repeatable), and `pacto dashboard --registry`
  and the operator-managed dashboard (the chart's `registry`) discover under the
  installation registry. Pacto lists `<registry>/pacto-index` first, then
  `_catalog` under the path where the registry serves it, and keeps only
  templates and offerings whose name matches their repository. On a registry
  with no `_catalog`, such as GHCR, the answer is partial with
  `REGISTRY_LISTING_INDEX_ONLY`, so an unlisted path reads unknown, never absent.
  `pacto impact` and `pacto ci` ignore `--discover`.
  
  Bundles pushed from this release on carry an artifactType and a kind
  annotation, so new content gets a different manifest digest than an older
  Pacto would give it. Tags and digests already published never move:
  `pacto push`, `pacto publish`, the inferred-contract repair and the demo
  publisher treat the older digest of the same content as identical.
  
  The chart value `dashboard.repositories` and the operator flag
  `--dashboard-repositories` are deprecated and still read: set `registry`.
- fad8b63: The dashboard gets the installation's Sigstore trusted root (`declare.trustedRoot`, else `delivery.publishers.trustedRoot`) whenever one is set, also without `registry`, and verifies the registry signatures it shows with it, so it reads a signature as `pacto fleet --trusted-root` and the promoter do.
- afb8709: Your own tools can check the `extension` capabilities a contract declares. A trust-config key gains `allowedExtensionRefs` (`pacto.dev/evidence-trust/v1`), which grants a producer exact extension refs and makes the key extension-only with `allowedObservationKinds: [CapabilityObserved]`. The Evidence Server accepts a signed extension report, a `CapabilityObserved` set under `<contract repository>/<segment>/extension/<name>` about extensions the contract declares, evaluates it under the authenticated producer and lists it under `extensions` on the targets endpoint with the new schema `pacto.dev/evidence-source/v6`, written only when a report exists. The fleet shows each reported extension of a revision as covered, failing or unknown with its producer and `asOf`: reported absent makes the service NonCompliant with `CAPABILITY_ABSENT`, and a stale report or one about another revision reads Unknown. An extension with no report stays unverified and never counts against compliance. The revision page, `pacto fleet get` and the MCP fleet tools show the check. No contract field, `pactoVersion`, route, MCP tool, RBAC rule or CRD changes.
- fad8b63: The operator reads the installation's Sigstore trusted root (`declare.trustedRoot`, else `delivery.publishers.trustedRoot`) whenever its owner check has a rule, the declare block or `delivery.publishers.registry`, not only with a declare block. The member baseline then names `member-trusted-root`, so a member an environment offering produces verifies the publishers the hub does instead of rejecting every signer from a private Sigstore.

## 6.6.0

### Minor Changes

- ca50460: Detect what the cluster provides. On start and every 5 minutes the operator writes the registry most namespaces pull from, the cloud, a sign-in provider, an exposure controller with a `--set` line for the dashboard route, whether the Prometheus Operator is served and the node kernels with BTF likely, unlikely or unknown to one ConfigMap, `<release>-detected`, in its namespace. Nothing is turned on. The rows show as inferred under Data sources, in `helm upgrade` notes, in `pacto fleet status` and `pacto fleet providers` with `--detected`, in `pacto_fleet_status` with `pacto mcp --fleet --detected` and in `pacto dashboard` with `PACTO_DASHBOARD_DETECTED`. A missing or stale detection names itself and never makes an answer partial. The chart grants `nodes list` in the cluster-wide ClusterRole and lets the operator create that ConfigMap and get and patch only it. With `controller.watchNamespaces` the registry row is partial, cloud and nodes are unknown and no ClusterRole is added.

## 6.5.0

No changes in this release.

## 6.4.1

No changes in this release.

## 6.4.0

No changes in this release.

## 6.3.0

No changes in this release.

## 6.2.0

No changes in this release.

## 6.1.0

No changes in this release.

## 6.0.1

## 6.0.0

## 5.4.3

## 5.4.2

## 5.4.1

## 5.4.0

## 5.3.0

## 5.2.4

## 5.2.3

## 5.2.2

## 5.2.1

## 5.2.0

## 5.1.2

## 5.1.1

## 5.1.0

## 5.0.0

### Major Changes

- 045f11e: The Kubernetes integration moves into the monorepo — breaking for consumers.

  - The Go module path becomes `github.com/trianalab/pacto/integrations/kubernetes/v5`
    (was `github.com/trianalab/pacto-operator`).
  - It pins the published core module `github.com/trianalab/pacto/v3` at release
    time; the `go.work` workspace resolution is development-only.
  - The integration continues the operator `v4` line as `v5` (image + chart +
    module); public OCI/chart coordinates are preserved.
