package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// newRouteCreateEnv is a createEnv whose golden path also routes
// invoices.apps.acme.io through the http-route offering, with a staging
// and a prod environment.
func newRouteCreateEnv(t *testing.T) *createEnv {
	t.Helper()
	e := newCreateEnv(t, nil)
	e.publishBundle(t, e.host+"/acme/route", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice:\n  name: route\n  version: 1.0.0\n  offering: http-route\n" +
			"configurations:\n  - name: routing\n    schema: s.json\n    required: true\n",
		"s.json": `{"type":"object","additionalProperties":false,"properties":{"host":{"type":"string","x-pacto-allowed":"domains","x-pacto-tier":"contract"}}}`,
	}, nil)
	golden := map[string]string{
		"pacto.yaml": "pactoVersion: \"2.4\"\nservice:\n  name: go-http\n  version: 1.2.0\n  owner: {team: platform}\n  template: {}\n" +
			"configurations:\n  - name: route\n    ref: oci://" + e.host + "/acme/route:1.0.0\n    configuration: routing\n" +
			"    values: {host: invoices.apps.acme.io}\n    required: true\n" +
			"environments:\n  - name: staging\n    file: environments/staging.yaml\n  - name: prod\n    file: environments/prod.yaml\n",
		"environments/staging.yaml": "route: {}\n",
		"environments/prod.yaml":    "{}\n",
	}
	e.path = "oci://" + e.host + "/acme/paths/go-http@" + e.publishBundle(t, e.host+"/acme/paths/go-http", "4.0.0", golden, nil)
	return e
}

// routeReq is ana's create of invoices with the http-route offering
// consumable and allowed as the installation lists of each environment.
func (e *createEnv) routeReq(t *testing.T, allowed map[string]*validation.AllowedLists) DeclareRequest {
	req := e.createReq(t)
	req.Create.Consumable["http-route"] = CreateOffering{Repository: "oci://" + e.host + "/acme/route"}
	if allowed != nil {
		req.Create.AllowedFor = func(env string) *validation.AllowedLists { return allowed[env] }
	}
	return req
}

func TestCreateRefusesHostNotAllowed(t *testing.T) {
	e := newRouteCreateEnv(t)
	lists := &validation.AllowedLists{Domains: []string{"apps.example.io"}}
	req := e.routeReq(t, map[string]*validation.AllowedLists{"staging": lists, "prod": lists})
	p, de := e.planRefused(t, req)
	if p.IntentDigest != "" || len(de.Refusals) != 1 {
		t.Fatalf("%+v", de)
	}
	r := de.Refusals[0]
	if r.Code != refusal.HostNotAllowed || r.Path != "configurations[route].values.host" || !strings.Contains(r.Message, "apps.example.io") ||
		!strings.Contains(r.Message, "(environment staging)") {
		t.Fatalf("%+v", r)
	}
	// Publishing refuses the same way and pushes nothing.
	e.withOwnerPolicy(t)
	e.login(personToken("ana@acme.com"))
	if _, err := e.svc.Declare(t.Context(), req); createRefusalOf(t, err).Code != refusal.HostNotAllowed {
		t.Fatalf("%v", err)
	}
	if tags := e.tags(t); len(tags) != 0 {
		t.Fatalf("a refused create pushed %v", tags)
	}
}

// TestCreateChecksTargetInstallationList: each environment is checked
// against the list of the installation it targets, never an intersection.
func TestCreateChecksTargetInstallationList(t *testing.T) {
	e := newRouteCreateEnv(t)
	a, b := &validation.AllowedLists{Domains: []string{"apps.acme.io"}}, &validation.AllowedLists{Domains: []string{"prod.acme.io"}}
	_, de := e.planRefused(t, e.routeReq(t, map[string]*validation.AllowedLists{"staging": a, "prod": b}))
	if len(de.Refusals) != 1 || de.Refusals[0].Code != refusal.HostNotAllowed || !strings.Contains(de.Refusals[0].Message, "(environment prod)") ||
		strings.Contains(de.Refusals[0].Message, "staging") {
		t.Fatalf("%+v", de.Refusals)
	}
	e.plan(t, e.routeReq(t, map[string]*validation.AllowedLists{"staging": a, "prod": a}))
}

// TestCreateWithoutListsIsInfoOnly: an environment whose installation list
// is not read refuses nothing here; the plan notes the unchecked list (the
// gate checks it at plan), and drops the note once every list was read.
func TestCreateWithoutListsIsInfoOnly(t *testing.T) {
	e := newRouteCreateEnv(t)
	unchecked := func(p *DeclarePlan) bool {
		return slices.ContainsFunc(p.Notes, func(n string) bool {
			return strings.HasPrefix(n, "configurations[route].values.host: ") && strings.Contains(n, string(refusal.AllowedListUnchecked))
		})
	}
	a := &validation.AllowedLists{Domains: []string{"apps.acme.io"}}
	for _, allowed := range []map[string]*validation.AllowedLists{nil, {"staging": a}} {
		if p, _ := e.plan(t, e.routeReq(t, allowed)); !unchecked(p) {
			t.Fatalf("%v: notes %q", allowed, p.Notes)
		}
	}
	if p, _ := e.plan(t, e.routeReq(t, map[string]*validation.AllowedLists{"staging": a, "prod": a})); unchecked(p) {
		t.Fatalf("notes %q", p.Notes)
	}
}
