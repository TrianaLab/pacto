package facts

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestCallersOfAnOutsideSystemAreOneList (R13-09): a contract that stands for an outside system (stripe-api is Stripe)
// is called by that system's one caller list, its own dependents once each; external.callers names the same list, and
// an outside system this view does not read is an error, never an empty list.
func TestCallersOfAnOutsideSystemAreOneList(t *testing.T) {
	c := func(name string, deps ...contract.Dependency) fleet.RawRevision {
		k := &contract.Contract{PactoVersion: "2.1", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}, Dependencies: deps}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: k, FS: fstest.MapFS{}}, Digest: "sha256:" + name}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{
		c("checkout", contract.Dependency{Name: "Stripe", External: true, Version: "v1"}),
		c("stripe-api"),
		c("front", contract.Dependency{Name: "stripe-api", Ref: "oci://x/stripe-api"}),
	}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	if got, err := serviceCallers(q, Scope{Object: "stripe-api"}); err != nil || !slices.Equal(callerNames(got), []string{"checkout", "front"}) {
		t.Errorf("service.callers of stripe-api = %v %v, want checkout and front once", got, err)
	}
	if got, err := externalCallers(q, Scope{Object: "stripe"}); err != nil || !slices.Equal(callerNames(got), []string{"checkout", "front"}) {
		t.Errorf("external.callers of stripe = %v %v", got, err)
	}
	var fe *Error
	if _, err := externalCallers(q, Scope{Object: "nope"}); !errors.As(err, &fe) {
		t.Errorf("an outside system not in view: %v", err)
	}
}

// TestRegistryHeldIsTheNewestListedRevision: registry.held names the listed block of exactly the service's name, none
// when the index lists only other names, unknown without a registry, and the listing's error when it does not read.
func TestRegistryHeldIsTheNewestListedRevision(t *testing.T) {
	in := func(f func(kind, q string) ([]Block, error)) Input { return Input{Live: &Live{BlocksNamed: f}} }
	listed := func(string, string) ([]Block, error) {
		return []Block{{Name: "shop-v2", Ref: "oci://reg.io/acme/shop-v2:1.0.0"}, {Name: "shop", Ref: "oci://reg.io/acme/shop:1.2.0"}}, nil
	}
	if rows, known, err := registryHeld(in(listed), Scope{Object: "shop"}); err != nil || !known || !slices.Equal(rows, []string{"oci://reg.io/acme/shop:1.2.0"}) {
		t.Errorf("held = %v %v %v", rows, known, err)
	}
	if rows, known, err := registryHeld(in(listed), Scope{Object: "sho"}); err != nil || !known || len(rows) != 0 {
		t.Errorf("a name the index does not list = %v %v %v", rows, known, err)
	}
	if _, known, _ := registryHeld(Input{}, Scope{Object: "shop"}); known {
		t.Error("no registry read is known")
	}
	boom := errors.New("registry down")
	if _, _, err := registryHeld(in(func(string, string) ([]Block, error) { return nil, boom }), Scope{Object: "shop"}); !errors.Is(err, boom) {
		t.Errorf("an unread listing: %v", err)
	}
}

// TestObjectOwnerWithNoFleet: a service object with no fleet to read is an owner Pacto cannot tell, never a team.
func TestObjectOwnerWithNoFleet(t *testing.T) {
	if o := ObjectOwner(nil, &Caller{Teams: []string{"web"}}, "service:shop"); o.Known || len(o.Teams) != 0 {
		t.Errorf("owner = %+v", o)
	}
}

// TestOutsideSystemOwnerIsItsOneRecord (RC84): an outside system and every contract that stands for it read the
// system's one owner record: nobody (known) until a claim counts, then the claimer's team, never the team the
// standing contract declares; an outside system this view does not read is unknown.
func TestOutsideSystemOwnerIsItsOneRecord(t *testing.T) {
	c := func(name string, deps ...contract.Dependency) fleet.RawRevision {
		k := &contract.Contract{PactoVersion: "2.1", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}, Dependencies: deps}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: k, FS: fstest.MapFS{}}, Digest: "sha256:" + name}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{
		c("checkout", contract.Dependency{Name: "Stripe", External: true, Version: "v1"}), c("stripe-api"),
	}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []string{"external:stripe", "service:stripe-api"} {
		if got := ObjectOwner(fleet.NewQuery(snap), nil, o); !got.Known || len(got.Teams) != 0 {
			t.Errorf("%s unclaimed: %+v", o, got)
		}
	}
	if got := ObjectOwner(fleet.NewQuery(snap), nil, "external:nope"); got.Known {
		t.Errorf("an outside system not in view: %+v", got)
	}
	snap.Externals["stripe"].Claim = &fleet.ExternalClaim{Service: "billing", Owner: "billing", OwnerKey: "team:billing"}
	for _, o := range []string{"external:stripe", "service:stripe-api"} {
		if got := ObjectOwner(fleet.NewQuery(snap), nil, o); !got.Known || !slices.Equal(got.Teams, []string{contract.TeamName("billing")}) {
			t.Errorf("%s claimed: %+v", o, got)
		}
	}
}

// callerNames is the name of each caller row (callerRow), in order.
func callerNames(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		v, _ := url.ParseQuery(r)
		out[i] = v.Get("name")
	}
	return out
}
