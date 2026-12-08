package app

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestPlanLifecycleReads: a repository that cannot be read, one with no
// published version and one whose newest version is no bundle are refused.
func TestPlanLifecycleReads(t *testing.T) {
	e := newDeclareEnv(t)
	ctx := kernelCtx(t.Context(), claimBase(e))
	if _, err := planLifecycle(ctx, e.svc, block.Change{Kind: block.KindService, Registry: "127.0.0.1:1/acme", Name: "x"}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("unreadable: %v", err)
	}
	if _, err := planLifecycle(ctx, e.svc, block.Change{Kind: block.KindService, Registry: e.host + "/acme", Name: "nobody"}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("none published: %v", err)
	}
	e.pushImage(t, e.host+"/acme/junk", "1.0.0")
	if _, err := planLifecycle(ctx, e.svc, block.Change{Kind: block.KindService, Registry: e.host + "/acme", Name: "junk"}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("no bundle: %v", err)
	}
}

// TestHelmRedirectBound: a chart fetch stops after ten redirects.
func TestHelmRedirectBound(t *testing.T) {
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "charts.example"}}
	if err := helmClient.CheckRedirect(req, make([]*http.Request, 10)); err == nil {
		t.Fatal("an eleventh redirect is followed")
	}
}

// TestPlacementReadsThatFail: a placement listing that cannot be read is
// refused, a placement that cannot be read leaves the page partial, and a
// placement whose declaration cannot be read is never "not in use"; a fleet
// view that cannot be read is an error.
func TestPlacementReadsThatFail(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Registry: e.registry}, Map: &block.PlatformMap{}})
	if _, _, err := e.svc.writeDeclaration(ctx, signing.Keyed(newKeypair(t), ""), placementStore(e.registry, "staging"), "", delivery.SettingsDeclaration{Values: "environment: staging\n"}); err != nil {
		t.Fatal(err)
	}
	failAfter := func(n int) {
		calls := 0
		e.svc.sys.refusalRepo = func(path string) (*remote.Repository, error) {
			if calls++; calls > n {
				return nil, errors.New("no credentials")
			}
			return anonRepo(path)
		}
	}
	failAfter(0)
	if _, err := e.svc.listPlacements(ctx, block.ListQuery{Limit: 10}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("listing: %v", err)
	}
	failAfter(1)
	if page, err := e.svc.listPlacements(ctx, block.ListQuery{Limit: 10}); err != nil || page.Partial == "" {
		t.Fatalf("one unread: %+v %v", page, err)
	}
	failAfter(0)
	if _, err := e.svc.placementUses(ctx, block.Ref{Repo: e.registry + "/pacto-placements/staging"}); err == nil {
		t.Fatal("an unread placement is not in use")
	}
	if _, err := e.svc.useSnapshot(t.Context(), "reg.example/a@b/x"); err == nil {
		t.Fatal("an unreadable fleet view reads")
	}
}
