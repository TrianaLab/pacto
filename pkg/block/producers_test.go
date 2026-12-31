package block

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// codesOf is the codes of refused, in order.
func codesOf(refused []refusal.Refusal) []refusal.Code {
	var out []refusal.Code
	for _, r := range refused {
		out = append(out, r.Code)
	}
	return out
}

// planOffering plans the offering pg through a planner drafting files,
// against reg.
func planOffering(t *testing.T, reg Resolver, files map[string][]byte) (Plan, error) {
	t.Helper()
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: files}}, Registry: reg})
	return k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
}

// producers is a producers file naming one producer at ref.
func producers(ref string) map[string][]byte {
	return map[string][]byte{ProducersFile: []byte("producers:\n  staging: " + ref + "\n")}
}

// TestOfferingWithoutProducerAtPublish: an offering draft that names no
// producer and hosts none is refused at plan, so it never reaches publish
// with an intent; a producers file that does not read is ContractInvalid.
func TestOfferingWithoutProducerAtPublish(t *testing.T) {
	p, err := planOffering(t, nil, nil)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingWithoutProducer || r.Path != ProducersFile || len(p.Refusals) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	p, err = planOffering(t, nil, map[string][]byte{ProducersFile: []byte("producers:\n  staging: r@sha256:a\nprice: none\n")})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ContractInvalid || !strings.Contains(r.Message, "price") {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestCatalogStartSkipsProducers: a catalog start copies signed blocks
// whose producers were checked where they were published, so its plan is
// never OfferingWithoutProducer.
func TestCatalogStartSkipsProducers(t *testing.T) {
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{}}})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "starter", Start: &Start{Catalog: &Ref{Repo: "reg.io/vendor/catalog", Digest: "sha256:a"}}})
	if r, ok := refusal.As(err); ok && r.Code == refusal.OfferingWithoutProducer {
		t.Fatal(err)
	}
}

// TestHostedCompositionIsAProducer: a draft file that patches composed
// objects from the offering's parameters hosts the producer; a file of
// another type, or a YAML file with no patch, does not.
func TestHostedCompositionIsAProducer(t *testing.T) {
	hosted := map[string][]byte{"composition.yaml": []byte("spec:\n  resources:\n    - patches:\n        - fromFieldPath: spec.size\n")}
	if _, err := planOffering(t, nil, hosted); err != nil {
		t.Fatal(err)
	}
	for _, files := range []map[string][]byte{
		{"docs/wrap.md": []byte("fromFieldPath: spec.size")},
		{"xrd.yaml": []byte("spec:\n  versions: [{name: v1}]\n")},
	} {
		if _, err := planOffering(t, nil, files); err == nil {
			t.Fatalf("%v hosts a producer", files)
		}
	}
}

// TestProducerRefMustBePinned: a producer ref with no digest is
// BlockRefNotPinned at producers.yaml.
func TestProducerRefMustBePinned(t *testing.T) {
	_, err := planOffering(t, &fakeRegistry{}, producers("reg.io/acme/aws:1.0.0"))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.BlockRefNotPinned || r.Path != ProducersFile {
		t.Fatal(err)
	}
}

// TestProducerNotFound: a producer in a repository the registry does not
// hold is ProducerNotFound; with no registry, or one that cannot list the
// repository, the answer is RegistryUnreadable, never a pass.
func TestProducerNotFound(t *testing.T) {
	_, err := planOffering(t, &fakeRegistry{}, producers("reg.io/acme/aws:1.0.0@sha256:a"))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerNotFound || !strings.Contains(r.Message, "reg.io/acme/aws") {
		t.Fatal(err)
	}
	for _, reg := range []Resolver{nil, &fakeRegistry{headErr: errors.New("timeout")}} {
		if _, err := planOffering(t, reg, producers("reg.io/acme/aws:1.0.0@sha256:a")); codeOf(err) != refusal.RegistryUnreadable {
			t.Fatalf("%T: %v", reg, err)
		}
	}
}

