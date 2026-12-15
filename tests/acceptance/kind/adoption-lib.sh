#!/usr/bin/env bash
# Helpers the declarative adoption scenarios share (adoption-argocd.sh and
# adoption-flux.sh, #632): the in-cluster Git host an application is
# delivered from before Pacto switches it to its signed bundle, the service
# published with pacto ci --publish and signed by acme's release workflow, the
# person who approves, and the reads of what the adoption pass recorded.
# gitops-flux.sh and gitops-argocd-sync.sh, with delivery off, use only the
# adoption step helpers (adoption_signer_up, publish_step, adopt_step).
# Sourced after lib.sh and delivery-lib.sh, never executed directly. Reads the
# caller's NS, DNS, APP_NS, REG_HOST, LOCAL_REG_PORT, LOCAL_GIT_PORT, PACTO,
# WORK and PAUSE_IMG.
#
#   git_server_image          build the Git host image on this host
#   git_server_up             run it in $GIT_NS, ready
#   git_push_fixture DIR REPO push DIR's main branch to the bare repository REPO
#   publish_service NAME VER  pacto ci --publish NAME VER, signed keylessly
#   person_approve USER GROUP NS OP   pacto delivery approve as a person

GIT_NS=git
# shellcheck disable=SC2034  # read by the scenarios that source this file
GIT_URL="http://gitserver.${GIT_NS}.svc.cluster.local:8080"
GIT_BASE_IMG=alpine/git:v2.49.1@sha256:c0280cf9572316299b08544065d3bf35db65043d5e3963982ec50647d2746e26
GIT_IMG=localhost:5001/pacto-e2e-gitserver:kind
ADOPT_SOURCE=https://github.com/acme/shop
ADOPT_CI_SUBJECT="$ADOPT_SOURCE/.github/workflows/release.yml@refs/heads/main"

# git_server_image — tests/acceptance/kind/gitserver, built static for the
# node's platform (this host's architecture), in the pinned alpine/git image.
git_server_image() {
  local ctx; ctx="$(mktemp -d)"
  pull_pinned "$GIT_BASE_IMG"
  (cd "$_PACTO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$(go env GOARCH)" go build -o "$ctx/gitserver" ./tests/acceptance/kind/gitserver) \
    || fail "building the Git host failed"
  cp "$_PACTO_ROOT/tests/acceptance/kind/fixtures/gitserver/Dockerfile" "$ctx/"
  docker build -q -t "$GIT_IMG" "$ctx" >/dev/null || fail "building the Git host image failed"
}

# git_server_up — the Git host in $GIT_NS behind Service gitserver:8080.
git_server_up() {
  infra "load the Git host image" load_images "$GIT_IMG"
  kubectl create namespace "$GIT_NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$GIT_NS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: gitserver, labels: {app: gitserver}}
spec:
  replicas: 1
  selector: {matchLabels: {app: gitserver}}
  template:
    metadata: {labels: {app: gitserver}}
    spec:
      containers:
        - name: git
          image: $GIT_IMG
          imagePullPolicy: Never
          ports: [{containerPort: 8080}]
          readinessProbe: {tcpSocket: {port: 8080}, periodSeconds: 2}
---
apiVersion: v1
kind: Service
metadata: {name: gitserver}
spec:
  selector: {app: gitserver}
  ports: [{port: 8080, targetPort: 8080}]
YAML
  kubectl -n "$GIT_NS" rollout status deploy/gitserver --timeout=180s >/dev/null || fail "the Git host never became ready"
}

# git_push_fixture DIR REPO — commit everything in DIR and push it as main to
# REPO.git on the Git host, through a port-forward kept for later pushes.
git_push_fixture() {
  local dir="$1" repo="$2"
  if [ -z "${GIT_PF_PID:-}" ] || ! kill -0 "$GIT_PF_PID" 2>/dev/null; then
    GIT_PF_PID="$(NS="$GIT_NS" pf "$LOCAL_GIT_PORT" svc/gitserver 8080)" || fail "no port-forward to the Git host"
  fi
  curl -sf -X POST "http://127.0.0.1:${LOCAL_GIT_PORT}/init/${repo}.git" >/dev/null || fail "the Git host could not create ${repo}.git"
  [ -d "$dir/.git" ] || git -C "$dir" init -q -b main
  git -C "$dir" add -A
  git -C "$dir" -c user.email=platform@acme.test -c user.name=platform commit -qm "${3:-update}" --allow-empty
  git -C "$dir" push -q -f "http://127.0.0.1:${LOCAL_GIT_PORT}/${repo}.git" main || fail "pushing ${repo}.git failed"
}

