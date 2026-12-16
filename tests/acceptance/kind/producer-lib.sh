#!/usr/bin/env bash
# Helpers the producer scenarios share (producer-install.sh and
# producer-member.sh, 515-S5b): the pinned packages, the person who publishes
# a producer and the reads of what the installer wrote. Source it after
# lib.sh (fail, eventually, pass) with PACTO, WORK, PREG (the registry the
# CLI publishes to, as the cluster reads it) and reg (the command wrapper
# that reaches that registry) set.
#
# A person's interactive Sigstore login is the only signer pacto block
# publish writes a version with. keylesssign -serve keeps a private Sigstore
# running beside an identity provider for one test person, carol; the
# installation lists her as the one publisher trusted for the kind producer
# (producers.installer.publishers) and trusts the private root
# (delivery.publishers.trustedRoot, which the installer and the operator read
# from the publishers ConfigMap).

# The packages the producers pin, read from the wrap fixtures (crane digest,
# 2026-11-26): Crossplane pulls them by digest, so nothing but the digest
# decides what runs.
PROVIDER_KUBERNETES=xpkg.crossplane.io/crossplane-contrib/provider-kubernetes@sha256:19bac959b88d49fee4f1b2cc76a085210a4663aff04a9d1a307ac7339e2ae82a
PROVIDER_HELM=xpkg.crossplane.io/crossplane-contrib/provider-helm@sha256:8d728a9e5243ab0033a0edca3f897e015d8d118aae65388d691c40f867ca68fe
PERSON=carol@example.com
INSTALLER=pacto-operator-producer-installer
BLOCK_LABEL=pacto.trianalab.io/block

# person_sigstore KEYS — start the private Sigstore and carol's identity
# provider; sets SIGSTORE_PID, PERSON_PW, OIDC_ISSUER, FULCIO_URL, TSA_URL and
# LOGIN (the flags every plan and publish logs in with) and writes
# KEYS/trusted_root.json and KEYS/producer-values.yaml (the chart values that
# trust carol for producer and the private root).
person_sigstore() {
  PERSON_PW="$(openssl rand -hex 12)"
  "$SIGN_BIN" -serve "$WORK/sigstore.env" -root "$1/trusted_root.json" -person "$PERSON:$PERSON_PW" >"$WORK/sigstore.log" 2>&1 &
  SIGSTORE_PID=$!
  eventually 20 test -s "$WORK/sigstore.env" || fail "the private Sigstore did not start: $(cat "$WORK/sigstore.log")"
  # shellcheck source=/dev/null
  . "$WORK/sigstore.env"
  LOGIN=(--oidc-issuer-url "$OIDC_ISSUER" --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url= --trusted-root "$1/trusted_root.json")
  jq -n --arg iss "$OIDC_ISSUER" --rawfile root "$1/trusted_root.json" \
    '{delivery: {publishers: {trustedRoot: $root}}, producers: {installer: {publishers: [{name: "carol", issuer: $iss, subject: "^carol@example\\.com$"}]}}}' \
    >"$1/producer-values.yaml"
}

# plan_producer NAME VALUES_JSON [ARGS...] — pacto block plan of producer NAME
# with VALUES_JSON, as JSON on stdout; its exit code is the plan's.
plan_producer() {
  local name="$1" values="$2"; shift 2
  reg "$PACTO" block plan "producer/$name" --registry "$PREG" --values-json "$values" "${LOGIN[@]}" "$@" -o json 2>"$WORK/plan-$name.err"
}