// TestProducerVersionMissing: a producer at a digest its repository does
// not hold is ProducerVersionMissing; one it holds passes, and so does an
// observed producer, which is never resolved.
func TestProducerVersionMissing(t *testing.T) {
	reg := (&fakeRegistry{}).add(Block{Ref: pinned("reg.io/acme/aws")})
	_, err := planOffering(t, reg, producers("reg.io/acme/aws:2.0.0@sha256:other"))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerVersionMissing {
		t.Fatal(err)
	}
	if _, err := planOffering(t, reg, producers(pinned("reg.io/acme/aws").String())); err != nil {
		t.Fatal(err)
	}
	if _, err := planOffering(t, nil, observed); err != nil {
		t.Fatal(err)
	}
}

// TestProducerUnreadIsNeverMissing: a manifest read that failed (a 503, a
// 401 or a refusal that is no not-found) is RegistryUnreadable, never a
// version or repository the registry lacks.
func TestProducerUnreadIsNeverMissing(t *testing.T) {
	ref := pinned("reg.io/acme/aws").String()
	for _, reg := range []*fakeRegistry{{err: errors.New("503 Service Unavailable")}, {err: refusal.New(refusal.ClusterUnreachable, "x", "y")}} {
		reg.add(Block{Ref: pinned("reg.io/acme/aws")})
		_, err := planOffering(t, reg, producers(ref))
		if r, ok := refusal.As(err); !ok || r.Code != refusal.RegistryUnreadable || !strings.Contains(r.Message, "Producer staging") {
			t.Fatalf("%v", err)
		}
	}
}

// TestPublishRechecksProducers: a producer the registry held at plan time
// and no longer holds at publish is ProducerNotFound, and nothing is
// written.
func TestPublishRechecksProducers(t *testing.T) {
	reg, pl := (&fakeRegistry{}).add(Block{Ref: pinned("reg.io/acme/aws")}), &fakePlanner{files: producers(pinned("reg.io/acme/aws").String())}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Registry: reg})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
	if err != nil {
		t.Fatal(err)
	}
	reg.blocks, reg.order = nil, nil
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.ProducerNotFound || len(pl.approvals) != 0 {
		t.Fatalf("%v %d", err, len(pl.approvals))
	}
}

// codeOf is err's refusal code, "" when it is none.
func codeOf(err error) refusal.Code {
	if r, ok := refusal.As(err); ok {
		return r.Code
	}
	return ""
}

