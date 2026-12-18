package publish

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestAgreeSign (cold test 10, C28): a signer the preflight could not load
// fails the sign check itself, in its place, so no plan says it would sign
// beside a failing signer; a loaded signer or a plan without a sign row
// keeps its checks.
func TestAgreeSign(t *testing.T) {
	t.Parallel()
	ok := Check{Name: "sign", Passed: true, Message: KeylessUnchecked}
	fail := Failed(SignerCheck, "publish.sign", refusal.SignerUnavailable, "no OIDC token")
	got := agreeSign([]Check{ok, {Name: "lock", Passed: true}, fail})
	if len(got) != 2 || got[0].Name != "sign" || got[0].Passed || got[0].Code != refusal.SignerUnavailable || got[0].Message != "no OIDC token" {
		t.Fatalf("merged %+v", got)
	}
	for _, keep := range [][]Check{{ok, {Name: SignerCheck, Passed: true}}, {fail}} {
		if got := agreeSign(keep); len(got) != len(keep) {
			t.Errorf("kept %+v as %+v", keep, got)
		}
	}
}
