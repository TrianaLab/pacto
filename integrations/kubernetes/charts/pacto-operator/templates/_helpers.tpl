{{/*
The chart's helpers: names, labels, ServiceAccount names, images and the
shared pieces of every pod. templates/_resources.tpl renders whole objects
from them; templates/delivery/_helpers.tpl adds what only delivery needs.
*/}}

{{/*
Expand the name of the chart.
*/}}
{{- define "pacto-operator.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "pacto-operator.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "pacto-operator.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Labels and selector labels. Every object the chart renders takes its labels
from these two. Each takes the root context, or a dict:
  ctx        the root context
  part       a suffix for app.kubernetes.io/name, for a part of the release
             whose pods the operator's selectors must never match (delivery)
  component  app.kubernetes.io/component
global.commonLabels is added to the labels, never to a selector.
*/}}
{{- define "pacto-operator.labels" -}}
{{- $ctx := .ctx | default . -}}
helm.sh/chart: {{ include "pacto-operator.chart" $ctx }}
{{ include "pacto-operator.selectorLabels" (dict "ctx" $ctx "part" .part) }}
{{- with $ctx.Chart.AppVersion }}
app.kubernetes.io/version: {{ . | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ $ctx.Release.Service }}
{{- with .component }}
app.kubernetes.io/component: {{ . }}
{{- end }}
{{- with $ctx.Values.global.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- define "pacto-operator.selectorLabels" -}}
{{- $ctx := .ctx | default . -}}
app.kubernetes.io/name: {{ include "pacto-operator.name" $ctx }}{{ with .part }}-{{ . }}{{ end }}
app.kubernetes.io/instance: {{ $ctx.Release.Name }}
{{- with .component }}
app.kubernetes.io/component: {{ . }}
{{- end }}
{{- end }}

{{/*
The controller's labels and selector labels: the common ones plus the
control-plane label its Deployment, pods and metrics Service share.
*/}}
{{- define "pacto-operator.controller.labels" -}}
control-plane: controller-manager
{{ include "pacto-operator.labels" . }}
{{- end }}

{{- define "pacto-operator.controller.selectorLabels" -}}
control-plane: controller-manager
{{ include "pacto-operator.selectorLabels" . }}
{{- end }}

{{/*
A ServiceAccount name from its values (create, name) and the name it takes
when created unnamed: (list .Values.serviceAccount "fallback-name").
*/}}
{{- define "pacto-operator.serviceAccountName.of" -}}
{{- $sa := index . 0 }}
{{- if $sa.create }}
{{- default (index . 1) $sa.name }}
{{- else }}
{{- default "default" $sa.name }}
{{- end }}
{{- end }}

{{/*
The controller's ServiceAccount name.
*/}}
{{- define "pacto-operator.serviceAccountName" -}}
{{- include "pacto-operator.serviceAccountName.of" (list .Values.serviceAccount (include "pacto-operator.fullname" .)) }}
{{- end }}

{{/*
The owner policy JSON (an OwnerPolicy) from the declare block, empty when
neither defaultApprovers.bootstrap, teams nor teamSourceRepositories holds an
entry and allowAnyIssuer is false. teamSourceRepositories needs
sourceOwnerId, and each of its entries an immutable id (a number is
written as its decimal string) and a ref, the protected ref its CI publishes
from: refs/heads/ + delivery.publishers.defaultBranch ("main") when the entry
names none, and its workflow and triggers when it names them. Nil-safe: a release
upgraded with --reuse-values from 6.x has no declare key.
*/}}
{{- define "pacto-operator.ownerPolicy.json" -}}
{{- $d := .Values.declare | default dict }}
{{- $approvers := dig "defaultApprovers" "bootstrap" list $d | default list }}
{{- $teams := dig "teams" dict $d | default dict }}
{{- $sources := dig "teamSourceRepositories" dict $d | default dict }}
{{- $anyIssuer := dig "allowAnyIssuer" false $d | default false }}
{{- if or $approvers $teams $sources $anyIssuer }}
{{- $p := dict "defaultApprovers" $approvers "teams" $teams "emailIssuers" (dig "emailIssuers" list $d | default list) }}
{{- with dig "teamRepositories" dict $d }}{{ $_ := set $p "teamRepositories" . }}{{ end }}
{{- $norm := dict }}
{{- $defaultRef := printf "refs/heads/%s" (dig "publishers" "defaultBranch" "" (.Values.delivery | default dict) | default "main") }}
{{- range $team, $entries := $sources }}
{{- $list := list }}
{{- range $entries }}
{{- $id := "" }}
{{- if kindIs "map" . }}{{ $raw := get . "id" }}{{ if kindIs "float64" $raw }}{{ $id = printf "%.0f" $raw }}{{ else if $raw }}{{ $id = toString $raw }}{{ end }}{{ end }}
{{- if not $id }}{{ fail (printf "declare.teamSourceRepositories.%s: %v names no id: write {repository: <url>, id: <id>} with the repository's immutable id (gh api repos/<org>/<repository> --jq .id), since any member of the organization who recreates a renamed or deleted repository under its name would publish as the team" $team .) }}{{ end }}
{{- $ref := $defaultRef }}
{{- if kindIs "map" . }}{{ with get . "ref" }}{{ $ref = . }}{{ end }}{{ end }}
{{- $entry := dict "repository" (get . "repository") "id" $id "ref" $ref }}
{{- if kindIs "map" . }}{{ with get . "workflow" }}{{ $_ := set $entry "workflow" . }}{{ end }}{{ with get . "triggers" }}{{ $_ := set $entry "triggers" . }}{{ end }}{{ end }}
{{- $list = append $list $entry }}
{{- end }}
{{- $_ := set $norm $team $list }}
{{- end }}
{{- with $norm }}{{ $_ := set $p "teamSourceRepositories" . }}{{ end }}
{{- $rawOwner := dig "sourceOwnerId" "" $d }}
{{- $owner := "" }}
{{- if kindIs "float64" $rawOwner }}{{ $owner = printf "%.0f" $rawOwner }}{{ else if $rawOwner }}{{ $owner = toString $rawOwner }}{{ end }}
{{- if and $sources (not $owner) }}{{ fail "declare.sourceOwnerId is required with declare.teamSourceRepositories: set the immutable id of the organization its repositories belong to (gh api orgs/<org> --jq .id)" }}{{ end }}
{{- with $owner }}{{ $_ := set $p "sourceOwnerId" . }}{{ end }}
{{- if $anyIssuer }}{{ $_ := set $p "allowAnyIssuer" true }}{{ end }}
{{- $p | toJson }}
{{- end }}
{{- end }}

{{/*
The Sigstore trusted root owner changes are verified against: declare.trustedRoot,
else delivery.publishers.trustedRoot; empty uses public-good Sigstore.
*/}}
{{- define "pacto-operator.ownerPolicy.trustedRoot" -}}
{{- $d := .Values.declare | default dict }}
{{- dig "trustedRoot" "" $d | default (dig "publishers" "trustedRoot" "" (.Values.delivery | default dict)) }}
{{- end }}

{{/*
The trust config whose role: policy keys sign the delivery policy, when
delivery.publishers.policy is set: the owner check classifies signers with
the verified policy's signer class rules, as the fleet does.
*/}}
{{- define "pacto-operator.ownerPolicy.signers" -}}
{{- $p := dig "publishers" dict (.Values.delivery | default dict) }}
{{- if dig "policy" "" $p }}{{ dig "policySigners" "" $p }}{{ end }}
{{- end }}

{{/*
The trusted root the dashboard verifies the declarations it signs and the
registry signatures it shows with: the owner check's, set or not a registry,
so the dashboard reads a signature as pacto fleet --trusted-root does.
*/}}
{{- define "pacto-operator.dashboardTrustedRoot" -}}
{{- include "pacto-operator.ownerPolicy.trustedRoot" . }}
{{- end }}

{{/*
The building-block trust list as YAML (blocks.publishers, blocks.catalogs)
with the data source settings (sources.allowedHosts) and the budget, empty
when every list is: the ConfigMap <fullname>-blocks holds it and the operator reads it with
--blocks-file.
*/}}
{{- define "pacto-operator.blocks" -}}
{{- $b := .Values.blocks | default dict }}
{{- $out := dict }}
{{- with $b.publishers }}{{ $_ := set $out "publishers" . }}{{ end }}
{{- with $b.catalogs }}{{ $_ := set $out "catalogs" . }}{{ end }}
{{- with $b.requirePostQuantum }}{{ $_ := set $out "requirePostQuantum" . }}{{ end }}
{{- with $b.helmRepositories }}{{ $_ := set $out "helmRepositories" . }}{{ end }}
{{- with .Values.budget }}{{ $_ := set $out "budget" . }}{{ end }}
{{- with (.Values.sources | default dict).allowedHosts }}{{ $_ := set $out "sources" (dict "allowedHosts" .) }}{{ end }}
{{- with $out }}{{ toYaml . }}{{ end }}
{{- end }}

{{/*
Whether the manager mounts the owner policy ConfigMap: it holds the owner
policy, the delivery policy's signers or the dashboard's trusted root.
*/}}
{{- define "pacto-operator.ownerPolicy.mounted" -}}
{{- if or (include "pacto-operator.ownerPolicy.json" .) (include "pacto-operator.ownerPolicy.signers" .) (include "pacto-operator.dashboardTrustedRoot" .) }}true{{ end }}
{{- end }}

{{/*
The immutable owner policy ConfigMap, named after its content (the policy,
the trusted root and the delivery policy's signers) so only a chart upgrade
changes what the operator mounts.
*/}}
{{- define "pacto-operator.ownerPolicy.name" -}}
{{- printf "%s-owner-policy-%s" (include "pacto-operator.fullname" .) (printf "%s%s%s" (include "pacto-operator.ownerPolicy.json" .) (include "pacto-operator.ownerPolicy.trustedRoot" .) (include "pacto-operator.ownerPolicy.signers" .) | sha256sum | trunc 10) }}
{{- end }}

