package block

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestOfferingAvailableNowhere: an offering's plan notes OfferingAvailableNowhere
// when the path to production lists offerings and none of its environments
// lists this one; an environment that offers it, a map that lists no
// offerings (unknown), another kind or a removal notes nothing.
func TestOfferingAvailableNowhere(t *testing.T) {
	listed := &PlatformMap{Environments: []MapEnvironment{{Name: "dev", Offerings: []string{"redis"}}, {Name: "prod"}}}
	offers := &PlatformMap{Environments: []MapEnvironment{{Name: "dev", Offerings: []string{"redis"}}, {Name: "prod", Offerings: []string{"postgresql"}}}}
	unlisted := &PlatformMap{Environments: []MapEnvironment{{Name: "dev"}}}
	offering := Change{Kind: KindOffering, Name: "postgresql"}
	if n := availableNowhere(offering, "postgresql", listed); n == nil || n.Code != refusal.OfferingAvailableNowhere || n.Path != "environments" {
		t.Fatalf("listed elsewhere: %+v", n)
	}
	for name, tc := range map[string]struct {
		c Change
		m *PlatformMap
	}{
		"offered in prod":     {offering, offers},
		"no offerings listed": {offering, unlisted},
		"no map":              {offering, nil},
		"a service":           {Change{Kind: KindService, Name: "postgresql"}, listed},
		"a removal":           {Change{Kind: KindOffering, Name: "postgresql", Action: ActionDelete}, listed},
	} {
		if n := availableNowhere(tc.c, "postgresql", tc.m); n != nil {
			t.Errorf("%s: %+v", name, n)
		}
	}
}
