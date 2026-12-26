package mcp

import (
	"errors"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestRegistryUnreachableOnlyWhenItDoesNotAnswer (R13-36, RC19): the live probe names why a registry does not answer,
// and nothing when there is no kernel, the registry answers, or the listing is refused for another reason than reaching
// the registry.
func TestRegistryUnreachableOnlyWhenItDoesNotAnswer(t *testing.T) {
	ctx := t.Context()
	if why := registryUnreachable(ctx, nil, "reg.io/acme"); why != "" {
		t.Errorf("no kernel: %q", why)
	}
	for name, c := range map[string]struct {
		err  error
		down bool
	}{
		"answers":           {},
		"refused otherwise": {err: refusal.New(refusal.ArgumentInvalid, "q", "not a listing")},
		"does not answer":   {err: errors.New("dial tcp: connection refused"), down: true},
	} {
		k := block.NewKernel(block.Options{Registry: &fakeBlocks{err: c.err}})
		if why := registryUnreachable(ctx, k, "reg.io/acme"); (why != "") != c.down {
			t.Errorf("%s: %q", name, why)
		}
	}
}
