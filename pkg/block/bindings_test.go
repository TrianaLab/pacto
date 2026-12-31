package block

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// boundSchema is a producer schema whose composed fields the bindings
// fixtures set.
const boundSchema = `{"properties":{"spec":{"properties":{"forProvider":{"properties":{
  "allocatedStorage":{"type":"integer","minimum":10,"maximum":500},
  "instanceClass":{"type":"string","enum":["small","large","xl"]},
  "serviceAccountName":{"type":"string"},
  "ports":{"items":{"type":"integer","minimum":1}}}}}}}}`

// bindingSpec is an offering row reading boundSchema, or failing with err.
func bindingSpec(err error) KindSpec {
	s := specOf(KindOffering)
	s.Schema = func(context.Context, *Kernel, Target) ([]byte, string, error) { return []byte(boundSchema), "v1", err }
	return s
}

// boundBlock is an offering whose parameters params (a JSON object of
// nodes) are set by the patches of its composition.
func boundBlock(t *testing.T, params string, patches ...string) Block {
	t.Helper()
	var props map[string]any
	if err := json.Unmarshal([]byte(params), &props); err != nil {
		t.Fatal(err)
	}
	return Block{Ref: pinned("reg.io/acme/pg"), Kind: KindOffering, Params: schemax.Doc{"type": "object", "additionalProperties": false, "properties": props},
		Files: map[string][]byte{"composition.yaml": []byte("patches:\n  - " + strings.Join(patches, "\n  - ") + "\n")}}
}

// judge runs checkBindings on b against boundSchema: the refusals and the
// codes that need a person, each note of which names its path and why
// (unified audit U49).
func judge(t *testing.T, b Block) ([]refusal.Refusal, []refusal.Code) {
	t.Helper()
	refused, person := checkBindings(t.Context(), NewKernel(Options{}), bindingSpec(nil), b)
	var codes []refusal.Code
	for _, n := range person {
		if n.Path == "" || !strings.HasSuffix(n.Message, PersonPublishes) {
			t.Errorf("a person note names no path or no reason: %+v", n)
		}
		if !slices.Contains(codes, n.Code) {
			codes = append(codes, n.Code)
		}
	}
	return refused, codes
}

// TestUnboundParameterNotDeclared: a parameter no patch reads changes
// nothing and is ParameterNotDeclared at its path; a kind with no bindings
// binds none.
func TestUnboundParameterNotDeclared(t *testing.T) {
	b := boundBlock(t, `{"storageGi":{"type":"integer","minimum":10,"maximum":100},"tier":{"type":"string","const":"gold"}}`,
		"{fromFieldPath: spec.storageGi, toFieldPath: spec.forProvider.allocatedStorage}")
	refused, person := judge(t, b)
	if len(refused) != 1 || refused[0].Code != refusal.ParameterNotDeclared || refused[0].Path != "parameters.tier" || person != nil {
		t.Fatalf("%+v %v", refused, person)
	}
	spec := bindingSpec(nil)
	spec.Bindings, spec.Schema = nil, nil
	if refused, _ := checkBindings(t.Context(), NewKernel(Options{}), spec, b); len(refused) != 2 {
		t.Fatalf("%+v", refused)
	}
	if refused, person := judge(t, Block{Params: schemax.Doc{}}); refused != nil || person != nil {
		t.Fatalf("no parameter binds nothing: %+v", refused)
	}
	if refused, _ := checkBindings(t.Context(), NewKernel(Options{}), specOf(KindService), b); len(refused) != 2 {
		t.Fatalf("a service binds no parameter: %+v", refused)
	}
}

