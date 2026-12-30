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

// TestReplacesStarter: the platform's own offering that holds the name of an
// offering in the starter catalog replaces it, as the starter import keeps
// the platform's own by name; an offering imported from the starter catalog,
// an own offering of a name the catalog lacks and any offering when no
// starter catalog is named replace nothing.
func TestReplacesStarter(t *testing.T) {
	for _, c := range []struct {
		r    EntityRef
		want string
	}{
		{EntityRef{Kind: KindOffering, Key: "postgresql"}, "postgresql"},
		{EntityRef{Kind: KindOffering, Key: "postgresql", ImportedFrom: []string{"ghcr.io/trianalab/pacto/" + StarterCatalog}}, ""},
		{EntityRef{Kind: KindOffering, Key: "redis"}, ""},
		{EntityRef{Kind: KindService, Key: "postgresql"}, ""},
	} {
		if got := replacesStarter(c.r, []string{"cache", "postgresql"}); got != c.want {
			t.Errorf("replacesStarter(%s %s from %v) = %q, want %q", c.r.Kind, c.r.Key, c.r.ImportedFrom, got, c.want)
		}
	}
	if got := replacesStarter(EntityRef{Kind: KindOffering, Key: "postgresql"}, nil); got != "" {
		t.Errorf("with no starter catalog named, postgresql replaces %q", got)
	}
}
