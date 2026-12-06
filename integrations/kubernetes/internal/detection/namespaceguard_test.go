/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package detection

import (
	"context"
	"errors"
	"strings"
	"testing"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v4/pkg/detect"
)

func TestParseNamespaceGuardState(t *testing.T) {
	for _, s := range append([]string{""}, detect.NamespaceGuardStates...) {
		if got, err := ParseNamespaceGuardState(s); err != nil || got != s {
			t.Errorf("%q: got %q, %v", s, got, err)
		}
	}
	if _, err := ParseNamespaceGuardState("maybe"); err == nil || !strings.Contains(err.Error(), "adapter-disabled") {
		t.Errorf("maybe: %v", err)
	}
}

const guardName = "pacto-delivery-offering-only"

// guardObjects are a binding and a policy that refuse, changed by edit.
func guardObjects(edit func(*admissionregistrationv1.ValidatingAdmissionPolicyBinding, *admissionregistrationv1.ValidatingAdmissionPolicy)) []client.Object {
	fail := admissionregistrationv1.Fail
	b := &admissionregistrationv1.ValidatingAdmissionPolicyBinding{ObjectMeta: metav1.ObjectMeta{Name: guardName},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicyBindingSpec{PolicyName: guardName,
			ValidationActions: []admissionregistrationv1.ValidationAction{admissionregistrationv1.Deny}}}
	p := &admissionregistrationv1.ValidatingAdmissionPolicy{ObjectMeta: metav1.ObjectMeta{Name: guardName, Generation: 2},
		Spec:   admissionregistrationv1.ValidatingAdmissionPolicySpec{FailurePolicy: &fail},
		Status: admissionregistrationv1.ValidatingAdmissionPolicyStatus{ObservedGeneration: 2}}
	edit(b, p)
	return []client.Object{b, p}
}

func guardClient(funcs interceptor.Funcs, objs ...client.Object) client.Client {
	s := newScheme()
	_ = admissionregistrationv1.AddToScheme(s)
	return fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).WithInterceptorFuncs(funcs).Build()
}

func TestNamespaceGuardEntry(t *testing.T) {
	ignore := admissionregistrationv1.Ignore
	type edit = func(*admissionregistrationv1.ValidatingAdmissionPolicyBinding, *admissionregistrationv1.ValidatingAdmissionPolicy)
	none := func(*admissionregistrationv1.ValidatingAdmissionPolicyBinding, *admissionregistrationv1.ValidatingAdmissionPolicy) {
	}
	actions := func(a ...admissionregistrationv1.ValidationAction) edit {
		return func(b *admissionregistrationv1.ValidatingAdmissionPolicyBinding, _ *admissionregistrationv1.ValidatingAdmissionPolicy) {
			b.Spec.ValidationActions = a
		}
	}
	forbidden := apierrors.NewForbidden(schema.GroupResource{Group: "admissionregistration.k8s.io", Resource: "validatingadmissionpolicybindings"}, guardName, errors.New("no"))
	for _, c := range []struct {
		name        string
		objs        []client.Object
		funcs       interceptor.Funcs
		provisioner string
		value, ev   string
		complete    string
	}{
		{name: "present and refusing", objs: guardObjects(none), value: "on", ev: "refuses hand-written claims and namespaced XRs (kinds the Crossplane adapter may create) with NamespaceNotOwned", complete: detect.Complete},
		{name: "provisioner off", objs: guardObjects(none), provisioner: "the Evidence Server is off", value: "on",
			ev: "refuses hand-written claims and namespaced XRs (kinds the Crossplane adapter may create) with NamespaceNotOwned; no adapter runs: the Evidence Server is off; hand-written claims are refused and nothing provisions them", complete: detect.Complete},
		{name: "warn only", objs: guardObjects(actions(admissionregistrationv1.Warn)), value: "off", ev: "the binding " + guardName + " only warns or audits", complete: detect.Complete},
		{name: "audit only", objs: guardObjects(actions(admissionregistrationv1.Audit)), value: "off", ev: "the binding " + guardName + " only warns or audits", complete: detect.Complete},
		{name: "wrong policyName", objs: guardObjects(func(b *admissionregistrationv1.ValidatingAdmissionPolicyBinding, _ *admissionregistrationv1.ValidatingAdmissionPolicy) {
			b.Spec.PolicyName = "other"
		}), value: "off", ev: "the binding " + guardName + " binds the policy other", complete: detect.Complete},
		{name: "missing binding", objs: guardObjects(none)[1:], value: "off", ev: "the binding " + guardName + " is missing", complete: detect.Complete},
		{name: "missing policy", objs: guardObjects(none)[:1], value: "off", ev: "the policy " + guardName + " is missing", complete: detect.Complete},
		{name: "failurePolicy Ignore", objs: guardObjects(func(_ *admissionregistrationv1.ValidatingAdmissionPolicyBinding, p *admissionregistrationv1.ValidatingAdmissionPolicy) {
			p.Spec.FailurePolicy = &ignore
		}), value: "off", ev: "the policy " + guardName + " admits requests when it errors (failurePolicy is not Fail)", complete: detect.Complete},
		{name: "type warnings", objs: guardObjects(func(_ *admissionregistrationv1.ValidatingAdmissionPolicyBinding, p *admissionregistrationv1.ValidatingAdmissionPolicy) {
			p.Status.TypeChecking = &admissionregistrationv1.TypeChecking{ExpressionWarnings: []admissionregistrationv1.ExpressionWarning{
				{FieldRef: "spec.validations[0].expression", Warning: "no such key"}, {FieldRef: "spec.variables[0]", Warning: "x"}}}
		}), value: "off", ev: "the policy " + guardName + " has type warnings: spec.validations[0].expression: no such key; spec.variables[0]: x", complete: detect.Complete},
		{name: "stale observedGeneration", objs: guardObjects(func(_ *admissionregistrationv1.ValidatingAdmissionPolicyBinding, p *admissionregistrationv1.ValidatingAdmissionPolicy) {
			p.Status.ObservedGeneration = 1
		}), value: "off", ev: "the policy " + guardName + " is still being checked (generation 2, checked 1)", complete: detect.Complete},
		{name: "forbidden", objs: guardObjects(none), funcs: interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return forbidden
		}}, complete: detect.Unknown},
	} {
		e := NamespaceGuardEntry(context.Background(), guardClient(c.funcs, c.objs...), "on", guardName, c.provisioner)
		if e.Kind != "namespace-guard" || e.Value != c.value || e.Evidence != c.ev || e.Completeness != c.complete {
			t.Errorf("%s: %+v", c.name, e)
		}
		if c.complete == detect.Unknown && !strings.Contains(e.Reason, "reading the binding "+guardName+" failed") {
			t.Errorf("%s: reason %q", c.name, e.Reason)
		}
	}
	// Any other state is the chart's and reads nothing.
	for _, s := range detect.NamespaceGuardStates[1:] {
		e := NamespaceGuardEntry(context.Background(), nil, s, "", "x")
		if e.Value != "off" || e.Source != "chart values" {
			t.Errorf("%s: %+v", s, e)
		}
	}
}
