<!--
  GENERATED FILE -- DO NOT EDIT.
  Produced by release/scripts/gen_integration_docs.py from `go run ./integrations/kubernetes/cmd --help` (real output) + cmd/main.go.
  Regenerate with `make docs-generate`; drift is a CI failure (`make docs-check`).
-->

# Operator configuration

Controller flags and their exact defaults are captured from the operator's real `--help` output.

**One dash or two makes no difference.** The table shows the single-dash spelling because that is how Go's `flag` package prints and reports flags, and other pages write `--enable-kernel-evidence`. The parser accepts both forms identically: `--enable-kernel-evidence=x` and `-enable-kernel-evidence=x` produce the same `invalid boolean value "x" for -enable-kernel-evidence` error. Neither spelling is more correct.

**Two different defaults can apply to the same flag.** The Default column below is the *binary's* default -- what you get running the controller with no arguments. The Helm chart renders its own fixed argument list, so where a chart value exists it decides, and its default may differ. `-enable-dashboard` is the one that catches people out: the binary defaults it off, the chart's `dashboard.enabled` defaults it on, and a chart install therefore runs the managed dashboard. See the [Helm reference](helm-reference.md) for the values and their defaults.

**A flag the chart never renders cannot be set on the documented install path.** The chart has no `extraArgs`, so the *Via chart* column is the whole story: `chart value` means some value in `values.yaml` renders this flag; `always on` means the chart hardcodes it and no value changes it; `no` means the chart never passes it, and reaching it requires patching the Deployment after install -- which `helm upgrade` then reverts. See [Limitations](troubleshooting.md#opt-in-features).

## Command-line flags

| Flag | Type | Default | Via chart | Description |
| --- | --- | --- | --- | --- |
| `-adapter-silence` | `duration` | `3h0m0s` | chart value | How long a provisioning adapter may go without any report before every report it signed reads Unknown, as a positive duration. Readers take a running adapter for stopped after this; the first-party adapter reports each unchanged resource again every hour. |
| `-adoption-flux-allow-unverified` | `bool` |  | chart value | Let the Flux gate lift its hold when the impact reads unverified; only blocked then holds. |
| `-adoption-flux-gate` | `bool` |  | chart value | Hold a declared Flux Kustomization or HelmRelease (spec.suspend and the pacto.trianalab.io/held annotation) while the impact of the Pactos it applies reads blocked, and lift only that hold. Off under profile observe. |
| `-adoption-gate-namespace-selector` | `string` |  | chart value | Namespace label selector: every Application, Kustomization and HelmRelease in a matching namespace declares the impact gate, whatever its annotations say. Empty declares none. |
| `-adoption-gate-selector` | `string` |  | chart value | Label selector: every Argo CD Application, Flux Kustomization and Flux HelmRelease it matches declares the impact gate. Published in the adoptions statement beside the target snapshot; empty declares none. |
| `-allow-static-credentials` | `value` |  | chart value | Comma-separated ProviderConfig names that may use static keys under profile platform (platform.environments.allowStaticCredentials); each reads as a risk. |
| `-allowed-domains` | `value` |  | chart value | Comma-separated installation list of DNS names a host must equal or sit under (platform.allowed): an offering field closed against it takes only these; empty allows nothing, and leaving them all out checks nothing. |
| `-allowed-identity-providers` | `value` |  | chart value | Comma-separated installation list of identity provider names (platform.allowed): an offering field closed against it takes only these; empty allows nothing, and leaving them all out checks nothing. |
| `-allowed-issuers` | `value` |  | chart value | Comma-separated installation list of certificate issuer names (platform.allowed): an offering field closed against it takes only these; empty allows nothing, and leaving them all out checks nothing. |
| `-allowed-models` | `value` |  | chart value | Comma-separated installation list of model classes (platform.allowed): an offering field closed against it takes only these; empty allows nothing, and leaving them all out checks nothing. |
| `-allowed-storage-locations` | `value` |  | chart value | Comma-separated installation list of backup storage location names (platform.allowed): an offering field closed against it takes only these; empty allows nothing, and leaving them all out checks nothing. |
| `-blocks-file` | `value` |  | chart value | The trust list (blocks.yaml of the ConfigMap &lt;fullname&gt;-blocks): the publishers and catalogs this installation trusts, advertised in the detected ConfigMap. Without it no publisher is trusted. |
| `-caller-coverage-ignore-namespace` | `value` |  | chart value | Namespace whose host-network pods are taken not to call workloads, so they leave a Service's caller coverage complete (repeatable). kube-system and the other cluster namespaces and the node agent's are always ignored. |
| `-change-recorder-cert-dir` | `string` |  | chart value | The directory of the change recorder webhook's serving certificate (tls.crt, tls.key). Set, every replica serves the record-only webhook on :9443/record-change and records each write made outside a plan to &lt;registry&gt;/pacto-targets, signed with the installation key; needs --registry. |
| `-change-recorder-own-namespaces` | `value` |  | chart value | Comma-separated namespaces of Pacto's own controllers, whose writes the change recorder leaves out: they have their own records. |
| `-chart-version` | `string` |  | always on | The chart version this operator was installed with, advertised in the detected ConfigMap so a generated member install pins the same chart. |
| `-cloud-inventory` | `=cloud` |  | chart value | The cloud whose inventory to read managed resources from, written =cloud: aws (Resource Explorer), gcp (Cloud Asset Inventory), azure (Resource Graph) or off. Read only through the operator's workload identity for that cloud. off by default. |
| `-cluster-inventory` | `bool` |  | chart value | List the candidate clusters Argo CD, Flux, Cluster API, OCM and Rancher know into the detected ConfigMap, as metadata only; nothing joins on its own. |
| `-cluster-inventory-namespaces` | `value` |  | chart value | Comma-separated namespaces the chart grants Secret list in: the operator reads Argo CD cluster Secrets and Flux kubeconfig Secrets there, metadata only, and nowhere else. |
| `-crossplane-adapter-auto` | `bool` |  | chart value | Profile platform: run the Crossplane provider adapter Deployment only while apiextensions.crossplane.io/v1 is served, the Evidence Server runs and the delivery recorder has published its identity. Off removes the Deployment, never an XR. |
| `-crossplane-adapter-cpu-limit` | `string` |  | chart value | CPU limit for the Crossplane provider adapter container. Empty uses the built-in default. |
| `-crossplane-adapter-cpu-request` | `string` |  | chart value | CPU request for the Crossplane provider adapter container. Empty uses the built-in default. |
| `-crossplane-adapter-image` | `string` |  | chart value | The delivery image the adapter runs (/crossplane-adapter). Required with --crossplane-adapter-auto. |
| `-crossplane-adapter-memory-limit` | `string` |  | chart value | Memory limit for the Crossplane provider adapter container. Empty uses the built-in default. |
| `-crossplane-adapter-memory-request` | `string` |  | chart value | Memory request for the Crossplane provider adapter container. Empty uses the built-in default. |
| `-crossplane-adapter-provider-repositories` | `value` |  | chart value | Comma-separated provider repositories the adapter's key may report ResourceProvisioned on; empty is the installation registry. |
| `-crossplane-adapter-recorder-trust` | `string` |  | chart value | namespace/name of the ConfigMap the delivery recorder publishes its identity in. Required with --crossplane-adapter-auto. |
| `-crossplane-adapter-records-repository` | `string` |  | chart value | The repository the delivery recorder pushes provision intents to. Required with --crossplane-adapter-auto. |
| `-crossplane-offerings` | `bool` | `true` | chart value | Push each Crossplane XRD as an inferred offering to &lt;registry&gt;/pacto-inferred/crossplane-&lt;clusterID&gt;/services. Needs --registry and a cluster-wide operator; the operator only reads XRDs and Compositions. |
| `-dashboard-allow-anonymous` | `bool` |  | chart value | Serve the dashboard without sign-in when neither an issuer nor token sign-in is set; everyone who reaches it reads what its ServiceAccount reads. |
| `-dashboard-allowed-hosts` | `string` |  | chart value | With --dashboard-allow-anonymous, the comma-separated names the dashboard is reached on (its Ingress or HTTPRoute hosts); it answers no other Host beyond loopback, IP addresses and cluster-internal names. |
| `-dashboard-audit-repositories` | `value` |  | chart value | Comma-separated repositories (&lt;registry&gt;/&lt;path&gt;) the dashboard's Audit log reads beside its sources and the stats repository, such as block, settings and catalog repositories. |
| `-dashboard-backstage-token-key` | `string` | `token` | chart value | Key of the reader token in that Secret. |
| `-dashboard-backstage-token-secret` | `string` |  | chart value | Secret in the operator namespace holding the catalog reader token, which the dashboard sends only to --dashboard-backstage-url; the operator never reads it. |
| `-dashboard-backstage-url` | `string` |  | chart value | Base URL of a Backstage catalog whose owners, systems and dependencies the dashboard shows as inferred values. |
| `-dashboard-badges` | `value` |  | chart value | Comma-separated owners or services whose README badges the dashboard serves: team:NAME, dri:NAME or service:NAME; empty serves none. The dashboard.badges the applied settings declaration sets wins over it. |
| `-dashboard-cpu-limit` | `string` |  | chart value | CPU limit for the dashboard container. Empty uses the built-in default. |
| `-dashboard-cpu-request` | `string` |  | chart value | CPU request for the dashboard container. Empty uses the built-in default. |
| `-dashboard-declare-registry-secret` | `string` |  | chart value | An existing kubernetes.io/dockerconfigjson Secret in the operator namespace with push access to --dashboard-registry, mounted for the dashboard's Declare writer only. Empty: the dashboard plans only. |
| `-dashboard-delivery-namespace` | `string` |  | chart value | Namespace Pacto delivery runs in, whose published identity policy the dashboard reads; empty means pacto-delivery. |
| `-dashboard-delivery-trust-configmap` | `string` |  | chart value | ConfigMap in the operator namespace holding the trust config the dashboard verifies delivery records with, so History reads signed records. |
| `-dashboard-delivery-trust-key` | `string` | `trust.yaml` | chart value | Key of the trust config in that ConfigMap. |
| `-dashboard-drafts-ttl` | `duration` |  | chart value | How long a draft an agent plans over the dashboard's /mcp stays pending before it expires (at most 744h). Zero: the dashboard's default, 168h. |
| `-dashboard-external-catalog` | `string` |  | chart value | Organization external catalog the dashboard merges over Pacto's default, as oci://REPOSITORY@sha256:DIGEST. |
| `-dashboard-fingerprints-configmap` | `string` |  | chart value | ConfigMap in the operator namespace holding the workload manager and promoter fingerprints (fingerprints.yaml) the dashboard reads as --fingerprints. |
| `-dashboard-fulcio-url` | `string` |  | chart value | Fulcio the dashboard gets a person's signing certificate from (empty: public-good Sigstore). |
| `-dashboard-index` | `=mode` |  | chart value | Organization index the dashboard reads every published service from, written =mode: auto reads &lt;registry&gt;/pacto-index when --registry is set, none reads none. auto by default. |
| `-dashboard-mcp` | `bool` |  | chart value | Serve MCP to agents at /mcp on the managed dashboard, with its sign-in. |
| `-dashboard-mcp-exchange-audience` | `string` |  | chart value | With an issuer, the audience an agent's issuer token is exchanged for, one the API server accepts; needs --dashboard-mcp-url. |
| `-dashboard-mcp-url` | `string` |  | chart value | The dashboard's /mcp URL as agents reach it (empty: the address the agent used). |
| `-dashboard-memory-limit` | `string` |  | chart value | Memory limit for the dashboard container. Empty uses the built-in default. |
| `-dashboard-memory-request` | `string` |  | chart value | Memory request for the dashboard container. Empty uses the built-in default. |
| `-dashboard-mira-url` | `string` |  | chart value | Mira's address, to link the dashboard's health-check citations. |
| `-dashboard-oci-secrets` | `string` |  | chart value | Optional: comma-separated list of Secret names in the operator namespace for OCI registry credentials. Supports Opaque (registry + token, or registry + username + password) and kubernetes.io/dockerconfigjson secrets; later Secrets override earlier ones for the same registry. |
| `-dashboard-oidc-ca-configmap` | `string` |  | chart value | ConfigMap in the operator namespace holding the PEM bundle of the CAs that sign the issuer's certificate. |
| `-dashboard-oidc-ca-key` | `string` | `ca.crt` | chart value | Key of the PEM bundle in that ConfigMap or Secret. |
| `-dashboard-oidc-ca-secret` | `string` |  | chart value | Secret in the operator namespace holding that PEM bundle, instead of a ConfigMap. |
| `-dashboard-oidc-client-id` | `string` |  | chart value | The dashboard's OpenID Connect client id. |
| `-dashboard-oidc-client-secret-key` | `string` | `client-secret` | chart value | Key of the client secret in that Secret. |
| `-dashboard-oidc-client-secret-name` | `string` |  | chart value | Secret in the operator namespace holding the client secret, passed to the dashboard by secretKeyRef. |
| `-dashboard-oidc-display-name` | `string` |  | chart value | The identity provider's name on the dashboard's sign-in button, as in Sign in with Keycloak (empty: OIDC). |
| `-dashboard-oidc-extra-scopes` | `value` |  | chart value | Comma-separated scopes beyond openid, profile and groups. |
| `-dashboard-oidc-groups-claim` | `string` |  | chart value | ID token claim the API server takes the groups from; must match its claim mapping (empty: groups). |
| `-dashboard-oidc-groups-prefix` | `string` |  | chart value | Prefix the API server puts before every group; must match its claim mapping. |
| `-dashboard-oidc-internal-issuer-url` | `string` |  | chart value | Where the dashboard reaches the issuer when it differs from the public issuer URL browsers use, such as an in-cluster Service; ID tokens must still name the public issuer. |
| `-dashboard-oidc-issuer-url` | `string` |  | chart value | OpenID Connect issuer people sign in to the dashboard with. Every view and action then runs with each person's own token and RBAC; the delivery views need sign-in. |
| `-dashboard-oidc-redirect-url` | `string` |  | chart value | The dashboard's /auth/callback as browsers reach it; TLS must terminate in front of it. |
| `-dashboard-oidc-username-claim` | `string` |  | chart value | ID token claim the API server takes the username from; must match its claim mapping (empty: sub). |
| `-dashboard-oidc-username-prefix` | `string` |  | chart value | Prefix the API server puts before the username; must match its claim mapping (empty: the issuer URL and #; - for none). |
| `-dashboard-owner-policy-configmap` | `string` |  | chart value | Immutable ConfigMap in the operator namespace holding the owner policy (policy.json) the dashboard mounts. |
| `-dashboard-registry` | `string` |  | chart value | The installation registry (&lt;host&gt;/&lt;path&gt;): the dashboard lists the golden paths and offerings published under it, and publishes declarations there; empty: the dashboard offers no Declare. |
| `-dashboard-rekor-url` | `string` |  | chart value | Rekor the dashboard records signatures in (empty: public-good Sigstore). |
| `-dashboard-repositories` | `value` |  | chart value | Deprecated: set --dashboard-registry (the chart's registry value); the dashboard lists every golden path and offering published under it. Comma-separated oci:// references the dashboard reads beside the contracts it discovers from Pacto resources, such as golden paths, which are never deployed. |
| `-dashboard-session-idle-timeout` | `duration` |  | chart value | A dashboard session without a request for this long ends (0: 1h). |
| `-dashboard-session-max-age` | `duration` |  | chart value | A dashboard session ends this long after sign-in, renewed or not (0: 12h). |
| `-dashboard-sign-client-id` | `string` |  | chart value | A second OpenID Connect client at the dashboard's issuer whose audience Fulcio trusts and the API server does not: a signed-in person logs in again with it to sign a declaration. Empty: the dashboard saves drafts. |
| `-dashboard-sign-client-secret-key` | `string` | `client-secret` | chart value | Key of the sign client's secret in that Secret. |
| `-dashboard-sign-client-secret-name` | `string` |  | chart value | Secret in the operator namespace holding the sign client's secret, passed to the dashboard by secretKeyRef. |
| `-dashboard-sign-redirect-url` | `string` |  | chart value | The dashboard's signing callback as browsers reach it. |
| `-dashboard-stats-registry` | `string` |  | chart value | Stats repository the dashboard's Metrics page reads run records from, with the dashboard's OCI credentials; empty: the page explains how to turn recording on. |
| `-dashboard-timestamp-url` | `string` |  | chart value | Timestamp authority the dashboard's signatures use (empty: public-good Sigstore). |
| `-dashboard-token-login` | `bool` |  | chart value | Let people sign in to the dashboard with a Kubernetes token; a ServiceAccount token minted for the pacto-dashboard audience reads the fleet only, and a person's own token acts as them. |
| `-dashboard-trace-source` | `value` |  | chart value | Repeatable: an offline OTLP/JSON trace file to mount read-only into the dashboard, as name=NAME,file=RELATIVE_PATH,existingClaim=PVC (or configMap=NAME). NAME is the stable Data Source identity. Configures offline input; the dashboard also receives OTLP/HTTP JSON in the cluster. |
| `-dashboard-trusted-root-configmap` | `string` |  | chart value | Immutable ConfigMap in the operator namespace whose trusted_root.json the dashboard verifies the registry signatures it shows and the declarations it signs with (a private Sigstore or an air-gapped install). Empty: public-good Sigstore. |
| `-delivery-policy-configmap` | `string` |  | chart value | namespace/name of the ConfigMap holding the approver signers (policy.json, the delivery identity policy or, with delivery off, the chart's &lt;release&gt;-approver-signers) that verify member requests and the published settings declarations, agent-access grants and adoption steps. |
| `-egress-gateway-logs` | `=mode` |  | chart value | Istio egress gateway access logs, written =mode: auto, on or off. on reads the access log tail of the pods labelled istio=egressgateway in istio-system to name the calls that left through them (the chart then grants pods/log get there); auto reads nothing and proposes on in the detected providers; off reads nothing and proposes nothing. auto by default. |
| `-enable-dashboard` | `bool` |  | chart value | Enable the managed Pacto dashboard deployment. Disabled by default. |
| `-enable-evidence-server` | `bool` |  | chart value | Enable the managed Pacto Evidence Server deployment. Disabled by default. |
| `-enable-http2` | `bool` |  | no | If set, HTTP/2 will be enabled for the metrics server |
| `-enable-kernel-evidence` | `bool` |  | chart value | Merge the node agent's kernel observations (NodeRuntimeObservation objects) into interface and dependency evidence. Off by default; when off, evidence comes from the Kubernetes API only. |
| `-enable-metrics-observation` | `=mode` |  | chart value | Metrics observation (discovery and active probe), written =mode: on, off or auto. auto observes metrics only in namespaces labelled pacto.trianalab.io/observe with metrics. The bare flag means on. Off by default; when off, metrics read Unsupported. |
| `-enable-node-agent` | `bool` |  | chart value | Enable the managed node agent DaemonSet, which observes TCP socket state with eBPF on every node and publishes it as NodeRuntimeObservation objects. Disabled by default. |
| `-enable-probing` | `=mode` |  | chart value | Active in-cluster probing (health endpoints over HTTP and each present interface's wire protocol), written =mode: on, off or auto. auto probes only in namespaces labelled pacto.trianalab.io/observe with probing. The bare flag means on. Off by default; when off, health uses passive readiness-probe and EndpointSlice signals only and interface protocols read unverified. |
| `-evidence-cpu-limit` | `string` |  | chart value | CPU limit for the Evidence Server container. Empty uses the built-in default. |
| `-evidence-cpu-request` | `string` |  | chart value | CPU request for the Evidence Server container. Empty uses the built-in default. |
| `-evidence-credentials-secret` | `string` |  | chart value | Optional: name of an existing kubernetes.io/dockerconfigjson Secret with contract-registry credentials, mounted read-only. Empty means anonymous or in-cluster registry access. |
| `-evidence-memory-limit` | `string` |  | chart value | Memory limit for the Evidence Server container. Empty uses the built-in default. |
| `-evidence-memory-request` | `string` |  | chart value | Memory request for the Evidence Server container. Empty uses the built-in default. |
| `-evidence-server-auto` | `bool` |  | chart value | Profile platform: run the managed Evidence Server only while the registry serves native OCI Referrers, a subject or subject prefix is set and the trust Secret holds a public key. Ignored with --enable-evidence-server. |
| `-evidence-subject` | `value` |  | chart value | Repeatable: an exact contract revision evidence is stored on, as oci://&lt;repo&gt;@sha256:&lt;digest&gt;. The registry holding it is the durable evidence store: accepted records are published as OCI 1.1 referrers of that manifest where the registry serves them, as write-once tags in &lt;prefix&gt;pacto-evidence under a covering subject prefix otherwise. A subject or a prefix is required when the Evidence Server is enabled. |
| `-evidence-subject-prefix` | `value` |  | chart value | Repeatable: a registry prefix, oci://&lt;registry&gt;/&lt;path&gt;/, whose immutable revisions evidence may be stored on. The Evidence Server records each subject in &lt;prefix&gt;pacto-evidence and accepts new revisions with no restart. A subject or a prefix is required when the Evidence Server is enabled. |
| `-evidence-trust-config-key` | `string` |  | chart value | Optional: key of the trust Secret holding a structured trust config (pacto.dev/evidence-trust/v1, a .yaml key). Set it to grant per-key allowlists such as ResourceProvisioned. Empty trusts every *.pub key in the Secret. |
| `-evidence-trust-secret` | `string` |  | chart value | Name of a Secret of trusted producer public keys, mounted read-only. Required when the Evidence Server is enabled. |
| `-fleet-read-token-secret` | `string` |  | chart value | Mint a pacto-viewer token for the pacto-dashboard audience (24h, renewed at half its life) into this Secret in the operator namespace, for a parent installation to read this fleet with. Empty mints none. |
| `-health-probe-bind-address` | `string` | `:8081` | always on | The address the probe endpoint binds to. |
| `-hub-ca-file` | `string` |  | chart value | File holding the PEM CAs the hub's certificate may chain to, beside the system pool. |
| `-hub-evidence-trust-secret` | `string` |  | chart value | With --crossplane-adapter-auto: the name of the Secret the organization provisions next to each produced cluster holding the hub provider adapter's trust (trust.yaml and the key it names, as &lt;release&gt;-evidence-managed-trust holds them). |
| `-hub-evidence-url` | `string` |  | chart value | With --crossplane-adapter-auto: the URL a cluster an environment offering produces reads this hub's Evidence Server at; its promoter fills a part's needs from the hub's signed provisioning reports there, each verified under --hub-evidence-trust-secret. Needs that flag too. |
| `-hub-member-evidence-trust-secret` | `string` |  | chart value | With --crossplane-adapter-auto: the name of the Secret of trusted producer public keys the organization provisions next to each produced cluster for its member Evidence Server. |
| `-hub-member-recorder-key-secret` | `string` |  | chart value | With --crossplane-adapter-auto: the name of the Secret (key key.pem, a PKCS#8 PEM Ed25519 key) the organization provisions next to each produced cluster for its member recorder; the operator publishes its public half in pacto-member-baseline. Empty means a produced cluster provisions nothing. |
| `-hub-public-ca-configmap` | `string` |  | chart value | With --crossplane-adapter-auto: the name of the ConfigMap holding ca.crt for --hub-public-url that the organization provisions in a produced cluster; empty means the hub's certificate chains to a public CA. |
| `-hub-public-url` | `string` |  | chart value | With --crossplane-adapter-auto: the https:// URL a cluster an environment offering produces dials this hub at, written to the EnvironmentConfig pacto-member-baseline the composition reads. |
| `-hub-url` | `string` |  | chart value | The hub's https:// or wss:// URL. Setting it makes this joined cluster a member: the elected leader dials the hub, proves the installation key and answers the hub's per-person reviews with this cluster's own SubjectAccessReview. Nothing listens for the hub; needs --registry. |
| `-idp-cert-manager-chart` | `string` |  | chart value | Profile platform: the cert-manager chart (<oci chart>@&lt;digest&gt;) the operator installs through a Flux OCIRepository and HelmRelease once Flux is served. Empty removes that HelmRelease and keeps the CRDs. |
| `-idp-external-dns-chart` | `string` |  | chart value | Profile platform: the external-dns chart (<oci chart>@&lt;digest&gt;) the operator installs through a Flux OCIRepository and HelmRelease once Flux is served. Empty removes that HelmRelease and keeps the CRDs. |
| `-idp-external-dns-values` | `value` |  | chart value | Profile platform: the external-dns chart values as a JSON object (provider, sources, the allowed domains as domain filters, the ServiceAccount's federated identity, the provider's env and extraArgs), rendered by the chart. |
| `-idp-gateway-chart` | `string` |  | chart value | Profile platform: the Envoy Gateway chart (<oci chart>@&lt;digest&gt;) the operator installs through a Flux OCIRepository and HelmRelease once Flux is served. Empty removes that HelmRelease and keeps the CRDs. |
| `-idp-gateway-class` | `string` |  | chart value | Profile platform: the public GatewayClass the operator creates once Envoy Gateway is served, beside &lt;name&gt;-internal (ClusterIP) and &lt;name&gt;-models (ClusterIP, one proxy per Gateway); it never deletes any. |
| `-idp-gateway-values` | `value` |  | chart value | Profile platform: the Envoy Gateway chart values as a JSON object (the rate limit, extension server and extension APIs of its EnvoyGateway configuration), rendered by the chart. |
| `-idp-namespace-guard` | `string` |  | chart value | Profile platform: what the chart decided about the namespace guard (on, off, adapter-disabled, crossplane-namespace-unset or hardened); advertised in the detected ConfigMap, never acted on. |
| `-idp-namespace-guard-binding` | `string` |  | chart value | Profile platform: the namespace guard's ValidatingAdmissionPolicy and binding (one name), read by name while --idp-namespace-guard is on so Detected providers shows on only when the cluster refuses. |
| `-idp-recorder` | `string` |  | chart value | Profile platform: what the chart decided about the delivery recorder (on, off, no-signer, no-streams, signer-incomplete or delivery-off); advertised in the detected ConfigMap, never acted on. |
| `-image-pull-secret` | `value` |  | chart value | Secret the managed workloads (dashboard, Evidence Server, provider adapter, producer installer and node agent) pull their images with (repeatable). It must exist in each workload's namespace. |
| `-installation-key-algorithm` | `string` | `ed25519` | chart value | Algorithm of the installation key the operator creates: ed25519, mlDsa44, mlDsa65, mlDsa87. mlDsa* is post-quantum (FIPS 204). An existing key of another algorithm stops the operator at start. |
| `-interface-name-match-discovery` | `bool` |  | chart value | Enable resolving an unbound interface's Service port by matching a Service port whose name equals the interface name (positive availability assist only; never produces an absent or error result). |
| `-kernel-evidence-namespace` | `string` |  | chart value | Namespace the node agent publishes NodeRuntimeObservation objects and heartbeat Leases to. Empty uses --node-agent-namespace. |
| `-kernel-evidence-staleness` | `duration` |  | chart value | How old a node's heartbeat (its Lease renewal, or the observation's lastPublished without a Lease) may be before its evidence reads stale. 0 uses three times the publish interval the node agent reports. |
| `-kubeconfig` | `string` |  | no | Paths to a kubeconfig. Only required if out-of-cluster. |
| `-leader-elect` | `bool` |  | chart value | Enable leader election for controller manager. Enabling this will ensure there is only one active controller manager. |
| `-member-allow-environments` | `value` |  | chart value | Comma-separated environments member requests are taken for, among those the cluster name hosts; empty takes them all. |
| `-member-allow-namespaces` | `value` |  | chart value | Comma-separated namespaces member requests are taken for, among the watched ones; empty takes every watched namespace. |
| `-member-allow-services` | `value` |  | chart value | Comma-separated service name patterns member requests are taken for; empty takes every service. |
| `-member-requests` | `bool` |  | chart value | Take member requests: the elected leader reads this cluster's request stream in &lt;registry&gt;/pacto-targets and raises one promote, as an agent on the person's behalf, for each request a person signed that this cluster's approver signers verify, its RBAC allows and its allowlist takes. Needs --registry and --delivery-policy-configmap. |
| `-member-streams-repository` | `string` |  | chart value | The delivery recorder's streams repository: the join block names it and lists the Stages that record a stream. Empty lists no Stage. |
| `-metrics-bind-address` | `string` | `:8080` | chart value | The address the metrics endpoint binds to. Use :8443 for HTTPS or :8080 for HTTP, or set to 0 to disable the metrics service. |
| `-metrics-cert-key` | `string` | `tls.key` | no | The name of the metrics server key file. |
| `-metrics-cert-name` | `string` | `tls.crt` | no | The name of the metrics server certificate file. |
| `-metrics-cert-path` | `string` |  | no | The directory that contains the metrics server certificate. |
| `-metrics-secure` | `bool` |  | chart value | If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=true to enable HTTPS. |
| `-node-agent-cpu-limit` | `string` |  | chart value | CPU limit for the node agent container. Empty uses the built-in default. |
| `-node-agent-cpu-request` | `string` |  | chart value | CPU request for the node agent container. Empty uses the built-in default. |
| `-node-agent-image` | `string` |  | chart value | Image the node agent runs pacto agent from. Empty uses the dashboard image this binary was built with, the runtime image the Evidence Server runs too. |
| `-node-agent-image-pull-secret` | `value` |  | no | Deprecated: use --image-pull-secret, which it adds to. |
| `-node-agent-memory-limit` | `string` |  | chart value | Memory limit for the node agent container. Empty uses the built-in default. |
| `-node-agent-memory-request` | `string` |  | chart value | Memory request for the node agent container. Empty uses the built-in default. |
| `-node-agent-namespace` | `string` | `pacto-node-agent` | always on | Dedicated namespace the node agent runs and publishes in. The operator labels it privileged for Pod Security, so it must not be the operator namespace. |
| `-node-agent-publish-interval` | `duration` | `30s` | chart value | How often each node agent publishes its node's NodeRuntimeObservation. |
| `-owner-policy` | `string` |  | chart value | File holding the owner policy (policy.json from the chart's declare block): who may set a service owner. Published in the target snapshot; empty publishes none. |
| `-producer-installer-auto` | `bool` |  | chart value | Profile idp: run the producer installer Deployment only while pkg.crossplane.io/v1 is served. It installs the verified producers that name this cluster. Off removes the Deployment, never a package. |
| `-producer-installer-cpu-limit` | `string` |  | chart value | CPU limit for the producer installer container. Empty uses the built-in default. |
| `-producer-installer-cpu-request` | `string` |  | chart value | CPU request for the producer installer container. Empty uses the built-in default. |
| `-producer-installer-image` | `string` |  | chart value | The delivery image the installer runs (/producer-installer). Required with --producer-installer-auto. |
| `-producer-installer-memory-limit` | `string` |  | chart value | Memory limit for the producer installer container. Empty uses the built-in default. |
| `-producer-installer-memory-request` | `string` |  | chart value | Memory request for the producer installer container. Empty uses the built-in default. |
| `-producer-installer-publishers` | `string` |  | chart value | The ConfigMap, in the operator's namespace, the chart renders with the signers trusted for producer. Required with --producer-installer-auto. |
| `-profile` | `string` | `govern` | chart value | What Pacto may write, the level the chart rendered (observe, govern or platform); advertised in the detected ConfigMap; under platform it also runs the Envoy Gateway, cert-manager and external-dns installer, and under observe the operator writes nothing outside its namespace. |
| `-provider-config-resources` | `value` |  | chart value | Comma-separated ProviderConfig resources, written &lt;group&gt;/&lt;resource&gt;, the operator reads to check the targets of environment offerings (platform.environments.providerConfigResources): only each one's name and spec.credentials.source, never a Secret. Empty reads none, so every target reads unknown. |
| `-publishers-default-branch` | `string` | `main` | chart value | The default branch whose CI the derived publisher rule accepts. |
| `-publishers-policy` | `string` |  | chart value | The signed delivery policy's tag reference (delivery.publishers.policy): once verified, its publisher rules replace the derived rule and its signer class rules classify who signed an owner change, as the fleet does. |
| `-publishers-policy-signers` | `string` |  | chart value | A trust config (YAML) whose role: policy keys sign the delivery policy. Required with --publishers-policy. |
| `-publishers-registry` | `string` |  | chart value | The registry (host/org) the installation's services publish to: its derived publisher rule (the organization's CI on the default branch) is the only CI identity whose signed CODEOWNERS or catalog-info.yaml owner counts as attested when an owner change is judged. Empty: no owner is attested. |
| `-recorded-ttl` | `duration` |  | chart value | How long the delivery recorder keeps a concluded Operation: no member request outlives it. 0 adds no bound. |
| `-recorder-trust-file` | `string` |  | chart value | File holding a one-key trust config: the key the delivery recorder signs Stage records with, named in the join block so other members can follow them. A file that does not parse stops the operator. |
| `-registry` | `string` |  | chart value | The installation registry (host/path): Pacto publishes the target snapshot and inferred contracts under it and pushes nowhere else; empty turns those features off. |
| `-registry-pull-secret` | `string` |  | chart value | namespace/name of the Secret that authenticates to the installation registry; used only under the push prefixes. |
| `-registry-push-prefix` | `value` |  | chart value | Repeatable: a repository prefix a Pacto component may push under; the chart renders every one. |
| `-scope` | `string` | `cluster` | chart value | Where Pacto acts, the scope the chart rendered: cluster, or namespace (only the watched namespaces); advertised beside the level in the detected ConfigMap. |
| `-self-contracts` | `string` |  | chart value | Registry prefix of Pacto's own contract bundles (ghcr.io/trianalab/pacto): the operator applies a Pacto in its namespace for itself, the dashboard and the Evidence Server at the versions that run. Empty: off |
| `-stabilization-window` | `duration` | `2m0s` | chart value | The stabilization window duration for compliance assertions before they trigger a false condition. Assertions must remain unsatisfied for this entire window before being considered a failure. |
| `-starter-catalog-import` | `bool` |  | chart value | Import the starter catalog into --registry once per Pacto version: a Job runs pacto block starter from the dashboard image, signed with the installation key; after an upgrade the newer catalog waits as a pending draft a person publishes |
| `-starter-catalog-ref` | `string` |  | chart value | The catalog pack the import copies, as &lt;repository&gt;:&lt;version&gt;, such as a mirror. Empty: the Pacto starter catalog of the bundled version |
| `-starter-catalog-seed-ladder` | `value` |  | chart value | The installation's seed ladder, comma separated in promotion order (the chart's delivery.environments.ladder): the import publishes the catalog's ladder only when it names these environments. Empty: no seed |
| `-starter-catalog-trust-configmap` | `string` |  | chart value | ConfigMap in the operator namespace whose trust.pem is the PEM public key the catalog at --starter-catalog-ref is signed with. Empty: the Pacto release workflow's signature |
| `-terraform-state` | `value` |  | chart value | A remote Terraform or OpenTofu state to read managed resources from (repeatable), written s3://&lt;bucket&gt;/&lt;key&gt;?region=&lt;region&gt;, gs://&lt;bucket&gt;/&lt;object&gt; or azurerm://&lt;account&gt;/&lt;container&gt;/&lt;key&gt;. Read through the operator's workload identity; only resource types, ids, regions and engines are kept. |
| `-trusted-root` | `string` |  | chart value | File holding a Sigstore trusted root (trusted_root.json) that the signatures of an owner change must chain to. Empty fetches public-good Sigstore's root through TUF, caching nothing on disk. |
| `-version` | `bool` |  | no | Print version information and exit. |
| `-vulnerability-scan-max-age` | `string` |  | chart value | The chart value vulnerabilities.scanMaxAge, a Go duration, advertised in the detected ConfigMap: the scan age pacto fleet affected applies when a query names none. |
| `-watch-namespace` | `string` |  | no | Deprecated: use --watch-namespaces. Merged into the --watch-namespaces list. |
| `-watch-namespaces` | `string` |  | chart value | Restrict the controller and the managed dashboard to these namespaces (comma-separated). Empty (default) means cluster-wide. |
| `-workload-identity` | `string` |  | chart value | The workload identity bound to the operator ServiceAccount, written &lt;cloud&gt;=&lt;value&gt;, the value being a role ARN, a service account email or a client id; the chart renders it from serviceAccount.annotations. Empty reads the identity webhooks' environment. |
| `-zap-devel` | `bool` |  | no | Development Mode defaults(encoder=consoleEncoder,logLevel=Debug,stackTraceLevel=Warn). Production Mode defaults(encoder=jsonEncoder,logLevel=Info,stackTraceLevel=Error) |
| `-zap-encoder` | `value` |  | no | Zap log encoding (one of 'json' or 'console') |
| `-zap-log-level` | `value` |  | no | Zap Level to configure the verbosity of logging. Can be one of 'debug', 'info', 'error', 'panic' or any integer value > 0 which corresponds to custom debug levels of increasing verbosity |
| `-zap-stacktrace-level` | `value` |  | no | Zap Level at and above which stacktraces are captured (one of 'info', 'error', 'panic'). |
| `-zap-time-encoding` | `value` |  | no | Zap time encoding (one of 'epoch', 'millis', 'nano', 'iso8601', 'rfc3339' or 'rfc3339nano'). Defaults to 'epoch'. |

## Environment variables

Read directly by the controller entrypoint (`cmd/main.go`), typically wired through the downward API in the chart's Deployment.

| Variable | Purpose |
| --- | --- |
| `OPERATOR_DEPLOYMENT_NAME` | Operator Deployment name, used to set ownerReferences on dashboard resources. |
| `OPERATOR_SERVICE_ACCOUNT` | Operator ServiceAccount name, written as the publisher the target snapshot claims. |
| `POD_NAMESPACE` | Namespace the operator (and its managed dashboard) runs in. Required. |