// TestReadProducersBounds: a producers file reads strictly and bounded,
// one requirement per environment in order, or the observed one.
func TestReadProducersBounds(t *testing.T) {
	for _, bad := range []string{"producers:\n  - name: a\n", "producers: {a: r@sha256:a}\nobserved: {name: a, detection: k8s:x}\n", "- a\n"} {
		if _, err := ReadProducers([]byte(bad)); err == nil {
			t.Fatalf("%q read", bad)
		}
	}
	got, err := ReadProducers([]byte("observed: {name: a, detection: k8s:db/a}\n"))
	if err != nil || len(got) != 1 || got[0].Name != "a" || got[0].Observed != "k8s:db/a" || got[0].Kind != RequirementProducer || got[0].Environments != nil {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = ReadProducers([]byte("producers: {prod: r@sha256:p, dev: r@sha256:d}\ncost: none\n"))
	if err != nil || !reflect.DeepEqual(got, []Requirement{{Kind: RequirementProducer, Name: "dev", Ref: "r@sha256:d", Cost: CostNone, Environments: []string{"dev"}}, {Kind: RequirementProducer, Name: "prod", Ref: "r@sha256:p", Cost: CostNone, Environments: []string{"prod"}}}) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := ReadProducers(nil); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

// TestNameTakenByAnotherBlock: a new block whose repository holds a block
// of another kind or name is NameTaken; the same block's repository plans a
// new version, and a registry that cannot be read leaves the name unknown.
func TestNameTakenByAnotherBlock(t *testing.T) {
	svc := Block{Ref: pinned("reg.io/acme/pg"), Kind: KindService, Name: "pg"}
	start := &Start{Inferred: &Ref{Repo: "reg.io/acme/contrib"}}
	plan := func(reg Resolver, kind Kind) error {
		k := NewKernel(Options{Planners: map[Kind]Planner{kind: &fakePlanner{files: observed}}, Registry: reg})
		_, err := k.PlanChange(t.Context(), Change{Kind: kind, Name: "pg", Registry: "reg.io/acme", Start: start})
		return err
	}
	reg := (&fakeRegistry{}).add(svc)
	if r, ok := refusal.As(plan(reg, KindOffering)); !ok || r.Code != refusal.NameTaken || !strings.Contains(r.Message, "reg.io/acme/pg already holds the service block pg") {
		t.Fatal(r)
	}
	if err := plan(&fakeRegistry{}, KindOffering); err != nil {
		t.Fatal(err)
	}
	if err := plan(reg, KindService); err != nil {
		t.Fatal(err)
	}
	if err := plan(&fakeRegistry{headErr: errors.New("timeout")}, KindOffering); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatal(err)
	}
	broken := (&fakeRegistry{}).add(svc)
	broken.err = errors.New("unreadable")
	if err := plan(broken, KindOffering); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatal(err)
	}
	// An environment offering is published as the offering it is: its
	// offering's repository is its own.
	offering := (&fakeRegistry{}).add(Block{Ref: pinned("reg.io/acme/pg"), Kind: KindOffering, Name: "pg"})
	if err := plan(offering, KindEnvironmentOffering); err != nil {
		t.Fatal(err)
	}
}

// TestNameInvalidReplacesTemplateName: a new block named what no contract
// carries is NameInvalid before the planner runs.
func TestNameInvalidReplacesTemplateName(t *testing.T) {
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "Payments_API", Start: &Start{}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.NameInvalid || len(pl.changes) != 0 {
		t.Fatal(err)
	}
}

// TestResolveSlots: a required slot left empty is SlotRequired, a slot
// filled by a block of another kind SlotTypeMismatch (closest: the kind
// it takes), and an optional empty slot or one of the right kind passes.
func TestResolveSlots(t *testing.T) {
	db, svc := pinned("reg.io/acme/db"), pinned("reg.io/acme/svc")
	a := pinned("reg.io/acme/a")
	reg := (&fakeRegistry{}).add(Block{Ref: db, Kind: KindOffering}).add(Block{Ref: svc, Kind: KindService}).
		add(Block{Ref: a, Requires: []Requirement{
			{Kind: string(KindOffering), Name: "database"},
			{Kind: string(KindOffering), Name: "cache", Optional: true},
			{Kind: string(KindOffering), Name: "primary", Ref: svc.String()},
			{Kind: string(KindOffering), Name: "replica", Ref: db.String()},
		}})
	_, refused := NewKernel(Options{Registry: reg}).Resolve(t.Context(), []Ref{a})
	if got := codesOf(refused); !slices.Equal(got, []refusal.Code{refusal.SlotRequired, refusal.SlotTypeMismatch}) ||
		refused[0].Path != "requires[database]" || refused[1].Closest != "offering" {
		t.Fatalf("%+v", refused)
	}
}

// TestResolveChecksProducers: Resolve holds a published block's producers
// to the same rules a plan does.
func TestResolveChecksProducers(t *testing.T) {
	a := pinned("reg.io/acme/a")
	reg := (&fakeRegistry{}).add(Block{Ref: a, Requires: []Requirement{{Kind: RequirementProducer, Name: "aws", Ref: "reg.io/acme/aws@sha256:x"}}})
	if _, refused := NewKernel(Options{Registry: reg}).Resolve(t.Context(), []Ref{a}); !slices.Equal(codesOf(refused), []refusal.Code{refusal.ProducerNotFound}) {
		t.Fatalf("%+v", refused)
	}
}