# publish_producer NAME VALUES_JSON [ARGS...] — plan producer NAME, then carol
# publishes the plan she reviewed: the command logs her in itself, a fresh
# login she answers with her password. Prints the published digest; the
# plan she reviewed is in WORK/plan-NAME.json.
publish_producer() {
  local name="$1" values="$2"; shift 2
  local plan intent login_url="" pid
  plan="$(plan_producer "$name" "$values" "$@")" || fail "pacto block plan producer/$name did not plan: $plan $(cat "$WORK/plan-$name.err")"
  printf '%s' "$plan" >"$WORK/plan-$name.json"
  intent="$(jq -r '.intentDigest // empty' <<<"$plan")"
  [[ "$intent" == sha256:* ]] || fail "the plan of producer/$name has no intent digest: $plan"
  reg "$PACTO" block publish "producer/$name" --registry "$PREG" --values-json "$values" "${LOGIN[@]}" "$@" --intent "$intent" -o json \
    >"$WORK/publish-$name.out" 2>"$WORK/publish-$name.err" &
  pid=$!
  asked() { login_url="$(grep -m1 -o "$OIDC_ISSUER/auth?[^ ]*" "$WORK/publish-$name.err" || true)"; [ -n "$login_url" ]; }
  eventually 40 asked || fail "pacto block publish producer/$name did not ask carol to log in: $(cat "$WORK/publish-$name.out" "$WORK/publish-$name.err")"
  curl -fsS --noproxy '*' -L -u "$PERSON:$PERSON_PW" -o /dev/null "$login_url" || fail "carol could not log in to publish producer/$name"
  wait "$pid" || fail "pacto block publish producer/$name --intent $intent failed: $(cat "$WORK/publish-$name.out" "$WORK/publish-$name.err")"
  grep -oE 'sha256:[0-9a-f]{64}' "$WORK/publish-$name.out" | tail -1
}

# refused_with CODE CMD... — CMD fails and its output names CODE.
refused_with() {
  local code="$1" out; shift
  if out="$("$@" 2>&1)"; then
    fail "$* succeeded; want $code: $out"
  fi
  grep -q "$code" <<<"$out" || fail "$* was refused without $code: $out"
}

# healthy KUBECTL... KIND NAME — the Crossplane package reads Healthy.
healthy() {
  local name="${*: -1}" kind="${*: -2:1}"
  "${@:1:$#-2}" get "$kind" "$name" -o json 2>/dev/null | jq -e 'any(.status.conditions[]?; .type == "Healthy" and .status == "True")' >/dev/null
}

# package_healthy KUBECTL... KIND NAME — one attempt, for infra, at the
# Crossplane package KIND/NAME reading Healthy. Crossplane core fetches the
# package from its public registry (xpkg.crossplane.io), the one step here
# outside the cluster. Core fetches every package over one pooled transport,
# each reconcile within a minute; once a pooled connection goes dead, every
# later fetch times out on it (UnpackPackage: Get "https://xpkg.crossplane.io/v2/":
# context deadline exceeded) and core never recovers on its own: three CI runs
# on 2026-12-15 and 16 sat ten minutes on it, right after core fetched the
# Functions over the same registry. So a fetch error restarts core, which
# dials afresh, and the attempt fails for infra to retry; a package unhealthy
# for any other reason fails as a check.
package_healthy() {
  local kc=("${@:1:$#-2}") name="${*: -1}"
  eventually 80 healthy "$@" && return 0
  "${kc[@]}" get events -A --field-selector "involvedObject.name=$name,reason=UnpackPackage" -o name 2>/dev/null | grep -q . \
    || fail "$name never read Healthy: $("${kc[@]}" get "${*: -2:1}" "$name" -o jsonpath='{.status}' 2>&1)"
  "${kc[@]}" delete events -A --field-selector "involvedObject.name=$name,reason=UnpackPackage" >/dev/null 2>&1
  "${kc[@]}" -n "$NS" rollout restart deploy/crossplane >/dev/null
  "${kc[@]}" -n "$NS" rollout status deploy/crossplane --timeout=180s >/dev/null
  return 1
}

# installed_by_pacto JSON NAME — the object JSON carries Pacto's labels for
# the producer NAME and a managedFields entry of the installer.
installed_by_pacto() {
  jq -e --arg n "$2" --arg l "$BLOCK_LABEL" \
    '.metadata.labels[$l] == $n and .metadata.labels["app.kubernetes.io/managed-by"] == "pacto"
     and any(.metadata.managedFields[]?; .manager == "pacto-producer-installer")' <<<"$1" >/dev/null
}
