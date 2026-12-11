#!/usr/bin/env bash
# Phase 10 ("vulnerabilities") of the delivery kind acceptance, sourced by
# delivery.sh, whose state and helpers it reads. One service, scanner, ships
# through a Stage that opts into the pacto.vulnerabilities gate, in its own
# namespace beside the other phases. Its contract declares an image artifact,
# and no images record, SBOM or scan is attached to its bundle. It proves
# against the cluster:
#   - the promoter reads the evidence of the incoming revision and finds none,
#     so the promote is held for a person: the gate's verdict is Unknown with
#     the code VulnerabilityUnknown, and nothing moves on its own;
#   - a person's approval (accept-unknown) clears the hold and the version
#     ships, recorded as an accepted unknown, never a pass;
#   - a version whose contract declares no image deploys none and passes the
#     gate with no person.
# Then, alone after every other phase (phase_vulnexception, the end of
# delivery.sh), the confirmed-vulnerability case: CI scans scanner 1.2.0's
# image and reports a High CVE, and the promote is refused with
# VulnerabilityBlocksPromotion until the owner attaches a signed exception
# for it; the next promote passes the gate with no person. The scan and the
# exception are signed keylessly against a private Sigstore
# (tests/acceptance/kind/vulnsign): the run's cosign key names no publisher,
# so a scan it signed would read EvidenceUnsigned. That needs a publisher
# rule, a trusted root and person signers on the promoter, a chart upgrade
# that restarts it, so it waits for the phases running beside this one.
# Before that upgrade a person edits the Stage's own gate as a building
# block: the hand-written Stage scanner is adopted by its uid into the Stage
# block scanner, which tightens minSeverity to medium and goes signed to
# <registry>/pacto-stages (tests/acceptance/kind/laddersign -stage). The
# promoter applies it, and the refusal of 1.2.0 cites the block's medium.