// TestWiderThanBoundIsOutOfRange: a parameter may only narrow its bound
// field: a wider bound, a missing bound, another type, an open enum or a
// value the field refuses is ParameterOutOfRange with the field's bound as
// the closest; a narrower one passes.
func TestWiderThanBoundIsOutOfRange(t *testing.T) {
	storage := "{fromFieldPath: spec.size, toFieldPath: spec.forProvider.allocatedStorage}"
	class := "{fromFieldPath: spec.size, toFieldPath: spec.forProvider.instanceClass}"
	ports := "{fromFieldPath: spec.size, toFieldPath: 'spec.forProvider.ports[0]'}"
	for node, want := range map[string]string{
		`{"type":"integer","minimum":20,"maximum":900}`: "500",
		`{"type":"integer","maximum":100}`:              "10",
		`{"type":"string"}`:                             "integer",
		`{"type":"integer","enum":[20,600]}`:            "minimum 10, maximum 500",
		`{"type":"number","minimum":10,"maximum":500}`:  "integer",
	} {
		refused, _ := judge(t, boundBlock(t, `{"size":`+node+`}`, storage))
		if len(refused) != 1 || refused[0].Code != refusal.ParameterOutOfRange || refused[0].Closest != want {
			t.Errorf("%s: %+v", node, refused)
		}
	}
	for node, patch := range map[string]string{
		`{"type":"integer","minimum":10,"maximum":100}`: storage,
		`{"type":"integer","const":20}`:                 storage,
		`{"type":"string","enum":["small","large"]}`:    class,
		`{"type":"integer","minimum":1}`:                ports,
		`{"type":"string"}`:                             "{fromFieldPath: spec.size, toFieldPath: spec.forProvider.unknownField}",
	} {
		if refused, _ := judge(t, boundBlock(t, `{"size":`+node+`}`, patch)); len(refused) != 0 {
			t.Errorf("%s narrows its field: %+v", node, refused)
		}
	}
	if refused, _ := judge(t, boundBlock(t, `{"size":{"type":"string"}}`, class)); len(refused) != 1 || refused[0].Closest != "[small large xl]" {
		t.Fatalf("an open string against an enum: %+v", refused)
	}
	if refused, _ := judge(t, boundBlock(t, `{"size":{"type":"string","enum":["huge"]}}`, class)); len(refused) != 1 || refused[0].Closest != "[small large xl]" {
		t.Fatalf("a value outside the field's enum: %+v", refused)
	}
	if n, ok := number(3); !ok || n != 3 {
		t.Fatal("an int reads as a number")
	}
	if _, ok := number("3"); ok {
		t.Fatal("a string reads as a number")
	}
}

// privilegedBlock is an offering exposing the service account with node.
func privilegedBlock(t *testing.T, node string) Block {
	return boundBlock(t, `{"sa":`+node+`}`, "{fromFieldPath: spec.sa, toFieldPath: spec.forProvider.serviceAccountName}")
}

// TestPrivilegedTunableIsTierNotTunable: a tunable parameter with no enum,
// or a contract one with no const, that sets a field granting access is
// TierNotTunable, and still needs a person.
func TestPrivilegedTunableIsTierNotTunable(t *testing.T) {
	for _, node := range []string{`{"type":"string","x-pacto-tier":"tunable"}`, `{"type":"string","default":"app"}`, `{"type":"string","x-pacto-tier":"tunable","const":"app"}`} {
		refused, person := judge(t, privilegedBlock(t, node))
		if len(refused) != 1 || refused[0].Code != refusal.TierNotTunable || refused[0].Path != "parameters.sa" || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
			t.Errorf("%s: %+v %v", node, refused, person)
		}
	}
	// Every class KB-S7-2 names, bound by a free tunable (sec-c S-02).
	for _, field := range []string{"spec.forProvider.serviceAccount.annotations", "spec.forProvider.securityContext.privileged", "spec.forProvider.hostNetwork",
		"spec.forProvider.service.type", "spec.forProvider.ingressClassName", "spec.forProvider.policy", "spec.forProvider.rbac.create",
		"spec.forProvider.hostPID", "spec.forProvider.metadata.annotations", "spec.forProvider.assumeRolePolicy"} {
		refused, person := judge(t, boundBlock(t, `{"v":{"type":"string","x-pacto-tier":"tunable"}}`, "{fromFieldPath: spec.v, toFieldPath: "+field+"}"))
		if len(refused) != 1 || refused[0].Code != refusal.TierNotTunable || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
			t.Errorf("%s: %+v %v", field, refused, person)
		}
	}
}

