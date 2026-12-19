package adapterkit

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// fakeRender is a RenderRunner that refuses an XR missing any of needs
// (dotted spec paths) and otherwise prints the XR with its status, a
// composed connection Secret holding keys and an RDS Instance.
func fakeRender(keys []string, needs ...string) RenderRunner {
	return func(_ context.Context, xr, comp, _ []byte) ([]byte, error) {
		var x map[string]any
		if err := yaml.Unmarshal(xr, &x); err != nil || len(comp) == 0 {
			return nil, errors.New("no composite or no Composition")
		}
		spec, _ := x["spec"].(map[string]any)
		for _, n := range needs {
			if valueAt(spec, strings.Split(n, ".")) == nil {
				return nil, errors.New("template: " + n + " is unset")
			}
		}
		x["status"] = map[string]any{"secretName": "fixture-conn"}
		data := map[string]any{}
		for _, k := range keys {
			data[k] = "eA=="
		}
		out, _ := yaml.Marshal(x)
		sec, _ := yaml.Marshal(map[string]any{"apiVersion": "v1", "kind": "Secret",
			"metadata": map[string]any{"name": "fixture-conn"}, "data": data})
		inst, _ := yaml.Marshal(map[string]any{"apiVersion": "rds.aws.upbound.io/v1beta1", "kind": "Instance"})
		return slices.Concat(out, []byte("---\n"), sec, []byte("---\n"), inst), nil
	}
}

// rdsComposingSecret is the aws-rds adapter declaring fixture-conn, the
// connection Secret fakeRender composes, as outputs.secret.
func rdsComposingSecret(t *testing.T) Bundle {
	t.Helper()
	rds := load(t, "aws-rds")
	doc := strings.Replace(string(rds.Files[AdapterFile]), "awsRds.arn]}", `awsRds.arn], secret: "{name}-conn"}`, 1)
	return withFile(rds, AdapterFile, doc)
}

// withFile is a copy of b holding data at p.
func withFile(b Bundle, p, data string) Bundle {
	files := maps.Clone(b.Files)
	files[p] = []byte(data)
	return Bundle{Ref: b.Ref, Contract: b.Contract, Files: files, Signer: b.Signer}
}

func renderCodes(r RenderReport) []refusal.Code {
	var out []refusal.Code
	for _, re := range r.Refusals {
		out = append(out, re.Code)
	}
	return out
}

// TestRenderLeg: an adapter whose Compositions need only the platform
// values it ships renders every fixture and passes; one that needs a
// consumer extension fails the core-only fixture with ExtensionRequired; a
// missing connection key, a composed kind outside creates and a platform
// file setting a consumer-owned field fail.
func TestRenderLeg(t *testing.T) {
	iface := load(t, "interface")
	keys := []string{"host", "port", "user", "password"}
	rds := withFile(rdsComposingSecret(t), PlatformFile, "region: eu-west-1\n")

	ok, _ := Render(t.Context(), iface, rds, 7, fakeRender(keys, "extensions.awsRds.region"))
	if ok.Result != ResultPassed || len(ok.Refusals) != 0 || ok.Platform == "" || ok.Seed != 7 {
		t.Fatalf("platform values only: %+v", ok)
	}
	if want := []string{"conformance/small.yaml", FixtureExtensions, FixtureRandom}; !slices.Equal(ok.Rendered, want) {
		t.Errorf("rendered %v, want %v", ok.Rendered, want)
	}

	needs, _ := Render(t.Context(), iface, rds, 7, fakeRender(keys, "extensions.awsRds.instanceClass"))
	if needs.Result != ResultFailed || !slices.Contains(renderCodes(needs), refusal.ExtensionRequired) {
		t.Fatalf("a consumer extension needed: %+v", needs)
	}
	if !strings.Contains(needs.Refusals[0].Message, "conformance/small.yaml") {
		t.Errorf("the refusal names no fixture: %s", needs.Refusals[0].Message)
	}

	for name, c := range map[string]struct {
		adapter Bundle
		run     RenderRunner
		want    refusal.Code
	}{
		"missing key": {rds, fakeRender(keys[:3]), refusal.AdapterOutputMissing},
		"kind outside": {with(rds, AdapterFile, "kind: Instance", "kind: DBCluster"), fakeRender(keys),
			refusal.ProducerResourceNotAllowed},
		"consumer platform": {withFile(rds, PlatformFile, "instanceClass: db.t3\n"), fakeRender(keys), refusal.ExtensionOwnerMismatch},
	} {
		if r, _ := Render(t.Context(), iface, c.adapter, 7, c.run); r.Result != ResultFailed || !slices.Contains(renderCodes(r), c.want) {
			t.Errorf("%s: %+v, want %s", name, r, c.want)
		}
	}
}