# adopt_reg CMD... — CMD with the forwarded registry port as a plain-HTTP
# proxy, so it reaches the registry AS $REG_HOST, outside any CI context (a
# pull-request pipeline refuses to publish).
adopt_reg() {
  env -u GITHUB_ACTIONS -u GITHUB_BASE_REF -u GITHUB_STEP_SUMMARY -u GITHUB_REPOSITORY_OWNER -u ACTIONS_ID_TOKEN_REQUEST_URL \
    -u GITHUB_SERVER_URL -u GITHUB_REPOSITORY -u GITLAB_CI -u CI_MERGE_REQUEST_DIFF_BASE_SHA -u CI_PROJECT_URL -u SIGSTORE_ID_TOKEN \
    HTTP_PROXY="http://127.0.0.1:${LOCAL_REG_PORT}" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" COSIGN_PASSWORD="" "$@"
}

# render_service NAME VERSION OUT — the manifests NAME's deploy artifact holds
# at VERSION (its render.sh), written to OUT: what the Git repository applies
# before the switch, byte for byte.
render_service() {
  mkdir -p "$3"
  PACTO_OUT="$3" PACTO_VERSION="$2" "$WORK/shop/$1/render.sh"
}

# publish_service NAME VERSION — NAME VERSION published with pacto ci --publish
# into $REG_HOST/acme (bundle acme/NAME, deploy artifact acme/apps/NAME, a
# Deployment and its Pacto), then signed keylessly as acme's release workflow
# on main. Sets BUNDLE and DEPLOY to the two digests.
publish_service() {
  local repo="$WORK/shop" d="$WORK/shop/$1" out
  mkdir -p "$d"
  [ -s "$WORK/sign.pem" ] || openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/sign.pem" 2>/dev/null \
    || fail "openssl could not make the publish key"
  cp "$WORK/sign.pem" "$d/sign.pem"
  printf 'sign.pem\nrender.sh\n' > "$d/.pactoignore"
  cat > "$d/render.sh" <<SH
#!/bin/sh
set -e
cat > "\$PACTO_OUT/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1}
spec:
  replicas: 1
  selector: {matchLabels: {app: $1}}
  template:
    metadata: {labels: {app: $1}, annotations: {version: "\$PACTO_VERSION"}}
    spec:
      containers: [{name: app, image: "${PAUSE_IMG%@*}"}]
YAML
cat > "\$PACTO_OUT/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://${REG_HOST}/acme/$1:\$PACTO_VERSION"}
  target: {workloadRef: {name: $1, kind: Deployment}}
YAML
SH
  chmod +x "$d/render.sh"
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: $1
  version: $2
  owner: {team: team-$1, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
publish:
  bundle: oci://${REG_HOST}/acme/$1
  deploy: manifests
  artifacts:
    - name: manifests
      type: manifests
      ref: oci://${REG_HOST}/acme/apps/$1
      build: {command: [./render.sh]}
  sign: {key: sign.pem, transparencyLog: false}
YAML
  [ -d "$repo/.git" ] || git -C "$repo" init -q
  git -C "$repo" add -A
  git -C "$repo" -c user.email=ci@e.com -c user.name=ci commit -qm "$1 $2"
  out="$(cd "$repo" && adopt_reg "$PACTO" ci --publish --registry "$REG_HOST/acme" 2>&1)" || { echo "$out" >&2; fail "pacto ci --publish of $1 $2 failed"; }
  BUNDLE="$(oras resolve --plain-http "127.0.0.1:${LOCAL_REG_PORT}/acme/$1:$2" 2>/dev/null || true)"
  DEPLOY="$(oras resolve --plain-http "127.0.0.1:${LOCAL_REG_PORT}/acme/apps/$1:$2" 2>/dev/null || true)"
  [ -n "$BUNDLE" ] && [ -n "$DEPLOY" ] || { echo "$out" >&2; fail "pacto ci --publish left no bundle or deploy artifact for $1 $2"; }
  "$SIGN_BIN" -root "$KEYDIR/trusted_root.json" -registry "127.0.0.1:${LOCAL_REG_PORT}" -subject "$ADOPT_CI_SUBJECT" -repository "$ADOPT_SOURCE" \
    "acme/$1@$BUNDLE" "acme/apps/$1@$DEPLOY" || fail "signing $1 $2 failed"
}