# scanner_contract VERSION [IMAGE] — scanner's bundle, declaring an image
# artifact unless IMAGE is "none"; prints its in-cluster digest-pinned ref.
scanner_contract() {
  local d digest publish=""
  [ "${2:-}" = none ] || publish="publish:
  bundle: oci://${REG_HOST}/demo/scanner
  artifacts:
    - {name: app, type: image, ref: \"oci://${REG_HOST}/apps/scanner-image\", build: {command: [./build.sh]}}"
  d="$(contract_dir scanner "$1" service "$publish")"
  sed -i.orig "s/^pactoVersion: '2.0'/pactoVersion: '2.1'/" "$d/pacto.yaml"
  digest="$(push_bundle "$PACTO" "$LOCAL_REG_PORT" "$d" "scanner:$1")"
  [ -n "$digest" ] || fail "pushing scanner $1 resolved no digest"
  echo "oci://${REG_HOST}/demo/scanner@${digest}"
}

phase_vulnerabilities() {
  section "phase 10: a Stage that opts into pacto.vulnerabilities holds a version with no SBOM for a person"
  ! phase_runs core || await operator-back
  local N=vulns T=team-scanner S1 S2 V1 V2 OPV OP2
  kubectl create namespace "$N" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  people_may_update "$N"
  kubectl -n "$N" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  S1="$(scanner_contract 1.0.0)"
  S2="$(scanner_contract 1.1.0 none)"
  V1="$(publish V1 "$S1" scanner)"; candidate V1 scanner
  apply_env "$N" scanner "$V1"
  eventually 60 reconciled "$N" scanner || fail "$N/scanner was never reconciled"
  kubectl "${HAND[@]}" -n "$N" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: scanner-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/scanner", ref: {tag: candidate}, $VERIFY}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: scanner}
spec:
  service: {name: scanner}
  environment: $N
  applyRef: {name: scanner}
  candidates: {ociRepositoryRef: {name: scanner-candidates}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}, vulnerabilities: {minSeverity: high}}
YAML
  eventually 60 published_in "$N" scanner "$V1" || fail "scanner 1.0.0 was never verified as published in $N"

  section "scanner 1.0.0 declares an image and carries no SBOM: the promote waits for a person"
  OPV=scanner-unscanned
  as_person alice "$T" propose -n "$N" --stage scanner --to "$V1" --name "$OPV" --reason "phase 10" >/dev/null
  eventually 30 held "$N" "$OPV" || fail "scanner 1.0.0 was not held: $(field "$N" "$OPV" phase) $(field "$N" "$OPV" message)"
  kubectl -n "$N" get operation "$OPV" -o json | jq -e '[.status.verdicts[]? | select(.gate == "pacto.vulnerabilities")]
    | length == 1 and .[0].result == "Unknown" and .[0].citation.code == "VulnerabilityUnknown"' >/dev/null \
    || fail "the vulnerability verdict is not Unknown with VulnerabilityUnknown: $(kubectl -n "$N" get operation "$OPV" -o jsonpath='{.status.verdicts}')"
  always 5 held "$N" "$OPV" || fail "scanner 1.0.0 moved without a person"
  pass "scanner 1.0.0 is held: pacto.vulnerabilities reads Unknown (VulnerabilityUnknown), no SBOM"

  section "a person accepts the unknown and scanner 1.0.0 ships"
  approve carol "$T" "$N" "$OPV"
  wait_concluded "$N" "$OPV" Succeeded/Verified
  runs "$N" scanner "$V1" || fail "$N does not run scanner 1.0.0"
  kubectl -n "$N" get operation "$OPV" -o json | jq -e '[.status.verdicts[]? | select(.gate == "pacto.vulnerabilities")][0].result == "Unknown"' >/dev/null \
    || fail "the accepted unknown was recorded as another verdict: $(kubectl -n "$N" get operation "$OPV" -o jsonpath='{.status.verdicts}')"
  pass "carol accepted the unknown alice asked for; scanner 1.0.0 runs, its vulnerability verdict still Unknown"

  section "scanner 1.1.0 declares no image: the gate passes with no person"
  V2="$(publish V2 "$S2" scanner)"; candidate V2 scanner
  eventually 60 published_in "$N" scanner "$V2" || fail "scanner 1.1.0 was never verified as published in $N"
  OP2=scanner-no-image
  as_person alice "$T" propose -n "$N" --stage scanner --to "$V2" --name "$OP2" --reason "phase 10" >/dev/null
  wait_concluded "$N" "$OP2" Succeeded/Verified
  kubectl -n "$N" get operation "$OP2" -o json | jq -e '[.status.verdicts[]? | select(.gate == "pacto.vulnerabilities")][0].result == "Pass"
    and (.status.approvals // [] | length == 0)' >/dev/null \
    || fail "scanner 1.1.0 did not pass the vulnerability gate on its own: $(kubectl -n "$N" get operation "$OP2" -o jsonpath='{.status.verdicts}')"
  pass "scanner 1.1.0 deploys no image and passed pacto.vulnerabilities with no approval"
}

# phase_vulnexception — the confirmed-vulnerability leg of phase 10, run
# alone after every phase: blocked by a signed scan, cleared by the owner's
# signed exception.
phase_vulnexception() {
  section "phase 10: a signed scan blocks scanner 1.2.0 until its owner signs an exception"
  local N=vulns T=team-scanner S3 V3 BUNDLE OPB OPX out
  local source=https://github.com/acme/shop cve=CVE-2026-0001
  local bin="$KEYDIR/vulnsign" root="$KEYDIR/vulns-root.json" exc="$KEYDIR/vulns-exception.json"
  (cd "$_PACTO_ROOT" && go build -o "$bin" ./tests/acceptance/kind/vulnsign) || fail "could not build vulnsign"
  S3="$(scanner_contract 1.2.0)"
  BUNDLE="${S3#oci://"${REG_HOST}"/}"
  V3="$(publish V3 "$S3" scanner)"
  # CI scans the image 1.2.0 deploys and signs what it attached; the owner
  # (scanner's email contact) signs an exception for the CVE, kept aside.
  out="$("$bin" -root "$root" -registry "127.0.0.1:${LOCAL_REG_PORT}" -as "$REG_HOST" -bundle "$BUNDLE" -image apps/scanner-image \
    -subject "$source/.github/workflows/release.yml@refs/heads/main" -repository "$source" -email a@e.com -cve "$cve" \
    -exception "$exc" 2>&1)" || { echo "$out" >&2; fail "vulnsign could not publish scanner 1.2.0's signed scan"; }
  # A person tightens the Stage's gate through the block flow, adopting the
  # hand-written Stage by its uid: the same spec, minSeverity medium.
  local ladder="$KEYDIR/laddersign" sroot="$KEYDIR/stage-root.json" sfile="$KEYDIR/stages/scanner.yaml" uid
  local siss=https://idp-stages.acme.test
  (cd "$_PACTO_ROOT" && go build -o "$ladder" ./tests/acceptance/kind/laddersign) || fail "could not build laddersign"
  uid="$(kubectl -n "$N" get stage scanner -o jsonpath='{.metadata.uid}')"
  [ -n "$uid" ] || fail "the Stage $N/scanner has no uid"
  mkdir -p "$(dirname "$sfile")"
  cat > "$sfile" <<YAML
namespace: $N
adopts: $uid
spec:
  service: {name: scanner}
  environment: $N
  applyRef: {name: scanner}
  candidates: {ociRepositoryRef: {name: scanner-candidates}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}, vulnerabilities: {minSeverity: medium}}
YAML
  out="$(HTTP_PROXY="http://127.0.0.1:${LOCAL_REG_PORT}" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" \
    "$ladder" -root "$sroot" -stage "$sfile" -registry "$REG_HOST" -email stage-owner@e.com -issuer "$siss" 2>&1)" \
    || { echo "$out" >&2; fail "laddersign could not publish the Stage block scanner"; }
  grep -q "pacto-stages:scanner-1 " <<<"$out" || fail "the Stage block is not scanner-1: $out"
  local signers
  signers="$(jq -nc --rawfile r "$root" --rawfile s "$sroot" --arg si "$siss" '[{issuer: "https://idp-vulns.acme.test", subjects: "[^@]+@e\\.com", trustedRoot: $r},
    {issuer: $si, subjects: "[^@]+@e\\.com", trustedRoot: $s}]')"
  helm upgrade pacto-operator "$OP_CHART" -n "$NS" --reuse-values \
    --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$root" \
    --set-json "delivery.identities.signers=$signers" --wait --timeout 240s >/dev/null \
    || fail "the pacto-operator chart did not roll out the publisher rule and the owner's signer"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=120s >/dev/null || fail "the promoter did not roll out"
  # shellcheck disable=SC2329  # eventually runs it
  stage_block_applied() {
    kubectl -n "$N" get stage scanner -o json | jq -e --arg u "$uid" '.metadata.uid == $u
      and .spec.gates.vulnerabilities.minSeverity == "medium" and .metadata.labels["pacto.trianalab.io/block-version"] == "scanner-1"
      and (.metadata.annotations["pacto.trianalab.io/source"] | test("/pacto-stages@sha256:"))' >/dev/null
  }
  eventually 120 stage_block_applied || fail "the promoter never applied the Stage block scanner-1: $(kubectl -n "$N" get stage scanner -o json | jq -c '{labels: .metadata.labels, gates: .spec.gates}')"
  pass "the promoter adopted the hand-written Stage scanner into its block and applied minSeverity medium from pacto-stages"
  candidate V3 scanner
  eventually 60 published_in "$N" scanner "$V3" || fail "scanner 1.2.0 was never verified as published in $N"
  pass "scanner 1.2.0's image carries a signed SBOM and a signed scan reporting $cve (High)"

  section "the signed scan blocks scanner 1.2.0"
  OPB=scanner-vulnerable
  as_person alice "$T" propose -n "$N" --stage scanner --to "$V3" --name "$OPB" --reason "phase 10" >/dev/null
  wait_concluded "$N" "$OPB" Rejected/
  kubectl -n "$N" get operation "$OPB" -o json | jq -e --arg c "$cve" '[.status.verdicts[]? | select(.gate == "pacto.vulnerabilities")]
    | length == 1 and .[0].result == "Fail" and .[0].citation.code == "VulnerabilityBlocksPromotion" and .[0].citation.ids == $c
    and .[0].citation.minSeverity == "medium"' >/dev/null \
    || fail "the vulnerability verdict is not Fail with VulnerabilityBlocksPromotion naming $cve at the block's medium: $(kubectl -n "$N" get operation "$OPB" -o jsonpath='{.status.verdicts}')"
  pass "scanner 1.2.0 is refused at the Stage block's minSeverity medium: pacto.vulnerabilities reads Fail (VulnerabilityBlocksPromotion, $cve)"

  section "the owner's signed exception clears scanner 1.2.0"
  out="$("$bin" -registry "127.0.0.1:${LOCAL_REG_PORT}" -bundle "$BUNDLE" -attach "$exc" 2>&1)" \
    || { echo "$out" >&2; fail "vulnsign could not attach the owner's exception"; }
  OPX=scanner-excepted
  as_person alice "$T" propose -n "$N" --stage scanner --to "$V3" --name "$OPX" --reason "phase 10" >/dev/null
  wait_concluded "$N" "$OPX" Succeeded/Verified
  runs "$N" scanner "$V3" || fail "$N does not run scanner 1.2.0"
  kubectl -n "$N" get operation "$OPX" -o json | jq -e '[.status.verdicts[]? | select(.gate == "pacto.vulnerabilities")][0].result == "Pass"
    and (.status.approvals // [] | length == 0)' >/dev/null \
    || fail "the excepted version did not pass the vulnerability gate on its own: $(kubectl -n "$N" get operation "$OPX" -o jsonpath='{.status.verdicts}')"
  pass "a@e.com's exception covers $cve; scanner 1.2.0 passed pacto.vulnerabilities with no approval and runs"
}
