/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

const invoiceBindings = "workload: {name: invoices, kind: StatefulSet}\ninterfaces: [{interface: api, servicePort: \"8080\"}]\n" +
	"configurations: [{configuration: app, kind: ConfigMap, name: invoices-config, key: config.yaml, format: yaml}]\n"

// checkedOnly is the contract of invoices, published only through its
// block: no publish section, so no deploy artifact, and one environment.
func checkedOnly() *contract.Contract {
	c := delivered("invoices", contract.Environment{Name: "staging"})
	c.Publish = nil
	c.Interfaces = []contract.Interface{{Name: "api"}}
	c.Configurations = []contract.Configuration{{Name: "app"}}
	return c
}

func (pe *placeEnv) livePacto(t *testing.T, ns string) *unstructured.Unstructured {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkPacto)
	if err := pe.c.Get(t.Context(), client.ObjectKey{Namespace: ns, Name: "invoices"}, u); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		t.Fatal(err)
	}
	return u
}

// typedPacto is u, a live Pacto resource, as the operator reads it; nil u
// fails the test.
func typedPacto(t *testing.T, u *unstructured.Unstructured) pactov1.Pacto {
	t.Helper()
	if u == nil {
		t.Fatal("no Pacto resource")
	}
	var p pactov1.Pacto
	must(t, runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &p))
	return p
}

// TestBindingsWriteThePactoResourceOfACheckedOnlyService: a service with no
// deploy artifact whose service block ships bindings.yaml gets, in each
// environment it is placed in, the Pacto resource the promoter writes from
// them, against its accepted revision, and no Stage; a binding changed in a
// new revision is set back on it, and a revision with no bindings removes it.
func TestBindingsWriteThePactoResourceOfACheckedOnlyService(t *testing.T) {
	pe := newPlaceEnv(t, interceptor.Funcs{}, namespace("staging"), namespace("invoices-staging"))
	pe.r.Placement = func(context.Context) (*delivery.PlacementPolicy, string) {
		return &delivery.PlacementPolicy{Rules: []delivery.PlacementRule{{Name: "inv", Services: []string{"invoices"}, Environments: []string{"staging"}, Namespace: "invoices-{environment}"}}}, ""
	}
	pe.publish(t, "invoices", checkedOnly(), fstest.MapFS{contract.BindingsFile: {Data: []byte(invoiceBindings)}})
	pe.pass(t)
	row := rowOf(t, pe.rows(t), "invoices", "staging")
	if row.Stage != "" || !strings.HasPrefix(row.Reason, "checked only: ") {
		t.Fatalf("row %+v", row)
	}
	u := pe.livePacto(t, "invoices-staging")
	p := typedPacto(t, u)
	ref := pe.root + "/invoices@" + acceptedDigest
	if p.Spec.ContractRef.OCI != ref || p.Spec.Target.ServiceName != "invoices" || p.Spec.Target.WorkloadRef.Kind != "StatefulSet" ||
		p.Spec.Target.InterfaceBindings[0].ServicePort.IntValue() != 8080 || p.Spec.Target.ConfigBindings[0].Name != "invoices-config" ||
		p.Labels[fleet.TargetEnvironmentLabel] != "staging" {
		t.Fatalf("Pacto %+v labels %v", p.Spec, p.Labels)
	}

	pe.publish(t, "invoices", checkedOnly(), fstest.MapFS{contract.BindingsFile: {Data: []byte("interfaces: [{interface: api, servicePort: http}]\n")}})
	pe.pass(t)
	if p = typedPacto(t, pe.livePacto(t, "invoices-staging")); len(p.Spec.Target.InterfaceBindings) != 1 || p.Spec.Target.InterfaceBindings[0].ServicePort.String() != "http" || p.Spec.Target.WorkloadRef != nil || len(p.Spec.Target.ConfigBindings) != 0 {
		t.Fatalf("drifted Pacto %+v", p.Spec.Target)
	}

	pe.publish(t, "invoices", checkedOnly(), nil)
	pe.pass(t)
	if pe.livePacto(t, "invoices-staging") != nil {
		t.Fatal("a revision with no bindings left the Pacto resource")
	}
	if row := rowOf(t, pe.rows(t), "invoices", "staging"); !strings.Contains(row.Reason, "publishes no deploy artifact") {
		t.Fatalf("row %+v", row)
	}
}