// TestPrivilegedContractConstAllowed: a contract parameter fixed by a const
// may set a privileged field; exposing it still needs a person.
func TestPrivilegedContractConstAllowed(t *testing.T) {
	for _, node := range []string{`{"type":"string","const":"app"}`, `{"type":"string","x-pacto-tier":"contract","const":"app"}`} {
		refused, person := judge(t, privilegedBlock(t, node))
		if len(refused) != 0 || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
			t.Errorf("%s: %+v %v", node, refused, person)
		}
	}
}

// TestPrivilegedEnumNeedsPerson: a tunable parameter with an enum may set
// a privileged field, and its plan names ParameterPrivileged among the
// codes a person decides; a draft with no privileged field adds none.
func TestPrivilegedEnumNeedsPerson(t *testing.T) {
	b := privilegedBlock(t, `{"type":"string","x-pacto-tier":"tunable","enum":["app","reader"]}`)
	if refused, person := judge(t, b); len(refused) != 0 || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
		t.Fatalf("%+v %v", refused, person)
	}
	plan := func(b Block) (Plan, error) {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: b.Files, params: b.Params}}})
		return k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
	}
	p, err := plan(b)
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.ParameterPrivileged}) {
		t.Fatalf("%+v %v", p.NeedsPerson, err)
	}
	b = boundBlock(t, `{"size":{"type":"integer"}}`, "{fromFieldPath: spec.size}")
	if p, err = plan(b); err != nil || len(p.NeedsPerson) != 0 {
		t.Fatalf("%+v %v", p.NeedsPerson, err)
	}
	b = boundBlock(t, `{"size":{"type":"integer"},"tier":{"type":"string"}}`, "{fromFieldPath: spec.size}")
	if p, err = plan(b); err == nil || p.Refusals[0].Code != refusal.ParameterNotDeclared {
		t.Fatalf("an unbound drafted parameter planned: %+v %v", p.Refusals, err)
	}
}

// TestOpenObjectOverPrivilegedIsTierNotTunable: a free object or list
// parameter that sets a field holding a privileged one, or a field the
// schema does not know, reaches the privileged field through its values, so
// it is TierNotTunable and needs a person; one that fixes its value, holds a
// scalar or a list of scalars, or sets a field with nothing privileged under it is judged as
// before (sec-c S-02).
func TestOpenObjectOverPrivilegedIsTierNotTunable(t *testing.T) {
	forProvider := "{fromFieldPath: spec.cfg, toFieldPath: spec.forProvider}"
	unknown := "{fromFieldPath: spec.cfg, toFieldPath: spec.forProvider.extra}"
	ports := "{fromFieldPath: spec.cfg, toFieldPath: spec.forProvider.ports}"
	for node, patch := range map[string]string{
		`{"type":"object"}`:                          forProvider,
		`{"type":"object","x-pacto-tier":"tunable"}`: unknown,
		`{}`:               unknown,
		`{"type":"array"}`: unknown,
	} {
		refused, person := judge(t, boundBlock(t, `{"cfg":`+node+`}`, patch))
		if len(refused) != 1 || refused[0].Code != refusal.TierNotTunable || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
			t.Errorf("%s -> %s: %+v %v", node, patch, refused, person)
		}
	}
	for node, patch := range map[string]string{
		`{"type":"array","items":{"type":"integer","minimum":1}}`: ports,
		`{"type":"object","const":{"allocatedStorage":20}}`:       forProvider,
		`{"type":"string"}`:                          unknown,
		`{"type":"array","items":{"type":"string"}}`: unknown,
	} {
		if refused, person := judge(t, boundBlock(t, `{"cfg":`+node+`}`, patch)); len(refused) != 0 || person != nil {
			t.Errorf("%s -> %s: %+v %v", node, patch, refused, person)
		}
	}
	maps := map[string]any{"additionalProperties": map[string]any{"properties": map[string]any{"roleArn": map[string]any{}}}}
	if !privilegedUnder(maps, "spec.tags", nil) || privilegedUnder(map[string]any{"items": map[string]any{"type": "string"}}, "spec.list", nil) {
		t.Fatal("a map value or list item is judged below its path")
	}
	// A field only the producer's list names counts below an open object
	// too (sec-c S-02, P11b).
	trust := map[string]any{"properties": map[string]any{"assumeRolePolicy": map[string]any{"type": "string"}}}
	if !privilegedUnder(trust, "spec.forProvider", producer.Privileged()) || privilegedUnder(trust, "spec.forProvider", nil) {
		t.Fatal("the producer's privileged list is not read below an open object")
	}
}

