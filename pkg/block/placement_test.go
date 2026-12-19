package block

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// limitedMap runs staging on a namespace target with a quota, a limit
// range, labels, a node selector and default deny, and preview on a
// vcluster offering.
func limitedMap() PlatformMap {
	m := PlatformMap{Environments: []MapEnvironment{
		{Name: "staging", Limits: &EnvLimits{ResourceQuota: &struct {
			Hard map[string]string `json:"hard,omitempty"`
		}{Hard: map[string]string{"requests.cpu": "4", "pods": "20"}},
			LimitRange:  []map[string]any{{"type": "Container", "max": map[string]any{"cpu": "2"}}},
			DefaultDeny: true, NodeSelector: map[string]string{"pool": "shared"}, NamespaceLabels: map[string]string{"tier": "staging"}}},
		{Name: "preview", Limits: &EnvLimits{Offering: map[string]any{"cpu": "2"}}},
		{Name: "dev"}}}
	m.Ladders = []MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}
	return m
}

const vclusterRef = "reg.io/acme/vcluster@sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// TestPlacementTargetsAndLimitsChecked: a target is a cluster, a namespace
// on one or an environment offering; a namespace without its cluster, both
// kinds at once, a system namespace, an environment the map does not hold
// and limits of the other target kind are each refused with one code.
func TestPlacementTargetsAndLimitsChecked(t *testing.T) {
	m := limitedMap()
	for _, tc := range []struct {
		p    Placement
		code refusal.Code
		path string
	}{
		{Placement{"staging", PlacementTarget{Cluster: "team-a", Namespace: "staging"}}, "", ""},
		{Placement{"dev", PlacementTarget{Cluster: "team-a"}}, "", ""},
		{Placement{"preview", PlacementTarget{Offering: vclusterRef}}, "", ""},
		{Placement{"staging", PlacementTarget{}}, refusal.ParameterRequired, "target"},
		{Placement{"staging", PlacementTarget{Cluster: "a", Offering: vclusterRef}}, refusal.ParameterNotDeclared, "target.offering"},
		{Placement{"staging", PlacementTarget{Namespace: "staging"}}, refusal.ParameterRequired, "target.cluster"},
		{Placement{"staging", PlacementTarget{Cluster: "a", Namespace: "kube-system"}}, refusal.NamespaceNotOwned, "target.namespace"},
		{Placement{"staging", PlacementTarget{Cluster: "a", Namespace: "default"}}, refusal.NamespaceNotOwned, "target.namespace"},
		{Placement{"qa", PlacementTarget{Cluster: "a"}}, refusal.NotFound, "environment"},
		{Placement{"staging", PlacementTarget{Offering: vclusterRef}}, refusal.ParameterNotDeclared, "environments.staging.limits"},
		{Placement{"preview", PlacementTarget{Cluster: "a", Namespace: "preview"}}, refusal.ParameterNotDeclared, "environments.preview.limits.offering"},
	} {
		got := m.CheckPlacement(tc.p)
		if tc.code == "" && len(got) != 0 || tc.code != "" && (len(got) != 1 || got[0].Code != tc.code || got[0].Path != tc.path) {
			t.Errorf("%+v: %+v", tc.p, got)
		}
	}
	m.Environments = append(m.Environments, MapEnvironment{Name: "edge", Limits: &EnvLimits{IngressClassName: "nginx"}})
	if got := m.CheckPlacement(Placement{"edge", PlacementTarget{Offering: vclusterRef}}); len(got) != 1 || got[0].Code != refusal.ParameterNotDeclared {
		t.Errorf("an ingress class on an environment offering target: %+v", got)
	}
	p, err := ParsePlacement(map[string]any{"environment": "dev", "target": map[string]any{"cluster": "team-a", "namespace": "dev"}})
	if err != nil || p.Target.Namespace != "dev" {
		t.Fatalf("%+v %v", p, err)
	}
	if !strings.Contains(string(DocumentOf(KindPlacement)), `"offering"`) || !slices.Contains(WholeDocumentKinds, KindPlacement) {
		t.Fatal("the placement row carries its document")
	}
}

