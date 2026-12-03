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
# The confirmed-vulnerability case (a signed scan that blocks, cleared by an
# exception the service's owner signs) is planned on the client and the
# promoter from the same reads by TestGateCodesParity and
# TestPromoterGateHonoursException, and read from a seeded registry by
# tests/integration/vulnerability_test.go.
#
# ponytail: the run signs with a cosign key, which names no publisher, so a
# scan it attached would read EvidenceUnsigned; signing scans and the
# exception keylessly against a private Sigstore (as laddersign does) is the
# upgrade path to the blocked-then-excepted promote on the cluster.

phase_vulnerabilities() {
  section "phase 10: a Stage that opts into pacto.vulnerabilities holds a version with no SBOM for a person"
  ! phase_runs core || await operator-back
  local N=vulns T=team-scanner S1 S2 V1 V2 OPV OP2
  kubectl create namespace "$N" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  people_may_update "$N"
  kubectl -n "$N" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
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
  S1="$(scanner_contract 1.0.0)"
  S2="$(scanner_contract 1.1.0 none)"
  V1="$(publish V1 "$S1" scanner)"; candidate V1 scanner
  apply_env "$N" scanner "$V1"
  eventually 60 reconciled "$N" scanner || fail "$N/scanner was never reconciled"
  kubectl -n "$N" apply -f - >/dev/null <<YAML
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
  approve alice "$T" "$N" "$OPV"
  wait_concluded "$N" "$OPV" Succeeded/Verified
  runs "$N" scanner "$V1" || fail "$N does not run scanner 1.0.0"
  kubectl -n "$N" get operation "$OPV" -o json | jq -e '[.status.verdicts[]? | select(.gate == "pacto.vulnerabilities")][0].result == "Unknown"' >/dev/null \
    || fail "the accepted unknown was recorded as another verdict: $(kubectl -n "$N" get operation "$OPV" -o jsonpath='{.status.verdicts}')"
  pass "alice accepted the unknown; scanner 1.0.0 runs, its vulnerability verdict still Unknown"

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
