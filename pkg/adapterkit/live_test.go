package adapterkit

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// fakeLive is a cluster that marks every composite Ready with the status
// and resourceRefs it is given, and holds one connection Secret.
type fakeLive struct {
	xrd       map[string]any
	refuse    error
	ready     bool
	refs      []any
	keys      []string
	created   []map[string]any
	deleted   []string
	secretReq string
	status    map[string]any // merged into a Ready composite's status
	secretRef map[string]any // a Ready composite's writeConnectionSecretToRef
	targetErr error
	keysErr   error
}

func (f *fakeLive) Identity(context.Context) (string, error) { return "uid-1", nil }
func (f *fakeLive) Target(context.Context, string, string) (map[string]any, map[string]map[string]any, error) {
	return f.xrd, map[string]map[string]any{"pg-small": {"spec": map[string]any{"mode": "Pipeline"}}, "other": {}}, f.targetErr
}
func (f *fakeLive) Create(_ context.Context, obj map[string]any) error {
	f.created = append(f.created, obj)
	return f.refuse
}
func (f *fakeLive) Get(_ context.Context, _, _, _, name string) (map[string]any, error) {
	obj := cloneValues(f.created[len(f.created)-1])
	if f.ready {
		obj["status"] = map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "True"}},
			"connection": map[string]any{"secretName": name + "-conn"}}
		obj["spec"].(map[string]any)["resourceRefs"] = namedRefs(f.refs, name)
		maps.Copy(obj["status"].(map[string]any), f.status)
		if f.secretRef != nil {
			obj["spec"].(map[string]any)["writeConnectionSecretToRef"] = f.secretRef
		}
	}
	return obj, nil
}

// namedRefs is refs with {name} in a ref's name spelled as the composite's
// name.
func namedRefs(refs []any, name string) []any {
	var out []any
	for _, r := range refs {
		m := maps.Clone(r.(map[string]any))
		if n, ok := m["name"].(string); ok {
			m["name"] = strings.Replace(n, producer.SecretNamePlaceholder, name, 1)
		}
		out = append(out, m)
	}
	return out
}

func (f *fakeLive) Delete(_ context.Context, _, _, _, name string) error {
	f.deleted = append(f.deleted, name)
	return nil
}
func (f *fakeLive) SecretKeys(_ context.Context, ns, name string) ([]string, error) {
	f.secretReq = ns + "/" + name
	return f.keys, f.keysErr
}

