package adapterkit

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// TestRenderLegRefusesWhatItCannotRead: no interface, an adapter whose
// producers file names no target and a platform file that does not parse
// render nothing.
func TestRenderLegRefusesWhatItCannotRead(t *testing.T) {
	iface, rds := load(t, "interface"), load(t, "aws-rds")
	never := func(context.Context, []byte, []byte, []byte) ([]byte, error) {
		t.Fatal("a refused adapter reached the renderer")
		return nil, nil
	}
	for name, tc := range map[string]struct {
		iface, adapter Bundle
		want           string
	}{
		"no interface":   {Bundle{}, rds, "AdapterInterfaceMismatch service.implements"},
		"no target":      {iface, with(rds, AdapterFile, "target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\n", ""), "ContractInvalid " + AdapterFile},
		"platform parse": {iface, withFile(rds, PlatformFile, "region: [\n"), "ContractInvalid " + PlatformFile},
	} {
		r, err := Render(t.Context(), tc.iface, tc.adapter, 7, never)
		if err != nil || r.Result != ResultFailed || !slices.Equal(refusalCodes(r.Refusals), []string{tc.want}) {
			t.Errorf("%s: %+v %v", name, r, err)
		}
	}
}

// TestRenderLegSkipsAndNamesFailures: a fixture of a class the adapter does
// not serve is skipped, an adapter with no platform file renders with none
// and an extension value that breaks the render is AdapterFieldTargetInvalid.
func TestRenderLegSkipsAndNamesFailures(t *testing.T) {
	iface := withFile(load(t, "interface"), "conformance/z-huge.yaml", "class: huge\nstorageGi: 10\n")
	rds := load(t, "aws-rds")
	keys := []string{"host", "port", "user", "password"}
	breaks := func(ctx context.Context, xr, comp, req []byte) ([]byte, error) {
		if strings.Contains(string(xr), "instanceClass") {
			return nil, errors.New("instanceClass is not a size")
		}
		return fakeRender(keys)(ctx, xr, comp, req)
	}
	r, err := Render(t.Context(), iface, rds, 7, breaks)
	if err != nil || r.Platform != "" || slices.Contains(r.Rendered, "conformance/z-huge.yaml") || !slices.Equal(refusalCodes(r.Refusals), []string{"AdapterFieldTargetInvalid " + FixtureExtensions}) {
		t.Errorf("%+v %v", r, err)
	}
	if code, _ := renderFailure(FixtureRandom); code != refusal.AdapterCoreUnmapped {
		t.Errorf("the random fixture's failure is %s", code)
	}
}

// TestFixturesReadAnEmptyFixture: an empty core-only fixture is one with no
// values, never skipped.
func TestFixturesReadAnEmptyFixture(t *testing.T) {
	iface := withFile(load(t, "interface"), "conformance/a-empty.yaml", "")
	f := Fixtures(iface, load(t, "aws-rds"), 1)
	if f[0].Name != "conformance/a-empty.yaml" || f[0].Values == nil || len(f[0].Values) != 0 {
		t.Errorf("first fixture %+v", f[0])
	}
}

// TestDrawWithinBounds: each type draws within its bounds, exclusive bounds
// step inside, an empty range and a pattern with no default draw nothing and
// an untyped field draws its default.
func TestDrawWithinBounds(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	n := func(v int) *int { return &v }
	rng := rand.New(rand.NewPCG(1, 0)) // #nosec G404 -- fixture values
	for name, tc := range map[string]struct {
		p    schemax.Parameter
		ok   bool
		test func(any) bool
	}{
		"open integer":   {schemax.Parameter{Type: "integer"}, true, func(v any) bool { x := v.(int64); return x >= 0 && x <= 100 }},
		"exclusive":      {schemax.Parameter{Type: "number", ExclusiveMinimum: f(1), ExclusiveMaximum: f(3)}, true, func(v any) bool { return v.(int64) == 2 }},
		"empty range":    {schemax.Parameter{Type: "integer", Minimum: f(5), Maximum: f(4)}, false, nil},
		"boolean":        {schemax.Parameter{Type: "boolean"}, true, func(v any) bool { _, ok := v.(bool); return ok }},
		"string default": {schemax.Parameter{Type: "string", Default: "eu", Pattern: "^[a-z]+$"}, true, func(v any) bool { return v == "eu" }},
		"pattern":        {schemax.Parameter{Type: "string", Pattern: "^[a-z]+$"}, false, nil},
		"min length":     {schemax.Parameter{Type: "string", MinLength: n(10)}, true, func(v any) bool { return v == "fixturexxx" }},
		"max length":     {schemax.Parameter{Type: "string", MaxLength: n(3)}, true, func(v any) bool { return v == "fix" }},
		"untyped":        {schemax.Parameter{Default: []any{"a"}}, true, func(v any) bool { return len(v.([]any)) == 1 }},
		"no default":     {schemax.Parameter{Type: "object"}, false, nil},
	} {
		v, ok := draw(tc.p, rng)
		if ok != tc.ok || (ok && !tc.test(v)) {
			t.Errorf("%s: %v %v", name, v, ok)
		}
	}
}

