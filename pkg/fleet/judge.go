package fleet

import (
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Judged is t carrying the compliance engine's verdict on set, the evidence a
// producer reported about c running as t: validation.Evaluate's findings and
// coverage, ranked by validation.DeriveStatus (the one producer of the
// compliance ladder, as the operator and the Evidence Server rank them), and
// the report's time as the target's evidence time. A source that holds the
// evidence rather than a verdict someone else derived calls it, so the
// verdict is never written by hand.
func Judged(t RawTarget, c contract.Contract, set evidence.EvidenceSet) RawTarget {
	findings, cov := validation.Evaluate(c, set)
	t.Compliance = validation.DeriveStatus(findings, cov)
	t.Findings = findings
	t.Coverage = &Coverage{Evaluated: cov.Evaluated, Required: cov.Required}
	at := set.ObservedAt
	t.EvidenceAt = &at
	return t
}
