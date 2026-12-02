package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestDeclareProposesLabelOwner: the team label is listed as a proposed
// service.owner and stays out of pacto.yaml until accepted; accepted, it is
// declared under the owner rule.
func TestDeclareProposesLabelOwner(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	p, d := e.plan(t, e.req())
	if len(p.Fields) != 1 || p.Fields[0].Field != fieldOwner || p.Fields[0].Value != "team:billing" || p.Fields[0].Accepted ||
		!strings.HasPrefix(p.Fields[0].Source, "cluster:label ") || strings.Contains(string(d.raw), "owner") {
		t.Fatalf("%+v\n%s", p.Fields, d.raw)
	}
	p, d = e.plan(t, e.req(fieldOwner))
	c, err := contract.Parse(strings.NewReader(string(d.raw)))
	if err != nil || c.Service.Owner.Team != "billing" || p.Owner != "team:billing" || !p.Fields[0].Accepted || d.owner == nil {
		t.Fatalf("%v %+v\n%s", err, p, d.raw)
	}
}

// TestDeclareProposesCatalogFields: a catalog's domain is proposed in the
// plan alone, never in the record; accepted, pacto.yaml declares it.
func TestDeclareProposesCatalogFields(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	req := e.req()
	req.Proposed = []ProposedField{{Field: fieldDomain, Value: "billing", Source: "backstage-catalog component:default/invoices"}}
	p, d := e.plan(t, req)
	if !hasField(p.Fields, fieldDomain, false) || strings.Contains(string(d.raw), "domain") || strings.Contains(string(d.record.Marshal()), "service.domain") {
		t.Fatalf("%+v\n%s", p.Fields, d.raw)
	}
	req.Accept = []string{fieldDomain}
	p, d = e.plan(t, req)
	c, err := contract.Parse(strings.NewReader(string(d.raw)))
	if err != nil || c.Service.Domain != "billing" || !hasField(p.Fields, fieldDomain, true) {
		t.Fatalf("%v %+v\n%s", err, p.Fields, d.raw)
	}
}

// TestDeclareRefusesUnproposedField: accepting a domain nobody proposes is
// refused before anything is written.
// TestDeclareProposesCatalogOwner: with no team label a catalog's owner is
// proposed; accepted, pacto.yaml declares it under the owner rule.
func TestDeclareProposesCatalogOwner(t *testing.T) {
	t.Parallel()
	objs := billing(time.Now())
	objs[0] = kubeDeployment("billing", "invoices", "") // no team label
	e := newDeclareEnv(t, append(objs, identities())...)
	req := e.req()
	req.Proposed = []ProposedField{{Field: fieldOwner, Value: "team:billing-ops", Source: "backstage group:default/billing-ops"}}
	p, d := e.plan(t, req)
	if !hasField(p.Fields, fieldOwner, false) || !d.bundle.Contract.Service.Owner.IsEmpty() || strings.Contains(string(d.record.Marshal()), "service.owner") {
		t.Fatalf("%+v\n%s", p.Fields, d.raw)
	}
	req.Accept = []string{fieldOwner}
	p, d = e.plan(t, req)
	if c, err := contract.Parse(strings.NewReader(string(d.raw))); err != nil || c.Service.Owner.Team != "billing-ops" || !hasField(p.Fields, fieldOwner, true) {
		t.Fatalf("%v %+v\n%s", err, p.Fields, d.raw)
	}
}

func TestDeclareRefusesUnproposedField(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	_, _, err := e.svc.PlanDeclare(t.Context(), e.req(fieldDomain))
	if de := refusalOf(t, err); de.Code != refusal.RangeNotProposed {
		t.Fatalf("%+v", de)
	}
}

func hasField(fs []DeclaredField, field string, accepted bool) bool {
	for _, f := range fs {
		if f.Field == field && f.Accepted == accepted {
			return true
		}
	}
	return false
}

// TestCatalogProposals: the catalog's owner and system for the workload are
// proposed, and a catalog that names no such component proposes nothing.
func TestCatalogProposals(t *testing.T) {
	t.Parallel()
	page := `{"items":[{"apiVersion":"backstage.io/v1alpha1","kind":"Component","metadata":{"name":"invoices","namespace":"default"},` +
		`"spec":{"owner":"group:default/billing-ops","system":"billing"}}],"pageInfo":{}}`
	url := backstageStub(t, 200, page)
	got, err := (&Service{}).CatalogProposals(t.Context(), url, "", "invoices")
	want := []ProposedField{{Field: fieldOwner, Value: "team:billing-ops", Source: "backstage-catalog component:default/invoices"},
		{Field: fieldDomain, Value: "billing", Source: "backstage-catalog component:default/invoices"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := (&Service{}).CatalogProposals(t.Context(), url, "", "ledger"); err != nil || got != nil {
		t.Fatalf("%v %+v", err, got)
	}
}
