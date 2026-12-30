#!/usr/bin/env bash
# Helpers the delivery scenarios share: the image build, the reads of
# Operations and Stages and the impersonated person who approves. Every reader
# names its Stage explicitly, so a call copied between the scripts cannot
# silently check another Stage. Source it
# after lib.sh (eventually, fail, build_operator_images, _PACTO_ROOT).
#
# Waits are bounded by DELIVERY_OP_WAIT (an Operation appears) and
# DELIVERY_CONCLUDE_WAIT (it concludes), in eventually's attempts; each script
# sets its own.

# build_images — the three Pacto images at once, each build's output in its own
# log, printed when it fails.
build_images() {
  local logs; logs="$(mktemp -d)"
  build_operator_images "$OP_IMG" "$DASH_IMG" "$VER" > "$logs/operator.log" 2>&1 &
  local op=$!
  docker build --load -f "$_PACTO_ROOT/integrations/kubernetes/Dockerfile" --build-arg VERSION="$VER" \
    --target delivery --build-arg CMD=cmd/delivery -t "$DL_IMG" "$_PACTO_ROOT" > "$logs/delivery.log" 2>&1 &
  local dl=$!
  wait "$op" || { cat "$logs/operator.log" >&2; fail "the dashboard or operator image did not build"; }
  wait "$dl" || { cat "$logs/delivery.log" >&2; fail "the pacto-delivery image did not build"; }
}

ops() { kubectl -n "$1" get operations -o json; }
op_to() { # NS STAGE DIGEST [TYPE] — the operations moving STAGE to DIGEST
  ops "$1" | jq -r --arg s "$2" --arg d "$3" --arg t "${4:-delivery.pacto.trianalab.io/promote}" \
    '.items[] | select(.spec.stage == $s and .spec.params.to == $d and .spec.type == $t) | .metadata.name'
}
op_exists() { [ -n "$(op_to "$@")" ]; }
wait_op() { # NS STAGE DIGEST [TYPE] — prints the one operation that appears
  eventually "${DELIVERY_OP_WAIT:-60}" op_exists "$@" || fail "no ${4:-promote} of $2 to $3 appeared in $1"
  op_to "$@" | head -1
}
field() { kubectl -n "$1" get operation "$2" -o jsonpath="{.status.$3}"; }
concluded() { [ "$(field "$1" "$2" phase)" = Concluded ]; }
outcome() { echo "$(field "$1" "$2" outcome)/$(field "$1" "$2" verification)"; }
held() { [ "$(field "$1" "$2" phase)" = Held ]; }
wait_concluded() { # NS OP WANT_OUTCOME
  eventually "${DELIVERY_CONCLUDE_WAIT:-80}" concluded "$1" "$2" || fail "$1/$2 never concluded: $(field "$1" "$2" phase) $(field "$1" "$2" reason): $(field "$1" "$2" message)"
  [ "$(outcome "$1" "$2")" = "$3" ] || fail "$1/$2 concluded $(outcome "$1" "$2"), want $3 ($(field "$1" "$2" reason): $(field "$1" "$2" message))"
}
pointer() { kubectl -n "$1" get stage "$2" -o jsonpath='{.status.pointer}'; } # NS STAGE
runs() { [ "$(pointer "$1" "$2")" = "$3" ]; } # NS STAGE DIGEST
# published_in NS STAGE DIGEST — the Stage remembers DIGEST as published: Flux
# verified its signature on the candidate OCIRepository.
published_in() { kubectl -n "$1" get stage "$2" -o json | jq -e --arg d "$3" '.status.published // [] | index($d)' >/dev/null; }

# person_init — SERVER, CA, CERT and KEY from the current kubeconfig, which
# person_kubeconfig impersonates through.
person_init() {
  SERVER="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.server}')"
  CA="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')"
  CERT="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-certificate-data}')"
  KEY="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-key-data}')"
}
now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
# person_kubeconfig USER GROUP [AUTH_TIME] — a kubeconfig impersonating USER in
# GROUP who logged in at AUTH_TIME (default now). Call person_init first.
person_kubeconfig() {
  local f at="${3:-$(now)}"; f="$(mktemp)"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users:
- name: "$1"
  user:
    client-certificate-data: "$CERT"
    client-key-data: "$KEY"
    as: "$1"
    as-groups: ["$2"]
    as-user-extra: {"delivery.pacto.trianalab.io/auth-time": ["$at"]}
contexts: [{name: c, context: {cluster: kind, user: "$1"}}]
current-context: c
YAML
  echo "$f"
}
# accepts_json DECISION — reads an Operation's JSON and prints, as a JSON
# array, the unknowns DECISION on it accepts: every one its floor asks a
# person to accept, none for a reject (delivery.AcceptsFor, the promoter's
# rule; the scenario runner's floorAccepts).
accepts_json() { jq -c --arg d "$1" 'if $d == "reject" then [] else (.status.plan.floor.unknowns // []) end'; }
# accept_flags_of DECISION — reads an Operation's JSON and prints the
# --accept-unknown=gate/check flags DECISION on it names, one word each.
accept_flags_of() { accepts_json "$1" | jq -r '.[] | "--accept-unknown=" + (if (.gate // "") == "" then .check else "\(.gate)/\(.check)" end)'; }
# accept_flags NS OP DECISION — the --accept-unknown flags DECISION on the
# Operation NS/OP names, one word each.
accept_flags() { kubectl -n "$1" get operation "$2" -o json | accept_flags_of "$3"; }
# intent_accept_flags ID DECISION — the --accept-unknown flags DECISION on
# the member's Operation whose intent record is ID names (accept_flags_of);
# vc is the member's kubectl, as the sourcing script defines it.
intent_accept_flags() {
  vc get operations.delivery.pacto.trianalab.io -A -o json 2>/dev/null \
    | jq --arg id "$1" '.items[] | select(.status.intentRecord.ref == $id)' | accept_flags_of "$2"
}
# approve USER GROUP NS OP — the Approval a person with a fresh login creates
# for the decision OP's plan asks, accepting the unknowns its floor asks, as
# they would send it.
approve() {
  local at kc uid intent groups decision accepts
  at="$(now)"; kc="$(person_kubeconfig "$1" "$2" "$at")"
  uid="$(kubectl -n "$3" get operation "$4" -o jsonpath='{.metadata.uid}')"
  intent="$(kubectl -n "$3" get operation "$4" -o jsonpath='{.spec.intentDigest}')"
  # APPROVE_DECISION, when set, is the person's decision (reject refuses).
  decision="${APPROVE_DECISION:-$(field "$3" "$4" plan.floor.decision)}"
  # A promote held again because its verify window closed unconfirmed
  # (VerifyUnknown) is answered by accepting the unknown: an approval of the
  # version that already shipped no longer counts.
  [ "$(field "$3" "$4" reason)" != VerifyUnknown ] || decision=accept-unknown
  groups="$(KUBECONFIG="$kc" kubectl auth whoami -o json | jq -c '.status.userInfo.groups')"
  accepts="$(kubectl -n "$3" get operation "$4" -o json | accepts_json "$decision")"
  KUBECONFIG="$kc" kubectl -n "$3" create -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Approval
metadata:
  generateName: $4-
  ownerReferences: [{apiVersion: delivery.pacto.trianalab.io/v1, kind: Operation, name: "$4", uid: "$uid"}]
spec: {operation: "$4", operationUID: "$uid", intentDigest: "$intent", decision: $decision, note: "the kind run approves", by: "$1", authTime: "$at", groups: $groups, accepts: $accepts}
YAML
}