// TestRenderLegRunner: the required resources an adapter ships reach the
// renderer, and a missing renderer leaves the leg not run.
func TestRenderLegRunner(t *testing.T) {
	iface := load(t, "interface")
	keys := []string{"host", "port", "user", "password"}
	rds := withFile(rdsComposingSecret(t), PlatformFile, "region: eu-west-1\n")

	var got []byte
	keep := func(ctx context.Context, xr, comp, required []byte) ([]byte, error) {
		got = required
		return fakeRender(keys)(ctx, xr, comp, required)
	}
	const lists = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: allowed}\n"
	if r, _ := Render(t.Context(), iface, withFile(rds, RequiredFile, lists), 7, keep); r.Result != ResultPassed || string(got) != lists {
		t.Errorf("the required resources: %+v, passed %q", r, got)
	}

	gone := func(context.Context, []byte, []byte, []byte) ([]byte, error) {
		return nil, fmt.Errorf("%w: no crossplane", ErrRendererUnavailable)
	}
	if r, err := Render(t.Context(), iface, rds, 7, gone); !errors.Is(err, ErrRendererUnavailable) || r.Result != "" || len(r.Refusals) != 0 {
		t.Errorf("no renderer: %+v %v, want the leg not run", r, err)
	}
}

// TestFixturesDrawnFromSeed: one seed draws the same fixtures, the random
// one within the core's bounds and among the served classes, and the
// all-extensions one sets only consumer-owned fields.
func TestFixturesDrawnFromSeed(t *testing.T) {
	iface, rds := load(t, "interface"), load(t, "aws-rds")
	a, b := Fixtures(iface, rds, 42), Fixtures(iface, rds, 42)
	ya, _ := yaml.Marshal(a)
	yb, _ := yaml.Marshal(b)
	if string(ya) != string(yb) {
		t.Fatal("one seed drew two fixture sets")
	}
	random := a[len(a)-1].Values
	gi, _ := random["storageGi"].(int64)
	if gi < 1 || gi > 1000 || !slices.Contains([]any{"small", "medium", "large"}, random["class"]) || !slices.Contains([]any{"16", "17"}, random["version"]) {
		t.Errorf("random fixture out of bounds: %v", random)
	}
	ext := a[len(a)-2].Values["extensions"].(map[string]any)["awsRds"].(map[string]any)
	if _, set := ext["instanceClass"]; !set {
		t.Errorf("all-extensions sets no consumer field: %v", ext)
	}
	if _, set := ext["region"]; set {
		t.Errorf("all-extensions sets a platform-owned field: %v", ext)
	}
}

// TestSpecPlacesThroughFields: a renamed and formatted core field lands at
// its target, an unmapped one at spec.<field>, an extension at
// spec.extensions.<key>, the class nowhere.
func TestSpecPlacesThroughFields(t *testing.T) {
	doc := producer.Binding{Fields: map[string]producer.AdapterField{"storageGi": {To: "spec.parameters.size", Format: "{}Gi"}}}
	got, err := Spec(map[string]any{"class": "small", "storageGi": 20, "version": "17", "extensions": map[string]any{"awsRds": map[string]any{"region": "eu"}}}, doc)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"parameters": map[string]any{"size": "20Gi"}, "version": "17", "extensions": map[string]any{"awsRds": map[string]any{"region": "eu"}}}
	gy, _ := yaml.Marshal(got)
	wy, _ := yaml.Marshal(want)
	if string(gy) != string(wy) {
		t.Fatalf("got\n%s\nwant\n%s", gy, wy)
	}
	if SeedOf("sha256:0102030405060708ff") != 0x0102030405060708 {
		t.Error("the seed is not the digest's first eight bytes")
	}
}

