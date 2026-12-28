# @pacto/k8s-module

## 7.0.0

### Major Changes

- e5f0efc: Graduate the Pacto CRDs to v1. All six CRDs (pactos, pactorevisions and noderuntimeobservations in pacto.trianalab.io; stages, operations and approvals in delivery.pacto.trianalab.io) store v1 and keep serving v1alpha1 with a deprecation warning until chart 8.0. On startup the operator and the delivery promoter rewrite every stored object as v1 and set the CRD's storedVersions to [v1], retrying until the new CRDs are served; the log line `storage migration: <crd> rewrote N objects as v1` reports it. On helm install and upgrade the chart refuses to render a CRD that drops a version the cluster still stores. The operator and the promoter need get on their CRDs and patch on their status, scoped by name. The Go module path is github.com/trianalab/pacto/integrations/kubernetes/v7; types live in api/v1 and api/delivery/v1. The CLI and dashboard default to v1 and read the version a cluster serves, so they keep working with chart 6; manifests that pacto init --delivery writes need chart 7. The pkg/delivery wire types are covered by semantic versioning. See MIGRATION.md.
- 6a39707: The core Go module path moves to `github.com/trianalab/pacto/v5`. Go importers require `github.com/trianalab/pacto/v5@v5.0.0` and rewrite their import paths, and `go install github.com/trianalab/pacto/v5/cmd/pacto@latest` installs the CLI. The operator module `github.com/trianalab/pacto/integrations/kubernetes/v7` requires core `v5.0.0`, and the Kubernetes integration supports Pacto core `>=5.0.0`.
  
  Core 5 also ships the breaking changes listed in this release: one building-block tool family (`pacto block` on the CLI and `pacto_block_*` over MCP) replaces `pacto declare`, `pacto accept`, `pacto tui`, `pacto_create`, `pacto_declare`, `pacto_accept` and `pacto_create_service`, with no alias. MIGRATION.md, "Core 5: one building-block tool family", has the command and tool maps and the import rewrite.

### Minor Changes

