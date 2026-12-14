package fleet

import "testing"

// TestNewestInUseLeavesPreviewsOut: a revision a preview published never
// stands for the service while it has another (the preview runs in its own
// environment, so its additions stay off the live page); with nothing else
// it does, in use first.
func TestNewestInUseLeavesPreviewsOut(t *testing.T) {
	rel := &ContractRevision{Key: "r1", Version: "1.8.0"}
	pv := &ContractRevision{Key: "r2", Version: "1.9.0-preview.ab12"}
	pv2 := &ContractRevision{Key: "r3", Version: "1.9.0-preview.ab12.1"}
	for name, c := range map[string]struct {
		active, all []*ContractRevision
		want        *ContractRevision
	}{
		"preview in use, release known": {[]*ContractRevision{pv}, []*ContractRevision{rel, pv}, rel},
		"release in use":                {[]*ContractRevision{rel, pv}, []*ContractRevision{rel, pv}, rel},
		"only previews, one in use":     {[]*ContractRevision{pv}, []*ContractRevision{pv, pv2}, pv},
		"only previews, none in use":    {nil, []*ContractRevision{pv, pv2}, pv2},
		"none":                          {nil, nil, nil},
	} {
		if got := newestInUse(c.active, c.all); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
