package cli

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestApproveNamesUnknowns: an approve names every unknown the change asks a person to accept, by check or gate/check,
// or it is refused before any login with the list and the full command to copy; a flag naming a failing gate is
// refused; a decision is always named.
func TestApproveNamesUnknowns(t *testing.T) {
	e := newKeylessEnv(t, "", "alice@acme.example")
	var accepts []any
	plain := e.d.newDynamic
	e.d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		ops := c.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}).Namespace("prod")
		o, _ := ops.Get(context.Background(), "held", metav1.GetOptions{})
		_ = unstructured.SetNestedSlice(o.Object, []any{
			map[string]any{"gate": "vuln", "check": "pacto.vulnerabilities"},
			map[string]any{"gate": "verify", "check": "prod-vulns"},
		}, "status", "plan", "floor", "unknowns")
		_, _ = ops.Update(context.Background(), o, metav1.UpdateOptions{})
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "approvals", func(a k8stesting.Action) (bool, runtime.Object, error) {
			accepts, _, _ = unstructured.NestedSlice(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "accepts")
			return false, nil, nil
		})
		return c, err
	}
	next := "pacto delivery approve -n prod held --decision approve --accept-unknown vuln/pacto.vulnerabilities --accept-unknown verify/prod-vulns"
	for name, c := range map[string]struct {
		args []string
		code refusal.Code
		says []string
	}{
		"none named":       {nil, refusal.UnknownsNotAccepted, []string{"vuln/pacto.vulnerabilities", "verify/prod-vulns", next}},
		"one left out":     {[]string{"--accept-unknown", "pacto.vulnerabilities"}, refusal.UnknownsNotAccepted, []string{"verify/prod-vulns", next}},
		"a failing gate":   {[]string{"--accept-unknown", "pacto.vulnerabilities", "--accept-unknown", "prod-vulns", "--accept-unknown", "check/pacto.contract"}, refusal.NotAnUnknown, []string{"check/pacto.contract"}},
		"a reject accepts": {[]string{"--decision", "reject", "--note", "no", "--accept-unknown", "prod-vulns"}, refusal.NotAnUnknown, []string{"verify/prod-vulns"}},
	} {
		_, _, err := e.run(t, c.args...)
		r, ok := refusal.As(err)
		if !ok || r.Code != c.code {
			t.Fatalf("%s: %v", name, err)
		}
		for _, s := range c.says {
			if !strings.Contains(r.Text(), s) {
				t.Fatalf("%s: the refusal does not say %q: %s", name, s, r.Text())
			}
		}
	}
	if e.logins != 0 || e.created != 0 {
		t.Fatalf("a refused decision logged in %d times, created %d Approvals", e.logins, e.created)
	}
	out, _, err := e.run(t, "--keyless=false", "--accept-unknown", "pacto.vulnerabilities", "--accept-unknown", "verify/prod-vulns")
	if err != nil || e.created != 1 || len(accepts) != 2 ||
		!strings.HasSuffix(strings.TrimSpace(out), ", accepting 2 unknowns: vuln/pacto.vulnerabilities, verify/prod-vulns") || !strings.HasPrefix(out, "recorded approve on prod/held as Approval") {
		t.Fatalf("every unknown named: %q %v, accepts %v", out, err, accepts)
	}
	e.d.newDynamic = plain
	if _, _, err := e.run(t, "--decision", ""); err == nil || !strings.Contains(err.Error(), "ame your decision with --decision") {
		t.Fatalf("no decision named: %v", err)
	}
}
