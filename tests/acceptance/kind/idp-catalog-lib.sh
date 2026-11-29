#!/usr/bin/env bash
# Helpers the IDP-mode starter catalog scenarios share (idp-starter.sh and the
# journeys that reuse it): a test certificate authority, the registry proxy,
# publishing a signed catalog pack as an upstream would and copying it into the
# organization's registry through the catalog start of pacto block plan and
# pacto block publish, the people who approve and the delivery waits. Source
# it after lib.sh and delivery-lib.sh.
#
# The reference compositions read the installation's lists from the ConfigMap
# pacto-operator-idp-allowed in pacto-operator-system, so a scenario installs
# the chart as release pacto-operator in that namespace (IDP_NS, IDP_RELEASE).
#
# A scenario sets before calling these: WORK (a scratch directory), PACTO (the
# CLI), REG_HOST (the in-cluster registry host the cluster reads), LREG (the
# forwarded registry on the host, 127.0.0.1:<port>) and APP_NS (the team
# namespace people work in).

# shellcheck disable=SC2034  # read by the scenarios that source this file
IDP_NS=pacto-operator-system
# shellcheck disable=SC2034
IDP_RELEASE=pacto-operator

# reg CMD... — CMD with the forwarded registry as a plain-HTTP proxy, so it
# reaches the registry AS $REG_HOST, the host the cluster reads. The API server
# is reached over HTTPS on a loopback address, which no proxy setting touches.
reg() { HTTP_PROXY="http://$LREG" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" "$@"; }

# e2e_ca DIR NAME DAYS — a self-signed certificate authority, valid DAYS days,
# as DIR/NAME.crt and DIR/NAME.key.
e2e_ca() {
  openssl req -x509 -newkey rsa:2048 -nodes -days "$3" -subj "/CN=$2" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -keyout "$1/$2.key" -out "$1/$2.crt" 2>/dev/null || fail "openssl could not create the certificate authority $2"
}

# e2e_leaf DIR CA NAME DNS — a serving certificate for DNS signed by DIR/CA, as
# DIR/NAME.crt and DIR/NAME.key.
e2e_leaf() {
  openssl req -newkey rsa:2048 -nodes -subj "/CN=$4" -keyout "$1/$3.key" -out "$1/$3.csr" 2>/dev/null \
    || fail "openssl could not create the key of $3"
  printf 'subjectAltName=DNS:%s\nextendedKeyUsage=serverAuth\n' "$4" > "$1/$3.ext"
  openssl x509 -req -in "$1/$3.csr" -CA "$1/$2.crt" -CAkey "$1/$2.key" -CAcreateserial -days 30 \
    -extfile "$1/$3.ext" -out "$1/$3.crt" 2>/dev/null || fail "openssl could not sign the certificate of $3"
}

# ed25519_key DIR NAME — an Ed25519 key pair, DIR/NAME.key and DIR/NAME.pub.
ed25519_key() {
  openssl genpkey -algorithm ed25519 -out "$1/$2.key" 2>/dev/null || fail "openssl could not create the key $2"
  openssl pkey -in "$1/$2.key" -pubout -out "$1/$2.pub" 2>/dev/null || fail "openssl could not read the public half of $2"
}

# digest_at REPO TAG — the manifest digest REPO:TAG names in the forwarded
# registry, empty when it names none.
digest_at() {
  curl -fsS -o /dev/null -D - -H 'Accept: application/vnd.oci.image.manifest.v1+json' \
    "http://$LREG/v2/$1/manifests/$2" 2>/dev/null | tr -d '\r' | sed -n 's/^[Dd]ocker-[Cc]ontent-[Dd]igest: //p'
}

# repo_tags REPO — the tags of REPO in the forwarded registry as one sorted
# JSON array, [] for a repository that does not exist.
repo_tags() { curl -fsS "http://$LREG/v2/$1/tags/list" 2>/dev/null | jq -c '.tags // [] | sort' || echo '[]'; }

# idp_catalog_push BASE VERSION KEY — build the catalog tree with
# cmd/gencatalogpack and push its entries and the pack under BASE, as an
# upstream publishes it, signed with KEY. Prints the pack reference.
idp_catalog_push() {
  local out
  out="$(cd "$_PACTO_ROOT" && reg go run ./cmd/gencatalogpack push --base "$1" --version "$2" --sign-key "$3" 2>&1)" \
    || { echo "$out" >&2; fail "gencatalogpack push to $1 failed"; }
  echo "$1/starter-catalog:$2"
}

# idp_catalog_plan PACK REGISTRY TRUST OUT — plan copying the catalog PACK
# (host/path:version) into REGISTRY with pacto block plan's catalog start,
# its signature checked with the public key TRUST; the plan JSON goes to OUT.
# Returns the CLI's exit code.
idp_catalog_plan() {
  reg "$PACTO" block plan offering --start "catalog:oci://$1" --registry "$2" --trust "$3" -o json > "$4" 2>/dev/null
}

# idp_catalog_up PACK REGISTRY TRUST SIGN_KEY — copy PACK into REGISTRY: plan
# it, then publish exactly that plan (the publish verifies the pack again, so
# it takes the same TRUST), signing the golden paths it rewrites with
# SIGN_KEY (the organization's). Leaves the plan in $WORK/catalog-plan.json.
idp_catalog_up() {
  local plan="$WORK/catalog-plan.json" out
  idp_catalog_plan "$1" "$2" "$3" "$plan" || fail "pacto block plan --start catalog:oci://$1 did not plan: $(cat "$plan")"
  out="$(reg "$PACTO" block publish --plan "$plan" --registry "$2" --trust "$3" --sign-key "$4" --rekor-url= -o json 2>&1)" \
    || fail "pacto block publish --plan of the catalog $1 failed: $out"
}

# idp_configurations PLAN — the Crossplane Configurations a catalog plan names
# for the packages it copies: every document after its first, the rows.
idp_configurations() { jq -r .declarations "$1" | awk 'seen; /^---$/ { seen = 1 }'; }

# port_open PORT — 127.0.0.1:PORT accepts a connection.
port_open() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

# pf_tcp NS TARGET LPORT RPORT — a port-forward to TARGET in NS on 127.0.0.1:
# LPORT that only has to accept connections (TLS or plain HTTP behind it);
# prints its pid.
pf_tcp() {
  local pid
  kubectl -n "$1" port-forward "$2" "$3:$4" >/dev/null 2>&1 &
  pid=$!
  eventually 20 port_open "$3" || { kill "$pid" 2>/dev/null || true; fail "the port-forward to $1/$2 never opened 127.0.0.1:$3"; }
  echo "$pid"
}

# person USER GROUP — a kubeconfig impersonating USER in GROUP who logged in now.
person() {
  local f server ca cert key
  f="$(mktemp)"
  server="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.server}')"
  ca="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')"
  cert="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-certificate-data}')"
  key="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-key-data}')"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$server", certificate-authority-data: "$ca"}}]
users:
- name: $1
  user:
    client-certificate-data: "$cert"
    client-key-data: "$key"
    as: $1
    as-groups: [$2]
    as-user-extra: {"delivery.pacto.trianalab.io/auth-time": ["$(date -u +%Y-%m-%dT%H:%M:%SZ)"]}
contexts: [{name: c, context: {cluster: kind, user: $1}}]
current-context: c
YAML
  echo "$f"
}

# may_approve USER — USER may record an Approval in $APP_NS.
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n "$APP_NS" --as="$1")" = yes ]; }

