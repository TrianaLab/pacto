package block

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestSummaryRows: needs are counted by offering in first order, with a or
// an; serves say who they serve; nothing needed or served says nothing.
func TestSummaryRows(t *testing.T) {
	got := SummaryRows([]string{"postgresql", "bucket", "", "http-route", "bucket", "oidc-auth"},
		[]contract.InterfaceServe{{Name: "otlp", Allow: "ingest.allow"}, {Name: "ui"}, {Name: "logs", Allow: contract.ServeAllowAny}})
	want := []string{"Needs: a postgresql, 2 instances of bucket, a http-route and an oidc-auth", "Serves: otlp (to services you allow) · ui · logs (to any service)"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if SummaryRows(nil, nil) != nil || !slices.Equal(NeedOfferings([]Need{{Offering: "a"}, {Offering: "b"}}), []string{"a", "b"}) {
		t.Fatal("empty")
	}
}

// TestAllowEditAppendsOnce: the access edit writes the configuration again
// with the entry under the allow path, making the path when it is missing
// and adding an entry it holds once.
func TestAllowEditAppendsOnce(t *testing.T) {
	allowOf := func(edit string) any {
		var e struct {
			Remove []string                 `json:"remove_configuration_refs"`
			Add    []contract.Configuration `json:"add_configuration_refs"`
		}
		if err := json.Unmarshal([]byte(edit), &e); err != nil || len(e.Add) != 1 || !slices.Equal(e.Remove, []string{"stack"}) {
			t.Fatalf("%s %v", edit, err)
		}
		return e.Add[0].Values["ingest"].(map[string]any)["allow"]
	}
	cfg := contract.Configuration{Name: "stack", Ref: "oci://r/x:1@sha256:a"}
	if got := allowOf(allowEdit(cfg, "ingest.allow", "payments/cart")); !reflect.DeepEqual(got, []any{"payments/cart"}) {
		t.Fatalf("%+v", got)
	}
	cfg.Values = map[string]any{"ingest": map[string]any{"allow": []any{"payments/cart"}}}
	if got := allowOf(allowEdit(cfg, "ingest.allow", "payments/cart")); !reflect.DeepEqual(got, []any{"payments/cart"}) {
		t.Fatalf("twice: %+v", got)
	}
}

// TestCoreFieldRefusalIsCorrectable: an interface refusal at a field of the
// core with the catalog's next is corrected with that field set (R16-13),
// and a first version with no owner is refused at its owner field.
func TestCoreFieldRefusalIsCorrectable(t *testing.T) {
	e, _ := refusal.Lookup(refusal.InterfaceInvalid)
	r := refusal.New(refusal.InterfaceInvalid, "core.properties.size", "size has no default")
	r.CLI = e.Next
	if !correctable(r) {
		t.Fatalf("%+v", r)
	}
	if o := OwnerRequiredFirst("pg", "offered"); o.Code != refusal.OwnerRequired || o.Path != "owner" || o.Message != "Name the team that owns pg: it is offered for the first time." {
		t.Fatalf("%+v", o)
	}
}