// TestSpecReachesInsideAnObject: a fields entry of a nested path lands
// that one field and leaves its siblings under spec, the value placed is
// a copy, and a target under a value that is no object is an error.
func TestSpecReachesInsideAnObject(t *testing.T) {
	doc := producer.Binding{Fields: map[string]producer.AdapterField{"tls.issuer": {To: "spec.parameters.issuer"}}}
	tls := map[string]any{"issuer": "le", "mode": map[string]any{"strict": true}}
	got, err := Spec(map[string]any{"tls": tls}, doc)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"parameters": map[string]any{"issuer": "le"}, "tls": map[string]any{"mode": map[string]any{"strict": true}}}
	gy, _ := yaml.Marshal(got)
	wy, _ := yaml.Marshal(want)
	if string(gy) != string(wy) {
		t.Fatalf("got\n%s\nwant\n%s", gy, wy)
	}
	got["tls"].(map[string]any)["mode"].(map[string]any)["strict"] = false
	if tls["mode"].(map[string]any)["strict"] != true {
		t.Error("the spec aliases the value it placed")
	}
	doc.Fields = map[string]producer.AdapterField{"size": {To: "spec.name.size"}}
	if _, err := Spec(map[string]any{"name": "orders", "size": 20}, doc); err == nil {
		t.Error("a target under a string is placed")
	}
	doc.Fields = map[string]producer.AdapterField{"tls.issuer": {To: "spec.name.issuer"}}
	if _, err := Spec(map[string]any{"name": "orders", "tls": tls}, doc); err == nil {
		t.Error("a nested target under a string is placed")
	}
}

// TestRandomFixtureKeepsWhatItCannotDraw: a core field the random leg
// draws no value for (a pattern with no default) keeps the first core-only
// fixture's value, so the random fixture stays valid against the core; the
// composite carries the service label Pacto writes on every composite.
func TestRandomFixtureKeepsWhatItCannotDraw(t *testing.T) {
	iface, rds := load(t, "interface"), load(t, "aws-rds")
	core := `{"type": "object", "additionalProperties": false, "required": ["class", "backupBucket"], "properties": {
	  "class": {"type": "string", "enum": ["small"], "x-pacto-tier": "contract"},
	  "backupBucket": {"type": "string", "pattern": "^[a-z]+$", "maxLength": 63, "x-pacto-tier": "contract"},
	  "storageGi": {"type": "integer", "minimum": 1, "maximum": 1000, "default": 10, "x-pacto-tier": "tunable"},
	  "extensions": {"type": "object"}}}`
	iface = withFile(withFile(iface, "configuration/provisioning.schema.json", core), "conformance/small.yaml", "class: small\nbackupBucket: backups\nstorageGi: 10\n")
	f := Fixtures(iface, rds, 42)
	random := f[len(f)-1].Values
	if random["backupBucket"] != "backups" {
		t.Errorf("random fixture %v drops backupBucket", random)
	}
	if f[0].Values["storageGi"] != 10 {
		t.Errorf("the random leg changed the core-only fixture: %v", f[0].Values)
	}
	xr, err := composite(producer.AdapterTarget{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "PostgreSQL"}, "c", map[string]any{}, nil)
	if err != nil || !strings.Contains(string(xr), "pacto.trianalab.io/service: fixture") {
		t.Errorf("composite %s carries no service label: %v", xr, err)
	}
}