// TestUnreadableBoundSchemaBlocksPublish: a schema that cannot be read
// leaves every parameter unknown, refused with the source's unread code,
// so the plan that carries it never publishes.
func TestUnreadableBoundSchemaBlocksPublish(t *testing.T) {
	b := privilegedBlock(t, `{"type":"string","const":"app"}`)
	refused, person := checkBindings(t.Context(), NewKernel(Options{}), bindingSpec(errors.New("no route to cluster")), b)
	if len(refused) != 1 || refused[0].Code != refusal.ClusterUnreachable || person != nil || !strings.Contains(refused[0].Message, "no route to cluster") {
		t.Fatalf("%+v %v", refused, person)
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{}}})
	if _, err := k.Publish(t.Context(), Plan{Kind: KindOffering, IntentDigest: "sha256:i", Refusals: refused}, Approval{}); err == nil || err.(*refusal.Refusal).Code != refusal.ClusterUnreachable {
		t.Fatal(err)
	}
	spec := bindingSpec(nil)
	spec.Schema = func(context.Context, *Kernel, Target) ([]byte, string, error) { return []byte("[]"), "v1", nil }
	if refused, _ := checkBindings(t.Context(), NewKernel(Options{}), spec, b); len(refused) != 0 {
		t.Fatalf("a schema that is no object holds no field to compare: %+v", refused)
	}
}

// TestCompositionPatchBindings: an offering's parameter binds through the
// patch that reads its composite field or an object holding it (a patch
// with no toFieldPath sets the same field), else to the composite field of
// the producer its producers file names; with neither it binds to none.
func TestCompositionPatchBindings(t *testing.T) {
	files := map[string][]byte{
		"composition.yaml": []byte("kind: Composition\n---\nspec:\n  patches:\n    - {fromFieldPath: spec.size, toFieldPath: spec.forProvider.allocatedStorage}\n" +
			"    - {fromFieldPath: spec.network, toFieldPath: spec.forProvider.vpc}\n    - {fromFieldPath: 'spec[my key]'}\n"),
		"patch.json":   []byte(`[{"fromFieldPath":"spec.region","toFieldPath":"spec.forProvider.region"}]`),
		"docs/wrap.md": []byte("fromFieldPath: spec.notes"),
	}
	b := Block{Files: files}
	for p, want := range map[string]string{"size": "spec.forProvider.allocatedStorage", "network.cidr": "spec.forProvider.vpc.cidr", "region": "spec.forProvider.region",
		"my key": "spec[my key]", "network": "spec.forProvider.vpc", "class": classField} {
		if got, ok := offeringBindings(b, p); !ok || got != want {
			t.Errorf("%s: %q %v", p, got, ok)
		}
	}
	for _, p := range []string{"notes", "sizeGi", "net"} {
		if got, ok := offeringBindings(b, p); ok {
			t.Errorf("%s bound to %q", p, got)
		}
	}
	if got, ok := offeringBindings(Block{Files: producers("reg.io/acme/aws:1@sha256:x")}, "size"); !ok || got != "spec.size" {
		t.Fatalf("a named producer: %q %v", got, ok)
	}
	if _, ok := offeringBindings(Block{}, "size"); ok {
		t.Fatal("an offering with no producer binds")
	}
	if got := Segments("a.b[0][x.y].c[open"); !slices.Equal(got, []string{"a", "b", "0", "x.y", "c", "open"}) {
		t.Fatalf("%q", got)
	}
	if specOf("nope").Bindings != nil {
		t.Fatal("an unknown kind has bindings")
	}
}

