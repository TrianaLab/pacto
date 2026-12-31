package delivery

import (
	"errors"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestLocalRequest: on a host that reads no members the local cluster is its own only member, so a member request is
// the one Stage of its service and environment, or a refusal naming why there is none to promote.
func TestLocalRequest(t *testing.T) {
	st := func(ns, name, svc, env string) StageObject {
		return StageObject{Metadata: ObjectMeta{Namespace: ns, Name: name}, Spec: StageSpec{Service: ServiceRef{Name: svc}, Environment: env}}
	}
	stages := []StageObject{st("shop", "cart-test", "cart", "test"), st("shop", "cart-prod", "cart", "prod"), st("a", "x-test", "x", "test"), st("b", "x-test", "x", "test")}
	req := Request{Service: "cart", Environment: "test", To: "sha256:abc", Reason: "first"}
	got, err := LocalRequest(req, stages)
	if err != nil || got.Namespace != "shop" || got.Stage != "cart-test" || got.MemberMode() || got.Reason != "first" {
		t.Fatalf("got %+v, %v", got, err)
	}
	code := func(r Request) refusal.Code {
		_, err := LocalRequest(r, stages)
		var rf *refusal.Refusal
		if !errors.As(err, &rf) {
			t.Fatalf("%+v: no refusal: %v", r, err)
		}
		return rf.Code
	}
	if c := code(Request{Service: "cart", Environment: "staging"}); c != refusal.NoStage {
		t.Fatalf("no Stage: %s", c)
	}
	if c := code(Request{Service: "x", Environment: "test"}); c != refusal.AmbiguousStage {
		t.Fatalf("two Stages: %s", c)
	}
	if got, err := LocalRequest(Request{Namespace: "b", Service: "x", Environment: "test"}, stages); err != nil || got.Namespace != "b" {
		t.Fatalf("namespace narrows: %+v %v", got, err)
	}
	if c := code(Request{Service: "cart", Environment: "test", Members: []string{"m1"}}); c != refusal.NotAMember {
		t.Fatalf("members: %s", c)
	}
}
