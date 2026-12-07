package declscope

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestParse(t *testing.T) {
	s, err := Parse("team=web", "gated")
	if err != nil || s.Object.String() != "team=web" || s.Namespace.String() != "gated" {
		t.Fatalf("%v %+v", err, s)
	}
	if s, err := Parse("", ""); err != nil || s.Object != nil || s.Namespace != nil || s.Selected(map[string]string{"a": "b"}) {
		t.Fatalf("empty: %v %+v", err, s)
	}
	for _, c := range []struct{ object, namespace, flag string }{{"a in (b", "", "--adoption-gate-selector"}, {"", "!!", "--adoption-gate-namespace-selector"}} {
		if _, err := Parse(c.object, c.namespace); err == nil || !strings.HasPrefix(err.Error(), c.flag+": ") {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if !s.Selected(map[string]string{"team": "web"}) || s.Selected(map[string]string{"team": "api"}) {
		t.Fatal("object selector")
	}
}

func TestNamespaces(t *testing.T) {
	ns := func(name string, l map[string]string) *corev1.Namespace {
		return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: l}}
	}
	c := fake.NewClientBuilder().WithObjects(ns("a", map[string]string{"gated": "true"}), ns("b", nil)).Build()
	s, _ := Parse("", "gated=true")
	got, err := s.Namespaces(t.Context(), c)
	if err != nil || len(got) != 1 || got[0].GetName() != "a" {
		t.Fatalf("%v %v", err, got)
	}
	if got, err := (Scope{}).Namespaces(t.Context(), nil); err != nil || got != nil {
		t.Fatal("no selector reads nothing")
	}
	failing := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return errors.New("boom")
		},
	}).Build()
	if _, err := s.Namespaces(t.Context(), failing); err == nil {
		t.Fatal("a failed read was not an error")
	}
}
