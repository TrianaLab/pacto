package app

import (
	"cmp"
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// verdictCase is one generated change: how the provider changes, whether
// its new revision declares a version, and its consumers.
type verdictCase struct {
	change    string // drop (BREAKING), add (adds an interface), summary or guarantee (stops offering idempotent)
	declared  bool
	consumers []verdictConsumer
}

// verdictConsumer is one generated consumer of payments: declared by ref
// with a range, by name with no range (unknown), or inferred only (its
// catalog file names payments); requiring the interface's idempotent
// guarantee or not.
type verdictConsumer struct {
	name, kind, rng, owner string
	requires, running      bool
}

func (c verdictCase) String() string {
	type plain verdictCase // no String method, so %+v prints the fields
	return fmt.Sprintf("%+v", plain(c))
}

// genVerdictCase draws one case from r.
func genVerdictCase(r *rand.Rand) verdictCase {
	c := verdictCase{change: []string{"drop", "add", "summary", "guarantee"}[r.Intn(4)], declared: r.Intn(2) == 0}
	for i := range r.Intn(5) {
		v := verdictConsumer{name: fmt.Sprintf("c%d", i), kind: []string{"ref", "ref", "name", "inferred"}[r.Intn(4)], running: r.Intn(2) == 0}
		if v.kind == "ref" {
			v.rng = []string{"^1.0.0", ">=1.0.0", "^2.0.0"}[r.Intn(3)]
		}
		v.requires = v.kind != "inferred" && r.Intn(2) == 0
		if r.Intn(2) == 0 {
			v.owner = fmt.Sprintf("team-%d", i)
		}
		c.consumers = append(c.consumers, v)
	}
	return c
}

// files are k's pacto.yaml below head, naming payments under host, and
// the catalog file discovery infers its dependency from when it is
// inferred only.
func (k verdictConsumer) files(head, host string) map[string]string {
	owner := ""
	if k.owner != "" {
		owner = ", owner: {team: " + k.owner + "}"
	}
	doc := head + "service: {name: " + k.name + ", version: 1.0.0" + owner + "}\n"
	dep := ""
	switch k.kind {
	case "ref":
		dep = "  - name: payments\n    ref: oci://" + host + "/acme/payments\n    compatibility: \"" + k.rng + "\"\n"
	case "name":
		dep = "  - name: payments\n"
	case "inferred":
		return map[string]string{k.name + "/pacto.yaml": doc, k.name + "/catalog-info.yaml": "apiVersion: backstage.io/v1alpha1\nkind: Component\n" +
			"metadata: {name: " + k.name + "}\nspec: {dependsOn: [component:payments]}\n"}
	}
	if k.requires {
		dep += "    requires: [{interface: api, idempotent: true}]\n"
	}
	return map[string]string{k.name + "/pacto.yaml": doc + "dependencies:\n" + dep}
}

// TestCIAndImpactSameVerdict: pacto ci and pacto impact judge one change the
// same way. Over generated changes and consumers (a fixed seed, so a failure
// replays), the plan row's gate, version and per-consumer verdicts equal the
// impact answer's over the same folders and target state: one gate
// (impact.Result.gate, D1 included), one version rule (diff.Next) and one
// verdict (impact.AffectedConsumer.Verdict).
func TestCIAndImpactSameVerdict(t *testing.T) {
	t.Parallel()
	const cases = 200
	r := rand.New(rand.NewSource(706)) //nolint:gosec // a fixed seed replays a failure
	var mu sync.Mutex
	seen := map[string]bool{}
	// The generator reaches every outcome the verdict has, so no copy of it
	// passes by agreeing on the easy ones: breaks by range and by an unmet
	// guarantee, compatible, unknown, and an inferred consumer.
	t.Cleanup(func() {
		for _, o := range []string{"breaks range", "breaks unmet", impact.VerdictCompatible, impact.VerdictUnknown, string(impact.ConfidenceInferred)} {
			if !seen[o] {
				t.Errorf("no generated case reached %q: the generator no longer covers the verdict", o)
			}
		}
	})
	for i := range cases {
		c := genVerdictCase(r)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for _, o := range sameVerdict(t, c) {
				mu.Lock()
				seen[o] = true
				mu.Unlock()
			}
		})
	}
}

