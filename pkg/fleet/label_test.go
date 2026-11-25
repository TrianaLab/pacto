package fleet

import "testing"

func TestDisplayLabelHidesUid(t *testing.T) {
	const uid = "5b0c6c3e-1f2a-4b3c-9d8e-7f6a5b4c3d2e"
	for _, c := range []struct {
		ref  EntityRef
		want string
	}{
		{EntityRef{Kind: KindTarget, Key: "k", Label: "production / growth / recommender"}, "production / growth / recommender"},
		{EntityRef{Kind: KindTarget, Key: string(NewClusterTargetKey(uid, "growth", "Deployment", "recommender"))}, "growth / recommender"},
		{EntityRef{Kind: KindTarget, Key: string(NewTargetKey("", "target-state", "edge"))}, "edge"},
		{EntityRef{Kind: KindTarget, Key: "a/b"}, "a/b"},
		{EntityRef{Kind: KindTarget, Key: "x", Label: "k8s:" + uid + "/growth"}, "k8s:5b0c6c3e/growth"},
		{EntityRef{Kind: KindService, Key: "payments/checkout"}, "checkout"},
		{EntityRef{Kind: KindRevision, Key: "payments/checkout@sha256:0123456789abcdef0123"}, "checkout"},
		{EntityRef{Kind: KindRevision, Key: "r", Label: "checkout sha256:0123456789abcdef0123"}, "checkout sha256:0123456"},
		{EntityRef{Kind: KindOwner, Key: "team:pay"}, "team:pay"},
	} {
		if got := DisplayLabel(c.ref); got != c.want {
			t.Errorf("DisplayLabel(%+v) = %q, want %q", c.ref, got, c.want)
		}
	}
}
