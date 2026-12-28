package block

import (
	"reflect"
	"testing"
)

func TestPartsFollowNeedsToTheHead(t *testing.T) {
	got := PartsOf(map[string][]string{"lgtm": {"grafana-db"}, "grafana-db": {"backups"}})
	if want := (PartIndex{Head: map[string]string{"grafana-db": "lgtm", "backups": "lgtm"}, Shared: map[string][]string{}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// TestPartOfSharedPartFoldsUnderNeither: a part two heads reach is shared
// by both, and so is what it needs.
func TestPartOfSharedPartFoldsUnderNeither(t *testing.T) {
	got := PartsOf(map[string][]string{"lgtm": {"telemetry"}, "other": {"telemetry"}, "telemetry": {"keys"}})
	want := PartIndex{Head: map[string]string{}, Shared: map[string][]string{"telemetry": {"lgtm", "other"}, "keys": {"lgtm", "other"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// TestPartOfCycleMembersAreHeads: the members of a cycle nothing outside it
// needs are heads, and so is a configuration that needs itself.
func TestPartOfCycleMembersAreHeads(t *testing.T) {
	got := PartsOf(map[string][]string{"a": {"b"}, "b": {"a"}, "c": {"c"}})
	if len(got.Head) != 0 || len(got.Shared) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// TestPartOfCycleReachedFromAHeadFoldsUnderIt: the route and login cycle of
// an authenticated UI folds under the head that needs it.
func TestPartOfCycleReachedFromAHeadFoldsUnderIt(t *testing.T) {
	got := PartsOf(map[string][]string{"lgtm": {"ui-route", "ui-login"}, "ui-route": {"ui-login"}, "ui-login": {"ui-route"}})
	if want := map[string]string{"ui-route": "lgtm", "ui-login": "lgtm"}; !reflect.DeepEqual(got.Head, want) || len(got.Shared) != 0 {
		t.Fatalf("got %+v", got)
	}
}
