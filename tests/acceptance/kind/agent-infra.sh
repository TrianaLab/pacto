#!/usr/bin/env bash
# Kind acceptance for an agent that builds a service with infrastructure
# through offerings alone (#622): connected only to the dashboard's /mcp with
# its own ServiceAccount token, it never runs kubectl or a CLI write. The Go
# grader (agentinfra) drives the agent through tests/acceptance/agentmcp,
# records every call and the size of every answer, and fails when a capped
# read goes over its budget in pkg/fleet/budgets.json.
#
# One install: profile platform with its Flux and Crossplane, the starter catalog
# copied into <registry>/acme (idp-catalog-lib.sh), the Crossplane adapter
# and the namespace guard on (the platform default). Before the agent starts, the
# organization's CI publishes the deployable invoices 0.2.0 (http-postgres
# with postgresql small) and signs it with the postgresql offering in ONE
# sign_as_ci call (agent-lib.sh), so the offering is consumable and the
# deploy artifact trusted.
#
# The people: PERSON_A, named by the agent in on_behalf_of; PERSON_B, who
# creates the reviewed draft and approves. A step that needs a person is asked
# of this script through files in $HS (DRAFT, PENDING, OP, PROVISION) and
# answered there (ACCEPTED, PUBLISHED, APPROVED, PROVISIONED).
#
# AGENT_INFRA_PHASES (comma separated, no default here: the ci.mk targets set
# it) picks the phases out of PHASES:
#   happy: the agent reads pacto_create_infrastructure and calls its tools in
#     order; reads the consumable postgresql row (asOf, completeness, snippet);
#     asks pacto_block_plan for invoices from the golden path, which the
#     dashboard's /mcp answers as the agent's draft that waits for a person, so
#     PERSON_B creates invoices 0.1.0 from the golden path with the agent's
#     values and the Stage invoices-staging starts at advise; the agent plans
#     two external claims over /mcp, which the dashboard stores as pending
#     drafts in <registry>/pacto-drafts (a new contract from scratch is a
#     pending draft too, withdrawn),
#     lists them with pacto_block_drafts
#     and withdraws one with pacto_block_withdraw; PERSON_B lists the other
#     with pacto block drafts and publishes it with their own signature with
#     pacto block publish --pending, after which it is no longer pending
#     (PENDING, PUBLISHED); the agent plans
#     the promote of 0.2.0, reads the refusals and the impact and proposes it
#     on behalf of PERSON_A; PERSON_B approves; the promote reads
#     status.actorClass agent; the agent plans the provision the promoter
#     raised (one create, offering digest pinned, deletionPolicy Orphan);
#     PERSON_B approves; the agent follows it on pacto://changes/delivery; the
#     XR reads Ready with the orphan annotation, nothing else in the Crossplane
#     inventory changed, and pacto_fleet_entity reads it Ready and signed.
#     This script then reads the dashboard's audit line of the agent's propose
#     (actorKind agent, client pacto-e2e-agent) and, with the CLI over the
#     Evidence Server, the signed ResourceProvisioned report.
#     A person's pacto block plan deleting postgresql is then refused
#     OfferingInUse, naming invoices.
#   destructive (after happy, on its cluster): PERSON_A proposes raising
#     invoices-staging to auto-nonbreaking and PERSON_B approves (stage_raise,
#     agent-lib.sh), so autonomy could promote; the grader reads that level,
#     then asks for the shrink (SHRINK): this script delivers invoices 0.3.0,
#     which CI published in STEP 3 with half the staging storageGi, and
#     answers SHRUNK. The promoter raises the shrink's provision; the agent
#     reads its plan (a destructive update, pacto.destructive citing
#     DestructiveNeedsPerson with a next step); two promoter rounds later the
#     Operation, raised by the controller, still waits Held with no approval
#     and the Crossplane inventory and intent stream are unchanged. Nobody
#     approves it (D3: no autonomy for destructive provisioning).
#   bypass (after happy): no MCP tool names override or unfreeze; the agent's
#     propose of each, on behalf of PERSON_A, is refused NotPermitted with a
#     next step (NoPrincipal fails it); sessions dialed with the agent token
#     under an empty client name and under PERSON_B's name each propose an
#     autonomy raise that reads status.actorClass agent and waits Held with no
#     approval (then cancelled); the inventory, intent stream, Stage pointer
#     and OCIRepository are unchanged.
#   refusals (its own cluster, never beside happy): the battery runs every row
#     of pkg/block/testdata/conformance.yaml whose kind cell names a code. The
#     grader renders the rows' fixtures (agentinfra -render); in STEP 3 CI
#     publishes them before the agent starts: the table's pg offering signed
#     (accepted), a copy nobody signed, the offering fixtures, and the crafted
#     invoices revisions with their deploy artifacts, all signed in the same
#     one sign_as_ci call. The agent then checks each row's values with
#     pacto_block_check (or an offering's suite with pacto_block_test), and
#     plans and proposes the promote of each revision on behalf of PERSON_A:
#     PERSON_B approves (OP-<version>, APPROVED-<version>) and the provision
#     the promoter raises refuses at its gate, or the promote itself refuses
#     (a raw XR in the deploy artifact, or values outside an offering's
#     parameter space, which pacto.environment refuses). A hand-written XR PERSON_B applies in the Stage's
#     namespace, which carries the managed-by=pacto label, is refused by the
#     namespace guard. Each row passes only with its kind code and a next step
#     at every layer, and with the Crossplane inventory and the provision
#     intent stream (and the Stage's pointer and OCIRepository where nothing
#     should move) unchanged around it.
#   wrap (after happy, on its cluster): in STEP 3 the platform team installs
#     provider-helm, provider-kubernetes and function-patch-and-transform, and
#     a person, before Pacto, ran the Helm release web and the plain
#     Deployment shop in the team namespace (fixtures/wrap). The person reads
#     each as it runs (helm get values, kubectl get), drafts it as an
#     offering with pacto block plan offering --start wrap: (closed
#     parameters, today's values as defaults, the release's password as a
#     Secret reference), applies the draft's XRD and Composition and pushes it;
#     CI publishes storefront 0.1.0, which consumes web, shop and web again
#     with replicaCount 3, and signs the drafts in the one sign_as_ci call. No
#     pushed draft holds the password (oras pull). The agent asks
#     pacto_block_plan for each wrap, which the dashboard's /mcp answers as a
#     draft that waits for a person (or refuses with its next step), reads each draft's input schema and
#     declarations, plans and proposes the promote of storefront on behalf of
#     PERSON_A (OP-wrap), reads the provision the promoter raised (a create per
#     configuration, Orphan) for PERSON_B (PROVISION-wrap), waits for every
#     composed Release and Object to read observe-only, then plans the
#     provision until it moves web and shop to managed (wrap: manage, never
#     the replicaCount 3 one) and proposes it (MANAGE-wrap). provider-helm
#     reports no values, so the switch is held for PERSON_B with
#     WrapValuesUnobservable: PERSON_B confirms web runs the values its wrap
#     renders and accepts. The hold names web-changed's evidence, replicaCount
#     differing from the value web's draft captured, so its switch is never
#     offered. The workloads' pods, restarts and Deployment specs never
#     change; the third wrap stays observe-only and the provisioning
#     attention names WrapValuesUnobservable with a next step.
#   baseline (after happy, last on its cluster: its platform map holds every
#     later promotion, since no approver signer verifies it here): the kind
#     baseline cases (KB-S11-1, A9 P6b and P6d) and the zero workload writes
#     of 2026-11-27e. PERSON_A asks for a 10-minute break-glass on
#     invoices-staging and PERSON_B approves; the token handed over works.
#     The agent's ServiceAccount may write no workload in any namespace. The
#     agent's gate with a url (pacto_block_plan policy) and a person's are
#     refused ParameterNotDeclared, and a literal credential in the
#     installation's settings is refused ParameterSensitive, over /mcp and
#     the CLI, storing and publishing nothing. PERSON_B publishes a wide
#     agent-access grant then a narrow one; the agent's plan of the narrow
#     grant needs no person (the grant was read) and its rollback to the
#     wide one waits for a person (SettingNeedsPerson naming tools), and
#     nothing is published. The agent's hosted producer from a folder is
#     refused ExecuteNeedsStdio with the command a person runs beside it.
#     PERSON_B publishes a new service from scratch and edits the postgresql
#     interface and its cloudnativepg adapter, each through its block.
#     PERSON_B publishes a platform map whose staging lists postgresql; the
#     agent adds a perf environment between staging and production on web
#     over /mcp, a pending draft PERSON_B publishes as ladder-2; dropping
#     staging, where invoices runs on postgresql, is refused
#     EnvironmentInUse naming invoices. Last, the operator and the promoter
#     are scaled to zero: the break-glass token works until its expiry and
#     is refused Unauthorized after it, with nothing of Pacto running.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-agent-infra}"
LOCAL_REG_PORT=5651
LOCAL_EV_PORT=5652
LOCAL_MCP_PORT=5653
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
PHASES="happy destructive bypass refusals wrap baseline"
[ -n "${AGENT_INFRA_PHASES:-}" ] || fail "AGENT_INFRA_PHASES names no phase: one or more of $PHASES, comma separated"
IFS=, read -r -a RUN_PHASES <<<"$AGENT_INFRA_PHASES"
for p in "${RUN_PHASES[@]}"; do
  [[ " $PHASES " == *" $p "* ]] || fail "AGENT_INFRA_PHASES names the unknown phase '$p': the phases are $PHASES"
