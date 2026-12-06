package fleet

import (
	"cmp"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/sbom"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// SecuritySummary is one revision's vulnerability state: its packages, open
// vulnerabilities by severity, trusted VEX statements, accepted exceptions,
// last scan and whether it is scanned or unknown (with the reason).
type SecuritySummary = vuln.Summary

// Bounds on the evidence Build keeps for one revision. A revision over one
// reads unknown (evidenceUnreadable); its evidence is never cut silently.
const (
	MaxEvidenceImages   = 8
	MaxEvidencePerImage = 16
)

// evidenceOverBound is the read error of a revision whose evidence is over a bound.
const evidenceOverBound = "vulnerability evidence over its bound: at most 8 images per revision and 16 documents per image"

// MaxServiceSecurityRunning bounds ServiceSecurity.Running.
const MaxServiceSecurityRunning = 5

// RevisionSecurity is one revision's security state.
type RevisionSecurity struct {
	Revision EntityRef       `json:"revision"`
	Security SecuritySummary `json:"security"`
}

// ServiceSecurity is a service's security state: each running revision, the
// worst first, at most MaxServiceSecurityRunning of RunningTotal, and its
// newest revision.
type ServiceSecurity struct {
	Running      []RevisionSecurity `json:"running"`
	RunningTotal int                `json:"runningTotal"`
	Newest       *RevisionSecurity  `json:"newest,omitempty"`
}

// attachEvidence stores raw's evidence on rev, each document shared through
// the snapshot, and summarizes it at now. The bundle's own SBOM stays the
// fallback inventory unless the source names one. A revision already holding
// a source's evidence keeps it.
func attachEvidence(snap *FleetSnapshot, rev *ContractRevision, raw RawRevision, now time.Time) {
	if raw.Evidence == nil || rev.Security != nil {
		return
	}
	e := snap.sharedEvidence(*raw.Evidence)
	if len(e.Bundle) == 0 && rev.evidence != nil {
		e.Bundle = rev.evidence.Bundle
	}
	rev.evidence, rev.exceptions = &e, slices.Clone(raw.Exceptions)
	s := vuln.Summarize(e, vuln.Options{Now: now}, rev.exceptions)
	rev.Security = &s
}

// sharedEvidence copies e, holding each document once per digest in the
// snapshot. Evidence over a bound is dropped and marked unreadable.
func (s *FleetSnapshot) sharedEvidence(e vuln.Evidence) vuln.Evidence {
	if overBound(e) {
		return vuln.Evidence{Bundle: e.Bundle, Err: evidenceOverBound}
	}
	if s.evidenceDocs == nil {
		s.evidenceDocs = map[string]any{}
	}
	e.Images = slices.Clone(e.Images)
	for i := range e.Images {
		img := &e.Images[i]
		img.Inventories = sharedItems(s.evidenceDocs, img.Inventories)
		img.Reports = sharedItems(s.evidenceDocs, img.Reports)
		img.VEX = sharedItems(s.evidenceDocs, img.VEX)
	}
	e.Bundle = sharedItems(s.evidenceDocs, e.Bundle)
	return e
}

func overBound(e vuln.Evidence) bool {
	if len(e.Images) > MaxEvidenceImages {
		return true
	}
	return slices.ContainsFunc(e.Images, func(img vuln.Image) bool {
		return len(img.Inventories)+len(img.Reports)+len(img.VEX) > MaxEvidencePerImage
	})
}

// sharedItems copies items, reusing the stored value of a digest already seen
// and storing a deep copy of a new one, so the snapshot never aliases the
// source's memory.
func sharedItems[T any](docs map[string]any, items []vuln.Item[T]) []vuln.Item[T] {
	out := slices.Clone(items)
	for i := range out {
		key := out[i].Digest
		if v, ok := docs[key].(T); ok && key != "" {
			out[i].Value = v
			continue
		}
		out[i].Value = jsonClone(out[i].Value)
		if key != "" {
			docs[key] = out[i].Value
		}
	}
	return out
}

// bundleInventory is the bundle's own SBOM as evidence, as trusted as the
// bundle's signature.
// ponytail: judged by the first source's provenance; a second source that
// verifies the bundle does not raise it.
func bundleInventory(doc *sbom.Document, p *BundleProvenance) vuln.Item[vuln.Inventory] {
	it := vuln.Item[vuln.Inventory]{Verdict: SignatureUnknown}
	if p != nil {
		it.Verdict = p.Signature.Status
	}
	inv, err := vuln.InventoryOf(doc)
	if err != nil {
		it.Err = err.Error()
		return it
	}
	it.Value = *inv
	return it
}

// revisionSecurity is rev's security state: the summary Build computed, or
// for a revision no source read evidence for, its bundle SBOM alone.
func (q *Query) revisionSecurity(rev *ContractRevision) RevisionSecurity {
	if rev.Security != nil {
		return RevisionSecurity{Revision: revisionEntityRef(rev), Security: *rev.Security}
	}
	return RevisionSecurity{Revision: revisionEntityRef(rev), Security: vuln.Summarize(revisionEvidence(rev), vuln.Options{Now: q.snap.GeneratedAt}, nil)}
}

func revisionEvidence(rev *ContractRevision) vuln.Evidence {
	if rev.evidence == nil {
		return vuln.Evidence{}
	}
	return *rev.evidence
}

// serviceSecurity is the security state of a service's running revisions
// and its newest one, or nil when no source read evidence for any of its
// revisions.
func (q *Query) serviceSecurity(revs, running []*ContractRevision) *ServiceSecurity {
	if !slices.ContainsFunc(revs, func(r *ContractRevision) bool { return r.Security != nil }) {
		return nil
	}
	out := &ServiceSecurity{Running: make([]RevisionSecurity, 0, len(running))}
	for _, r := range running {
		out.Running = append(out.Running, q.revisionSecurity(r))
	}
	slices.SortStableFunc(out.Running, compareWorst)
	out.Running, out.RunningTotal, _ = boundSlice(out.Running, MaxServiceSecurityRunning)
	newest := slices.MaxFunc(revs, func(a, b *ContractRevision) int {
		if LessRevisionChrono(a, b) {
			return -1
		}
		return 1
	})
	n := q.revisionSecurity(newest)
	out.Newest = &n
	return out
}

// compareWorst orders the most open vulnerabilities first (critical, then
// unknown severity, high, medium, low), then unknown before scanned.
func compareWorst(a, b RevisionSecurity) int {
	x, y := a.Security, b.Security
	return cmp.Or(
		cmp.Compare(y.Open.Critical, x.Open.Critical),
		cmp.Compare(y.Open.Unknown, x.Open.Unknown),
		cmp.Compare(y.Open.High, x.Open.High),
		cmp.Compare(y.Open.Medium, x.Open.Medium),
		cmp.Compare(y.Open.Low, x.Open.Low),
		cmp.Compare(statusWeight(y.Status), statusWeight(x.Status)),
	)
}

func statusWeight(status string) int {
	if status == vuln.SecurityUnknown {
		return 1
	}
	return 0
}