// sameVerdict checks one case and returns the outcomes its impact answer
// reached (see TestCIAndImpactSameVerdict).
func sameVerdict(t *testing.T, c verdictCase) []string {
	t.Helper()
	cur := contract.Current()
	e := newCIRepo(t)
	head := "pactoVersion: \"" + cur + "\"\n"
	e.svc.BundleStore = oci.NewClient(anonymous, oci.WithInsecureRegistries(e.host))
	e.write(t, map[string]string{"payments/pacto.yaml": head + "service: {name: payments, version: 1.0.0}\n" + idempotentYAML, "payments/openapi.yaml": openAPIFile})
	e.publish(t, "payments", "acme/payments", "1.0.0", nil)
	version, body := "", idempotentYAML
	switch c.change {
	case "drop":
		version, body = "2.0.0", ""
		if err := os.Remove(filepath.Join(e.root, "payments/openapi.yaml")); err != nil {
			t.Fatal(err)
		}
	case "add":
		version, body = "1.1.0", idempotentYAML+"  - name: admin\n    type: openapi\n    ref: openapi.yaml\n"
	case "summary":
		version = "1.0.1"
	case "guarantee":
		version, body = "2.0.0", interfaceYAML
	}
	svc := "service: {name: payments"
	if c.declared {
		svc += ", version: " + version
	}
	if c.change == "summary" {
		svc += ", summary: Takes payments"
	}
	e.write(t, map[string]string{"payments/pacto.yaml": head + svc + "}\n" + body})
	var running []string
	for _, k := range c.consumers {
		e.write(t, k.files(head, e.host))
		if k.running {
			running = append(running, k.name)
		}
	}
	state := targets(t, append(running, "unrelated")...)
	p, results := e.planWith(t, FleetOptions{TargetStateFiles: []string{state}})
	row := row(t, p, "payments")
	res, err := e.svc.Impact(context.Background(), ImpactOptions{OldPath: "oci://" + e.host + "/acme/payments:1.0.0", NewPath: filepath.Join(e.root, "payments"),
		Fleet: FleetOptions{LocalRoots: []string{e.root}, TargetStateFiles: []string{state}}})
	if err != nil {
		t.Fatalf("%s: %v", c, err)
	}
	// pacto ci holds a clear row to more (a consumer source that answered,
	// a complete answer), so it may read stricter, never clearer, and the
	// two agree on what blocks.
	if (row.Impact.Gate == impact.GateBlocked) != (res.Gate == impact.GateBlocked) || ciGateRank[row.Impact.Gate] < ciGateRank[res.Gate] {
		t.Errorf("%s: row gate %s (%s), impact gate %s (%s); ci's own answer %s", c, row.Impact.Gate, row.Impact.Text, res.Gate, res.GateReason, results["payments"].GateReason)
	}
	if own := results["payments"]; row.Next != res.NewVersion || row.Derived != res.NewVersionDerived || row.Derived == c.declared ||
		own.NewVersion != row.Next || own.NewVersionDerived != row.Derived {
		t.Errorf("%s: row version %s (derived %v), impact %s (derived %v)", c, row.Next, row.Derived, res.NewVersion, res.NewVersionDerived)
	}
	if got, want := rowVerdicts(row), impactVerdicts(res); !slices.Equal(got, want) {
		t.Errorf("%s: row consumers %q, impact consumers %q; impact limitations %+v", c, got, want, res.Limitations)
	}
	var out []string
	for _, k := range res.Consumers {
		out = append(out, k.Verdict(), string(k.Confidence))
		if k.RangeExcludes() {
			out = append(out, "breaks range")
		}
		if len(k.Unmet) > 0 {
			out = append(out, "breaks unmet")
		}
	}
	return out
}

// idempotentYAML is interfaceYAML offering the idempotent guarantee.
const idempotentYAML = interfaceYAML + "    guarantees: {idempotent: true}\n"

// rowVerdicts are a row's consumers as sorted "service owner verdict".
func rowVerdicts(r ci.Row) []string {
	var out []string
	for _, c := range r.Consumers {
		out = append(out, c.Service+" "+c.Owner+" "+c.Verdict)
	}
	slices.Sort(out)
	return out
}

// impactVerdicts are an answer's consumers as sorted "service owner
// verdict", one per service with its worst verdict.
func impactVerdicts(res *impact.Result) []string {
	worst := map[string]string{}
	owner := map[string]string{}
	for _, c := range res.Consumers {
		if w, ok := worst[c.Service]; !ok || verdictRank[c.Verdict()] < verdictRank[w] {
			worst[c.Service] = c.Verdict()
		}
		owner[c.Service] = cmp.Or(owner[c.Service], c.Owner)
	}
	var out []string
	for s, v := range worst {
		out = append(out, s+" "+owner[s]+" "+v)
	}
	slices.Sort(out)
	return out
}

// ciGateRank orders the gates clearest first.
var ciGateRank = map[string]int{impact.GateClear: 0, impact.GateUnverified: 1, impact.GateBlocked: 2}

// noteSays is what each note says.
func noteSays(ns []ci.Note) []string {
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		out = append(out, n.Says)
	}
	return out
}