{{/*
Controller arguments derived from values
*/}}
{{- define "pacto-operator.controllerArgs" -}}
- --leader-elect={{ .Values.leaderElection.enabled }}
- --health-probe-bind-address=:8081
{{- if .Values.metrics.enabled }}
- --metrics-bind-address=:{{ .Values.metrics.service.port }}
- --metrics-secure={{ .Values.metrics.secure }}
{{- else }}
- --metrics-bind-address=0
{{- end }}
{{- if include "pacto-operator.changeRecorder" . }}
- --change-recorder-cert-dir=/etc/pacto/change-recorder
- --change-recorder-own-namespaces={{ include "pacto-operator.changeRecorder.ownNamespaces" . | fromYamlArray | join "," }}
{{- end }}
{{- if or .Values.controller.watchNamespaces .Values.controller.watchNamespace }}
- --watch-namespaces={{ include "pacto-operator.watchNamespaces" . | fromYamlArray | join "," }}
{{- end }}
{{- with include "pacto-operator.level" . }}{{ if ne . "govern" }}
- --profile={{ . }}
{{- end }}{{ end }}
{{- if include "pacto-operator.hardened" . }}
- --scope=namespace
{{- end }}
{{- with .Values.registry }}
- --registry={{ . }}
{{- end }}
{{- with .Values.selfContracts }}
- --self-contracts={{ . }}
{{- end }}
{{- if include "pacto-operator.starterImport" . }}
- --starter-catalog-import
{{- with .Values.starterCatalog.ref }}
- --starter-catalog-ref={{ . }}
{{- end }}
{{- if .Values.starterCatalog.trustKey }}
- --starter-catalog-trust-configmap={{ include "pacto-operator.fullname" . }}-starter-catalog
{{- end }}
{{- end }}
{{- with .Values.installationKeyAlgorithm }}{{ if ne . "ed25519" }}
- --installation-key-algorithm={{ . }}
{{- end }}{{ end }}
{{- with dig "gate" "selector" "" (.Values.adoption | default dict) }}
- {{ printf "--adoption-gate-selector=%s" . | quote }}
{{- end }}
{{- with dig "gate" "namespaceSelector" "" (.Values.adoption | default dict) }}
- {{ printf "--adoption-gate-namespace-selector=%s" . | quote }}
{{- end }}
{{- if dig "flux" "gate" false (.Values.adoption | default dict) }}
- --adoption-flux-gate
{{- if dig "flux" "allowUnverified" false (.Values.adoption | default dict) }}
- --adoption-flux-allow-unverified
{{- end }}
{{- end }}
{{- with .Values.registryPullSecret }}
{{- if not $.Values.registry }}
{{- fail "registryPullSecret needs registry: the Secret is used only under the registry's push prefixes" }}
{{- end }}
- --registry-pull-secret={{ . }}
{{- end }}
{{- if .Values.registry }}
{{- range include "pacto-operator.pushPrefixes" . | fromYamlArray }}
- --registry-push-prefix={{ . }}
{{- end }}
{{- end }}
{{- if dig "enabled" false (.Values.clusterInventory | default dict) }}
- --cluster-inventory
{{- with dig "secretNamespaces" list (.Values.clusterInventory | default dict) }}
- --cluster-inventory-namespaces={{ join "," . }}
{{- end }}
{{- end }}
- --chart-version={{ .Chart.Version }}
{{- with dig "scanMaxAge" "" (.Values.vulnerabilities | default dict) }}
- --vulnerability-scan-max-age={{ . }}
{{- end }}
{{- include "pacto-operator.allowedArgs" . }}
{{- include "pacto-operator.providerConfigArgs" . }}
{{- if include "pacto-operator.idpGateway" . }}
- --idp-gateway-chart={{ include "pacto-operator.pinnedChart" (list . "envoy-gateway") }}
- --idp-gateway-class=pacto
{{- with include "pacto-operator.gatewayValues" . }}
- {{ printf "--idp-gateway-values=%s" . | quote }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.idpCertManager" . }}
- --idp-cert-manager-chart={{ include "pacto-operator.pinnedChart" (list . "cert-manager") }}
{{- end }}
{{- if include "pacto-operator.idpExternalDNS" . }}
- --idp-external-dns-chart={{ include "pacto-operator.pinnedChart" (list . "external-dns") }}
- {{ printf "--idp-external-dns-values=%s" (include "pacto-operator.externalDNSValues" .) | quote }}
{{- end }}
{{- if not (dig "offerings" "enabled" true (.Values.crossplane | default dict)) }}
- --crossplane-offerings=false
{{- end }}
{{- if include "pacto-operator.member" . }}
- --hub-url={{ .Values.hub.url }}
{{- if .Values.hub.caConfigMap }}
- --hub-ca-file=/etc/pacto/hub-ca/ca.crt
{{- end }}
{{- end }}
{{- if include "pacto-operator.memberRequests" . }}
{{- $allow := dig "allow" dict (.Values.delivery.remote | default dict) }}
- --member-requests
{{- with (dig "services" list $allow) }}
- --member-allow-services={{ join "," . }}
{{- end }}
{{- with (dig "namespaces" list $allow) }}
- --member-allow-namespaces={{ join "," . }}
{{- end }}
{{- with (dig "environments" list $allow) }}
- --member-allow-environments={{ join "," . }}
{{- end }}
- --recorded-ttl={{ .Values.delivery.recorder.operationTTL }}
{{- end }}
{{- with include "pacto-operator.approverPolicy" . }}
- --delivery-policy-configmap={{ . }}
{{- end }}
{{- if include "pacto-operator.delivery.pinSigner" . }}
- --recorder-trust-file=/etc/pacto/member-recorder/pin-signer.yaml
{{- end }}
{{- if include "pacto-operator.memberStreams" . }}
- --member-streams-repository={{ include "pacto-operator.delivery.streamsRepository" . }}
{{- end }}
{{- /* .Values.declare in the guard: the declare block decides (gen_integration_docs reads guards). */}}
{{- if and .Values.declare (include "pacto-operator.ownerPolicy.json" .) }}
- --owner-policy=/etc/pacto/owner-policy/policy.json
- --dashboard-owner-policy-configmap={{ include "pacto-operator.ownerPolicy.name" . }}
{{- end }}
{{- /* The root goes with any rule the owner check reads (the declare block or the publisher rule): the member baseline names member-trusted-root from it, so a member verifies the publishers the hub does. */}}
{{- if and (include "pacto-operator.ownerPolicy.trustedRoot" .) (or (and .Values.declare (include "pacto-operator.ownerPolicy.json" .)) (dig "publishers" "registry" "" (.Values.delivery | default dict))) }}
- --trusted-root=/etc/pacto/owner-policy/trusted_root.json
{{- end }}
{{- /* The owner check reads the publisher rule whether or not a declare block is set: without it every CI publish's owner change reads unverified. */}}
{{- with dig "publishers" "registry" "" (.Values.delivery | default dict) }}
- --publishers-registry={{ . }}
- --publishers-default-branch={{ dig "publishers" "defaultBranch" "" ($.Values.delivery | default dict) | default "main" }}
{{- end }}
{{- if include "pacto-operator.ownerPolicy.signers" . }}
- --publishers-policy={{ .Values.delivery.publishers.policy }}
- --publishers-policy-signers=/etc/pacto/owner-policy/policy-signers.yaml
{{- end }}
{{- if include "pacto-operator.blocks" . }}
- --blocks-file=/etc/pacto/blocks/blocks.yaml
{{- end }}
{{- if .Values.controller.stabilizationWindow }}
- --stabilization-window={{ .Values.controller.stabilizationWindow }}
{{- end }}
{{- with .Values.controller.adapterSilence }}
- --adapter-silence={{ . }}
{{- end }}
{{- with include "pacto-operator.observeMode" (list .Values.controller.probing .Values.controller.enableProbing (include "pacto-operator.platform" .)) }}
{{- if eq . "legacy-on" }}
- --enable-probing
{{- else }}
- --enable-probing={{ . }}
{{- end }}
{{- end }}
{{- with include "pacto-operator.observeMode" (list .Values.controller.metricsObservation .Values.controller.enableMetricsObservation (include "pacto-operator.platform" .)) }}
{{- if eq . "legacy-on" }}
- --enable-metrics-observation
{{- else }}
- --enable-metrics-observation={{ . }}
{{- end }}
{{- end }}
{{- if .Values.controller.interfaceNameMatchDiscovery }}
- --interface-name-match-discovery
{{- end }}
{{- /* Kernel evidence follows the managed node agent unless set on or "off". */}}
{{- with .Values.controller.kernelEvidence }}
{{- if include "pacto-operator.kernelEvidence" $ }}
- --enable-kernel-evidence
{{- if .namespace }}
- --kernel-evidence-namespace={{ .namespace }}
{{- end }}
{{- if .staleness }}
- --kernel-evidence-staleness={{ .staleness }}
{{- end }}
{{- range .callerIgnoreNamespaces }}
- --caller-coverage-ignore-namespace={{ . }}
{{- end }}
{{- end }}
{{- end }}
{{- /* Absent on an upgrade that reuses 6.x values: no argument, the operator's default is auto. */}}
{{- if not (kindIs "invalid" .Values.controller.egressGatewayLogs) }}
- --egress-gateway-logs={{ include "pacto-operator.egressGatewayLogs" . }}
{{- end }}
{{- range .Values.controller.terraformStates }}
- --terraform-state={{ . }}
{{- end }}
{{- with .Values.controller.cloudInventory }}{{ if ne (toString .) "off" }}
- --cloud-inventory={{ . }}
{{- end }}{{ end }}
{{- with include "pacto-operator.workloadIdentity" . }}
- --workload-identity={{ . }}
{{- end }}
{{- /* The managed workloads (dashboard, Evidence Server, adapter, installer, node agent) pull with the controller's own pull secrets. */}}
{{- range include "pacto-operator.imagePullSecrets.list" (dict "ctx" . "values" .Values) | fromYamlArray }}
- --image-pull-secret={{ .name }}
{{- end }}
{{- /* Always passed: a disabled agent is pruned from its namespace, and kernel evidence defaults to it. */}}
- --node-agent-namespace={{ include "pacto-operator.nodeAgentNamespace" . }}
{{- with .Values.nodeAgent }}
{{- if .enabled }}
- --enable-node-agent
{{- with .image }}
- --node-agent-image={{ . }}
{{- end }}
{{- if .publishInterval }}
- --node-agent-publish-interval={{ .publishInterval }}
{{- end }}
{{- with .resources }}
{{- if .requests }}
{{- if .requests.cpu }}
- --node-agent-cpu-request={{ .requests.cpu }}
{{- end }}
{{- if .requests.memory }}
- --node-agent-memory-request={{ .requests.memory }}
{{- end }}
{{- end }}
{{- if .limits }}
{{- if .limits.cpu }}
- --node-agent-cpu-limit={{ .limits.cpu }}
{{- end }}
{{- if .limits.memory }}
- --node-agent-memory-limit={{ .limits.memory }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.dashboardEnabled" . }}
- --enable-dashboard
{{- if .Values.dashboard.ociSecrets }}
- --dashboard-oci-secrets={{ join "," .Values.dashboard.ociSecrets }}
{{- end }}
{{- with .Values.dashboard.resources }}
{{- if .requests }}
{{- if .requests.cpu }}
- --dashboard-cpu-request={{ .requests.cpu }}
{{- end }}
{{- if .requests.memory }}
- --dashboard-memory-request={{ .requests.memory }}
{{- end }}
{{- end }}
{{- if .limits }}
{{- if .limits.cpu }}
- --dashboard-cpu-limit={{ .limits.cpu }}
{{- end }}
{{- if .limits.memory }}
- --dashboard-memory-limit={{ .limits.memory }}
{{- end }}
{{- end }}
{{- end }}
{{- if and (include "pacto-operator.dashboardEnabled" .) (include "pacto-operator.dashboardTokenSignIn" .) }}
{{- with ((.Values.dashboard.auth | default dict).tokenSignIn | default dict).fleetReadSecret }}
- --fleet-read-token-secret={{ . }}
{{- end }}
{{- end }}
{{- with .Values.dashboard.auth }}
{{- with .oidc }}
{{- if .issuerURL }}
- --dashboard-oidc-issuer-url={{ .issuerURL }}
- --dashboard-oidc-client-id={{ required "dashboard.auth.oidc.clientID is required with an issuerURL" .clientID }}
- --dashboard-oidc-redirect-url={{ required "dashboard.auth.oidc.redirectURL is required with an issuerURL" .redirectURL }}
{{- with .internalIssuerURL }}
- --dashboard-oidc-internal-issuer-url={{ . }}
{{- end }}
{{- with .displayName }}
- {{ printf "--dashboard-oidc-display-name=%s" . | quote }}
{{- end }}
{{- with .caBundle }}
{{- if and .configMap .secret }}
{{- fail "dashboard.auth.oidc.caBundle takes a configMap or a secret, not both" }}
{{- end }}
{{- if or .configMap .secret }}
{{- with .configMap }}
- --dashboard-oidc-ca-configmap={{ . }}
{{- end }}
{{- with .secret }}
- --dashboard-oidc-ca-secret={{ . }}
{{- end }}
- --dashboard-oidc-ca-key={{ .key | default "ca.crt" }}
{{- end }}
{{- end }}
{{- with .extraScopes }}
- --dashboard-oidc-extra-scopes={{ join "," . }}
{{- end }}
{{- with .clientSecretRef }}
{{- if .name }}
- --dashboard-oidc-client-secret-name={{ .name }}
- --dashboard-oidc-client-secret-key={{ .key | default "client-secret" }}
{{- end }}
{{- end }}
{{- with .usernameClaim }}
- {{ printf "--dashboard-oidc-username-claim=%s" . | quote }}
{{- end }}
{{- with .usernamePrefix }}
- {{ printf "--dashboard-oidc-username-prefix=%s" . | quote }}
{{- end }}
{{- with .groupsClaim }}
- {{ printf "--dashboard-oidc-groups-claim=%s" . | quote }}
{{- end }}
{{- with .groupsPrefix }}
- {{ printf "--dashboard-oidc-groups-prefix=%s" . | quote }}
{{- end }}
{{- end }}
{{- /* The signing client: a second client at the same issuer, never the sign-in client. */}}
{{- $oidc := . }}
{{- with .signClientID }}
{{- if not $oidc.issuerURL }}
{{- fail "dashboard.auth.oidc.signClientID needs dashboard.auth.oidc.issuerURL: the signing login runs at the sign-in issuer" }}
{{- end }}
{{- if eq . (toString $oidc.clientID) }}
{{- fail "dashboard.auth.oidc.signClientID must differ from dashboard.auth.oidc.clientID: the session's token must never reach Fulcio" }}
{{- end }}
- --dashboard-sign-client-id={{ . }}
- --dashboard-sign-redirect-url={{ required "dashboard.auth.oidc.signRedirectURL is required with a signClientID" $oidc.signRedirectURL }}
{{- with $oidc.signClientSecretRef }}
{{- if .name }}
- --dashboard-sign-client-secret-name={{ .name }}
- --dashboard-sign-client-secret-key={{ .key | default "client-secret" }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- with .session }}
{{- with .idleTimeout }}
- --dashboard-session-idle-timeout={{ . }}
{{- end }}
{{- with .maxAge }}
- --dashboard-session-max-age={{ . }}
{{- end }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.dashboardTokenSignIn" . }}
- --dashboard-token-login
{{- end }}
{{- if include "pacto-operator.dashboardAnonymous" . }}
- --dashboard-allow-anonymous
{{- with include "pacto-operator.dashboardHosts" . }}
- {{ printf "--dashboard-allowed-hosts=%s" . | quote }}
{{- end }}
{{- end }}
{{- $mcpValues := .Values.dashboard.mcp | default dict }}
{{- if and $mcpValues.exchangeAudience (ne (toString $mcpValues.enabled) "false") }}
{{- if not (and ((($.Values.dashboard.auth | default dict).oidc | default dict).issuerURL) (include "pacto-operator.dashboardMCPURL" $)) }}
{{- fail "dashboard.mcp.exchangeAudience needs dashboard.auth.oidc.issuerURL and a URL (dashboard.mcp.url, an Ingress host or an HTTPRoute hostname)" }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.dashboardMCP" . }}
- --dashboard-mcp
{{- with include "pacto-operator.dashboardMCPURL" . }}
- {{ printf "--dashboard-mcp-url=%s" . | quote }}
{{- end }}
{{- with (.Values.dashboard.mcp | default dict).exchangeAudience }}
- {{ printf "--dashboard-mcp-exchange-audience=%s" . | quote }}
{{- end }}
{{- end }}
{{- with .Values.dashboard.repositories }}
- --dashboard-repositories={{ join "," . }}
{{- end }}
{{- with (($.Values.dashboard.audit | default dict).repositories) }}
- --dashboard-audit-repositories={{ join "," . }}
{{- end }}
{{- with .Values.dashboard.externalCatalog }}
- --dashboard-external-catalog={{ . }}
{{- end }}
{{- if include "pacto-operator.fingerprints" . }}
- --dashboard-fingerprints-configmap={{ include "pacto-operator.fullname" . }}-fingerprints
{{- end }}
{{- with .Values.dashboard.delivery }}
{{- with include "pacto-operator.dashboardDeliveryNamespace" $ }}
- --dashboard-delivery-namespace={{ . }}
{{- end }}
{{- with .trust }}
{{- if .configMap }}
- --dashboard-delivery-trust-configmap={{ .configMap }}
- --dashboard-delivery-trust-key={{ .key | default "trust.yaml" }}
{{- end }}
{{- end }}
{{- with .miraURL }}
- --dashboard-mira-url={{ . }}
{{- end }}
{{- end }}
{{- with (($.Values.dashboard.stats | default dict).registry) }}
- --dashboard-stats-registry={{ . }}
{{- end }}
{{- with .Values.dashboard.badges }}
- --dashboard-badges={{ join "," . }}
{{- end }}
{{- /* A release upgraded with reused 6.x values has no index key; the operator's own default is auto. */}}
{{- with .Values.dashboard.index }}
- --dashboard-index={{ . }}
{{- end }}
{{- with ($.Values.dashboard.backstage | default dict) }}
{{- with .url }}
- --dashboard-backstage-url={{ . }}
{{- end }}
{{- with .tokenSecret }}
{{- if .name }}
- --dashboard-backstage-token-secret={{ .name }}
- --dashboard-backstage-token-key={{ .key | default "token" }}
{{- end }}
{{- end }}
{{- end }}
{{- /* Declare in the dashboard: the registry it publishes to, its own push Secret and the Sigstore it signs with. */}}
{{- with .Values.registry }}
- --dashboard-registry={{ . }}
{{- end }}
{{- with ((($.Values.dashboard.declare | default dict).registryCredentials | default dict).secretName) }}
{{- if not $.Values.registry }}
{{- fail "dashboard.declare.registryCredentials needs registry: the dashboard pushes declarations only there" }}
{{- end }}
- --dashboard-declare-registry-secret={{ . }}
{{- end }}
{{- with (($.Values.dashboard.declare | default dict).draftsTTL) }}
- --dashboard-drafts-ttl={{ . }}
{{- end }}
{{- with (($.Values.declare | default dict).signing | default dict) }}
{{- with .fulcioURL }}
- --dashboard-fulcio-url={{ . }}
{{- end }}
{{- with .rekorURL }}
- --dashboard-rekor-url={{ . }}
{{- end }}
{{- with .timestampURL }}
- --dashboard-timestamp-url={{ . }}
{{- end }}
{{- end }}
{{- /* The dashboard verifies what it signs and the signatures it shows with the root the owner check uses: declare.trustedRoot, else delivery.publishers.trustedRoot. */}}
{{- if include "pacto-operator.dashboardTrustedRoot" . }}
- --dashboard-trusted-root-configmap={{ include "pacto-operator.ownerPolicy.name" . }}
{{- end }}
{{- with .Values.dashboard.observation }}
{{- range .sources }}
{{- $backing := "" }}
{{- if .existingClaim }}{{ $backing = printf "existingClaim=%s" .existingClaim }}{{ else if .configMap }}{{ $backing = printf "configMap=%s" .configMap }}{{ end }}
- --dashboard-trace-source=name={{ required "each dashboard.observation.sources entry needs a name" .name }},file={{ required "each dashboard.observation.sources entry needs a file" .file }},{{ required "each dashboard.observation.sources entry needs exactly one of existingClaim or configMap" $backing }}
{{- end }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.evidenceManaged" . }}
{{- if .Values.evidence.enabled }}
- --enable-evidence-server
{{- if .Values.evidence.trust.existingSecret }}
- --evidence-trust-secret={{ .Values.evidence.trust.existingSecret }}
{{- end }}
{{- if not (or .Values.evidence.registry.subjects .Values.evidence.registry.subjectPrefixes) }}
{{- fail "evidence.registry.subjects or evidence.registry.subjectPrefixes is required when evidence is enabled: the registry is the evidence store" }}
{{- end }}
{{- else }}
- --evidence-server-auto
- --evidence-trust-secret={{ include "pacto-operator.evidenceTrustSecret" . }}
{{- end }}
{{- with .Values.evidence.trust.configKey }}
- --evidence-trust-config-key={{ . }}
{{- end }}
{{- range .Values.evidence.registry.subjects }}
- --evidence-subject={{ . }}
{{- end }}
{{- range include "pacto-operator.evidenceSubjectPrefixes" . | fromYamlArray }}
- --evidence-subject-prefix={{ . }}
{{- end }}
{{- if .Values.evidence.registry.credentialsSecret }}
- --evidence-credentials-secret={{ .Values.evidence.registry.credentialsSecret }}
{{- end }}
{{- with .Values.evidence.resources }}
{{- if .requests }}
{{- if .requests.cpu }}
- --evidence-cpu-request={{ .requests.cpu }}
{{- end }}
{{- if .requests.memory }}
- --evidence-memory-request={{ .requests.memory }}
{{- end }}
{{- end }}
{{- if .limits }}
{{- if .limits.cpu }}
- --evidence-cpu-limit={{ .limits.cpu }}
{{- end }}
{{- if .limits.memory }}
- --evidence-memory-limit={{ .limits.memory }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.platform" . }}
- --idp-recorder={{ include "pacto-operator.recorderState" . }}
- --idp-namespace-guard={{ include "pacto-operator.namespaceGuardState" . }}
{{- if include "pacto-operator.namespaceGuard" . }}
- --idp-namespace-guard-binding={{ include "pacto-operator.delivery.fullname" . }}-offering-only
{{- end }}
{{- end }}
{{- if include "pacto-operator.producerInstaller" . }}
{{- $p := dig "installer" dict (.Values.producers | default dict) }}
- --producer-installer-auto
- --producer-installer-image={{ (include "pacto-operator.image" (dict "ctx" . "image" .Values.delivery.image) | fromYaml).image }}
- --producer-installer-publishers={{ include "pacto-operator.producerInstaller.serviceAccountName" . }}-publishers
{{- with dig "resources" "requests" "cpu" "" $p }}
- --producer-installer-cpu-request={{ . }}
{{- end }}
{{- with dig "resources" "requests" "memory" "" $p }}
- --producer-installer-memory-request={{ . }}
{{- end }}
{{- with dig "resources" "limits" "cpu" "" $p }}
- --producer-installer-cpu-limit={{ . }}
{{- end }}
{{- with dig "resources" "limits" "memory" "" $p }}
- --producer-installer-memory-limit={{ . }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.crossplaneAdapter" . }}
{{- $a := dig "adapter" dict (.Values.crossplane | default dict) }}
- --crossplane-adapter-auto
- --crossplane-adapter-image={{ (include "pacto-operator.image" (dict "ctx" . "image" .Values.delivery.image) | fromYaml).image }}
- --crossplane-adapter-records-repository={{ include "pacto-operator.delivery.streamsRepository" . }}
- --crossplane-adapter-recorder-trust={{ include "pacto-operator.crossplaneAdapter.recorderTrust" . }}
{{- with include "pacto-operator.hubPublicURL" . }}
- --hub-public-url={{ . }}
{{- end }}
{{- with dig "publicCAConfigMap" "" (.Values.hub | default dict) }}
- --hub-public-ca-configmap={{ . }}
{{- end }}
{{- with dig "memberRecorderKeySecret" "" (.Values.hub | default dict) }}
- --hub-member-recorder-key-secret={{ . }}
{{- end }}
{{- with dig "memberEvidenceTrustSecret" "" (.Values.hub | default dict) }}
- --hub-member-evidence-trust-secret={{ . }}
{{- end }}
{{- with dig "evidenceURL" "" (.Values.hub | default dict) }}
- --hub-evidence-url={{ . }}
- --hub-evidence-trust-secret={{ required "hub.evidenceURL needs hub.evidenceTrustSecret: a produced cluster verifies the hub's reports under it" (dig "evidenceTrustSecret" "" $.Values.hub) }}
{{- end }}
{{- with dig "providerRepositories" list $a }}
- --crossplane-adapter-provider-repositories={{ join "," . }}
{{- end }}
{{- with dig "resources" "requests" "cpu" "" $a }}
- --crossplane-adapter-cpu-request={{ . }}
{{- end }}
{{- with dig "resources" "requests" "memory" "" $a }}
- --crossplane-adapter-memory-request={{ . }}
{{- end }}
{{- with dig "resources" "limits" "cpu" "" $a }}
- --crossplane-adapter-cpu-limit={{ . }}
{{- end }}
{{- with dig "resources" "limits" "memory" "" $a }}
- --crossplane-adapter-memory-limit={{ . }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The node agent namespace. The operator labels it privileged for Pod Security,
so it may never be the release namespace.
*/}}
{{- define "pacto-operator.nodeAgentNamespace" -}}
{{- if and .Values.nodeAgent.enabled (eq .Values.nodeAgent.namespace .Release.Namespace) }}
{{- fail "nodeAgent.namespace must not be the release namespace: the node agent namespace is labelled privileged for Pod Security" }}
{{- end }}
{{- .Values.nodeAgent.namespace }}
{{- end }}

{{/*
The egress gateway logs mode: on, off, or auto for anything else (auto, false,
absent). Values files parse as YAML 1.1, so a bare on arrives as true and a bare
off as false: true reads on, and false keeps meaning auto (the kernelEvidence
precedent).
*/}}
{{- define "pacto-operator.egressGatewayLogs" -}}
{{- $v := .Values.controller.egressGatewayLogs }}
{{- $s := ternary "" (toString $v) (kindIs "invalid" $v) }}
{{- if or (eq $s "on") (eq $s "true") }}on
{{- else if eq $s "off" }}off
{{- else }}auto
{{- end }}
{{- end }}

{{/*
Whether kernel evidence is on: on or true turns it on, "off" refuses it, and
anything else (auto, false, absent) follows nodeAgent.enabled. false keeps its
6.x meaning so an upgrade that reuses values renders the same arguments.
*/}}
{{- define "pacto-operator.kernelEvidence" -}}
{{- $v := .Values.controller.kernelEvidence.enabled }}
{{- $s := ternary "" (toString $v) (kindIs "invalid" $v) }}
{{- if or (eq $s "on") (eq $s "true") }}true
{{- else if and (ne $s "off") .Values.nodeAgent.enabled }}true
{{- end }}
{{- end }}

{{/*
The mode of one observation feature (probing, metrics observation), from
(list $new $legacy $idp): the auto/on/off key, the deprecated boolean it
replaces and whether the profile holds platform.
Returns on, off, auto, legacy-on (the bare flag) or "" (no argument).
An upgrade that reuses a 6.x release's values keeps that release's chart
defaults, so the new key is absent and the legacy boolean present: an absent or
empty new key renders exactly what the legacy key rendered (true -> legacy-on,
false -> nothing), and with neither key set it is auto. An explicit new key
always wins. Values files parse as YAML 1.1, so a bare on or off arrives as a
bool: absence is tested with kindIs and every compare runs on toString.
Profile platform turns a resolved auto into on; off, on and legacy-on stay.
*/}}
{{- define "pacto-operator.observeMode" -}}
{{- $new := index . 0 }}
{{- $legacy := index . 1 }}
{{- $auto := ternary "on" "auto" (not (empty (index . 2))) }}
{{- $s := ternary "" (toString $new) (kindIs "invalid" $new) }}
{{- if eq $s "" }}
{{- if kindIs "invalid" $legacy }}{{ $auto }}
{{- else if $legacy }}legacy-on
{{- end }}
{{- else if or (eq $s "on") (eq $s "true") }}on
{{- else if or (eq $s "off") (eq $s "false") }}off
{{- else if eq $s "auto" }}{{ $auto }}
{{- end }}
{{- end }}

{{/*
A container's image and pull policy, from an image block (registry,
repository, tag, digest, pullPolicy): (dict "ctx" $ "image" .Values.image).
The registry defaults to global.imageRegistry, and with neither set the
repository is the whole reference. A repository that already starts with a
registry host (a first path segment holding a "." or ":" or equal to
"localhost", as values from before global.imageRegistry carry) is the whole
reference too. The tag defaults to the chart appVersion, and a digest pins
the image as repository:tag@digest.
*/}}
{{- define "pacto-operator.image" -}}
{{- $img := .image -}}
{{- $ref := printf "%s:%s" $img.repository ($img.tag | default .ctx.Chart.AppVersion) -}}
{{- $first := index (splitList "/" $img.repository) 0 -}}
{{- $hasHost := and (contains "/" $img.repository) (or (contains "." $first) (contains ":" $first) (eq $first "localhost")) -}}
{{- if not $hasHost }}{{ with ($img.registry | default .ctx.Values.global.imageRegistry) }}{{ $ref = printf "%s/%s" . $ref }}{{ end }}{{ end -}}
{{- with $img.digest }}{{ $ref = printf "%s@%s" $ref . }}{{ end -}}
image: {{ $ref | quote }}
imagePullPolicy: {{ $img.pullPolicy }}
{{- end }}

{{/*
The image pull secrets of a component: global.imagePullSecrets, then the
component's own. (dict "ctx" $ "values" .Values.delivery)
*/}}
{{- define "pacto-operator.imagePullSecrets.list" -}}
{{- concat (.ctx.Values.global.imagePullSecrets | default list) (.values.imagePullSecrets | default list) | uniq | toYaml }}
{{- end }}

{{/*
A pod template's metadata: the component's labels, its podLabels and
podAnnotations, and any annotations the chart sets itself, which win.
(dict "ctx" $ "values" .Values.delivery "labels" (include ...) "annotations" (dict ...))
*/}}
{{- define "pacto-operator.podMetadata" -}}
{{- with merge (dict) (.annotations | default dict) (.values.podAnnotations | default dict) }}
annotations:
  {{- toYaml . | nindent 2 }}
{{- end }}
labels:
  {{- .labels | nindent 2 }}
  {{- with .values.podLabels }}
  {{- toYaml . | nindent 2 }}
  {{- end }}
{{- end }}

{{/*
The head of a pod spec every chart workload shares: pull secrets,
ServiceAccount, the pod securityContext (the component's, or
global.podSecurityContext) and the grace period.
(dict "ctx" $ "values" .Values.delivery "serviceAccountName" "...")
*/}}
{{- define "pacto-operator.podSpec" -}}
{{- with include "pacto-operator.imagePullSecrets.list" . | fromYamlArray }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
serviceAccountName: {{ .serviceAccountName }}
securityContext:
  {{- toYaml (.values.podSecurityContext | default .ctx.Values.global.podSecurityContext) | nindent 2 }}
terminationGracePeriodSeconds: 10
{{- end }}

{{/*
A container's securityContext: the component's, or global.securityContext.
(dict "ctx" $ "values" .Values.delivery)
*/}}
{{- define "pacto-operator.securityContext" -}}
securityContext:
  {{- toYaml (.values.securityContext | default .ctx.Values.global.securityContext) | nindent 2 }}
{{- end }}

{{/*
The health and metrics ports every chart container serves.
*/}}
{{- define "pacto-operator.ports" -}}
ports:
  {{- if .metrics }}
  - name: metrics
    containerPort: {{ .metrics }}
    protocol: TCP
  {{- end }}
  {{- if .webhook }}
  - name: webhook
    containerPort: 9443
    protocol: TCP
  {{- end }}
  - name: health
    containerPort: 8081
    protocol: TCP
{{- end }}

{{/*
The liveness and readiness probes on the health port. A dict may set
readinessPeriod (default 10) and readinessTimeout. The liveness probe allows
5s per answer and restarts after 2 minutes of failures, so a busy node slows
the process down without getting it killed.
*/}}
{{- define "pacto-operator.probes" -}}
livenessProbe:
  httpGet:
    path: /healthz
    port: health
  initialDelaySeconds: 15
  periodSeconds: 20
  timeoutSeconds: 5
  failureThreshold: 6
readinessProbe:
  httpGet:
    path: /readyz
    port: health
  initialDelaySeconds: 5
  periodSeconds: {{ .readinessPeriod | default 10 }}
  {{- with .readinessTimeout }}
  timeoutSeconds: {{ . }}
  {{- end }}
{{- end }}

{{/*
A pod's scheduling: nodeSelector, affinity and tolerations from a component's
values.
*/}}
{{- define "pacto-operator.scheduling" -}}
{{- with .nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .affinity }}
affinity:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
The cluster's identity: the kube-system Namespace, whose UID names the
cluster in operations and records.
*/}}
{{/*
"true" when the promoter publishes the installation ladder: delivery.environments
is set and enabled. An absent key (an upgrade that reuses 6.x values) is off, so
it renders no new flag, rule or Role.
*/}}
{{- define "pacto-operator.delivery.environments" -}}
{{- $e := dig "environments" dict .Values.delivery -}}
{{- if and $e (dig "enabled" false $e) }}true{{ end -}}
{{- end }}

{{/*
The URL a cluster an environment offering produces dials this hub at:
hub.publicURL, else the first dashboard Ingress host over https, else empty.
*/}}
{{- define "pacto-operator.hubPublicURL" -}}
{{- $hub := .Values.hub | default dict }}
{{- if $hub.publicURL }}{{ $hub.publicURL }}
{{- else if and .Values.dashboard.ingress.enabled .Values.dashboard.ingress.hosts }}{{ printf "https://%s" (first .Values.dashboard.ingress.hosts).host }}
{{- end }}
{{- end -}}

{{/*
"true" when the promoter creates the namespaces of the installation ladder:
the ladder runs and delivery.environments.createNamespaces is set.
*/}}
{{- define "pacto-operator.delivery.createNamespaces" -}}
{{- if and (include "pacto-operator.delivery.environments" .) (dig "environments" "createNamespaces" false .Values.delivery) }}true{{ end -}}
{{- end }}

{{/*
"true" when the promoter creates the Flux objects and deployer identity of a
service no applier runs: the ladder runs under profile platform with Flux on.
*/}}
{{- define "pacto-operator.delivery.createAppliers" -}}
{{- if and (include "pacto-operator.delivery.environments" .) (include "pacto-operator.platform" .) (include "pacto-operator.delivery.flux" .) }}true{{ end -}}
{{- end }}

{{/*
"true" when the promoter provisions environments and binds the composition's
installer account in each environment's own namespace: it creates appliers
(profile platform with Flux, whose HelmReleases the compositions compose) and
delivery.environments.provision is on, outside scope namespace.
*/}}
{{- define "pacto-operator.delivery.provisionEnvironments" -}}
{{- if and (include "pacto-operator.delivery.createAppliers" .) (dig "environments" "provision" true .Values.delivery) (not (include "pacto-operator.hardened" .)) }}true{{ end -}}
{{- end }}

{{- define "pacto-operator.rbac.clusterIdentityRule" -}}
- apiGroups: [""]
  resources: [namespaces]
  resourceNames: [kube-system]
  verbs: [get]
{{- end }}

{{/*
The namespaces the controller and the managed dashboard watch, as a YAML list:
controller.watchNamespaces with the deprecated controller.watchNamespace merged
in, empties dropped, sorted. The default list guards keep a --reuse-values
upgrade from a release without the key rendering. Empty means cluster-wide.
*/}}
{{- define "pacto-operator.watchNamespaces" -}}
{{- $list := concat (default list .Values.controller.watchNamespaces) (list .Values.controller.watchNamespace) | compact | uniq | sortAlpha }}
{{- range $list }}
{{- if eq . $.Values.nodeAgent.namespace }}
{{- fail (printf "controller.watchNamespaces must not hold the node agent namespace %s: the operator already holds its own rules there" .) }}
{{- end }}
{{- if eq . "pacto-environments" }}
{{- fail "controller.watchNamespaces must not hold pacto-environments: the organization's member recorder key and Evidence Server trust live there, and a watch Role reads Secrets" }}
{{- end }}
{{- if hasPrefix "pacto-env-" . }}
{{- fail (printf "controller.watchNamespaces must not hold an environment's namespace %s: that environment cluster's admin kubeconfig lives there, and a watch Role reads Secrets" .) }}
{{- end }}
{{- end }}
{{- toYaml $list }}
{{- end }}

{{/*
Every repository prefix a Pacto component may push under, as a YAML list: the
installation repositories <registry>/pacto-targets, pacto-index and
pacto-inferred when registry is set, then, with delivery on, the recorder's
streams and approvals repositories and the promoter's stats repository, as
set (an explicit delivery value may name any repository).
*/}}
{{- define "pacto-operator.pushPrefixes" -}}
{{- $out := list }}
{{- with .Values.registry }}
{{- range list "pacto-targets" "pacto-index" "pacto-inferred" }}
{{- $out = append $out (printf "%s/%s" $.Values.registry .) }}
{{- end }}
{{- end }}
{{- if include "pacto-operator.deliveryEnabled" . }}
{{- if include "pacto-operator.recorderEnabled" . }}
{{- with include "pacto-operator.delivery.streamsRepository" . }}
{{- $out = append $out . }}
{{- $out = append $out (include "pacto-operator.delivery.approvalsRepository" $) }}
{{- end }}
{{- end }}
{{- with .Values.delivery.stats.repository }}
{{- $out = append $out . }}
{{- end }}
{{- end }}
{{- toYaml (uniq $out) }}
{{- end }}

{{/*
The Evidence Server's subject ledgers, <prefix>pacto-evidence per subject
prefix: the only repositories it tags, with evidence.registry.credentialsSecret.
NOTES names them. They stay out of pushPrefixes, which feeds the operator's own
keychains and the capped Installation row.
*/}}
{{- define "pacto-operator.evidenceLedgers" -}}
{{- $out := list }}
{{- range include "pacto-operator.evidenceSubjectPrefixes" . | fromYamlArray }}
{{- $out = append $out (printf "%spacto-evidence" (trimPrefix "oci://" .)) }}
{{- end }}
{{- toYaml $out }}
{{- end }}

{{/*
The cloud that owns a registry host, the same host predicates pkg/oci puts in
front of its cloud sources: google (*.pkg.dev, gcr.io, *.gcr.io), aws (ECR and
public.ecr.aws), azure (*.azurecr.io, .cn, .us), else empty.
*/}}
{{- define "pacto-operator.registryHostCloud" -}}
{{- $h := lower . }}
{{- if regexMatch `^(([a-z0-9-]+\.)+pkg\.dev|([a-z0-9-]+\.)*gcr\.io)$` $h }}google
{{- else if regexMatch `^([0-9]{12}\.dkr\.ecr(-fips)?\.[a-z0-9-]+\.amazonaws\.com(\.cn)?|public\.ecr\.aws)$` $h }}aws
{{- else if regexMatch `^([a-z0-9-]+\.)+azurecr\.(io|cn|us)$` $h }}azure
{{- end }}
{{- end }}

{{/*
The workload identity bound to the operator ServiceAccount, <cloud>=<value>,
from the first of the EKS IRSA, GKE and Azure workload identity annotations;
empty with none. The operator reads the cloud inventory with it only when
controller.cloudInventory names that cloud.
*/}}
{{- define "pacto-operator.workloadIdentity" -}}
{{- $ann := .Values.serviceAccount.annotations | default dict }}
{{- $found := list }}
{{- range $pair := list (list "aws" "eks.amazonaws.com/role-arn") (list "gcp" "iam.gke.io/gcp-service-account") (list "azure" "azure.workload.identity/client-id") }}
{{- with get $ann (index $pair 1) }}{{ $found = append $found (printf "%s=%v" (index $pair 0) .) }}{{ end }}
{{- end }}
{{- if $found }}{{ first $found }}{{ end }}
{{- end }}

{{/*
The NOTES line that says which credential reaches the installation registry,
in order: registryPullSecret; the operator ServiceAccount annotation of the
cloud that owns the registry host (an annotation for another cloud does not
count); on upgrade, a detected cloud that owns the host; else none. Takes a
dict: root, detected (the decoded detection, possibly empty) and pushed (the
detection holds a last push result).
*/}}
{{- define "pacto-operator.registryCredential" -}}
{{- $root := .root }}
{{- $host := index (splitList "/" $root.Values.registry) 0 }}
{{- $cloud := include "pacto-operator.registryHostCloud" $host }}
{{- $keys := dict "google" "iam.gke.io/gcp-service-account" "aws" "eks.amazonaws.com/role-arn" "azure" "azure.workload.identity/client-id" }}
{{- $names := dict "google" "GKE workload identity" "aws" "EKS IRSA" "azure" "Azure workload identity" }}
{{- $clouds := dict "GKE" "google" "GCE" "google" "EKS" "aws" "AWS" "aws" "AKS" "azure" "Azure" "azure" }}
{{- $id := "" }}
{{- if $cloud }}{{ $id = get ($root.Values.serviceAccount.annotations | default dict) (get $keys $cloud) | toString }}{{ end }}
{{- $seen := "" }}
{{- $entries := get .detected "entries" | default list }}
{{- if kindIs "slice" $entries }}{{ else }}{{ $entries = list }}{{ end }}
{{- range $entries }}
{{- if and $cloud (kindIs "map" .) (eq (toString (get . "kind")) "cloud") (eq (get $clouds (toString (get . "value"))) $cloud) }}{{ $seen = toString (get . "value") }}{{ end }}
{{- end }}
{{- if $root.Values.registryPullSecret -}}
Pulls: Secret {{ $root.Values.registryPullSecret }} (registryPullSecret).{{ if not .pushed }} Pushes: unconfirmed until the first snapshot push.{{ end }}
{{- else if $id -}}
Pulls and pushes: {{ get $names $cloud }}{{ if ne $cloud "azure" }} ({{ $id }}){{ end }}. No Secret needed.
{{- else if $seen -}}
Pulls and pushes: {{ $seen }} workload identity once ServiceAccount {{ $root.Release.Namespace }}/{{ include "pacto-operator.serviceAccountName" $root }} is bound to an identity with registry access{{ if eq $cloud "aws" }} (EKS Pod Identity needs no annotation){{ end }}.
{{- else -}}
No credential found for {{ $host }}: set registryPullSecret, or the registry must allow anonymous pull and push.
{{- end }}
{{- end }}

{{/*
The recorder's streams repository: delivery.recorder.streamsRepository, else
<registry>/pacto-streams when registry is set, else empty.
*/}}
{{- define "pacto-operator.delivery.streamsRepository" -}}
{{- .Values.delivery.recorder.streamsRepository | default (ternary (printf "%s/pacto-streams" .Values.registry) "" (not (empty .Values.registry))) }}
{{- end }}

{{/*
The repository a person's client pushes signed approvals to:
delivery.recorder.approvalsRepository, else <streams repository>-approvals.
*/}}
{{- define "pacto-operator.delivery.approvalsRepository" -}}
{{- .Values.delivery.recorder.approvalsRepository | default (printf "%s-approvals" (include "pacto-operator.delivery.streamsRepository" .)) }}
{{- end }}

{{/*
The Secrets granted by name, as a YAML list of {namespace, name}, from
controller.secretGrants and registryPullSecret (both namespace/name).
*/}}
{{- define "pacto-operator.secretGrants" -}}
{{- $out := list }}
{{- range concat (default list .Values.controller.secretGrants) (compact (list .Values.registryPullSecret)) | uniq }}
{{- $parts := splitList "/" . }}
{{- $out = append $out (dict "namespace" (index $parts 0) "name" (index $parts 1)) }}
{{- end }}
{{- toYaml $out }}
{{- end }}

{{/*
The namespace the managed dashboard reads delivery objects in, or nothing:
dashboard.delivery.namespace, else delivery.namespace when delivery is on.
*/}}
{{- define "pacto-operator.dashboardDeliveryNamespace" -}}
{{- with .Values.dashboard.delivery }}
{{- .namespace | default (ternary $.Values.delivery.namespace "" (not (empty (include "pacto-operator.deliveryEnabled" $)))) }}
{{- end }}
{{- end }}

{{/*
Token sign-in, unless dashboard.auth.tokenSignIn.enabled is explicitly false.
The key is newer than every earlier release, so an upgrade that reuses their
values never carries it and signs people in. The deprecated key it replaces is
ignored: a reused release holds it as false.
*/}}
{{- define "pacto-operator.dashboardTokenSignIn" -}}
{{- if ne (toString (((.Values.dashboard.auth | default dict).tokenSignIn | default dict).enabled)) "false" }}true{{ end }}
{{- end }}

{{/*
The names the dashboard is reached on through the chart's Ingress hosts and
HTTPRoute hostnames, comma-separated: an anonymous dashboard answers only on
those, loopback, IP addresses and cluster-internal names, so a page that
rebinds its own name to the dashboard reads nothing.
*/}}
{{- define "pacto-operator.dashboardHosts" -}}
{{- $d := .Values.dashboard }}
{{- $ingress := $d.ingress | default dict }}
{{- $route := $d.httpRoute | default dict }}
{{- $hosts := list }}
{{- if $ingress.enabled }}{{ range $ingress.hosts }}{{ with .host }}{{ $hosts = append $hosts . }}{{ end }}{{ end }}{{ end }}
{{- if $route.enabled }}{{ range $route.hostnames }}{{ $hosts = append $hosts . }}{{ end }}{{ end }}
{{- join "," (uniq $hosts) }}
{{- end }}

{{/*
Anonymous access: only with allowAnonymous explicitly true, token sign-in off
and no issuer. NOTES.txt reads the same rule for its warning.
*/}}
{{- define "pacto-operator.dashboardAnonymous" -}}
{{- $auth := .Values.dashboard.auth | default dict }}
{{- if and (eq (toString $auth.allowAnonymous) "true") (not (include "pacto-operator.dashboardTokenSignIn" .)) (not ($auth.oidc | default dict).issuerURL) }}true{{ end }}
{{- end }}

{{/*
The dashboard's /mcp URL as agents reach it, or nothing: dashboard.mcp.url,
else the first Ingress host (https with Ingress TLS), else the first HTTPRoute
hostname (https). Without one the dashboard answers from the request's origin.
*/}}
{{- define "pacto-operator.dashboardMCPURL" -}}
{{- $d := .Values.dashboard }}
{{- $ingress := $d.ingress | default dict }}
{{- $route := $d.httpRoute | default dict }}
{{- if ($d.mcp | default dict).url }}
{{- ($d.mcp | default dict).url }}
{{- else if and $ingress.enabled $ingress.hosts (first $ingress.hosts).host }}
{{- printf "%s://%s/mcp" (ternary "https" "http" (not (empty $ingress.tls))) (first $ingress.hosts).host }}
{{- else if and $route.enabled $route.hostnames }}
{{- printf "https://%s/mcp" (first $route.hostnames) }}
{{- end }}
{{- end }}

{{/*
MCP at /mcp on the managed dashboard: on unless dashboard.mcp.enabled is
explicitly false (an upgrade that reuses earlier values turns it on), with a
usable sign-in (token sign-in, or an issuer with dashboard.mcp.exchangeAudience
and a URL) and never anonymous. Off with the managed dashboard under hardened.
The operator applies the same sign-in rule.
*/}}
{{- define "pacto-operator.dashboardMCP" -}}
{{- $mcp := .Values.dashboard.mcp | default dict }}
{{- $issuer := ((.Values.dashboard.auth | default dict).oidc | default dict).issuerURL }}
{{- $usable := or (include "pacto-operator.dashboardTokenSignIn" .) (and $issuer $mcp.exchangeAudience (include "pacto-operator.dashboardMCPURL" .)) }}
{{- if and (include "pacto-operator.dashboardEnabled" .) (ne (toString $mcp.enabled) "false") $usable (not (include "pacto-operator.dashboardAnonymous" .)) }}true{{ end }}
{{- end }}

{{/*
The profile names as written, a sorted YAML list of distinct names. profile may
be nil (a --reuse-values upgrade from a release without the key), "", a name, a
comma string or a list; profileChecks refuses all but one level and spells the
old names (default, hardened, idp) anew.
*/}}
{{- define "pacto-operator.profiles" -}}
{{- $raw := .Values.profile }}
{{- $names := ternary $raw (splitList "," (toString (default "" $raw))) (kindIs "slice" $raw) }}
{{- $out := list }}
{{- range $names }}
{{- $n := trim (toString .) }}
{{- if $n }}
{{- $out = append $out $n }}
{{- end }}
{{- end }}
{{- toYaml ($out | uniq | sortAlpha) }}
{{- end }}

{{/*
The write level: observe, govern (the default) or platform.
*/}}
{{- define "pacto-operator.level" -}}
{{- first (append (include "pacto-operator.profiles" . | fromYamlArray) "govern") }}
{{- end }}

{{/*
Whether the scope is namespace (named hardened, the profile it replaced), or
the level platform. namespace wins where they disagree.
*/}}
{{- define "pacto-operator.hardened" -}}
{{- if eq (toString .Values.scope) "namespace" }}true{{ end }}
{{- end }}
{{- define "pacto-operator.platform" -}}
{{- if eq (include "pacto-operator.level" .) "platform" }}true{{ end }}
{{- end }}

{{/*
Whether the level is observe: read-only, so every rule that writes outside the
release namespace is left out. Named profileObserve because $observe in
clusterrole.yaml is the namespace auto-observe feature.
*/}}
{{/*
Whether the operator imports the starter catalog on install: starterCatalog.import
with a registry to copy it into, never under profile observe, which writes
nothing to the registry beyond its own records.
*/}}
{{- define "pacto-operator.starterImport" -}}
{{- if and (dig "import" true (.Values.starterCatalog | default dict)) .Values.registry (not (include "pacto-operator.profileObserve" .)) }}true{{ end }}
{{- end }}

{{- define "pacto-operator.profileObserve" -}}
{{- if eq (include "pacto-operator.level" .) "observe" }}true{{ end }}
{{- end }}

{{/*
The installation's lists (platform.allowed) as the --allowed-* flags the operator
and the promoter take: all of them under profile platform, an empty one allowing
nothing; none elsewhere, so nothing is checked against a list nobody set.
*/}}
{{- define "pacto-operator.allowedArgs" -}}
{{- if include "pacto-operator.platform" . }}
{{- $a := dig "allowed" dict (.Values.platform | default dict) }}
- --allowed-domains={{ join "," ($a.domains | default list) }}
- --allowed-issuers={{ join "," ($a.issuers | default list) }}
- --allowed-identity-providers={{ $names := list }}{{ range ($a.identityProviders | default list) }}{{ $names = append $names .name }}{{ end }}{{ join "," $names }}
- --allowed-models={{ join "," ($a.models | default list) }}
- --allowed-storage-locations={{ join "," ($a.storageLocations | default list) }}
{{- end }}
{{- end }}

{{/*
The ProviderConfigs the operator reads to check environment targets
(platform.environments) as --provider-config-resources and
--allow-static-credentials: under profile platform only, each when its list is set.
*/}}
{{- define "pacto-operator.providerConfigArgs" -}}
{{- if include "pacto-operator.platform" . }}
{{- $e := dig "environments" dict (.Values.platform | default dict) }}
{{- with $e.providerConfigResources }}
- --provider-config-resources={{ $rs := list }}{{ range . }}{{ $rs = append $rs (printf "%s/%s" .group .resource) }}{{ end }}{{ join "," $rs }}
{{- end }}
{{- with $e.allowStaticCredentials }}
- --allow-static-credentials={{ join "," . }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The managed dashboard: dashboard.enabled, off under hardened. Every template
reads it here.
*/}}
{{- define "pacto-operator.dashboardEnabled" -}}
{{- if and .Values.dashboard.enabled (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{/*
The Evidence Server the chart manages: evidence.enabled, or profile platform, where
the operator runs it only while the registry serves OCI Referrers and the
trust Secret holds a public key (--evidence-server-auto).
*/}}
{{- define "pacto-operator.evidenceManaged" -}}
{{- if or .Values.evidence.enabled (include "pacto-operator.platform" .) }}true{{ end }}
{{- end }}

{{/*
The Crossplane provider adapter the operator runs by itself
(--crossplane-adapter-auto): profile platform, crossplane.adapter.enabled (a
missing key reads as true) and the delivery recorder on, never under
hardened. The operator still runs it only while Crossplane is served and the
Evidence Server runs.
*/}}
{{- define "pacto-operator.crossplaneAdapter" -}}
{{- if and (include "pacto-operator.platform" .) (not (include "pacto-operator.hardened" .)) (dig "adapter" "enabled" true (.Values.crossplane | default dict)) (include "pacto-operator.recorderEnabled" .) }}true{{ end }}
{{- end }}

{{/*
The producer installer (KB-S5-2): profile platform (the platform level), the
registry set and producers.installer.enabled (a missing key reads as true),
never under hardened. The operator still runs it only while Crossplane's
package API is served.
*/}}
{{- define "pacto-operator.producerInstaller" -}}
{{- if and (include "pacto-operator.platform" .) (not (include "pacto-operator.hardened" .)) .Values.registry (dig "installer" "enabled" true (.Values.producers | default dict)) }}true{{ end }}
{{- end }}

{{/*
The producer installer's ServiceAccount (release namespace): the only
identity that may write Crossplane packages and compositions.
*/}}
{{- define "pacto-operator.producerInstaller.serviceAccountName" -}}
{{- include "pacto-operator.fullname" . }}-producer-installer
{{- end }}

{{/*
The adapter's ServiceAccount (release namespace). The namespace guard exempts
it and asks the apiserver what it may create.
*/}}
{{- define "pacto-operator.crossplaneAdapter.serviceAccountName" -}}
{{- include "pacto-operator.fullname" . }}-crossplane-adapter
{{- end }}

{{/*
The ConfigMap the delivery recorder publishes its identity in, as
<delivery namespace>/<delivery fullname>-recorder-identity (<recorder>-trust is the chart's delivery.recorder.trust ConfigMap).
*/}}
{{- define "pacto-operator.crossplaneAdapter.recorderTrust" -}}
{{- printf "%s/%s-recorder-identity" (include "pacto-operator.delivery.namespace" .) (include "pacto-operator.delivery.fullname" .) }}
{{- end }}

{{/*
The Evidence Server the operator turns on by itself: managed under profile
platform without evidence.enabled (--evidence-server-auto).
*/}}
{{- define "pacto-operator.evidenceAuto" -}}
{{- if and (include "pacto-operator.evidenceManaged" .) (not .Values.evidence.enabled) }}true{{ end }}
{{- end }}

{{/*
The Evidence Server's trust Secret: evidence.trust.existingSecret, else
<fullname>-evidence-trust. Pacto never creates it or a key.
*/}}
{{- define "pacto-operator.evidenceTrustSecret" -}}
{{- .Values.evidence.trust.existingSecret | default (printf "%s-evidence-trust" (include "pacto-operator.fullname" .)) }}
{{- end }}

{{/*
The subject prefix profile platform defaults to: oci://<registry>/, only under
--evidence-server-auto with neither subjects nor subjectPrefixes set, and only
when registry has a path segment. A bare host would scope evidence to every
repository on it, a scope no person chose, so it gets none and the operator's
evidence row asks for evidence.registry.subjectPrefixes. The values schema
refuses a trailing slash on registry, so the prefix never renders "//".
*/}}
{{- define "pacto-operator.evidenceDefaultPrefix" -}}
{{- $registry := toString (default "" .Values.registry) }}
{{- if and (include "pacto-operator.evidenceAuto" .) (not .Values.evidence.registry.subjects) (not .Values.evidence.registry.subjectPrefixes) (contains "/" $registry) }}
{{- printf "oci://%s/" $registry }}
{{- end }}
{{- end }}

{{/*
The subject prefixes the Evidence Server renders with, as a YAML list:
evidence.registry.subjectPrefixes, else the platform default.
*/}}
{{- define "pacto-operator.evidenceSubjectPrefixes" -}}
{{- $out := list }}
{{- if include "pacto-operator.evidenceManaged" . }}
{{- $out = .Values.evidence.registry.subjectPrefixes | default list }}
{{- with include "pacto-operator.evidenceDefaultPrefix" . }}
{{- $out = list . }}
{{- end }}
{{- end }}
{{- toYaml $out }}
{{- end }}

{{/*
The first recorder check its values fail, as "<state>: <message>", or nothing:
no-streams (no streams repository), no-signer (no signing method),
signer-incomplete (more than one signing method, incomplete keyless, an
Ed25519 key the operator may read, or a ServiceAccount the recorder shares).
recorder.yaml fails on the message when delivery.recorder.enabled is true;
under profile platform an unset value turns the recorder on only when this is empty.
*/}}
{{- define "pacto-operator.recorderCheck" -}}
{{- $r := .Values.delivery.recorder }}
{{- $signers := 0 }}
{{- if $r.signing.ed25519.secretName }}{{ $signers = add1 $signers }}{{ end }}
{{- if $r.signing.kms }}{{ $signers = add1 $signers }}{{ end }}
{{- if $r.signing.keyless.enabled }}{{ $signers = add1 $signers }}{{ end }}
{{- $k := $r.signing.keyless }}
{{- $one := "configure exactly one of delivery.recorder.signing.ed25519.secretName, delivery.recorder.signing.kms or delivery.recorder.signing.keyless" }}
{{- if not (include "pacto-operator.delivery.streamsRepository" .) }}
{{- print "no-streams: the recorder needs a streams repository: set registry or delivery.recorder.streamsRepository" }}
{{- else if eq (int $signers) 0 }}
{{- printf "no-signer: %s" $one }}
{{- else if gt (int $signers) 1 }}
{{- printf "signer-incomplete: %s" $one }}
{{- else if and $k.enabled (or (not $k.identity) (not $k.issuer) (not $k.fulcioURL) (not $k.timestampURL) (not $k.trustedRoot)) }}
{{- print "signer-incomplete: delivery.recorder.signing.keyless needs identity, issuer, fulcioURL, timestampURL and trustedRoot" }}
{{- else if and $r.signing.ed25519.secretName (not $r.signing.allowOperatorReadableKey) (include "pacto-operator.delivery.operatorReadsKey" .) }}
{{- printf "signer-incomplete: delivery.recorder.signing.ed25519.secretName puts the signing key in a Secret the operator may read (%s), so the recorder would not be the key's only holder. Use kms or keyless signing, or set delivery.recorder.signing.allowOperatorReadableKey=true to accept that (for kind and tests)" (include "pacto-operator.delivery.operatorReadsKey" .) }}
{{- else if eq (include "pacto-operator.delivery.recorderServiceAccountName" .) (include "pacto-operator.delivery.serviceAccountName" .) }}
{{- print "signer-incomplete: the recorder and the promoter resolve to the same ServiceAccount, so the promoter could sign and write records itself: give delivery.recorder.serviceAccount and delivery.serviceAccount different names" }}
{{- else if and (eq .Values.delivery.namespace .Release.Namespace) (eq (include "pacto-operator.delivery.recorderServiceAccountName" .) (include "pacto-operator.serviceAccountName" .)) }}
{{- print "signer-incomplete: the recorder resolves to the operator's own ServiceAccount, so the operator could sign and write records: give delivery.recorder.serviceAccount another name" }}
{{- end }}
{{- end }}

{{/*
Whether the recorder renders: delivery renders and delivery.recorder.enabled
is true, or it is unset (null) under profile platform and every recorder check
passes. An explicit false keeps it off under every profile. Every template
reads it here.
*/}}
{{- define "pacto-operator.recorderEnabled" -}}
{{- $enabled := .Values.delivery.recorder.enabled }}
{{- if include "pacto-operator.deliveryEnabled" . }}
{{- if or (eq (toString $enabled) "true") (and (kindIs "invalid" $enabled) (include "pacto-operator.platform" .) (not (include "pacto-operator.recorderCheck" .))) }}true{{ end }}
{{- end }}
{{- end }}

{{/*
What the chart decided about the delivery recorder under profile platform, the
operator's --idp-recorder: on, off (delivery.recorder.enabled is false),
delivery-off where delivery does not render, else the failed check's state.
*/}}
{{- define "pacto-operator.recorderState" -}}
{{- if not (include "pacto-operator.deliveryEnabled" .) }}delivery-off
{{- else if include "pacto-operator.recorderEnabled" . }}on
{{- else if eq (toString .Values.delivery.recorder.enabled) "false" }}off
{{- else }}{{ include "pacto-operator.recorderCheck" . | splitList ":" | first }}
{{- end }}
{{- end }}

{{/*
Whether profile platform turned the recorder on: it renders and
delivery.recorder.enabled is unset (null), not set to true by a person.
*/}}
{{- define "pacto-operator.recorderDefaulted" -}}
{{- if and (include "pacto-operator.recorderEnabled" .) (kindIs "invalid" .Values.delivery.recorder.enabled) }}true{{ end }}
{{- end }}

{{/*
Pacto delivery: delivery.enabled or profile platform, off under hardened and
observe. Every template reads it here.
*/}}
{{- define "pacto-operator.deliveryEnabled" -}}
{{- if and (or .Values.delivery.enabled (include "pacto-operator.platform" .)) (not (include "pacto-operator.hardened" .)) (not (include "pacto-operator.profileObserve" .)) }}true{{ end }}
{{- end }}

{{/*
The profile's refusals, included once from deployment.yaml so a render fails
before anything is applied. hardened turns the managed dashboard off silently
(Helm cannot tell an explicit dashboard.enabled from the default) and refuses
every value whose default is off that would add cluster-scoped privilege.
The schema refuses an unknown name and the top-level idp key first: those
fails back up --skip-schema-validation. It lets the old platform name, profile platform,
through so the fail here names platform.
*/}}
{{- define "pacto-operator.profileChecks" -}}
{{- $profiles := include "pacto-operator.profiles" . | fromYamlArray }}
{{- if has "idp" $profiles }}{{ fail "profile idp is now platform: set profile: platform (MIGRATION.md)" }}{{ end }}
{{- if has "default" $profiles }}{{ fail "profile default is now govern: set profile: govern (MIGRATION.md)" }}{{ end }}
{{- if has "hardened" $profiles }}{{ fail "profile hardened is now scope: namespace: set scope: namespace and profile to one level, observe, govern or platform (MIGRATION.md)" }}{{ end }}
{{- if .Values.idp }}{{ fail "the idp values moved to platform: rename the top-level idp key to platform (MIGRATION.md)" }}{{ end }}
{{- range $profiles }}
{{- if not (has . (list "observe" "govern" "platform")) }}{{ fail (printf "profile takes observe, govern or platform: got %s" .) }}{{ end }}
{{- end }}
{{- if gt (len $profiles) 1 }}{{ fail (printf "profile is one level, observe, govern or platform: got %s" (join "," $profiles)) }}{{ end }}
{{- if include "pacto-operator.profileObserve" . }}
{{- $dex := .Values.dex | default dict }}
{{- $dexRBAC := $dex.rbac | default dict }}
{{- $why := "profile observe writes nothing outside its namespace: set %s=false" }}
{{- if (.Values.delivery | default dict).enabled }}{{ fail (printf $why "delivery.enabled") }}{{ end }}
{{- if .Values.nodeAgent.enabled }}{{ fail (printf $why "nodeAgent.enabled") }}{{ end }}
{{- if dig "environments" "createNamespaces" false (.Values.delivery | default dict) }}{{ fail (printf $why "delivery.environments.createNamespaces") }}{{ end }}
{{- if dig "flux" "install" false (.Values.platform | default dict) }}{{ fail (printf $why "platform.flux.install") }}{{ end }}
{{- if dig "crossplane" "install" false (.Values.platform | default dict) }}{{ fail (printf $why "platform.crossplane.install") }}{{ end }}
{{- if and $dex.enabled (ne (toString $dexRBAC.create) "false") (ne (toString $dexRBAC.createClusterScoped) "false") }}{{ fail (printf $why "dex.rbac.createClusterScoped") }}{{ end }}
{{- if dig "flux" "gate" false (.Values.adoption | default dict) }}{{ fail (printf $why "adoption.flux.gate") }}{{ end }}
{{- end }}
{{- if include "pacto-operator.hardened" . }}
{{- $dex := .Values.dex | default dict }}
{{- $dexRBAC := $dex.rbac | default dict }}
{{- if not (include "pacto-operator.watchNamespaces" . | fromYamlArray) }}{{ fail "scope namespace needs controller.watchNamespaces" }}{{ end }}
{{- if .Values.nodeAgent.enabled }}{{ fail "scope namespace runs no node agent: it needs a privileged namespace and cluster-wide reads; set nodeAgent.enabled=false" }}{{ end }}
{{- if eq (toString (.Values.dashboard.auth | default dict).allowAnonymous) "true" }}{{ fail "scope namespace refuses dashboard.auth.allowAnonymous" }}{{ end }}
{{- if (.Values.delivery | default dict).enabled }}{{ fail "scope namespace renders no ClusterRole and Pacto delivery needs cluster-wide roles: set delivery.enabled=false or leave scope namespace" }}{{ end }}
{{- if dig "environments" "createNamespaces" false (.Values.delivery | default dict) }}{{ fail "scope namespace creates no namespace: leave delivery.environments.createNamespaces false" }}{{ end }}
{{- if dig "flux" "gate" false (.Values.adoption | default dict) }}{{ fail "scope namespace renders no ClusterRole and the Flux gate patches declared objects cluster-wide: leave adoption.flux.gate false" }}{{ end }}
{{- if and $dex.enabled (ne (toString $dexRBAC.create) "false") (ne (toString $dexRBAC.createClusterScoped) "false") }}{{ fail "scope namespace renders no ClusterRole: set dex.rbac.createClusterScoped=false or dex.enabled=false" }}{{ end }}
{{- end }}
{{- $allowed := dig "allowed" dict (.Values.platform | default dict) }}
{{- if and (or $allowed.domains $allowed.issuers $allowed.identityProviders $allowed.models $allowed.storageLocations) (not (include "pacto-operator.platform" .)) }}{{ fail "platform.allowed needs profile platform" }}{{ end }}
{{- $envs := dig "environments" dict (.Values.platform | default dict) }}
{{- if and (or $envs.providerConfigResources $envs.allowStaticCredentials $envs.unattendedTargets) (not (include "pacto-operator.platform" .)) }}{{ fail "platform.environments needs profile platform" }}{{ end }}
{{- /* One loop refuses every platform.<product>.install the same way: under
scope namespace, outside profile platform, with no Flux to install it
through (all but Flux and Crossplane, which the chart renders itself) and
beside a copy already installed (named, but for Flux and Crossplane, whose
messages predate the name). */}}
{{- range $p := list (list "certManager" "cert-manager" true) (list "crossplane" "Crossplane" false) (list "externalDNS" "external-dns" true) (list "flux" "Flux" false) (list "gateway" "Envoy Gateway" true) }}
{{- $key := index $p 0 }}
{{- $product := index $p 1 }}
{{- $viaFlux := index $p 2 }}
{{- if dig $key "install" false ($.Values.platform | default dict) }}
{{- if include "pacto-operator.hardened" $ }}{{ fail (printf "scope namespace renders no ClusterRole: leave platform.%s.install false" $key) }}{{ end }}
{{- if not (include "pacto-operator.platform" $) }}{{ fail (printf "platform.%s.install needs profile platform" $key) }}{{ end }}
{{- if and $viaFlux (not (or (include "pacto-operator.idpFlux" $) ($.Capabilities.APIVersions.Has "helm.toolkit.fluxcd.io/v2"))) }}{{ fail (printf "platform.%s.install installs %s through Flux: set platform.flux.install=true or install Flux first" $key $product) }}{{ end }}
{{- with include (printf "pacto-operator.%sForeign" $key) $ }}
{{- if $viaFlux }}{{ fail (printf "%s is already installed (%s): leave platform.%s.install false" $product . $key) }}{{ end }}
{{- fail (printf "%s is already installed: leave platform.%s.install false" $product $key) }}
{{- end }}
{{- end }}
{{- end }}
{{- $dns := dig "externalDNS" dict (.Values.platform | default dict) }}
{{- if $dns.credentialsSecret }}{{ fail "static DNS credentials (platform.externalDNS.credentialsSecret) are refused under profile platform: grant the zone through platform.externalDNS.serviceAccountAnnotations" }}{{ end }}
{{- range $e := $dns.env | default list }}
{{- with dig "valueFrom" "secretKeyRef" "name" "" $e }}{{ fail (printf "static DNS credentials (platform.externalDNS.env %s reads the Secret %s) are refused under profile platform: grant the zone through platform.externalDNS.serviceAccountAnnotations" $e.name .) }}{{ end }}
{{- end }}
{{- range $a := $dns.extraArgs | default list }}
{{- if regexMatch "^--?(provider|source|domain-filter|regex-domain-filter|policy|registry|txt-owner-id)(=|$)" $a }}{{ fail (printf "platform.externalDNS.extraArgs %s: the chart sets that flag (provider, sources, platform.allowed.domains and ownerID)" $a) }}{{ end }}
{{- end }}
{{- if and (or $dns.env $dns.extraArgs) (not $dns.install) }}{{ fail "platform.externalDNS.env and extraArgs configure the external-dns platform.externalDNS.install installs: set it" }}{{ end }}
{{- $gw := dig "gateway" dict (.Values.platform | default dict) }}
{{- if and (or $gw.rateLimit $gw.extensionManager $gw.extensionApis) (not $gw.install) }}{{ fail "platform.gateway.rateLimit, extensionManager and extensionApis configure the Envoy Gateway platform.gateway.install installs: set it" }}{{ end }}
{{- if $dns.install }}
{{- if not $dns.provider }}{{ fail "platform.externalDNS.install needs platform.externalDNS.provider" }}{{ end }}
{{- if not $allowed.domains }}{{ fail "platform.externalDNS.install needs platform.allowed.domains: external-dns manages records only under them" }}{{ end }}
{{- end }}
{{- end }}

{{/*
Whether this render talks to a cluster: kube-system, which every cluster has,
is found. The release namespace is no probe: helm install --create-namespace
renders before it creates it. Under helm template, a client dry-run or Argo
CD, lookup returns nothing, so a refusal that needs cluster state is skipped
there.
*/}}
{{- define "pacto-operator.liveRender" -}}
{{- if lookup "v1" "Namespace" "" "kube-system" }}true{{ end }}
{{- end }}

{{/*
On a live render, the name of a Deployment labelled
app.kubernetes.io/name=crossplane, in any namespace, that this release and
namespace do not own (another release or a hand install); empty otherwise.
CRDs outlive Crossplane, so only a running Deployment counts.
*/}}
{{- define "pacto-operator.crossplaneForeign" -}}
{{- if include "pacto-operator.liveRender" . }}
{{- $foreign := list }}
{{- range (lookup "apps/v1" "Deployment" "" "").items }}
{{- $meta := .metadata | default dict }}
{{- $annotations := $meta.annotations | default dict }}
{{- if and (eq (dig "labels" "app.kubernetes.io/name" "" $meta) "crossplane") (not (and (eq (index $annotations "meta.helm.sh/release-name" | default "") $.Release.Name) (eq (index $annotations "meta.helm.sh/release-namespace" | default "") $.Release.Namespace))) }}
{{- $foreign = append $foreign $meta.name }}
{{- end }}
{{- end }}
{{- with $foreign }}{{ first . }}{{ end }}
{{- end }}
{{- end }}

{{/*
Envoy Gateway and cert-manager under platform.gateway.install and
platform.certManager.install: profile platform, not hardened. The operator applies
their Flux objects (the chart cannot render a Flux object in the release that
installs the Flux CRDs); profileChecks refuses the other combinations.
*/}}
{{- define "pacto-operator.idpGateway" -}}
{{- if and (dig "gateway" "install" false (.Values.platform | default dict)) (include "pacto-operator.platform" .) (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{- define "pacto-operator.idpCertManager" -}}
{{- if and (dig "certManager" "install" false (.Values.platform | default dict)) (include "pacto-operator.platform" .) (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{- define "pacto-operator.idpExternalDNS" -}}
{{- if and (dig "externalDNS" "install" false (.Values.platform | default dict)) (include "pacto-operator.platform" .) (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{/*
The external-dns chart values, as JSON: Gateway API routes and DNSEndpoints
as sources, only the allowed domains, records removed with their source and
owned by ownerID (the fullname by default) in the TXT registry, and the
ServiceAccount's federated identity, then the provider settings (env and extraArgs).
*/}}
{{- define "pacto-operator.externalDNSValues" -}}
{{- $d := .Values.platform.externalDNS }}
{{- $v := dict "provider" (dict "name" $d.provider) "sources" (list "gateway-httproute" "crd") "domainFilters" .Values.platform.allowed.domains "policy" "sync" "registry" "txt" "txtOwnerId" ($d.ownerID | default (include "pacto-operator.fullname" .)) }}
{{- with $d.serviceAccountAnnotations }}{{ $_ := set $v "serviceAccount" (dict "annotations" .) }}{{ end }}
{{- with $d.env }}{{ $_ := set $v "env" . }}{{ end }}
{{- with $d.extraArgs }}{{ $_ := set $v "extraArgs" . }}{{ end }}
{{- toJson $v }}
{{- end }}

{{/*
The Envoy Gateway chart values, as JSON: the rate limit, extension server and
extension APIs set under platform.gateway, in the EnvoyGateway configuration
(config.envoyGateway), and its checksum on the Envoy Gateway pod, which rolls
the pod when they change (the upstream chart does not roll it when its
ConfigMap changes). Empty when none is set.
*/}}
{{- define "pacto-operator.gatewayValues" -}}
{{- $g := .Values.platform.gateway }}
{{- $c := dict }}
{{- range $k := list "rateLimit" "extensionManager" "extensionApis" }}
{{- with index $g $k }}{{ $_ := set $c $k (deepCopy .) }}{{ end }}
{{- end }}
{{- /* An identity provider behind a private CA is reached through a Backend
(the oidc-auth composition's), which Envoy Gateway serves only with its
Backend API on. */}}
{{- range (dig "allowed" "identityProviders" list (.Values.platform | default dict)) }}
{{- if .caConfigMapRef }}{{ $_ := set $c "extensionApis" (merge (dict "enableBackend" true) (index $c "extensionApis" | default dict)) }}{{ end }}
{{- end }}
{{- with $c }}{{ toJson (dict "config" (dict "envoyGateway" .) "deployment" (dict "pod" (dict "annotations" (dict "checksum/config" (toJson . | sha256sum))))) }}{{ end }}
{{- end }}

{{/*
The upstream chart pinned in files/<name>/VERSION as <chart>@<digest>.
*/}}
{{- define "pacto-operator.pinnedChart" -}}
{{- $v := (index . 0).Files.Get (printf "files/%s/VERSION" (index . 1)) }}
{{- printf "%s@%s" (regexFind "(?m)^chart: .*$" $v | trimPrefix "chart: ") (regexFind "(?m)^digest: .*$" $v | trimPrefix "digest: ") }}
{{- end }}

{{/*
On a live render, a GatewayClass of Envoy Gateway's controller other than
pacto, pacto-internal and pacto-models: another Envoy Gateway serves it. Empty otherwise.
*/}}
{{- define "pacto-operator.gatewayForeign" -}}
{{- /* lookup fails on an API the cluster does not serve, so ask first */ -}}
{{- if and (include "pacto-operator.liveRender" .) (include "pacto-operator.apiServed" (list . "gateway.networking.k8s.io/v1/GatewayClass")) }}
{{- range (lookup "gateway.networking.k8s.io/v1" "GatewayClass" "" "").items | default list }}
{{- if and (eq (dig "spec" "controllerName" "" .) "gateway.envoyproxy.io/gatewayclass-controller") (not (has .metadata.name (list "pacto" "pacto-internal" "pacto-models"))) }}
{{- printf "GatewayClass %s " .metadata.name }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Several external-dns instances may run side by side, each with its own owner
ID in the zone, so another external-dns is never a reason to refuse.
*/}}
{{- define "pacto-operator.externalDNSForeign" -}}
{{- end }}

{{/*
On a live render, the cert-manager Certificate CRD when this release's
HelmRelease (<fullname>-cert-manager in the release namespace) did not
install it. Flux installs the CRDs, so they carry Flux's labels, never this
release's Helm annotations.
*/}}
{{- define "pacto-operator.certManagerForeign" -}}
{{- if include "pacto-operator.liveRender" . }}
{{- with lookup "apiextensions.k8s.io/v1" "CustomResourceDefinition" "" "certificates.cert-manager.io" }}
{{- $l := .metadata.labels | default dict }}
{{- if not (and (eq (index $l "helm.toolkit.fluxcd.io/name" | default "") (printf "%s-cert-manager" (include "pacto-operator.fullname" $))) (eq (index $l "helm.toolkit.fluxcd.io/namespace" | default "") $.Release.Namespace)) }}
{{- print "CustomResourceDefinition certificates.cert-manager.io" }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The upstream Flux packaged with this release (files/flux/): profile platform,
platform.flux.install and not hardened. profileChecks refuses the other
combinations.
*/}}
{{- define "pacto-operator.idpFlux" -}}
{{- if and (dig "flux" "install" false (.Values.platform | default dict)) (include "pacto-operator.platform" .) (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{/*
The vendored Flux version, from files/flux/VERSION.
*/}}
{{- define "pacto-operator.fluxVersion" -}}
{{- regexFind "(?m)^version: .*$" (.Files.Get "files/flux/VERSION") | trimPrefix "version: " }}
{{- end }}

{{/*
On a live render, the name of a Flux controller Deployment in any namespace
that another release (or no release) owns; empty otherwise. Helm's ownership
check would stop the install too: this names why.
*/}}
{{- define "pacto-operator.fluxForeign" -}}
{{- if include "pacto-operator.liveRender" . }}
{{- range (lookup "apps/v1" "Deployment" "" "").items | default list }}
{{- $a := .metadata.annotations | default dict }}
{{- if and (has .metadata.name (list "source-controller" "kustomize-controller")) (not (and (eq (index $a "meta.helm.sh/release-name" | default "") $.Release.Name) (eq (index $a "meta.helm.sh/release-namespace" | default "") $.Release.Namespace))) }}
{{- printf "%s/%s " .metadata.namespace .metadata.name }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Whether the operator takes member requests: delivery renders (so not
hardened), registry is set and delivery.remote.enabled is not false. A
release whose values predate delivery.remote takes them too.
*/}}
{{- define "pacto-operator.memberRequests" -}}
{{- if and (include "pacto-operator.deliveryEnabled" .) .Values.registry (ne (toString (dig "enabled" "auto" (.Values.delivery.remote | default dict))) "false") }}true{{ end }}
{{- end }}

{{/*
namespace/name of the ConfigMap whose approver signers (policy.json) verify
a published settings declaration, agent-access grant, adoption step or
member request, wherever a registry is set: with delivery on, delivery's
identity policy (member-intake-rbac.yaml grants its read); with delivery
off, <fullname>-approver-signers (approver-signers.yaml), built from
delivery.identities.signers alone.
*/}}
{{- define "pacto-operator.approverPolicy" -}}
{{- if include "pacto-operator.memberStreams" . }}{{ include "pacto-operator.delivery.namespace" . }}/pacto-delivery-identities
{{- else if .Values.registry }}{{ .Release.Namespace }}/{{ include "pacto-operator.fullname" . }}-approver-signers
{{- end }}
{{- end }}

{{/*
Whether the join block lists the Stages that record a stream: delivery
renders with a registry. The operator then reads Stages (the member-intake
ClusterRole).
*/}}
{{- define "pacto-operator.memberStreams" -}}
{{- if and (include "pacto-operator.deliveryEnabled" .) .Values.registry }}true{{ end }}
{{- end }}

{{/*
Whether this joined cluster is a member with a live review channel: hub.url,
off under hardened (a SubjectAccessReview needs a cluster role, and hardened
renders none).
*/}}
{{- define "pacto-operator.member" -}}
{{- if and .Values.hub.url (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{/*
Whether a cluster-scoped need remains, so the ClusterRole renders: no
namespace list, the node agent, the dashboard with delivery on, a member or
the adoption namespace selector.
*/}}
{{/*
Whether the change recorder is installed: changeRecorder.enabled with a
registry its records go to. A namespace-scoped install (scope namespace)
renders no cluster-scoped object, so no webhook configuration either.
*/}}
{{- define "pacto-operator.changeRecorder" -}}
{{- if and .Values.changeRecorder.enabled .Values.registry (not (include "pacto-operator.hardened" .)) }}true{{ end }}
{{- end }}

{{/*
The namespaces of Pacto's own controllers, whose writes the change recorder
leaves out: the release, delivery and node agent namespaces.
*/}}
{{- define "pacto-operator.changeRecorder.ownNamespaces" -}}
{{- list .Release.Namespace .Values.delivery.namespace .Values.nodeAgent.namespace | compact | uniq | toYaml }}
{{- end }}

{{/*
A CEL expression true for a request a service account in those namespaces
makes.
*/}}
{{- define "pacto-operator.changeRecorder.ownMatch" -}}
{{- $out := list }}
{{- range include "pacto-operator.changeRecorder.ownNamespaces" . | fromYamlArray }}
{{- $out = append $out (printf "request.userInfo.username.startsWith('system:serviceaccount:%s:')" .) }}
{{- end }}
{{- join " || " $out }}
{{- end }}

{{- define "pacto-operator.clusterScoped" -}}
{{- if or (not (include "pacto-operator.watchNamespaces" . | fromYamlArray)) .Values.nodeAgent.enabled (and (include "pacto-operator.dashboardEnabled" .) (include "pacto-operator.dashboardDeliveryNamespace" .)) (include "pacto-operator.member" .) (include "pacto-operator.namespaceGuard" .) (dig "gate" "namespaceSelector" "" (.Values.adoption | default dict)) }}true{{ end }}
{{- end }}

{{/*
Why the operator may read the recorder's Ed25519 key Secret, or nothing: the
delivery namespace is the release namespace, is watched, or the key is
granted by name.
*/}}
{{- define "pacto-operator.delivery.operatorReadsKey" -}}
{{- $ns := .Values.delivery.namespace }}
{{- $name := .Values.delivery.recorder.signing.ed25519.secretName }}
{{- if eq $ns .Release.Namespace }}
{{- printf "%s is the release namespace" $ns }}
{{- else if has $ns (include "pacto-operator.watchNamespaces" . | fromYamlArray) }}
{{- printf "%s is in controller.watchNamespaces" $ns }}
{{- else }}
{{- range include "pacto-operator.secretGrants" . | fromYamlArray }}
{{- if and (eq .namespace $ns) (eq .name $name) }}
{{- printf "controller.secretGrants names %s/%s" $ns $name }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The observation RBAC switches: "metricsMonitors" when metrics observation is
explicitly on (ServiceMonitor and PodMonitor reads), "namespaceGet" when probing
or metrics is auto (the target namespace's pacto.trianalab.io/observe label,
read by name). Returns a YAML dict.
*/}}
{{- define "pacto-operator.observeRBAC" -}}
{{- $probing := include "pacto-operator.observeMode" (list .Values.controller.probing .Values.controller.enableProbing (include "pacto-operator.platform" .)) }}
{{- $metrics := include "pacto-operator.observeMode" (list .Values.controller.metricsObservation .Values.controller.enableMetricsObservation (include "pacto-operator.platform" .)) }}
metricsMonitors: {{ has $metrics (list "on" "legacy-on") }}
namespaceGet: {{ or (eq $probing "auto") (eq $metrics "auto") }}
{{- end }}

{{/*
Whether the cluster serves an API at install or upgrade: (list $ "<group/version[/Kind]>")
renders "true" or nothing. helm template sees only what --api-versions names.
*/}}
{{- define "pacto-operator.apiServed" -}}
{{- if (index . 0).Capabilities.APIVersions.Has (index . 1) }}true{{- end }}
{{- end }}

{{/*
The managed-resource kinds of the default external catalog's crossplane rows,
one "<group>/<Kind>=<plural>" line each: the only kinds the operator may list.
TestManagedKindsMatchCatalog (internal/controller/rbac_test.go) fails when this
list and pkg/externalcatalog/default/catalog.yaml drift apart.
*/}}
{{- define "pacto-operator.managedKinds" -}}
rds.aws.upbound.io/Instance=instances
rds.aws.upbound.io/Cluster=clusters
rds.services.k8s.aws/DBInstance=dbinstances
rds.services.k8s.aws/DBCluster=dbclusters
sqs.aws.upbound.io/Queue=queues
sqs.services.k8s.aws/Queue=queues
sns.aws.upbound.io/Topic=topics
sns.services.k8s.aws/Topic=topics
s3.aws.upbound.io/Bucket=buckets
s3.services.k8s.aws/Bucket=buckets
dynamodb.aws.upbound.io/Table=tables
dynamodb.services.k8s.aws/Table=tables
elasticache.aws.upbound.io/Cluster=clusters
elasticache.aws.upbound.io/ReplicationGroup=replicationgroups
elasticache.services.k8s.aws/CacheCluster=cacheclusters
elasticache.services.k8s.aws/ReplicationGroup=replicationgroups
sql.gcp.upbound.io/DatabaseInstance=databaseinstances
sql.cnrm.cloud.google.com/SQLInstance=sqlinstances
pubsub.gcp.upbound.io/Topic=topics
pubsub.cnrm.cloud.google.com/PubSubTopic=pubsubtopics
storage.gcp.upbound.io/Bucket=buckets
storage.cnrm.cloud.google.com/StorageBucket=storagebuckets
sql.azure.upbound.io/MSSQLServer=mssqlservers
sql.azure.com/Server=servers
servicebus.azure.upbound.io/ServiceBusNamespace=servicebusnamespaces
servicebus.azure.com/Namespace=namespaces
storage.azure.upbound.io/Account=accounts
storage.azure.com/StorageAccount=storageaccounts
{{- end }}

{{/*
The list-only rules of the managed resources the detector reads, one flow-style
rule per line, nothing when none applies:
- per catalog group the cluster serves at install or upgrade (any version in
  .Capabilities.APIVersions), the plurals of that group's catalog kinds; a group
  the catalog does not name, even under a cloud suffix, gets nothing;
- when apiextensions.crossplane.io/v1 is served, the XRD list (unless the
  inferred-offerings rule, crossplane.offerings.enabled, already grants it:
  one XRD rule) and, per XRD helm can look up, its composite and claim plurals (the composite is read only
  to confirm a claim). Under helm template the lookup is empty and the operator
  reports the claim kinds it may not list. An XRD group that is not a DNS
  name with a dot, or sits under k8s.io or kubernetes.io, and a plural that
  is not a DNS label, are skipped.
helm upgrade grants a group served later.
*/}}
{{- define "pacto-operator.managedRules" -}}
{{- $groups := dict -}}
{{- range (include "pacto-operator.managedKinds" . | splitList "\n") -}}
{{- $kv := splitList "=" . -}}
{{- $group := first (splitList "/" (first $kv)) -}}
{{- $_ := set $groups $group (append (get $groups $group | default list) (last $kv)) -}}
{{- end -}}
{{- $rules := list -}}
{{- range $group := keys $groups | sortAlpha -}}
{{- $served := false -}}
{{- range $.Capabilities.APIVersions -}}
{{- if hasPrefix (printf "%s/" $group) . }}{{ $served = true }}{{ end -}}
{{- end -}}
{{- if $served -}}
{{- $rules = append $rules (printf "- {apiGroups: [%s], resources: [%s], verbs: [list]}" $group (get $groups $group | uniq | sortAlpha | join ", ")) -}}
{{- end -}}
{{- end -}}
{{- if include "pacto-operator.apiServed" (list $ "apiextensions.crossplane.io/v1") -}}
{{- if not (dig "offerings" "enabled" true ($.Values.crossplane | default dict)) -}}
{{- $rules = append $rules "- {apiGroups: [apiextensions.crossplane.io], resources: [compositeresourcedefinitions], verbs: [list]}" -}}
{{- end -}}
{{- range (dig "items" list (lookup "apiextensions.crossplane.io/v1" "CompositeResourceDefinition" "" "")) -}}
{{- $group := dig "spec" "group" "" . -}}
{{- $plurals := list -}}
{{- range compact (list (dig "spec" "names" "plural" "" .) (dig "spec" "claimNames" "plural" "" .)) -}}
{{- if regexMatch "^[a-z0-9]([-a-z0-9]*[a-z0-9])?$" . }}{{ $plurals = append $plurals . }}{{ end -}}
{{- end -}}
{{- if and (regexMatch "^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)+$" $group) (not (regexMatch "(^|\\.)(k8s|kubernetes)\\.io$" $group)) $plurals -}}
{{- $rules = append $rules (printf "- {apiGroups: [%s], resources: [%s], verbs: [list]}" $group (join ", " $plurals)) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- join "\n" $rules -}}
{{- end }}

{{/*
The installation's workload manager and promoter fingerprints as the YAML the
dashboard and the promoter read with --fingerprints; empty when both lists are.
*/}}
{{- define "pacto-operator.fingerprints" -}}
{{- with .Values.fingerprints }}
{{- if or .managers .promoters }}
{{- toYaml (dict "managers" (.managers | default list) "promoters" (.promoters | default list)) }}
{{- end }}
{{- end }}
{{- end }}