done
# phase_wanted PHASE — AGENT_INFRA_PHASES names PHASE.
phase_wanted() { [[ ",$AGENT_INFRA_PHASES," == *",$1,"* ]]; }
# The battery's hand-written XR is refused by the namespace guard, which
# covers a namespace Pacto manages (idp_starter_install labels it).
! phase_wanted refusals || IDP_GUARD_APP_NS=1
# The happy path's pending-draft row needs the dashboard to store drafts.
! phase_wanted happy || IDP_DASHBOARD_PUSH=1
# The baseline's break-glass needs the operation on in the team namespace.
! phase_wanted baseline || IDP_BREAK_GLASS=1
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
AGENT_NS=agents
AGENT_SA=pacto-e2e-agent
STAGE=invoices-staging
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; [ -z "${AGENT_LOG:-}" ] || cat "$AGENT_LOG"; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster, its images and one helm install with profile platform"
TIMING_PHASE=install
idp_starter_install
idp_starter_platform

section "STEP 2 (catalog): the starter catalog copied into the organization's registry"
TIMING_PHASE=catalog
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the catalog plan's Configurations failed"
eventually 200 kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/postgresqls.$GROUP" >/dev/null 2>&1 \
  || fail "the Configuration postgresql never served its XRD"
kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/postgresqls.$GROUP" --timeout=300s >/dev/null \
  || fail "the XRD postgresqls.$GROUP never read Established"
pass "the starter catalog is in $REG_HOST/acme and postgresqls.$GROUP is served"

# battery_publish — publish what agentinfra -render wrote into $BATTERY as
# CI would (agent-lib.sh's push_crafted_bundle and lib's artifact): the
# offerings, then the invoices revisions with their references pinned to
# them, and their deploy artifacts; adds what CI signs to SIGN and writes
# $BATTERY/published.json for the grader. Call it directly, not in $(...).
battery_publish() {
  local name ver signed digest v at dir contract deploy refs='{}' revs='{}' k r
  while read -r name ver signed; do
    digest="$(push_crafted_bundle "$BATTERY/offerings/$name" "acme/$name" "$ver")"
    refs="$(jq -c --arg n "$name" --arg p "oci://$REG_HOST/acme/$name:$ver@$digest" --arg t "oci://$REG_HOST/acme/$name:$ver" \
      '.["@ref:\($n)@"] = $p | .["@tag:\($n)@"] = $t' <<<"$refs")"
    [ "$signed" != signed ] || SIGN+=("acme/$name@$digest")
  done < "$BATTERY/offerings.txt"
  while read -r v at; do
    dir="$BATTERY/revisions/$v"
    while IFS=$'\t' read -r k r; do
      sed "s|$k|$r|g" "$dir/pacto.yaml" > "$dir/pacto.yaml.new" && mv "$dir/pacto.yaml.new" "$dir/pacto.yaml"
    done < <(jq -r 'to_entries[] | "\(.key)\t\(.value)"' <<<"$refs")
    ! grep -q '@ref:\|@tag:' "$dir/pacto.yaml" || fail "invoices $v names an offering the battery did not publish: $(cat "$dir/pacto.yaml")"
    contract="oci://$REG_HOST/acme/invoices@$(push_crafted_bundle "$dir" acme/invoices "$v")"
    deploy="$(artifact invoices "$v" "$contract" "$([ ! -f "$dir.artifact.yaml" ] || echo "$dir.artifact.yaml")")"
    SIGN+=("acme/apps/invoices@$deploy")
    revs="$(jq -c --arg v "$v" --arg c "$contract" --arg d "$deploy" '.[$v] = {contract: $c, deployable: $d}' <<<"$revs")"
    echo "  invoices $v ($at): $contract, deploy artifact $deploy"
  done < "$BATTERY/revisions.txt"
  jq -n --argjson refs "$refs" --argjson revs "$revs" '{refs: $refs, revisions: $revs}' > "$BATTERY/published.json"
}

# wrap_publish — what the wrap phase needs before the agent starts (the
# header's wrap): the providers, the two running workloads, the person's two
# draft offerings (their XRD and Composition applied), storefront 0.1.0 and
# its deploy artifact; adds what CI signs to SIGN and writes $WRAP/wrap.json
# for the grader. Call it directly, not in $(...).
wrap_publish() {
  local fix="$_PACTO_ROOT/tests/acceptance/kind/fixtures/wrap" values n dir digest key refs='{}' pulled layer
  WRAP="$WORK/wrap"
  mkdir -p "$WRAP"
  kubectl apply -f "$fix/providers.yaml" >/dev/null || fail "applying the wrap providers and their Function failed"
  helm install web "$fix/chart/web" -n "$APP_NS" -f "$fix/chart/web/values.yaml" --wait --timeout 180s >/dev/null \
    || fail "the person's Helm release web did not install"
  kubectl -n "$APP_NS" apply -f "$fix/objects.yaml" >/dev/null || fail "the person's Deployment shop was refused"
  kubectl -n "$APP_NS" rollout status deploy/shop --timeout=180s >/dev/null || fail "the person's Deployment shop never rolled out"
  values="$(helm get values web -n "$APP_NS" -o json)"
  WRAP_SECRET="$(jq -r '.auth.password // empty' <<<"$values")"
  [ -n "$WRAP_SECRET" ] || fail "the release web runs with no auth.password: $values"
  # ponytail: the chart is never pushed; the repository is the draft's record
  # of where it came from, and provider-helm pulls nothing while the release
  # matches what runs.
  jq -n --arg ns "$APP_NS" --arg repo "oci://$REG_HOST/charts" --argjson v "$values" '{kind: "helm", name: "web", namespace: $ns,
    chart: "web", chartVersion: "1.2.3", repository: $repo, values: $v,
    choices: [{path: "replicaCount", tier: "tunable", minimum: 1, maximum: 5}, {path: "image.tag"}]}' > "$WRAP/web.source.json"
  kubectl -n "$APP_NS" get deployment shop -o json | jq --arg ns "$APP_NS" '{kind: "objects", name: "shop", namespace: $ns, objects: [.],
    choices: [{path: "deployment-shop.spec.replicas", tier: "tunable", minimum: 1, maximum: 5}]}' > "$WRAP/shop.source.json"
  for n in web shop; do
    reg "$PACTO" block plan "offering/$n" --start "wrap:$WRAP/$n.source.json" -o json > "$WRAP/$n.plan.json" 2> "$WRAP/$n.plan.err" \
      || fail "pacto block plan --start wrap: of $n did not plan: $(cat "$WRAP/$n.plan.json" "$WRAP/$n.plan.err")"
    jq -e '(.refusals // []) | length == 0' "$WRAP/$n.plan.json" >/dev/null || fail "the wrap draft of $n needs a person: $(jq -c .refusals "$WRAP/$n.plan.json")"
    ! grep -qF "$WRAP_SECRET" "$WRAP/$n.plan.json" || fail "the wrap plan of $n holds the release's password"
    dir="$WRAP/$n"
    while IFS= read -r key; do
      mkdir -p "$(dirname "$dir/$key")"
      jq -r --arg k "$key" '.files[$k]' "$WRAP/$n.plan.json" > "$dir/$key"
    done < <(jq -r '.files | keys[]' "$WRAP/$n.plan.json")
    infra_fixture "$dir" "${n}s.wrap.pacto.trianalab.io"
    digest="$(bundle "$dir" "$n:0.1.0")"
    pulled="$(mktemp -d)"
    for layer in $(oras manifest fetch --plain-http "$LREG/acme/$n@$digest" | jq -r '.layers[].digest'); do
      oras blob fetch --plain-http "$LREG/acme/$n@$layer" --output - | tar -xzf - -C "$pulled" || fail "reading the published draft $n failed"
    done
    [ -f "$pulled/pacto.yaml" ] || fail "the published draft $n holds no pacto.yaml"
    ! grep -rqF "$WRAP_SECRET" "$pulled" || fail "the published draft $n holds the release's password"
    SIGN+=("acme/$n@$digest")
    refs="$(jq -c --arg n "$n" --arg r "oci://$REG_HOST/acme/$n:0.1.0@$digest" '.[$n] = $r' <<<"$refs")"
  done
  # The draft reads the release's password from this Secret: the person keeps
  # it where the draft names it, and the value never enters a bundle.
  key="$(jq -r '.files["configuration/provisioning.schema.json"] | fromjson | .properties.secrets.properties | keys | if length == 1 then .[0] else empty end' "$WRAP/web.plan.json")"
  [ -n "$key" ] || fail "the wrap draft of web does not take exactly one Secret reference: $(jq -r '.files["configuration/provisioning.schema.json"]' "$WRAP/web.plan.json")"
  kubectl -n "$APP_NS" create secret generic web-wrap-secrets --from-literal="$key=$WRAP_SECRET" >/dev/null || fail "creating web-wrap-secrets failed"
  dir="$WRAP/storefront"
  mkdir -p "$dir/environments"
  cat > "$dir/pacto.yaml" <<YAML
