#!/usr/bin/env bash
# Helpers the scenarios that drive Pacto as an agent share (agent-infra.sh and
# the evaluation that reuses it), plus the two CI steps every scenario that
# publishes crafted revisions takes. Source it after lib.sh; the person and
# MCP helpers also need delivery-lib.sh (approve, person_init) and
# idp-catalog-lib.sh (reg, approver, repo_tags, LREG).
#
# The identities:
#   - the agent, a ServiceAccount (agent_identity): it reads and proposes over
#     the dashboard's /mcp with its own token and holds no write role;
#   - PERSON_A, the person the agent names in on_behalf_of;
#   - PERSON_B, a different person who accepts drafts and approves, so an
#     approval is never the proposer's own (OwnChange never trips).
#
# sign_as_ci runs ONCE per run: keylesssign's private Sigstore lives for one
# call, so a second call makes a trusted root the installation does not hold.
# Publish every crafted revision first, then sign them all together.

AGENT_LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC2034  # read by the scenarios that source this file
PERSON_A=alice
# shellcheck disable=SC2034
PERSON_B=carol

# agent_identity NS SA — the ServiceAccount SA in NS, bound in $APP_NS to
# view, the chart's Pacto viewer and delivery agent roles (it reads, plans and
# proposes; it approves nothing); prints a token for the pacto-dashboard
# audience and the cluster's own, so the dashboard offers it the delivery
# tools.
agent_identity() {
  local aud r
  kubectl create namespace "$1" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$1" create serviceaccount "$2" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  for r in view pacto-operator-viewer pacto-operator-delivery-agent; do
    kubectl -n "$APP_NS" create rolebinding "$2-$r" --clusterrole="$r" --serviceaccount="$1:$2" --dry-run=client -o yaml \
      | kubectl apply -f - >/dev/null
  done
  aud="$(kubectl -n "$1" create token "$2" --duration 10m |
    jq -rR 'split(".")[1] | gsub("-";"+") | gsub("_";"/") | @base64d | fromjson | .aud[0]')"
  [ -n "$aud" ] || fail "could not read the cluster's API audience from a ServiceAccount token"
  kubectl -n "$1" create token "$2" --audience pacto-dashboard --audience "$aud" --duration 2h
}

# person_accept_draft REPO VERSION — the newest draft under REPO (in the
# organization's registry) becomes VERSION, as the person who reviewed it
# accepts it. kind holds no interactive Sigstore login, the only signer that
# publishes a version, so the reviewed draft is tagged and sign_as_ci signs
# it as the organization's CI. Prints the digest.
person_accept_draft() {
  local draft
  draft="$(repo_tags "$1" | jq -r '[.[] | select(startswith("draft-"))] | last // empty')"
  [ -n "$draft" ] || fail "$1 holds no draft to accept: $(repo_tags "$1")"
  oras tag --plain-http "$LREG/$1:$draft" "$2" >/dev/null || fail "tagging the reviewed draft $1:$draft $2 failed"
  digest_at "$1" "$2"
}

# person_approve OP — PERSON_B, signed in now, records the Approval for the
# decision OP's plan asks for, through delivery-lib.sh's approve. Call
# approver "$PERSON_B" first (it runs person_init).
person_approve() { approve "$PERSON_B" "$APP_NS" "$APP_NS" "$1"; }