// TestBindingsWaitForAPersonAndNeverOverwrite: a default placement waits for
// a person's confirmation before a Pacto resource is written, and a Pacto
// resource Pacto did not create is never overwritten: its namespace is
// refused, as any namespace holding a Pacto resource of an unknown owner.
func TestBindingsWaitForAPersonAndNeverOverwrite(t *testing.T) {
	own := &unstructured.Unstructured{}
	own.SetGroupVersionKind(gvkPacto)
	own.SetNamespace("invoices-staging")
	own.SetName("invoices")
	pe := newPlaceEnv(t, interceptor.Funcs{}, namespace("staging"), namespace("invoices-staging"), own)
	pe.publish(t, "invoices", checkedOnly(), fstest.MapFS{contract.BindingsFile: {Data: []byte(invoiceBindings)}})
	pe.pass(t)
	if row := rowOf(t, pe.rows(t), "invoices", "staging"); !strings.HasPrefix(row.Reason, "waiting: confirm namespace staging") {
		t.Fatalf("default placement row %+v", row)
	}
	pe.r.Placement = func(context.Context) (*delivery.PlacementPolicy, string) {
		return &delivery.PlacementPolicy{Rules: []delivery.PlacementRule{{Name: "inv", Services: []string{"invoices"}, Environments: []string{"staging"}, Namespace: "invoices-staging"}}}, ""
	}
	pe.pass(t)
	if row := rowOf(t, pe.rows(t), "invoices", "staging"); !strings.Contains(row.Placement.Refused, "unknown owner") {
		t.Fatalf("row %+v placement %+v", row, row.Placement)
	}
	if u := pe.livePacto(t, "invoices-staging"); u.Object["spec"] != nil {
		t.Fatalf("overwrote %v", u.Object)
	}
}

// TestBindingsPactoResourceServedByTheCRD: the Pacto resource the promoter
// writes from bindings is one the real apiserver accepts, a numeric and a
// named port both.
func TestBindingsPactoResourceServedByTheCRD(t *testing.T) {
	c := crdEnv(t, "invoices-staging")
	b, err := contract.ReadBindings(fstest.MapFS{contract.BindingsFile: {Data: []byte(invoiceBindings + "service: inv\n")}})
	must(t, err)
	b.Interfaces = append(b.Interfaces, contract.InterfaceBinding{Interface: "admin", ServicePort: "admin"})
	u := pactoObject(delivery.ServiceRef{Name: "invoices"}, "staging", "invoices-staging", "r.io/acme/invoices@sha256:"+strings.Repeat("a", 64), b)
	must(t, c.Create(t.Context(), u))
	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(gvkPacto)
	must(t, c.Get(t.Context(), client.ObjectKey{Namespace: "invoices-staging", Name: "invoices"}, got))
	var p pactov1.Pacto
	must(t, runtime.DefaultUnstructuredConverter.FromUnstructured(got.Object, &p))
	if p.Spec.Target.ServiceName != "inv" || p.Spec.Target.InterfaceBindings[0].ServicePort.IntValue() != 8080 ||
		p.Spec.Target.InterfaceBindings[1].ServicePort.String() != "admin" || p.Spec.Target.ConfigBindings[0].Format != "yaml" {
		t.Fatalf("served %+v", p.Spec.Target)
	}
}

// TestEnsurePactoEdges: no Pacto resource is written in a namespace that
// does not exist, over one Pacto did not create or when it cannot be read;
// one already as wanted is left alone, and a failed update or prune is said.
func TestEnsurePactoEdges(t *testing.T) {
	svc := delivery.ServiceRef{Name: "invoices"}
	p := &delivery.Placement{Namespace: "invoices-staging"}
	b, err := contract.ReadBindings(fstest.MapFS{contract.BindingsFile: {Data: []byte(invoiceBindings)}})
	must(t, err)
	ref := "r.io/acme/invoices@sha256:" + strings.Repeat("a", 64)
	e := newStageEdgeEnv(t)
	st := edgeState(nil, nil)
	if why := e.r.ensurePacto(t.Context(), st, svc, "staging", p, ref, b); !strings.HasPrefix(why, "waiting: namespace invoices-staging does not exist") {
		t.Fatalf("no namespace: %q", why)
	}
	st.namespaces = map[string]bool{"invoices-staging": true}
	if why := e.r.ensurePacto(t.Context(), st, svc, "staging", p, ref, b); why != "" {
		t.Fatalf("create: %q", why)
	}
	if why := e.r.ensurePacto(t.Context(), st, svc, "staging", p, ref, b); why != "" || len(st.state.Objects) != 1 {
		t.Fatalf("as wanted: %q %+v", why, st.state.Objects)
	}
	e.fail["update Pacto"] = errors.New("update refused")
	if why := e.r.ensurePacto(t.Context(), st, svc, "staging", p, ref+"0", b); !strings.Contains(why, "could not be updated") {
		t.Fatalf("update: %q", why)
	}
	if why := e.r.ensurePacto(t.Context(), edgeState(nil, nil), svc, "staging", p, ref, b); why == "" {
		t.Fatal("no namespace map wrote a Pacto resource")
	}
	stranger := edgeState(nil, nil)
	stranger.namespaces = st.namespaces
	if why := e.r.ensurePacto(t.Context(), stranger, svc, "staging", p, ref, b); !strings.Contains(why, "not created by Pacto") {
		t.Fatalf("stranger: %q", why)
	}
	e.fail["get Pacto"] = errors.New("api down")
	if why := e.r.ensurePacto(t.Context(), st, svc, "staging", p, ref, b); !strings.Contains(why, "could not be read") {
		t.Fatalf("read: %q", why)
	}
	e.r.prunePactos(t.Context(), st, svc, nil)
	if len(st.missed) != 1 || !strings.Contains(st.missed[0], "could not be deleted") || len(st.state.Objects) != 1 {
		t.Fatalf("prune: %v %+v", st.missed, st.state.Objects)
	}
}