// TestEnvironmentObjectsCarryTheLimits: a namespace target carries its
// namespace (labels and node selector), quota, limit range and default
// deny, each with the labelling contract; a cluster or offering target and
// an environment with no limits carry only what applies.
// defaultDenyKeepsDNS checks objs, a placement's objects: the default deny
// covers ingress and egress, every pod keeps kube-dns, and each object
// names the placement it comes from.
func defaultDenyKeepsDNS(t *testing.T, objs []Object) {
	t.Helper()
	deny, dns := objs[3]["spec"].(map[string]any), objs[4]["spec"].(map[string]any)
	if !slices.Equal(deny["policyTypes"].([]any), []any{"Ingress", "Egress"}) || objs[4]["metadata"].(map[string]any)["name"] != "pacto-staging-dns" ||
		dns["egress"].([]any)[0].(map[string]any)["ports"].([]any)[0].(map[string]any)["port"] != int64(53) {
		t.Fatalf("deny %v dns %v", deny, dns)
	}
	for _, o := range objs {
		if o["metadata"].(map[string]any)["annotations"].(map[string]any)[AnnotationFrom] != "placement/staging-team-a" {
			t.Fatalf("%v", o["metadata"])
		}
	}
}

func TestEnvironmentObjectsCarryTheLimits(t *testing.T) {
	m := limitedMap()
	objs := EnvironmentObjects("staging-team-a", m, Placement{"staging", PlacementTarget{Cluster: "team-a", Namespace: "staging"}})
	var kinds []string
	for _, o := range objs {
		kinds = append(kinds, o["kind"].(string))
		labels := o["metadata"].(map[string]any)["labels"].(map[string]any)
		if labels[LabelManagedBy] != ManagedBy || labels[LabelBlock] != "staging-team-a" || labels[LabelEnvironment] != "staging" {
			t.Errorf("%v labels %v", o["kind"], labels)
		}
	}
	if !slices.Equal(kinds, []string{"Namespace", "ResourceQuota", "LimitRange", "NetworkPolicy", "NetworkPolicy"}) {
		t.Fatalf("kinds %v", kinds)
	}
	defaultDenyKeepsDNS(t, objs)
	meta := objs[0]["metadata"].(map[string]any)
	if meta["name"] != "staging" || meta["labels"].(map[string]any)["tier"] != "staging" ||
		meta["annotations"].(map[string]any)["scheduler.alpha.kubernetes.io/node-selector"] != "pool=shared" {
		t.Fatalf("namespace %v", meta)
	}
	if objs[1]["spec"].(map[string]any)["hard"].(map[string]any)["pods"] != "20" || objs[1]["metadata"].(map[string]any)["namespace"] != "staging" {
		t.Fatalf("quota %v", objs[1])
	}
	if got := EnvironmentObjects("x", m, Placement{"dev", PlacementTarget{Cluster: "a", Namespace: "dev"}}); len(got) != 1 {
		t.Fatalf("no limits: only the namespace: %v", got)
	}
	for _, p := range []Placement{{"staging", PlacementTarget{Cluster: "a"}}, {"preview", PlacementTarget{Offering: vclusterRef}}, {"qa", PlacementTarget{Cluster: "a", Namespace: "qa"}}} {
		if got := EnvironmentObjects("x", m, p); got != nil {
			t.Errorf("%+v carries %v", p, got)
		}
	}
}