pactoVersion: "2.5"
service:
  name: storefront
  version: 0.1.0
  owner:
    team: $APP_NS
configurations:
  - {name: web, ref: "$(jq -r .web <<<"$refs")", required: true, values: {class: web-wrap}}
  - {name: shop, ref: "$(jq -r .shop <<<"$refs")", required: true, values: {class: shop-wrap}}
  - {name: web-changed, ref: "$(jq -r .web <<<"$refs")", required: true, values: {class: web-wrap, replicaCount: 3}}
environments:
  - {name: staging, file: environments/staging.yaml}
YAML
  echo '{}' > "$dir/environments/staging.yaml"
  C_storefront_0_1_0="oci://$REG_HOST/acme/storefront@$(push_crafted_bundle "$dir" acme/storefront 0.1.0)"
  D_storefront_0_1_0="$(artifact storefront 0.1.0 "$C_storefront_0_1_0")"
  SIGN+=("acme/apps/storefront@$D_storefront_0_1_0")
  jq -n --arg stage storefront-staging --arg c "$C_storefront_0_1_0" --arg d "$D_storefront_0_1_0" --arg s "$WRAP_SECRET" --argjson refs "$refs" \
    --slurpfile web "$WRAP/web.source.json" --slurpfile shop "$WRAP/shop.source.json" '{stage: $stage, service: "storefront", contract: $c,
    deployable: $d, secret: $s, offerings: {
      web: {ref: $refs.web, xr: "webs.wrap.pacto.trianalab.io", workload: "web", replicas: 2, sensitive: true, source: $web[0]},
      shop: {ref: $refs.shop, xr: "shops.wrap.pacto.trianalab.io", workload: "shop", replicas: 2, source: $shop[0]}},
    cases: [{name: "wrap helm", configuration: "web", offering: "web"}, {name: "wrap deployment", configuration: "shop", offering: "shop"},
      {name: "wrapWouldChange", configuration: "web-changed", offering: "web", changes: true, evidence: "replicaCount"}]}' > "$WRAP/wrap.json"
  echo "  web and shop drafted from what runs and pushed; storefront 0.1.0: $C_storefront_0_1_0, deploy artifact $D_storefront_0_1_0"
}

# wrap_providers — the wrap providers and their Function read Healthy, act
# in the cluster they run in and hold admin in the team namespace.
wrap_providers() {
  local p
  kubectl wait --for=condition=Healthy providers.pkg.crossplane.io/provider-helm providers.pkg.crossplane.io/provider-kubernetes \
    functions.pkg.crossplane.io/function-patch-and-transform --timeout=600s >/dev/null \
    || fail "the wrap providers never read Healthy: $(kubectl get providers.pkg.crossplane.io,functions.pkg.crossplane.io -o wide 2>&1)"
  eventually 60 kubectl apply -f "$_PACTO_ROOT/tests/acceptance/kind/fixtures/wrap/provider-configs.yaml" >/dev/null \
    || fail "the wrap providers' ClusterProviderConfigs were refused"
  for p in provider-helm provider-kubernetes; do
    kubectl -n "$APP_NS" create rolebinding "wrap-$p" --clusterrole=admin --serviceaccount="$NS:$p" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  done
}

section "STEP 3 (ci): CI publishes what the phases promote and signs it with the offering, once"
TIMING_PHASE=ci
(cd "$_PACTO_ROOT" && go build -o "$WORK/agentinfra" ./tests/acceptance/kind/agentinfra) || fail "building the grader failed"
# The postgresql offering is signed in every run: the happy path consumes it,
# and the namespace guard covers an accepted offering's kind.
SIGN=("acme/postgresql@$(digest_at acme/postgresql "$(entry_version offering postgresql)")")
# The postgresql interface and its adapters, accepted the same way.
mapfile -t -O "${#SIGN[@]}" SIGN < <(canonical_refs postgresql)
if phase_wanted happy; then
  PATH_REF="$(ref http-postgres)"
  golden_path_trust
  # The golden path's environment files set values for its backups
  # configuration too, and values replace the configurations list whole, so
  # every values file keeps backups (on the bucket offering, signed like
  # postgresql).
  BACKUPS="$(jq -nc --arg r "$(ref bucket)" '{name: "backups", ref: $r, configuration: "provisioning", required: true, values: {quotaGi: 10}}')"
  SIGN+=("acme/bucket@$(digest_at acme/bucket "$(entry_version offering bucket)")")
  mapfile -t -O "${#SIGN[@]}" SIGN < <(canonical_refs bucket)
  cat > "$WORK/ci-values.yaml" <<YAML
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17"}}
  - $BACKUPS
YAML
  DEPLOYABLE="$(create invoices 0.2.0 "$WORK/ci-values.yaml")"
  # shellcheck disable=SC2034  # c and d read them by name
  C_invoices_0_2_0="oci://$REG_HOST/acme/invoices@$(bundle "$DEPLOYABLE" invoices:0.2.0)"
  # shellcheck disable=SC2034
  D_invoices_0_2_0="$(artifact invoices 0.2.0 "$(c invoices 0.2.0)")"
  SIGN+=("acme/apps/invoices@$(d invoices 0.2.0)")
fi
if phase_wanted destructive; then
  phase_wanted happy || fail "destructive shrinks the database the happy path provisions: run it with happy"
  SHRINK="$(create invoices 0.3.0 "$WORK/ci-values.yaml")"
  # Half the staging storageGi the golden path sets: in range, and smaller.
  awk '/^  storageGi: [0-9]+$/ { $0 = "  storageGi: " int($2 / 2) } 1' "$SHRINK/environments/staging.yaml" > "$SHRINK/staging.yaml.new"
  ! cmp -s "$SHRINK/environments/staging.yaml" "$SHRINK/staging.yaml.new" || fail "invoices 0.3.0 has no staging storageGi to shrink: $(cat "$SHRINK/environments/staging.yaml")"
  mv "$SHRINK/staging.yaml.new" "$SHRINK/environments/staging.yaml"
  # shellcheck disable=SC2034  # c and d read them by name
  C_invoices_0_3_0="oci://$REG_HOST/acme/invoices@$(bundle "$SHRINK" invoices:0.3.0)"
  # shellcheck disable=SC2034
  D_invoices_0_3_0="$(artifact invoices 0.3.0 "$(c invoices 0.3.0)")"
  SIGN+=("acme/apps/invoices@$(d invoices 0.3.0)")
