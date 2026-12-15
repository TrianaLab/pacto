#!/usr/bin/env bash
# Phase 11 ("waves") of the delivery kind acceptance, sourced by delivery.sh,
# whose state and helpers it reads. One service, rollout, runs in two
# namespaces of one environment, waves, each with a Stage that sets
# gates.waves to two waves: waves-1/rollout is the first wave and
# waves-2/rollout the second. It proves against the cluster:
#   - a promote into the second wave waits (Waiting, pacto.waves WavePending)
#     while the first wave has not verified the version, and nothing moves;
#   - once the first wave's promote verified, the second moves on its own,
#     with no person, and records pacto.waves Pass for wave 2 of 2;
#   - the promoter stamps status.verifiedAt on the Stage that verified.
# A failed wave holding the next for a person stays on the client and
# promoter tests (TestWavesGateFailedWaveHoldsForAPerson): failing a verify
# here would cost a rollback and a freeze for no new path.

# waves_stage NS — rollout's candidates and its Stage in NS, two waves.
waves_stage() {
  kubectl "${HAND[@]}" -n "$1" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: rollout-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/rollout", ref: {tag: candidate}, $VERIFY}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: rollout}
spec:
  service: {name: rollout}
  environment: waves
  applyRef: {name: rollout}
  candidates: {ociRepositoryRef: {name: rollout-candidates}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 1m}, waves: {waves: 2}}
YAML
}

phase_waves() {
  section "phase 11: a promote moves through waves of the service's Stages in one environment"
  ! phase_runs core || await operator-back
  local T=team-rollout R1 R2 V1 V2 N
  R1="$(contract rollout 1.0.0 service)"
  R2="$(contract rollout 1.1.0 service)"
  V1="$(publish W1 "$R1" rollout)"; candidate W1 rollout
  for N in waves-1 waves-2; do
    kubectl create namespace "$N" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    people_may_update "$N"
    kubectl -n "$N" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    apply_env "$N" rollout "$V1"
    eventually 60 reconciled "$N" rollout || fail "$N/rollout was never reconciled"
    waves_stage "$N"
    # The first version, as every phase starts: a promote from no pointer
    # while the applier runs another digest would read as a foreign write.
    # waves-1 verifies it first, so the second wave may take it too.
    eventually 60 published_in "$N" rollout "$V1" || fail "rollout 1.0.0 was never verified as published in $N"
    first "$N" rollout "$T" "$V1"
  done
  V2="$(publish W2 "$R2" rollout)"; candidate W2 rollout
  for N in waves-1 waves-2; do
    eventually 60 published_in "$N" rollout "$V2" || fail "rollout 1.1.0 was never verified as published in $N"
  done

  section "the second wave waits while the first has not verified rollout 1.1.0"
  as_person alice "$T" propose -n waves-2 --stage rollout --to "$V2" --name rollout-wave-2 --reason "phase 11" >/dev/null
  eventually 30 waves_waiting || fail "the second wave did not wait: $(field waves-2 rollout-wave-2 phase) $(field waves-2 rollout-wave-2 message)"
  kubectl -n waves-2 get operation rollout-wave-2 -o json | jq -e '.status.plan.waves | .current == 2 and (.waves | length == 2)
    and .waves[0].stages[0].stage == "waves-1/rollout"' >/dev/null \
    || fail "the plan does not show the waves: $(kubectl -n waves-2 get operation rollout-wave-2 -o jsonpath='{.status.plan.waves}')"
  always 5 waves_waiting || fail "the second wave moved before the first verified"
  pass "waves-2/rollout waits with WavePending; the plan shows wave 2 of 2"

  section "the first wave verifies rollout 1.1.0 and the second moves on its own"
  as_person alice "$T" propose -n waves-1 --stage rollout --to "$V2" --name rollout-wave-1 --reason "phase 11" >/dev/null
  wait_concluded waves-1 rollout-wave-1 Succeeded/Verified
  [ -n "$(kubectl -n waves-1 get stage rollout -o jsonpath='{.status.verifiedAt}')" ] || fail "waves-1/rollout has no verifiedAt"
  wait_concluded waves-2 rollout-wave-2 Succeeded/Verified
  runs waves-2 rollout "$V2" || fail "waves-2 does not run rollout 1.1.0"
  kubectl -n waves-2 get operation rollout-wave-2 -o json | jq -e '[.status.verdicts[]? | select(.gate == "pacto.waves")][0]
    | .result == "Pass" and .citation.wave == "2" and .citation.waves == "2"' >/dev/null \
    || fail "the second wave did not record pacto.waves Pass: $(kubectl -n waves-2 get operation rollout-wave-2 -o jsonpath='{.status.verdicts}')"
  pass "waves-1 verified rollout 1.1.0 (verifiedAt stamped); waves-2 followed with pacto.waves Pass, wave 2 of 2"
}

# waves_waiting — the second wave's promote waits on pacto.waves.
waves_waiting() {
  [ "$(field waves-2 rollout-wave-2 reason)" = Waiting ] && [[ "$(field waves-2 rollout-wave-2 message)" == *WavePending* ]] \
    && [ "$(field waves-2 rollout-wave-2 applied)" != true ]
}
