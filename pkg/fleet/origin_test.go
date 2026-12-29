package fleet

import "testing"

// Offerings' Source filter: an offering imported from the Pacto starter catalog is "starter", any other the platform's
// own; no origin keeps both, and an origin that is neither is refused.
func TestOriginMatches(t *testing.T) {
	starter := EntityRef{Kind: KindOffering, ImportedFrom: []string{"ghcr.io/trianalab/pacto/" + StarterCatalog}}
	own := EntityRef{Kind: KindOffering}
	for _, c := range []struct {
		r      EntityRef
		origin string
		want   bool
	}{{starter, "", true}, {own, "", true}, {starter, OriginStarter, true}, {own, OriginStarter, false}, {starter, OriginOwn, false}, {own, OriginOwn, true}} {
		if got := originMatches(c.r, c.origin); got != c.want {
			t.Errorf("originMatches(%v, %q) = %v, want %v", c.r.ImportedFrom, c.origin, got, c.want)
		}
	}
	if validOrigin("mine") || !validOrigin(OriginOwn) {
		t.Error("validOrigin accepts only starter and own")
	}
	if err := validateEntityFilter(EntityFilter{Kinds: []EntityKind{KindService}, Origin: OriginOwn}); err == nil {
		t.Error("an origin asked of services is refused")
	}
}
