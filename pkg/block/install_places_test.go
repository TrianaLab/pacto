package block

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// placedKernel is installKernel whose pg offering names provider-aws for
// production, beside a cache offering that renders on the hub, with who
// uses each offering answered by uses.
func placedKernel(t *testing.T, f Facts, uses func(context.Context, Kind, Ref) ([]Use, error)) *Kernel {
	t.Helper()
	p, _ := installKernel(t, f).o.Registry.Resolve(t.Context(), installRef)
	pg := bindingOffering("pg", installRef.String(), rdsCreates)
	pg.Requires = []Requirement{{Kind: RequirementProducer, Name: "production", Ref: installRef.String(), Environments: []string{"production"}}}
	cache := offeringNaming("cache", "sha256:ocache", installRef.String())
	cache.Files = map[string][]byte{ProducersFile: []byte("producers:\n  production: " + installRef.String() + "\nrendersOn: control-plane\n")}
	reg := (&fakeRegistry{}).add(p).add(pg).add(cache)
	return NewKernel(Options{Registry: reg, Uses: uses, Facts: func(context.Context) Facts { return f }})
}

// TestInstallSuggestionsFromPlacements (DM-33): with the placements read,
// the suggestions are the members the environments an offering names the
// producer in are placed on that lack it, whether or not the producer's own
// install list names them; a member hosting another environment is not.
func TestInstallSuggestionsFromPlacements(t *testing.T) {
	_, digest, _ := strings.Cut(installPackage, "@")
	f := Facts{Producers: map[string][]InstalledProducer{"hub": {{Name: "provider-aws", Digest: digest}}, "eu-prod": {}, "us-prod": {}},
		Placements: map[string][]string{"production": {"hub", "us-prod", "eu-prod"}, "staging": {"dev-1"}}}
	in, err := placedKernel(t, f, nil).Install(t.Context(), installRef, "", time.Unix(0, 0))
	if err != nil || strings.Join(in.Suggestions, ",") != "eu-prod,us-prod" {
		t.Fatalf("%+v %v", in.Suggestions, err)
	}
}

// TestInstallSuggestionsFallbackListsMembersLacking: with no placements
// read, the suggestions are the members the producer names that lack it.
func TestInstallSuggestionsFallbackListsMembersLacking(t *testing.T) {
	_, digest, _ := strings.Cut(installPackage, "@")
	f := Facts{Producers: map[string][]InstalledProducer{"hub": {{Name: "provider-aws", Digest: digest}}, "eu-prod": {}}}
	in, err := placedKernel(t, f, nil).Install(t.Context(), installRef, "", time.Unix(0, 0))
	if err != nil || strings.Join(in.Suggestions, ",") != "eu-prod" || in.Claims != nil {
		t.Fatalf("%+v %v", in, err)
	}
}

// TestInstallDetailWhereClaimsRendered: each claim on an offering the
// producer makes names where it renders: a workload offering on the member
// its environment is placed on, a control-plane one on the hub; a use the
// caller may not see is never named, and uses read in part or not at all
// leave the detail partial.
func TestInstallDetailWhereClaimsRendered(t *testing.T) {
	f := Facts{Producers: map[string][]InstalledProducer{}, Placements: map[string][]string{"production": {"eu-prod"}}}
	uses := func(_ context.Context, kind Kind, r Ref) ([]Use, error) {
		if kind != KindOffering {
			t.Errorf("uses of a %s", kind)
		}
		if strings.HasSuffix(r.Repo, "/cache") {
			return []Use{{Service: "orders", Environment: "production"}}, nil
		}
		return []Use{{Service: "orders", Environment: "production"}, {Service: "billing"}, {Hidden: true}}, nil
	}
	in, err := placedKernel(t, f, uses).Install(t.Context(), installRef, "", time.Unix(0, 0))
	want := []ClaimPlace{
		{Offering: "cache", Service: "orders", Environment: "production", RendersOn: "control-plane"},
		{Offering: "pg", Service: "billing", RendersOn: "workload"},
		{Offering: "pg", Service: "orders", Environment: "production", RendersOn: "workload", Cluster: "eu-prod"},
	}
	if err != nil || !reflect.DeepEqual(in.Claims, want) || in.Partial != "" {
		t.Fatalf("%+v %q %v", in.Claims, in.Partial, err)
	}
	partly := func(_ context.Context, _ Kind, r Ref) ([]Use, error) {
		if strings.HasSuffix(r.Repo, "/cache") {
			return nil, errors.New("fleet down")
		}
		return nil, &PartialUses{Uses: []Use{{Service: "orders", Environment: "staging"}}, Reason: "a provider conflicts"}
	}
	in, err = placedKernel(t, f, partly).Install(t.Context(), installRef, "", time.Unix(0, 0))
	if err != nil || in.Completeness != completenessPartial || len(in.Claims) != 1 || in.Claims[0].Cluster != "" ||
		!strings.Contains(in.Partial, "the claims on cache: fleet down") || !strings.Contains(in.Partial, "the claims on pg: a provider conflicts") {
		t.Fatalf("%+v %q %v", in.Claims, in.Partial, err)
	}
}