// TestDefaultOutsideNodeIsDefaultOutOfRange: a default outside its own
// node is DefaultOutOfRange, the author's mistake, never the consumer's
// ParameterOutOfRange.
func TestDefaultOutsideNodeIsDefaultOutOfRange(t *testing.T) {
	b := suiteBlock(t)
	b.Params["properties"].(map[string]any)["storageGi"].(map[string]any)["default"] = 900
	if got := codesOf(CheckParams(t.Context(), NewKernel(Options{}), b)); !slices.Equal(got, []refusal.Code{refusal.DefaultOutOfRange}) {
		t.Fatalf("%v", got)
	}
}

// TestProducersFileFailsCheck6: a published producers file that does not
// read fails suite check 6.
func TestProducersFileFailsCheck6(t *testing.T) {
	b := suiteBlock(t)
	b.Files[ProducersFile] = []byte("producers: 3\n")
	if got := codesOf(outputsCheck(t.Context(), nil, b)); !slices.Equal(got, []refusal.Code{refusal.ContractInvalid}) {
		t.Fatalf("%v", got)
	}
}

// TestLabelsContract: the labels and annotation every object Pacto writes
// carries.
func TestLabelsContract(t *testing.T) {
	b := Block{Ref: Ref{Repo: "reg.io/acme/pg", Digest: "sha256:d"}, Name: "pg", Version: "1.2.0"}
	got := Labels(b, "orders", "production")
	want := map[string]string{"app.kubernetes.io/managed-by": "pacto", "pacto.trianalab.io/block": "pg", "pacto.trianalab.io/block-version": "1.2.0",
		"pacto.trianalab.io/service": "orders", "pacto.trianalab.io/environment": "production"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %q", k, got[k])
		}
	}
	if a := Annotations(b); len(a) != 1 || a["pacto.trianalab.io/source"] != "reg.io/acme/pg@sha256:d" {
		t.Fatalf("%v", a)
	}
}

// object is a labelled object as unstructured JSON.
func object(labels map[string]string) Object {
	l := map[string]any{}
	for k, v := range labels {
		l[k] = v
	}
	return Object{"kind": "Database", "metadata": map[string]any{"namespace": "shop", "name": "orders-db", "labels": l}}
}

// TestCheckLabelsLegacyAccepted: the legacy managed-by value passes until
// the next major.
func TestCheckLabelsLegacyAccepted(t *testing.T) {
	want := Labels(Block{Name: "pg", Version: "1.0.0"}, "orders", "production")
	legacy := Labels(Block{Name: "pg", Version: "1.0.0"}, "orders", "production")
	legacy[LabelManagedBy] = "pacto-operator"
	if got := CheckLabels([]Object{object(want), object(legacy)}, want); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

// TestCheckLabelsMissingKey: a missing label, another value or a value
// that could not be written is ObjectNotLabeled at the object, naming the
// key.
func TestCheckLabelsMissingKey(t *testing.T) {
	want := Labels(Block{Name: "pg", Version: "1.0.0"}, "orders", "production")
	have := Labels(Block{Name: "pg"}, "orders", "staging")
	delete(have, LabelBlock)
	got := CheckLabels([]Object{object(have)}, want)
	if len(got) != 3 || got[0].Path != "Database/shop/orders-db" || got[0].Code != refusal.ObjectNotLabeled ||
		!strings.Contains(got[0].Message, LabelBlock) || !strings.Contains(got[1].Message, LabelBlockVersion) || !strings.Contains(got[2].Message, LabelEnvironment) {
		t.Fatalf("%+v", got)
	}
	if got := CheckLabels([]Object{object(want)}, Labels(Block{Name: "pg"}, "orders", "production")); len(got) != 1 {
		t.Fatalf("an empty wanted value passed: %+v", got)
	}
}

// TestEnvironmentOfferingNameIsItsOffering: an environment offering is
// published as the offering it is, so the offering's repository is its own.
func TestEnvironmentOfferingNameIsItsOffering(t *testing.T) {
	repo := repoOf(KindEnvironmentOffering, "reg.io/acme", "pg")
	reg := (&fakeRegistry{}).add(Block{Ref: pinned(repo), Kind: KindOffering, Name: "pg"})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindEnvironmentOffering: &fakePlanner{files: observed}}, Registry: reg})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindEnvironmentOffering, Name: "pg", Registry: "reg.io/acme", Start: &Start{Inferred: &Ref{Repo: "reg.io/acme/contrib"}}})
	if codeOf(err) == refusal.NameTaken {
		t.Fatal(err)
	}
}