# stage_raise TO — raise the Stage $STAGE in $APP_NS one level to TO the way
# a team does: PERSON_A proposes the autonomy operation with the CLI and
# PERSON_B, of the running service's team, approves it. Call approver for
# both first.
stage_raise() {
  local name="$STAGE-to-$1"
  # Every grant of an automatic level is a signed record: the recorder must
  # be writing the Stage's records first.
  # shellcheck disable=SC2329  # eventually runs it
  recording() { [ "$(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.status.conditions[?(@.type=="RecordStoreReady")].status}')" = True ]; }
  eventually 60 recording || fail "the recorder never wrote $STAGE's records, so no automatic level can be granted"
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage "$STAGE" \
    --type autonomy --to "$1" --name "$name" --reason "the kind run raises $STAGE to $1" >/dev/null \
    || fail "$PERSON_A could not propose raising $STAGE to $1"
  eventually 60 held "$APP_NS" "$name" || fail "$name was not held for a person: $(field "$APP_NS" "$name" phase) $(field "$APP_NS" "$name" message)"
  person_approve "$name"
  eventually 60 concluded "$APP_NS" "$name" || fail "$name never concluded: $(field "$APP_NS" "$name" phase) $(field "$APP_NS" "$name" reason)"
  [[ "$(outcome "$APP_NS" "$name")" == Succeeded/* ]] || fail "$name concluded $(outcome "$APP_NS" "$name"): $(field "$APP_NS" "$name" message)"
  [ "$(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.status.level}')" = "$1" ] \
    || fail "$STAGE is on $(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.status.level}'), want $1"
}

# stage_create NS SERVICE ENV LEVEL — the Stage SERVICE-ENV in NS moving the
# OCIRepository SERVICE (flux, idp-catalog-lib.sh) to the deploy artifacts
# under $REG_HOST/acme/apps/SERVICE, starting at autonomy LEVEL.
stage_create() {
  kubectl apply -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: $2-$3, namespace: $1}
spec:
  service: {name: $2}
  environment: $3
  applyRef: {kind: OCIRepository, name: $2}
  workload: {kind: Deployment, name: $2}
  candidates: {registry: {repository: "$REG_HOST/acme/apps/$2"}}
  startLevel: $4
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 20s}}
YAML
}

# mcp_forward PORT — forward the dashboard to 127.0.0.1:PORT; sets MCP_URL
# (its /mcp endpoint) and MCP_PF_PID. Call it directly, not in $(...).
mcp_forward() {
  wait_ready pacto-dashboard 180s >/dev/null || fail "the dashboard is not Ready"
  # shellcheck disable=SC2034  # read by the scenario
  MCP_PF_PID="$(pf "$1" svc/pacto-dashboard 3000)" || fail "could not forward the dashboard to 127.0.0.1:$1"
  # shellcheck disable=SC2034
  MCP_URL="http://127.0.0.1:$1/mcp"
}

# infra_fixture_open_xrd — a user XRD whose spec keeps unknown fields (an open
# offering, open-cache) and its Composition.
infra_fixture_open_xrd() { infra_fixture "$AGENT_LIB_DIR/fixtures/agent-infra/open-cache" opencaches.cache.acme.io; }
# infra_fixture_unaccepted_xrd — a closed user XRD nobody accepted
# (redis-cache) and its Composition.
infra_fixture_unaccepted_xrd() { infra_fixture "$AGENT_LIB_DIR/fixtures/redis-cache" rediscaches.cache.acme.io; }
# infra_fixture DIR XRD — apply DIR's Composition and XRD; wait until it is
# Established.
infra_fixture() {
  kubectl apply -f "$1/composition.yaml" >/dev/null || fail "the Composition in $1 was refused"
  eventually 60 kubectl apply -f "$1/xrd.yaml" >/dev/null || fail "the XRD $2 was refused"
  kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$2" --timeout=120s >/dev/null \
    || fail "the XRD $2 never read Established"
}

# push_crafted_bundle DIR REPO TAG — every file in DIR as one bundle layer,
# labelled with the service name, version and pactoVersion DIR/pacto.yaml
# declares, pushed to the forwarded registry as REPO:TAG with oras: a bundle
# pacto check would refuse to publish. Prints the digest.
push_crafted_bundle() {
  local tmp name ver pv digest files
  tmp="$(mktemp -d)"
  pv="$(sed -n 's/^pactoVersion: *"\{0,1\}\([^"]*\)"\{0,1\} *$/\1/p' "$1/pacto.yaml")"
  name="$(awk '/^service:/ { s = 1; next } s && /^[^ ]/ { exit } s && /^  name:/ { gsub(/"/, "", $2); print $2; exit }' "$1/pacto.yaml")"
  ver="$(awk '/^service:/ { s = 1; next } s && /^[^ ]/ { exit } s && /^  version:/ { gsub(/"/, "", $2); print $2; exit }' "$1/pacto.yaml")"
  [ -n "$pv" ] && [ -n "$name" ] && [ -n "$ver" ] || fail "$1/pacto.yaml names no pactoVersion, service.name or service.version"
  (cd "$1" && files=(*) && tar -czf "$tmp/layer.tgz" "${files[@]}")
  jq -nc --arg d "sha256:$(gzip -dc "$tmp/layer.tgz" | openssl dgst -sha256 | awk '{print $NF}')" --arg n "$name" --arg p "$pv" --arg v "$ver" '{architecture: "", os: "",
    rootfs: {type: "layers", diff_ids: [$d]}, config: {Labels: {"io.pacto.name": $n, "io.pacto.pactoVersion": $p, "io.pacto.version": $v}}}' > "$tmp/config.json"
  digest="$(cd "$tmp" && oras push --plain-http --format go-template='{{.digest}}' --config "config.json:application/vnd.docker.container.image.v1+json" \
    "127.0.0.1:${LOCAL_REG_PORT}/$2:$3" "layer.tgz:application/vnd.pacto.bundle.layer.v1.tar+gzip")"
  [ -n "$digest" ] || fail "pushing the crafted $2:$3 resolved no digest"
  echo "$digest"
}

# sign_as_ci REF... — sign every REF (repository@digest in the forwarded
# registry) as the organization's CI ($CI_SUBJECT, repository $SOURCE) with
# $SIGN_BIN, writing the private Sigstore's root to $KEYDIR/trusted_root.json.
# Once per run (see the header); KEYDIR must exist.
sign_as_ci() {
  "$SIGN_BIN" -root "$KEYDIR/trusted_root.json" -registry "127.0.0.1:${LOCAL_REG_PORT}" -subject "$CI_SUBJECT" -repository "$SOURCE" "$@" \
    || fail "signing $* as $CI_SUBJECT failed"
}
