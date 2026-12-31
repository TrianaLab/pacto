package block

import (
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

func TestPartsFollowNeedsToTheHead(t *testing.T) {
	got := PartsOf(map[string][]string{"lgtm": {"grafana-db"}, "grafana-db": {"backups"}}, nil)
	if want := (PartIndex{Head: map[string]string{"grafana-db": "lgtm", "backups": "lgtm"}, Shared: map[string][]string{}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// TestPartOfSharedPartFoldsUnderNeither: a part two heads reach is shared
// by both, and so is what it needs.
func TestPartOfSharedPartFoldsUnderNeither(t *testing.T) {
	got := PartsOf(map[string][]string{"lgtm": {"telemetry"}, "other": {"telemetry"}, "telemetry": {"keys"}}, nil)
	want := PartIndex{Head: map[string]string{}, Shared: map[string][]string{"telemetry": {"lgtm", "other"}, "keys": {"lgtm", "other"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// TestPartOfCycleMembersAreHeads: the members of a cycle nothing outside it
// needs are heads, and so is a configuration that needs itself.
func TestPartOfCycleMembersAreHeads(t *testing.T) {
	got := PartsOf(map[string][]string{"a": {"b"}, "b": {"a"}, "c": {"c"}}, nil)
	if len(got.Head) != 0 || len(got.Shared) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// TestPartOfCycleReachedFromAHeadFoldsUnderIt: the route and login cycle of
// an authenticated UI folds under the head that needs it.
func TestPartOfCycleReachedFromAHeadFoldsUnderIt(t *testing.T) {
	got := PartsOf(map[string][]string{"lgtm": {"ui-route", "ui-login"}, "ui-route": {"ui-login"}, "ui-login": {"ui-route"}}, nil)
	if want := map[string]string{"ui-route": "lgtm", "ui-login": "lgtm"}; !reflect.DeepEqual(got.Head, want) || len(got.Shared) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// TestPartsOfReadsPartOf (D3): the parts a service claims from a composed
// offering fold under the claim they name in partOf, a head that is only a
// name, beside the parts its needs reach.
func TestPartsOfReadsPartOf(t *testing.T) {
	cfgs := []contract.Configuration{{Name: "data-db", PartOf: "data"}, {Name: "data-route", PartOf: "data"}, {Name: "web"}, {Name: "web-db"}}
	got := PartsOf(map[string][]string{"web": {"web-db"}, "data-db": nil}, cfgs)
	want := PartIndex{Head: map[string]string{"data-db": "data", "data-route": "data", "web-db": "web"}, Shared: map[string][]string{}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}
