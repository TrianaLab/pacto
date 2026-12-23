/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package admission

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/crossplaneadapter"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// conformanceRow is the part of a row of the core's conformance table this
// driver reads.
type conformanceRow struct {
	Name      string `json:"name"`
	Fixture   string `json:"fixture"`
	Admission string `json:"admission"`
}

// admissionCases make each row's mistake by hand, as a namespace editor,
// and return the apiserver's answer.
var admissionCases = map[string]func(t *testing.T) error{
	"pointer source changed by hand": func(t *testing.T) error {
		u := mustCreate(t, as(fluxUser), ociRepo(uniq("conf")))
		u.Object["spec"].(map[string]any)["url"] = "oci://elsewhere.example/apps/payments"
		return as("alice").Update(context.Background(), u)
	},
	// A tag is never in the accepted list, which holds only the digests of
	// verified producers naming this cluster.
	"producer package not digest pinned": func(t *testing.T) error {
		u := obj("pkg.crossplane.io/v1", "Provider", uniq("provider-aws"), map[string]string{"pacto.trianalab.io/block": "provider-aws"},
			map[string]any{"package": "xpkg.example/provider-aws:v1.14.0", "skipDependencyResolution": true})
		u.SetNamespace("")
		return as(producerInstaller).Create(context.Background(), u)
	},
	// A person binds an identity to the agents' read-only role by hand
	// instead of publishing the agent-access block.
	"agent access binding written by hand": func(t *testing.T) error {
		u := obj("rbac.authorization.k8s.io/v1", "RoleBinding", uniq("pacto-agent-access"), map[string]string{"pacto.trianalab.io/block": "agent-access"}, nil)
		delete(u.Object, "spec")
		u.SetNamespace("prod")
		u.Object["roleRef"] = map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "d-pacto-operator-agent-read"}
		u.Object["subjects"] = []any{map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "User", "name": "mallory@evil.io"}}
		return as("alice").Create(context.Background(), u)
	},
	// A person declares an adoption step on an Application by hand instead
	// of publishing it through the adoption block.
	"adoption annotation written by hand": func(t *testing.T) error {
		u := obj("argoproj.io/v1alpha1", "Application", uniq("adopt-hand"), nil, map[string]any{"project": "default"})
		u.SetAnnotations(map[string]string{"pacto.trianalab.io/gate": "impact"})
		return as("alice").Create(context.Background(), u)
	},
	// A namespace editor writes what the promoter applies from OCI, or what
	// ships inside a published service version.
	"stage written outside its block": func(t *testing.T) error {
		return as("alice").Create(context.Background(), obj("delivery.pacto.trianalab.io/v1", "Stage", uniq("conf"), nil, map[string]any{
			"service": map[string]any{"name": "payments"}, "environment": "staging", "applyRef": map[string]any{"name": "payments"}}))
	},
	"pacto resource written outside its block": func(t *testing.T) error {
		return as("alice").Create(context.Background(), obj("pacto.trianalab.io/v1", "Pacto", uniq("conf"), nil, map[string]any{
			"contractRef": map[string]any{"oci": "oci://reg.example/acme/payments:1.0.0"}, "target": map[string]any{"workloadRef": map[string]any{"name": "payments", "kind": "Deployment"}}}))
	},
	"bound pacto resource edited by hand": func(t *testing.T) error {
		u := mustCreate(t, as(controller), obj("pacto.trianalab.io/v1", "Pacto", uniq("bound"), map[string]string{"delivery.pacto.trianalab.io/managed-by": "pacto"},
			map[string]any{"contractRef": map[string]any{"oci": "reg.example/acme/payments@" + digestA}, "target": map[string]any{"serviceName": "payments"}}))
		u.Object["spec"].(map[string]any)["target"] = map[string]any{"serviceName": "elsewhere"}
		return as("alice").Update(context.Background(), u)
	},
	"catalog composite written outside its block": func(t *testing.T) error {
		return as("alice").Create(context.Background(), obj("catalog.pacto.trianalab.io/v1", "PostgreSQL", uniq("hand-db"), nil, map[string]any{"version": "17"}))
	},
	// Crossplane core composes an access kind; an operator that copies the
	// composed label onto what it writes under its own account is not
	// guarded (TestComposedAccessIsCrossplaneCoreOnly).
	"producer resource not allowed": func(t *testing.T) error {
		u := obj("rbac.authorization.k8s.io/v1", "ClusterRole", uniq("composed"), map[string]string{"crossplane.io/composite": "db-x1"}, nil)
		delete(u.Object, "spec")
		u.SetNamespace("")
		return as(crossplaneCore).Create(context.Background(), u)
	},
}