# person_approve USER GROUP NS OP — USER, a person in GROUP with a fresh
# login, approves OP with pacto delivery approve; prints the Approval's name,
# the record id every later write follows, once OP's status records it: the
# approve returns before the promoter appends the record (adoption-flux read
# it at once and got none).
person_approve() {
  local kc out; kc="$(person_kubeconfig "$1" "$2")"
  out="$(KUBECONFIG="$kc" "$PACTO" delivery approve "$4" -n "$3" --delivery-namespace "$DNS" --keyless=false \
    --decision approve --note "the adoption kind run approves" 2>&1)" || fail "$1 could not approve $3/$4: $out"
  # shellcheck disable=SC2329  # eventually runs it
  recorded() { [ -n "$(approval_of "$3" "$4" "$1")" ]; }
  eventually 30 recorded "$@" || true
  approval_of "$3" "$4" "$1"
}
# approval_of NS OP USER — the name of USER's approval OP's status records.
approval_of() {
  kubectl -n "$1" get operation "$2" -o json | jq -r --arg u "$3" '[.status.approvals[]? | select(.by == $u and .decision == "approve")][0].name // empty'
}

# placements_adoptions — what the last adoption pass recorded per declared
# object, private to the promoter and admins.
placements_adoptions() { kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.adoptions\.json}' 2>/dev/null || true; }
# adoption_of KIND NS NAME — the one record of that object, {} when none.
adoption_of() {
  placements_adoptions | jq -c --arg k "$1" --arg n "$2" --arg m "$3" \
    '[.[]? | select(.object.kind == $k and .object.namespace == $n and .object.name == $m)][0] // {}' 2>/dev/null || echo '{}'
}
# switch_op NS STAGE TYPE — the open or newest adopt or release of STAGE.
switch_op() {
  ops "$1" | jq -r --arg s "$2" --arg t "delivery.pacto.trianalab.io/$3" \
    '[.items[] | select(.spec.stage == $s and .spec.type == $t)] | sort_by(.metadata.creationTimestamp) | last | .metadata.name // empty'
}
has_switch_op() { [ -n "$(switch_op "$@")" ]; }
# adopted_cond NS STAGE — the Stage's Adopted condition as reason/status.
adopted_cond() {
  kubectl -n "$1" get stage "$2" -o json 2>/dev/null | jq -r '[.status.conditions[]? | select(.type == "Adopted")][0] | "\(.reason)/\(.status)"'
}
# block_plan ARGS... — pacto block plan, read-only, as the cluster admin.
block_plan() { "$PACTO" block plan "$@" 2>/dev/null; }
# b64url TEXT — TEXT in unpadded base64url, a JWT segment.
b64url() { printf '%s' "$1" | base64 | tr -d '=\n' | tr '/+' '_-'; }

# adoption_signer_up — a private Sigstore that serves while alice signs
# (keylesssign -serve, root in $WORK/settings-root.json), and the operator
# taking its issuer as an approver signer: it applies an adoption step or a
# settings declaration only once a person it names signed it. Sets
# SETTINGS_ISSUER, SIGNERS, ALICE_TOKEN, SS_PID, FULCIO_URL and TSA_URL.
adoption_signer_up() {
  SETTINGS_ISSUER=https://idp-settings.acme.test
  "$SIGN_BIN" -root "$WORK/settings-root.json" -serve "$WORK/sigstore.env" >"$WORK/sigstore.log" 2>&1 &
  # shellcheck disable=SC2034  # the scenario kills it when it ends
  SS_PID=$!
  # shellcheck disable=SC2329  # eventually runs it
  sigstore_up() { [ -s "$WORK/sigstore.env" ]; }
  eventually 30 sigstore_up || fail "the private Sigstore never served: $(cat "$WORK/sigstore.log")"
  # shellcheck disable=SC1091  # written by keylesssign -serve above
  . "$WORK/sigstore.env"
  SIGNERS="$(jq -nc --arg i "$SETTINGS_ISSUER" --rawfile r "$WORK/settings-root.json" '[{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
  helm upgrade pacto-operator "$OP_CHART" -n "$NS" --reuse-values --set-json "delivery.identities.signers=$SIGNERS" --wait --timeout 300s >/dev/null \
    || fail "the operator did not take alice's approver signer"
  ALICE_TOKEN="e30.$(b64url "{\"sub\":\"alice@acme.test\",\"email\":\"alice@acme.test\",\"email_verified\":\"true\",\"iss\":\"$SETTINGS_ISSUER\"}").sig"
}