// TestLimitsBindToTheTargetClusterOpenAPI: the objects are judged against
// the schema of their kind the target cluster serves; a value it refuses
// or a kind it does not serve is ParameterOutOfRange, and a cluster not
// read leaves the limits unchecked, a note.
func TestLimitsBindToTheTargetClusterOpenAPI(t *testing.T) {
	core, err := os.ReadFile("testdata/openapi/api-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	read := func(_ context.Context, path string) ([]byte, error) {
		if path == "api/v1" {
			return core, nil
		}
		return []byte(`{"components": {"schemas": {}}}`), nil
	}
	m := limitedMap()
	place := Placement{"staging", PlacementTarget{Cluster: "team-a", Namespace: "staging"}}
	objs := EnvironmentObjects("s", m, place)
	rs, notes := CheckLimits(t.Context(), "staging", objs[:3], read)
	if len(rs) != 0 || len(notes) != 0 {
		t.Fatalf("limits the cluster accepts: %+v %+v", rs, notes)
	}
	rs, _ = CheckLimits(t.Context(), "staging", objs[:4], read)
	if len(rs) != 1 || rs[0].Code != refusal.ParameterOutOfRange || !strings.Contains(rs[0].Message, "NetworkPolicy is not served") {
		t.Fatalf("a kind the cluster does not serve: %+v", rs)
	}
	m.Environments[0].Limits.LimitRange[0]["type"] = "PersistentVolumeClaim"
	rs, _ = CheckLimits(t.Context(), "staging", EnvironmentObjects("s", m, place)[:3], read)
	if len(rs) != 1 || rs[0].Path != "environments.staging.limits" || !strings.Contains(rs[0].Message, "LimitRange does not fit") {
		t.Fatalf("a value the cluster refuses: %+v", rs)
	}
	for _, r := range []OpenAPIReader{nil, func(context.Context, string) ([]byte, error) { return nil, errors.New("forbidden") },
		func(context.Context, string) ([]byte, error) { return []byte("{"), nil }} {
		rs, notes := CheckLimits(t.Context(), "staging", objs, r)
		if len(rs) != 0 || len(notes) != 1 || notes[0].Code != refusal.LimitsUnchecked {
			t.Errorf("unread: %+v %+v", rs, notes)
		}
	}
}

// TestRenderKeepsThePlannersOwnObjects: a planner that rendered its own
// objects keeps them; with none the kernel renders the draft.
func TestRenderKeepsThePlannersOwnObjects(t *testing.T) {
	own := []Object{{"kind": "Namespace"}}
	if got, rs := (&Kernel{}).renderOf(t.Context(), Plan{Render: own}); len(got) != 1 || rs != nil {
		t.Fatalf("%v %v", got, rs)
	}
	if got, _ := (&Kernel{}).renderOf(t.Context(), Plan{}); got != nil {
		t.Fatalf("no renderer renders nothing: %v", got)
	}
}

// TestMaxLifetimeIsDays: the platform map's maxLifetime is a number of
// days; none caps nothing.
func TestMaxLifetimeIsDays(t *testing.T) {
	if got := (PlatformMap{MaxLifetime: "14d"}).Lifetime(); got != 14*24*time.Hour {
		t.Fatal(got)
	}
	if got := (PlatformMap{}).Lifetime(); got != 0 {
		t.Fatal(got)
	}
	ok := map[string]any{"maxLifetime": "14d", "environments": []any{map[string]any{"name": "dev", "limits": map[string]any{"ingressClassName": "nginx"}}},
		"ladders": []any{map[string]any{"name": "web", "path": []any{"dev"}}}}
	if rs := CheckDocument(t.Context(), DocumentOf(KindLadder), ok); len(rs) != 0 {
		t.Fatalf("%+v", rs)
	}
	ok["maxLifetime"] = "2w"
	if rs := CheckDocument(t.Context(), DocumentOf(KindLadder), ok); len(rs) != 1 || rs[0].Path != "values.maxLifetime" {
		t.Fatalf("%+v", rs)
	}
}

// TestBlockValuesOfAPlacementListing: a listed placement answers its
// declaration's values; a block of another kind answers none.
func TestBlockValuesOfAPlacementListing(t *testing.T) {
	b := Block{Kind: KindPlacement, Files: map[string][]byte{"placement.yaml": []byte("environment: preview\ntarget:\n  offering: r/v@sha256:a\n")}}
	if v := b.Values(); v["environment"] != "preview" || v["target"].(map[string]any)["offering"] != "r/v@sha256:a" {
		t.Fatalf("%v", v)
	}
	if v := (Block{Kind: KindOffering, Files: b.Files}).Values(); v != nil {
		t.Fatalf("an offering: %v", v)
	}
}

// TestBlockDeclarations: a block's declarations as published are its whole
// document, its producer declaration or its contract, by kind.
func TestBlockDeclarations(t *testing.T) {
	files := map[string][]byte{"placement.yaml": []byte("environment: preview\n"), "producer.yaml": []byte("kind: Producer\n"), "pacto.yaml": []byte("service: pg\n")}
	for kind, want := range map[Kind]string{KindPlacement: "environment: preview\n", KindProducer: "kind: Producer\n", KindOffering: "service: pg\n"} {
		if got := string((Block{Kind: kind, Files: files}).Declarations()); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
}
