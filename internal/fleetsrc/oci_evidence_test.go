package fleetsrc

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// TestOCISourceFillsEvidence: with an evidence reader, each revision checked
// for provenance also carries the evidence of its images and its
// exceptions, read under a budget; without one it carries none.
func TestOCISourceFillsEvidence(t *testing.T) {
	store := &fakeStore{bundles: map[string]*contract.Bundle{"ghcr.io/x/a:1.0.0": bundleFor("a")}}
	s := NewOCISource("reg", store, []string{"ghcr.io/x/a:1.0.0"})
	s.Provenance = func(context.Context, string, string, *contract.Contract) *fleet.BundleProvenance {
		return &fleet.BundleProvenance{}
	}
	col, err := s.Collect(t.Context())
	if err != nil || col.Revisions[0].Evidence != nil {
		t.Fatalf("no reader: %v %+v", err, col.Revisions[0].Evidence)
	}
	s.Evidence = func(ctx context.Context, source, ref string, b *contract.Bundle) (*vuln.Evidence, []vuln.Exception) {
		if _, ok := ctx.Deadline(); !ok || source != "reg" || b.Contract.Service.Name != "a" {
			t.Errorf("%v %s %s", ok, source, ref)
		}
		return &vuln.Evidence{NoImage: true}, []vuln.Exception{{ID: "CVE-2026-0001"}}
	}
	col, err = s.Collect(t.Context())
	if r := col.Revisions[0]; err != nil || r.Evidence == nil || !r.Evidence.NoImage || len(r.Exceptions) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
}

// TestEvidenceBudgetOfItsOwn: provenance checks that spend their whole
// budget leave the evidence reads of eight revisions a live budget of
// their own, so none reads its index coverage unknown for want of time.
func TestEvidenceBudgetOfItsOwn(t *testing.T) {
	store := &fakeStore{bundles: map[string]*contract.Bundle{}}
	var refs []string
	for i := range 8 {
		ref := fmt.Sprintf("ghcr.io/x/a%d:1.0.0", i)
		store.bundles[ref], refs = bundleFor(fmt.Sprintf("a%d", i)), append(refs, ref)
	}
	s := NewOCISource("reg", store, refs)
	s.ProvenanceBudget = 50 * time.Millisecond
	s.Provenance = func(ctx context.Context, _, _ string, _ *contract.Contract) *fleet.BundleProvenance {
		<-ctx.Done() // a slow registry spends the provenance budget
		return &fleet.BundleProvenance{}
	}
	var live atomic.Int32
	s.Evidence = func(ctx context.Context, _, _ string, _ *contract.Bundle) (*vuln.Evidence, []vuln.Exception) {
		if ctx.Err() == nil {
			live.Add(1)
		}
		return &vuln.Evidence{}, nil
	}
	if _, err := s.Collect(t.Context()); err != nil || live.Load() != 8 {
		t.Fatalf("%v: %d of 8 evidence reads had budget left", err, live.Load())
	}
}