// TestRequirementCostStaysNoneForScalarNone: cost: none reads as CostNone
// on every requirement, so the sandbox rule keeps its meaning, and a priced
// class with money in it reads as a cost.
func TestRequirementCostStaysNoneForScalarNone(t *testing.T) {
	reqs, err := ReadProducers([]byte("producers: {dev: r@sha256:d}\ncost: none\n"))
	if err != nil || reqs[0].Cost != CostNone {
		t.Fatalf("%v %+v", err, reqs)
	}
	reqs, err = ReadProducers([]byte("producers: {dev: r@sha256:d}\ncost: {classes: {default: {monthly: 5, currency: USD}}}\n"))
	if err != nil || reqs[0].Cost != "" {
		t.Fatalf("%v %+v", err, reqs)
	}
}

// TestFreshStartRefusesHeldName (#706 B9): a start that writes a new block's
// first draft from nothing the registry holds (scratch, a wrap, a golden
// path) never lands on a repository that already holds a block,
// of its own kind and name included: a create is never the next version of
// someone's block. Every kind's fresh start is refused NameTaken on a
// repository that holds the block, never on an empty one, for generated
// names (the name is read before the draft, so no kind is skipped). A start the kind's row lists is the start tried.
func TestFreshStartRefusesHeldName(t *testing.T) {
	starts := map[string]*Start{
		"scratch": {Scratch: &Scratch{}}, "wrap": {Wrap: &WrapSource{Kind: "objects"}}, "golden-path": {GoldenPath: &Ref{Repo: "reg.io/acme/gp", Digest: "sha256:gp"}},
	}
	tried := 0
	for i, spec := range Kinds() {
		for _, sn := range spec.Starts {
			start, fresh := starts[sn]
			if !fresh {
				continue
			}
			name := fmt.Sprintf("n%d-%s", i, sn)
			plan := func(reg Resolver) error {
				k := NewKernel(Options{Planners: map[Kind]Planner{spec.Kind: &fakePlanner{files: observed}}, Registry: reg})
				_, err := k.PlanChange(t.Context(), Change{Kind: spec.Kind, Name: name, Registry: "reg.io/acme", Start: start})
				return err
			}
			if err := plan(&fakeRegistry{}); codeOf(err) == refusal.NameTaken { // another refusal is the fake draft's, read before no name
				t.Fatalf("%s %s: an empty repository refused the name", spec.Kind, sn)
			}
			held := spec.Kind
			if held == KindEnvironmentOffering {
				held = KindOffering
			}
			reg := (&fakeRegistry{}).add(Block{Ref: pinned(repoOf(spec.Kind, "reg.io/acme", name)), Kind: held, Name: name})
			if err := plan(reg); codeOf(err) != refusal.NameTaken {
				t.Fatalf("%s %s on a held name: %v", spec.Kind, sn, err)
			}
			tried++
		}
	}
	if tried == 0 {
		t.Fatal("no kind took a fresh start")
	}
}