- 2967a70: No building block can carry a secret. The block kernel scans every file and value a block carries, with archives opened and SBOMs skipped, before a plan is accepted and again at publish: private keys, AWS, Google Cloud and Azure keys, GitHub, GitLab and Slack tokens, signed JWTs, bearer tokens, kubeconfig credentials, passwords in connection strings, `.env` lines with a secret-named key and high-entropy values on secret-named fields. A hit is refused with the new code `SecretInBlock`, which names the file, line, detector and a fingerprint of the value, never the value. `pacto block plan` and `publish`, `pacto push`, `pacto publish` and `pacto ci`, the `pacto_block_*` tools and the dashboard all go through it, and the same scan runs as suite check 15, so an import, a catalog copy and the starter catalog refuse such a block too (a kind's own check moves from 15 to 16). The operator refuses to apply a signed declaration, a contract bundle, an offering or an adapter that fails the scan. A false positive takes a person's exception in the block's `secret-exceptions.yaml` (file, fingerprint, a last day at most 30 days ahead and a reason): the plan lists `SecretInBlock` among the codes that need a person and an agent's publish is refused. An import, a catalog copy, the operator and the Crossplane adapter honour an exception only when a person the installation signer policy lets approve signed the block keyless; an agent, a key, no signature or no policy leaves the secret refused, and a signed declaration never carries one. The bundle file check that refused a URL carrying a credential with `ParameterSensitive` is now part of this scan.
  
  The OIDC adapter's conformance fixture sets its client Secret with `stringData`, so the starter catalog passes the scan as published.
- 06d0ce0: An open dashboard page learns of changes as they are published. `GET /api/live/stream` is a Server-Sent Events stream: each event names the snapshot's `asOf` and the services, revisions and targets that changed for the caller, split into `changed` (in place, such as a status update) and `structural` (appeared or disappeared), so the page rereads only those; a comment keeps an idle stream open, the server closes a stream after 15 minutes and serves at most 64 at once, and polling stays the fallback. Provisioning reports name the native objects a resource composed in `objects`, each with its kind, name, a hash of its spec and one condition: Gateway `Programmed`, HTTPRoute and GRPCRoute `Accepted` then `ResolvedRefs`, NetworkPolicy `Enforced`, Certificate and the claim `Ready`, DNSEndpoint `Synced`. The Crossplane adapter watches those kinds when the cluster serves them (a missing CRD is skipped), reports again as soon as a condition changes, and reads a NetworkPolicy as enforced only when it finds a Cilium or Calico DaemonSet, `Unknown` otherwise; its ClusterRole gains `get`, `list` and `watch` on those kinds and `get` by name on the `cilium` and `calico-node` DaemonSets.
- 06d0ce0: Default-deny NetworkPolicies follow the service's edges. On every pass the promoter updates a policy whose edge changed and deletes one whose edge is gone, never touching a NetworkPolicy it did not create. A service plan reads the platform map published under its registry, so its policies render where an environment denies by default. A provider, offering or adapter named by tag alone is never read, so a plan and the promoter render the same policies. The detection's Cilium network policy API reaches the plan's FQDN egress check, so an external dependency with no `cidrs` is the CNI's FQDN policy to allow there instead of `NoEgressTarget`. Observed calls carry the environment they ran in, so the would-be-denied preview counts a call only in its own environment, or in every one when that is unknown. Jobs and CronJobs get the pod labels too. The deployer and installer accounts and the trusted root Secret carry `pacto.trianalab.io/from`. The postgresql, cache and queue interfaces (1.1.0) set `interface.network`.
- 06d0ce0: An environment whose placement sets `limits.defaultDeny` allows only the traffic contracts declare. Its namespace denies all ingress and egress and keeps kube-dns, and each service renders its own half of every connection with one renderer the service plan and the promoter share: egress to each provider interface it requires, ingress on each interface's port for pods labelled `to.pacto.trianalab.io/<provider>-<interface>`, ingress from the shared gateway's pods per route, egress to the adapter endpoint of each data offering and to the `cidrs` of an external dependency. The promoter creates the policies beside a service's Flux objects and labels its pods through a HelmRelease postRenderer that leaves the Stage mediated. An environment the canvas creates (`origin: canvas`) denies by default. The plan refuses an observed call no contract declares with `WouldDenyObservedFlow` ("would be denied: web to orders"), a connection with no port with `NoPortForPolicy` and an external dependency with no `cidrs` with `NoEgressTarget`, and warns with `EgressUnenforceable` when egress cannot be narrowed. Every rendered object carries `pacto.trianalab.io/from`, the canvas node or edge it comes from. pactoVersion 2.6 gains `interface.network` and `dependencies[].cidrs`; adapters name `outputs.endpoint`, and the postgresql, cache, queue and bucket adapters (1.1.0) and offerings name theirs. An HTTP route to a grpc interface, or a gRPC route to any other, is refused with `RoutePortNotAnInterface`.
- 06d0ce0: A preview runs new services too: a service from scratch, a workload, an external system or a golden path previews as a prerelease of its first version, such as `1.0.0-preview.<id>`, with the preview's environment added through every start's draft. A preview's revision never counts as a block's head, its previous version or a declaration's baseline, so the reviewed plans publish afterwards with the same intent digests. Every other kind publishes first and a preview refuses it with `ArgumentInvalid`, naming the kind. The promoter offers a preview's revision only to a Stage of the preview's own environment, from its registry watch and from what Flux verified, and a discarded preview revision to no Stage.
- 106769d: A child Pacto installation's chart values come from its settings block. The provider adapter reads the newest settings declaration in the child's registry (`<registry>/pacto-settings`), verifies it under the parent's approver signers (`--approver-policy-configmap`, which the operator sets to `pacto-delivery-identities`) and writes it to the PactoInstallation's `spec.settings`. The `pacto-installation` and `pacto-helm` Compositions build the child's values from it, with the claim's `profile` and the parent's publisher rule filling only what it leaves out. A declaration no approver signed, or one where an agent set a sensitive key, refuses the change; a consumer value in `spec.settings` is dropped.
- 82fdd3a: A connection no longer collides with another: Pacto wires each key of a configuration's connection Secret into the workload as its own environment variable, named by the configuration and the key in upper snake case and joined by `_` (`database` and `uri` give `DATABASE_URI`, `cache` and `password` give `CACHE_PASSWORD`). The prefix is the configuration, which a contract names once, so two databases or two offerings that both give `password` never share a variable. The connection patch on a Kustomization Pacto created gives an `env` entry per key, read with `secretKeyRef`, and a pod volume per Secret; it no longer reads a Secret whole with `envFrom`. Each connection key in a provision plan carries the variable it lands in (`env`), and `pacto delivery plan` prints the same entries.
  
  The starter queue offering's natsJetstream adapter writes its connection as the Secret `<resource>-nats` (`NATS_URL`, `NATS_STREAM` and `NATS_SUBJECTS`) beside the ConfigMap of the same name and declares it, and the cache offering's valkey Secret also holds the server's `host` and `port`, so a worker or a service reads a queue and a cache under a Kustomization Pacto created.
  
  The http-postgres and worker-queue golden paths' skeletons in every language read exactly those variables: http-postgres serves `/healthz` (a database ping) and `PUT` and `GET /items/{id}` on PostgreSQL, and worker-queue consumes its JetStream stream, logs each payload and acknowledges it. Each skeleton ships a Dockerfile, which `pacto init` writes with no prompt when a publisher the trust config names signed the golden path; an unverified one still needs a person (or `--confirm-sensitive`).
  
  Migration: a workload that read a connection key by its bare name (`uri`, `password`, `AWS_ENDPOINT_URL`) reads it under its configuration's prefix (`DATABASE_URI`, `CACHE_PASSWORD`, `BACKUPS_AWS_ENDPOINT_URL`).
- 106769d: Every admission refusal of a write outside a block names `WrittenOutsideBlock`, and the new `block-composite-writes` policy holds a composite of any group the Crossplane provider adapter labelled `pacto.trianalab.io/block` to the same writers, in any namespace. A Stage block sets the `startLevel` it declares when it creates the Stage; over a Stage that already runs the start level stays as it started, the rest of the block still applies and the promoter names the autonomy operation that moves the level.
  
  Migration: a Stage written by hand keeps running, places nothing and is no longer edited by hand (only break-glass may). Plan it as a block from a context that reaches the cluster (`pacto block plan stage/<name>`), copy the uid the `STAGE_HAND_WRITTEN` note names into `adopts` and publish it; the promoter then owns it. A script that wrote Pacto resources or adapter composites directly does it from a published service version or offering instead, or under break-glass.
- 106769d: `pacto push` and `pacto publish` (and `pacto ci`'s publish) write through the block kernel: the service planner plans the folder's bundle and publishes that plan, and a folder that moved between the two is refused `PlanStale`. The commands and their flags are unchanged. A brand-new interface or adapter is planned with `--start scratch`: a new interface's plan writes its XRD from its core and its outputs, and the interface core check refuses one that disagrees (`InterfaceInvalid`). A placement plan names a placement policy pushed by hand at the tag `placement` (`PLACEMENT_HAND_WRITTEN`), and a placement whose `adopts` names that policy's digest adopts it into the block. The Crossplane provider adapter keeps a composite its block owns when Argo CD or Flux marks it: a GitOps tool delivers blocks, never the objects a block owns, and admission refuses its write with `WrittenOutsideBlock`.
  
  Migration: a placement policy pushed by hand keeps placing; plan a placement block from a context that reaches the hub, copy the digest the `PLACEMENT_HAND_WRITTEN` note names into `adopts` and publish it.
- 82fdd3a: The http-route and certificate offerings mark `host` tunable, so an environment file sets its own host over the contract's default, still closed against `platform.allowed.domains`; environments that share a cluster each serve a host of their own. The provision gate reads the host another service holds in the environment from that service's environment file. Every Gateway of GatewayClass `pacto` or `pacto-internal` shares one proxy, so a route of its own Gateway whose host, class and listener a route created before it already serves composes nothing and reads `Ready` False with the reason `HostClaimed`, naming that route. Under `platform.gateway.install` the operator also creates GatewayClass `pacto-models`, whose EnvoyProxy merges no Gateways, and the model offerings serve each model on it: Envoy AI Gateway injects its extproc sidecar only into a proxy that belongs to one Gateway.
- 82fdd3a: An identity provider behind a private certificate authority works with the oidc-auth envoyGateway adapter: each `platform.allowed.identityProviders` entry takes an optional `caConfigMapRef: {name, key}`, a ConfigMap in the release namespace holding the authority's PEM certificate (a CA is public, so never a Secret and never inline in the values). The composition copies it into the route's namespace and gives the SecurityPolicy's OIDC provider a Backend whose BackendTLSPolicy trusts it, so the gateway's proxy, not only the controller, trusts the provider for the token exchange; the chart turns on Envoy Gateway's Backend API when an entry names a CA, and lets Crossplane read that ConfigMap by name. A CA that cannot be read leaves the composite unready with `CertificateAuthorityUnread`.
- 82fdd3a: `pacto block test <adapter> --live` now runs under profile platform without break-glass. Each composite the live leg creates is in the live test scope: named `pacto-live-<class>`, labelled `pacto.trianalab.io/live-test` and `pacto.trianalab.io/expires` (an hour on) and annotated `pacto.trianalab.io/live-tester` with the username the cluster knows the caller by. The chart's composite-writes admission policy admits a Pacto catalog composite in that scope from a person in the new `crossplane.adapter.liveTestGroups` (`pacto:live-testers` by default), never a service account, a `system:` user or a member of `delivery.identities.agentGroups`; that person deletes only their own, nobody changes one and every other write stays `WrittenOutsideBlock`. Their RBAC still decides which composite kinds and namespaces they reach. The Crossplane provider adapter deletes a live test composite of the catalog at its expires or an hour after it was created, whichever comes first, so a run that stops halfway leaves nothing behind. `crossplane.adapter.liveTestGroups` widens who writes composites, so a settings declaration an agent signs that changes it is refused with `SettingNeedsPerson`.
- 82fdd3a: Under profile platform the operator chart gives the external-dns and Envoy Gateway it installs the settings a provider or an extension needs. `platform.externalDNS.env` and `platform.externalDNS.extraArgs` reach the external-dns container, so a provider that reads its environment or its flags (such as `coredns` with `ETCD_URLS`, or `rfc2136` with its host and zone) uses the packaged external-dns. An environment variable read from a Secret is a static credential and is refused, as are the flags the chart sets itself (provider, sources, domain filters, policy, registry and owner ID). `platform.gateway.rateLimit`, `platform.gateway.extensionManager` and `platform.gateway.extensionApis` become the rate limit, extension server and extension APIs of Envoy Gateway's configuration, so the model offering's Envoy AI Gateway adapter runs on the Envoy Gateway the chart installs; a change rolls the Envoy Gateway pod. The operator takes them as `--idp-gateway-values`. Each setting needs its install value, the schema closes each one to the upstream fields, and a settings block that sets `platform.gateway.extensionManager` needs a person: the extension server may rewrite every route. The dns-record and model adapters' setup steps show both.
- 106769d: Every object the installation reconciles from OCI is guarded by admission (`WrittenOutsideBlock`). `stage-writes` lets only the promoter write a Stage, through any served version (break-glass and `system:masters` aside); a Stage written by hand is adopted by a Stage block plan. The promoter owns every field of a Stage block's Stage, so a direct write to its gates, approval or deadlines is put back; on a Stage it creates from a placement it puts back the fields the placement derives and keeps the approval the autonomy ramp lifts. `pacto-writes` lets only what applies a published service version (the GitOps controllers, Flux's helm-controller, the `<service>-deployer` identity), the operator and break-glass write a Pacto resource, and refuses `spec.contractRef.inline` unless `delivery.admissionPolicies.allowInlineContracts` is set. `composite-writes` lets only the Crossplane provider adapter, Crossplane core and the promoter write a composite of the Pacto catalog group, such as a PactoInstallation, and `block-composite-writes` does the same for a composite of any other group the adapter labelled `pacto.trianalab.io/block`, in any namespace. A Stage block no longer published retires its Stage, `helm uninstall` deletes the Stages blocks created, and deleting or retiring a Stage block with an open operation on its Stage is refused with `BlockInUse`. A `--set`-only plan of the platform map publishes the map it produced.
- 106769d: A service's Kubernetes bindings live in its service block. `set_bindings` (on `pacto_edit`, `pacto_block_plan` with kind `service` and `edit`, and `pacto block plan service/<name> --set set_bindings=...`) writes the bundle's `bindings.yaml`: the Service, the workload, each interface's Service port and the ConfigMap or Secret behind each configuration. `pacto check` refuses one that binds what the contract does not declare (`BINDINGS_INVALID`). For a service with no deploy artifact, the promoter writes the Pacto resource of each environment it is placed in from those bindings, against the accepted version, and removes it when the bindings or the placement go; it creates no Stage for such a service. Admission lets the promoter write only the Pacto resources it labels `managed-by=pacto`, never take over a hand-written one, and a hand edit of one it wrote is refused `WrittenOutsideBlock`. The `kubectl apply` path in "Bind your first contract" is gone.
- 106769d: A Stage is a building block. `pacto block plan stage/<name>` (and `pacto_block_plan`, `POST /api/block/plan`) takes the Stage's namespace and spec, or one gate set over the newest declaration such as `--set spec.gates.vulnerabilities.minSeverity=critical`; a person publishes it, signed, to `<registry>/pacto-stages`, and an agent writes a draft. The promoter applies the newest declaration of each Stage block, labelled with the block and its version: it creates the Stage, applies newer declarations over it and deletes it on a person's delete. A Stage written by hand stays as it is unless the document's `adopts` names its uid, which the plan says (`STAGE_HAND_WRITTEN`, or `STAGE_UNREAD` when it cannot read the cluster). The platform map's gates gain the type `vulnerability` (`minSeverity`, `maxScanAge`), judged as a Stage's `gates.vulnerabilities` is, so the vulnerability gate can sit on a ladder step or on one Stage. The chart's `blocks.publishers[].kinds` takes `stage`.
  
  Under profile platform, a Stage block named `<service>-<environment>` whose `applyRef` names that same applier gets its Flux objects from the promoter, derived from the accepted deploy artifact and created suspended; the first promote unsuspends them and the block's retirement deletes them.
- 7434f23: A fresh install offers the starter catalog's canonical offerings. With `registry` set, the operator runs a Job once per Pacto version that runs the new `pacto block starter` from the dashboard image, signed with the installation key: it plans the catalog start of the offering kind and publishes that plan, keeps every offering the platform already published under the same name, and records "Pacto imported the starter catalog `<version>`" in `<registry>/pacto-starter-catalog`, which the Audit log reads. A rerun changes nothing. After an upgrade the newer catalog is stored as a pending draft by Pacto that a person publishes with `pacto block publish --pending`; it is never applied by itself. `pacto fleet offerings` lists the imported offerings with the publisher `Pacto starter catalog`. The chart adds `starterCatalog.import` (default `true`), `starterCatalog.ref` for a mirror and `starterCatalog.trustKey` for a mirror signed by your own key, and the operator's Role gains create, get and patch on Jobs in its namespace while the import is on. Profile observe imports nothing.
- 82fdd3a: A promote verifies its version only once the resources its revision asks the provider for are ready: after Flux applies the version, the verify window opens when every database, cache or other resource the revision creates or updates reads Ready in the signed provisioning reports (with no reports wired, when the adapter took the revision's provision). One that reads Failed fails the promote with `ProvisionFailed`, and one still not Ready after 30 minutes ends it `ProvisionTimeout`; a provision of the revision a person or a gate refused ends the wait, and the verify judges the version as it runs. An update counts the resource's report of any revision, as the resource serves the version while its change waits. Operations record the wait in `status.times.provisionDeadline` and when the window opened in `status.times.verifyStarted`. The checks run over the time since the window opened, so a version is no longer judged before the database it reads exists.
- 5587263: The managed dashboard's Audit log reads more repositories and keeps a signed index. The operator takes `--dashboard-audit-repositories` (comma-separated `<registry>/<path>`, no scheme or tag) and the chart value `dashboard.audit.repositories`, listing repositories such as block, settings and catalog repositories that the Audit log reads beside the dashboard's sources and the stats repository; a repository it cannot read shows as Unknown, never as empty. With a registry and a dashboard, the operator ensures a key in a Secret of its own (`<deployment>-audit-index-key`) that the dashboard signs its Audit log index checkpoints with, kept in `<registry>/pacto-audit-index`, so the dashboard never holds the installation key; the operator's Role covers that Secret. Without a registry or a dashboard the dashboard rebuilds its index on every start.
- f60acbe: Every cluster Pacto manages, the hub and each member, records the writes made outside a plan. The operator chart installs the change recorder, a second, record-only `ValidatingWebhookConfiguration` that always allows, fails open (`failurePolicy: Ignore`) and answers within two seconds. It is sent every write on every resource except events, leases, token and access reviews, the system namespaces, cluster machinery and Pacto's own controllers. Each write becomes a record signed with the cluster's installation key in `<registry>/pacto-targets`: who wrote (a known agent reads as `<agent> for <person>`), the kind, name, operation and changed field paths, when, the environment and cluster, and `attempted` then `applied` once the recorder reads the change back. A bounded queue keeps admission instant; a full queue or an unreachable registry is counted and said in the Audit log. The admission policies that refuse writes are unchanged. `changeRecorder.enabled` turns it off; a namespace-scoped install renders none.
  
  A temporary environment's retire now deletes its namespace only once the composite is gone and Flux has uninstalled the member release, waiting up to ten minutes and saying what it waits for, so the virtual cluster's Service outlives the uninstall that dials it.
- fad8b63: Pacto lists the source repositories that publish contracts, from the repository and ref a verified CI certificate attests or the repository a `pacto.inferred.yaml` names, each with what calls Pacto in its CI (`old` for the retired pacto-actions, with the move to `trianalab/pacto@v5` as its next step, `workflow`, `none` or `unknown`), its last CI plan with ref and time, its services and owners and its publish history. `pacto fleet repositories`, `pacto_fleet_entities` with `kind: repository` and `GET /api/fleet/entities?kinds=repository` answer the same list, filtered by `caller`, `plan` and `no_ci`; `pacto fleet explain --kind repository` says why. A declared service whose repository has no verified CI publish raises a `REPOSITORY_NO_CI` attention item in the new `adoption` category, and declared services no source names a repository for make the answer partial with `REPOSITORY_UNKNOWN_FOR_SERVICES`. The dashboard shows repositories as a lens of Services, a figure on Data sources, a block on My work and a repository page. Owners opt in to SVG badges at `/badge/<service>/<metric>.svg` (`ci-plan`, `match`, `completeness`) with `pacto dashboard --badges`, `PACTO_DASHBOARD_BADGES` or the chart value `dashboard.badges`; a badge says `checked`, `blocked` or `unknown`, never green when unknown, and a service that is missing, hidden or not opted in gets the same `404`. Run records gain an optional `ref` (`--stats-context ref`) and the fleet's bundle signature a `signerRef`. The run-record format is experimental: a Pacto release that predates `ref` reads a record that carries it as malformed. No contract field, `pactoVersion` or CRD changes.
- 21f959b: A workload whose running image a published bundle records, or which carries pacto.trianalab.io/contract, is evaluated with no Pacto. The operator links it to the published contract, judges it with the same evaluation a Pacto resource gets and writes the result to the `linked.json` key of its `<release>-detected` ConfigMap and to the signed target snapshot. `pacto fleet --detected`, the dashboard and the MCP fleet tools read each linked workload as a target of its contract revision with a `link`, and hand its inferred twin over to the declared service; the `Replacement.link` enum gains `observed`. A hand-written Pacto resource still wins, ambiguous matches link nothing and a digest several release versions record links to the newest with `LINK_VERSION_AMBIGUOUS`, which `pacto impact` reads as unverified. No Helm value, RBAC rule, CRD or contract field changes.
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
- 37afd43: Agents plan every block kind over the shared HTTP MCP, as drafts that wait for a person.
  
  - Over the dashboard's `/mcp` and `pacto mcp --transport http`, `pacto_block_plan` plans every kind (a service and the offerings it uses, provision parameters, an environment offering, a golden-path upgrade, the platform map, gates, agent access, placements, producers and cluster members) against what the registry publishes, in the caller's view of the fleet, reading a cluster only with the caller's own credential. Each answer is a draft: `draft` names the caller as its author, actor class agent, says it waits for a person and how they accept it, and `change` is what `pacto block publish --plan` reads from the saved answer. Nothing over HTTP publishes or approves it. A start that reads the server's folders or another registry (`import`, `catalog`) answers `ExecuteNeedsStdio`; a block or published subject outside the caller's view is `NotFound`.
  - Offering and golden-path plans read the platform map the installation publishes, so an environment's offerings are judged instead of answering `AVAILABILITY_UNCHECKED` for want of a map. An environment the map lists no offerings for stays unknown.
  - A local dashboard plans with the installation `--detected` names, so an environment offering at scope namespace answers `EnvironmentNeedsPlatform` there as on the CLI and MCP.
  - The chart adds the read-only `pacto-operator-delivery-planner` ClusterRole (list on Pactos and the Flux objects that place them). Bind it cluster-wide to the agents and people who plan, so an agent's plan lists every consumer a person's does.
- 37afd43: Pending agent drafts stay bounded and publish from the dashboard whatever their kind.
  
  - A repository keeps at most 50 pending drafts per author besides the 500 in all; past either, `pacto_block_plan` answers `NotAllowed` with the next step.
  - An expired, published or withdrawn draft stops counting at once. The registry deletes its tags where it allows DELETE, and a listing reads only the drafts that expire from today on, so it stays bounded on a registry that keeps every tag.
  - The chart's `dashboard.declare.draftsTTL` sets how long a draft stays pending in the cluster (default `168h`, at most `744h`).
  - `POST /api/block/drafts/plan` plans a pending draft of any kind for the person, with the ticket of their signing login, and `POST /api/block/drafts/publish` publishes it as `pacto block publish --pending` does, signed by their fresh login on a shared dashboard.
  - `pacto block drafts --withdraw` records the identity the apiserver names, never the local user name.
  - `pacto_block_drafts` has its row in the budget table, 20 drafts a page.
- 21f959b: Choose an installation profile with one chart value: `scope: namespace` installs without cluster-wide roles, managed dashboard, node agent or created namespaces, `profile: platform` turns on probing, metrics observation and Pacto delivery, and `pacto_capabilities` and `/api/capabilities` report how the installation runs.
- 21f959b: The operator-managed dashboard now serves MCP to AI agents at `/mcp` by default, an upgrade with `--reuse-values` included, in the same process and behind the same Service with its sign-in; set `dashboard.mcp.enabled=false` to turn it off, and `profile: hardened` has no managed dashboard and so no endpoint. New chart values `dashboard.mcp.enabled`, `dashboard.mcp.url` and `dashboard.mcp.exchangeAudience`, operator flags `--dashboard-mcp`, `--dashboard-mcp-url` and `--dashboard-mcp-exchange-audience`, and `pacto dashboard --mcp`, `--mcp-url` and `--mcp-exchange-audience`. The install notes print an MCP client snippet with a `pacto-viewer` token. A ServiceAccount token minted for `pacto-dashboard` reads the fleet only and `pacto_capabilities` says so with a hint; one also minted for the cluster's audience proposes and cancels delivery operations as that ServiceAccount; a person's own token reads as them; with an exchange audience an issuer token is exchanged. Nobody gets an approve tool.
- afb8709: Deliver through the upstream Flux that platform mode installs. Under `profile: platform`, the new chart value `platform.flux.install=true` installs upstream Flux 2.10.1 (source, kustomize and helm controllers, vendored and pinned under `files/flux/`, with the multi-tenancy lockdown) and upgrades it with the Pacto release; turning it off or uninstalling Pacto leaves Flux and its workloads running. Where no GitOps engine runs, Detected providers shows an Applier row that proposes that value. A Stage whose applier API is not served reads `Ready` `False` with the reason `NoApplier` and never promotes. The new `pacto.manifests` gate reads a version's Flux or Helm artifact before the promoter writes its pointer and refuses cluster-scoped kinds, objects outside the Stage namespace, RoleBindings to ClusterRoles and delivery, Flux or Argo CD objects; it judges every chart template as if it renders. Under `profile: platform` it also refuses raw infrastructure (Crossplane claims, composites, definitions, compositions and managed resources) with the code `RawInfraInArtifact` and the next step "declare a dependency on an offering"; under `default` and `hardened` those objects ask a person. Each refusal is a signed `apply-refusal/v1` record, listed beside refused publishes on `pacto delivery refusals`, `pacto_delivery_refusals`, `/api/delivery/refusals` and the dashboard, and `pacto delivery plan` lists the objects a promote applies. The inspector (`delivery.manifestInspector`, default `auto`) is now on for every delivery-enabled install, including upgrades; set `delivery.manifestInspector: false` to opt out.
- afb8709: With delivery on, Pacto creates and retires each delivered service's Stages
  from the installation ladder, so a service published with `pacto ci --publish`
  needs no `environments[]`, Stage or Flux object of its own. The chart value
  `delivery.environments.ladder` (default `staging` then `production`) is the
  declared chain; the promoter proposes further rungs from namespaces and
  cluster names, and a person confirms them once with
  `pacto delivery ladder confirm`, a keyless record in the approvals repository.
  Each service is placed by a hand-written Stage, a signed placement policy
  (`delivery.pacto.trianalab.io/placement/v1`), its running Pacto, the workload
  its contract was inferred from, a GitOps source or the namespace named after
  the environment, and never in a system namespace or another team's. Pacto
  creates Stages only beside an adopted Argo CD or Flux applier; under
  `profile: platform` it creates suspended Flux objects, and a person's first
  approval confirms the placement, creates the `<service>-deployer` account and
  unsuspends them. Pacto-created Stages retire `delivery.environments.retireAfter`
  (default `168h`) after their environment leaves the ladder or the contract or
  expires, with one `EnvironmentCreated` and `EnvironmentDeleted` each; Pacto
  deletes no namespace or workload. New chart values:
  `delivery.environments.{enabled,ladder,createNamespaces,retireAfter}`; an
  upgrade that reuses older values renders none of it. `pacto delivery
  environments`, the inbox, MCP and the dashboard show each environment's source
  and placement and the open proposal.
  
  `pactoVersion` 2.6 makes `environments[].file` optional: an environment with
  no values file adds no values of its own and is checked on its
  configurations' defaults. A contract older than 2.6 still requires `file`.
  
  `pacto init --delivery` no longer writes environments, Stages or Flux objects;
  `--env` is deprecated and ignored.
- e5f0efc: One deploy digest now carries every environment's values, and each Stage runs
  it with the values file its applier already selects: an Argo CD Application
  with `spec.source.helm.valueFiles: [values-<environment>.yaml]` or a Flux
  Kustomization that builds `overlays/<environment>`. Pacto reads the selection
  and never writes or renders it. The delivery plan reads the selected file from
  the digest it promotes and cites the file and its sha256 on `pacto.manifests`,
  and `pacto.environment` passes only when those values equal the environment
  values Pacto checked. Different values, a declared environment with no file
  while the applier applies one, a missing values file and a HelmRelease chart
  that carries `values-<environment>.yaml` wait for a person. `pacto delivery
  plan` prints a `values:` line, and `pacto delivery environments`, `pacto
  delivery status`, MCP and the dashboard's Applier line show the selection.
  
  For a configuration whose `ref` reaches an offering whose schema declares tiers
  (`x-pacto-tier`), an environment may change only `tunable` fields within the
  offering's bounds, enums and classes. `pacto validate`, `pacto ci`,
  `pacto_check` and the delivery plan refuse the rest with four new codes,
  `TierNotTunable`, `ParameterOutOfRange`, `ParameterNotDeclared` and
  `ClassNotOffered`, each with the closest valid name and a `Next:` step, and
  the plan stops on them with no approval. Values outside a tiered offering's
  parameters that used to report `ENVIRONMENT_VALUES_INVALID` or
  `CONFIG_VALUES_VALIDATION_FAILED` now report these codes. An offering whose
  schema declares no tier keeps today's codes, and an inferred offering leaves
  the values `ENVIRONMENT_VALUES_UNVERIFIED`.
  
  The Stage records the selection as observed in `status.applier.values`, a new
  optional status field. `Mediated` accepts exactly the Stage's own selection;
  any other, such as two value files or `values-staging.yaml` on a production
  Stage, reads `False` with `OtherEnvironmentValues`. This also refuses an
  existing install whose Kustomization builds `overlays/<name>` where `<name>`
  differs from `spec.environment`, such as `overlays/prod` on a Stage with
  `spec.environment: production`, and its promotes wait for a person: rename the overlay or create the Stage with
  the matching environment. `spec.environment` must now be a DNS label and is
  fixed at creation; an existing Stage keeps its value, and so does the policy
  an Operation records from it. A `valueFiles` entry that is a URL or an
  absolute path shows as "a values file outside the chart", so Stage status
  never carries a credential or an internal host from the Application.
- fad8b63: Delivery is out of Alpha: the docs, the chart description, `pacto --help` and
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
- fad8b63: Governed day-2 operations join the operation path (`pacto delivery plan|propose
  --type restart|scale-override|rotate-secret|pause|resume|break-glass`, the same
  types over MCP). Each type takes a closed set of parameters
  (`ParameterNotDeclared`, `ParameterRequired`, `ParameterOutOfRange`) and an
  optional idempotency key, so a retry does nothing. An agent only prepares one: a
  person approves it. A restart rolls the Stage's workload out again; a
  scale-override sets a temporary replica count, records its expiry on the Stage
  and is reverted at expiry, and is refused with `ApplierConflict` and the
  hand-over snippet while the applier owns `spec.replicas`; a rotate-secret hands
  the key of a secrets-store claim to the offering's adapter and never records a
  value; a pause refuses every promote, rollback, provision, adopt and release
  until a resume. Under profile govern Pacto writes no workload and refuses a
  restart or scale-override with the command a person runs; profile platform
  grants the workload patch. `break-glass` is the only way to elevate: with
  `delivery.breakGlass.enabled`, a person asks for the `view` or `edit` role in a
  Stage's namespace for at most `windowMinutes`, another person approves, and the
  promoter hands over a token of the chart's `pacto-break-glass-<role>`
  ServiceAccount that expires on its own. A gate plan says how many open changes
  it would hold now on the steps that reference it, and a settings plan shows
  each key the newest declaration sets differently from the deployed Helm
  release, with its source and a fix.
  
  A change without a plan, a `kubectl` edit, scale or rollout restart of a
  Stage's workload that no operation made, is reported without blocking: the
  promoter records it as a witnessed `unplanned-change` operation, whose record
  is the Audit log entry, sets `status.unplannedChange` on the Stage (shown by
  `pacto delivery history` and `explain`) and emits a `ChangeWithoutPlan` Event.
  A hand edit within an hour of a workload operation on the Stage, such as the
  command a refused restart hands a person under govern, counts as that plan.
  A hand edit in the second the Stage was created cannot be ordered against it,
  since both times are whole seconds: it is reported as a possible change without
  a plan, with `status.unplannedChange.unknown` naming why, for a person to
  decide.
- fad8b63: A platform team that runs Argo CD or Flux adopts Pacto one application at a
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
- fad8b63: An environment runs on one or more targets, each a placement planned with
  `pacto block plan placement/<name>`: a cluster member, a namespace on one, or
  an environment offering such as a vcluster, pinned by digest. The platform
  map's `environments[].limits` set the namespace's ResourceQuota, LimitRange,
  default-deny NetworkPolicy, node selector and labels. The plan renders them,
  judged against the target cluster's OpenAPI when a context reaches it
  (`LIMITS_UNCHECKED` otherwise). Under `profile: platform` the promoter
  creates them with each namespace it creates. A vcluster target takes
  `limits.offering`, checked against the offering's schema. A gate provider
  names its credential as a `secretKeyRef`, and a `mira` or `http` verdict is
  advisory: it never clears a production Stage. The settings planner refuses a
  literal for a writeOnly key (`ParameterSensitive`) and judges credentials by
  the schema, never by a key's name.
- 106769d: The installation observes its own namespace. The operator applies a `Pacto` for itself, the managed dashboard and the Evidence Server, each pointing at the contract bundle of the version that runs, and the release now publishes the operator, promoter and Evidence Server contract bundles (`ghcr.io/trianalab/pacto/operator-contract`, `promoter-contract`, `evidence-contract`) beside the dashboard's. The chart value `selfContracts` (default `ghcr.io/trianalab/pacto`) points at a mirror; empty turns it off.
- fad8b63: The chart value `profile` is one ordered scale of what Pacto may write:
  `observe` (reads only), `govern` (the default: contracts, gates and approvals
  over the GitOps tool you run) or `platform` (Pacto also applies and
  provisions). The new value `scope: cluster | namespace` replaces the
  `hardened` profile and combines with any level. `profile: default`,
  `profile: hardened` and a list of levels are refused with the new spelling
  (see MIGRATION.md). A settings plan that changes the level says what the next
  level adds, with the RBAC it requests, or what the lower level stops, and a
  lowering is refused with `BlockInUse` while Pacto still manages objects that
  were not handed over.
- fad8b63: Every refusal carries one stable code from a versioned catalog (`refusal-catalog/v1`) and a next command. A refusal on the CLI, over MCP, from the dashboard API or read from a signed refusal record has the same `code`, `subject`, `path`, `message`, `closest` (the closest valid value, only from what the caller may see), `cli` (the next command) and `mcp` (the MCP tool to call next). Codes never change or disappear; the generated `docs/refusal-reference.md` lists each one as a check Pacto ran. The CLI prints a refusal as `refused <subject>: <code>`, `path: message` and `Next:`, and the `--output-format json` exit document gains `exit.refusal`. Every Pacto MCP tool answers a refusal with `isError` and a structured `refusal`, lists the codes as an enum on `refusal.code` in its output schema and returns its success JSON as structured content beside the unchanged text. The read-only resource `pacto://refusals` serves each code's meaning, next step and MCP tool. `ArgumentInvalid` names an argument the tool refused, and `CallFailed` says Pacto could not finish the call and that whether it wrote anything is unknown, naming the tool to read back with before a retry. Tools generated from a bundle's OpenAPI interfaces pass the live service's answer through unchanged. The dashboard OpenAPI publishes the catalog as the `code` enum of each refusal; the released `command`, `detail` and `field` keys stay with the same values, and refused publish rows gain `cli` and `mcp`. Failed publish checks carry a `code` and `next`. The signed `publish-refusal/v1`, `apply-refusal/v1` and `provision-refusal/v1` records keep their wire formats; a record code this Pacto does not know is shown as it is and marked as outside this catalog.
  
  The operator's pointer admission policy now also guards `spec.verify` on a labelled `OCIRepository`: after an upgrade, changing `spec.verify` on a labelled pointer, including one kept in Git and applied by the GitOps controller, needs break-glass. The promoter may set or clear only `spec.verify.trustedRootSecretRef` on a pointer it created. With `delivery.publishers.trustedRoot` set, every pointer Pacto creates verifies against it through a Secret `pacto-trusted-root` in its namespace, which the promoter creates, repairs when it drifts and keeps until the last pointer it created there is retired. A new admission policy lets only the promoter or break-glass write that Secret, and lets the namespace controller and the garbage collector delete it, so deleting the namespace does not hang. Under profile `platform` the promoter gets a Role and RoleBinding in each namespace listed in the new `delivery.publishers.trustedRootNamespaces`, granting `get` and `delete` on `pacto-trusted-root` only, kept after the root is removed so it still retires the copy it made, plus `create` on Secrets and `patch` on `pacto-trusted-root` while the root is set. No ClusterRole names Secrets; in a namespace not listed, the promoter creates no pointer while the root is set and says which namespace to add.
  
  Every message the chart's delivery admission policies refuse a request with starts with a catalog code and ends with the catalog's next step, such as `PointerGuarded: spec.ref.digest is the Pacto delivery pointer: propose a promote, or use break-glass. Next: pacto delivery propose --stage <stage> --to <digest>, or use break-glass`. The catalog gains `ActorMismatch`, `OperationInvalid`, `WrittenByPacto`, `PointerGuarded` and `ControllerOutOfBounds` for them. A Stage refuses an environment name longer than 63 characters, as the contract does; a Stage created before keeps its environment. The observer judges a running configuration that consumes an offering with the same validator as `pacto check`, and `CONFIGURATION_MISMATCH` names each value outside the offering's parameters by code and path, such as `ParameterOutOfRange at values.storageGi`, never by value.
  
  Every building block (a service, an offering, a golden path) now goes through one kernel, `pkg/block`, with one validator for every block value. `pacto block list`, `get`, `check`, `plan`, `publish` and `test` are the CLI family over it: `pacto block plan <kind>[/<name>] --start <start>:<ref>` prints the exact declarations a change would publish and its intent digest, with typed values from `--values`, `--values-json` or `--environment-values <env>=<file>`, and `pacto block publish` publishes the plan a person reviewed (`--plan` or `--intent`). `pacto validate` calls the same kernel.
  
  **Breaking:** `pacto declare` and `pacto accept` are removed with no alias. `pacto block plan` and `pacto block publish` take their flags as block input: `pacto declare <workload>` is `pacto block plan service --start workload:<name>`, and `pacto accept <service>` is `pacto block plan service/<ref-or-dir>` with `--proposed`, `--accept`, `--break` or `--from-draft`. An external system gets an owner with `pacto block plan service/<name> --start external:<identity> --owner <team>`, an inferred offering is accepted with `pacto block plan offering/<name> --start inferred:<ref>` and a Backstage template with `pacto block plan golden-path/<name> --start inferred:<namespace>/<name>`. `pacto block publish` publishes the plan. Every command Pacto prints for a declaration or an acceptance is a `pacto block` command.
  
  **Breaking** (none of these were in a release):
  
  - One code per mistake: `OfferingNotAccepted` replaces `OfferingNotConsumable` and the `OFFERING_NOT_CONSUMABLE` limitation, and `OfferingAcceptanceUnknown` replaces `OfferingUnknown`.
  - `pacto validate` and `pacto_check` answer a value outside an offering's parameter space with `ParameterOutOfRange`, `ParameterNotDeclared`, `ClassNotOffered`, `TierNotTunable`, `ParameterRequired` or `ParameterSensitive`, inline or per environment, for tiered and untiered offerings alike. The generic configuration codes stay for a service's own configuration schema.
- fad8b63: Every building block kind is now one row of data in the kernel: where its schema of truth lives, the field each parameter binds to, who uses a block of it and the one in-use code, the objects it writes, the access it grants, the changes that need a person and the record its publish writes. The kernel knows fourteen kinds; a kind whose row is still being filled has no planner. The new [Building blocks](https://pacto.run/latest/building-blocks/) page describes the rules.
  
  - `pacto block get <ref> --detail schema [--path <field>]` explains any field of a block from its kind's schema at the block's exact version, with the field a parameter binds to and the reference page; `pacto block plan --explain <field>` answers the same for the block a start pins and plans nothing.
  - `pacto block plan` and `pacto block test` render an offering whose bundle hosts its producer (`xrd.yaml` and `composition.yaml`): the composite the Crossplane adapter writes and the objects its Composition composes from it.
  - `pacto block test` also renders every parameter at its minimum, default and maximum, re-applies and rolls back the render as a dry run and checks every object carries the block's labels. A render hides secret data and every `writeOnly` field. With `--intent` or `--plan` it tests the draft a plan would publish; `--sandbox --stage <namespace>/<name>` starts a test instance of a published offering on that Stage: a provision operation proposed with your identity through the provision gates, never in production (`SandboxInProduction`), whose resource carries `pacto.trianalab.io/expires` and which the Crossplane adapter deletes once that has passed. `--class` names the class when the offering declares no default. An agent needs a person for a sandbox unless the producer declares that it costs nothing.
  - `pacto block list --touched [--relation managed|adopted|wrapped|observed]` lists the Flux objects Pacto wrote, read with your own Kubernetes credentials, with the block, service, environment and relation each carries. The answer is partial while the composites of offerings and observed objects are not listed, and for any resource your credentials cannot list.
  - `pacto block plan --start` accepts `upgrade-origin:<ref>` and `revision:<digest>`; a kind with no planner for them refuses them.
  - Every object Pacto writes for a block carries `app.kubernetes.io/managed-by: pacto`, `pacto.trianalab.io/block`, `block-version`, `service` and `environment` and the annotation `pacto.trianalab.io/source`.
  - New refusal codes: `VersionInUse`, `OfferingInUse`, `GoldenPathInUse`, `LadderInUse`, `EnvironmentInUse`, `CatalogInUse`, `BlockInUse`, `OfferingWithoutProducer`, `ProducerNotFound`, `ProducerVersionMissing`, `NameInvalid`, `NameTaken`, `ObjectNotLabeled`, `SlotRequired`, `SlotTypeMismatch`, `DefaultOutOfRange`, `ParameterPrivileged` and `SandboxInProduction`. A provision change gains `expires`, and a provision operation and a delivery request gain `sandbox`.
  
  **Breaking:**
  
  - The operator labels what it writes `app.kubernetes.io/managed-by: pacto` instead of `pacto-operator`, and relabels the objects it owns on its next reconcile, with one `PactoRelabeled` Event per batch. Selectors read both values until core 6, and `pacto block list --touched --relation managed` marks an object still labelled `pacto-operator` as legacy. Once the operator has relabelled its objects, downgrading to an earlier operator is unsupported.
  - `NameInvalid` and `NameTaken` replace `TemplateNameInvalid` and `TemplateNameTaken`, for every block, service and golden path name (neither old code was in a release).
  - Each parameter of a block must bind to a real field: one that binds to none is refused with `ParameterNotDeclared`, one wider than its field with `ParameterOutOfRange`, a default outside its parameter with `DefaultOutOfRange` and one that exposes a field that grants access other than as a fixed value or a tunable enum with `TierNotTunable`. A parameter that exposes such a field at all waits for a person (`ParameterPrivileged`). A schema that cannot be read refuses the block.
  - An offering whose bundle names no producer in `producers.yaml` and hosts none is refused with `OfferingWithoutProducer`; a producer the registry does not hold is `ProducerNotFound` or `ProducerVersionMissing`.
  - Deleting or retiring a block is refused with the kind's in-use code while anything uses it, when the uses cannot be read and when a kind cannot tell yet, and `pacto block publish` checks the uses again.
  - `pacto block publish` refuses a plan with `PlanStale` when the block's head in the registry moved since the plan was made.
- 21f959b: The dashboard declares an inferred service from its page. Declare this service
  plans what pacto block plan service --start workload:<name> would publish, read with the person's own cluster
  credentials, with one accept box per proposed range and the service's drafts.
  A person whose OIDC session's issuer the installation's Fulcio trusts for a
  second signing client (--sign-client-id) signs with a fresh login; everyone
  else saves an unsigned write-once draft-<n> tag and gets the pacto block publish
  --from-draft command. Accept on a draft shows that draft's own plan, with what
  nothing backs, before it signs. Signing, saving and accepting need update on
  the workload in its own cluster. A shared dashboard writes only with its own
  push credential (--declare-registry-config, from the chart's
  dashboard.declare.registryCredentials), scoped to the one bundle repository;
  dashboard.ociSecrets stays read-only. Accept all proposed ranges now signs or
  saves an acceptance draft the same way. pacto block publish gains --draft and every
  workload plan lists the drafts waiting; over HTTP pacto_block_publish writes a draft
  for the caller it reviewed when the server has a registry and a push
  credential. Drafts never become versions, bases or declared ranges.
  nextAction is now {verb, tool, cli}: cli is the command a person runs and is
  always set, tool is named only when the answering server registers it (the
  dashboard and CLI JSON answers never name one), and the verbs gain accept,
  claim and approve-cluster. UNCONTRACTED_CALLER, INFERRED_REPLACED,
  inferred services and uncontracted observed consumers carry one. The chart
  gains dashboard.auth.oidc.signClientID, signClientSecretRef and
  signRedirectURL, dashboard.declare.registryCredentials and declare.signing.
- 21f959b: Join a cluster to a hub through the registry with one approval. The operator's target snapshot gains a `join` block (display name and its source, inferred environments and the installation key), and a hub lists every cluster that publishes to `<registry>/pacto-targets` with `pacto cluster list`, the MCP tool `pacto_fleet_clusters` and `GET /api/fleet/clusters`. `pacto cluster approve <uid> --key sha256:<key id>` and `pacto cluster remove <uid>` record a keyless decision signed as you; approving needs `approve` on `clusterjoins.pacto.trianalab.io` granted to your user and `delivery.identities.signers` on the hub. An approved member's services, targets and workloads join the hub's fleet from its next build, verified under the approved key; a removed member leaves it, and a member with a new key reads pending again. A hub dashboard reading a private registry needs a pull-only Secret in `dashboard.ociSecrets`.
- 21f959b: Review signed-in people in every member cluster with that cluster's own RBAC: `hub.url` makes a joined cluster a member whose operator dials the hub over WebSocket, proves its installation key and answers per-person list reviews with its own SubjectAccessReview, with no inbound port and no impersonate right. A member whose apiserver accepts the hub's issuer gets a token exchanged for it alone (`pacto-member-<uid>`, `--members-token-audience`); a member with another issuer is read under a person-approved group mapping (`pacto cluster map-groups`), for reads only. The hub dashboard takes `--members-host`, every hub answer lists `meta.clusters[].link` and Needs attention raises `CLUSTER_ISSUER_DIFFERS`.
- e5f0efc: A hub lists the candidate clusters its Argo CD, Flux, Cluster API, OCM and Rancher already know, and hands out the install of the Pacto chart on every one of them through Argo CD or Flux. A person grants the reads with the new chart values `clusterInventory.enabled` and `clusterInventory.secretNamespaces`, both off by default: Secrets are listed as metadata only through a Role in each named namespace, and the inventory APIs only where the cluster serves them. The operator writes the candidates to the `clusters.json` key of its `<release>-detected` ConfigMap, and a Cluster inventory row on Data sources proposes the grant. Data sources (a collapsed Candidate clusters disclosure in the Clusters block), `pacto cluster list` and the MCP tool `pacto_fleet_clusters` show each candidate with its labels and source, to people who may approve clusterjoins. A candidate matches a member only by a cluster UID its object states, under the key a person approved; a pending member with that UID reads "states the same UID" and every other candidate "not matched", never merged by name. Environment labels of a matched candidate appear as inferred inventory environments on the member's join state and never reach a gate or placement. The new `pacto cluster install --from argocd|flux` prints an ApplicationSet or Flux HelmReleases whose values are only `registry` and `hub.url` when set; `--push` pushes them as one OCI artifact to `pacto-targets`, tagged by digest, and prints a Flux bootstrap that pins it. The dashboard downloads the same files with no `hub.url`. Removal orphans by default, and Pacto writes nothing to Git. The operator gains `--cluster-inventory`, `--cluster-inventory-namespaces` and `--chart-version`. The new [Install members](https://pacto.run/latest/install-members/) page shows the whole path. No contract field, `pactoVersion`, CRD or MCP tool changes.
- e5f0efc: Deliver to a member through the registry. On a hub, `pacto delivery plan --service <svc> --environment <env> --to sha256:... --registry <registry>` plans a promote over the approved members and names its placement (`policy` from a signed placement rule, `unconfirmed` from the environments members take requests for, `advertised` with `confirmedBy` once a person signed) and each member's state; `pacto delivery propose ... --confirm` signs one member request per placed member keyless as you and pushes it to that member's request stream in `<registry>/pacto-targets`. The hub writes nothing into a member. Each member's operator verifies the request under its own approver signers, checks your grant there with its own SubjectAccessReview, its allowlist and that the Stage did not move, then raises one promote as an agent on your behalf that its own gates and approvals decide; every refusal and conclusion is an outcome record signed with the member's installation key, shown on the hub's plan, the Members block of the Environments board, `pacto delivery refusals --registry` and `pacto_delivery_refusals` (`check: member`). `pacto delivery approve --intent <record> --registry <registry>` approves a held member promote with no trust file. New chart values `delivery.remote.enabled` (`auto`) and `delivery.remote.allow` (`services`, `namespaces`, `environments`, which only narrow); the operator gains a separate `<release>-member-intake` ClusterRole under delivery (Stage reads, and with member requests Operation create, SubjectAccessReview create and the identities ConfigMap) and a `<release>-member-recorder-key` ConfigMap. The join block gains `recorderKey`, `streamsRepository`, `streams`, `streamsCut` and `requests`, and a placement rule gains `clusters` (member uids); a managed Stage whose upstream rung runs on another member follows that member's Stage stream with its advertised recorder key. The several-clusters delivery reference moves to its own page and leaves Experimental.
- e5f0efc: Consumers and delivery state across every cluster of a hub. An impact answer over more than one cluster carries `clusters` (each with its status and the new `asOf`), each consumer's `clusters` (ids into that list) and `unreadClusters`: once a person approved or removed a member, the clusters that publish to the hub's targets repository and are not members are counted, never named, with a `CLUSTERS_UNREAD` limitation, and a `BREAKING` change stays `unverified` with the new gate code `CLUSTERS_UNREAD`. A consumer with a target in a stale or unreachable cluster turns a `compatible` verdict into `unknown`, with a note naming the cluster and its age; an `incompatible` verdict stays. `pacto impact` prints a `Clusters read:` line and a `clusters:` line under each consumer, and Change analysis names each target in the Runs on cell with its cluster. Single-cluster answers are unchanged.
  
  A promote planned on a hub reads every approved member's signed snapshot beside the hub's own Pactos, through one join reader the CLI, dashboard and promoter share, so a consumer in another cluster that does not accept the change asks its owners, and a member that went stale, a join list Pacto could not read or a cluster that is not a member yet asks a person to accept the unknown for a change that is not plainly non-breaking. `pacto delivery` gains `--detected` to read the hub's members. The promoter derives the targets repository from `--registry`. A member's promoter runs with the new `--member` flag, which the chart passes whenever `hub.url` is set: it reads no joins and asks a person here for any change that is not plainly non-breaking, since consumers in other clusters are read on the hub.
  
  The dashboard's inbox, Environments and History, and the MCP tools that answer them, read delivery from every kubeconfig context the dashboard reads, each read reviewed for the person per cluster, namespace and object. Rows carry `cluster`, `listing.clusters` gives per-cluster completeness and `listing.hiddenClusters` counts the clusters the reader may not see. Rows of another cluster are read-only: acting on one is refused with `RemoteClusterReadOnly` and the command that acts there. The history, blame, undo, record, operation and progress routes and the MCP tools `pacto_delivery_get`, `pacto_delivery_explain`, `pacto_delivery_history`, `pacto_delivery_blame`, `pacto_delivery_record_get` and `pacto_delivery_undo_plan` take `cluster`. No contract field, `pactoVersion` or CRD changes.
- fad8b63: Under `profile: platform`, infrastructure in a namespace Pacto manages (labelled `delivery.pacto.trianalab.io/managed-by=pacto`) comes only through offerings. The chart renders the ValidatingAdmissionPolicy `<fullname>-offering-only` and its binding: a create, or an update that changes `spec` or a `crossplane.io/` annotation, of any namespaced kind the Crossplane adapter's ServiceAccount may create there (today the claims and namespaced XRs of installed XRDs) is refused with the new refusal code `NamespaceNotOwned` and its next step, unless the adapter, a ServiceAccount in the Crossplane namespace or break-glass writes it. A second policy, `<fullname>-offering-only-label`, lets only the promoter or break-glass change the managed label on a namespace. The guard is on by default under profile platform (`platform.namespaceGuard.enabled`) and needs `crossplane.adapter.enabled` and a known Crossplane namespace: the release namespace with `platform.crossplane.install`, else the new `platform.namespaceGuard.crossplaneNamespace`, which has no default. It never renders under profile default or hardened, and turning it off or uninstalling Pacto removes the policies and bindings and leaves every resource in place. A new `Namespace guard` row in `pacto fleet providers`, `pacto_fleet_status.providers` and Detected providers on Data sources reads `on` only while the operator reads a binding that denies and a policy that fails closed (new flags `--idp-namespace-guard` and `--idp-namespace-guard-binding`; the operator gains `get` by name on that policy and binding). The trusted root now reaches pointers that already run: on every pass the promoter keeps `pacto-trusted-root` at the configured root in each namespace and adds `spec.verify.trustedRootSecretRef` to each pointer it created that still verifies; removing `delivery.publishers.trustedRoot` removes the reference and deletes its copies, and a break-glass drop of `spec.verify` stays final. The promoter may set or remove only that one reference, the `trusted-root` policy renders whenever the promoter creates pointers and lets only the promoter or break-glass write a `pacto-trusted-root` Secret that carries the managed label or sits in a namespace Pacto manages, and the promoter writes it only as type `Opaque` with the one key `trusted_root.json`. The per-namespace `<fullname>-trusted-root` Role keeps `get` and `delete` on that Secret after the root is removed. No contract schema field changes.
- fad8b63: Declare environments as offerings that produce a cluster. A 2.6 contract names the offering behind a preview with `environments[].offering`, and the chart builds ladder rungs from `delivery.environments.offerings`. `pacto block plan environment-offering/<name>` (and `pacto_block_plan` with kind `environment-offering`) plans the environment as one provision Operation with the offering pinned, its closed parameters and targets checked and a person asked for production, unlisted targets and every delete that is not a declared expiry. A target's ProviderConfig must exist with federated identity (`ProviderConfigMissing`, `StaticCredentialsRefused`, `TargetNotAllowed`), an offering is accepted only with the cluster interface (`ClusterInterfaceMissing`) and a non-expiry delete waits for a person (`EnvironmentDeleteNeedsPerson`). Once the produced cluster reports Ready it joins the hub as a member with no manual step, deliveries into it wait until it is ready and it retires when `expires` passes. `pacto ci --publish --environment <name>` (the GitHub Action's `environment` input) publishes a pull request into any declared environment. The fleet reads environments as entities on every surface, the dashboard shows them with their offering's targets, and the starter catalog gains a vcluster environment offering. Pacto writes only claims and never holds a cloud credential.
- fad8b63: The Pacto GitHub Action ships from this repository as `trianalab/pacto`, listed on the GitHub Marketplace as Pacto Contract CI. Its `action.yml` sits at the repository root and moves in lockstep with the CLI: the action at a release commit installs the CLI of that release and checks each download against the release's `checksums.txt` and its SLSA provenance attestation. Each release moves the major tag (`v5`) forward to its commit, so `uses: trianalab/pacto@v5` follows every release of the major, and the GitHub Release notes open with how to use the action.
  
  On a pull request the action keeps one comment updated in place: the verdict, who the change affects with how Pacto knows (observed, declared or inferred), an impact diagram, what changed in each contract, what merging triggers, readiness and compliance, refusals with their catalog code and next step, and a prompt to fix it with an agent. A blocked consumer reads as `DependencyRangeBroken`, `GuaranteeUnmet`, `ConsumerPolicyFailed` or `RangePolicyFailed`; a consumer Pacto cannot verify reads as unknown, never as safe. When Pacto knows the fix, an inline suggestion lands on the `pacto.yaml` line and is never posted twice. A check run named Pacto carries the verdict and one annotation per suggestion and refusal; without `checks: write`, or on a pull request from a fork, the action writes the job summary and workflow-command annotations instead. The comment stays quiet: with no contract change it posts nothing, and a safe change shrinks it to one line. `pacto ci comment <plan.json>` renders the same comment from the plan JSON, so an agent reads the facts a person reads.
  
  What merging triggers comes from the registry: the operator's signed target snapshot now carries the installation ladder's declared and confirmed rungs, so a runner with the delivery trust config and no kubeconfig states each rung. With no trusted snapshot `pacto ci` reads the ladder from the current cluster, and with neither it says the ladder is unknown.
  
  **Breaking:**
  
  - `pacto ci init` writes a two-job caller of `trianalab/pacto` in fifteen lines in place of the `TrianaLab/pacto-actions` reusable workflow: `plan` on pull requests with read access plus `pull-requests: write` and `checks: write`, and `publish` on a push to the default branch with `packages: write` and `id-token: write`. Run `pacto ci init` again, or follow "pacto-actions to trianalab/pacto" in `MIGRATION.md`.
  - The action refuses `pacto-version: latest`; set a release, or leave it empty for the release of the action.
  - `command: validate`, `diff`, `doc` and `impact` are gone: use `command: setup`, then run `pacto validate`, `pacto diff`, `pacto doc` or `pacto impact` in a `run:` step.
  
  `TrianaLab/pacto-actions` is retired; bundles its v2 workflow signed keep verifying.
- 106769d: The operator reads the revisions of a contract, and the fleet's registry sources (CLI, dashboard and MCP) the tags of a repository, through a shared registry index (`pkg/ociindex`): one walk of the repository, then a delta per read instead of a full tag listing. A repository the index cannot answer completely, or a Pacto with its own pull secret, is still listed directly. `ociindex.Index.Tags` answers every tag of a repository with its coverage, and the index's p95 budgets now cover every consumer read (operator reconcile, promotion plan, contract compare, Audit log first paint and filter change), the MCP page size and the heap per referrer, at 1,000,000 referrers nightly and 3,000 on every pull request.
- fad8b63: An installation can reuse a building block another installation published. `pacto block plan <kind>/<name> --start import:<ref>` (or `import:<catalog>/<entry>`) and `pacto_block_plan` with the start `{import: ...}` resolve the block to a digest, verify its signature, judge its signer against the publishers the installation trusts and run the conformance suite locally; `pacto block publish` copies the block by digest with its signature referrers and writes the person's signed acceptance. A failed suite check refuses with its own code, and the publisher's attached verdict is shown beside the local one and never used. A block whose signature does not verify is held with `BlockSignatureUnverified`, and one signed by a publisher the installation does not trust, or read while the trust list is unknown, is held for a person with the new code `BlockPublisherNotTrusted`. A person may trust a publisher for one CLI run with `--trust-publisher` and `--trust-issuer`, or `--trust-key`; MCP has no such argument. The `catalog` start takes the same flags and seeds every entry through the same import path. A golden path imports the same way, as a template, and a block of another kind is refused at the start. A producer package is judged only by publishers whose `kinds` list `producer`; an unsigned one is held until a person accepts its digest once with `--accept-unsigned <digest>` on a catalog start, which the publish records as the person's signed acceptance for later runs.
  
  `--overlay <file>` (and `overlay` on `pacto_block_plan`) narrows an imported block's parameters with a JSON Schema that may only refuse more. Values are checked against the publisher's schema and the overlay together, and an overlay that adds a property, loosens a tier from `contract` to `tunable`, removes a required field or sets a default that fails either schema is refused with the new code `OverlayWidens`. The overlay is a signed referrer of the copy, inside the acceptance.
  
  `pacto block list --source catalogs`, `pacto_block_list` with `source: catalogs` and `/api/block/list?source=catalogs` list the entries of every catalog the installation reads, each catalog verified against its own identity and each entry with its publisher, trust state and the publisher's verdict; a catalog that cannot be read or does not verify is named and the page is partial. `--trust-file` reads the same publishers and catalogs without a cluster.
  
  The conformance suite gains check 7, which grades a block against the previous version in its repository and fails a breaking change without a new major with `VersionBumpRequired`, and check 9, which renders an adapter block's fixture values against its committed golden render; without a renderer check 9 does not run and the verdict stays partial. `pacto block test --attach` signs the report and attaches it to the block's digest. `pacto diff` now grades a schema field by the tier it inherits, so a publisher and a consumer grade an upgrade alike. The dashboard's provenance mark on an offering shows the catalog it was imported from, the publisher's verdict and the local one.
  
  The operator chart gains `blocks.publishers` (keyless `{identity, issuer}` or `{key}`, at most 32) and `blocks.catalogs` (`{name, ref, identity, issuer}`, at most 16), rendered into the ConfigMap `<fullname>-blocks` that the operator reads with `-blocks-file` and advertises. Empty lists trust no publisher. No contract schema field changes.
  
  Data sources are `source` blocks: `pacto block plan source/<name>` with one closed schema per type (kubernetes, flux, argocd, crossplane, registry, ci, terraform-state, cloud-inventory, grafana, pacto-installation, backstage and cost, the last with its ISO 4217 `currency`). A URL must name a host the new chart value `sources.allowedHosts` lists (`HostNotAllowed`, also when the settings were not read), a static token is a `secretKeyRef`, and a Flux or Argo CD source that claims a cluster and namespace another applier claims is refused with the new code `ApplierOverlap`. A source publishes signed and pinned by digest; deleting one that something uses is `BlockInUse`. `pacto block list --kind source` lists the instances a page at a time, never one row per type.
  
  `pacto fleet cost`, the MCP tool `pacto_fleet_cost` and `GET /api/fleet/cost` report actual spend by service, owner, offering or environment from each OpenCost API named with `--opencost name=<name>,url=<url>[,currency=<code>]`, attributed through the `pacto.trianalab.io` labels. Every amount keeps the currency its source declares or OpenCost reports: two currencies are listed apart and never added or converted. Unlabelled spend reads unattributed, idle capacity is shown apart, cloud-managed cost reads unknown without a billing export and a cost source that was not read makes the answer partial. A restricted reader sees only the spend of the services it may see. The demo reads two cost sources, one in EUR and one in USD.
  
  A parent installation reads its child installations through the `pacto-installation` data sources published under its registry, read only, with each child's fleet-read token from `PACTO_FEDERATION_TOKEN_<NAME>`. `pacto_fleet_status` and `GET /api/fleet/status` list each child under `installations` with its `asOf`, completeness and own children; a child that could not be read is listed with its error and the answer is partial. `installation` on `pacto_fleet_status`, and `GET /api/fleet/installations`, page one child's services by domain. Each read names the installations it went through by installation key: a child already on the path answers the new code `FederationCycle`, and a read past four installations `FederationDepthExceeded`. `pacto_fleet_status` now pages its provider rows with the cursor, and deleting a data source needs a person only for a `pacto-installation` source or the last Flux or Argo CD applier.
  
  `pacto block plan cluster-member/<name> --action delete` and `pacto_block_plan` refuse with `EnvironmentInUse` while a placement published under the registry targets the member, and name each placement with its environment beside the environments the member runs. A placement names the member in use even when the hub's members were not read; a change with no registry, or placements that cannot be read, leaves the delete refused.
- fad8b63: `pacto fleet affected <CVE|package@range>`, the MCP tool `pacto_fleet_affected` and `GET /api/fleet/affected` list every revision that carries a vulnerability or a package range, with where each runs, its owner and the services that depend on it. A revision a trusted VEX statement clears reads `notAffected`; one with no SBOM, no scan, a stale scan or unsigned evidence reads `unknown` with its reason, never clear. Every answer carries `asOf` and `completeness` and pages with a cursor. Each service entity carries `security`: packages, open vulnerabilities by severity, VEX statements, accepted exceptions and the last scan of its running and newest revisions.
  
  Pacto never scans an image itself. `pacto ci --publish` makes an SBOM for each image it builds with `syft` or `trivy` when the contract declares none, scans it with `grype`, `trivy` or `osv-scanner` when one is on `PATH`, and attaches the SBOM, the scan and the contract directory's `vex/` documents to the image digest as signed referrers. With no tool on `PATH` it attaches nothing and says so. `pactoVersion: "2.6"` adds `publish.artifacts[].scan`: a scan file the build writes, refused with the new code `ScanTooOld` when it is older than the build, or `none` to opt the artifact out. `pacto ci scan` rescans the newest and running versions from their signed SBOMs; the GitHub Action runs it with `command: scan` on a schedule and its new `scan` input installs pinned scanners checked by sha256. Pacto reads OSV, Trivy, Grype, SARIF, OpenVEX and CycloneDX VEX through the registry index, and only evidence a trusted publisher signed counts.
  
  A Stage opts into the `pacto.vulnerabilities` gate with `gates.vulnerabilities` (`minSeverity`, `maxScanAge`). A finding at or above the threshold that no trusted VEX statement or exception covers rejects the promote with the new code `VulnerabilityBlocksPromotion`; no SBOM or scan, a stale scan or only unsigned evidence holds it for a person with `VulnerabilityUnknown`, `ScanTooOld` or `EvidenceUnsigned`. A service's owner accepts one vulnerability in the newest published version until a date at most 30 days ahead with `pacto block plan service/<ref> --accept-vulnerability <id> --until <date> --reason <text>`; an agent writes a draft a person signs.
  
  The promoter reads those exceptions as every client does, from a person the installation's `delivery.identities.signers` name, so a client plan and the promote agree; a client also counts a member of an attested owner under an owner policy. Evidence is judged as the revision's own service, so a per-service pin verifies it. A contract that declares no `image` artifact deploys none and passes. The fleet reads evidence under a budget of its own after the signature checks. The `pacto ci` pull request comment names each changed service's vulnerability verdict: affected, not affected or unknown with the reason.
- afb8709: Profile platform turns on the Evidence Server and the recorder only where their
  prerequisites hold, detects Crossplane, can bootstrap upstream Crossplane on
  request and suggests one provisioning step when nothing reported.
  `pacto fleet providers`, `pacto_fleet_status.providers` and Detected providers
  on Data sources say why each piece is on or off, and
  `installation.provisioning.engine` reads `crossplane`, `adapter`, `none` or
  `unknown`. An explicit `delivery.recorder.enabled: false` keeps the recorder
  off under platform.
- e5f0efc: A platform with Crossplane never hand-writes an offering contract an XRD already describes. The operator reads each XRD and the Compositions that select it without writing to them and pushes it once a minute as an inferred offering, signed with the installation key, to its own `<registry>/pacto-inferred/crossplane-<clusterID>/services`: the XRD's spec schema as the `provisioning` configuration with its bounds and enums kept and every object closed, and the Composition names as the `class` enum. It is on by default with a registry on a cluster-wide operator; turn it off with `crossplane.offerings.enabled=false` (`--crossplane-offerings=false`). The format is public: a contribution whose `pacto.yaml` also declares `service.offering`, `service.summary` and `configurations`, so any tool may push one. `pacto fleet offerings` lists the declared offerings with a drift line when an accepted offering's source changed, and `--inferred` (`pacto_fleet_entities` and the dashboard with `declaration: inferred` and kind `offering`) lists the inferred ones, muted, with their source object, producer and classes. An inferred offering never counts as declared, never satisfies a range, never clears a gate and is never consumable. A person accepts one with `pacto block publish offering/<name> --start inferred:<ref> --detected <detection> --version <version> --owner <team>`, plan first, signed by their Sigstore login, with a declaration naming `inferredFrom: offering:<producer>/<service>@<digest>`, which `pacto validate` refuses with `DECLARATION_OFFERING_MISMATCH` when it names an offering `service.offering` does not; `pacto_block_publish` writes a draft of the `pacto_block_plan` an agent makes with the start `inferred` and the dashboard's offering page offers **Accept this offering**. An open parameter schema is refused with `OfferingSchemaOpen` naming each open path. When both revisions declare `service.offering`, `pacto diff` grades the configuration schema as consumer input. No `pactoVersion` or contract field changes. See [Inferred offerings](https://pacto.run/latest/inferred-offerings/).
- fad8b63: Under `profile: platform`, where Crossplane is served and the Evidence Server and the delivery recorder run, Pacto now creates, updates and deletes the resources that consumers of accepted offerings ask for, through gated delivery Operations of type `delivery.pacto.trianalab.io/provision` (`crossplane.adapter.enabled`, default `true`; `false` removes the adapter Deployment and keeps every XR). The promoter raises one per Stage when the revision running in its environment asks for a change, named `<stage>-provision-<10 hex>`. Its plan lists every create, update, replace and delete with the kind the adapter reported, and five gates judge it: `pacto.provisionTarget` (`ProvisionNotRunning`), `pacto.offering` (`OfferingNotAccepted`, `ProviderCannotSatisfy`), `pacto.parameters`, `pacto.impact` and `pacto.destructive` (`DestructiveNeedsPerson`). A destructive change or a production environment always waits for a person, at any autonomy level, and `Params.PlanDigest` binds every approval to the exact changes. A `Succeeded` provision moves no pointer: the recorder pushes a signed `provision-intent/v1` record on `provisions/<cluster uid>`, and a refused one a signed `provision-refusal/v1`, listed by `pacto delivery refusals`, MCP `pacto_delivery_refusals` and the dashboard's refused list with its code and `Next:` command. `pacto delivery plan --type provision`, MCP `pacto_delivery_operation_plan` and every promote's plan list the changes; the dashboard folds them under Provisioning in the existing plan panel. The adapter runs as its own Deployment with its own ServiceAccount and key, writes only through Crossplane's per-XRD aggregate-to-edit ClusterRoles, creates only objects that do not exist yet, never writes one another manager owns, deletes stateful XRs with an orphaning delete (`deletionPolicy: Orphan`) and refuses the delete of a stateful legacy Claim. It signs `ResourceProvisioned` with its own key, which the operator scopes to that kind in a managed trust config read by the new `pacto evidence serve --trust-managed`. Provisioning reports gain `usageNotReported` (`pacto evidence provisioned --usage-not-reported`; the consumption line reads "not reported by <producer>") and `mismatches` (`--mismatch-path`, paths only; raises `PROVISIONING_NONCONFORMANT` and a conformance line in Resources). An Evidence Server older than this release refuses the two new fields, so upgrade it with the adapter. With the Evidence Server off, the `Provisioner` row and Resources say why. The adapter adopts a wrapped workload (a Helm release or a group of plain objects whose offering renders what runs) read-only until its render matches what runs, reporting the differing paths (`wrap: observe`, raising `WrapWouldChangeWorkload`) and then `ready-to-manage`; the switch to managed is a gated `provision` update with `wrap: manage`, whose managed policies never list `Delete`, so the workload is kept on delete (`deletionPolicy: Orphan`). No contract schema field changes.
- fad8b63: A new building block kind, `producer`, describes what makes an offering: a Crossplane provider, function or configuration package, a chart or a producer Pacto hosts. The new [Producers](https://pacto.run/latest/producers/) page describes it.
  
  - `pacto block plan|publish producer/<name>` plans and publishes a signed declaration at `<registry>/platform/producers/<name>`, with the package and every dependency pinned by digest, the members it installs on resolved to their installation identity and a cloud principal per member, never a credential. Deleting a producer an offering names is `BlockInUse`.
  - A hosted producer starts from a scratch folder or a starter and publishes its Composition or chart in the same signed artifact. A chart from a Helm https repository is an import: its `.prov` is verified against a publisher trusted for producers and the declaration names the chart by digest in your registry.
  - An offering's `producers.yaml` names one producer per environment, where it renders, the object kinds a claim may create and its outputs. Pacto checks those kinds at every depth of the producer.
  - Pacto reads the schema of the exact producer version; an upgrade that drops a field an offering binds is `BlockInUse` and a downgrade that strands a stored CRD version is `VersionConflict`.
  - Pacto generates each provider's least-privilege cloud policy, and `pacto block test producer/<name> --cluster <member> --attached-policy <file>` refuses an attached policy with one extra action.
  - Under profile `idp` the chart runs the producer installer, the one identity that may write Crossplane packages and compositions: it installs the verified producers naming its cluster, pinned and with dependency resolution off. Its ClusterRole holds six resources, and two admission policies keep it to the packages the operator saw verified and refuse any access object a composition or a Pacto-installed provider writes. Set `producers.installer.publishers` to the signers you trust for producers; `producers.installer.enabled=false` removes it and keeps every package.
  - `pacto block get <producer> --detail install [--cluster <member>]`, `pacto_block_get` with `detail: install` and `GET /api/block/get?detail=install` answer the same JSON from one kernel: the producer's version, signer and the offerings that use it, the level of your current cluster (`platform`, `govern` with the manifests a person applies or `observe` with only an agent prompt) and, per member, whether it holds the producer and its cloud identity with the generated policy, never a credential. `detail: schema` answers the field details of the exact producer version on the same three surfaces. A single-cluster installation can name the hub itself as an install target.
  - The installer and the operator verify producers against the chart's trusted root (`declare.trustedRoot`, else `delivery.publishers.trustedRoot`, else public-good Sigstore).
  - The WASM demo serves two producers, the cloud identity of one provider on two members and the producer behind each environment of postgresql through the same block routes.
  - A provision of an offering that names its producers records where each change renders (`rendersOn` and the cluster uid on the Operation's plan) and waits until that cluster holds the environment's producer: `pacto.offering` fails with `ProducerNotInstalled` when the cluster's inventory lacks it and is Unknown while the inventory is unread. A control-plane offering whose connection keys name no `outputs.secretStore` is refused with `ParameterRequired`. A member hands a control-plane change to the hub on its own stream, `provisions/<hub uid>/<member uid>`; the hub verifies it only with that member's recorder key, which the hub's promoter publishes for its provider adapter from the members it approved. The promoter reads the producer packages its own cluster holds.
  - An offering's connection Secret lands in the service's namespace. In platform mode Pacto keeps one `envFrom` patch for it on the Kustomization it created for a managed Stage, and mediation accepts that patch and no other; elsewhere `pacto delivery plan` prints the snippet. Resources reads `wired: yes`, `no` or `unknown` from the workload's references to the Secret, and `no` raises a provisioning attention item. An `identity` output binds the workload's ServiceAccount and injects nothing.
  - Once a claim is Ready the Crossplane adapter compares the kinds it composed with the offering's `creates` and reports each extra kind as `ProducerResourceNotAllowed`; composed resources it cannot read leave the report Insufficient.
  - New refusal codes: `ProducerResourceNotAllowed`, `ProducerNeedsPerson` and `ProducerNotInstalled`.
- fad8b63: Each release now publishes a starter catalog, a new release unit `starter-catalog` at `ghcr.io/trianalab/pacto/starter-catalog`, signed keyless like the external catalog, with every entry signed under `ghcr.io/trianalab/pacto/catalog/`. It holds the offerings `postgresql`, `bucket`, `queue`, `http-route` (served by Envoy Gateway), `certificate` (its validity tunable with `durationDays`, default 90, and `renewBeforeDays` kept below it), `oidc-auth`, `dns-record` and `vcluster`, each with its Crossplane Configuration package, and the golden paths `http-postgres` and `worker-queue`. Every offering schema is closed and tiered and lists its classes as an enum. A published entry version never changes: a pull request that changes one without a new version fails.
  
  `pacto block plan offering --start catalog[:<ref>] --registry <registry>` plans copying a signed catalog into your registry, and `pacto block publish --plan` copies it. The catalog's signature is checked first, against the Pacto release workflow or `--trust-publisher`, `--trust-issuer` or `--trust-key`, and its version must equal the tag named. Each entry is copied by digest with its signatures, never over a repository that holds a tag; golden paths that reference other entries are pointed at your copies and signed by you. Copied offerings are ordinary bundles: discovered, accepted and provisioned like your own. `pacto fleet offerings` gains a `PUBLISHER` column, and the dashboard's Offerings list shows the publisher under each offering name.
  
  Offering schemas gain four keywords: `x-pacto-allowed` closes a field against an installation list (`domains`, `issuers` or `identity-providers`), `x-pacto-dependency` makes a field name another configuration of the same consumer that provides an offering, `x-pacto-below` keeps a numeric field below a sibling, each read with its default when unset, and `x-pacto-refusal` gives a `then` subschema its own refusal code. The refusal catalog gains `HostNotAllowed`, `IssuerNotAllowed`, `IdentityProviderNotAllowed`, `PublicRouteWithoutTLS` and `ParameterNotBelow`, plus `DefaultOutOfRange`, `SchemaTooLarge` and `OfferingRefNotPinned`, and the notes `ALLOWED_LIST_UNCHECKED`, `DEPENDENCY_OFFERING_UNCHECKED` and `SECRET_VALUE_UNCHECKED` (a Secret reference on a field whose value is constrained), which never pass. `pacto validate` and `pacto_check` now refuse an offering whose schema is open (`OfferingSchemaOpen`), nests deeper than 32 schemas or declares more than 256 properties (`SchemaTooLarge`) or has a default outside its own field (`DefaultOutOfRange`), and a value written inline for a sensitive field (`ParameterSensitive`). An offering reference without a digest is `OfferingRefNotPinned`: an error with the new `--profile platform` flag of `pacto validate` and `pacto block check` and a warning otherwise; the provision gate holds such a change for a person. The consume snippet pins the digest and writes a Secret reference for a sensitive field, and a sensitive field set to `{secretKeyRef: {name, key}}` passes the check. A node carries more than one coded rule through an `allOf` of `if`/`then` members. The provision gate checks the allowed lists of the installation each environment targets and refuses a host another service already holds. A golden path whose signature is unknown or unverified holds the create for a person with `BlockSignatureUnverified`.
  
  Provisioning evidence gains two optional fields, `expiresAt` and `reason`, sent with `pacto evidence provisioned --expires-at` and `--reason`; a resource that expires within 14 days raises `PROVISIONING_EXPIRING`, a warning that becomes an error once past. An Evidence Server older than this release refuses the two fields, and a fleet older than this release reads such a report as Unknown, so upgrade the Evidence Server and the fleet with the adapter. A current `Requested` or `Provisioning` report with a reason raises `PROVISIONING_NOT_READY` naming it, a warning, in the fleet, the CLI, MCP and the dashboard. The first-party adapter fills them from an XR's `status.expiresAt` and, when `Ready` is `False`, a `False` condition of the composition's own as `<reason>: <message>` (such as `Composed` `False` with `SecurityPolicyNotServed`), or the `Ready` message of a resource that also reads `Synced` `False`, and resolves an XRD's offering from the annotation `pacto.trianalab.io/offering` before its kind, as the inferred offering mapper does.
  
  Services created from a golden path with `pacto init --from` or `pacto block plan golden-path` start with the golden path's readiness claims as required checks, `not-done` until their owner adds evidence. `pacto block get <kind>/<name> --registry <registry> --setup <provider>` prints the setup steps a block ships for `aws`, `gcp`, `azure` or `generic`.
  
  The operator chart gains, under profile platform and off by default, `platform.gateway.install` (Envoy Gateway and the GatewayClasses `pacto` and `pacto-internal`), `platform.certManager.install` and `platform.externalDNS.install`, each installed through Flux from a chart pinned by digest by the ServiceAccount `<fullname>-idp-installer`, plus the allowed lists `platform.allowed.domains`, `platform.allowed.issuers` and `platform.allowed.identityProviders`, which the operator advertises, the promoter's provision gate checks and the chart renders into the ConfigMap `<fullname>-idp-allowed`, and `platform.member.*`, the operator chart a vcluster environment installs. The operator gains RBAC for OCIRepositories, HelmReleases and EnvoyProxies in the release namespace and for the two GatewayClasses only. No contract schema field changes.
- fad8b63: An offering field can close against a fourth installation list, `x-pacto-allowed: models`, set through the chart value `platform.allowed.models` (the operator and the promoter take `--allowed-models`). The model starter closes its `class` with it, so each environment allows only the models its installation lists; the provision gate refuses any other with `ClassNotOffered` and the model Compositions check the same list again. The cache starter now installs the official Valkey Helm chart, pinned by OCI digest, through Flux, and ships setup steps and an agent prompt for it.
- fad8b63: A restore is now a governed delivery operation, `delivery.pacto.trianalab.io/restore`. It brings back the backup of one configuration, at a snapshot or a point in time, into the namespace the backup came from or a new namespace a person names. Plan and propose it with `pacto delivery plan|propose --type restore --configuration --snapshot|--point-in-time --target-namespace`, or with the `restore_*` fields of `pacto_delivery_operation_plan` and `pacto_delivery_operation_propose`. The new `pacto.restore` gate refuses any other namespace, or a restore the offering does not offer, with `RestoreNotAllowed`, a new refusal code. A restore that replaces objects lists them and waits for a person (`DestructiveNeedsPerson`), and a target Pacto cannot read is Unknown, never a pass. The promoter records a signed intent for the adapter, as it does for a provision, and the Crossplane adapter writes it on the claim as `spec.restore` and keeps it on later updates. Offerings list what they restore under `x-pacto-restore`. The starter `backup` composition restores a Velero backup with a namespace mapping, and the `postgresql` compositions create a new database beside the running one: a CloudNativePG recovery to `recoveryTarget.targetTime` or a named Backup, or an RDS restore to a point in time or from a snapshot.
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
- 21f959b: See the vendors and legacy systems your workloads call, including calls that
  no configuration, trace or contract names. The node agent now reads the DNS
  answers its pods receive (UDP from port 53, at most 512 bytes) on the same eBPF
  attach and with no new capability, and names each connection `host` from its
  own workload's answers; a shared CDN address stays unnamed. To make room for
  names in the node status, the node-wide connection cap drops from 4096 to 3072.
  The operator writes the named calls that leave the cluster to
  `status.observedEgress` (at most 32 per Pacto) with
  `status.observedEgressCoverage`, which counts the nodes with an agent and says
  why it is partial; the Pacto status format becomes 4. Istio, Linkerd and
  Hubble telemetry add calls to external hosts from the mesh source. With
  `controller.egressGatewayLogs=on` the operator reads the access log tail of
  the Istio egress gateways in `istio-system`, through a Role there that grants
  `pods/log get`; the default `auto` reads nothing and proposes the value.
  Cilium `toFQDNs` rules that select a workload become inferred `ciliumFQDN`
  external uses, which never clear a gate. Every call joins the External the
  catalog names, observed and partial egress coverage turns external answers
  partial. The `kernel-egress`, `istio-egress`, `cilium-fqdn` and
  `egress-gateway` rows show in Detected providers, `pacto fleet providers`,
  `pacto_fleet_status` and `GET /api/sources`.
- e5f0efc: External systems list the managed resources Pacto read for them: Crossplane, ACK, Config Connector and ASO objects the operator lists, Terraform and OpenTofu states (remote ones listed in `controller.terraformStates`, a local file with `pacto fleet --tf-state`) and the cloud inventory once `controller.cloudInventory` names `aws`, `gcp` or `azure` (default `"off"`). Pacto keeps only each resource's type, name, account, region and engine and reads no Secret; a workload that names a resource's connection Secret becomes its consumer through an inferred `connectionSecret` use. Each resource reads through an offering only when a verified, current `ResourceProvisioned` record from the offering's provider names it, and outside contract otherwise; the Overview shows "Resources through offerings", the fleet map badges external systems with resources outside contract and `pacto fleet entities --outside-contract` (MCP `outside_contract`) lists them. `pacto block plan service --start external:<identity> --offering` (MCP `pacto_block_plan` start `external: {identity, offering}`, refusal `OfferingInvalid`) records the offering a claimed system is meant to join as display-only metadata. The observed engine is published as `run.pacto.external.engine` on the inferred contract, and a move between engines raises `EXTERNAL_CHANGED`. The external catalog gains an `inventory` key and the ACK, Config Connector and ASO kinds, so the default catalog digest changes. The chart grants `list` only on the catalog's managed-resource kinds the cluster serves at install or upgrade, plus Crossplane XRD composite and claim kinds, and a group served later raises `MANAGED_GROUP_UNREAD` until `helm upgrade`. Repository discovery proposes Terraform backends as `TERRAFORM_BACKEND`. No contract schema field changes.
- fad8b63: Under `scope: namespace` the chart renders no composition installer (no ServiceAccount, Role or RoleBinding `pacto-composition-installer`), as it renders no Crossplane adapter and no producer installer there, and `platform.compositionInstaller.namespaces` does nothing. `pacto block plan environment-offering/<name>`, `pacto_block_plan` and `POST /api/block/plan` refuse an environment planned against an installation that advertises scope namespace with the new code `EnvironmentNeedsPlatform`: environment offerings need profile platform at scope cluster.
- 37afd43: The platform map is the one store of the ladders. The chart value `delivery.environments.ladder` only seeds an installation: until a person publishes a platform map the promoter follows it and offers it, as `seed` in the `pacto-delivery-environments` view, as the first map to sign with `pacto block plan ladder --values`. Once a map is published, the view's declared ladder, the readiness gate and every production check read the map alone, and the published policy's `productionEnvironments` no longer adds the chart ladder's last rung.
- 37afd43: With no installation `vulnerabilities.scanMaxAge`, the `pacto.vulnerabilities` gate compares a Stage's `maxScanAge` against the 168h default, so a Stage never loosens past it. The operator advertises `vulnerabilities.scanMaxAge` in its detected ConfigMap (`--vulnerability-scan-max-age`), and `pacto fleet affected`, `pacto_fleet_affected` and `GET /api/fleet/affected` apply it when a query names no scan age; every answer names the age it applied in `maxScanAge`.
- 37afd43: The `pacto.vulnerabilities` gate reads installation defaults from the new chart values `vulnerabilities.severityThreshold` (`critical`, `high`, `medium` or `low`, default `critical`) and `vulnerabilities.scanMaxAge` (a Go duration, default `168h`), published in the delivery policy so the promoter, the CLI, MCP and the dashboard plan alike. A Stage's `gates.vulnerabilities.minSeverity` and `maxScanAge` are now optional overrides that apply only where they are stricter: a looser value is ignored and named in the verdict, whose citation names the `minSeverity` and `maxScanAge` it applied. Changing the defaults needs a person (`SettingNeedsPerson`).
- 37afd43: The operator observes a required configuration that no binding gives the workload, such as one backed by the starter `http-route` or `certificate` offering, through the signed provisioning report of the resource its offering provisioned. It reads the reports from the Evidence Server it runs with the same reader the promoter and every client plan with, and matches them to the Pacto's revision, the configuration and the environment the Pacto runs in by the rules the fleet shows each offering use with. A Ready report makes the configuration Compliant; a Failed or Deleting report makes it NonCompliant with `CONFIGURATION_ABSENT` and the provider's reason; a resource still Requested or Provisioning, or no report that speaks for it, keeps it Unknown. So a promote whose configurations are all provisioned concludes Verified with no person accepting the unknown, the dashboard, the CLI and MCP read the same state, and `pkg/fleet` gains `ConfigurationsProvisioned`. Behaviour change: such a configuration read Unknown (`OBSERVATION_UNSUPPORTED`) whatever was provisioned; it still does while the Evidence Server is off. The environment is the Pacto's `delivery.pacto.trianalab.io/environment` label, which the Kustomization or HelmRelease Pacto creates for a managed Stage, member Stages included, now stamps on every object it applies through `spec.commonMetadata` (an existing one gets it on its next wiring); a workload applied by hand falls back to the environment of the Stages of its service in its namespace, and reads Unknown, naming those Stages, when they deliver to several environments. Pacto supports Flux 2.10.1 or later, the release the chart vendors and every kind scenario now installs: on an older Flux whose HelmRelease schema lacks `spec.commonMetadata` (read through OpenAPI discovery), a chart Stage's unlabelled workload reads its environment Unknown, naming the Flux helm-controller it runs, instead of falling back. No chart value, RBAC, CRD or contract field changes.
- fad8b63: Pacto wires a connection only for what an offering's outputs declare. `producers.yaml` names the Secret a claim's keys land in with `outputs.secret` (`{name}` stands for the claim's resource name) and, when the workload reads a key under another name, `outputs.keyMap`; a file that declares only `outputs` names no producer. The connection patch on a managed Stage's Kustomization, the plan's snippet and the provisioning intent all read that Secret: an `envFrom` entry for a Secret read whole, an `env` entry per key when a `keyMap` renames keys. The starter `postgresql`, `oidc-auth` and `cache` offerings declare the Secrets their Compositions write (`<resource>-app`, `<resource>-oidc-client`, `<resource>-valkey-auth`); `http-route`, `certificate` and the other starters declare none and get no connection. A configuration whose offering declares no outputs is noted with the new info code `ConnectionOutputsUndeclared` by `pacto check`, `pacto validate` and the provision plan of `pacto delivery plan`, `pacto_delivery_operation_plan` and the dashboard, which list it under `provision.notes`; each provision change carries its `connection`. Behaviour change: a claim of an offering that ships no `producers.yaml`, or one whose outputs name keys but no `outputs.secret`, no longer gets an `envFrom` entry for a Secret named like the resource. Declare `outputs.keys` and `outputs.secret` in the offering to keep it wired; `ConnectionOutputsUndeclared` names every configuration that lost it. The Operation CRD gains `status.plan.provision.notes` and `changes[].connection`; no contract field or `pactoVersion` changes.
- 37afd43: A Stage opts into the `pacto.errorbudget` gate with `gates.errorBudget` (`min`, `source`): a promote holds for a person to approve while less than `min` percent of the service's error budget remains in the environment, with the new code `ErrorBudgetLow`, and to accept the unknown while no source answers, with `ErrorBudgetUnknown`. An unknown budget never passes. A `progressive` gate block's `budget` and `budgetSource` now judge the same budget once its waves pass, and `pacto block plan` refuses a `budgetSource` Settings does not list.
  
  The budget comes from your SLO source, configured as a provider of `delivery.gates.providers`: `prometheus` (a PromQL query), `grafana` (the same query through a Prometheus data source) or `openslo` (OpenSLO SLOs over Prometheus queries). When none is configured, a `mira` provider with an `objective` answers from Mira's error ratio. The promoter writes the budget it read, with its source, query, `asOf` and completeness, to the Stage's `status.errorBudget`, shown on each Stage row of `pacto delivery status`, `pacto_delivery_status` and `GET /api/delivery/environments`; the plan carries the budget it judged as `errorBudget`.
  
  A service's fleet read carries each Stage's error budget on request: `pacto fleet get --error-budget`, `pacto_fleet_get` with `errorBudget` and `GET /api/fleet/service?errorBudget=true` answer `errorBudgets`, read as you, with why when they could not be read.
- 37afd43: A Stage opts into the `pacto.waves` gate with `gates.waves` (`waves`, `sizes`, `wait`): a promote moves through waves of the Stages that deliver the service to the same environment, ordered by cluster, namespace and name. A Stage of a later wave waits with the new code `WavePending` until every Stage of the waves before it verified the version and the wait passed, then moves on its own; a version that failed on one of them holds the promote for a person to approve the next wave with `WaveFailed`; Stages Pacto cannot list, or a verification time it did not record, hold it for a person to accept the unknown with `WavesUnknown`. A ladder step declares the same waves with a `progressive` gate block, which gains `sizes` and `wait`.
  
  The plan carries `waves`, every wave with its Stages and the one the Stage is in, on `pacto delivery plan`, `pacto_delivery_operation_plan` and `POST /api/delivery/plan`, and the verdict travels in each Stage's signed record. The promoter now writes `status.verifiedAt` on a Stage when an operation verifies there. `pacto delivery plan --detected`, the MCP plan tool and the dashboard read the Stages of the hub's members through the promoter's own reader, so a client plans the same wave the promoter does.
- 82fdd3a: Retiring a stateful offering still keeps its data (`deletionPolicy: Orphan`), and now says exactly what it keeps. The `provision` plan lists, per configuration, the objects the resource composed under `kept`, a `DATA_KEPT` note names the next step, the `pacto.destructive` verdict in the operation's record lists them, and the Crossplane adapter's signed `Deleting` report carries them under `composed`. `pacto delivery plan` and `pacto delivery get` print `keeps <objects>`, and the dashboard shows it on the change.
  
  The new operation type `delivery.pacto.trianalab.io/delete-data` (`pacto delivery plan --type delete-data --configuration <name>`, `delete_data_configuration` over MCP, `deleteData` on the dashboard API) deletes exactly what the adapter's report of that retire lists. A person always approves it (`DestructiveNeedsPerson`); an agent may propose it but never approve it. A configuration that is not retired, or whose retire kept nothing, is refused with `NotFound`. The adapter deletes each listed object only while it still carries the service's and environment's labels and no controller owns it, and never from a member's hand-off stream. The chart's new ClusterRole `<fullname>-crossplane-adapter-data` aggregates the roles labelled `pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"`, with which the platform team grants `get` and `delete` on the kinds its offerings compose; the chart binds it by RoleBinding only in the namespaces `crossplane.adapter.dataNamespaces` lists, never cluster-wide and never in an environment's own namespace.
- 37afd43: The promoter publishes the cluster it runs in on each Stage as `status.cluster.id` (the kube-system namespace uid), where a caller bound in the Stage's namespace can read it. `pacto delivery plan`, the stdio and remote MCP servers, the dashboard and its `/mcp` plan on it first, then on the cluster id the server reads, then on the caller's own read of kube-system, so a namespace-bound agent or person plans a provision that renders on the workload cluster with the same plan digest the promoter computes, instead of being refused `PlanStale`. The plan digest still binds the render cluster. The Stage CRD gains `status.cluster.id`; no RBAC changes.

### Patch Changes

- 1fad55f: The operator asks Argo CD to drop its cached render whenever an Application's gate changes, not only when its `pacto.trianalab.io/gate` annotation does. A namespace or object-label selector that starts or stops matching, and a change in the operator's own impact verdict, now each patch one hard refresh, so an Application that falls under a gate is never served a render Argo CD cached while it was ungated. The refresh is sent after the adoptions statement that lists the change is pushed, so the render it triggers reads that statement. `pacto.trianalab.io/gate-refreshed` now records the gate the refresh was for: the step (`impact` or `oci`), then the verdict after a colon, such as `impact:clear`. After an upgrade, each gated Application is refreshed once. The Flux gate already judges every declared object each resync, by annotation or selector, and is unchanged.
- e5c4d31: Every count the dashboard shows has one server source that counts the same list it draws. An offering's consumers carry `services`, the distinct services that use it, beside `total`, which counts one row per consumer, provider and relationship type. An impact answer's consumers carry `directByOutcome`, the direct callers by outcome, so "N of M callers are incompatible" never counts one page. A vulnerability answer's summary carries `dependents`, the very services its `consumers` count. A known error budget below its gate's minimum is now a Fail verdict instead of an Unknown one: the promote still holds for a person to approve, and the operator's refusal message names the gate that refuses outright, never the held budget. In the browser demo every operation a person asks for leaves a record in the Audit log, a view-only person (Val) is in the person menu and the picked person survives a reload, and the tab runs on one fixed epoch so every time it shows reads the same on each load.
  
  An agent's `pacto_block_publish` on a server that holds no signer for it now refuses `SignerUnavailable` at `intent_digest` with the plan a person publishes (`pacto block publish --plan plan.json`), instead of `BlockSignatureUnverified`. `pacto_capabilities` answers one `writes` field with `writesReason`; `caller.writes` is gone. A `pacto_block_plan` refusal names the argument (`owner`, not `--owner`) and its next step is the caller's own call plus the missing argument, and a refusal whose next tool this server does not serve says how to reach one that does. `pacto_block_list` with no registry refuses `NoRegistry`, and one whose index cannot be read `RegistryUnreadable`. `pacto_edit` warns when `offering` makes a service a provider with no parameter a team could set, and names `add_configuration_refs` as the way to use an offering. `add_dependencies` writes `required: true` when left out, the schema's default. `pacto mcp --delivery` with no cluster starts without delivery and says so. `pacto block starter` with no catalog of its own exits non-zero and names `--catalog`. `pacto impact` lists each breaking change and the bump the new version needs. `pacto validate` ends with `pacto impact --running <dir>` and `pacto init` with the `pacto validate` that checks what it wrote. The golden path refusal of a create names `<team>` and `<registry>` placeholders and a local folder as it is. The help of `pacto block plan` and `pacto block list` names every kind, and `pacto dashboard --help` names the views it has today.
- 9187738: The adoptions statement the operator publishes in the cycle that records a gate removal now opens. The removal was written as free text (`GateRemoved: …`), which `TargetAdoptions.Check` refused, so `OpenTargetAdoptions` (and the Argo CD plugin) could not read the whole statement for that cycle. A removal now reads `unverified: GateRemoved`, a new delivery refusal code, and the refusal beside it still names the manager that last wrote the annotations. The reasons the operator writes and the reasons `Check` accepts come from one list, `delivery.GateReasonCodes`, built with `delivery.GateReasonOf`; `delivery.GateRemoved` replaces `delivery.GateRemovedReason`.
- 82fdd3a: An intent the recorder signs before it has anchored the stream's approvals repository (a recorder that just started reconciles Stages and operations at once) now names the anchor it makes itself, so a person's keyless decision can answer it; when the anchor cannot be made the intent names none, as before. In a namespace `platform.compositionInstaller.namespaces` lists, a Secret, ConfigMap or ServiceAccount another controller owns (External Secrets, the OpenTelemetry Operator) is that controller's write even when it copies `crossplane.io/composite` from its custom resource: Crossplane never adopts an object another controller controls.
- 82fdd3a: An intent record now says which approvals repository it names (`status.intentRecord.approvals`). When an operation was held before anyone could approve it keylessly (a member's first signer listed after its autonomous Stage raised the promote), the recorder records its intent again once the stream anchors its approvals repository, unless a decision was already recorded on the first, so a person's signed decision can answer it. The producer installer's composed-access policy guards an access kind carrying the composed label when Crossplane core writes it; an operator a composition drives (the OpenTelemetry Operator's collector ServiceAccount) writes under its own account.
- 82fdd3a: The Operation CRD admits the `delivery.pacto.trianalab.io/delete-data` type: the API server refused every delete-data a person proposed, so the data a retire kept could not be removed.
- 82fdd3a: A retire that keeps its data (deletionPolicy Orphan) now keeps it. The Crossplane adapter pauses the composite before the delete, deletes it once Crossplane reads it paused and resumes it once the garbage collector has orphaned what it composed. Before, a compose in flight could put back the owner references the collector had just stripped, and the collector then deleted the kept objects as soon as the composite was gone. A persistent environment's releases and a stateful configuration's volumes now outlive the retire, unowned, until a person's delete-data removes them.
- 82fdd3a: The delivery promoter may now read an environment's VCluster composite (`get` on `vclusters.catalog.pacto.trianalab.io`). Retiring a temporary environment deletes its namespace once the environment's composite is gone. Without that read, the promoter could not tell whether the composite was gone, so it waited the whole ten-minute bound and then deleted the namespace while the virtual cluster's pod still held its volume claim.
- 82fdd3a: A Stage's registry watch reads an unsigned version's signature again on its next pass, so a release that pushes its artifact before it signs it is published as soon as the signature lands. A failed signature read still waits five minutes before it is read again.
- 37afd43: Every comma-separated flag of the operator, the promoter, the Crossplane adapter and the producer installer now trims its items and drops blanks the same way, so `a, b,` reads as `a` and `b`. Before, `--dashboard-oidc-extra-scopes` and `--dashboard-repositories` kept a leading space and an empty item, and the member allowlists, the dashboard badges and the adapter's provider repositories kept the leading space. The list flags also repeat now.
- 37afd43: The delivery promoter and recorder serve metrics with the operator's settings: HTTP/2 off, and `--metrics-secure`, `--metrics-cert-path`, `--metrics-cert-name`, `--metrics-cert-key` and `--enable-http2` as on the operator. The chart value `delivery.metrics.secure` (off by default) serves both over HTTPS, authenticates and authorizes each scrape, grants the promoter and recorder the TokenReview and SubjectAccessReview they need, scrapes the ServiceMonitors with a token and renders a `<fullname>-<namespace>-metrics-reader` ClusterRole to bind your Prometheus to.
- 37afd43: The managed dashboard, Evidence Server, provider adapter and producer installer now pull their images with the chart's `global.imagePullSecrets` and `imagePullSecrets`, as the node agent already did, so they start from a private registry. The operator takes them as `--image-pull-secret` (repeatable); `--node-agent-image-pull-secret` is a deprecated alias that adds to the same list.
- 37afd43: A Stage that the promoter freezes for a stream conflict no longer gets an automatic promote raised in the same reconcile. Every status write the promoter makes to a Stage now reaches the rest of that reconcile, so a later step reads the freeze it just wrote.
- 37afd43: The provider adapter and the producer installer now server-side apply their objects as their own field managers, `pacto-operator-adapter` and `pacto-operator-producer-installer`, in place of the Evidence Server's `pacto-operator-evidence`. On the first sync after the upgrade the operator hands each object over, so a field a later release stops setting is removed rather than kept by the old manager.
- 82fdd3a: A restore of a configuration whose offering implements an interface carries the adapter and Composition the offering binds, so its approved intent renders as planned and reaches the adapter (it was refused as moving the resource to another adapter). The chart's cert-manager owns each Secret it issues by its Certificate (`enableCertificateOwnerRef`), so retiring a certificate offering deletes its TLS Secret. The model offerings compose their internal Gateway even before Envoy Gateway runs its proxy, and read unready until it does, instead of refusing with InternalGatewayNotServed (the proxy exists only once its Gateway does). The oidc-auth envoyGateway adapter declares the ConfigMap, Backend and BackendTLSPolicy it composes for a provider behind a private CA.
- 82fdd3a: The starter catalog's `backup` offering now works on Crossplane v2. Its XRD is an `apiextensions.crossplane.io/v2` XRD with `scope: Cluster`: for each service, configuration and environment that asks for a backup, the Pacto Crossplane adapter writes one cluster-scoped `Backup`, named after the service's namespace and the request and labelled `pacto.trianalab.io/namespace` with that namespace, and the composite composes the Velero Schedule, and the Restore of a governed restore, in the `velero` namespace, where Velero reads them. The `Backup` reads Ready once the Schedule is enabled and carries the `schedule`, `phase` and `restore` status. An installation that applied an earlier `backup` package deletes the XRD `backups.catalog.pacto.trianalab.io` and its composites before it applies this one, since a CRD keeps the scope it was created with. The Crossplane adapter now writes the XR of any Cluster v2 XRD cluster-scoped (named by the new `delivery.ClusterResourceName`), reports, observes, sweeps and deletes it by that name, and the provision impact gate reads the reports of such a composite. The conformance kit renders the composite of a Cluster XRD cluster-scoped, labelled with the fixture namespace (`adapterkit.LabelNamespace`).
- 21f959b: The dashboard shows the whole fleet on one map with its problems on it, from
  40 services to 10000. The Overview leads with the map, the declared ↔ observed
  match and contract completeness, with the attention list beside the map; the
  Operational graph page is the same map on the whole page. The map zooms from
  groups to services, names and details, groups by domain, owner team or
  environment, switches between what is declared, observed or both and focuses
  any service on its callers and callees. Needs attention leaves the navigation:
  `#/fleet/attention` links open the Overview with the list filtered.
  
  `pacto fleet map` and the MCP tool `pacto_fleet_map` give the same answers.
  `pacto validate`, `pacto_check`, `pacto fleet get`, `pacto fleet status`,
  `pacto fleet overview` and the matching fleet tools return contract
  completeness: how much of each service its contract declares, in eight
  sections, where unknown and inferred never count as declared.
- fad8b63: A contract at pactoVersion 2.5 or later that still declares `publish.artifacts[].build` gets the finding `PUBLISH_BUILD_DEPRECATED` at severity warning, as `pacto validate` already reported it. The code was missing from the finding registry, so the operator stamped it as an error, read the running service as NonCompliant and failed the post-deploy verification of every promote of such a contract.
- fad8b63: A service whose publish section `pacto ci --publish` derived is now delivered by the installation ladder. The published bundle keeps the contract as written, with no publish section, so its inferred record (`pacto.inferred.yaml`) now names the deploy artifact the derived section published (`publish.artifacts[manifests].ref` or `publish.artifacts[chart].ref`), and the promoter reads it when the contract declares none. Before, the ladder skipped such a service and gave it no Stage.
- fad8b63: The `pacto.contract` and `pacto.runtime` verify gates now read the workloads the operator's linker evaluated with no Pacto, so a service delivered with no Pacto object gets a verdict instead of staying Unknown. The promoter reads the `linked.json` key of the operator's detection ConfigMap (new flag `--linked-configmap`, set by the chart, which grants `get` on that one ConfigMap) only when the linker's field manager owns it and it is no older than three link cycles, and counts only workloads linked by image digest: a link by annotation names a contract but does not prove the running image is the published one, so it never verifies.
- 21f959b: pacto ci --publish keeps the owner and the accepted ranges a person declared
  in the registry with pacto block publish until the repository's pacto.yaml writes
  them. The owner is carried only when the owner rule accepts the declaration,
  and a range only when an owner of the service signed it. A counted
  declaration is the baseline the next derived version is measured from, so
  the first CI publish after a declaration no longer stops at no verifiable
  baseline. The published pacto.inferred.yaml cites the declaration under
  inputs.declaration, and the plan prints and returns (carried, in JSON) each
  carried, overridden or dropped field. A plain pacto publish carries nothing
  and says which declared fields the new version leaves out. The fleet field
  provenance of a carried field names the declaration it was carried from.
  pkg/publish gains VerifiedBaseline, FollowsBaseline, NotCounted and
  Derived.BaselineRecord, and DeriveInput.Verify receives the tag.
- 21f959b: pacto block plan service --start workload:<name> names the service's source repository and folder, and how it
  found them, in the new declaration.repository block of pacto.inferred.yaml:
  from a verified keyless signature or signed SLSA provenance attestation, the
  GitOps source, the image's org.opencontainers.image.source label or a
  --repo-map file, with --repository and --folder overriding every source.
  pacto block publish --pr then commits the bundle's pacto.yaml and
  pacto.inferred.yaml on a new branch and opens a pull request on GitHub,
  GitLab, Bitbucket Cloud or Gitea/Forgejo with your own Git token, from the
  host's environment variable or git credential fill. An unsigned label, an
  agent's repository and a public repository need a person's --repository.
  Only the CLI opens the pull request, and an HTTP server refuses it with
  PullRequestNeedsLocalToken. The dashboard Declare panel shows the --pr
  command and never holds a Git credential. pkg/publish gains
  ProvenanceSigners.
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
- e5f0efc: A Backstage catalog Pacto reads now also gives its software templates
  (`scaffolder.backstage.io` Template entities) as inferred golden paths. They
  show as muted rows on the dashboard's Golden paths page, under
  `pacto fleet entities --template` and as `inferredTemplates` in
  `pacto_fleet_entities` and `GET /api/fleet/entities` with `template: only`,
  each with where and when it was read, an "Open in Backstage" link for a
  configured catalog and the block's completeness. `--declaration inferred`
  keeps only those. An inferred golden path is never signed, never counted and
  never offered by `pacto init --from`, a `golden_path` start of `pacto_block_plan` or Create service, which
  refuse a `template:` reference with the command that accepts it.
  
  `pacto block plan golden-path --start inferred:<namespace>/<name>` with
  `--backstage-url`, `pacto_block_plan` with that start and the dashboard's Accept as golden path
  button plan a contract-only golden path at `<registry>/<name>` that declares
  `service.template`. Only a template from the configured catalog is accepted,
  only into a repository with no version yet, and on a shared dashboard only by
  a person who may `update pactos` in the installation namespace. New refusal
  codes: `TemplateNotFound`, `TemplateCatalogUnset`,
  `TemplateCatalogUnavailable`, `NameInvalid`, `NameTaken` and
  `TemplateSourceUnverified`.
  
  Detection now reports the Backstage row as `not detected`, partial, when no
  Backstage runs in a watched namespace; the dashboard hides that row when
  `dashboard.backstage.url` is set. `backstage.ReadCatalogPage` returns a
  `CatalogRead` struct with the facts, templates, next cursor and trimmed flag.
  No contract schema or `pactoVersion` change.
- fad8b63: The dashboard gets the installation's Sigstore trusted root (`declare.trustedRoot`, else `delivery.publishers.trustedRoot`) whenever one is set, also without `registry`, and verifies the registry signatures it shows with it, so it reads a signature as `pacto fleet --trusted-root` and the promoter do.
- 106769d: A break-glass now asks for at least 10 minutes. The apiserver issues no ServiceAccount token that expires sooner, so a shorter break-glass was approved and then failed at the hand-over; it is now refused `ParameterOutOfRange` when it is proposed, and the chart refuses a `delivery.breakGlass.windowMinutes` under 10.
- 106769d: Deleting the platform map, or a plan that drops a ladder from it, is now refused `LadderInUse` while a service the map's assignments place on that ladder still follows it. A service whose contract was not read, a label rule over labels Pacto does not read and a service you cannot see count. Removing a placement is refused `EnvironmentInUse` while the platform map still lists the environment it places. `pacto block plan environment-offering/<name> --start import:<ref>` imports an environment offering another installation published, judged and copied as an offering import is, and `pacto block plan policy/<name> --start import:<registry>/pacto-gates:<gate>-<n>` reads a gate another installation signed, judges its signer against `blocks.publishers` and plans it as your own gate. The pointers the promoter creates now carry the `pacto.trianalab.io/source` annotation and the `block-version` label of the version each promote points them at.
- 37afd43: CLI help, MCP descriptions, API descriptions, refusal messages, CRD
  descriptions and the docs now use one name per concept and no serial comma.
  The fleet MCP instructions say which consumers a problem affects, and the
  refusal for a block whose users Pacto cannot check names the block's kind.
  A new architecture test (`TestVocabulary`) holds the vocabulary on every
  surface.
- 37afd43: An agent completes every journey over MCP alone. Where its identity registers them, the MCP instructions name `pacto_delivery_operation_propose` and `pacto_delivery_cancel`, so an agent finds the propose step without reading the tool catalog. An agent that proposes a type it may not raise, such as break-glass, is refused `NotPermitted` before any Operation is created, as its plan predicts, instead of creating an Operation admission rejects. The refusal reads "an agent may not raise ...: ask a person to propose it" in the plan, at propose and in the operator's admission, where it read "a agent actor may not raise".
- 37afd43: Delivery records and accepted evidence records name themselves with the registry index's shared annotations (`io.pacto.action`, `io.pacto.actor`, `io.pacto.object` and the created time), so the audit log lists a delivery operation with its type, who asked, its service and when it finished, and an accepted evidence record (usage and cost figures included) with its producer, service and acceptance time. Every other delivery record and a publish refusal name their kind as the action and their time where they carry one. The index folds these records past its window by that time instead of keeping them in full. The keys have one home, `pkg/ociindex`.
- 37afd43: The chart's values and docs name `scope: namespace` where they still said profile hardened or profile default: a member under scope namespace runs no review channel, the namespace guard renders only under profile platform with scope cluster, and member requests run wherever delivery renders with a `registry` under scope cluster. A helm-unittest suite pins a member at every level.
- 37afd43: Production is the end of a declared ladder (the platform map, or the chart seed), or a rung the policy or its name declares production. A rung a person confirmed beside the ladder, such as `preview`, ends none, so the autonomy ramp lifts it with the other rungs below production, and a temporary environment never ends a ladder.
- 09d3ae0: Each periodic cycle of the operator's sub-components (the linker, settings, the dashboard, the Evidence Server, the node agent, the revision mirror and the composition installer) now has a deadline of two intervals. A cycle that hangs, such as a linker cycle stuck on an API server call, is cancelled at the deadline, logged as `<component> cycle passed its <deadline> deadline` even when the cycle swallows the cancellation, and retried on the next tick. Before, a hung cycle could stall the loop until the operator restarted, so `linked.json` went stale and the fleet read the `kubernetes-linked` source as stale.
- 37afd43: One rule now holds a core Secret a producer composes, before apply, in the conformance kit's render and live legs and in the provider adapter after apply: it is allowed only when it is the connection Secret the binding's `outputs.secret` names (`{name}` stands for the composite's `metadata.name`). Any other composed Secret, an internal one included, is `ProducerResourceNotAllowed`. Behaviour change: outputs that name keys but no `outputs.secret` allow no composed Secret, so a hosted producer passes `offeringOutputs: {keys: [...], secret: "{name}"}`, and a Secret a Release's chart template composes is refused whatever the outputs declare. An adapter drafted from a brownfield platform declares the `outputs.secret` its Compositions name, read from a patch of the composite's `metadata.name` as is or through one string `Format`. A canonical interface that lists the core Secret in `interface.creates` is refused at validation with `ProducerResourceNotAllowed`: a Secret comes through `outputs.keys`. The starter `bucket` adapter `seaweedfs` declares `outputs.secret: "{name}-s3"` and no longer composes its `<name>-s3-identities` Secret: its Deployment writes the server's identity file into memory from the connection Secret's credentials. The starter `vcluster` adapter declares `outputs.secret: "{name}-kubeconfig"` and names its kubeconfig Secret after the composite, except for an environment's composite in `pacto-environments`, which keeps `<environment>-kubeconfig`. Both now give a consumer's workload a connection.
- 09d3ae0: The managed dashboard no longer restarts while a fleet build starves it of CPU. Its liveness probe waits 5 seconds for `/health` and restarts the pod only after three misses in a row, which still catches a real hang; the readiness probe is unchanged. `dashboard.resources.requests.cpu` defaults to `100m`, up from `50m`, the controller's and the promoter's request, still with no CPU limit. A release upgraded with `--reuse-values` keeps its earlier request.
- afb8709: An automatic Stage that is not Ready no longer raises a promote: it would
  only be refused, and each refusal named the next promote anew, so the
  promoter raised one rejected promote and signed record after another. The
  reason the promoter waits now says the Stage is not Ready and why. The Flux
  pointer Pacto creates under `profile: platform` sets `spec.insecure` when the
  promoter reaches its registry over plain HTTP.
- 09d3ae0: Retiring an environment that no revision declares any more now deletes its composite. The delete the promoter raises reads the offering from the environment's creation record, so the Crossplane adapter finds the kind to delete; before, it named no offering and the composite stayed.
- 09d3ae0: A delete of an environment whose offering Pacto cannot determine now waits for a person instead of being handed off: the offering gate is Unknown with `EnvironmentDeleteNeedsPerson` and names what is missing. The Crossplane adapter no longer drops a change whose kind it cannot find: it signs an Insufficient report about the revision the object last served, and logs an error when it has none to report about.
- 09d3ae0: A cluster an environment offering produced now joins its hub even when the Crossplane adapter reports its composite again. The adapter's report of a composite that is Ready again, or that names its cluster only after it read Ready, carries that cluster, and a cluster that appears or changes is reported on the next tick. The recorder logs why an automatic join waits while the newest report is missing, not Ready or names no cluster.
- 09d3ae0: The Crossplane adapter and `pacto evidence provisioned` and `pacto evidence usage` sign a consumer revision named `<repo>:<tag>@<digest>`, as Flux stamps a published artifact's contract, as `<repo>@<digest>`. The digest names the revision and the tag is dropped. Before, the Evidence Server refused such a report with `contract_ref_rejected` and the adapter dropped it, so a provisioned resource never showed its ResourceProvisioned evidence.
- 332555a: Build with Go 1.27.5 (was 1.27.4) everywhere it's pinned (both modules, `go.work`, both Dockerfiles) and `golang.org/x/net` v0.64.0 (was v0.62.0) for GO-2026-7037, GO-2026-7038, GO-2026-7039, GO-2026-7049, GO-2026-7051 and GO-2026-7052, `net/http`, `mime/multipart`, `encoding/json` and IDNA vulnerabilities reachable from Pacto's code. No source changes.
- 106769d: The promoter judges vulnerability exceptions under the chart's `declare` owner policy, the one the operator publishes to clients, so `pacto.vulnerabilities` reaches the same answer as the CLI, MCP and dashboard: a member of the owner's team, or of the team the bundle's record attests when the contract declares no owner, accepts. The chart passes it to the promoter as `--owner-policy` from the publishers ConfigMap.
- 37afd43: Release-C security audit fixes. The promoter dials a gate provider on a loopback, private, shared (`100.64.0.0/10`), `0.0.0.0/8`, unique local or link-local address (cloud metadata endpoints included), or an IPv4-mapped, NAT64 or 6to4 form of one, only when the provider sets `allowPrivate: true`; it checks the address after name resolution, and a refused provider's checks are Unknown. It also sends a provider through an HTTP(S) proxy only with `allowPrivate: true`, since the proxy picks the address; list the host in `NO_PROXY` instead. A provider inside the cluster now needs `allowPrivate: true` in `delivery.gates.providers`. The operator's ClusterRole writes only the `pacto-dashboard` ClusterRole and ClusterRoleBinding, by name, and no longer lists or watches any. A local dashboard answers every state-changing route (`POST /api/refresh` and `/api/fleet/impact` included) only with its launch token, the CSRF header and a same-origin Origin, from a loopback address. The dashboard's OpenAPI document declares the session cookie, launch cookie and CSRF header its state-changing routes need, with no alternative that needs none. Release workflows pass dispatch inputs and event fields to shell through `env`, and a recovery refuses a `source_sha` that is not a full commit SHA. An offering parameter that sets labels, annotations, `hostPID`, `hostIPC`, `automountServiceAccountToken` or the kind, API version or namespace of a provider-kubernetes Object's manifest is treated as a field that grants access, as is a free object or list parameter whose field holds one or is unknown: it needs a const or a tunable enum (`TierNotTunable`) and a person to publish (`ParameterPrivileged`). A test render redacts the data of a Secret at any depth, such as one inside a provider-kubernetes Object or a List. The promoter reads at most 1 MiB of a gate provider's verdict answer, and a larger answer is Unknown. A golden path upgrade (`upgrade-origin`) never writes a file under `.git`, as creation never did: it is listed as `OriginUpgradeConflict`. A starter model reads Ready only once Envoy Gateway accepted its caller-identity and quota policies, so a gateway that cannot enforce the per-caller quota never reports a ready model. `pacto mcp` refuses a copy of Pacto's own bundle under another service name, as it refuses the original, unless `--allow-self-api`: a bundle whose OpenAPI serves `/api/block/publish` is Pacto's own. The person who asked for a change never approves it under another authenticator's username prefix either: `oidc:dana@example.com` and `dana@example.com` are the same asker (`OwnChange`), and an agent naming itself that way is `SelfPrincipal`. A dashboard served with `--allow-anonymous` answers only on loopback, IP addresses, single-label and cluster-internal names (`.svc`, `.cluster.local`) and the names in `--allowed-hosts` (`PACTO_DASHBOARD_ALLOWED_HOSTS`; the chart passes its Ingress hosts and HTTPRoute hostnames), and a local dashboard only on loopback, so a page that rebinds its name to the dashboard reads nothing; a local dashboard opened without its launch link says how to open it. `pacto doc --serve` answers only on loopback. Without `--base-url`, a `pacto mcp` generated tool refuses a bundle `servers[]` URL that reaches a loopback, private or link-local address. A host listed alone in `PACTO_INSECURE_REGISTRIES` and the environment proxy are dialed unguarded on their own ports only (80 and 443 for a host without a port), and an IPv4-compatible `::a.b.c.d` address counts as the IPv4 address it carries. A publisher key hint no signature verified reads "claims key:<12 hex>, not verified" on the dashboard, CLI and MCP, never as a signer. `pacto cluster install --from flux` verifies the default member chart's keyless release signature and pins the chart by `--chart-digest`; a chart that follows a tag, a mirror nothing verifies and an Argo CD install, which pulls the chart by version, each print a warning. A bounded read of delivery records orders by a parsed `dev.pacto.at` time and treats one in the reader's future, or one that is no RFC 3339 time, as none, so re-pushed records never evict the newest. The dashboard, operator and delivery images carry a signed SPDX SBOM attestation (`cosign verify-attestation --type spdxjson`). Every log line the CLI writes (the dashboard, `pacto mcp`, the evidence host and `pacto agent`) drops the user, password, query and fragment of each URL and blanks the value of an attribute or header named for a credential (`Authorization`, `Cookie`, `Set-Cookie`, token, secret or password). An Evidence Server URL (`--evidence-url` on `pacto fleet`, `pacto mcp`, `pacto ci` and `pacto agent`, and `pacto evidence send`) with a user, a password, a query or a fragment is refused, as a Mira or Backstage URL is. The CI plan redacts its index line, its refusal, the environment a publish run names, why it was held and every source name before the step summary, check run or pull request comment reads them, and a refused pull request pipeline with no `pacto.yaml` still renders its comment. The operator's cluster inventory keeps no Secret annotation but the cluster UID, so kubectl's last-applied copy of a Secret's data is dropped as it is read. A shared dashboard (`GET /api/block/list`) and an HTTP `pacto mcp` (`pacto_block_list`) list blocks only under a registry that holds a block of the caller's view (`NotFound` otherwise) and never pull an index entry the view hides. Delivery admission refuses an Operation that anyone but the promoter creates with the promoter's `delivery.pacto.trianalab.io/superseded-by` or `delivery.pacto.trianalab.io/no-intent` annotation, or that anyone but the promoter or the recorder adds, changes or removes on an existing one (`WrittenByPacto`); the promoter requires the new `<release>-delivery-operation-annotations` policy like the others. A golden path file a tool runs on clone, open or commit (`.devcontainer/`, `.vscode/`, `.husky/`, `.envrc`, `.pre-commit-config.yaml`, `.gitmodules`, `.npmrc`, `.yarnrc`, `.yarnrc.yml`) is sensitive (`TemplateFileSensitive`). `pacto mcp <bundle>` refuses, without `--allow-self-api`, a bundle whose OpenAPI serves any of Pacto's delivery operation routes, so a copy never yields a generated approve tool. Post-quantum readiness: every TLS connection Pacto opens or serves keeps Go's hybrid X25519MLKEM768 key exchange, and a repository test refuses any change that pins the groups or turns ML-KEM off. Every key a trust config lists, `--sign-key` and `--trust-key` can be an ML-DSA-44, ML-DSA-65 or ML-DSA-87 key, and `pacto key generate --algorithm mlDsa65` creates one (the default stays `ecdsa-p256`). A trust config's `requirePostQuantum` (`record`, `runner`, `template`, `policy`) refuses a classical or keyless signature on a listed kind with `PostQuantumSignatureRequired`, and the recorder refuses to start when it signs records with a classical key under the rule. `pacto evidence keygen --algorithm mlDsa65` (or `mlDsa44`, `mlDsa87`) creates an ML-DSA evidence key, and evidence envelopes, their trust stores and contributor keys take ML-DSA beside Ed25519; an envelope whose algorithm is not its trusted key's is refused. The chart value `installationKeyAlgorithm` (`--installation-key-algorithm`, default `ed25519`) gives the operator a post-quantum ML-DSA installation key, which signs the target snapshot, the provider adapter's reports and the member link hello; the hub and `pacto cluster approve` accept an ML-DSA member key, and an existing key Secret of another algorithm stops the operator at start instead of being replaced. Keyless Sigstore signing stays ECDSA until sigstore-go and cosign release post-quantum certificates; see the new "Post-quantum readiness" page. The `pacto-dashboard` ClusterRole and ClusterRoleBinding the operator applies name its Namespace as their owner, so deleting the namespace removes them and a reinstall, such as one from `pacto export helm`, finds none left behind. A Stage whose workload the promoter may not read raises a `WorkloadUnreadable` Warning, since a change without a plan to it goes unseen. `pacto publish` notes an ML-DSA signing key on a deploy artifact, which Flux and cosign verify only experimentally, and refuses it with the new `FluxSignatureUnsupported` before anything is written when `--propose` names a Stage that reads its candidates from a Flux OCIRepository. The chart value `blocks.requirePostQuantum` and `pacto block plan --require-post-quantum` accept only ML-DSA signatures by a publisher in `blocks.publishers`, a catalog, a `--trust-key` or an offering contribution's producer, and a `--trust-key` trust config can list the new `publisher` kind in `requirePostQuantum`: a classical key or keyless identity is refused with `PostQuantumSignatureRequired` on the CLI, the MCP tools and the dashboard. The hub's member hand-off keys carry the record trust's `requirePostQuantum` rule to the provider adapter, and target snapshots, adoptions statements, member request outcomes and the CLI's hub provisioning reader keep the rule key by key. The promoter's peer Stage reader applies the same rule to an automatic member join, so a classical recorder key's join stays pending. The recorder's `--signing-key-file` and the chart's recorder key Secret take an ML-DSA key. The release-C audit ledger is `release/security/release-c-findings.yaml`. A signed settings, platform map, gate block or placement declaration names the `<prefix><n>` tag it is published under inside the signed statement: the CLI, MCP, dashboard and operator refuse it under any other tag, and the operator never applies one of a lower sequence than one it applied or verified before (`DeclarationReplayed`); a rollback publishes the old values again at the next number. The producer installer installs a producer only under its own repository and version tag and never a version below, or a removal not above, the one installed (`DeclarationReplayed`). In each `delivery.breakGlass.namespaces` namespace an admission policy refuses a token Secret for a `pacto-break-glass-<role>` ServiceAccount, a Pod, workload or CronJob that runs as one and a token anyone but the promoter asks for (`BreakGlassCredentialRefused`), so no break-glass credential outlives its window. The hub's provider adapter stamps each claim with the intent stream that wrote it: a member's hand-off intents update or delete only the claims that member created (`HandoffOutOfScope`), and a hand-off stream that skips an intent is applied no further. The Evidence Server reads a stored record only when its trust store admits it now (the key is listed, names the producer and may report on the record's contract repository), skips one dated in the future, keeps a target apart per contract repository, lets a malformed artifact on one ledger-named revision block writes to that revision alone, serves `/ready` and `/targets` from one registry read shared for 5 seconds and checks a posted envelope's signature before it reads the registry. An import's narrowing overlay holds unless a person the installation's signer policy allows signed the acceptance: an unsigned or planted acceptance is ignored, and an overlay a person signed whose acceptance is gone, or more import records than Pacto reads, holds the import (`OfferingAcceptanceUnknown`). A Helm https producer import dials public addresses only, redirects included. A child installation's federation answer is bounded at ingest and when re-served: 10000 services across its subtree, 64 children an answer, 256 answers, the depth bound and 253 bytes a string. The promoter reads a Mira page uncompressed and counts its rows as they stream, so a page never sits whole in memory. The member hub holds at most 8 unproven handshakes per remote address, each for 2 seconds, and an exchanged member token must carry the member audience alone. The composed-access admission policy exempts the operator's, the producer installer's and the provider adapter's ServiceAccounts by exact name. A shared dashboard publishes a pending service, offering or golden path draft (`POST /api/block/drafts/publish`) only from its subject (`serviceKey`), and any other kind only for a person who may update pactos in the installation namespace. An HTTP `pacto_block_plan` reads only the dashboard's own registry or a path under it (`NotAllowed` otherwise), `pacto mcp --transport http` reads no registry a caller names (`ExecuteNeedsStdio`), and a registry it cannot read is named with a fixed message. A declared approval gate counts an approval only from a listed person or a member of a listed team, whether team narrowing is on or off, and one approval answers one listed approver. The environment owner cap counts every environment a service's accepted contracts declare, whatever its lifetime, under the service's own owner, and a contract's environment that is not temporary waits for a person to be created. An agent never creates, deletes or repoints (type, url or token) a data source (`SettingNeedsPerson`), and pointing a child installation or cost source at another address needs a person. A release recovery publishes only a commit on `main` that introduced its release transaction, and the GitHub Action installs only a release attested by `release.yml` on `main`. Gitea and Forgejo Actions, Semaphore, AppVeyor, Cirrus and Bitrise configurations are sensitive golden path files (`TemplateFileSensitive`), also under a skeleton's `skeletons/<id>/` folder, and the dashboard's Create service plan lists them ahead of its file preview. A fleet read (the dashboard, `pacto fleet` and the MCP fleet tools) reads a data source under `<registry>/pacto-sources` only when it is signed by a publisher `blocks.publishers` lists with kind `source` or by a person the installation signer policy allows (`BlockSignatureUnverified` on its row otherwise), when its URL names a host `sources.allowedHosts` lists (`HostNotAllowed`), and dials an internal address only for a host an entry names exactly. A child installation's `PACTO_FEDERATION_TOKEN_<NAME>` goes only to the host `PACTO_FEDERATION_HOST_<NAME>` names. The detection now carries `sources.allowedHosts` to the dashboard's source plans. The promoter keeps the newest ladder, gate and placement tags it verified in its private state, so a restart still refuses an older declaration (`DeclarationReplayed`). The chart value `blocks.helmRepositories` (`{url, allowPrivate: true}`, set by a person only) lets a Helm https producer import read an internal chart repository; any other repository is read on public addresses only. A member's upgrade request to the hub carries a signature by its approved installation key, and the hub refuses a request without one before it holds a handshake, so upgrade the members with the hub. A 2.6 contract declares at most 32 environments, and the promoter provisions at most 32 from one accepted revision. A viewer of a shared dashboard, an open dashboard's anonymous caller and an HTTP `pacto mcp` caller read a `RegistryUnreadable`, `ClusterUnreachable` or `ExportClusterUnreachable` refusal in its catalog meaning, and a server error without the errors behind it, never what a registry or cluster answered. A hub's Crossplane adapter creates or updates a claim a member hands it only where the hub's signed placement block places that service and environment on that member, in that namespace (`HandoffOutOfScope` otherwise, and for every hand-off when the hub has no placement block), and only from offering and adapter repositories under the installation's `registry` (`HandoffRepositoryNotAllowed`); publish a placement block on a hub whose members hand off control-plane claims. Every settings value that widens who or what the installation trusts (`blocks.publishers`, `blocks.catalogs`, `blocks.requirePostQuantum`, `sources.allowedHosts`, `producers.installer.publishers`, `crossplane.adapter.providerRepositories`, the `hub` trust Secrets and CA ConfigMaps, `insecureRegistries`, `delivery.insecureRegistries`, `delivery.gates.caBundle`, `delivery.remote.allow`, `declare.emailIssuers`, `dashboard.auth`, `dashboard.externalCatalog`, `platform.allowed`, `platform.environments.allowStaticCredentials`, `adoption.flux.allowUnverified` and `registry`) is now changed only by a person: a settings declaration an agent signs that changes one is refused with `SettingNeedsPerson`. A viewer of a shared dashboard, an open dashboard's anonymous caller and an HTTP `pacto mcp` caller read every reason, note, unreadable entry and gate verdict built from a registry, network or cluster call's error, and a tool's plain error, in fixed words; the server logs the cause, and the person running Pacto locally still reads it. Every dashboard caller but the person running a local dashboard counts as remote, a signed-in viewer of a shared dashboard included; a typed refusal still reads its own message, and the publisher trust view, member notes, permission review failures, cluster join lists and an import's unread narrowing follow the same rule.
  
  A change window with no IANA time zone, or the zone `Local`, never opens. A scale-override is recorded on the Stage before the workload is scaled, so a failed write of the record never leaves an override with no revert. A token that reads the fleet only, a parent installation's fleet-read credential among them, stores no pending block draft on `/mcp`. A descendant a newer child installation left out with a code this Pacto does not know reads partial. Each provisioned environment's cluster now runs in a namespace of its own, `pacto-env-<environment>`, where the promoter binds the composition's installer account to the `<release>-composition-installer` ClusterRole; neither the installer nor the vcluster of one environment can read another environment's admin kubeconfig. `pacto-environments` keeps only the organization's shared member Secrets, which the vcluster composition copies into the environment's namespace. Only Crossplane core and Pacto's own identities make the composition installer act: an admission policy refuses anyone else's HelmRelease, Kustomization, Pod or pod template that runs as `pacto-composition-installer` and any token for it (`InstallerAccountRefused`). In each environment's namespace only Crossplane core, Pacto, the installer, the vcluster it installs (checked by name: any `vc-*` account of the namespace but `vc-workload-*`, writing an uncomposed object or its own host copy of a member Secret or ConfigMap), the root CA publisher and the `delivery.identities.breakGlassGroups` groups (an audited emergency path) write a Flux source of any kind, a HelmRelease, a Kustomization, a ConfigMap or a Secret, so no object another writer created ahead of a composition, and no reference a release reads, exists there. A plan reads why Pacto cannot tell the running revision, the provisioning reports or the revision the last provision handed off in the cause of the verdict that says it, and a remote caller reads that cause in fixed words. In `platform.compositionInstaller.namespaces` teams deploy with their own Flux sources, HelmReleases and Kustomizations as before; the same writers alone write a release that runs as `pacto-composition-installer`, an object Crossplane composed and a Flux source whose name starts with `pacto-installer-`, and a release that runs as the installer reads its values from its own spec, never from `valuesFrom` or `postBuild.substituteFrom`, and its chart from a `pacto-installer-` source of its own namespace, never through `chart.spec`. The starter compositions name their chart sources `pacto-installer-<name>-<chart>`. In each environment's namespace only those writers, the kubelet and the ServiceAccount controller create or delete a ServiceAccount or mint its token, so nobody else creates a `vc-*` account the vcluster rule trusts. Nobody, Crossplane core included, turns an object another writer created into a composed one. Neither policy reads a param, so a cluster without the Flux CRDs keeps every Secret and ConfigMap write outside those namespaces. The chart refuses `controller.watchNamespaces` or `clusterInventory.secretNamespaces` holding `pacto-environments` or an environment's namespace, and `platform.compositionInstaller.namespaces` holding `pacto-environments`. Removing the gate annotation from a gated Argo CD Application or Flux object is recorded in the signed adoptions statement as `GateRemoved`, naming the manager that last wrote its annotations. A gate provider that echoes its bearer credential never gets it into a verdict. An SBOM generator or scanner found on PATH runs without `PACTO_*`, `COSIGN_*` or any token, password, secret or key variable. Over HTTP, `pacto_edit`, `pacto_check` and a delivery read answer a caller's own mistake as an `ArgumentInvalid` or `ContractInvalid` refusal, and an impact read the registry refused or could not reach answers a restricted dashboard caller in fixed words. A refusal of any code that a registry, cluster, signing or parse call caused (a `ContractInvalid` producers file or platform values, a `ClusterRefused` answer from the API server, a `BlockInUse`, `NotFound`, `SignerUnverified` or `VersionConflict` behind a call) reads its own words and fixed words for the cause to a remote caller; the person running Pacto locally still reads the cause. Over HTTP, a delivery tool's `StageOrMembers` and every reason `pacto_impact` refuses a caller's references are typed refusals with their message. A dashboard with no identity layer (the in-browser demo, an embedder without Auth) answers the person in front of it with the cause, unless the request comes from a remote MCP session. A dashboard delivery error that joins several causes keeps each one apart from its own words, and a member snapshot, Stage listing, artifact, history, error budget, Mira, webhook or suite runner call that failed reads in fixed words in every plan note, gate verdict and offer a remote caller sees. A gate verdict keeps the error of a call it could not complete in its new `cause` field, apart from its message: the CLI prints it and the dashboard folds it into the verdict's proof for the person running Pacto, while a viewer of a shared dashboard, an open dashboard's anonymous caller and an HTTP `pacto mcp` caller read fixed words in its place. The promoter writes no failed call's error into Stage or Operation status outside a verdict's cause; it logs it. Each plan pre-gate (published artifact inspection, readiness, vulnerabilities, diff, impact, error budget, declared gates, rollback impact and ramp) collects the error of a call it could not complete into its own verdict's cause, so the person running Pacto and the promoter's persisted plan read why while a remote caller reads fixed words; an order line that judges a consumer's contract keeps its own words for the person.
- 106769d: A person's retire of an environment no longer stalls. The promoter reads an approvals repository that no ladder record was ever written to (the registry answers NAME_UNKNOWN) as a full read with no record. Before, once approver signers were configured, every pass read in part, and the delete of an environment nothing declares was never raised. A pass that does read in part now raises that delete as well. The delete names what could not be read as unknown, including the tags of refused organization index entries, and a person decides. It is never silent.

## 6.6.0

### Minor Changes

- e250ce8: An empty `pacto.yaml`, or one line of it, is now a valid contract
  (pactoVersion 2.5). An absent `pactoVersion` reads as the newest version the
  CLI supports, and `service`, `service.name` and `service.version` may be left
  out. Pacto infers the service name from `Chart.yaml`, a Kustomization or a
  single-service Compose file, the `org.opencontainers.image.title` label, the
  `app.kubernetes.io/name` label or the folder name, and `pacto validate`, the
  fleet and the dashboard say where each inferred value came from. An inferred
  name that another service also claims is dropped from the operational graph
  with a `SERVICE_NAME_COLLISION` limitation, and an inferred name never clears
  an impact gate (`SERVICE_NAME_INFERRED`).
  
  `pacto pack`, `pacto push` and `pacto publish` refuse a contract that does not
  declare `service.name` (`PUBLISH_NEEDS_SERVICE_NAME`) or `service.version`
  (`PUBLISH_NEEDS_SERVICE_VERSION`) and write `pactoVersion` into the bundled
  `pacto.yaml`. A bundle pulled from a registry, or an inline contract in a Pacto
  resource, that does not declare all three is rejected; the operator reports
  `ContractUndeclared`.
  
  A dependency may leave out `name`, which is derived from its `ref` and resolves
  only against a provider published at that repository, and `required`, which
  defaults to `true`. `compatibility: unknown` records a range nobody decided
  yet: it is never read as compatible and never clears a gate or a promotion.
  An interface can declare its `port`, and `breaks[]` announces a deliberate
  breaking change to the consumers it names. Validation, `pacto diff`, the fleet,
  the dashboard, MCP and the operator status (`status.interfaces[].port`) read
  the new fields.
- ca50460: Every workload a cluster runs shows up in the fleet as an inferred service,
  with its image, ports and probes; inferred services never satisfy a dependency
  or clear a gate. A new `kubernetes-workloads` source lists Deployments,
  StatefulSets, DaemonSets and CronJobs (`list` only) and reads no environment
  variable, Secret or ConfigMap. Service records carry `declaration`
  (`declared` or `inferred`); `pacto fleet entities` and `pacto fleet search`
  take `--declaration`, the fleet MCP tools take `declaration`, the Overview
  counts `inferredServices` apart and the Services list shows inferred services
  muted with a filter. An inferred caller of a declared service stays an
  uncontracted caller and links to its entity. The dashboard ClusterRole and the
  namespace watch Role gain `list` on the four workload kinds, and the operator
  ClusterRole gains `daemonsets`.
- bd0bdc4: Group inferred services the way the cluster already does: by Argo CD
  Application, Flux Kustomization or HelmRelease, Helm release or
  app.kubernetes.io labels, with the source repository URL and where Pacto read
  it. `pacto fleet entities --group`, `pacto_fleet_entities.group` and
  `GET /api/fleet/entities?group` filter by group; Data sources lists Argo CD,
  Flux and Helm. The dashboard role lists Argo CD Applications and Flux
  Kustomizations, HelmReleases and GitRepositories. Data sources also lists who
  promotes and who reports, from an optional `fingerprints` chart value and
  `--fingerprints` flag that name an installation's own workload managers and
  promoters; a workload one of those managers applies reads `external: <product>`
  in the Stage applier verdict, and the promoter writes no pointer for it.
- bd0bdc4: Probe each registry once and record the mode Pacto uses. Delivery records now
  work on registries without the OCI Referrers API, such as GHCR and CNCF
  distribution, as one write-once, content-addressed tag per record in the
  streams repository; every reader reads both forms. Stages gain
  `status.stream.registryMode` and the `RecordStoreReady` reason `WriteOnceTags`;
  the `ReferrersUnsupported` reason is removed, and a Stage that recorded
  `native` is never moved to write-once tags on its own. `pacto fleet providers`
  shows a `Registry <host>` row for every registry an OCI source reads.
- bd0bdc4: `pacto impact` and `pacto ci` find the consumers that run without cluster
  credentials. From the change's `oci://` ref they try
  `<host>/<first path segment>/pacto-targets`, then `<host>/pacto-targets`, read
  every `cluster-<uid>` snapshot of the first that exists and print a `Registry:`
  line and one `Targets:` line per snapshot, pinned by digest. `--target-snapshot`
  (repeatable) names a repository or pins cluster tags or digests, and `off`
  reads none; `--delivery-trust` or `$PACTO_DELIVERY_TRUST` names the trust
  config. A snapshot counts only when a key whose `streams` name its cluster's
  UID verified it and its `asOf` is less than 15 minutes old; otherwise its
  source reads `partial`, `stale` or `unavailable` with one of
  `TARGET_SNAPSHOT_UNVERIFIED`, `TARGET_SNAPSHOT_UNSCOPED`,
  `TARGET_SNAPSHOT_STALE`, `TARGET_SNAPSHOT_INVALID` or `TARGET_SNAPSHOT_BOUND`,
  and a `BREAKING` change with consumers never clears. No `pacto-targets`
  repository leaves today's answer and exit code. `--root` in the CI recipe is
  now optional, for consumers that run nowhere yet.
  
  A snapshot becomes up to three fleet sources per cluster: `target-snapshot`
  for its Pacto resources, `kubernetes-workloads` for its inferred services,
  which never count as consumers, and `evidence-http` for the targets its
  Evidence Server accepted. Source states gain `ref`, `signer`, `publisher` and
  `cluster`, and `impact` answers gain `registry` and `targetSnapshots`, also on
  the `pacto_impact` MCP tool over stdio. `pacto mcp` over HTTP refuses
  `--target-snapshot`. `pacto delivery targets publish` signs and pushes a
  snapshot document with a PEM key or a `pacto evidence keygen` seed.
  
  The operator publishes the cluster's signed snapshot to
  `<registry>/pacto-targets:cluster-<uid>` every 5 minutes when the chart's new
  top-level `registry` value is set: the cluster's Pactos, the workloads no
  Pacto targets (without env values or probes) and, with `evidence.enabled`, the
  Evidence Server's targets, each with its own `asOf` and completeness. Give
  `pacto-targets` its own read ACL: pull on it reads every namespace's Pacto
  status and workload shape.
  
  The Compose demo runs a `targets` service that publishes a signed snapshot of
  the demo cluster to `registry:5000/demo/pacto-targets` every 5 minutes.
- e250ce8: Probing and metrics observation take `auto`, `on` or `off` and default to
  `auto`, which turns each one on only in namespaces whose owner labels them
  `pacto.trianalab.io/observe` with `probing`, `metrics` or `probing.metrics`.
  A namespace owner opts in with `kubectl label ns payments
  pacto.trianalab.io/observe=probing`, with no chart change, and every other
  namespace stays passive. The chart values are `controller.probing` and
  `controller.metricsObservation`; `controller.enableProbing` and
  `controller.enableMetricsObservation` are deprecated and still honoured, so an
  upgrade that reuses the earlier release's values renders the same arguments. An
  explicit `auto` overrides a deprecated `true`. ServiceMonitor and PodMonitor
  read access still comes with `metricsObservation: on` only.
  
  `controller.interfaceNameMatchDiscovery` and `nodeAgent.image` are new, so
  every operator flag has a chart value or a documented reason, and a test keeps
  it that way. `controller.kernelEvidence.enabled` takes `auto`, `on` or `"off"`;
  `false` keeps following `nodeAgent.enabled`.
  
  The default install gains a `namespaces get` grant for the label read (in each
  watched namespace's Role under `controller.watchNamespaces`). The health probe
  no longer follows ExternalName or selector-less Services. The `RuntimeObserved`
  message names where each setting came from, and a transient namespace read
  failure marks it `False`.
- e250ce8: The operator reads no Secret across the cluster. Its ClusterRole drops
  `secrets`, and it reads pull secrets and the Secrets behind contract
  configurations only in the release namespace, in each watched namespace and
  where the new `controller.secretGrants` names them as `namespace/name` (one Role
  limited to each named Secret). A Secret-backed configuration it may not read
  reads `OBSERVATION_UNSUPPORTED`, and the finding names the grant to add; the
  collection does not fail. A pull secret outside every grant sets
  `ContractValid=Unknown` with reason `PullSecretNotGranted`. The operator no
  longer watches Secrets and reads a rotated pull secret within one check
  interval.
  
  `controller.watchNamespaces` takes a list of namespaces and the operator takes
  `--watch-namespaces`. With a list, the chart renders Roles and RoleBindings in
  each namespace and no ClusterRole, unless the node agent or the dashboard's
  delivery views need one. `controller.watchNamespace` and `--watch-namespace`
  still work as deprecated aliases that join the list, also in an upgrade that
  reuses the earlier release's values. Moving a cluster-wide install to a list leaves the
  `pacto-dashboard` ClusterRole and binding behind: the upgrade notes and a
  `StaleClusterRBAC` Warning event name the `kubectl delete` command. The chart
  refuses an `ed25519.secretName` recorder key without
  `allowOperatorReadableKey` whenever a grant reaches the delivery namespace.
  
  `--namespace` on `pacto fleet`, `pacto dashboard` and `pacto mcp` and
  `PACTO_DASHBOARD_NAMESPACE` accept a comma-separated list; one value keeps
  working. A source that reads a list is always `partial`, names its scope in a
  `K8S_NAMESPACE_SCOPED` limitation and in `namespaces` on its source state, and
  names a namespace it could not read in `K8S_NAMESPACE_UNREADABLE`. A restricted
  view never names a watched namespace the reader may not read. The dashboard
  Overview says which namespaces the fleet watches. `--review=local` (or
  `PACTO_DASHBOARD_REVIEW=local`) reviews people with LocalSubjectAccessReviews
  in the watched namespaces only; the managed dashboard of a namespace-list
  install without delivery uses it.
  
  Upgrade: list each pull secret outside the release namespace in
  `controller.secretGrants`, or add its namespace to `controller.watchNamespaces`,
  before upgrading.
- e250ce8: Delivery tells people from agents by how they sign in and lets whoever may
  update a Stage's workload decide its held changes, with no identity values.
  
  Upgrade effect first. An upgrade that takes the new chart's defaults turns
  owner-team narrowing and the ownerless protection off unless the install set
  `delivery.identities.teamGroupPrefix` explicitly: a values file through Argo
  CD, a Flux HelmRelease or `helm upgrade -f`, and the documented
  `helm upgrade --reset-then-reuse-values`. To keep the old behaviour, set
  `delivery.identities.teamGroupPrefix: ""` and
  `delivery.identities.requireOwnerTeam: true`. Plain `--reuse-values` keeps the
  old defaults (`""` and `true`) and so keeps narrowing. The promoter emits a
  `TeamNarrowingOff` Event on each Operation it holds while narrowing is off, so
  the effect shows on the first held change.
  
  - A ServiceAccount, any other `system:` user and an unauthenticated request
    are agents; every other signed-in identity is a person. `agentGroups` marks
    automation that signs in through OIDC. The chart no longer refuses delivery
    with `humanGroups` empty: `allowEmptyHumanGroups` is ignored (the schema
    still accepts it) and `humanGroups` is a deprecated override.
  - Approvers need `update` on the Stage's workload, asked as a
    SubjectAccessReview by the promoter (it gains `create subjectaccessreviews`)
    and as a SelfSubjectAccessReview by the dashboard and `pacto delivery
    approve`. The same rule decides a person's unfreeze and acknowledge. Refusals
    read `CannotUpdateWorkload` and `ApproverUnverified`; a failed review never
    allows. With delivery on, the chart aggregates delivery reads into the
    built-in `view`, `edit` and `admin` roles and creating Approvals and
    Operations into `edit` and `admin`, so people with `edit` or `admin` in a
    namespace may decide there without an `-approver` binding.
  - `teamGroupPrefix` defaults to `null`: set, even to `""`, it narrows who may
    answer to the owner teams. `requireOwnerTeam` defaults to `false`.
  - Operation and Approval records, `pacto delivery blame` and `history`, the
    dashboard and MCP delivery answers carry how each actor was classified
    (`classifiedBy`) and, on each approval, the access phrase, its source and
    when it was answered (`access`, `accessSource`, `accessAt`). Records stay
    `operation/v1`, but signed records are parsed strictly: upgrade a promoter
    that follows another cluster's records (`upstreamTrust`), and the CLI, no
    later than the recording cluster.
  - Go API: `delivery.ApprovalRefusal` takes a last `WorkloadAccess` argument,
    so no caller can skip the rule; `delivery.ApprovalRefusalAsking` asks it only
    for an approval every other check lets through. `delivery.ApprovalEligible`
    is removed: use `ApprovalRefusal`, whose empty reason means the approval
    counts.
- ca50460: The dashboard asks people to sign in by default, and the install notes print
  a short-lived sign-in link.
  
  Upgrade effect first. After any upgrade, one that reuses the earlier
  release's values included, the dashboard asks people to sign in.
  To keep serving without sign-in, set `dashboard.auth.tokenSignIn.enabled=false`
  and `dashboard.auth.allowAnonymous=true`; the install notes say so when the
  previous release served without sign-in.
  
  - The new chart value `dashboard.auth.tokenSignIn.enabled` defaults to `true`.
    `dashboard.auth.allowAnonymous` defaults to `false` and passes
    `--dashboard-allow-anonymous` only when set to `true`.
    `dashboard.auth.tokenLogin.enabled` is deprecated and ignored; the schema
    still accepts it.
  - The install notes print a port-forward and a sign-in link carrying a
    10-minute token for the chart's read-only `pacto-viewer` ServiceAccount,
    minted with `--audience pacto-dashboard` and passed after `#`, so the
    browser sends it to no server in the URL and it reaches no access log or
    proxy. An expired link says "link expired, run the command again".
  - A ServiceAccount token signs in only when a TokenReview proves it was minted
    for the `pacto-dashboard` audience, and its session reads the fleet only:
    the Delivery tab is hidden and delivery reads answer `SignInLinkReadsFleet`.
    A ServiceAccount token without the audience is refused with
    `TokenAudienceRequired`, and a sign-in link with any other token with
    `SignInLinkNeedsDashboardToken`.
  - A person's own token (an OIDC ID token, an EKS or static token) signs in as
    them, and their token session may now approve held changes under the
    approver rule. ServiceAccount tokens never approve. `TokenCannotDecide` is
    gone.
  - The dashboard's ServiceAccount gains `create` on `tokenreviews` through the
    ClusterRole `<fullname>-<namespace>-dashboard-tokenreview`, also with
    `controller.watchNamespaces`. `pacto-viewer` gets `get`, `list` and `watch`
    on Pactos and PactoRevisions through the ClusterRole `<fullname>-viewer`, or a
    Role in each watched namespace.
- 73ce984: One chart value, `registry`, turns on the registry-backed features. The operator publishes the cluster's signed target snapshot with its installation key, advertises the registry, snapshot, index and inferred refs, and pushes only under them. Delivery stays opt-in. Pacto reaches GAR, GCR, ECR and ACR with cloud workload identity, and uses a pull Secret only once `registryPullSecret` names it.
- e250ce8: Pacto detects the manager that owns each Stage's workloads and never promotes
  through another one. Stages can apply through a Flux HelmRelease.
  
  Upgrade effect first. `delivery.argocd.enabled` and `delivery.flux.enabled`
  default to `auto`. An upgrade that takes the new chart's defaults on a cluster
  that serves Argo CD Applications grants the promoter `patch` on Applications, limited by
  admission to `spec.source.targetRevision` of labelled Applications; set
  `delivery.argocd.enabled=false` to keep it off. Flux access renders as before,
  plus HelmRelease read, `--flux-helm` and the `applier-helmrelease` admission
  policy when the cluster serves Flux HelmReleases; the agent, approver and
  recorder roles gain HelmRelease `get` there too, which includes inline Helm
  values.
  
  - The promoter reads, and never writes, the labels, annotations, field
    managers and owner references of each workload a Stage's Pactos report, and
    records the manager in the Stage's new `status.applier` (observed, with
    evidence, `asOf` and `completeness`) and the `Applier` print column. A
    manager that contradicts `spec.applyRef` reads `Ready` `False`
    `ApplierConflict`; an unsupported or ambiguous manager, a workload without
    its applier's marks or an unreadable one reads `ApplierUnknown`, with the
    reason a Kustomization could not be read. So does a Pacto the operator has
    not reconciled, or one that evaluated another workload than the Stage runs.
    Detection reads a Kustomization outside the Stage namespace only when it
    applies from the Stage's OCIRepository, and gives one fixed answer for any
    other the workload's labels name. `status.applier.staleAt` is twice the
    promoter's resync after `asOf`, so a longer `--resync` never reads stale.
  - The new `pacto.applier` promote gate fails on a conflict and is Unknown when
    Pacto cannot tell; both refuse the promote, and nobody can accept them.
  - `spec.applyRef.kind` accepts `HelmRelease`. The promoter writes the chart
    digest to the OCIRepository the HelmRelease's `spec.chartRef` names, in the
    Stage's namespace, and counts a move applied once the HelmRelease is Ready at
    that digest. `spec.chart` reads `ApplierNotChartRef`.
  - `pacto delivery status`, `pacto delivery plan`, MCP `pacto_delivery_status`
    and the dashboard Delivery views print one applier line per service, with the
    reason when the Stage does not adopt it. `pacto delivery plan` and the
    candidate list read versions from an Argo CD Application's or a
    HelmRelease's repository, as the promoter does.
  - An Operation the promoter cannot read the applier for says
    `reading the applier`, and a deadline says `the applier did not confirm`,
    instead of naming an OCIRepository or Flux.
  - An `app.kubernetes.io/instance` label of `<namespace>_<app>` names the
    Application in that namespace, as the tracking id does.
  - The delivery binary gains `--flux` (default `true`) and `--flux-helm`
    (default `false`). Go API: the new `pkg/workloadmanager` package (`Detect`,
    `Describe`), `delivery.AdoptApplier`, `delivery.ApplierStatus` and
    `delivery.GateApplier`.
- bd0bdc4: Keep approvals and delivery records in the registry on every registry. The
  recorder signs an `operation-intent/v1` record for every admitted Operation
  and an `approval/v1` record for every Approval made in the cluster, on behalf
  of the person admission verified. With `delivery.identities.signers` set,
  `pacto delivery approve` signs the decision keyless after a fresh login and
  pushes it to the Stage's approvals repository
  (`delivery.recorder.approvalsRepository`); it refuses while
  `SIGSTORE_ID_TOKEN` or a CI token is set. With the recorder on, an approval
  counts only once its record is written, and a person's signed approval only
  once the promoter verified it. The recorder anchors the approvals repository
  only once a signer is set, and a failure there never stops operation
  records. `pacto delivery record
  get/verify <ref>` and `approve --intent <ref>` read records with no
  kubeconfig, and the stdio MCP record tools take `ref`; MCP still has no
  approve tool. On registries without the OCI Referrers API, approval and
  intent records use write-once tags, and publisher signatures and SBOMs also
  get write-once `pacto-sig-<subject hex>-<12 hex>` tags that Pacto reads in
  place of the shared `sha256-<hex>` index. A recorded `native` registry mode
  can no longer narrow at admission.
  
  Upgrade order: operation records now name each approval's record, and earlier
  readers decode records strictly. Upgrade the CLIs and every promoter that
  follows these streams before the recorder.
- bd0bdc4: Accept a version only from a publisher Pacto knows. A first Stage with
  `spec.candidates.registry` watches the registry, verifies each new version's
  Sigstore signature and accepts it only when the signer is the CI the
  installation's registry names (`delivery.publishers.registry`, a rule derived
  for `ghcr.io` and `registry.gitlab.com`), an identity a person confirmed for
  that service or a rule of a signed delivery policy
  (`delivery.publishers.policy`). It needs no Flux, so an Argo CD-only cluster
  promotes its first Stage. A new CI signer raises one "Confirm identity" item
  in the delivery inbox; confirming it writes a signed `identity-pin/v1` record
  to the registry. An unsigned or unreadable version, or a deploy digest a
  person signed, never passes. Keyless signers are classified as `human`, `agent` or `ci`, and an
  approval signed by anything but a person is a proposal that never counts.
  `pacto delivery trust`, the `pacto_delivery_trust` MCP tool and
  `GET /api/delivery/trust` show which publishers each service accepts.
  
  A fleet signature `status` is now `verified` only when a publisher rule, a
  pin or a signed policy accepts the signer, and the new `source` field says
  which. A signer the contract's own `publish.sign` declares is no longer
  `verified`. `pacto publish` stamps `org.opencontainers.image.source` on the
  artifacts it builds in CI.
- 73ce984: Only a member of a service's current owner or a default approver may set,
  change or remove its service.owner through a declaration, on pacto declare,
  pacto_declare and (once it can declare) the dashboard; agents and CI signers
  never do, and on_behalf_of grants nothing. A refused owner change stops before
  anything is pushed with OWNER_SIGNER_NOT_PERSON, OWNER_SIGNER_NOT_ALLOWED,
  OWNER_POLICY_UNVERIFIED or OWNER_SIGNER_UNVERIFIED, and an agent's plan lists
  who may accept it in mayAccept. An owner read from CODEOWNERS or
  catalog-info.yaml is attested when a CI identity the publisher rule accepts
  signed the bundle at the commit it was read at: it routes reviews and never
  clears a gate. The fleet adds ownerSource on services, source on ownership details,
  signerRepository and signerCommit on bundle signatures and ownerRight on
  revision provenance, and ignores a refused or unchecked owner with the
  limitations OWNER_DECLARATION_REFUSED and OWNER_DECLARATION_UNVERIFIED.
  pacto fleet get and the TUI print where an attested owner was read. The
  operator chart gains the declare values, rendered into an immutable,
  content-named ConfigMap the operator mounts, passes to its dashboard and
  publishes in its signed target snapshot when registry is set; the operator
  sets the OwnerVerified condition on a running bundle that changes the owner
  and withholds that owner from status unless its signer is allowed.
- e250ce8: Every target, caller and record names the cluster it is in. A snapshot that
  reads a cluster now lists it in `clusters`, and each target carries `cluster`,
  `clusterName`, `clusterNameSource`, `clusterNameReportedBy` and
  `clusterRelation`. The live Kubernetes source's id is the cluster UID (its
  `kube-system` namespace UID) when it can get `namespaces/kube-system`, and the
  context name otherwise. The display name comes from a node label that names the
  cluster, then the context name, then the first 8 characters of the UID, and its
  source is always shown.
  
  Target keys and `k8s:` callers gain a leading cluster component only when the
  snapshot holds two or more clusters, so single-cluster keys, hrefs, callers and
  MCP answers keep their form. A 3-part key keeps resolving while one cluster
  matches it; when several do, the dashboard API answers `409 Conflict` with the
  candidate keys, the dashboard offers a chooser and the CLI and MCP print the
  candidates. An old dashboard link redirects to the canonical one. Two targets
  in two clusters never merge. A target with no cluster id in a multi-cluster
  snapshot raises `CLUSTER_UNKNOWN` and makes its source partial.
  
  A `--target-state` file takes an optional `cluster` block with `id` and `name`.
  `pacto evidence serve` takes `--cluster-id`, `--cluster-name` and
  `--cluster-name-source`; each accepted record carries the cluster that accepted
  it, and the targets endpoint answers `pacto.dev/evidence-source/v5` when it
  carries a cluster; older readers accept only v2 to v4. Two evidence sources that report one record with two
  clusters raise `CLUSTER_CONFLICT`.
  
  The operator reads its cluster identity at start and passes it to the Evidence
  Server it runs. The operator ClusterRole and the managed dashboard ClusterRole
  gain get on `namespaces` for `kube-system` only.
- 73ce984: - `pacto impact --running oci://<repo>@<digest>` never judges a revision against itself: a target already running the new digest is listed in `running.excluded`, so a gate that runs after a deploy, such as a Kargo verification, judges the new revision against the other revisions that run. A promoter fingerprint can carry an `offer` (`id`, `text`, an `https` `doc`), which its Detected providers row lists under `offers` on `pacto fleet providers`, `pacto_fleet_status` and the dashboard's Data sources. The demo shows the Kargo row with its offer.
  - The chart's default Kargo fingerprints offer "Gate every Kargo promotion with one shared AnalysisTemplate", and the GitOps docs publish that `ClusterAnalysisTemplate`: each Stage adds one `verification` stanza, exit 2 (unverified) fails unless `allow-unverified` is `"true"`, and the template reads the signed target snapshots by default and needs no cluster RBAC.
- e250ce8: Every vendor API, managed cloud service and legacy host that a contract names
  is one graph node of the new kind `external`, keyed by a canonical identity such
  as `stripe`, `aws/rds/123456789012/eu-west-1/orders-db` or
  `host/corp-legacy.example`. A ref-less `external: true` dependency joins it
  through its `identity`, else a catalog alias, else a hostname's registrable
  domain, else its normalized name, so consumers write nothing new. Its
  relationship carries `toExternal` with `resolved: false`; an external system
  never gets a range status and never enters impact, dependents or delivery.
  
  Each external record lists its sources with their own provenance and match, its
  consumers and the catalog entry and digest that classified it. A snapshot lists
  them in `externals` and the catalogs used in `externalCatalogs`, which every
  answer's meta repeats. One answer names at most 200 external systems and folds
  the rest into `other-egress`, partial with `EXTERNAL_CAP`. A restricted view
  counts hidden consumers and hidden external systems and never names them.
  
  `pacto fleet get`, `graph` and `explain` and the matching MCP tools take
  `external:<identity>`; `pacto fleet entities --kind external --class <class>`
  lists them and a text search adds matching `externals`. The TUI, the dashboard
  Overview, a new External systems list, an external entity page with its
  provenance and a distinct graph node show them. The contract graph labels a
  broken reference "Unresolved ref" and an external system "External system".
  
  Pacto embeds a default external catalog. `--external-catalog
  oci://REPOSITORY@sha256:DIGEST` on `pacto fleet`, `impact`, `mcp`, `stats`,
  `tui` and `dashboard` (or `PACTO_DASHBOARD_EXTERNAL_CATALOG`) merges an
  organization catalog pinned by digest; a tag is refused and a catalog that
  cannot be read makes the answer partial with `EXTERNAL_CATALOG_UNAVAILABLE`.
  The operator chart value `dashboard.externalCatalog` sets it on the managed
  dashboard through the new operator flag `--dashboard-external-catalog`.
  
  pactoVersion 2.5 adds the optional `dependencies[].identity`, validated with
  `INVALID_EXTERNAL_IDENTITY` and `IDENTITY_WITHOUT_EXTERNAL`.
  
  Each core release publishes the default catalog to
  `ghcr.io/trianalab/pacto/external-catalog:<core version>` and signs it with
  Cosign; its digest equals the embedded copy's.
- e250ce8: Pacto recognizes the vendors, managed services and legacy hosts that a
  service's configuration, pod spec and traces already name, with no contract
  edit. Every surface shows the host and port at most: a user name, password,
  path and query are stripped, a value under a sensitive key is never parsed and
  no Secret value is ever read.
  
  - `pacto init` and `pacto_create` with `pactify` list the externals that the
    environment, ConfigMaps, Secret and key names and every chart's
    `values.yaml` name, and write the likely ones as commented entries under
    `dependencies` for a person to uncomment. The parsed contract does not change.
  - The operator writes `status.externals`, `status.externalsCoverage` and
    `status.externalCatalog` at `PactoStatusFormat` 3. It reads the target
    workload's env names and values, Secret names, `secretKeyRef` key names and
    the ConfigMap keys the pod spec references, plus the `ExternalName` Services,
    selectorless Services and Istio `ServiceEntries` of its own namespace that
    the workload names. `status.externals` shows every reader of a Pacto the
    normalized hosts that the referenced ConfigMap keys hold.
  - The operator role gains `get`, `list` and `watch` on
    `networking.istio.io` `serviceentries`, rendered by the chart only when the
    cluster serves that API. Without it the coverage reads `partial`, reason
    `serviceentry-reader-off`.
  - The fleet joins trace callees that the external catalog recognizes to
    external systems as `observed` edges, and reads the operator's externals as
    `inferred` edges with `inferredSources`. Neither enters an index that impact
    or a gate reads. `NeighborhoodEdge.provenance` gains the value `inferred`
    and edges gain `inferred: true`. `rpc.system` is now the last OTel callee
    key.
  - New limitations: `EXTERNALS_UNREPORTED` (an older, partial or stale
    operator status), `EXTERNAL_CATALOG_MISMATCH` and
    `EXTERNAL_USE_UNATTRIBUTED`. `OBSERVED_IDENTITY_UNRESOLVED` stays for names
    that match more than one service or that are neither a service nor an
    external system.
- 73ce984: Pacto publishes an inferred contract for every external system your services call. Once `registry` is set the operator writes `<registry>/pacto-inferred/<identity>` every 5 minutes, signed with the installation key and annotated `run.pacto.contract.provenance: inferred`, and only when the hosts, ports or client majors it sees change; `pacto fleet publish-inferred` does the same where no operator runs. The 2.5 contract field `service.external` names the system and the `pacto.inferred.yaml` section `surface` records what Pacto saw with its sources, catalog digest and first and last seen; it never names a consumer. A range against an inferred contract reads `rangeStatus: unknown` with the new `rangeReason: INFERRED_PROVIDER` and gates as unverified. A revision only the operator signed reads `unverified` with the new signature source `operator` and an `INFERRED_PROVIDER` attention item suggests `pacto declare`. The Compose demo publishes `demo/pacto-inferred/stripe`.

### Patch Changes

- ca50460: Pacto keeps what it infers in pacto.inferred.yaml, a separate bundle file with
  each value's source, for pactoVersion 2.5 contracts. pacto init and
  pacto_create complete an existing pacto.yaml without changing it, pacto explain
  lists each inferred field and the YAML to declare it, a publish that changes
  only the inferred record is not republished, the diff classifies inferred-only
  changes as non-breaking and impact never clears a gate on an inferred
  consumer. The dashboard shows inferred values apart from declared ones.
- e250ce8: pacto init and pacto_create no longer copy environment values into the
  inferred configuration schema as defaults; sensitive keys are marked
  writeOnly, cluster drafts read sensitive literals from a Secret and every
  schema summary (dashboard, fleet, consume snippet, operator status) shows
  writeOnly keys as (sensitive). Schema diffs print (sensitive) in place of a
  sensitive key's schema values; values declared under configurations[].values
  or in an environment file are shown as written. Existing configuration/schema.json files are left as they are:
  remove any default that holds a secret and republish.
- bd0bdc4: `pacto ci --publish` publishes every changed service of a repository on the merged commit, providers first. An undeclared `service.version` is derived from the newest verified version in the registry and the change since it (`1.0.0` for a first publish), and a contract with no `publish` section gets one derived in memory: the image is built with the one tool the folder shows (Skaffold, ko, Jib, buildpacks or a Dockerfile), with no shell, and Pacto assembles the deploy artifact from the folder's manifests, Kustomization or Helm chart, with Secrets left out and the image pinned by digest. Signing is keyless by default, as the identity the GitHub Actions or GitLab `id_tokens` token names; a declared key or KMS key and `--sign-key` still sign with a key. Pull request pipelines and stale checkouts are refused, every tag is read back after it is written, a version lost to a concurrent run is planned again up to 3 times and a failure blocks only the services of the run that depend on it. Each published bundle carries a signed record of the image digests its deploy pins. In `pactoVersion: "2.5"`, `publish.deploy` names a manifests or chart artifact any applier deploys and `publish.artifacts[].build` is optional and deprecated. `pacto init` and MCP `pacto_create` no longer write the shell publish section or the `service.version` placeholder. `pacto publish` gains `--image`, `--registry`, `--sign-key` and `--no-transparency-log`, and MCP `pacto_publish` and `pacto_publish_plan` take them as `image`, `registry`, `sign_key` and `no_transparency_log`.
- 73ce984: A dependency on a service of your own may leave out ref in a 2.5 contract:
  Pacto resolves it by name in its domain. pacto ci proposes its ref from the
  organization index and, from the target snapshot, a ^MAJOR.MINOR.0 range for a
  dependency whose range is unknown. Both land in pacto.inferred.yaml and
  publish as compatibility: unknown. pacto accept --proposed (or --field for one
  field) signs, after the person's interactive Sigstore login, an acceptance
  record attached to the service's newest published version: a referrer of
  type application/vnd.pacto.acceptance.v1+json, or a write-once
  pacto-accept-<subject>-<manifest> tag on a registry without the Referrers API.
  Only a record signed by the service's declared owner counts; any other
  signer, and every agent through the new MCP tool pacto_accept, writes a
  pacto-accept-draft-<n> a person accepts with --draft. pacto ci --publish
  carries counted ranges into the next version's pacto.yaml and cites each
  record in inputs.acceptances. pacto accept --break <provider>@<version>
  accepts a break announced in breaks[], also before the provider publishes
  (--from); the gate clears with BREAKING_ACCEPTED once every consumer accepted,
  and an announcement without expires expires 30 days after the commit time.
  pacto ci, pacto impact, pacto_impact and Change analysis print a Ranges:
  coverage line, and --policy unknown-range=warn|fail and
  uncontracted=warn|fail:<window> hold a BREAKING change that no range covers.
  A changed spec file that is only inferred prints a possible break (inferred)
  advisory with the YAML that declares the interface: the row reads unverified
  (INFERRED_POSSIBLE_BREAK) and the classification and version never change.
  The dashboard service page shows the plan and the pacto accept command for
  Accept all proposed ranges; it never signs or writes.
- 73ce984: `pacto ci init` writes the CI caller that runs `pacto ci` into a repository's
  working tree: five lines in `.github/workflows/pacto.yml` that call the
  pacto-actions v2 reusable workflow pinned by commit, or one `include` entry
  in `.gitlab-ci.yml` for its GitLab component. It never commits, pushes or
  needs Git write access. The plan job runs `pacto ci` on pull requests,
  annotates each service that does not read as unchanged and writes the job summary; the publish job,
  the only one with `id-token: write`, runs `pacto ci --publish` on the default
  branch, one run per repository at a time. Pacto's own CI runs the caller over
  a demo monorepo with empty contracts.
  
  Keyless publishes through the shared reusable workflow keep verifying across
  pin bumps and stay trusted by the operator's derived publisher rule: Pacto
  matches the caller repository and branch that Fulcio certifies, never the
  reusable workflow's commit. A repository moving from its own keyless release
  workflow keeps its earlier versions verifying. The operator picks the rule up
  through the core module.
  
  The CI guide, a new guide "From an imperative pipeline to one step" and the
  GitHub Actions reference teach `pacto ci` in place of `pacto push`,
  `COSIGN_KEY` and hand-raised versions.
  
  Until the pacto-actions release that pins a Pacto with `pacto ci`, a caller
  written by `pacto ci init` adds `with: {pacto-version: <this release>}`.
- e250ce8: pacto validate and pacto_check report `CONTRACT_BEHIND`, an info finding that
  never fails a run, when a contract declares an older pactoVersion. Its message
  says whether raising the version keeps what the contract means, names the
  finding the raise would add or says Pacto cannot tell until the errors are
  fixed. pacto_check adds it as a suggestion.
  
  pacto_edit raises pactoVersion only when that keeps the contract's meaning and
  otherwise fails with the finding the raise would add. Its change line now
  names the old version: `set pactoVersion to "2.4" (was "2.3")`, comes first
  and replaces the `set pactoVersion "2.1" for the external dependency` line. An
  edit that needs a raise now fails when the contract already fails validation,
  does not parse or declares an unknown or 1.x pactoVersion, where it used to
  overwrite the version.
  
  The fleet revision detail gains `pactoVersionCurrent` and
  `pactoVersionUnknown`, and `pacto fleet entity revision`, the TUI and the
  dashboard revision page show a behind or unknown version.
  
  The operator reads its `ContractOverrides` rule for ref configurations from
  validation, with no behaviour change, and its finding reference lists
  `CONTRACT_BEHIND`.
- bd0bdc4: `pacto ci` publishes a contract that declares an older `pactoVersion` as the current version, raised in memory, when that keeps what the contract means: only the version token of the bundled `pacto.yaml` changes, the bundle records the raise as a `migrations` entry in `pacto.inferred.yaml` and the plan adds one line per migrated or kept contract without changing the exit code. A raise alone does not republish an unchanged service, and the file in the repository is never rewritten. The fleet revision detail reads `2.5 (migrated from 2.4, inferred)`, with the inferred `migratedFrom` JSON key read only from a verified record, in `pacto fleet`, the TUI, MCP `pacto_fleet_get` and the dashboard revision page. The `CONTRACT_BEHIND` message now says when `pacto ci` publishes the contract as the current version.
- e250ce8: Release CLI binaries, `checksums.txt` and the dashboard, operator and delivery
  images now carry signed SLSA build-provenance attestations, verifiable with
  `gh attestation verify`. The images no longer carry BuildKit's unsigned
  per-platform provenance manifests.
- e250ce8: pacto init and pacto_create propose dependency ranges and write
  `compatibility: unknown` instead of declaring a guessed range. The proposal
  goes in a trailing comment: `^MAJOR.MINOR.0` of the lowest version the
  reconciled Pactos describing the called Service report, or of the dependency's
  contract in `--fleet`, and none when nothing was read or those Pactos disagree
  on the contract. A draft that writes a dependency declares pactoVersion 2.5.
  pacto_create and pacto_edit write `compatibility: unknown` when an agent gives
  no range. The CLI, the TUI, `Used by` and the dashboard say "range not
  declared" for such a dependency.
  
  The delivery controller's gate reason says range not declared for a consumer
  with compatibility unknown.
- bd0bdc4: pacto init --cluster and pacto_create with cluster complete each draft with
  the engine pacto ci uses and write a pacto.inferred.yaml into the draft
  folder. Each value names its source (manifest, label, runtime or fleet), when
  it was read and, for runtime and fleet facts, whether every node was observed.
  The running image digest is recorded and never declared, and a proposed range
  stays a proposal. The cluster read lists each kind of object in pages up to
  --max-items (max_items), takes --call-window (call_window) and resumes a read
  the bound stopped with --continue (continue). A kind of object you may not
  list reads as failed and the run goes on. A literal secret in a container's
  command or args moves to the draft's Secret. A published bundle whose
  inferred record carries cluster facts fails validation.
- 73ce984: pacto declare publishes a contract for a workload the cluster already runs as
  a contract-only version: 0.1.0 for a first declaration, else the published
  baseline raised by the change, with the baseline's deploy artifact reused and
  nothing built. Only a person's interactive Sigstore login (a browser, or a
  device code with --device) publishes a declared version; a key, an ambient
  OIDC token or a CI identity writes a write-once draft-<n> tag that a person
  accepts with --from-draft. The bundle's pacto.inferred.yaml gains a
  declaration block naming the signer, the inferred workload, the baseline and
  each proposed range accepted with --accept. pacto pull gains --verify-identity,
  --verify-issuer and --verify-key. The MCP tool pacto_declare is the first tool
  of the agent write contract (the existing pacto_publish_plan and pacto_publish
  stay outside it): it plans by default with an intent digest, always writes a
  draft carrying on_behalf_of and refuses with a stable code and the command a
  person runs. The fleet, explain, diff and the dashboard show a declaration's
  cluster facts, coverage and signer only when the bundle carries a verified
  signature by that person and the installation signer policy allows them.
- 89eedf2: The operator no longer writes a Pacto's status on every reconcile that lands in a
  new second. Each finding's evidence times (`observedAt`, `detectedAt`) are stamped
  when the evidence is read, so comparing them made almost every reconcile look like a
  change. They now refresh with the `lastReconciledAt` heartbeat, at least once every
  half check interval, and a status that is otherwise unchanged is not rewritten.

## 6.5.0

### Minor Changes

- da4494d: Add `pactoVersion: "2.4"` with `service.domain`, `service.offering`,
  `service.summary`, `service.lifecycle`, and `values` and a `configuration`
  selector beside a configuration `ref`. Every 2.3 contract is schema-valid under
  2.4, but 2.4 checks configuration refs strictly: a ref that cannot be resolved
  or that matches more than one provider configuration is an error, and a
  required ref configuration needs values in every environment. Raising a
  contract to 2.4 can therefore turn those warnings into errors. A `"2.0"` to
  `"2.3"` contract that sets any of the new fields reports `NEEDS_PACTO_2_4`.
  
  `service.domain` is the business domain a service belongs to, and `pacto diff`
  reports an added, changed or removed domain as `NON_BREAKING`. The operator reports the
  domain in `status.contract.domain` and writes `status.statusFormat` 2, so a
  service seen only through Kubernetes is still grouped by it. A status from an
  older operator leaves that service's domain unknown.
  
  The dashboard groups services by domain: domains have a list and a page with
  their services, owners, operational targets and attention, and the overview
  breaks services down by domain, with services that declare none under No domain
  and services whose domain Pacto cannot tell under Domain unknown. Sources that
  disagree on a domain raise `DOMAIN_CONFLICT`.
  The registry path that used to read "domain" now reads "Registry". Services with
  no owner from any source appear in attention as `unowned`. An operational target shows
  the environment it runs in when its Pacto carries the
  `delivery.pacto.trianalab.io/environment` label, and whether the revision it runs
  declares that environment; without the label it reads Unknown. The services list
  filters by declared capability. `pacto fleet search --business-domain`, the
  `pacto_fleet_search` MCP tool and the TUI accept a domain, `(none)` or
  `(unknown)`, and `pacto_edit`
  sets one.
- a6c189d: A delivery plan or proposal can carry a correlation id, such as a ticket or
  incident id: `pacto delivery plan|propose --correlation-id`, `correlation_id`
  on `pacto_delivery_operation_plan` and `pacto_delivery_operation_propose`, and
  `correlationID` in the dashboard's plan and propose bodies, and `pacto publish
  --propose --correlation-id`. The id is at most
  128 printable ASCII characters, checked by the client and by the operation
  admission policy. The automatic rollback, freeze and step-down the promoter
  raises after a change inherit its id, so `pacto delivery history
  --correlation-id` lists the changes of one incident.
  
  The intent digest now binds the cause a proposal cites (`--cause-verdict`,
  `cause_verdict`), never the correlation id, and `PlanStale` names a changed
  cause. Proposals that cite a cause need the CLI, the dashboard and the
  operator at the same release, in both directions: across releases the client
  and the promoter compute different digests, and the promoter finishes the
  Operation `Rejected` with `PlanStale`. Proposals without a cause are
  unaffected.
  
  An agent must name the person it acts for (`onBehalfOf`, `--on-behalf-of`,
  `on_behalf_of`), as the Kubernetes username the cluster authenticates them as,
  when it proposes a change, never itself, a service account or
  the promoter. The client, the promoter and the operation admission policy
  refuse an agent's proposal without one, with the reasons `NoPrincipal`,
  `SelfPrincipal` and `NotAPerson`; planning needs none, and changes the
  promoter raises itself need none. Existing agent automations that propose
  without naming a person must add it. The named person may not approve the
  change, and an approval of an agent's change that names nobody is refused.
  The name is asserted, never verified: it records who an agent says it acts
  for, and it does not stop a person who controls an agent's credentials from
  naming someone else and then approving the change.
  
  The dashboard's propose panel proposes the plan it shows when a reason or an
  on-behalf-of person is typed, with no false "Something changed" warning. Its delivery
  errors carry `differs`, the field that made a plan stale. The propose panel
  asks an agent who it acts for and takes a ticket or incident id.
  
  Fleet attention items whose fix is a contract edit carry `nextAction`
  (`{"verb": "edit-contract", "tool": "pacto_edit"}`), inferred from the item's
  code beside `nextStep`; it grants nothing, and unknown, stale, unresolved or
  non-compliant items carry none. `pacto_edit` returns `impact` (who the edit
  affects, from the session's fleet snapshot), `chain` (publish and promote,
  each with its tool and CLI command) and `executor` (who acts on the published
  revision), also on a dry run; `pacto_create` returns `chain`. The dashboard's
  target, revision and Change analysis pages offer **Plan…** for the operations
  the caller may take there, and a `correlationID` in the page URL fills the
  propose panel's ticket field.
- a6c189d: The dashboard's Metrics page, under Change and delivery, draws the run records
  in a stats repository as daily or weekly trends: breaking changes caught,
  consumers protected, gates, delivery rates, lead time per environment and
  coverage of contracts and observations. Every number is labelled unsigned statistics
  and links to the records behind it. Start the dashboard with
  `pacto dashboard --stats-registry` (or `PACTO_STATS_REGISTRY`); without one the
  page explains how to turn recording on. A signed-in viewer sees only the
  services their Kubernetes RBAC allows: hidden services are never named or
  counted. `pacto fleet status --stats-registry` (or `--stats-file`) writes a
  coverage record of the snapshot it read. The operator chart value
  `dashboard.stats.registry` points the managed dashboard at a stats repository.
- 1e7624b: An environment in `environments[]` can now declare its `lifetime`
  (`temporary` or `persistent`), an `expires` time (RFC 3339, only with
  `temporary`) and an `owner` in the shape of `service.owner` (pactoVersion 2.4).
  A lifetime nobody declared reads "not declared", never persistent. Once a
  temporary environment's `expires` has passed, `pacto validate` and
  `pacto_check` warn `ENVIRONMENT_EXPIRED`; Pacto deletes nothing for it.
  `pacto diff` classifies every change to these fields, and to an environment's
  `file`, as non-breaking.
  
  `pacto init --delivery --env` and `pacto_create` with `delivery` also declare
  each environment in `pacto.yaml` with an empty values file.
  `pacto_edit add_environments` takes `lifetime`, `expires` and `owner`, and
  `pacto_edit remove_environments` retires an environment and deletes the values
  file no other environment names. `pacto explain --environments a,b` and
  `pacto_check environments` list the configuration values two or more
  environments disagree on.
  
  A service's environments are one list in `pacto fleet entity service`,
  `pacto_fleet_entity` and the dashboard's service page: each environment the
  current revision declares or a visible target reports, with its declaration,
  its owner (declared, or the service owner labelled inferred), the targets
  observed there, its provisioning tally, the differences between environments
  and how the declarations changed between versions. On a delivery host the
  service page also shows the Stages for each environment.
  `pacto fleet entities --consumes <offering> --phase <phase> --environment <env>`
  and the matching `pacto_fleet_entities` arguments list the consumers in a
  provisioning phase in one environment.
  
  The delivery promoter emits the Kubernetes Events `EnvironmentCreated` and
  `EnvironmentDeleted` when a Stage is first reconciled and when it is deleted,
  and the recorder posts the CDEvents `environment.created` and
  `environment.deleted` to its CDEvents sink. Each names one Stage.
- 9cdf40f: `service.template` (pactoVersion 2.4) marks a contract as a golden path and
  names the generate plugins it offers, and `service.origin` (pactoVersion 2.4)
  records the golden path a service was created from as declared provenance
  (`ref` and the path's content `digest`). A `"2.0"` to `"2.3"` contract that
  sets either field reports `NEEDS_PACTO_2_4`; a repeated plugin reports
  `DUPLICATE_TEMPLATE_PLUGIN` and an origin that is neither an `oci://` reference
  nor a directory reports `INVALID_ORIGIN_REF`. `pacto diff` classifies every
  change to either field as non-breaking.
  
  `pacto init <dir> --from <oci-ref|dir> --owner <team>` creates a service from a
  golden path: it resets the identity, applies `--values` and `--set`, records
  `service.origin`, validates the result with its references resolved and only
  adds files. A path read from a registry is pulled by digest and, when the
  trust config (`--trust` or `$PACTO_DELIVERY_TRUST`) names a `role: template`
  key, must be signed by one; otherwise the signature step reads Unknown.
  `--run-plugins` runs only the plugins of the path you name. `--delivery`, with
  `--env`, `--registry-secret` and `--insecure-registry`, plans the cluster pieces
  from the created contract when the path publishes manifests under
  `publish.deploy`. The step list says what was checked and what Pacto cannot
  tell yet. The MCP `pacto_create` tool gains `from`, `values`, `set`,
  `run_plugins` and `domain`, and takes `delivery` and its options with `from`;
  `from` serves stdio only. `pacto_edit` gains `template`.
  
  A blank `pacto init` now writes `--owner`, `--domain` and a publish section,
  and no placeholder readiness block. `pacto_create` without `pactify` refuses a
  folder that already holds `pacto.yaml` and keeps any interface or schema file
  already there.
  
  The operational graph treats a service whose newest readable revision declares
  `service.template` and that runs nowhere as a golden path. Its dependencies and
  references are requirements, never consumption: impact, dependents, offering
  consumers, attention and the Overview population counts leave it out, and the
  Overview counts it in `goldenPaths` and `invalidGoldenPaths`. A running
  service that declares `service.template` stays a service and raises
  `GOLDEN_PATH_DEPLOYED`. A declared origin links to the golden path revision
  whose content digest matches. Entity lists take `template` (`only` or
  `exclude`) and `createdFrom` (MCP `created_from`), search takes `template` and
  marks golden path hits, and a service created from a path carries a creation
  checklist derived from what the fleet observes. A restricted viewer sees a
  golden path with no Kubernetes target, with the services created from it that
  they may not read counted. The CLI, MCP tools, dashboard (a Golden paths tab)
  and TUI show all of it. Consume snippets carry structured `entries`, and a
  values skeleton leaves out and names in `missingValues` every required value
  no candidate satisfies.
  
  The operator chart's `dashboard.repositories` (operator flag
  `--dashboard-repositories`) lists `oci://` references the operator-managed
  dashboard reads beside the contracts it discovers, so golden paths, which are
  never deployed, show on its Golden paths tab.
- a6c189d: People and agents now see the same organization and meet the same policy on
  every surface.
  
  Changes that callers notice:
  
  - An MCP server over HTTP serves only `pacto_schema` of the contract tools.
    `pacto_create`, `pacto_edit` and `pacto_check` read and write the server's
    folders and follow refs with its credentials, so they run beside the agent
    with `pacto mcp` over stdio.
  - A remote `pacto mcp --fleet` with `--auth-issuer` needs token exchange
    (`--exchange-client-id`): it asks the API server who each caller is, the way
    remote delivery does, in place of reading the token's claims.
  - `pacto mcp -t http` on loopback without `--auth-issuer` prints a bearer at
    launch (`pmcp_...`), and every request must carry it.
  - `pacto dashboard` bound beyond loopback without sign-in refuses to start
    unless `--allow-anonymous` (`PACTO_DASHBOARD_ALLOW_ANONYMOUS=true`) allows
    it. The operator passes `--dashboard-allow-anonymous` from the new chart
    value `dashboard.auth.allowAnonymous`, `true` by default with a warning in
    the install notes, so existing installs keep starting.
  - A bundle operation whose name starts with `pacto_` is skipped, so a bundle
    never takes a Pacto tool's name.
  - `pacto_impact` over HTTP, and the impact view of a dashboard that is not on
    loopback, accept only refs of revisions in the caller's view and read each
    at its digest-pinned ref.
  
  Additions:
  
  - Every MCP tool carries annotations (`readOnlyHint`, `destructiveHint`,
    `idempotentHint`, `openWorldHint`); a generated tool takes them from its
    HTTP method. `--allow-writes` and the stdio-only rules still decide what
    runs.
  - A bundle, `--fleet` and `--delivery` combine in one `pacto mcp` process,
    whose instructions describe only the modes it serves. `pacto_capabilities`
    reports the modes, the contract tools, the caller and how Pacto knows them,
    whether writes are exposed and the transport.
  - Six delivery read tools answer what the dashboard's delivery views show,
    with the caller's identity: `pacto_delivery_caller`, `pacto_delivery_inbox`,
    `pacto_delivery_environments`, `pacto_delivery_autonomy`,
    `pacto_delivery_published` and `pacto_delivery_refusals`. The CLI gains
    `pacto delivery caller`, `inbox`, `environments`, `autonomy`, `published`
    and `refusals` over the same route code.
  - `pacto fleet entities` and `pacto_fleet_entities` list any entity kind and
    take every filter the dashboard's entity list takes; a filter of one kind,
    such as `--source-kind`, lists that kind. `pacto fleet attention` and
    `pacto_fleet_attention` take `kind`, `key`, `source`, `status` and
    `stale-only`, `pacto_fleet_neighborhood` takes `max_edges` and
    `pacto_fleet_search` takes `label`. `pacto mcp --publish` serves
    `pacto_capabilities` too.
  - `pacto_fleet_revision_document` reads one document of a revision's bundle,
    as the dashboard's revision page does.
  - With `--verbose`, every MCP tool call logs one `mcp tool call` line with the
    tool, the caller and how Pacto knows them, the outcome, the duration and a
    keyed digest of the arguments.
  - Generated tool calls send `User-Agent: pacto-mcp/<version>`.
  - [Fleet views](https://pacto.run/latest/fleet-tools/) maps each question to
    its command, MCP tool and dashboard route.
- af4f27d: `service.lifecycle` (pactoVersion 2.4) deprecates a whole service with a
  sunset and a successor, and a configuration `ref` takes `values` and a
  `configuration` selector beside it (pactoVersion 2.4). Consumers of a deprecated service are warned with
  `DEPENDENCY_SERVICE_DEPRECATED` or `DEPENDENCY_SERVICE_SUNSET`, and `pacto diff`
  classifies the schedule like an interface lifecycle.
  
  Configuration references are now resolved and their values validated against
  the referenced contract's selected configuration schema in a new
  `configuration-refs` validation stage, in the fleet, the delivery gate,
  `pacto_check`, `pacto_edit` and the operator. `pacto validate`, `pacto push` and
  `pacto publish` fail with `CONFIG_REF_UNRESOLVED` on an unreachable
  configuration ref whose values or selection depend on it, like a policy ref; a
  `"2.0"` to `"2.3"` ref with no values anywhere only warns. Environment values
  of `"2.0"` to `"2.3"` ref configurations are now checked, and only 2.4 reports
  missing required values for a ref configuration. A failed configuration-refs
  stage does not skip environments. Impact, graph traversal and dependents count
  resolved configuration-reference consumers, and impact checks their values
  against the new provider schema. Neighborhood edges gain the
  `configuration_reference` relation.
  
  Provider adapters report provisioning status as `ResourceProvisioned`
  evidence, written with `pacto evidence provisioned`. A trust entry needs
  `allowedObservationKinds` listing `ResourceProvisioned` to report it. The
  Evidence Server's targets endpoint answers `pacto.dev/evidence-source/v3` with
  a `provisioning` list only when it holds provisioning reports, and v2
  otherwise, and target-state files accept `pacto.dev/fleet-targets/v2` with
  unsigned provisioning reports. Offering uses carry a provisioning status per
  environment that reads Unknown without a current report. `pacto fleet
  versions`, `pacto_fleet_versions` and the dashboard list each provider's
  versions with their lifecycle and range status, `--consumes` and `consumes`
  list an offering's consumers, and `pacto_edit` gains
  `remove_configuration_refs`, `add_environments`, `set_environment_values` and
  `lifecycle`. A provider with no Kubernetes target that declares its offering
  is visible to every signed-in viewer, with its targets hidden and its hidden
  consumers counted. `OfferingProvider.revisions` and `activeRevisions` become
  `versions`. `pacto explain` lists each configuration with its
  `environmentValues`, the effective values per environment an adapter
  provisions from.
  
  The operator resolves configuration references with host-scoped credentials
  and validates their values, `spec.overrides` and bound ConfigMaps against the
  resolved schema. `status.metadata` renders non-string values as JSON.
  The chart's `evidence.trust.configKey` (operator flag
  `--evidence-trust-config-key`) names a structured trust config inside the
  trust Secret, so the operator's Evidence Server can grant an adapter key
  `ResourceProvisioned`.
- a6c189d: A failing health check is reported as `HEALTH_FAILING` (category
  `Inconclusive`, severity `unknown`), and compliance stays `Unknown`: a failing
  endpoint does not contradict the contract. The operator reports it when the
  declared health endpoint answers with a 5xx other than 501, or when the
  readiness probe on the declared health path keeps every pod out of Ready;
  `pacto run` and `pacto agent` report it on a 5xx other than 501. A 501 or a
  405 stays `EVIDENCE_INSUFFICIENT`, as do a workload scaled to zero and
  endpoints the operator cannot map to the health port. `COLLECTION_FAILED` now
  means only that a collector query errored, an EndpointSlice read included. The Evidence Server re-evaluates the same evidence
  and reaches the same finding. The `CapabilityObserved` evidence payload gains
  the optional `healthy` key, which only a present capability may carry. Strict
  decoders reject unknown keys, so upgrade the Evidence Server with or before the
  operator.
  
  `pacto fleet`, `pacto mcp`, `pacto tui` and `pacto impact` now mark target
  evidence older than 24 hours as stale by default, the window the dashboard
  already uses. `--freshness 0` still skips the check, and every answer then
  carries the `FRESHNESS_NOT_EVALUATED` limitation, so a stale count of zero is
  never read as "nothing is stale"; the CLI also prints it as a note on stderr.
  The limitation does not change completeness.
  
  `pacto fleet overview`, the MCP tool `pacto_fleet_overview` and the dashboard
  overview answer "how healthy is the organization and how much do we know" in
  one shape. The overview summary gains `operationalHealth` (targets that are
  healthy, failing their own health check, unknown or declare no health check),
  `knowledge` with its gap kinds (`noSummary`, `noDomain`, `noInterfaceDocs`,
  `noReadiness`, `notDeployed`, `unverifiedCapability`) and an `unknown` bucket,
  `knowledgeItems`, `coverage` (assertions evaluated and required, and the
  targets that report none) and `staleCompliantTargets`. Every compliance tally
  gains `staleCompliant`, the Compliant targets or services that rest on stale
  evidence: a subset, never subtracted from `compliant`, drawn hatched. The
  entity list aggregate gains `targetHealth` and `knowledge`. The dashboard draws
  an Operational health band and a Knowledge band, and a target that is unknown
  is never counted as healthy. There is still no composite score.
  
  Ownership splits a service whose contract Pacto cannot read from a service
  that declares no owner: `ownership.unknown` and the filter value
  `ownership=unknown` are new, labelled Owner unknown. Each business domain row
  gains `failingHealth`, `ownerUnknown`, `notDeployed` and `withGaps`; owner and
  domain pages gain operational health, knowledge, readiness, services that run
  nowhere, services whose placement is unknown and unresolved and undeclared
  dependencies; owner and domain list rows
  gain `unknown`, `stale`, `failingHealth` and `withGaps` counts, and
  `sort=health` ranks them by those counts. New filters and sorts: `gap`
  (`--gap`), `sort=gaps` and `sourceHealth=incomplete`, which the new
  Incomplete sources entry point opens. The attention categories `health` and
  `knowledge` are new, and the dashboard's Attention view lists every category
  with each item's reason.
  
  Changed meanings: `ownership.unowned` and a domain row's `unowned` no longer
  count services whose contract Pacto cannot read; the lead "Services needing
  attention" tile and `servicesNeedingAttention` count every service with at
  least one attention item, and the tile's `itemCount` carries the item total;
  an `unknown` attention item names its cause in `code` (for example
  `EVIDENCE_STALE` or `EVIDENCE_MISSING`) and keeps `UNKNOWN` only when no
  cause is known; the CLI and MCP mark targets stale after 24 hours by default;
  and the evidence payload gains `healthy`. The dashboard's sidebar badge counts
  only attention items above `info`.
- 78fd229: `service.offering` (pactoVersion 2.4) names the platform offering a service
  provides to other teams such as `postgresql`, and `service.summary` a one-line
  purpose; `pacto diff` reports an added, changed or removed offering or summary as `NON_BREAKING`.
  The operator reports both in `status.contract.offering` and
  `status.contract.summary`.
  
  The dashboard gains an Offerings page. Each offering lists its providers with
  their versions, owners, interfaces, configuration and policies, the services
  that consume it and a snippet to consume it from a contract. A service page
  lists the platform offerings the service uses and, marked inferred, the
  providers its unresolved dependencies may mean. The capability filter and chips
  now read "Declared capability" and count each extension by its ref.
  `pacto fleet search --offering`, the `offering` argument of
  `pacto_fleet_search` and the TUI Offerings tab find providers, and `pacto_edit`
  gains `offering`, `summary`, `add_configuration_refs` and `add_policy_refs`.
- a6c189d: The delivery promoter can publish an unsigned run record of every operation it
  concludes to a repository you name with `delivery.stats.repository` (Helm) or
  `--stats-repository`. Records hold the type, outcome, verification, gate
  results, how long each operation was held, the class of who asked, the Stage
  and the digests, never a name. Publishing is best effort: a full queue or a
  registry error is counted in `pacto_delivery_stats_dropped_total` and never
  changes an outcome. `pkg/runrecord` describes `kind: operation` records.

### Patch Changes

- a6c189d: Provisioning keys can be scoped to provider repositories with
  `allowedProviderRepos` in the structured trust config. The Evidence Server
  refuses a provisioning report whose declared configuration or dependency ref
  names a repository outside the scope with HTTP 403 and the code
  `provider_not_allowed`, and it logs a warning at startup for every provisioning
  key with no scope. Older binaries reject a trust config that uses the field.
  
  An offering answer names who reports on it on the CLI, TUI, MCP and dashboard:
  `adapters` lists each adapter slug, producer and signature with the
  environments and phases it covers, `conflicting` counts requests whose adapters
  disagree and `unattributed` counts requests no adapter reported on. A report
  with no slug reads "unnamed adapter". `unresolvedUses` counts the declared
  references that may name a provider of the offering but did not resolve, and
  above 0 the answer carries `OFFERING_USES_UNRESOLVED` and is `partial`.
  
  Phase tallies count an unsigned Ready apart in `readyUnsigned`, and the CLI
  prints "N ready (M unsigned)". The dashboard shows an unsigned Ready as
  "Ready (unsigned)" in the info tone, so only a signed Ready reads positive.
  
  Impact's `CONFIG_REF_CONSUMERS_UNRESOLVED` and
  `POLICY_REF_CONSUMERS_UNRESOLVED` now count hidden consumers and count each
  consumer once instead of once per revision, so their numbers can change.
  
  The demo adds a `security-scanning` offering, provided by `platform-security`,
  with a signed and an unsigned report from the `scanner` adapter.
- 1e7624b: Follow a service through delivery on every surface. `pacto delivery status`,
  the `pacto_delivery_status` MCP tool and the dashboard show each Stage of a
  service in promotion order with its upstream, the one state the board counts,
  the version, contract and source revision it runs, its newest re-check with
  `Watched` and what you may ask for (`offers`: promote, unfreeze, freeze and
  undo, each with why or why not). `--why` and `/api/delivery/progress` say why
  a candidate cannot move yet, with each reason's fix and a dry-run plan that
  proposes nothing. Offers go unavailable when RBAC denies or cannot answer, and
  when the delivery identity policy cannot be read, with a `--delivery-namespace`
  hint when it is not found. A Stage whose admission policies are missing (Ready
  False `Unguarded`) and a Stage that observes (including one that reports no
  level) offer no promote, and none appears in `actions`.
  
  `pacto delivery lifecycle`, `pacto_delivery_lifecycle` and
  `/api/delivery/lifecycle` follow one version through every Stage, and
  `pacto delivery record get`, `pacto_delivery_record_get` and
  `/api/delivery/record` read one signed record by its id. History takes
  `--cause` and `--correlation-id` (`cause` and `correlation_id` in MCP, which
  also accepts durations for `since` and `until`); both narrow the timeline too.
  The CLI history shows applied, cause and correlation columns and marks lines
  that are not signed. `/api/delivery/plan` and propose return the full plan
  answer (`next`, `precedent` and `order`). Published versions show the source
  revision `pacto publish` stamps, an annotation, not signed, and link their
  fleet revision; a service whose Stages name two domains is listed once per
  domain. Delivery service filters match the service name exactly. A Stage
  waiting on exactly one held change names it (`heldOperation`). A fleet service detail carries
  `placement`, where its targets report it runs. The CLI labels an evidence
  gate's Pass as Checked, `pacto.contract` verdicts cite each Pacto's target,
  status, evaluation time and findings, a held promote on a frozen Stage names
  the `StageFrozen` conflict and the `CandidateUnverified` fix points at
  `spec.verify`. The operator uses the shared Ready reasons and auto-promote
  rule, and a held shadow promote keeps the person's question.
- 8517f96: Bump Go dependencies (sigstore, sigstore-go, go-jose, oras-go, prometheus,
  pflag, ginkgo and k8s.io/apiextensions-apiserver), dashboard frontend
  dependencies (jsdom 31, vite, vitest, playwright, mermaid, marked, d3 and
  svelte-check) and the cosign-installer, docker/login-action and CodeQL
  GitHub Actions.
- a39e7dc: Build with Go 1.27.4 (was 1.27.3) everywhere it's pinned (both modules,
  `go.work`, both Dockerfiles) for GO-2026-6859, a `net/http` vulnerability fixed
  in Go 1.27.4 and reachable from Pacto's code. No source changes.
- a6c189d: The demos ship generated run records, labelled unsigned statistics: the browser
  demo opens Metrics with about 90 days of records that follow the payments story,
  the Compose demo seeds CI records into its own registry and the Kubernetes demo
  records its real publishes and promoter operations on top of a seeded history.
  The delivery tour visits Metrics before its recap. The new guide "Measure what
  Pacto does" explains what is recorded, where it goes, how to turn it on in CI
  and in delivery, who sees which records and how to prune them, and the run
  record reference says for every field whether it can hold personal data.
- a6c189d: A service's detail now carries its `changes`: every declared change between
  the revisions Pacto holds (owner, business domain, offering, dependency,
  lifecycle and environment) and each validation finding that appeared or
  resolved, newest first in version order, each with the revision that shows it,
  the one it was compared with, its `provenance` and its `source`. `changes`
  replaces the unreleased `environmentHistory`. `pacto fleet entity service
  <key> --reached`, `reached` on a stdio `pacto_fleet_entity` and the service
  page add when each change's revision reached a Stage, from signed delivery
  records read as the caller; a change with no record reads "time not recorded",
  and "time hidden" when the caller may not read delivery. The TUI and the
  dashboard's service page show the same changes.
  
  A sequential owner handover is now an owner change, never `OWNER_CONFLICT`.
  `OWNER_CONFLICT` remains for targets that run revisions declaring different
  owners, or for two revisions of one version that disagree, and says when the
  link is inferred. Rankings, owner filters and owner pages count the current
  owner, and a former owner's page still lists the revisions it declared.
  
  `pacto delivery history`, `pacto_delivery_history` and Delivery history name
  the fleet revision of every artifact and the `pacto.impact` verdict each
  record signed, apart from a re-analysis against today's graph; blame names the
  revision too. `pacto delivery history --at`, `at` on `pacto_delivery_history`
  and `?at=` on the dashboard answer which revision each Stage ran at a past
  time, from signed records, and read `unknown` where no record holds.
- a6c189d: A service's detail lists every resource it consumes. A use of a provider that
  declares no offering now shows once a provider reports on it, and the service's
  `hiddenProviders` says at least how many resources come from providers the
  viewer may not see. Each use carries `providerOwner`, `providerAvailability`,
  `requested` (the values the contract declares, on the configuration-reference
  row) and `consumption`, which reads `not-reported` until a provider reports
  usage or cost. A new `provisioning` attention category raises
  `PROVISIONING_FAILED` and `PROVISIONING_STALE`; a resource's phase never changes
  the service's compliance. `pacto fleet entity service` and the TUI's service
  page print a Resources block with provenance, and the dashboard's service page gains a Resources section
  that joins each use with its requested configuration.
  
  Provider adapters can report a resource's usage and cost with the new
  `ResourceUsage` observation kind, written by `pacto evidence usage`. Only a key
  that lists `ResourceUsage` in `allowedObservationKinds` may report it, scoped by
  `allowedProviderRepos` like `ResourceProvisioned`, and an EvidenceSet carries
  one provider-reported kind only. The Evidence Server's targets endpoint lists
  usage under schema `pacto.dev/evidence-source/v4`, written only when it holds
  usage. `consumption` reads `reported`, with the figures, only for a signed,
  fresh, uncontested report about the current revision; otherwise it reads
  `unknown` and keeps the raw figures apart under `reported`. The CLI, MCP and the
  dashboard's Resources section show both, and Pacto never sums or converts a cost.

## 6.4.1

### Patch Changes

- d44ced1: Dependency bumps from Dependabot in one go: `bubbletea` 2.1.0 → 2.1.1, `huma`
  2.39.1 → 2.40.0, `prometheus/common` 0.72.1 → 0.73.0 and `sigstore` 1.10.9 →
  1.11.1 in the engine, and `k8s.io/api`, `apimachinery` and `client-go` 0.37.1 →
  0.37.2 in both modules. No source changes.
  
  `sigstore` 1.11 needs Go 1.27, so Go goes 1.26.10 → 1.27.3 everywhere it's
  pinned (both modules, `go.work`, both Dockerfiles), and golangci-lint goes
  v2.13.0 → v2.14.0 because v2.13 can't load Go 1.27 code.
  
  Heads-up: Go 1.27's gzip writes different bytes, so `pacto push` now produces different OCI bundle digests for the same content than older binaries did. The published demo bundles get re-published once via `release/demo-bundle-migration.txt`.

## 6.4.0

### Minor Changes

- 0813b6e: Delivery matches contract environments to Stages. A promote runs a new
  `pacto.environment` check that compares the Stage's `spec.environment` with
  the environments the version's contract declares, using the same
  `environments` stage as `pacto validate` on the version's bundle.
  
  - A contract that declares no `environments` passes the check, which says it
    does not apply, so services that do not use environments are unaffected.
  - A contract that declares environments but none named like the Stage's
    `spec.environment` waits for the service's team to approve it, for example
    `version 1.1.0 declares no environment prod for Stage payments-prod (it
    declares dev, staging)`. So does one whose values for that environment fail
    with `ENVIRONMENT_VALUES_INVALID`, `ENVIRONMENT_VALUES_MISSING` or
    `ENVIRONMENT_UNKNOWN_CONFIGURATION`, each located in the values file. When
    the version also waits for a consumer's team, the service's team is asked
    too, and the question names every team.
  - Values Pacto cannot check (`ENVIRONMENT_VALUES_UNVERIFIED`) wait for a
    person to accept the unknown.
  
  The promoter also holds a promote that leaves a consumer with a required
  guarantee unmet, the consumers `pacto impact` lists for the change. Like a
  consumer whose range refuses the version, it holds wherever the consumer runs,
  including when Pacto cannot place it. The consumer's team is asked, and the
  question names consumer, provider and guarantee. A rollback to such a version
  waits the same way. An unmet guarantee of an optional dependency holds
  nothing.
  
  The dashboard labels the check "Environment values" and shows N/A when it
  does not apply. The Stage's `spec.environment` field documents the match.
- 0813b6e: Add `pactoVersion: "2.3"` and `environments`, so `pacto validate` checks the
  configuration values each environment uses against the schema of every
  configuration they name. Every 2.2 contract is valid under 2.3. A 2.3 contract
  needs Pacto core 4.4.0 or later and operator 6.4.0 or later. A `"2.0"`, `"2.1"`
  or `"2.2"` contract that declares `environments` reports `NEEDS_PACTO_2_3`.
  
  ```yaml
  pactoVersion: "2.3"
  configurations:
    - name: chart
      schema: chart/values.schema.json
      required: true
  environments:
    - name: staging
      file: environments/staging.yaml
    - name: production
      file: environments/production.yaml
  ```
  
  An environment's file maps each configuration name to that environment's
  values, for example `chart: {replicaCount: 5, ingress: {host: shop.example.com}}`.
  It ships in the bundle like any other referenced file. Values hold references
  to secrets, such as a Secret name; keep secret material out of the file.
  
  - `pacto validate` reports a duplicate environment name
    (`DUPLICATE_ENVIRONMENT_NAME`), and a file that is missing or whose path
    leaves the bundle (`FILE_NOT_FOUND`). A new `environments` stage, after
    `policy`, merges each environment's values over the configuration's default
    `values` and checks the result against its schema
    (`ENVIRONMENT_VALUES_INVALID`). A `null` in an environment's file removes
    that key from the merged values. The stage reports values for a
    configuration the contract does not declare
    (`ENVIRONMENT_UNKNOWN_CONFIGURATION`) and a required configuration whose
    defaults alone fail its schema when an environment omits it
    (`ENVIRONMENT_VALUES_MISSING`). Each error names the environment, the
    configuration and the JSON Pointer of the value, and carries the
    environment's file. A schema violation and an unknown configuration also
    carry the line and column of the value, and a file that does not parse
    carries the line the parser names. A configuration whose schema is behind a
    `ref`, or a run with no bundle files, reports `ENVIRONMENT_VALUES_UNVERIFIED`,
    a warning, and the stage is skipped with a reason naming it. Without
    `environments` the stage is skipped.
  - `pack`, `push`, `publish`, the operator, the dashboard and `pacto_check` run
    the environments stage too, so a version whose values break an environment
    is refused there as well.
  - `pacto diff` reports an environment added as non-breaking, one removed as
    potentially breaking and every changed value in its file as non-breaking, at
    `environments[<name>].<configuration>.<path>`.
  - `pacto explain` and the MCP contract summary list the environments.
  - A validation error carries `file` when it points into a file other than
    `pacto.yaml`, in `pacto validate` and in `pacto_check`. The text output of
    `pacto validate` widens its stage column by one character.
- 0813b6e: The Pacto status records the guarantees of the contract, so the fleet the
  promoter builds from Pacto status evaluates them as a fleet built from
  published bundles does.
  
  - `status.interfaces[]` adds `guarantees`, `lifecycle` and
    `compatibilityEpoch`, under the contract's own field names.
  - `status.dependencies[]` adds `requires`, one entry per interface of the
    provider with the guarantees the dependency relies on.
  - The promoter's fleet rebuilds each Pacto's interfaces from its status. A
    dependency whose provider runs in the cluster reports its guarantees as met
    or unmet, and as unknown when no Pacto of the provider runs there. The
    impact analysis lists a guarantee the candidate does not meet under each consumer
    whose status records the requirement.
  
  - `status.statusFormat` is `1` on every status this operator writes. It says
    the status records guarantees, so a missing one means none is offered.
  
  The fields are optional and the CRD version stays `v1alpha1`. Pactos last
  reconciled by an older operator carry none of them until the operator
  reconciles them again, which it does for every Pacto when it starts. In that
  window the promoter reads a status without `statusFormat` as guarantees
  unknown: a dependency on that provider reports its guarantees as unknown,
  never unmet, and a breaking or possibly breaking change to a service whose
  consumer has such a status waits for a person to accept the unknown.

## 6.3.0

### Minor Changes

- 039d160: Add `pactoVersion: "2.2"` and an interface lifecycle, so a provider can retire
  an interface on a schedule its consumers can see. Every 2.1 contract is valid
  under 2.2, which also carries an interface's `compatibilityEpoch` and
  `guarantees` and a dependency's `requires`. A 2.2 contract needs Pacto core
  4.3.0 or later and operator 6.3.0 or later. A `"2.0"` or `"2.1"` contract that
  uses a 2.2 field reports `NEEDS_PACTO_2_2` for each.
  
  ```yaml
  pactoVersion: "2.2"
  interfaces:
    - name: orders-v1
      type: openapi
      ref: interfaces/orders-v1.yaml
      lifecycle:
        deprecated: "2026-10-01"
        sunset: "2027-04-01"
        successor: orders-v2
  ```
  
  - `pacto validate` checks that both dates are `YYYY-MM-DD`, that the sunset is
    not before the deprecation (`INVALID_INTERFACE_LIFECYCLE`) and that the
    successor names another interface or is an absolute URL
    (`INTERFACE_SUCCESSOR_UNKNOWN`). A 2.0 or 2.1 contract with a lifecycle
    reports `NEEDS_PACTO_2_2`.
  - `pacto validate --closure` warns a consumer about each deprecated interface
    of a service it depends on directly, naming the interface, its sunset and its
    successor (`DEPENDENCY_INTERFACE_DEPRECATED`). From the sunset date the code
    is `DEPENDENCY_INTERFACE_SUNSET`.
  - `pacto diff` reports deprecating an interface as non-breaking and moving its
    sunset earlier as potentially breaking. Removing an interface before its
    sunset stays breaking, and the reason says so.
  - `pacto explain`, the MCP contract summary and the dashboard API show an
    interface's lifecycle.

## 6.2.0

### Minor Changes

- 67de328: Delivery always installs its admission policies, and a promoter started
  without `--admission-policies` admits no operation and counts no approval: its
  Operations and Stages show `Unguarded`.
  
  Breaking for delivery (alpha): the chart removes
  `delivery.admissionPolicies.enabled` and
  `delivery.admissionPolicies.allowUnguarded`, and fails to render while either
  key is set. Delete both from your values. To render offline for `helm lint`
  or a `helm template` without `--api-versions`, set
  `delivery.admissionPolicies.skipCapabilityCheck=true`, which skips only the
  Kubernetes 1.30 and ValidatingAdmissionPolicy API check. An upgrade with
  `--reuse-values` carries the old `enabled: true` over, so use
  `--reset-then-reuse-values`.

### Patch Changes

- 9d4ec34: Make Pacto easier for an agent to drive from the CLI help and the MCP tool
  text alone.
  
  **`pacto impact` has a new exit status.** It now exits `2` when a breaking
  change cannot be shown to be safe. A CI job that treated any non-zero exit as
  a failure fails on these runs too; one that gates on deployed impact alone can
  treat `2` as a pass.
  
  `pacto impact` and the fleet tools no longer give answers that read as safe
  when they are not.
  
  - `pacto impact` adds the new revision to the snapshot when no fleet source
    holds the changed service, so `--local ./fleet` with only the consumers
    finds them instead of answering "No affected consumers".
  - Every impact answer ends in a release gate, `gate` and `gateReason`, and the
    exit status follows it: `0` clear, `1` blocked (a breaking change reaches an
    incompatible consumer on a known target) and the new `2` unverified (a
    breaking change on a partial answer, or with consumers none of which is shown
    to be safe). A declared-only run of a breaking change with consumers now
    exits `2` instead of `0`. The `pacto_impact` MCP tool, the dashboard's Change analysis
    view and the terminal UI show the same gate and its reason.
  - On a breaking change, a consumer whose range accepts the new version carries
    a `note`: the range match does not show that it avoids what the change
    removes. An open range such as `>=1.0.0` is named as open.
  - A declared dependency carries `rangeStatus` (`satisfied`, `unsatisfied` or
    `unknown`) beside `resolved`. A provider in the fleet at a version outside the
    range is reported by `pacto fleet status`, `pacto_fleet_status`, `explain`
    and the dashboard's attention list as `DEPENDENCY_RANGE_UNSATISFIED`, in the
    new `out-of-range` category (`--unsatisfied-ranges`, `unsatisfied_ranges`).
  - `pacto_fleet_status` with no category selected, including empty input,
    reports every category, as `pacto fleet status` does. It returned
    `items: null` before.
  - `owner` has one shape in `search` and `get`, the contract's
    `{team, dri, contacts}`, and is left out when no contract declares one. A
    service read only from Kubernetes takes its owner from the operator's
    `status.contract.owner`, where it was empty before.
  
  Delivery plans are readable to an agent from the tools alone. The CLI and the
  MCP delivery tools now say the same thing. The operator's promoter shares this
  code, so its messages and the Rejected-plan behaviour change with it.
  
  - `pacto delivery candidates` and the `pacto_delivery_candidates` tool list the
    versions a Stage may take, with their digests: what its candidate source
    offers that `pacto publish` published. The `to` of plan and propose takes a
    version (`3.0.0`), a tag or a digest. A version or a tag must name exactly one
    candidate; Pacto refuses one that names none or several, or that it cannot
    match because a candidate cannot be read, and says why. A missing `to` says
    where to find a valid value.
  - A plan carries `next`: which teams must sign (and that their approval also
    meets a Stage's rule that a person approves every promote), that an agent
    cannot answer and the operation is then Held, and that an operation nobody
    decides before its approval deadline concludes Expired with nothing changed.
    `pacto delivery get`, `pacto_delivery_get` and `pacto delivery explain` say
    what happens at the deadline of a held operation.
  - A plan predicted Rejected asks nobody anything, and its failing verdict says
    what to do first, such as promoting the version on the upstream Stage.
  - The message for a consumer that must move first names the Stage to promote it
    on in plain words.
  - `PlanStale` names the reason or the on-behalf-of person when a propose adds
    one the plan did not have, and otherwise lists what the intent digest binds
    instead of saying the Stage moved.
  
  `pacto init` and `pacto_create` with `pactify` read more of a service into its
  contract. The workload's environment, including the ConfigMaps it reads,
  becomes a configuration schema with each value as its default. A URL in it
  that names another service in the cluster becomes a dependency: with that
  service's contract in `--fleet`, its bundle and a range from its version;
  without it, a placeholder range that the contract comment and Unknown name. A
  readiness, liveness or startup probe becomes a health check.
  
  `pacto init --describe-only` (`describe_only` in `pacto_create`) writes a
  contract that only describes the service: no publish section, no signing key
  and no `.pactoignore`. Without it, `init` still writes the publish section and
  now says how to leave it out.
  
  `pacto init`, `pacto_create` and `pacto_edit` flag an owner written as
  `team/billing`, and `pacto_check` suggests the `pacto_edit` call that writes
  `billing`. `pacto_check` also explains how to declare a service of
  your own whose contract is not published yet, so it shows as unresolved until it
  is. The contract schema and the `DEPENDENCY_REF_REQUIRED` message say the same.
  
  The MCP server instructions, `pacto_schema` and `pacto --help` now describe
  what a contract holds and say delivery is opt-in, and `pacto_schema` returns
  how to describe an AI agent as a service.

## 6.1.0

### Minor Changes

- 407c06e: The `pacto-operator` chart renders every CRD as a template from
  `files/crds/`, which `make sync-crds` fills from `config/crd/bases`. `helm
  upgrade` now updates the `Pacto`, `PactoRevision` and `NodeRuntimeObservation`
  CRDs and adds new ones, and `helm uninstall` keeps every CRD
  (`helm.sh/resource-policy: keep`). The delivery CRDs still follow
  `delivery.enabled`. Set `crds.install=false` to manage the CRDs yourself.
  
  **Upgrading:** CRDs an older chart installed from its `crds/` directory are not
  part of the release, so `helm upgrade` stops with `invalid ownership metadata`.
  Label and annotate them for your release once, as
  [Upgrade the operator](https://pacto.run/latest/integrations/kubernetes/upgrade/#hand-older-crds-to-helm)
  shows, then upgrade.
- 407c06e: The `pacto-operator` chart has a `global` block shared by every workload it
  runs (the controller, the delivery promoter and the recorder):
  `global.imageRegistry` (default `ghcr.io`), `global.imagePullSecrets`,
  `global.commonLabels`, `global.podSecurityContext` and
  `global.securityContext`. A component's own `podSecurityContext` or
  `securityContext` replaces the global one, and its `imagePullSecrets` follow
  the global ones. The delivery pods take `delivery.podAnnotations` and
  `delivery.podLabels`.
  
  **Changed values:** `image.repository` and `delivery.image.repository` no
  longer carry the registry (`trianalab/pacto/operator`,
  `trianalab/pacto/delivery`). Set `image.registry` or
  `delivery.image.registry` for one image, `global.imageRegistry` for all, or
  `global.imageRegistry=""` to give each repository as a whole reference. A
  repository that already starts with a registry host (`ghcr.io/...`,
  `localhost:5001/...`) stays the whole reference, so older values keep working. The
  top-level `podSecurityContext` and `securityContext`, and their `delivery.`
  counterparts, default to empty and fall back to the global ones.
- 407c06e: The `pacto-operator` chart can install [zot](https://zotregistry.dev) and
  [Dex](https://dexidp.io) from their official charts (`zot.enabled`,
  `dex.enabled`, both off by default). The chart ships the profile
  `values-quickstart.yaml`, which turns both on for an evaluation cluster: zot
  holds the delivery record streams, Dex signs people in to the dashboard and
  the chart generates the dashboard's client secret, the first sign-in password
  and the recorder's signing key (`delivery.recorder.signing.ed25519.generate`)
  at install. See
  [Quickstart with a bundled registry and sign-in](https://pacto.run/latest/integrations/kubernetes/quickstart/).
- 407c06e: A dashboard people sign in to now reads delivery Stages and Operations from one
  shared cache, which its ServiceAccount lists and watches, instead of listing
  them again with every person's token. Each person sees only what their own
  RBAC allows: the dashboard asks the API server who their token is and, with a
  SubjectAccessReview, whether they may make the same list or get, keeping each
  answer 10 seconds; a list across every namespace needs a cluster-wide allow.
  Every action (propose, approve, cancel, roll back, unfreeze) and every read it
  is built on still uses the person's own token, and the dashboard reads with
  that token until the cache has loaded and for a moment after the person
  changes something. With 2,000 Stages and 10,000 Operations, fifty people
  opening the inbox at once wait about a second instead of 12. The operator
  grants the dashboard's ServiceAccount get, list and watch on Stages and
  Operations, nothing more in the delivery group, and holds that right itself
  while the dashboard is enabled.
- 407c06e: A shared dashboard can sign people in, and then shows nothing until they do.
  `pacto dashboard` takes an OpenID Connect issuer (`--oidc-*`, the client secret
  in `PACTO_DASHBOARD_OIDC_CLIENT_SECRET`), a private issuer CA
  (`--oidc-ca-file`), an internal issuer address (`--oidc-internal-issuer-url`),
  the API server's claim mapping, session lifetimes (`--session-idle-timeout`,
  `--session-max-age`) and `--token-login`, which takes a pasted Kubernetes token
  for clusters that trust no identity provider. The API server names each
  signed-in person (SelfSubjectReview), and every view and action runs with
  their token and RBAC. `/api/session` says who is signed in and how; every
  other endpoint answers `401` with the code `LoginRequired` until they sign in.
  The header names who they are, and the sign-in button says Sign in with OIDC
  or names the provider (`--oidc-display-name`). A remote `pacto mcp` reads the
  same claim mapping flags and logs each caller as the mapping names them.
  
  The `pacto-operator` chart gains `dashboard.auth`: `oidc` (`issuerURL`,
  `internalIssuerURL`, `caBundle`, `clientID`, `clientSecretRef`, `redirectURL`,
  `extraScopes`, `displayName` and the claim mapping `usernameClaim`,
  `usernamePrefix`, `groupsClaim`, `groupsPrefix`), `session` (`idleTimeout`,
  `maxAge`) and `tokenLogin.enabled`. See
  [Dashboard authentication](https://pacto.run/latest/integrations/kubernetes/dashboard-authentication/).
- 407c06e: A dashboard people sign in to now shows each person only what Kubernetes RBAC
  lets them read. A namespace's services, revisions, targets, edges and evidence
  appear only if the person may list Pactos there, checked with a
  SubjectAccessReview for their username and groups, as the API server names
  them, and kept a minute. One filter covers every fleet view, counts, search, the graph, change
  analysis and a remote `pacto mcp --fleet` with `--auth-issuer`. The dashboard
  says when services are hidden without naming them, and a service page counts
  the hidden services on each side. A service known only from a registry, with no
  namespace, shows only to people who may list Pactos in every namespace. Local
  and sign-in-free dashboards are unchanged.
  The operator grants the dashboard's ServiceAccount create on
  `subjectaccessreviews` and holds that right itself while the dashboard is enabled.
- 407c06e: Add the Pacto delivery promoter and recorder, an opt-in component with its own
  image and API group, installed by the `pacto-operator` chart under
  `delivery.enabled` into its own namespace, and tie every Pacto check result to
  the version it evaluated. The operator holds no role in the delivery namespace,
  so it cannot run a pod as the promoter or the recorder or mint their tokens.
  
  **Pacto status.** `Pacto.status.evaluatedRevision` names the contract digest
  and the workload object and generation an evaluation read, and its
  `kernelCoverage` says how far the node agent's view could be trusted
  (`Complete`, `Partial`, `Failed` or `Stale`). A consumer acting on
  `contractStatus` must check `evaluatedRevision` first, as the promoter does.
  The Pacto status also accepts `mcp` interfaces, so a service that exposes tools reconciles.
  `status.observedCallers` lists the workloads the node agent saw calling the
  target's Service that no Pacto describes, and `status.observedCallersCoverage`
  says whether that list is complete, partial (with a reason such as
  `shared-netns` or `stale-node`) or unavailable; delivery holds a breaking
  change on either. Host-network pods in kube-system and the other cluster
  namespaces and in the node agent's own namespace do not make that coverage
  partial; `controller.kernelEvidence.callerIgnoreNamespaces` adds more.
  
  **Check results change for every operator user**, delivery on or off. A
  dependency that resolves to the same service in several namespaces now
  resolves to the one in the consumer's own namespace when there is one (a
  service in test calls the provider in test), where before the match was
  ambiguous (Insufficient) unless exactly one of them satisfied the declared
  range. The node agent's evidence leaves out pods being deleted, so a
  pod still shutting down no longer counts toward kernel coverage or findings,
  and a workload with no running pod has `Partial` kernel coverage.
  
  **The API.** `delivery.pacto.trianalab.io/v1alpha1` (Alpha, in the kubectl
  category `pacto-delivery`) adds `Stage` (one service
  in one environment, whose pointer is the artifact digest it runs), `Operation`
  (one decision, with an immutable spec) and `Approval` (a person's decision
  bound to an operation's uid and intent digest and to the approver's groups).
  
  **The promoter** (`ghcr.io/trianalab/pacto/delivery`, subcommand `promoter`)
  admits each operation and promotes only a version `pacto publish` published:
  the Stage's candidate `OCIRepository` must set `spec.verify` naming the
  publisher, and a downstream Stage takes only what its upstream Stage verified
  and offered (`status.published`, `status.offered`). Anything else is refused as
  `NotPublished`, and a Stage that cannot check its candidates says why in its
  `Ready` condition. It then compares the contracts, checks every consumer's
  declared range, holds for a person when a consumer in the Stage's environment
  would break or Pacto cannot see enough and writes to `status.plan.order` which
  consumer must move first, planned again while the change waits. It accepts an
  approval only from a person in a team the question names (chart
  `delivery.identities.teamGroupPrefix`); a question that names no team is answered by
  nobody unless `delivery.identities.requireOwnerTeam` is false, and with
  `delivery.identities.humanGroups` set only those groups count as people. The chart
  publishes these identities in the ConfigMap `pacto-delivery-identities`, which
  the promoter runs with and the CLI, the MCP server and the dashboard read, with
  the name and type of each gate provider (never its URL or signers) so a
  client's plan predicts an eval check's hold as the promoter does. It takes the Stage lock with one
  compare-and-swap, moves the pointer, waits for the apply and runs the verify
  checks the Stage lists in `spec.gates.verify.checks`: the Pacto contract check,
  providers from `delivery.gates.providers` (`mira`, `http` or `eval`, whose
  check names the contract suite it runs in `suite`) and the built-in
  `pacto.runtime`. Checks run again every `spec.gates.verify.recheck` after
  release. Unknown never passes and never rolls back. A confirmed failure is
  never promoted again (the Stage keeps its last 50) and gets one bound rollback;
  a second failure, a version a person chose, nothing safe to go back to, a
  refused automatic rollback, an outcome
  that cannot be established or an edit of the pointer the promoter did not make
  freezes the Stage. A Stage starts on `spec.startLevel` (`observe` by default;
  an admin creating a Stage may pick any level) and only an `autonomy` operation moves `status.level` after that;
  on `auto-nonbreaking` and `autonomous` the promoter promotes the newest
  eligible candidate itself. It records what an observe Stage would have done in
  `status.shadow` (the newest 20), proposes the next level in `status.proposal`
  after `spec.autonomy.proposeAfter` verified changes (10 by default) and, after
  an automatic rollback of a version it shipped on its own, lowers the Stage one
  level through an operation named `<failed operation>-stepdown`. `kubectl get
  stages` shows the level. `spec.auto` is gone. A breaking change no contract depends on also waits for a person,
  since a service without a contract may call it, unless the Stage sets
  `gates.impact.declaredConsumersOnly`.
  
  The promoter emits Events when it holds, concludes, rolls back or freezes and
  exports `pacto_delivery_operations_total`, `pacto_delivery_verdicts_total`,
  `pacto_delivery_stage_frozen` and `pacto_delivery_stage_watched` (chart
  `delivery.metrics.*`). Each Stage says in `Watched` whether its running version passed
  its latest re-check and in `Mediated` whether its pointer alone decides what
  runs, gives every condition an observed generation and publishes the
  promoter's login freshness in `status.authFreshness`. The freshness is off by
  default, so a person decides with the sign-in they have; set
  `delivery.promoter.authFreshness` (a duration such as `15m`) to make deciding
  need a recent sign-in. An approval the promoter
  passes over is named on the operation with the reason.
  A Stage reconciles when its operations, its upstream Stage, its
  OCIRepositories, the Kustomizations that apply them or its Application change,
  and every `delivery.promoter.resync` (a minute) otherwise. The promoter reads
  the apply OCIRepository's digest from the apiserver wherever it decides on it,
  and its client allows 50 requests per second, bursting to 100
  (`--kube-api-qps`, `--kube-api-burst`).
  
  **Reach (experimental).** A Stage applies through a Flux `OCIRepository` by
  default, or, as an experimental option, through an Argo CD Application with an
  OCI source (`applyRef.kind: Application`, chart `delivery.argocd.enabled`). `candidates.upstreamRecords` lets a
  Stage follow a Stage in another cluster from that cluster's signed records,
  read with `delivery.promoter.upstreamTrust`; without it the Stage is not Ready
  (`UpstreamUntrusted`), and while those records cannot be read or lost their
  newest entries it is not Ready either (`UpstreamUnreadable`). An unrecordable
  stand-in upstream stops the follower too, until a person of the service's team
  checks it and raises an `acknowledge` naming its record id with a reason
  (`status.upstreamAcknowledged`), or break-glass overrides. Ready also names
  an applier the promoter cannot write through. Only a Flux `OCIRepository` with
  `spec.verify` admits a new version, so the first Stage of a service needs Flux
  even when Argo CD applies it. A freeze is local: it does not stop followers. Argo CD and cross-cluster reach
  may change more than the rest of delivery.
  
  **The recorder** (subcommand `recorder`, chart `delivery.recorder.*`, off by default)
  is the only delivery component that holds the signing key and the registry
  push credentials. With an Ed25519 key the operator, which reads every Secret,
  can read the key too, so prefer a KMS key or keyless signing. It
  writes a signed record of every operation that ends, in order per Stage,
  attaches it to the versions and contract involved, confirms the Referrers API
  lists it and only then advances the Stage's stream. A record can be late, and every
  operation that ends gets one. It signs with an Ed25519 key, a KMS key or keyless through a projected
  service account token, verifies each stream against its trust config before
  extending it, freezes a Stage whose stream is in conflict and can post a
  CDEvent per record. A record of an autonomy operation carries `outcome.level`
  (`from` and `to`). `RecordStoreReady` says whether records are being written,
  and `pacto_delivery_records_pending` shows the lag. With the recorder on, the
  promoter deletes recorded operations after `delivery.recorder.operationTTL` (a week),
  never the one a Stage runs.
  
  **The `delivery` section of the `pacto-operator` chart** (`delivery.enabled`,
  off by default; the default render is unchanged) installs both in
  `delivery.namespace` (`pacto-delivery`, created by the chart and never the
  release namespace) with the
  Stage, Operation and Approval CRDs, their own ServiceAccounts and RBAC, the
  `<release>-delivery-agent` and `<release>-delivery-approver` roles and
  ValidatingAdmissionPolicies that bind an operation's actor to the requesting
  user, keep approvals to people (with `delivery.promoter.authFreshness` set,
  people with a login time, which the apiserver maps to
  `userInfo.extra["delivery.pacto.trianalab.io/auth-time"]`), keep the
  pointer to the promoter or break-glass, keep the promoter itself to the pointer
  field and keep the record fields to the recorder. Every delivery object is
  named `<release>-delivery[-part]`. It refuses to render below Kubernetes 1.30,
  without the ValidatingAdmissionPolicy API or without the policies unless
  `delivery.admissionPolicies.allowUnguarded` is set; the promoter admits no
  operation and counts no approval while they are missing.
  `delivery.promoter.registryCredentials.secretName` lets the promoter read a
  private contract or deploy repository. The delivery CRDs are chart templates
  with `helm.sh/resource-policy: keep`: `helm upgrade` updates them and
  `helm uninstall` leaves them and their history in place. The delivery image is
  published, signed and versioned with the operator.
  
  **The chart's images** gain `image.digest` and `delivery.image.digest`: set
  one to a `sha256:` digest and that image is pulled as `tag@digest`, so the pod
  runs exactly that image whatever the tag later points at.
  
  **The `pacto-operator` chart** gains `dashboard.delivery` for the managed
  dashboard's delivery views: `namespace` (where delivery publishes its identity
  policy), `trust` (the ConfigMap holding the trust config History verifies
  records with) and `miraURL`. The dashboard's role gains no delivery right and
  no impersonation. The operator now passes the managed dashboard its namespace
  scope in `PACTO_DASHBOARD_NAMESPACE`, the variable the dashboard reads.

### Patch Changes

- 9f5f638: Update `github.com/go-jose/go-jose/v4` to v4.1.6 to fix CVE-2026-116587, a
  denial of service when parsing JWKs that contain RSA keys. It reaches the
  `pacto` binary and the operator through OIDC sign-in and Sigstore signing.
  
  `golang.org/x/net` moves to v0.62.0 (GO-2026-6860, GO-2026-6866) and the
  operator's `github.com/google/cel-go` to v0.30.0 (GO-2026-6094). govulncheck
  finds none of the three reachable, so this is hygiene rather than an exposure fix.
  
  The dashboard frontend's dependencies are updated too, which fixes the known
  advisories in the bundle the `pacto` binary and the dashboard image serve:
  DOMPurify 3.4.17, KaTeX 0.18 (used by Mermaid diagrams), devalue 5.9.4 and
  source-map-js 1.2.2. The build and test tooling moves to Vite 8.3 and Vitest
  4.1.12.

## 6.0.1

### Patch Changes

- fe07e42: Fix the operator's `go.sum` checksum for `github.com/trianalab/pacto/v4` v4.0.0.
  The operator v6.0.0 tag recorded a checksum for a core tree that was never
  tagged, so a standalone build of `integrations/kubernetes` failed with a
  checksum mismatch and the v6.0.0 operator image and chart never published.

## 6.0.0

### Major Changes

- 9b84eda: Fixes from a whole-repo architecture review of the operator. Two of them change what you see.
  
  **Behaviour changes**
  
  - Controller logs default to JSON (production mode). Pass `--zap-devel` to get the old console format back.
  - The `RuntimeObserved` condition is now `False` with reason `ObservationFailed` whenever any runtime read failed during collection, and the message lists what failed. Before, it could read `True` while parts of the collection had failed.
  
  **Fixes**
  
  - PactoRevision names and version labels are valid for every semver version, including build metadata (`1.0.0+build.1`), uppercase pre-releases and very long versions. Names that were already valid do not change.
  - ServiceMonitor and PodMonitor endpoints that name their port (the usual case in real clusters) are now resolved, so metrics discovery through them works.
  - An unset numeric `targetPort` now means the Service port everywhere, as the API server defaults it.
  - Configuration schemas are compiled once per contract revision instead of on every reconcile.
  
  **Breaking changes and migration (operator v6)**
  
  - The Go module path becomes `github.com/trianalab/pacto/integrations/kubernetes/v6` (was `.../v5`) and requires `github.com/trianalab/pacto/v4`. Go code importing `api/v1alpha1` updates its imports; `go get github.com/trianalab/pacto/integrations/kubernetes/v6@v6.0.0`.
  - Apply the v6 CRDs before `helm upgrade`, which never touches them: `kubectl apply --server-side --force-conflicts -f charts/pacto-operator/crds/`. v6 adds the `NodeRuntimeObservation` CRD and the operator exits at startup without it (`no matches for kind "NodeRuntimeObservation"`), whether or not the node agent is enabled.
  - Removed `--webhook-cert-path`, `--webhook-cert-name` and `--webhook-cert-key`. The operator registers no webhook and starts no webhook server; drop the flags from any manifest that still passes them, or the operator refuses to start on an unknown flag.
  - Removed `--dashboard-oci-secret` and the `dashboard.ociSecret` chart value, superseded by `--dashboard-oci-secrets` and `dashboard.ociSecrets`. Migrate with `dashboard.ociSecrets: [<name>]`; the chart schema rejects the old key.
  - Removed the condition reasons no reconciler emitted (`NotFound`, `AllPortsMatch`, `MissingPorts`, the seven endpoint probe reasons `OK`, `ConnectionFailed`, `InvalidStatusCode`, `EmptyResponse`, `NotDeclared`, `InterfaceHasNoPort`, `InterfaceNotFound`, and `Match`, `Mismatch`, `Missing`, `Skipped`) and the `SeverityError` and `SeverityWarning` constants from `api/v1alpha1`. Nothing in a cluster carries them; Go code importing them uses `finding.Severity` and the reasons in `troubleshooting.md`.
  
  **Samples**
  
  - The scenario samples under `config/samples/scenarios/` use `pactoVersion: "2.0"` contracts. The duplicate showcase samples were removed in favour of `config/samples/demo/`.
- 9b84eda: Add an opt-in eBPF node agent and the runtime checks it and the Kubernetes API
  make possible.
  
  `nodeAgent.enabled` deploys a DaemonSet (`pacto agent --sink kubernetes` from
  the pacto runtime image the operator already runs the Evidence Server from;
  `--node-agent-image` overrides it) that
  watches TCP socket state through one BTF tracepoint and
  publishes each node's listeners and connections as a `NodeRuntimeObservation`
  object, a new CRD. It reads no payloads, files or Secrets and opens no port. It
  needs Linux 5.8 or later with BTF, `hostPID`, the node's `/sys/fs/cgroup`
  mounted read-only, root and the `BPF`, `PERFMON` and `SYS_PTRACE`
  capabilities, so it runs in its own namespace (`nodeAgent.namespace`, default
  `pacto-node-agent`), which the chart creates with the privileged Pod Security
  level; the release namespace keeps whatever level you set. Each agent renews a
  `coordination.k8s.io` Lease named after its node every publish interval and
  rewrites its `NodeRuntimeObservation` only when the view changes (or every tenth
  interval); the operator reads the node's heartbeat from the Lease. Where the
  API serves `ValidatingAdmissionPolicy` (Kubernetes 1.30 or later), the chart
  binds each agent's writes to the node named in its token, so one agent cannot
  speak for another node. The operator merges the evidence into interface and dependency
  observations: a ready pod with nothing listening on a TCP port becomes
  `INTERFACE_ABSENT`, the latest connection success or failure within the
  staleness bound decides dependency reachability (never against a provider with
  no ready endpoint) and a stale or failed node reads `Unknown`, never a
  violation. The agent's Role is `get`, `create` and `patch` on its observations
  and `get`, `create`, `patch` and `update` on its Leases, the DaemonSet runs on
  Linux nodes only and the operator deletes the objects of a node that no longer
  exists.
  
  Findings carry `evidenceRefs[].collector` and `detectedAt`;
  `status.evaluationCoverage.unverified` lists facets with no usable fact.
  
  **Behaviour change:** the complementary checks run with or without the node
  agent, because none of them depends on it: the interface protocol (with
  `controller.enableProbing`), the interface exposure, the provider version for
  `dependencies[].compatibility` (which also picks the target when several
  providers match the ref) and the persistence scope (read-only claims ignored).
  Exposure is `external` only on positive evidence of a public address: a public
  `externalIPs` entry, or a `LoadBalancer` Service without an internal load
  balancer annotation or an Ingress whose status carries a public IP or
  hostname. A `NodePort` Service or an HTTPRoute leaves it unknown. An interface
  with no `visibility` is `internal`, so one behind such a public address now
  reports `INTERFACE_VISIBILITY_MISMATCH`. Declare `visibility: public` for it.
  
  Fixes: interface availability compared the Service port with the EndpointSlice
  port, which carries the target port, so a Service with `port` different from
  `targetPort` read absent; `oci://` dependencies never matched a sibling Pacto
  and read `Unsupported`; passive health ignored the declared path. The chart now
  exposes `controller.enableProbing` and `controller.enableMetricsObservation`,
  grants `list` and `watch` on ConfigMaps, which the cached reads needed, and
  adds read access to pods, Ingresses, HTTPRoutes and `NodeRuntimeObservation`
  objects. Cached pods are trimmed to the fields the operator reads.
  
  The kernel merge and the probes now come from core `pkg/runtimefacts` and
  `pkg/probe`, so the same verdicts hold on Kubernetes and on any host.
  
  The operator uses evidence types from this release's core, so ship it in the
  same release as `@pacto/core`: the core tag is created first and the operator
  `go.mod` must pin it.
  
  **Breaking changes and migration (operator v6)**
  
  - The node agent moved to a dedicated namespace. Set `nodeAgent.namespace` if
    `pacto-node-agent` does not suit you; it must not be the release namespace and
    must not already exist outside this release. Remove the
    `pod-security.kubernetes.io/enforce=privileged` label you may have put on the
    release namespace for the agent. The operator deletes the agent it ran in the
    release namespace (DaemonSet, RBAC and observations) at its first sync. A
    private `imagePullSecrets` entry must also exist in the agent namespace.
  - `--kernel-evidence-namespace` (and `controller.kernelEvidence.namespace`)
    now defaults to the agent namespace, not the operator's. New flag:
    `--node-agent-namespace`.
  - The managed components' lifecycle permissions moved out of the ClusterRole:
    a `Role` in the release namespace (dashboard and Evidence Server, plus the
    teardown of the old agent) and a `Role` in the agent namespace (the agent's
    DaemonSet, RBAC, observations and Leases). The ClusterRole keeps the reads,
    the dashboard's ClusterRole and binding, node reads, Lease reads and a by-name
    read and relabel of the agent namespace. The operator no longer creates
    namespaces at all, and no longer needs `namespaces` list or watch. An operator
    installed without the chart needs the new Roles (`config/rbac/role.yaml`
    generates them).
  - Objects the operator creates for the agent no longer carry an owner
    reference to the operator Deployment: it lives in another namespace, and
    Kubernetes garbage-collects a dependent whose owner is in another namespace.

## 5.4.3

### Patch Changes

- 79de1ba: This week's dependency bumps in one go: `bubbletea` 2.0.10 → 2.1.0 and
  `x/sync` 0.23.0 → 0.24.0 in the engine, OpenTelemetry 1.46.0 → 1.47.0 (and the
  Prometheus exporter 0.68.0 → 0.69.0) in the operator module. No source changes.
  
  Go goes 1.26.6 → 1.26.9 and `x/net` 0.59.0 → 0.60.0 in both modules, because
  govulncheck flagged reachable `net/http` and `x/net/http2` vulns
  (GO-2026-6607 to GO-2026-6617) and wouldn't let any of the bot's PRs through.
  Both shipped binaries were exposed, so it's worth the patch release.

## 5.4.2

### Patch Changes

- fa6d27a: Take the week's dependency bumps in one go: `modelcontextprotocol/go-sdk`
  1.7.0 → 1.8.0 in the engine, and `controller-runtime` 0.25.0 → 0.25.1,
  `ginkgo` 2.32.2 → 2.33.0 and `gomega` 1.43.0 → 1.43.1 in the operator module.
  No source changes — all four are drop-in.
  
  Dependabot also learns to group: Kubernetes libraries move as one train
  because client-go, apimachinery and controller-runtime pass each other's
  types, Charm moves as one because bubbletea, bubbles and lipgloss share the v2
  renderer, everything else minor-or-patch lands in a single weekly PR. Five
  open PRs for one afternoon of bumps is how a bot teaches you to stop reading
  it.

## 5.4.1

### Patch Changes

- 35c37f6: Carry the checksums for the pinned engine core in the operator's `go.sum`.
  
  The published `v5.4.0` module requires `github.com/trianalab/pacto/v3 v3.3.0`
  while its `go.sum` only covers `v3.2.7`, so building the operator module on
  its own — outside the workspace, which is how a consumer or a fresh clone
  builds it — fails with `missing go.sum entry` for every `pacto/v3` package.
  The fix landed on main in #369; this release ships it, and moves the
  published pin to `v3.3.1`.

## 5.4.0

### Minor Changes

- 771574b: Make the operator's status tell the truth about overrides, force-pushed tags and
  per-tag failures, and stop the registry fan-out riding on the reconcile loop.
  
  **`spec.overrides` are now validated.** An override patched the parsed contract
  struct only, so validation layers 1 and 3 — the JSON Schema check and policy
  enforcement — still ran against the original document. An override that violated
  a policy reported `ContractValid=True`. The patch now applies to the raw YAML as
  well, so every layer sees the contract the operator actually reconciles.
  
  **Force-push detection works on the cases it was missing.** Two of them. A tag
  force-pushed twice compared the registry digest against an arbitrary
  `PactoRevision` rather than the newest one, so `TagOverwritten` re-fired on every
  reconcile forever. And a registry tag of `v1.2.0` for a contract declaring
  `service.version: 1.2.0` missed the label lookup entirely, so the drift check
  never ran for any v-prefixed tag.
  
  **A tag that fails to load is now reported.** Every per-tag failure during
  mirroring was a `log.V(1)` and a `continue`: invisible at default verbosity, and
  one bad tag aborted nothing but told nobody. Failures are aggregated and surface
  as the same events the main path already uses — `ContractUnavailable` for a
  transient obtain failure, `ContractInvalid` for everything else.
  
  **`.status.contractStatus` and the dashboard now agree.** The operator derived
  the status ladder from findings with its own local copy of the rule. It calls
  `validation.DeriveStatus` instead, so a contract cannot read `Warning` in
  `kubectl` and `Compliant` in the dashboard.
  
  **A configuration's schema is read from the bundle.** The runtime config
  dimension treated `configuration.schema` as inline JSON when it is a
  bundle-relative path, so a real schema never compiled and the dimension reported
  insufficient evidence instead of a verdict.
  
  **Tag mirroring runs on its own schedule.** Enumerating a registry's tags and
  loading each one used to happen inline in `Reconcile`, which every watched
  workload write triggers — so a busy namespace turned into registry traffic
  proportional to unrelated churn. It is now a manager runnable on a five-minute
  tick, independent of reconciliation.
  
  **Pull Secrets are read straight from the API server.** A cached typed `Get` on
  a Secret builds an informer for every Secret in scope and parks its `.data` in
  the operator's memory. Secret reads go through the uncached reader and the Secret
  watch carries metadata only, so the operator holds no credential it is not using
  right now.
  
  The dashboard and Evidence Server components moved to the same runnable shape
  behind a shared `component` lifecycle, with the same five-minute tick and an
  ownership check before any delete.
  
  Deprecated, with no replacement needed: the condition reasons no reconciler
  emits — `NotFound`, `AllPortsMatch`, `MissingPorts`, every `ReasonEndpoint*`,
  every runtime-reconciliation reason and the three severity constants. The
  outcomes they used to name are reported as evidence and findings now. They stay
  through v5 for API compatibility and are removed at v6.

## 5.3.0

### Minor Changes

- 92a064f: Make the contract verdict usable as a GitOps promotion gate, and emit the event
  that says a contract recovered.
  
  The operator has always reached a verdict and written it to
  `status.contractStatus`. Neither Flux nor Argo CD reads that field. Flux decides
  health with kstatus, which recognises `Ready`, `Reconciling` and `Stalled` and
  discards every condition Pacto publishes, so a Kustomization holding a
  `NonCompliant` Pacto reports healthy. Argo picks health checks from a closed list
  of built-in kinds and returns nothing for the rest, and the roll-up ignores
  nothing — a violated contract is not unhealthy to Argo, it is invisible. Both
  tools have an extension point for this; neither ships one for Pacto.
  
  The new [GitOps promotion gates](integrations/kubernetes/gitops.md) page is those
  two snippets, plus the timing they depend on. The Flux one is a
  `spec.healthCheckExprs` entry with no `inProgress` expression, so an unrecognised
  verdict holds the deploy instead of going falsely green. The Argo one is a Lua
  health customization written for the sandbox Argo actually runs it in, which has
  the string library disabled.
  
  Neither snippet is an illustration. Both live under
  `tests/acceptance/kind/fixtures/gitops/`, the page includes those files rather
  than copies of them, and each has a kind acceptance shard that applies it to a
  real cluster running the tool it targets.
  
  `gitops-flux.sh` proves the Flux gate changes what ships: a contract that
  contradicts the workload must leave the dependent Kustomization's manifest out of
  the cluster entirely, and correcting the contract must let it through. It runs at
  the operator's default stabilization window on purpose, because the page claims a
  mismatch does not wait one out.
  
  `gitops-argocd.sh` runs in two passes, because the Argo snippet's failure mode is
  silence — a `data` key Argo does not recognise is ignored, and an ignored key
  looks exactly like having configured nothing. The first pass needs no cluster:
  the `argocd` CLI evaluates the customization in the same Lua sandbox the
  controller uses, which is what gives every contract status an assertion,
  including the states a running cluster passes through too quickly to catch — no
  status yet, a verdict behind the contract, a status added in some future release.
  The second pass serves an Application from an OCI source in kind and requires it
  to go `Degraded` naming the finding, then `Healthy` once the contract is
  corrected. The page's read-back recipe is that same CLI command, and the shard
  runs it against the live cluster rather than only publishing it.
  
  Building that second pass turned up something the page has to say out loud: the
  merge patch alone is not enough. Argo's application controller caches health
  customizations at startup and compares that cached verdict to decide whether a
  changed object is worth re-examining, so a controller that started without the
  customization treats every verdict the operator writes as no change and only
  catches up on the next periodic resync, minutes later. The page now pairs the
  patch with a controller restart, and says why the two read-back checks cannot
  detect the difference — both read the ConfigMap, not the controller.
  
  `ContractRecovered` is new. The three contract warnings — `ValidationFailed`,
  `ContractInvalid`, `ContractUnavailable` — are transition-gated, so a contract
  that goes back to `Compliant` used to fall silent with no event marking the
  recovery. It now has one, matching the pair that `ReadinessGateUnmet` and
  `ReadinessRecovered` already formed. `ValidationFailed` also fired only when
  `status.summary` happened to be set; it now fires on the transition itself.
  
  Two documentation corrections ride along, both load-bearing for the timing advice
  on the new page. The stabilization window applies to **absences only** —
  `INTERFACE_ABSENT`, `DEPENDENCY_UNREACHABLE`, `CAPABILITY_ABSENT` and
  `CONFIGURATION_ABSENT`. A **mismatch** — `WORKLOAD_MISMATCH`,
  `PERSISTENCE_MISMATCH`, `CONFIGURATION_MISMATCH` — is `NonCompliant` on the first
  reconcile that observes it. The events table said seven events and listed seven;
  there are eight.

## 5.2.4

### Patch Changes

- 840a183: Move both Go modules onto the Kubernetes 0.37.0 library line and patch the
  runtime image's OpenSSL.
  
  `k8s.io/api`, `k8s.io/apimachinery` and `k8s.io/client-go` are now v0.37.0 in
  `go.mod` and `integrations/kubernetes/go.mod`, together with the transitive
  `k8s.io/kube-openapi`, `k8s.io/utils`, `k8s.io/streaming`,
  `sigs.k8s.io/structured-merge-diff/v6` and `go-openapi/swag` moves the line
  pulls in. The three library modules only work in lockstep, so bumping them
  one at a time — as the individual Dependabot pull requests did — leaves
  `k8s.io/api` behind and fails to compile.
  
  The runtime stage of the CLI/dashboard image now runs `apk upgrade` before
  installing its packages, so the image picks up the fixed `libssl3`/`libcrypto3`
  3.5.8-r0 instead of the 3.5.7-r0 baked into the `alpine:3.22` tag (CVE-2026-14456,
  HIGH).
  
  No API or behaviour change.

## 5.2.3

### Patch Changes

- b11de31: Move both Go modules onto the Kubernetes 0.36.4 library line.
  
  `k8s.io/client-go`, `k8s.io/api` and `k8s.io/apimachinery` are now v0.36.4 in
  `go.mod` and `integrations/kubernetes/go.mod`. The bumps landed on `main`
  without a changeset, so neither the core line nor the kubernetes line would
  have shipped them — this patch is what actually publishes a core module and an
  operator image built against 0.36.4.
  
  No API or behaviour change: the 0.36.4 patch releases only refresh the
  `golang.org/x` dependencies underneath.

## 5.2.2

### Patch Changes

- 2ea7dbe: Rebuild the operator on pacto core v3.2.2.
  
  The 3.2.2 Version PR bumped `integrations/kubernetes/go.mod` to
  `github.com/trianalab/pacto/v3 v3.2.2`, but a core-line release does not
  republish the kubernetes line, so the operator image and chart stayed on the
  code built against v3.2.1. This changeset moves the kubernetes fixed group to
  5.2.2 so the published operator actually carries:
  
  - one `FILE_NOT_FOUND` finding per missing interface spec file, and a directory
    at a spec path no longer passing as a file
  - date-like scalars kept verbatim through generic YAML round-trips, so an
    unquoted timestamp is validated as the text the contract author wrote

## 5.2.1

### Patch Changes

- c230de9: Make a demo-fixture edit unable to half-ship a release.
  
  Release run 32560058692 published four irreversible units and then died. Two
  independent defects had to line up for that, and both are closed here.
  
  The demo bundles publish to immutable tags. `payments-service` 2.1.0 was edited
  in place — a mermaid diagram added to a version already published — so the
  byte-exact gate correctly refused the tag, but it refused it mid-release,
  because nothing ran that gate before the release. The fixture is restored to its
  published bytes and the diagram ships as a new `payments-service` 2.1.1, and
  `publish-demo-bundles.sh --check` now runs the identical gate read-only at PR
  time as the `demo-bundle-immutability` CI leg.
  
  Separately, the `demo-compose` job lost its ORAS install when the unit moved to
  `docker compose publish`, on the reasoning that ORAS stayed where the ledger
  used it — while that job still read and wrote the ledger, which *is* the ORAS
  user. `ledger.sh` returned the empty string for a missing binary, the empty
  string means "nothing recorded", and the unit failed closed. `ledger.sh` now
  refuses to run without its tools and distinguishes a 404 from an unreadable
  registry; the two `if [ "$(ledger.sh …)" ]` call sites that discarded its exit
  status now assign first; and a new gate walks every job's shell through its make
  targets and scripts and fails when a job can reach a CLI it never installed.
  That gate found a second, quieter instance: the release dry run was rehearsing
  without `syft`, silently skipping the SBOM the real release produces.

## 5.2.0

### Minor Changes

- 8352060: Run the operational graph in a cluster: an operator-managed Evidence Server and observed-dependency input for the dashboard.
  
  - **Managed Evidence Server.** Set `evidence.enabled` and the operator reconciles
    a separate Evidence Server Deployment and an internal Service, with optional
    Ingress or Gateway API `HTTPRoute` exposure. It is single-writer, so its replica
    count is fixed at one, and it runs the same runtime image as the managed
    dashboard. `evidence.registry.subjects` names the exact immutable contract
    revisions evidence may be reported against; the registry holding them is the
    durable store, so the chart installs no volume, database or bucket of its own.
  - **Observed dependencies.** `dashboard.observation.sources` mounts offline
    OTLP/JSON trace exports read-only into the managed dashboard, so its
    operational graph can reconcile declared dependencies against observed ones.
    Each entry is one named data source with a stable identity, read through a root
    the process cannot follow a symlink out of, never written to and never scanned.
    This is offline input only: no OTLP receiver ships and no collector is deployed.
  - **`insecureRegistries`.** Reach named `host:port` registries over plain HTTP for
    a controlled in-cluster registry, scoped per host so every other registry stays
    HTTPS-only. The controller, the managed dashboard and the managed Evidence
    Server all inherit it.
  
  Also adds a `pacto-dev-gateway` chart that installs Envoy Gateway and a
  `GatewayClass` for local development, so the Gateway API path can be exercised on
  a laptop cluster.
  
  Backwards compatible: every new capability is off by default and no existing
  value, CRD field or status shape changes.

## 5.1.2

### Patch Changes

- bbc7b9c: Rebuild the operator and dashboard container images through the new native per-arch
  build pipeline: each architecture builds on its own runner (no QEMU emulation) and is
  merged into the multi-arch manifest. No functional change to the engine, operator, or
  dashboard — this release ships and validates the faster image pipeline.

## 5.1.1

### Patch Changes

- dd4dab1: Repo-wide audit remediation (engine, CLI, dashboard). Closes the OpenAPI
  breaking-change diff false-negatives — path-item-level parameters are now diffed,
  the request body is deep-diffed so a newly required property is BREAKING, and
  optional→required / added-required parameters are BREAKING — so a BREAKING-only
  release gate can no longer be bypassed. Further security and dashboard fixes land
  in the same PR.

  As the first release since v3.1.0, this also ships the previously-merged but
  unreleased dashboard **Ctrl+C shutdown fix** and the demo version-label fix.

## 5.1.0

### Minor Changes

- b58778a: Unify all published OCI artifacts under the monorepo `ghcr.io/trianalab/pacto/*` namespace.

  - operator image → `ghcr.io/trianalab/pacto/operator`
  - operator chart → `ghcr.io/trianalab/pacto/charts/pacto-operator`
  - dashboard image → `ghcr.io/trianalab/pacto/dashboard`
  - dashboard contract bundle → `ghcr.io/trianalab/pacto/dashboard-contract`
  - demo bundles already live under `ghcr.io/trianalab/pacto/*`

  All packages are now created and owned by this repository. The chart name
  `pacto-operator` and the Artifact Hub repository are preserved (re-point the AH
  repository URL to the new chart coordinate). The previous coordinates remain as
  historical — their already-published versions are unaffected. Go module paths
  (`/v3`, `/v5`) are unchanged.

## 5.0.0

### Major Changes

- 045f11e: The Kubernetes integration moves into the monorepo — breaking for consumers.

  - The Go module path becomes `github.com/trianalab/pacto/integrations/kubernetes/v5`
    (was `github.com/trianalab/pacto-operator`).
  - It pins the published core module `github.com/trianalab/pacto/v3` at release
    time; the `go.work` workspace resolution is development-only.
  - The integration continues the operator `v4` line as `v5` (image + chart +
    module); public OCI/chart coordinates are preserved.