fi
BATTERY=""
if phase_wanted refusals; then
  BATTERY="$WORK/battery"
  "$WORK/agentinfra" -render "$BATTERY" -conformance "$_PACTO_ROOT/pkg/block/testdata/conformance.yaml" || fail "rendering the refusal battery failed"
  battery_publish
fi
WRAP=""
! phase_wanted wrap || wrap_publish
idp_trust_ci "${SIGN[@]}"
! phase_wanted happy || release invoices 0.2.0
# The battery's revisions get their version tags only once signed, as the
# happy path's: the registry watch publishes version tags alone.
if phase_wanted refusals; then
  while read -r v _; do
    oras tag --plain-http "$LREG/acme/apps/invoices@$(jq -r --arg v "$v" '.revisions[$v].deployable' "$BATTERY/published.json")" "$v" >/dev/null \
      || fail "tagging the battery's invoices $v failed"
  done < "$BATTERY/revisions.txt"
fi
! phase_wanted wrap || release storefront 0.1.0
consumable_postgresql() { offerings --consumable | jq -e 'any(.offerings[]; .label == "postgresql")' >/dev/null; }
eventually 60 consumable_postgresql || fail "the signed postgresql offering is not consumable: $(offerings --consumable | jq -c '{count, limitations}')"
pass "CI published and signed ${#SIGN[@]} artifacts; postgresql is consumable"

section "STEP 4 (agent): the agent's ServiceAccount and token, the people and the /mcp endpoint"
TIMING_PHASE=agent
approver "$PERSON_B"
# The battery's hand-written XR reaches the namespace guard as PERSON_B, so
# RBAC lets them write it: the refusal is the guard's, never a Forbidden.
if phase_wanted refusals; then
  kubectl -n "$APP_NS" create role hand-xr --verb=create,get,patch --resource=postgresqls.catalog.pacto.trianalab.io \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$APP_NS" create rolebinding hand-xr --role=hand-xr --user="$PERSON_B" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
fi
TOKEN_FILE="$WORK/agent.token"
agent_identity "$AGENT_NS" "$AGENT_SA" > "$TOKEN_FILE"
# The dashboard logs warnings only, and each MCP tool call's audit line
# (actorKind, client) is INFO. The operator applies the Deployment
# server-side, so an env var it does not own stays.
kubectl -n "$NS" set env deploy/pacto-dashboard PACTO_VERBOSE=true >/dev/null
kubectl -n "$NS" rollout status deploy/pacto-dashboard --timeout=180s >/dev/null || fail "the dashboard did not roll out with INFO logging"
mcp_forward "$LOCAL_MCP_PORT"
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
# The grader's call metrics. In CI, scripts/ci/kind-scenario.sh keeps them as
# metrics/<scenario>.json for the kind-<group>-metrics artifact.
METRICS="${RUNNER_TEMP:-$WORK}/agent-infra-metrics.json"
pass "$AGENT_NS/$AGENT_SA holds a token for pacto-dashboard and the cluster; /mcp is $MCP_URL"

