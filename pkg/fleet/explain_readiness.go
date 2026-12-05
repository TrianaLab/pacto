package fleet

import (
	"slices"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/readiness"
)

// ExplainReadiness is a service's readiness as explain says it: the facts of
// its current revision's declared readiness and the environments it runs in
// or declares. Code, Message, Fix and Blocks are the pacto.readiness verdict,
// which lives in the delivery layer (it imports this package), so the
// caller attaches them; until it does, Code is empty and nothing reads
// passing from it.
type ExplainReadiness struct {
	Revision     RevisionKey         `json:"revision,omitempty" doc:"The current revision whose readiness this is"`
	Declared     bool                `json:"declared" doc:"Whether the revision declares a readiness assessment Pacto can score"`
	Score        int                 `json:"score"`
	MinScore     int                 `json:"minScore"`
	Passing      bool                `json:"passing"`
	Expires      string              `json:"expires,omitempty" doc:"The assessment's expiry; every claim's evidence is current until then"`
	Expired      bool                `json:"expired"`
	Checks       []ReadinessEvidence `json:"checks,omitempty" doc:"Each declared claim with its status and evidence"`
	ChecksTotal  int                 `json:"checksTotal,omitempty"`
	Missing      []ReadinessEvidence `json:"missing,omitempty" doc:"The claims that keep the readiness from passing: not done, or every claim once expired"`
	MissingTotal int                 `json:"missingTotal,omitempty"`
	Environments []string            `json:"environments,omitempty" doc:"The environments the service runs in (observed) or declares"`
	Code         string              `json:"code,omitempty" doc:"READINESS_BELOW_MINIMUM or READINESS_UNKNOWN when a production promotion would not pass the readiness gate; empty when it passes"`
	Message      string              `json:"message,omitempty"`
	Fix          string              `json:"fix,omitempty" doc:"Which evidence fixes it"`
	Blocks       []string            `json:"blocks,omitempty" doc:"The production environments whose promotion the code refuses or holds"`
	// Contract is the current revision's contract the verdict judges.
	Contract *contract.Contract `json:"-"`
}

// ReadinessEvidence is one declared readiness claim and its evidence.
type ReadinessEvidence struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Evidence string `json:"evidence,omitempty"`
}

// explainReadiness is s's readiness facts. A service with no current
// revision, or one declaring no readiness, says Declared false.
func (q *Query) explainReadiness(s *ServiceRecord) *ExplainReadiness {
	out := &ExplainReadiness{}
	var envs []string
	for _, tk := range s.Targets {
		if t := q.snap.Targets[tk]; t != nil && t.Environment != "" {
			envs = append(envs, t.Environment)
		}
	}
	if rev := q.currentRevision(s); rev != nil {
		out.Revision, out.Contract = rev.Key, rev.Contract
		if rev.Contract != nil {
			for _, e := range rev.Contract.Environments {
				envs = append(envs, e.Name)
			}
		}
		readinessFacts(out, rev.Readiness)
	}
	slices.Sort(envs)
	out.Environments = slices.Compact(envs)
	return out
}

// readinessFacts copies r's scores and claims into out.
func readinessFacts(out *ExplainReadiness, r *readiness.Result) {
	if r == nil {
		return
	}
	out.Declared, out.Score, out.MinScore, out.Passing, out.Expires, out.Expired = true, r.Score, r.MinScore, r.Passing, r.Expires, r.Expired
	var checks, missing []ReadinessEvidence
	for _, c := range r.Checks {
		e := ReadinessEvidence{ID: c.ID, Status: c.Status, Evidence: c.Evidence}
		checks = append(checks, e)
		if !c.Excluded && (r.Expired || c.Status != contract.StatusDone) {
			missing = append(missing, e)
		}
	}
	out.Checks, out.ChecksTotal, _ = boundSlice(checks, MaxDetailPreview)
	out.Missing, out.MissingTotal, _ = boundSlice(missing, MaxDetailPreview)
}