// liveAdapter is the brownfield draft as a bundle.
func liveAdapter(t *testing.T) (DraftInput, Bundle) {
	t.Helper()
	in := draftIn(t)
	d := DraftAdapter(in)
	c, err := contract.Parse(bytes.NewReader(d.Files["pacto.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	return in, Bundle{Contract: c, Files: d.Files}
}

// TestLive: each served class is created as a claim in the namespace with
// the platform values, judged once Ready and deleted; the brownfield
// target's hashes cover only the served Compositions. A missing key, a
// composite the cluster refuses or that never reads Ready (an extension is
// needed) and a composed kind outside creates fail.
func TestLive(t *testing.T) {
	in, ad := liveAdapter(t)
	var xrd map[string]any
	if err := yaml.Unmarshal([]byte(brownfieldXRD), &xrd); err != nil {
		t.Fatal(err)
	}
	run := func(f *fakeLive) LiveReport {
		return Live(t.Context(), f, LiveInput{Interface: in.Interface, Adapter: ad, Platform: map[string]any{"team": "shop"}, Namespace: "team-shop",
			Poll: time.Millisecond, Timeout: 20 * time.Millisecond})
	}
	keys := []string{"host", "port", "username", "password"}
	secret := []any{map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "{name}-conn"}}
	f := &fakeLive{xrd: xrd, ready: true, keys: keys, refs: secret}
	rep := run(f)
	if rep.Result != ResultPassed || len(rep.Refusals) > 0 {
		t.Fatalf("%+v", rep)
	}
	c := f.created[0]
	if c["kind"] != "Postgres" || valueAt(c, []string{"metadata", "namespace"}) != "team-shop" || valueAt(c, []string{"spec", "team"}) != "shop" ||
		valueAt(c, []string{"spec", "compositionRef", "name"}) != "pg-large" || !slices.Equal(f.deleted, []string{"pacto-live-large", "pacto-live-small"}) {
		t.Errorf("created %v deleted %v", c, f.deleted)
	}
	if rep.Brownfield == nil || rep.Brownfield.Cluster != "uid-1" || len(rep.Brownfield.Compositions) != 1 || rep.Platform == "" {
		t.Errorf("brownfield %+v", rep)
	}
	liveFailures(t, xrd, keys, secret, run)
}

// liveFailures: a missing key, a composite the cluster refuses or that
// never reads Ready and a composed kind outside creates fail the leg.
func liveFailures(t *testing.T, xrd map[string]any, keys []string, secret []any, run func(*fakeLive) LiveReport) {
	t.Helper()
	for name, tc := range map[string]struct {
		f    *fakeLive
		want string
	}{
		"missing key":    {&fakeLive{xrd: xrd, ready: true, keys: []string{"host"}, refs: secret}, "AdapterOutputMissing"},
		"refused":        {&fakeLive{xrd: xrd, refuse: errors.New("spec.team: Required value")}, "ExtensionRequired"},
		"never ready":    {&fakeLive{xrd: xrd, keys: keys}, "ExtensionRequired"},
		"outside create": {&fakeLive{xrd: xrd, ready: true, keys: keys, refs: []any{map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}}}, "ProducerResourceNotAllowed"},
	} {
		rep := run(tc.f)
		if rep.Result != ResultFailed || len(rep.Refusals) == 0 || string(rep.Refusals[0].Code) != tc.want {
			t.Errorf("%s: %+v", name, rep)
		}
	}
}

// TestLiveCompositeShape: the live leg writes the Composition where the
// XRD's scope reads it and a namespace only where the composite lives in
// one: a Namespaced XR and a claim do, a Cluster or LegacyCluster XR and a
// v1 composite with no scope do not, whatever version the XRD was read at.
func TestLiveCompositeShape(t *testing.T) {
	for name, tc := range map[string]struct {
		xrd       map[string]any
		kind, ns  string
		legacyRef bool
	}{
		"v2 namespaced":       {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "spec": map[string]any{"scope": "Namespaced"}}, kind: "XPostgres", ns: "team-a"},
		"v2 cluster-scoped":   {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "spec": map[string]any{"scope": "Cluster"}}, kind: "XPostgres"},
		"v2 legacy cluster":   {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "spec": map[string]any{"scope": "LegacyCluster"}}, kind: "XPostgres", legacyRef: true},
		"v2 with no scope":    {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "spec": map[string]any{}}, kind: "XPostgres", ns: "team-a"},
		"v2 read at v1":       {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "spec": map[string]any{"scope": "Namespaced"}}, kind: "XPostgres", ns: "team-a"},
		"v1 legacy composite": {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "spec": map[string]any{"claimNames": map[string]any{"kind": "Postgres"}}}, kind: "XPostgres", legacyRef: true},
		"v1 claim":            {xrd: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "spec": map[string]any{"claimNames": map[string]any{"kind": "Postgres"}}}, kind: "Postgres", ns: "team-a", legacyRef: true},
	} {
		l := &live{xrd: tc.xrd, in: LiveInput{Namespace: "team-a"}, doc: producer.Binding{Target: &producer.AdapterTarget{APIVersion: "platform.acme.io/v1", Kind: tc.kind}}}
		obj := l.composite("pacto-live-small", "pg-small", map[string]any{"storageGi": 20})
		ns, _ := obj["metadata"].(map[string]any)["namespace"].(string)
		spec := obj["spec"].(map[string]any)
		_, legacy := spec["compositionRef"]
		_, v2 := spec["crossplane"]
		if ns != tc.ns || legacy != tc.legacyRef || v2 == tc.legacyRef || spec["storageGi"] != 20 {
			t.Errorf("%s: namespace %q, spec %v", name, ns, spec)
		}
		labels := obj["metadata"].(map[string]any)["labels"].(map[string]any)
		// Only a Cluster XR names the namespace it serves in a label.
		served, _ := labels[LabelNamespace].(string)
		if want := map[bool]string{true: "team-a"}[name == "v2 cluster-scoped"]; served != want {
			t.Errorf("%s: %s %q, want %q", name, LabelNamespace, served, want)
		}
		at, err := time.Parse(ExpiresLayout, labels[LabelExpires].(string))
		if labels[LabelLiveTest] != "true" || err != nil || at.Before(time.Now().Add(LiveTTL-time.Minute)) || at.After(time.Now().Add(LiveTTL)) {
			t.Errorf("%s: not in the live test scope: %v", name, labels)
		}
	}
}

// TestLiveValuesTakeTheCoreDefaults: the live leg's values carry the core's
// default of every field the fixture leaves unset, never over a value the
// fixture sets.
func TestLiveValuesTakeTheCoreDefaults(t *testing.T) {
	core := map[string]any{"type": "object", "properties": map[string]any{
		"storageGi": map[string]any{"type": "integer", "default": float64(10)},
		"version":   map[string]any{"type": "string", "default": "17"},
		"bucket":    map[string]any{"type": "string"},
	}}
	got := withDefaults(map[string]any{"version": "16"}, core)
	if got["storageGi"] != float64(10) || got["version"] != "16" || got["bucket"] != nil {
		t.Fatalf("%v", got)
	}
}