// TestRenderClusterCompositeNamesItsNamespace: the render leg's composite
// of a Cluster XRD (found among the bundles' files by its kind) sits in no
// namespace and names the one it serves in LabelNamespace, as the adapter
// writes it; a Namespaced one sits in the namespace fixture.
func TestRenderClusterCompositeNamesItsNamespace(t *testing.T) {
	const def = "apiVersion: apiextensions.crossplane.io/v2\nkind: CompositeResourceDefinition\nmetadata: {name: backups.catalog.pacto.trianalab.io}\n" +
		"spec:\n  group: catalog.pacto.trianalab.io\n  names: {kind: Backup, plural: backups}\n  scope: Cluster\n" +
		"  versions: [{name: v1, served: true, referenceable: true}]\n"
	b := Bundle{Files: map[string][]byte{"configuration/x.schema.json": []byte("{}"), "crossplane/xrd.yaml": []byte(def)}}
	target := producer.AdapterTarget{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "Backup"}
	xrd := xrdDefining(target, Bundle{}, b)
	if xrd == nil || xrdDefining(producer.AdapterTarget{APIVersion: target.APIVersion, Kind: "Bucket"}, b) != nil {
		t.Fatal("the XRD defining Backup, and only it, is not found")
	}
	for scope, want := range map[string]string{"Cluster": "", "Namespaced": "fixture"} {
		xrd["spec"].(map[string]any)["scope"] = scope
		raw, err := composite(target, "backup-velero", map[string]any{"schedule": "0 2 * * *"}, xrd)
		var xr map[string]any
		if err == nil {
			err = yaml.Unmarshal(raw, &xr)
		}
		if err != nil {
			t.Fatal(err)
		}
		meta, spec := xr["metadata"].(map[string]any), xr["spec"].(map[string]any)
		labels := meta["labels"].(map[string]any)
		served := map[bool]any{true: "fixture"}[scope == "Cluster"]
		if ns, _ := meta["namespace"].(string); ns != want || labels[LabelNamespace] != served ||
			spec["crossplane"].(map[string]any)["compositionRef"].(map[string]any)["name"] != "backup-velero" {
			t.Errorf("%s: %v", scope, xr)
		}
	}
}

// TestAsServed: a required Secret's stringData reaches the renderer as the
// API server serves it, base64 data beside any data it had; everything else,
// and a stream with no stringData or one that does not parse, is untouched.
func TestAsServed(t *testing.T) {
	plain := []byte("apiVersion: v1\nkind: ConfigMap\ndata: {a: b}\n")
	if got := asServed(plain); string(got) != string(plain) {
		t.Fatalf("a stream with no stringData changed: %s", got)
	}
	broken := []byte("kind: Secret\nstringData: [unclosed\n")
	if got := asServed(broken); string(got) != string(broken) {
		t.Fatalf("a stream that does not parse changed: %s", got)
	}
	in := []byte("---\n---\napiVersion: v1\nkind: Secret\nmetadata: {name: s}\ndata: {old: b2xk}\nstringData: {secret: conformance}\n---\n" +
		"kind: Note\nstringData: {keep: me}\n")
	dec := yaml.NewDecoder(strings.NewReader(string(asServed(in))))
	var docs []map[string]any
	for {
		var d map[string]any
		if err := dec.Decode(&d); err != nil {
			break
		}
		docs = append(docs, d)
	}
	if len(docs) != 2 {
		t.Fatalf("docs = %v", docs)
	}
	data, _ := docs[0]["data"].(map[string]any)
	if _, has := docs[0]["stringData"]; has || data["secret"] != "Y29uZm9ybWFuY2U=" || data["old"] != "b2xk" {
		t.Fatalf("secret = %v", docs[0])
	}
	if _, has := docs[1]["stringData"]; !has {
		t.Fatalf("a non-Secret lost its stringData: %v", docs[1])
	}
	// A Secret with stringData and no data gets data.
	got := string(asServed([]byte("kind: Secret\nstringData: {k: v}\n")))
	if !strings.Contains(got, "k: dg==") || strings.Contains(got, "stringData") {
		t.Fatalf("got %s", got)
	}
}