// intentCases make each row's mistake as a provision intent signed by an
// agent identity, built from the row's fixture (the offering's producers
// file and the installation's budget), and return what the Crossplane
// adapter answers before it writes anything: a signed intent never reaches
// the apiserver as a request, so the adapter is its admission.
var intentCases = map[string]bool{"over budget": true, "producer declares no cost": true}

// intentMistake is the adapter's refusal of an agent's intent planning the
// fixture's claim: its class, priced by the fixture's producers file, on top
// of the claims the fixture's installation holds, under its budget.
func intentMistake(t *testing.T, fixture string) error {
	dir := filepath.Join("..", "..", "..", "..", "pkg", "block", "testdata", "conformance", fixture)
	read := func(name string, into any) {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(raw, into); err != nil {
			t.Fatal(err)
		}
	}
	var inst struct {
		Budget block.Budget  `json:"budget"`
		Claims []block.Claim `json:"claims"`
	}
	read("budget.yaml", &inst)
	var consumer struct {
		Configurations []struct {
			Values map[string]any `json:"values"`
		} `json:"configurations"`
	}
	read("pacto.yaml", &consumer)
	raw, err := os.ReadFile(filepath.Join(dir, "producers.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	bind, err := producer.ParseBinding(raw)
	if err != nil {
		t.Fatal(err)
	}
	class, _ := consumer.Configurations[0].Values["class"].(string)
	c := delivery.ProvisionIntentChange{ProvisionChange: delivery.ProvisionChange{Action: delivery.ProvisionCreate, Offering: "pg", Class: class}}
	p := delivery.ProvisionIntent{Environment: "staging", Changes: []delivery.ProvisionIntentChange{c},
		RequestedBy: &delivery.PublisherIdentity{Issuer: "https://issuer.example", Subject: "agent@example.com", Class: delivery.ClassAgent}}
	if why := crossplaneadapter.BudgetRefusal(p, c, bind.Cost, inst.Claims, inst.Budget, time.Now()); why != "" {
		return errors.New(why)
	}
	return nil
}

// TestConformanceAdmission drives the admission column of the conformance
// table against the rendered policies: each row the admission layer sees
// is refused with a message that starts with the row's code and ends with
// the catalog's next step. NamespaceNotOwned rows run in the offeringonly
// package, whose apiserver binds nothing to system:authenticated (the
// namespace guard's authorizer check needs that).
func TestConformanceAdmission(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "pkg", "block", "testdata", "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []conformanceRow `json:"rows"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, row := range doc.Rows {
		if row.Admission == "n/a" || row.Admission == string(refusal.NamespaceNotOwned) || strings.HasPrefix(row.Admission, "pending: ") {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			mistake, ok := admissionCases[row.Name]
			if intentCases[row.Name] {
				mistake, ok = func(t *testing.T) error { return intentMistake(t, row.Fixture) }, true
			}
			if !ok {
				t.Fatalf("no admission case makes %q", row.Name)
			}
			code, _ := refusal.Parse(row.Admission)
			e, ok := refusal.Lookup(code)
			if !ok {
				t.Fatalf("%s is not in the catalog", row.Admission)
			}
			err := mistake(t)
			if intentCases[row.Name] {
				if err == nil || !strings.HasPrefix(err.Error(), row.Admission+": ") {
					t.Fatalf("the adapter answered %v, want a refusal naming %s", err, row.Admission)
				}
			} else {
				denied(t, err, "denied request: "+row.Admission+": ")
			}
			if !strings.HasSuffix(strings.TrimSpace(err.Error()), ". Next: "+e.Next) {
				t.Fatalf("%v does not end with the catalog's next step %q", err, e.Next)
			}
		})
		ran++
	}
	if ran == 0 {
		t.Fatal("no conformance row reaches admission")
	}
}

// crossplaneCore is Crossplane core's account in the rendered policies.
const crossplaneCore = "system:serviceaccount:crossplane-system:crossplane"

// TestComposedAccessIsCrossplaneCoreOnly: an access kind carrying the
// composed label is refused when Crossplane core writes it; an operator that
// copies its custom resource's labels onto the ServiceAccount it writes
// under its own account (the OpenTelemetry Operator's collector) is admitted.
func TestComposedAccessIsCrossplaneCoreOnly(t *testing.T) {
	sa := func() *unstructured.Unstructured {
		u := obj("v1", "ServiceAccount", uniq("collector"), map[string]string{"crossplane.io/composite": "otel-x1"}, nil)
		delete(u.Object, "spec")
		return u
	}
	denied(t, as(crossplaneCore).Create(context.Background(), sa()), "ProducerResourceNotAllowed: ")
	allowed(t, as("system:serviceaccount:opentelemetry-operator-system:opentelemetry-operator").Create(context.Background(), sa()))
}