// TestUnknownBindingsAreNotRun: an offering that hosts no Composition and
// names no producer by ref (none at all, or only one a detection observed)
// binds to nothing Pacto reads. Check 2 is not run with that reason, never
// passed on a guessed binding nor failed with one ParameterNotDeclared per
// parameter, and every parameter may grant access, so a person decides.
func TestUnknownBindingsAreNotRun(t *testing.T) {
	params := schemax.Doc{"type": "object", "additionalProperties": false, "properties": map[string]any{"account": map[string]any{"type": "string"}}}
	for files, want := range map[string]refusal.Code{
		"observed: {name: pg, detection: k8s:db/pg}\n": refusal.OfferingSchemaOpen,
		"": refusal.OfferingWithoutProducer,
	} {
		b := Block{Ref: pinned("reg.io/acme/pg"), Kind: KindOffering, Params: params, Files: map[string][]byte{ProducersFile: []byte(files)}}
		if refused, person := judge(t, b); len(refused) != 0 || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
			t.Fatalf("%q: %+v %v", files, refused, person)
		}
		res := NewKernel(Options{}).runCheck(t.Context(), suite[1], b, nil)
		if res.Verdict != VerdictNotRun || len(res.Refusals) != 1 || res.Refusals[0].Code != want {
			t.Fatalf("%q: %+v", files, res)
		}
	}
	// A producer named by ref defines the composite: the parameter binds to
	// its composite field.
	b := Block{Kind: KindOffering, Files: map[string][]byte{ProducersFile: []byte("producers: {staging: " + pinned("reg.io/p/pg").String() + "}\n")}}
	if at, ok := offeringBindings(b, "account"); !ok || at != "spec.account" || unknownBindings(b) != nil {
		t.Fatalf("%q %v", at, ok)
	}
}

// TestPrivilegedCoreFieldNeedsAPerson: a canonical core field that lands on
// a privileged field of the interface's own composite, such as a secrets
// store's serviceAccountName, is not refused on the interface nor on an
// offering that implements it: what it grants is each adapter's
// Composition's to decide, so exposing it needs a person.
func TestPrivilegedCoreFieldNeedsAPerson(t *testing.T) {
	params := schemax.Doc{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"serviceAccountName": map[string]any{"type": "string", "maxLength": 63, "x-pacto-tier": "contract"}}}
	implementing := "pactoVersion: \"2.6\"\nservice: {name: secrets-store, version: 2.0.0, offering: secrets-store, implements: {ref: oci://reg.io/acme/interfaces/secrets-store:1.0.0}}\n"
	for name, c := range map[string]struct {
		kind  Kind
		bind  func(Block, string) (string, bool)
		files map[string][]byte
	}{
		"interface":             {KindInterface, interfaceBindings, nil},
		"implementing offering": {KindOffering, offeringBindings, map[string][]byte{"pacto.yaml": []byte(implementing), ProducersFile: []byte("adapter: oci://reg.io/acme/adapters/secrets-store/openbao:1.0.0\n")}},
	} {
		spec := bindingSpec(nil)
		spec.Kind, spec.Bindings = c.kind, c.bind
		refused, person := checkBindings(t.Context(), NewKernel(Options{}), spec, Block{Ref: pinned("reg.io/acme/secrets-store"), Kind: c.kind, Params: params, Files: c.files})
		if len(refused) != 0 || len(person) != 1 || person[0].Code != refusal.ParameterPrivileged || person[0].Path == "" {
			t.Errorf("%s: %+v %v", name, refused, person)
		}
	}
}