# approver USER — USER may plan deliveries and edit $APP_NS, so the chart's
# aggregated -edit role lets them record an Approval there.
approver() {
  kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: delivery-planner}
rules:
- {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: [list]}
- {apiGroups: [kustomize.toolkit.fluxcd.io], resources: [kustomizations], verbs: [list]}
YAML
  kubectl create clusterrolebinding "delivery-planner-$1" --clusterrole=delivery-planner --user="$1" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$APP_NS" create rolebinding "$1-edit" --clusterrole=edit --user="$1" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  eventually 60 may_approve "$1" || fail "edit does not let $1 create an Approval: the chart's -edit role was not aggregated"
}

# approve OP — carol records the decision OP's plan asks for with pacto
# delivery approve, in the cluster.
approve() {
  reg env KUBECONFIG="$(person carol "$APP_NS")" "$PACTO" delivery approve "$1" -n "$APP_NS" --keyless=false \
    --decision "$(field "$APP_NS" "$1" plan.floor.decision)" --note "the kind run approves" >/dev/null \
    || fail "carol could not approve $APP_NS/$1"
}

# settle OP — wait for OP to conclude, carol approving it once when it is
# held: the step it belongs to proves something else.
settle() {
  local i
  for i in $(seq 1 80); do
    concluded "$APP_NS" "$1" && return 0
    if held "$APP_NS" "$1" && [ -z "$(kubectl -n "$APP_NS" get approvals.delivery.pacto.trianalab.io -o json | jq -r --arg o "$1" '.items[] | select(.spec.operation == $o) | .metadata.name')" ]; then
      echo "  $1 is held ($(field "$APP_NS" "$1" plan.question)): carol approves"
      approve "$1"
    fi
    [ "$i" = 80 ] || sleep 3
  done
  return 1
}

# prov STAGE CONTRACT_REF — the provision operations of STAGE that move to
# CONTRACT_REF, matched on its digest whatever scheme the promoter writes.
prov() {
  ops "$APP_NS" | jq -r --arg s "$1" --arg d "${2##*@}" \
    '.items[] | select(.spec.stage == $s and .spec.type == "delivery.pacto.trianalab.io/provision" and (.spec.params.to | endswith($d))) | .metadata.name'
}
has_prov() { [ -n "$(prov "$@")" ]; }
# wait_prov STAGE CONTRACT_REF — prints the one provision operation that appears.
wait_prov() {
  eventually 120 has_prov "$1" "$2" || fail "no provision of $1 to $2 appeared: $(ops "$APP_NS" | jq -c '[.items[] | {n: .metadata.name, t: .spec.type, to: .spec.params.to, p: .status.phase}]')"
  prov "$1" "$2" | head -1
}
plan_of() { kubectl -n "$APP_NS" get operation "$1" -o json | jq -c '.status.plan | {provision, verdicts, floor, question}'; }