# publish_step KIND NS NAME STEP — alice plans the adoption step STEP (gate,
# oci or revert) of KIND NS/NAME and publishes it, signed keylessly, to
# <registry>/pacto-adoptions, the operator's registry value ($ADOPT_REGISTRY,
# $REG_HOST/acme unless set); prints the publish answer, or the plan when it
# refuses, as JSON (refusal_code reads either).
# The operator applies the step to the object's annotations: admission
# refuses them from anyone else (WrittenOutsideBlock).
publish_step() {
  local plan intent reg="${ADOPT_REGISTRY:-$REG_HOST/acme}"
  plan="$(adopt_reg "$PACTO" block plan "adoption/$3" -n "$2" --kind "$1" --step "$4" --registry "$reg" -o json 2>/dev/null || true)"
  intent="$(jq -r '.intentDigest // empty' <<<"$plan" 2>/dev/null)"
  if [ -z "$intent" ] || jq -e '((.refusals // []) + (.detail.refusals // [])) | length > 0' <<<"$plan" >/dev/null 2>&1; then
    printf '%s\n' "$plan"
    return 0
  fi
  adopt_reg env SIGSTORE_ID_TOKEN="$ALICE_TOKEN" "$PACTO" block publish "adoption/$3" -n "$2" --kind "$1" --step "$4" \
    --registry "$reg" --intent "$intent" --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url "" \
    --trusted-root "$WORK/settings-root.json" -o json 2>&1 || true
}

# refusal_code JSON — the code of the refusal a publish answer or a plan
# carries, empty when none.
refusal_code() { jq -r '.refusal.code // .refusals[0].code // .detail.refusals[0].code // empty' <<<"$1" 2>/dev/null; }

# step_annotations KIND NS NAME — the object's gate and delivery annotations
# as GATE/DELIVERY, each empty when unset.
step_annotations() {
  local res
  case "$1" in
    Application) res=applications.argoproj.io ;;
    Kustomization) res=kustomizations.kustomize.toolkit.fluxcd.io ;;
    *) res=helmreleases.helm.toolkit.fluxcd.io ;;
  esac
  kubectl -n "$2" get "$res" "$3" -o json 2>/dev/null \
    | jq -r '.metadata.annotations // {} | "\(.["pacto.trianalab.io/gate"] // "")/\(.["pacto.trianalab.io/delivery"] // "")"'
}

# adopt_step KIND NS NAME STEP WANT — publish_step, then wait until the
# operator applied it: the object's annotations read WANT (GATE/DELIVERY).
adopt_step() {
  local out
  out="$(publish_step "$1" "$2" "$3" "$4")"
  jq -e '.ref // empty' <<<"$out" >/dev/null 2>&1 || fail "alice could not publish the $4 step of $1 $2/$3: $out"
  # shellcheck disable=SC2329  # eventually runs it
  stepped() { [ "$(step_annotations "$1" "$2" "$3")" = "$5" ]; }
  eventually 120 stepped "$@" || fail "the operator did not apply the $4 step of $1 $2/$3: annotations $(step_annotations "$1" "$2" "$3"), want $5"
}

# status_json SERVICE NS — pacto delivery status as JSON.
status_json() { "$PACTO" delivery status --service "$1" -n "$2" --delivery-namespace "$DNS" --output-format json 2>/dev/null; }
# mcp_delivery_status SERVICE NS — pacto_delivery_status over pacto mcp
# --delivery on stdio, the ambient cluster; prints the tool's text answer.
mcp_delivery_status() {
  { printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"kind","version":"1"}}}' \
      '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
      "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"pacto_delivery_status\",\"arguments\":{\"service\":\"$1\",\"namespace\":\"$2\"}}}"
    sleep 10; } | "$PACTO" mcp --delivery 2>/dev/null | jq -r 'select(.id == 2) | .result.content[0].text // empty'
}

# republish — restart the operator, which publishes the adoptions statement at
# once: otherwise it publishes every TargetSnapshotInterval (5m), and a new
# declaration waits for the next one.
republish() {
  kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
  kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=180s >/dev/null || fail "the operator did not roll out again"
}
