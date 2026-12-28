/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// routeDoc names a certificate configuration at the top and inside tls,
// and uses a gateway service, which no rendered configuration replaces.
const routeDoc = `{"type":"object","properties":{
  "host":{"type":"string"},
  "gateway":{"type":"string","x-pacto-service":"gateway"},
  "certificate":{"type":"string","x-pacto-dependency":"certificate"},
  "tls":{"type":"object","properties":{"certificate":{"type":"string","x-pacto-dependency":"certificate"}}}}}`

func decodeDoc(t *testing.T, s string) map[string]any {
	t.Helper()
	var doc map[string]any
	must(t, json.Unmarshal([]byte(s), &doc))
	return doc
}

func TestResolveDependencyRefs(t *testing.T) {
	in := map[string]any{"host": "tls", "gateway": "edge-gw", "certificate": "tls", "tls": map[string]any{"certificate": "edge"}}
	got, err := resolveDependencyRefs(in, decodeDoc(t, routeDoc), "staging", func(c string) (string, bool) { return "invoices-" + c + "-staging", true })
	if err != nil || got["host"] != "tls" || got["gateway"] != "edge-gw" || got["certificate"] != "invoices-tls-staging" ||
		got["tls"].(map[string]any)["certificate"] != "invoices-edge-staging" {
		t.Fatalf("got %+v %v", got, err)
	}
	if in["certificate"] != "tls" || in["tls"].(map[string]any)["certificate"] != "edge" {
		t.Fatalf("the intent's values changed: %+v", in)
	}
}

func TestResolveDependencyRefsNotProvisioned(t *testing.T) {
	_, err := resolveDependencyRefs(map[string]any{"tls": map[string]any{"certificate": "tls"}}, decodeDoc(t, routeDoc), "staging",
		func(string) (string, bool) { return "", false })
	if err == nil || err.Error() != "ParameterOutOfRange: tls.certificate names tls, which is not provisioned in staging" {
		t.Fatalf("got %v", err)
	}
	// renderedBy names nothing only for a configuration the intent deletes.
	p := intent(1, delivery.ProvisionDelete, nil)
	p.Changes[0].Configuration = "tls"
	if _, ok := renderedBy(p)("tls"); ok {
		t.Fatal("a deleted configuration rendered")
	}
	if name, ok := renderedBy(p)("database"); !ok || name != delivery.ResourceName(svc.Domain, svc.Name, "database", "staging") {
		t.Fatalf("database renders %q %v", name, ok)
	}
}

// TestRunnerSubstitutesDependency: the object carries the rendered name of
// the configuration a field names, and the report lists no mismatch for
// it; a field naming nothing provisioned applies nothing.
func TestRunnerSubstitutesDependency(t *testing.T) {
	const doc = `{"type":"object","properties":{"class":{"type":"string","enum":["small"]},"backup":{"type":"string","x-pacto-dependency":"bucket"}}}`
	e := newAdapterEnv(t)
	e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) { return offeringBundle(doc), nil }
	e.push(e.key, intent(1, delivery.ProvisionCreate, map[string]any{"class": "small", "backup": "archive"}))
	e.tick()
	want := delivery.ResourceName(svc.Domain, svc.Name, "archive", "staging")
	if u := e.object(); u == nil || u.Object["spec"].(map[string]any)["backup"] != want {
		t.Fatalf("object %+v", u)
	}
	if p := provisioned(t, e.reports()[0]); len(p.Mismatches) != 0 {
		t.Fatalf("mismatches %v", p.Mismatches)
	}
	e = newAdapterEnv(t)
	e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) { return offeringBundle(doc), nil }
	p := intent(1, delivery.ProvisionCreate, map[string]any{"class": "small", "backup": "database"})
	p.Changes = append(p.Changes, delivery.ProvisionIntentChange{ProvisionChange: delivery.ProvisionChange{Configuration: "database", Action: delivery.ProvisionDelete}})
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange, p.Changes[1].ProvisionChange})
	e.push(e.key, p)
	e.tick()
	if u := e.object(); u != nil {
		t.Fatalf("applied %+v", u)
	}
	if !e.logged("ParameterOutOfRange: backup names database, which is not provisioned in staging") {
		t.Fatalf("logs %v", e.logs)
	}
}
