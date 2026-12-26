package fleet

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/finding"
)

// TestJudged: the verdict, findings, coverage and evidence time of a target
// are the engine's on the reported evidence, whatever the target carried.
func TestJudged(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	c := contract.Contract{Service: contract.Service{Name: "svc"},
		Interfaces: []contract.Interface{{Name: "http", Type: contract.InterfaceTypeOpenAPI}}}
	prov := evidence.Provenance{Collector: "k8s", DetectedAt: at}
	served := evidence.EvidenceSet{ObservedAt: at, Observations: []evidence.Observation{
		evidence.NewInterfaceObserved(evidence.SubjectRef{Kind: "interface", Name: "http"}, contract.InterfaceTypeOpenAPI, true, prov)}}
	got := Judged(RawTarget{Name: "svc", Compliance: StatusNonCompliant}, c, served)
	if got.Compliance != StatusCompliant || got.Coverage.Evaluated != 1 || got.Coverage.Required != 1 || len(got.Findings) != 0 || !got.EvidenceAt.Equal(at) {
		t.Fatalf("served: %+v", got)
	}
	absent := served
	absent.Observations = []evidence.Observation{
		evidence.NewInterfaceObserved(evidence.SubjectRef{Kind: "interface", Name: "http"}, contract.InterfaceTypeOpenAPI, false, prov)}
	if got := Judged(RawTarget{Compliance: StatusCompliant}, c, absent); got.Compliance != StatusNonCompliant ||
		len(got.Findings) != 1 || got.Findings[0].Code != finding.CodeInterfaceAbsent {
		t.Fatalf("absent: %+v", got)
	}
	if got := Judged(RawTarget{}, c, evidence.EvidenceSet{ObservedAt: at}); got.Compliance != StatusUnknown || got.Coverage.Evaluated != 0 || got.Coverage.Required != 1 {
		t.Fatalf("unread: %+v", got)
	}
}
