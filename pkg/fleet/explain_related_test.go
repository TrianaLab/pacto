package fleet

import (
	"encoding/json"
	"errors"
	"testing"
)

// TestExplainJSONKeepsFields: Explain answers what it answered before
// ExplainWith existed, every field and no related part.
func TestExplainJSONKeepsFields(t *testing.T) {
	q := relFleet(t, 0)
	for _, subject := range []string{"pay", "prod/k8s/pay"} {
		res, err := q.Explain(subject)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		for _, k := range []string{"meta", "subject", "kind", "status", "reasons"} {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: no %s in %s", subject, k, raw)
			}
		}
		if _, ok := m["related"]; ok {
			t.Errorf("%s: Explain carries related: %s", subject, raw)
		}
		same, _ := q.ExplainWith(subject, "", nil)
		if again, _ := json.Marshal(same); string(again) != string(raw) {
			t.Errorf("%s: ExplainWith without related = %s, Explain = %s", subject, again, raw)
		}
	}
}

func TestExplainWithRelated(t *testing.T) {
	q := relFleet(t, 0)
	res, err := q.ExplainWith("pay", "", &RelatedQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Related == nil || res.Related.Owner == nil || len(res.Related.Lists) != 7 || res.Related.Entity.Key != "pay" {
		t.Fatalf("related = %+v", res.Related)
	}
	one, err := q.ExplainWith("pay", KindService, &RelatedQuery{List: RelatedConsumers, Limit: 1, Offset: 1, Kind: KindOwner, Key: "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	if l := one.Related.Lists[RelatedConsumers]; len(one.Related.Lists) != 1 || len(l.Items) != 1 || l.Items[0].Entity.Key != "shop" {
		t.Errorf("one list page = %+v", one.Related.Lists)
	}
	if _, err := q.ExplainWith("pay", "", &RelatedQuery{List: RelatedUsers}); err == nil {
		t.Error("a list the kind does not answer must error")
	}
}

func TestExplainWithKind(t *testing.T) {
	q := relFleet(t, 0)
	for _, tc := range []struct {
		kind             EntityKind
		subject, wantKey string
		lists            int
	}{
		{KindService, "pay", "pay", 7},
		{KindTarget, "prod/k8s/pay", "prod/k8s/pay", 2},
		{KindOwner, "team:team-pay", "team:team-pay", 1},
		{KindDomain, "payments", "payments", 1},
	} {
		res, err := q.ExplainWith(tc.subject, tc.kind, &RelatedQuery{})
		if err != nil {
			t.Fatalf("%s %s: %v", tc.kind, tc.subject, err)
		}
		if res.Kind != string(tc.kind) || res.Subject != tc.wantKey || len(res.Related.Lists) != tc.lists {
			t.Errorf("%s %s = %+v", tc.kind, tc.subject, res)
		}
	}
	ext := egressFleet(t, map[string]string{"checkout": "shop"}, []ObservedEdge{{From: "checkout", To: "api.stripe.com", Count: 1}}, nil)
	if res, err := ext.ExplainWith("stripe", KindExternal, &RelatedQuery{}); err != nil || res.Subject != "external:stripe" || len(res.Related.Lists[RelatedUsers].Items) != 1 {
		t.Errorf("external = %+v %v", res, err)
	}
	if res, err := lifecycleFleet(t).ExplainWith("postgresql", KindOffering, &RelatedQuery{}); err != nil || res.Kind != "offering" || len(res.Related.Lists) != 2 {
		t.Errorf("offering = %+v %v", res, err)
	}
}

func TestExplainWithKindErrors(t *testing.T) {
	q := relFleet(t, 0)
	var nf *NotFoundError
	for _, k := range []EntityKind{KindService, KindTarget, KindOwner, KindExternal} {
		if _, err := q.ExplainWith("nobody-at-all", k, nil); !errors.As(err, &nf) {
			t.Errorf("an unknown %s = %v, want not found", k, err)
		}
	}
	if res, err := q.ExplainWith("payments", KindDomain, nil); err != nil || res.Related != nil || res.Subject != "payments" {
		t.Errorf("a domain without related = %+v %v", res, err)
	}
	var bad *InvalidQueryError
	if _, err := q.ExplainWith("pay", KindRevision, nil); !errors.As(err, &bad) || bad.Field != "kind" {
		t.Errorf("a revision kind = %v, want an invalid kind", err)
	}
}