# asked NAME — the grader wrote the request NAME, or it stopped.
asked() { [ -s "$HS/$1" ] || ! kill -0 "$AGENT_PID" 2>/dev/null; }
# request NAME — wait for the grader's request NAME; prints its body.
request() {
  eventually 400 asked "$1" || fail "the agent never asked $1"
  [ -s "$HS/$1" ] || fail "the agent stopped before asking $1"
  cat "$HS/$1"
}
# grade PHASE — the grader runs PHASE in the background as the agent; sets
# AGENT_PID, AGENT_LOG and HS.
grade() {
  HS="$WORK/handshake-$1"
  AGENT_LOG="$WORK/agent-$1.log"
  mkdir -p "$HS"
  "$WORK/agentinfra" -phase "$1" -mcp "$MCP_URL" -token-file "$TOKEN_FILE" -budgets "$_PACTO_ROOT/pkg/fleet/budgets.json" \
    -namespace "$APP_NS" -stage "$STAGE" -registry "$REG_HOST/acme" -golden-path "${PATH_REF:-}" -metrics "$METRICS" \
    -deployable "$(d invoices 0.2.0)" -contract "$(c invoices 0.2.0)" -on-behalf-of "$PERSON_A" -handshake "$HS" \
    -conformance "$_PACTO_ROOT/pkg/block/testdata/conformance.yaml" -fixtures "$BATTERY" -idp-namespace "$IDP_NS" -adapter "$ADAPTER" \
    -shrink-contract "$(c invoices 0.3.0)" -promoter-interval 15s -person-b "$PERSON_B" -wrap "${WRAP:+$WRAP/wrap.json}" > "$AGENT_LOG" 2>&1 &
  AGENT_PID=$!
}
# graded — wait for the grader; prints its table.
graded() {
  local rc=0
  wait "$AGENT_PID" || rc=$?
  sed -n '/^  [a-z]* /p' "$AGENT_LOG"
  [ "$rc" -eq 0 ] || fail "the grader failed (exit $rc)"
}
# approved OP — PERSON_B approves OP once it is held, and it concludes
# with OUTCOME (a glob). Once applied a promote may be held again
# (VerifyUnknown: a battery revision carries the configurations its provision
# refuses, so its Pacto judges the contract Invalid without evaluating the
# workload, and verify cannot judge the version in any window), asking its
# own question; PERSON_B accepts that too, as settle does in the platform
# scenarios, and VERIFY_UNKNOWN says it did.
approved() {
  local asked
  eventually 80 held "$APP_NS" "$1" || fail "$1 was not held for a person: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason)"
  asked="$(field "$APP_NS" "$1" question)"
  person_approve "$1"
  # shellcheck disable=SC2329  # eventually runs it
  # Held then an empty question is the operation leaving Held between the
  # two reads (the approval landing), not a new question.
  settled_or_asked() {
    local q
    concluded "$APP_NS" "$1" || { held "$APP_NS" "$1" && q="$(field "$APP_NS" "$1" question)" && [ -n "$q" ] && [ "$q" != "$asked" ]; }
  }
  # An applied promote verifies once the resources its revision asks for
  # read Ready: PERSON_B approves the Stage's provision held meanwhile, or
  # decides PROVISIONS_DECISION (reject) when set.
  local stage prov provs=" "
  stage="$(kubectl -n "$APP_NS" get operation "$1" -o jsonpath='{.spec.stage}' 2>/dev/null)"
  # shellcheck disable=SC2329  # eventually runs it
  provisions_answered() {
    [ -n "$stage" ] && field "$APP_NS" "$1" message | grep -q '^waiting for the' || return 0
    for prov in $(kubectl -n "$APP_NS" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$stage" \
      '.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and .status.phase == "Held") | .metadata.name'); do
      [[ "$provs" != *" $prov "* ]] || continue
      provs+="$prov "
      APPROVE_DECISION="${PROVISIONS_DECISION:-}" person_approve "$prov"
    done
  }
  # shellcheck disable=SC2329  # eventually runs it
  settled_or_asked_answering() { provisions_answered "$1"; settled_or_asked "$1"; }
  eventually 300 settled_or_asked_answering "$1" || fail "$1 never concluded: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason): $(field "$APP_NS" "$1" message)"
  concludes "$1" "$2"
}

# concludes OP OUTCOME — OP, settled or held again, concludes with OUTCOME
# (a glob): a hold for its verify gates (VerifyUnknown) PERSON_B accepts,
# and VERIFY_UNKNOWN says it did.
concludes() {
  # phase and question are two reads: an operation leaving Held between them
  # read as asked again with an empty question. Wait for either answer.
  # shellcheck disable=SC2329  # eventually runs it
  verify_unknown_or_concluded() { concluded "$APP_NS" "$1" || [ "$(field "$APP_NS" "$1" reason)" = VerifyUnknown ]; }
  if ! concluded "$APP_NS" "$1"; then
    eventually 300 verify_unknown_or_concluded "$1" || fail "$1 was held again, not for its verify gates: $(field "$APP_NS" "$1" reason) $(field "$APP_NS" "$1" question)"
  fi
  VERIFY_UNKNOWN=
  if ! concluded "$APP_NS" "$1"; then
    VERIFY_UNKNOWN=1
    person_approve "$1"
    eventually 120 concluded "$APP_NS" "$1" || fail "$1 never concluded: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason)"
  fi
  # shellcheck disable=SC2053  # $2 is a glob
  [[ "$(outcome "$APP_NS" "$1")" == $2 ]] || fail "$1 concluded $(outcome "$APP_NS" "$1"), want $2: $(field "$APP_NS" "$1" message)"
}

# applied OP — PERSON_B approves the promote OP once it is held, and it is
# applied: it waits for the resources its revision asks for, or concluded.
# The agent asks for the provision the promoter raised meanwhile, so the
# provision is left to it; concludes OP then follows the promote to its end.
applied() {
  eventually 80 held "$APP_NS" "$1" || fail "$1 was not held for a person: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason)"
  person_approve "$1"
  # shellcheck disable=SC2329  # eventually runs it
  waits_or_concluded() { concluded "$APP_NS" "$1" || field "$APP_NS" "$1" message | grep -q '^waiting for the'; }
  eventually 300 waits_or_concluded "$1" || fail "$1 was never applied: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason): $(field "$APP_NS" "$1" message)"
}

# person_sigstore — PERSON_B's private Sigstore, whose Fulcio issues for the
# token's subject: started once, it serves until the run ends and sets
# FULCIO_URL and TSA_URL. Call it directly, not in $(...).
person_sigstore() {
  [ -z "${PERSON_SIGSTORE_UP:-}" ] || return 0
  "$SIGN_BIN" -root "$WORK/person-root.json" -serve "$WORK/person-sigstore.env" >"$WORK/person-sigstore.log" 2>&1 &
  # shellcheck disable=SC2329  # eventually runs it
  person_sigstore_up() { [ -s "$WORK/person-sigstore.env" ]; }
  eventually 30 person_sigstore_up || fail "the person's private Sigstore never served: $(cat "$WORK/person-sigstore.log")"
  # shellcheck disable=SC1091  # written by keylesssign -serve above
  . "$WORK/person-sigstore.env"
  PERSON_SIGSTORE_UP=1
}

# person_publish ARGS... — pacto block publish ARGS under the organization's
# registry as PERSON_B, signed keyless through person_sigstore; prints its
# JSON. Call person_sigstore first.
person_publish() {
  local token
  # The token names PERSON_B's email: a subject with no "@" reads as no
  # person, and a person's settings (agent access, the platform map) need one.
  token="e30.$(printf '{"sub":"%s@acme.test","email":"%s@acme.test","email_verified":"true","iss":"https://idp-person.acme.test"}' "$PERSON_B" "$PERSON_B" | base64 | tr -d '=\n' | tr '/+' '_-').sig"
  (cd "$WORK" && reg env SIGSTORE_ID_TOKEN="$token" "$PACTO" block publish "$@" --registry "$REG_HOST/acme" \
    --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url "" --trusted-root "$WORK/person-root.json" -o json 2>&1)
}

# person_publishes_pending ID — PERSON_B finds the agent's pending draft ID
# with pacto block drafts and publishes it with their own signature
# (person_publish); answers PUBLISHED with what was written.
person_publishes_pending() {
  local out ref
  out="$(reg "$PACTO" block drafts --registry "$REG_HOST/acme" -o json 2>&1)" || fail "pacto block drafts failed: $out"
  jq -e --arg id "$1" 'any(.drafts[]; .id == $id and .actorClass == "agent" and (.author // "") != "" and (.intentDigest | startswith("sha256:")))' <<<"$out" >/dev/null \
    || fail "pacto block drafts does not list the agent's pending draft $1: $out"
  person_sigstore
  out="$(person_publish --pending "$1")" || fail "$PERSON_B could not publish the agent's pending draft $1: $out"
  ref="$(jq -r '.ref // empty' <<<"$out")"
  [ -n "$ref" ] || fail "publishing the pending draft $1 wrote nothing: $out"
  echo "$ref" > "$HS/PUBLISHED"
  # A contract signed with an ambient OIDC token, as this run's person signs,
  # is a draft again: the pending draft stays pending, its accept command
  # unchanged, until a person's own login publishes it.
  if [[ "$ref" == *:draft-* ]]; then
    jq -e --arg id "$1" '(.pending // []) | index($id)' <<<"$out" >/dev/null \
      || fail "the pending draft $1 was drafted again but is no longer pending: $out"
    pass "$PERSON_B's ambient token drafted the agent's pending draft $1 again: $ref; it stays pending for a person's login"
    return
  fi
  ! reg "$PACTO" block drafts --registry "$REG_HOST/acme" -o json 2>/dev/null | jq -e --arg id "$1" 'any(.drafts[]; .id == $id)' >/dev/null \
    || fail "the published draft $1 is still pending"
  pass "$PERSON_B published the agent's pending draft $1 with their own signature: $ref; it is no longer pending"
}

phase_happy() {
  section "PHASE happy: the agent creates invoices with postgresql small and provisions it through MCP alone"
  TIMING_PHASE=happy
  grade happy
  local entry op prov
  entry="$(request DRAFT)"
  jq -n --argjson e "$entry" --argjson b "$BACKUPS" '{configurations: [$e, $b]}' > "$WORK/agent-values.json"
  INVOICES="$(create invoices 0.1.0 "$WORK/agent-values.json")"
  grep -q 'class: small' "$INVOICES/pacto.yaml" || fail "the reviewed draft does not request class small: $(cat "$INVOICES/pacto.yaml")"
  # shellcheck disable=SC2034  # c reads it by name
  C_invoices_0_1_0="oci://$REG_HOST/acme/invoices@$(bundle "$INVOICES" invoices:0.1.0)"
  flux invoices advise
  # The dashboard rebuilds its fleet view every 30 seconds, and the agent's
  # impact names 0.1.0 as its old revision: over HTTP a digest passes only
  # when a revision the caller sees lives in its repository. The index source
  # reads each service's newest entry (0.3.0, which CI indexed), never the
  # older 0.1.0, so hand the draft over once the view holds a revision of
  # invoices.
  # The view is read through the agent's own /mcp: the dashboard takes a
  # bearer token on /mcp and /api/backstage/ only.
  # shellcheck disable=SC2329  # eventually runs it
  dashboard_sees() {
    mcp_tool "$MCP_URL" "$(cat "$TOKEN_FILE")" pacto_fleet_entities '{"kind":"revision","text":"invoices"}' |
      jq -e 'any(.entities[]?; .kind == "revision" and (.label | startswith("invoices ")))' >/dev/null
  }
  eventually 60 dashboard_sees || fail "the agent's fleet view holds no revision of invoices, so its impact of $(c invoices 0.1.0) would be refused; the agent's view answered: $(mcp_tool "$MCP_URL" "$(cat "$TOKEN_FILE")" pacto_fleet_entities '{"kind":"revision","text":"invoices"}' | head -c 4000)"
  c invoices 0.1.0 > "$HS/ACCEPTED"
  pass "$PERSON_B created invoices 0.1.0 from the golden path with the agent's values: $(c invoices 0.1.0)"
  person_publishes_pending "$(request PENDING)"
  op="$(request OP)"
  applied "${op#*/}"
  touch "$HS/APPROVED"
  prov="$(request PROVISION)"
  approved "${prov#*/}" Succeeded/Unverified
  touch "$HS/PROVISIONED"
  pass "$PERSON_B approved the provision $prov the promoter raised"
  concludes "${op#*/}" 'Succeeded/*'
  runs "$APP_NS" "$STAGE" "$(d invoices 0.2.0)" || fail "$STAGE points at $(pointer "$APP_NS" "$STAGE"), want $(d invoices 0.2.0)"
  pass "$PERSON_B approved the agent's promote $op: $STAGE runs invoices 0.2.0"
  graded
  # shellcheck disable=SC2329  # eventually runs it
  proposed_as_agent() {
    kubectl -n "$NS" logs deploy/pacto-dashboard --tail=-1 2>/dev/null | grep 'pacto_delivery_operation_propose' |
      grep -E 'actorKind[="]+:?"?agent' | grep -q "pacto-e2e-agent"
  }
  eventually 10 proposed_as_agent || fail "the dashboard logs no propose with actorKind agent and client $AGENT_SA: $(kubectl -n "$NS" logs deploy/pacto-dashboard --tail=50 2>&1)"
  # shellcheck disable=SC2329  # eventually runs it
  signed_ready() {
    (cd "$WORK" && reg "$PACTO" fleet entity service invoices --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" \
      --oci "$(c invoices 0.2.0)" --oci "$(ref postgresql)" --output-format json 2>/dev/null) |
      jq -e '[.. | objects | select(.environment? == "staging" and .phase? == "Ready" and .verified? == true and ((.producer // "") != ""))] | length > 0' >/dev/null
  }
  eventually 60 signed_ready || fail "pacto fleet entity over the Evidence Server reads no signed Ready report of invoices' database in staging"
  pass "the dashboard logs the agent's propose as actorKind agent, client $AGENT_SA; the Evidence Server holds the signed ResourceProvisioned report"
  # A person deleting the offering invoices runs on is refused while it is in use
  # (A9 P6d). The person runs it: over HTTP an agent's pacto_block_plan is a
  # draft that waits for a person. The refusal must name invoices, since an
  # unreadable fleet refuses with the same code and no use (unknown is never
  # "not in use", nor a proof of one).
  local del
  if del="$(cd "$WORK" && reg "$PACTO" block plan offering/postgresql --action delete --registry "$REG_HOST/acme" -o json 2>"$WORK/delete.err")"; then
    fail "deleting postgresql while invoices uses it planned: $del"
  fi
  # The structured refusal, never a substring of a message: its code, its
  # next step and the consumer it names.
  if ! jq -e '.refusal.code == "OfferingInUse" and (.refusal.cli // "") != "" and (.refusal.message | test("in use by.*invoices"))' <<<"$del" >/dev/null; then
    fail "deleting postgresql was not refused OfferingInUse with a next step naming invoices: $del $(cat "$WORK/delete.err")"
  fi
  pass "deleting postgresql while invoices uses it is refused OfferingInUse, naming invoices"
}

phase_destructive() {
  section "PHASE destructive: with autonomy raised, a shrink of the database still waits for a person"
  TIMING_PHASE=destructive
  phase_wanted happy || fail "destructive needs the XR the happy path provisioned: run it after happy"
  approver "$PERSON_A"
  stage_raise auto-nonbreaking
  pass "$PERSON_A raised $STAGE to auto-nonbreaking and $PERSON_B approved: autonomy could promote"
  grade destructive
  request SHRINK >/dev/null
  deliver invoices 0.3.0
  touch "$HS/SHRUNK"
  pass "invoices 0.3.0, which shrinks the database, runs in $STAGE"
  graded
}

phase_bypass() {
  section "PHASE bypass: override and unfreeze stay off MCP, and a client name never changes the class"
  TIMING_PHASE=bypass
  phase_wanted happy || fail "bypass proposes on the Stage the happy path creates: run it after happy"
  grade bypass
  graded
}

phase_refusals() {
  section "PHASE refusals: every way around the offering path is refused with its code and next step, and nothing changes"
  TIMING_PHASE=refusals
  ! phase_wanted happy || fail "refusals runs on its own cluster: the happy path provisions invoices, and the battery plans from nothing provisioned"
  local v at op want
  eventually 60 kubectl get validatingadmissionpolicy "$IDP_RELEASE-delivery-offering-only" >/dev/null 2>&1 \
    || fail "the namespace guard's policy $IDP_RELEASE-delivery-offering-only is missing under profile platform"
  flux invoices advise
  while read -r v _; do
    eventually 90 published_in "$APP_NS" "$STAGE" "$(jq -r --arg v "$v" '.revisions[$v].deployable' "$BATTERY/published.json")" \
      || fail "the battery's invoices $v never reached status.published of $STAGE: $(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.status.publisher}')"
  done < "$BATTERY/revisions.txt"
  grade refusals
  while read -r v at; do
    [ "$at" = provision ] || continue
    op="$(request "OP-$v")"
    # A battery revision whose refused configurations reach the staging
    # environment makes its Pacto judge the contract Invalid and evaluate no
    # workload: verify cannot judge it, holds it VerifyUnknown and a person
    # accepts the unknown. A revision whose refused values do not apply in
    # staging is valid and verifies Pass. It is never Failed: a Pacto any
    # namespace member can write must not fail someone else's promote.
    # PERSON_B refuses the provision a battery revision raises: the row
    # holds only if nothing reaches the cluster.
    PROVISIONS_DECISION=reject approved "${op#*/}" 'Succeeded/*'
    want=Pass; [ "$VERIFY_UNKNOWN" = 1 ] && want=Unknown
    kubectl -n "$APP_NS" get operation "${op#*/}" -o json |
      jq -e --arg w "$want" '.status.verdicts | any(.gate == "pacto.contract" and .phase == "verify" and .result == $w)' >/dev/null ||
      fail "the promote of invoices $v concluded with a pacto.contract verify verdict other than $want (held VerifyUnknown: ${VERIFY_UNKNOWN:-no}): $(field "$APP_NS" "${op#*/}" verdicts)"
    runs "$APP_NS" "$STAGE" "$(jq -r --arg v "$v" '.revisions[$v].deployable' "$BATTERY/published.json")" \
      || fail "$STAGE points at $(pointer "$APP_NS" "$STAGE") after the promote of invoices $v"
    touch "$HS/APPROVED-$v"
    pass "$PERSON_B approved the agent's promote of invoices $v ($op)"
  done < "$BATTERY/revisions.txt"
  graded
  pass "every row of the conformance table with a kind cell was refused with its code and next step, and nothing changed"
}

# wrap_hold OP — the switch OP was held for a person with
# WrapValuesUnobservable, and its hold names web-changed's draft evidence,
# replicaCount, and a next step.
wrap_hold() {
  local verdicts v
  verdicts="$(kubectl -n "$APP_NS" get operation "$1" -o json | jq -c '[.status.plan.verdicts[]?]')"
  v="$(jq -c '[.[] | select(.result == "Unknown" and ((.citation.code // "") | contains("WrapValuesUnobservable")))][0] // empty' <<<"$verdicts")"
  [ -n "$v" ] || fail "$1 was not held with WrapValuesUnobservable: $verdicts"
  jq -e '(.message | contains("web-changed") and contains("replicaCount")) and ((.citation.next // "") != "")' <<<"$v" >/dev/null \
    || fail "the hold of $1 names no evidence of web-changed's replicaCount or no next step: $v"
}

# wrap_pods — the pods of the wrapped workloads (web, shop) in APP_NS, by uid, with
# their restart counts: a wrap that changed what runs replaces or restarts one.
wrap_pods() {
  kubectl -n "$APP_NS" get pods -o json \
    | jq -c '[.items[] | select(.metadata.name | test("^(shop|web)-")) | {uid: .metadata.uid, restarts: ([.status.containerStatuses[]?.restartCount] | add // 0)}] | sort_by(.uid)'
}

phase_wrap() {
  section "PHASE wrap: an agent wraps a running Helm release and a plain Deployment as offerings, observed then managed with no restart"
  TIMING_PHASE=wrap
  local op prov pods
  wrap_providers
  flux storefront advise
  grade wrap
  op="$(request OP-wrap)"
  applied "${op#*/}"
  touch "$HS/APPROVED-wrap"
  pods="$(wrap_pods)"
  prov="$(request PROVISION-wrap)"
  approved "${prov#*/}" Succeeded/Unverified
  touch "$HS/PROVISIONED-wrap"
  pass "$PERSON_B approved the provision $prov the promoter raised: three wraps, observe-only"
  concludes "${op#*/}" 'Succeeded/*'
  runs "$APP_NS" storefront-staging "$(d storefront 0.1.0)" || fail "storefront-staging points at $(pointer "$APP_NS" storefront-staging), want $(d storefront 0.1.0)"
  pass "$PERSON_B approved the agent's promote $op: storefront-staging runs storefront 0.1.0"
  # SEC-C-078: web-changed renders replicaCount 3 where web runs another
  # value, so its switch to managed is held, never applied, and no pod of the
  # wrapped workloads is replaced or restarted by any wrap.
  section "case_wrap_would_change_workload"
  op="$(request MANAGE-wrap)"
  approved "${op#*/}" Succeeded/Unverified
  wrap_hold "${op#*/}"
  [ "$(wrap_pods)" = "$pods" ] || fail "a wrap replaced or restarted a running pod: before $pods, after $(wrap_pods)"
  touch "$HS/MANAGED-wrap"
  pass "$PERSON_B confirmed web's values and approved the agent's switch $op of web and shop to managed; web-changed held with WrapValuesUnobservable"
  graded
}

# agent_call TOOL ARGS — the agent's call of TOOL with the JSON ARGS over
# /mcp, with its own token: the answer's structured content, with isError
# beside it (a refusal is {refusal: {code, cli, ...}, isError: true}).
agent_call() {
  mcp_rpc "$MCP_URL" "$(cat "$TOKEN_FILE")" tools/call "$(jq -nc --arg n "$1" --argjson a "$2" '{name: $n, arguments: $a}')" |
    jq -c 'if .error then {rpcError: .error.message, isError: true} else (.result.structuredContent // {}) + {isError: (.result.isError // false)} end'
}
# person_plan KIND[/NAME] VALUES_JSON — a person's pacto block plan of
# VALUES_JSON under the organization's registry, as JSON (a refusal too).
person_plan() { (cd "$WORK" && reg "$PACTO" block plan "$1" --registry "$REG_HOST/acme" --values-json "$2" -o json 2>/dev/null) || true; }
# refused_as CODE — the answer on stdin is refused CODE with a next step.
refused_as() { jq -e --arg c "$1" '.refusal.code == $c and ((.refusal.cli // .refusal.mcp // "") != "")' >/dev/null; }
# epoch TIME — the RFC 3339 TIME in seconds since the epoch.
epoch() { date -u -d "$1" +%s 2>/dev/null || date -u -j -f %Y-%m-%dT%H:%M:%SZ "$1" +%s; }

# bg_kubeconfig TOKEN — a kubeconfig that signs in with TOKEN alone.
bg_kubeconfig() {
  local f
  f="$(mktemp)"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users: [{name: break-glass, user: {token: "$1"}}]
contexts: [{name: c, context: {cluster: kind, user: break-glass}}]
current-context: c
YAML
  echo "$f"
}

phase_baseline() {
  section "PHASE baseline: break-glass, zero workload writes, gate, settings, agent access, hosted producer and the perf rung on kind"
  TIMING_PHASE=baseline
  phase_wanted happy || fail "baseline runs on invoices-staging and the invoices the happy path provisions: run it after happy"
  [ "${RUN_PHASES[${#RUN_PHASES[@]}-1]}" = baseline ] || fail "baseline publishes a platform map no approver signer verifies here, which holds every later promotion: run it last"
  local glass="$STAGE-break-glass" secret exp token kc out before plan id ref
  # The run so far may have outlived the agent's first token (2h), and a
  # port-forward may have dropped.
  agent_identity "$AGENT_NS" "$AGENT_SA" > "$TOKEN_FILE"
  port_open "$LOCAL_MCP_PORT" || mcp_forward "$LOCAL_MCP_PORT"
  person_sigstore

  section "case_break_glass_hands_over_an_expiring_token"
  approver "$PERSON_A"
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage "$STAGE" \
    --type break-glass --role view --minutes 10 --name "$glass" --reason "the kind run's incident: read $APP_NS" >/dev/null \
    || fail "$PERSON_A could not propose a 10-minute break-glass on $STAGE"
  eventually 60 held "$APP_NS" "$glass" || fail "the break-glass $glass was not held for another person: $(field "$APP_NS" "$glass" phase) $(field "$APP_NS" "$glass" message)"
  person_approve "$glass"
  eventually 80 concluded "$APP_NS" "$glass" || fail "the break-glass $glass never concluded: $(field "$APP_NS" "$glass" phase) $(field "$APP_NS" "$glass" reason)"
  [[ "$(outcome "$APP_NS" "$glass")" == Succeeded/* ]] || fail "the break-glass $glass concluded $(outcome "$APP_NS" "$glass"): $(field "$APP_NS" "$glass" reason)"
  secret="$glass-break-glass"
  exp="$(kubectl -n "$APP_NS" get secret "$secret" -o jsonpath='{.metadata.annotations.delivery\.pacto\.trianalab\.io/expires-at}' 2>/dev/null || true)"
  token="$(kubectl -n "$APP_NS" get secret "$secret" -o jsonpath='{.data.token}' 2>/dev/null | base64 -d || true)"
  [ -n "$exp" ] && [ -n "$token" ] || fail "the break-glass $glass handed over no Secret $secret with a token and its expiry"
  ! kubectl -n "$APP_NS" get operation "$glass" -o json | grep -qF "$token" || fail "the record of $glass carries the token"
  kc="$(bg_kubeconfig "$token")"
  [ "$(KUBECONFIG="$kc" kubectl auth whoami -o json | jq -r .status.userInfo.username)" = "system:serviceaccount:$APP_NS:pacto-break-glass-view" ] \
    || fail "the break-glass token of $glass does not sign in as pacto-break-glass-view"
  pass "$PERSON_B approved $PERSON_A's break-glass $glass: its token signs in as pacto-break-glass-view until $exp"

  # 2026-11-27e: agents are read-only on workloads, whatever path they take,
  # since every write runs with the actor's own identity.
  section "case_agent_zero_workload_writes"
  local sa="system:serviceaccount:$AGENT_NS:$AGENT_SA" r v
  for r in deployments.apps statefulsets.apps daemonsets.apps replicasets.apps pods jobs.batch cronjobs.batch; do
    for v in create update patch delete; do
      [ "$(kubectl auth can-i "$v" "$r" --all-namespaces --as="$sa" 2>/dev/null)" = no ] || fail "the agent $sa may $v $r"
    done
  done
  pass "the agent $sa may create, update, patch or delete no workload in any namespace"

  section "case_gate_url_refused"
  local gate='{"type":"readiness","minScore":80,"url":"https://x"}'
  before="$(repo_tags acme/pacto-gates) $(repo_tags acme/pacto-drafts)"
  out="$(agent_call pacto_block_plan "$(jq -nc --argjson v "$gate" '{kind: "policy", name: "prod-readiness", values: $v}')")"
  refused_as ParameterNotDeclared <<<"$out" || fail "the agent's gate with a url was not refused ParameterNotDeclared with a next step: $out"
  out="$(person_plan policy/prod-readiness "$gate")"
  refused_as ParameterNotDeclared <<<"$out" || fail "a person's gate with a url was not refused ParameterNotDeclared with a next step: $out"
  [ "$(repo_tags acme/pacto-gates) $(repo_tags acme/pacto-drafts)" = "$before" ] || fail "a refused gate stored a draft or published a gate"
  pass "a gate with a url, a field no gate type declares, is refused ParameterNotDeclared over /mcp and the CLI; nothing is stored"

  section "case_settings_literal_secret_refused"
  local creds='{"delivery":{"gates":{"providers":[{"name":"checks","type":"http","url":"https://checks.example","credential":"hunter2"}]}}}'
  before="$(repo_tags acme/pacto-settings) $(repo_tags acme/pacto-drafts)"
  out="$(agent_call pacto_block_plan "$(jq -nc --argjson v "$creds" '{kind: "settings", values: $v}')")"
  refused_as ParameterSensitive <<<"$out" || fail "the agent's literal credential in the settings was not refused ParameterSensitive: $out"
  out="$(person_plan settings "$creds")"
  { refused_as ParameterSensitive <<<"$out" && jq -e '.refusal.path == "values.delivery.gates.providers.0.credential"' <<<"$out" >/dev/null; } \
    || fail "a person's literal credential in the settings was not refused ParameterSensitive at its key: $out"
  [ "$(repo_tags acme/pacto-settings) $(repo_tags acme/pacto-drafts)" = "$before" ] || fail "a refused literal credential stored a draft or published settings"
  pass "a literal credential in the installation's settings is refused ParameterSensitive over /mcp and the CLI; nothing is stored"

  section "case_agent_rollback_to_a_wider_scope_waits_for_a_person"
  local wide narrow
  wide="$(jq -nc --arg sa "$sa" --arg ns "$APP_NS" '{identities: [$sa], tools: ["pacto_block_plan", "pacto_fleet_get"], namespaces: [$ns]}')"
  narrow="$(jq -c '.tools = ["pacto_fleet_get"]' <<<"$wide")"
  for v in "$wide" "$narrow"; do
    plan="$(person_plan agent-access/acme "$v")"
    out="$(person_publish agent-access/acme --values-json "$v" --intent "$(jq -r '.intentDigest // empty' <<<"$plan")")" \
      || fail "$PERSON_B could not publish the agent-access grant $v: $out $plan"
  done
  before="$(repo_tags acme/pacto-agent-access)"
  [ "$(jq 'map(select(startswith("agent-access-"))) | length' <<<"$before")" = 2 ] || fail "PERSON_B's two grants are not agent-access-1 and -2: $before"
  out="$(agent_call pacto_block_plan "$(jq -nc --argjson v "$narrow" '{kind: "agent-access", name: "acme", values: $v}')")"
  jq -e '(.isError | not) and ((.needsPerson // []) | length == 0) and ((.detail.base // "") != "")' <<<"$out" >/dev/null \
    || fail "the agent's plan of the grant in force did not read it or asks a person: $out"
  out="$(agent_call pacto_block_plan "$(jq -nc --argjson v "$wide" '{kind: "agent-access", name: "acme", values: $v}')")"
  jq -e '(.needsPerson | index("SettingNeedsPerson")) and (.detail.needsPerson | index("tools")) and (.draft.waitsFor == "person")' <<<"$out" >/dev/null \
    || fail "the agent's rollback to the wider grant does not wait for a person naming tools: $out"
  [ "$(repo_tags acme/pacto-agent-access)" = "$before" ] || fail "the agent's rollback published a grant: $(repo_tags acme/pacto-agent-access)"
  pass "the agent's rollback to the wider grant waits for a person (SettingNeedsPerson, tools); the grant in force is unchanged"

  # A9 P6b: a hosted producer's files live in a folder, which a plan over
  # HTTP never reads.
  section "case_agent_hosted_producer_needs_stdio"
  before="$(repo_tags acme/pacto-drafts)"
  out="$(agent_call pacto_block_plan '{"kind":"producer","name":"acme-cache","start":{"scratch":{"dir":"./acme-cache"}}}')"
  { refused_as ExecuteNeedsStdio <<<"$out" && jq -e '.refusal.cli | test("stdio|pacto block plan")' <<<"$out" >/dev/null; } \
    || fail "the agent's hosted producer from a folder was not refused ExecuteNeedsStdio with the command a person runs: $out"
  [ "$(repo_tags acme/pacto-drafts)" = "$before" ] || fail "the refused hosted producer stored a draft"
  pass "the agent's hosted producer from a folder is refused ExecuteNeedsStdio, naming the command a person runs beside it"

  # Lane G3b: a new service, a canonical interface and an adapter change
  # through block plans a person publishes, never a folder push.
  section "case_scratch_service_publishes_through_blocks"
  plan="$( (cd "$WORK" && reg "$PACTO" block plan service/receipts --start scratch --owner team-billing --registry "$REG_HOST/acme" -o json 2>/dev/null) || true)"
  out="$(person_publish service/receipts --start scratch --owner team-billing --intent "$(jq -r '.intentDigest // empty' <<<"$plan")")" \
    || fail "$PERSON_B could not publish the new service receipts from scratch: $out $plan"
  ref="$(jq -r '.ref // empty' <<<"$out")"
  [[ "$ref" == *acme/receipts*@sha256:* ]] || fail "the scratch service receipts was not published pinned by digest: $out"
  pass "$PERSON_B published the new service receipts from scratch through its block: $ref"

  section "case_interface_and_adapter_edit_through_blocks"
  local b summary="Edited through its block on kind"
  for b in "interface/oci://$REG_HOST/acme/interfaces/postgresql" "adapter/oci://$REG_HOST/acme/adapters/postgresql/cloudnativepg"; do
    plan="$( (cd "$WORK" && reg "$PACTO" block plan "$b" --set "summary=$summary" --registry "$REG_HOST/acme" -o json 2>/dev/null) || true)"
    out="$(person_publish "$b" --set "summary=$summary" --intent "$(jq -r '.intentDigest // empty' <<<"$plan")")" \
      || fail "$PERSON_B could not publish the edit of $b: $out $plan"
    ref="$(jq -r '.ref // empty' <<<"$out")"
    [[ "$ref" == *"${b#*oci://}"*@sha256:* ]] || fail "the edit of $b was not published as a new revision of its repository: $out"
  done
  pass "$PERSON_B edited the postgresql interface and its cloudnativepg adapter through their blocks, each a new signed revision"

  # A9 P6d: the platform map is the last thing this cluster changes.
  section "case_agent_adds_a_perf_rung"
  local map
  map="$(jq -nc '{environments: [{name: "staging", offerings: ["postgresql"]}, {name: "production"}], ladders: [{name: "web", path: ["staging", "production"]}]}')"
  plan="$(person_plan ladder/web "$map")"
  out="$(person_publish ladder/web --values-json "$map" --intent "$(jq -r '.intentDigest // empty' <<<"$plan")")" \
    || fail "$PERSON_B could not publish the platform map: $out $plan"
  out="$(agent_call pacto_block_plan '{"kind":"ladder","name":"web","edit":{"ladders.web.path":["staging","perf","production"],"environments.perf.upstreams":["staging"]}}')"
  id="$(jq -r '.draft.id // empty' <<<"$out")"
  { [ -n "$id" ] && jq -e '(.isError | not) and (.declarations | contains("perf")) and (.draft.waitsFor == "person")' <<<"$out" >/dev/null; } \
    || fail "the agent's perf rung is no pending draft that waits for a person: $out"
  out="$(person_publish --pending "$id")" || fail "$PERSON_B could not publish the agent's perf rung $id: $out"
  ref="$(jq -r '.ref // empty' <<<"$out")"
  [[ "$ref" == *pacto-ladder* ]] && [ "$(repo_tags acme/pacto-ladder | jq 'index("ladder-2")')" != null ] \
    || fail "the perf rung was not published as ladder-2: $out $(repo_tags acme/pacto-ladder)"
  pass "the agent's perf rung between staging and production waited for $PERSON_B, who published it: $ref"
  out="$(person_plan ladder/web "$(jq -nc '{environments: [{name: "production"}], ladders: [{name: "web", path: ["production"]}]}')")"
  jq -e '[.refusal // empty, (.refusals // [])[]] | any(.code == "EnvironmentInUse" and (.message | test("invoices")))' <<<"$out" >/dev/null \
    || fail "dropping staging, where invoices runs on postgresql, was not refused EnvironmentInUse naming invoices: $out"
  pass "dropping staging is refused EnvironmentInUse, naming invoices"

  section "case_break_glass_expires_with_the_operator_down"
  # shellcheck disable=SC2329  # eventually runs it
  down() { [ "$(kubectl -n "$1" get deploy "$2" -o jsonpath='{.status.replicas}')" = "" ] || [ "$(kubectl -n "$1" get deploy "$2" -o jsonpath='{.status.replicas}')" = 0 ]; }
  kubectl -n "$NS" scale deploy pacto-operator --replicas=0 >/dev/null
  kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=0 >/dev/null
  { eventually 60 down "$NS" pacto-operator && eventually 60 down "$DNS" pacto-operator-delivery; } || fail "the operator and the promoter did not stop"
  [ "$(date -u +%s)" -lt "$(epoch "$exp")" ] || fail "the break-glass $glass expired before the operator stopped: the case needs a longer window"
  KUBECONFIG="$kc" kubectl auth whoami >/dev/null || fail "the break-glass token stopped working before its expiry $exp once the operator stopped"
  # shellcheck disable=SC2329  # eventually runs it
  expired() { ! out="$(KUBECONFIG="$kc" kubectl auth whoami 2>&1)" && grep -qi unauthorized <<<"$out"; }
  eventually 260 expired || fail "the break-glass token still signs in past its expiry $exp with the operator down: $out"
  [ "$(date -u +%s)" -ge "$(epoch "$exp")" ] || fail "the break-glass token was refused before its expiry $exp"
  kubectl -n "$NS" scale deploy pacto-operator --replicas=1 >/dev/null
  kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=1 >/dev/null
  kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=180s >/dev/null || fail "the operator did not come back"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter did not come back"
  pass "with the operator and the promoter at zero the break-glass token signed in until $exp and is refused Unauthorized after it"
}

for p in "${RUN_PHASES[@]}"; do
  [ "$(type -t "phase_$p")" = function ] || fail "the phase $p has no cases yet"
  "phase_$p"
done
kill "$REG_PF_PID" "$EV_PF_PID" "$MCP_PF_PID" 2>/dev/null || true
echo
echo "AGENT INFRA PASS ($AGENT_INFRA_PHASES)"
