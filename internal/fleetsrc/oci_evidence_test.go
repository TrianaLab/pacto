package fleetsrc

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// TestOCISourceFillsEvidence: with an evidence reader, each revision checked
// for provenance also carries the evidence of its images and its
// exceptions, read under the provenance budget; without one it carries none.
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
	s.Evidence = func(ctx context.Context, source, ref string, c *contract.Contract) (*vuln.Evidence, []vuln.Exception) {
		if _, ok := ctx.Deadline(); !ok || source != "reg" || c.Service.Name != "a" {
			t.Errorf("%v %s %s", ok, source, ref)
		}
		return &vuln.Evidence{NoImage: true}, []vuln.Exception{{ID: "CVE-2026-0001"}}
	}
	col, err = s.Collect(t.Context())
	if r := col.Revisions[0]; err != nil || r.Evidence == nil || !r.Evidence.NoImage || len(r.Exceptions) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
}