// TestSetPathReplacesWhatIsNoObject: setPath makes the objects on the way
// and replaces a value that is no object.
func TestSetPathReplacesWhatIsNoObject(t *testing.T) {
	root := map[string]any{"a": "scalar"}
	setPath(root, []string{"a", "b", "c"}, 1)
	if valueAt(root, []string{"a", "b", "c"}) != 1 {
		t.Errorf("%v", root)
	}
}

// TestJudgeRenderNeedsAComposite: a render that prints no composite and a
// composite missing a required status path are AdapterOutputMissing.
func TestJudgeRenderNeedsAComposite(t *testing.T) {
	ci := load(t, "interface").Contract.Interface
	doc, err := producer.ParseBinding(load(t, "aws-rds").Files[AdapterFile])
	if err != nil {
		t.Fatal(err)
	}
	if got := judgeRender(ci, doc, []byte("apiVersion: render.crossplane.io/v1beta1\nkind: Result\n")); len(got) != 1 || got[0].Path != "render" {
		t.Errorf("no composite: %+v", got)
	}
	if got := judgeRender(ci, doc, []byte("apiVersion: catalog.pacto.trianalab.io/v1\nkind: PostgreSQL\nstatus: {}\n")); len(got) != 1 || got[0].Path != "outputs.status" || got[0].Code != refusal.AdapterOutputMissing {
		t.Errorf("no secretName: %+v", got)
	}
	if hashOf(nil) != "" {
		t.Error("no platform values hash to something")
	}
}

// TestRandomFixtureKeepsBelow: a drawn value whose field names a sibling it
// stays below (x-pacto-below) is drawn under that sibling's value, read
// with its default when unset, on every seed.
func TestRandomFixtureKeepsBelow(t *testing.T) {
	doc := map[string]any{"type": "object", "properties": map[string]any{
		"durationDays":    map[string]any{"type": "integer", "minimum": float64(2), "maximum": float64(397), "default": float64(90)},
		"renewBeforeDays": map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(60), "x-pacto-below": "durationDays"},
	}}
	all := func(schemax.Parameter, map[string]any) bool { return true }
	for seed := range uint64(200) {
		out := drawn(doc, rand.New(rand.NewPCG(seed, 0)), all)
		renew, _ := num(out["renewBeforeDays"])
		duration, _ := num(out["durationDays"])
		if renew >= duration {
			t.Fatalf("seed %d: renewBeforeDays %v is not below durationDays %v", seed, renew, duration)
		}
	}
	unset := map[string]any{"renewBeforeDays": int64(95)}
	keepBelow(unset, doc)
	if unset["renewBeforeDays"] != int64(89) {
		t.Fatalf("against the sibling's default: %v", unset)
	}
	floor := map[string]any{"renewBeforeDays": int64(5), "durationDays": int64(1)}
	keepBelow(floor, doc)
	if floor["renewBeforeDays"] != int64(5) {
		t.Fatalf("a value its minimum keeps at the sibling stays as drawn: %v", floor)
	}
	if orDefault(nil, 1) != 1 || orDefault(2, 1) != 2 {
		t.Fatal("orDefault")
	}
}

// TestPlatformParseKeepsTheCauseApart: platform values that do not parse
// refuse in their own words, the parse error kept apart, so a remote caller
// reads fixed words for it (sec-c p12 fixF item 2).
func TestPlatformParseKeepsTheCauseApart(t *testing.T) {
	_, r := platformValues(withFile(load(t, "aws-rds"), PlatformFile, "region: [\n"))
	if r == nil || r.Message == r.Served().Message || r.Served().Message != "the adapter's platform values do not parse: "+refusal.CauseHidden {
		t.Fatalf("%+v", r)
	}
}
