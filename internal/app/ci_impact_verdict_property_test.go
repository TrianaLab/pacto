package app

import (
	"cmp"
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// verdictCase is one generated change: how the provider changes, whether
// its new revision declares a version, and its consumers.
type verdictCase struct {
	change    string // drop (BREAKING), add (adds an interface) or summary
	declared  bool
	consumers []verdictConsumer
}

// verdictConsumer is one generated consumer of payments.
type verdictConsumer struct {
	name, rng, owner string
	running          bool
}

func (c verdictCase) String() string {
	type plain verdictCase // no String method, so %+v prints the fields
	return fmt.Sprintf("%+v", plain(c))
}

// genVerdictCase draws one case from r.
func genVerdictCase(r *rand.Rand) verdictCase {
	c := verdictCase{change: []string{"drop", "add", "summary"}[r.Intn(3)], declared: r.Intn(2) == 0}
	for i := range r.Intn(5) {
		v := verdictConsumer{name: fmt.Sprintf("c%d", i), rng: []string{"^1.0.0", ">=1.0.0"}[r.Intn(2)], running: r.Intn(2) == 0}
		if r.Intn(2) == 0 {
			v.owner = fmt.Sprintf("team-%d", i)
		}
		c.consumers = append(c.consumers, v)
	}
	return c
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
	for i := range cases {
		c := genVerdictCase(r)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			sameVerdict(t, c)
		})
	}
}

func sameVerdict(t *testing.T, c verdictCase) {
	t.Helper()
	cur := contract.Current()
	e := newCIRepo(t)
	head := "pactoVersion: \"" + cur + "\"\n"
	e.svc.BundleStore = oci.NewClient(anonymous, oci.WithInsecureRegistries(e.host))
	e.write(t, map[string]string{"payments/pacto.yaml": head + "service: {name: payments, version: 1.0.0}\n" + interfaceYAML, "payments/openapi.yaml": openAPIFile})
	e.publish(t, "payments", "acme/payments", "1.0.0", nil)
	version, body := "", interfaceYAML
	switch c.change {
	case "drop":
		version, body = "2.0.0", ""
		if err := os.Remove(filepath.Join(e.root, "payments/openapi.yaml")); err != nil {
			t.Fatal(err)
		}
	case "add":
		version, body = "1.1.0", interfaceYAML+"  - name: admin\n    type: openapi\n    ref: openapi.yaml\n"
	case "summary":
		version = "1.0.1"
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
		owner := ""
		if k.owner != "" {
			owner = ", owner: {team: " + k.owner + "}"
		}
		e.write(t, map[string]string{k.name + "/pacto.yaml": head + "service: {name: " + k.name + ", version: 1.0.0" + owner + "}\ndependencies:\n" +
			"  - ref: ../payments\n    compatibility: \"" + k.rng + "\"\n"})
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
}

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
