package targetsnapshot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/declscope"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/delivery"
	core "github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestGateAndSnapshotShareTheDeclarationScope (452-R1, operator-08): one
// declaration set read by the Flux gate and the target snapshot in the same
// tick, through one declscope.Scope. The snapshot row of each declared Flux
// object carries what the gate read; when the namespace list fails, the gate
// judges nothing and the snapshot says partial, so neither takes an unread
// namespace for one that declares nothing.
func TestGateAndSnapshotShareTheDeclarationScope(t *testing.T) {
	gated := &unstructured.Unstructured{}
	gated.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "Namespace"})
	gated.SetName("platform")
	gated.SetLabels(map[string]string{"gated": "true"})
	failNS := false
	c := interceptor.NewClient(adoptionReader(gated,
		declared(core.KindKustomization, "platform", "infra", nil, nil),
		declared(core.KindKustomization, "web", "web", map[string]string{core.AnnotationGate: "true"}, nil),
		declared(core.KindKustomization, "web", "plain", nil, nil),
	), interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
		if failNS && kindOf(list) == "Namespace" {
			return errors.New("namespaces: forbidden")
		}
		return c.List(ctx, list, opts...)
	}})
	scope, err := declscope.Parse("", "gated=true")
	if err != nil {
		t.Fatal(err)
	}
	gate := &delivery.FluxGateReconciler{Client: c, Scope: scope, Now: time.Now, Log: logr.Discard()}
	e := newTargetsEnv(t, c)
	e.p.Scope, e.p.FluxGate = scope, gate.Last
	tick := func() map[string]core.Adoption {
		gate.Resync(t.Context())
		rows := map[string]core.Adoption{}
		a := e.p.adoptions(t.Context(), at("10:00"))
		for _, ad := range a.Adoptions {
			rows[ad.Object.Name] = ad
		}
		if partial := a.Sources[0].Completeness == fleet.CompletenessPartial; partial != failNS {
			t.Errorf("namespace list failing %v, section %+v", failNS, a.Sources[0])
		}
		return rows
	}
	rows := tick()
	if len(rows) != 2 || rows["infra"].DeclaredBy != core.DeclaredByNamespace || rows["web"].DeclaredBy != core.DeclaredByAnnotation {
		t.Fatalf("rows %+v", rows)
	}
	for name, row := range rows {
		g, judged := gate.Last(row.Object)
		if !judged || row.Gate != g.Gate || row.GateReason != g.GateReason {
			t.Errorf("%s: snapshot reads %s (%s), the gate %v %s", name, row.Gate, row.GateReason, judged, g.Gate)
		}
	}
	failNS = true
	rows = tick()
	if _, ok := rows["infra"]; ok {
		t.Errorf("an unread namespace still declared infra: %+v", rows["infra"])
	}
	if row := rows["web"]; row.DeclaredBy != core.DeclaredByAnnotation {
		t.Errorf("the annotation still declares web: %+v", rows)
	}
}
