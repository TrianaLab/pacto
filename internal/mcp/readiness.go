package mcp

import (
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The fixes explain names for each way readiness keeps a production promotion
// from passing.
const (
	fixReadinessUnknown = "declare readiness claims with their evidence in the contract (readiness.claims) and publish a new revision"
	fixReadinessExpired = "renew the assessment: re-attest each claim's evidence, move readiness.expires forward and publish a new revision"
	fixReadinessMissing = "complete the missing claims, record their evidence and publish a new revision"
)

// ExplainReadinessCode attaches to res's readiness the pacto.readiness
// verdict a production promotion would get, judged at the snapshot's asOf so
// it reads the same facts explain shows: its code, message, the fix and the
// production environments it refuses (READINESS_BELOW_MINIMUM) or holds for
// a person (READINESS_UNKNOWN). The verdict is delivery's, the one the
// promote plan runs; a readiness Pacto cannot read is READINESS_UNKNOWN.
// ponytail: production is the name rule of delivery.ProductionEnvironment
// without the published policy's list or the Stage chain, which explain does
// not read; a Stage-aware explain would pass them. An environment that is not
// ready gets its reason as READINESS_BELOW_MINIMUM or READINESS_UNKNOWN, the
// codes deliveries into it are held with.
func ExplainReadinessCode(res *fleet.ExplainResult) {
	if e := res.Environment; e != nil && e.ReadyReason != "" {
		code := delivery.CodeReadinessUnknown
		if e.Ready == fleet.EnvironmentNotReady {
			code = delivery.CodeReadinessBelowMinimum
		}
		res.Reasons = append(res.Reasons, fleet.Reason{Code: code, Message: e.ReadyReason})
	}
	r := res.Readiness
	if r == nil {
		return
	}
	v := delivery.ReadinessVerdict(r.Contract, res.Meta.AsOf)
	r.Code, r.Message, r.Fix, r.Blocks = v.Citation["code"], v.Message, "", nil
	switch {
	case r.Code == "":
		return
	case r.Code == delivery.CodeReadinessUnknown:
		r.Fix = fixReadinessUnknown
	case v.Citation["expired"] != "":
		r.Fix = fixReadinessExpired
	default:
		r.Fix = fixReadinessMissing
	}
	for _, e := range r.Environments {
		if delivery.ProductionEnvironment(e, nil) {
			r.Blocks = append(r.Blocks, e)
		}
	}
}
