package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// adapterRefsEnv is a registry holding the cache interface at 1.1.1 and
// 1.2.0 under interfaces/ and its valkey adapter at 1.1.0 under
// adapters/cache/valkey, implementing 1.1.1 by digest, both listed in the
// organization index as the seed registry lists them.
func adapterRefsEnv(t *testing.T) (e *revisionEnv, iface, adapter, newest string) {
	t.Helper()
	e = newRevisionEnv(t)
	iface, adapter = e.registry+"/interfaces/cache", e.registry+"/adapters/cache/valkey"
	files := dirFiles(t, starterDir("interfaces/cache"))
	d1 := e.pushFiles(t, iface, "1.1.1", files, e.vendor)
	files[DefaultContractPath], _ = producer.SetYAML(files[DefaultContractPath], []string{"service", "version"}, "1.2.0")
	d2 := e.pushFiles(t, iface, "1.2.0", files, e.vendor)
	af := dirFiles(t, starterDir("adapters/cache/valkey"))
	af[DefaultContractPath], _ = producer.SetYAML(af[DefaultContractPath], []string{"service", "implements", "ref"}, "oci://"+iface+":1.1.1@"+d1)
	af[DefaultContractPath], _ = producer.SetYAML(af[DefaultContractPath], []string{"service", "version"}, "1.1.0")
	da := e.pushFiles(t, adapter, "1.1.0", af, e.vendor)
	key := strings.Join(indexCandidates("", e.registry+"/_"), " ")
	e.svc.indexListings.reads = map[string]*indexRead{key: {at: time.Now(), entries: []orgindex.Entry{
		{Name: "cache", Bundle: iface + "@" + d2}, {Name: "cache-valkey", Bundle: adapter + "@" + da}}}}
	return e, iface, adapter, "oci://" + iface + ":1.2.0@" + d2
}

// TestAdapterImplementsPlanResolvesAsTestDoes (unified audit R13-15,
// RC95): an adapter's implements edit is resolved at plan as block test
// resolves it. A bogus ref is refused BlockRefNotPinned with the same plan
// pinned to the newest interface revision as its next step, on the CLI and
// over MCP; another interface is ArgumentInvalid; a version the interface
// does not hold is NotPublished; a version it holds is pinned to its
// digest, and the test of that plan reads the adapter where the index lists
// it, graded against 1.1.0, never a first version.
func TestAdapterImplementsPlanResolvesAsTestDoes(t *testing.T) {
	e, iface, adapter, newest := adapterRefsEnv(t)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	plan := func(ref string) (block.Plan, error) {
		return k.PlanChange(ctx, block.Change{Kind: block.KindAdapter, Name: "cache-valkey", Registry: e.registry, Edit: &block.Edit{Set: map[string]any{"implements": ref}}})
	}
	_, err := plan("bogus")
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.BlockRefNotPinned || r.Path != "edit.implements" || !strings.Contains(r.CLI, newest) || !strings.Contains(r.MCP, newest) || r.CLI == "" {
		t.Fatalf("bogus: %#v", r)
	}
	if _, err := plan("oci://" + e.registry + "/interfaces/other:1.0.0@sha256:" + strings.Repeat("0", 64)); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("another interface: %v", err)
	}
	if _, err := plan("oci://" + iface + ":9.0.0"); !isRefusal(err, refusal.NotPublished) {
		t.Fatalf("an unpublished version: %v", err)
	}
	if _, err := plan("oci://" + iface + ":1.2.0@sha256:" + strings.Repeat("0", 64)); err == nil {
		t.Fatal("an unpublished digest planned clean")
	}
	p, err := plan("oci://" + iface + ":1.2.0")
	if err != nil || !strings.Contains(string(p.Declarations), newest) || p.BaseDigest == "" {
		t.Fatalf("a version of the interface: %v %s base %q", err, p.Declarations, p.BaseDigest)
	}
	checkAdapterTestReport(t, k.TestPlan(ctx, p, block.TestOptions{}), adapter)
}

// checkAdapterTestReport checks the test of an adapter plan reads the adapter where the index lists it, never calls it a
// first version and passes its composition.
func checkAdapterTestReport(t *testing.T, rep block.Report, adapter string) {
	t.Helper()
	if rep.Ref.Repo != adapter {
		t.Fatalf("the test reads %s, want %s", rep.Ref.Repo, adapter)
	}
	for _, c := range rep.Checks {
		if (c.Check == 7 || c.Check == 13) && strings.Contains(c.Why, "first version") {
			t.Fatalf("check %d calls it a first version: %s", c.Check, c.Why)
		}
		if c.Check == 8 && c.Verdict != block.VerdictPassed {
			t.Fatalf("composition: %+v", c)
		}
	}
}

// TestAdaptersMustFollowNamesARealRef (unified audit R13-15): the note an
// interface core edit carries names the adapter plan with the interface
// version the edit publishes, oci://<interface>:<version>, which the
// adapter plan pins once it is published; never a placeholder.
func TestAdaptersMustFollowNamesARealRef(t *testing.T) {
	e, iface, _, _ := adapterRefsEnv(t)
	ctx := e.ctx(t, nil)
	p, err := e.svc.BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindInterface, Name: "cache", Registry: e.registry, Edit: &block.Edit{Set: map[string]any{
		"core.properties.maxClients": map[string]any{"type": "integer", "minimum": 1, "default": 100, "x-pacto-tier": "tunable"}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range p.Notes {
		if n.Code == refusal.AdaptersMustFollow {
			if refusal.IsPlaceholder(n.Command) || strings.Contains(n.Command, "<") || !strings.Contains(n.Command, "implements=oci://"+iface+":1.3.0") {
				t.Fatalf("the note's command: %s", n.Command)
			}
			return
		}
	}
	t.Fatalf("no AdaptersMustFollow note: %+v", p.Notes)
}

// TestAdaptersMustFollowRunsOncePublished (unified audit R16-13): once
// the interface plan that carries ADAPTERS_MUST_FOLLOW is published with
// a signing key, the note's run line plans the adapter it names with no
// refusal, implements pinned to the digest the publish wrote: the version
// the run line names resolves through the registry, as the offering kind
// that binds the adapter next requires.
func TestAdaptersMustFollowRunsOncePublished(t *testing.T) {
	e, iface, _, _ := adapterRefsEnv(t)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindInterface, Name: "cache", Registry: e.registry, Edit: &block.Edit{Set: map[string]any{
		"core.properties.maxClients": map[string]any{"type": "integer", "minimum": 1, "default": 100, "x-pacto-tier": "tunable"}}}})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(p.Notes, func(n block.Note) bool { return n.Code == refusal.AdaptersMustFollow })
	if i < 0 {
		t.Fatalf("no AdaptersMustFollow note: %+v", p.Notes)
	}
	line := p.Notes[i].Command
	published, err := k.Publish(ctx, p, block.Approval{})
	if err != nil || published.Repo != iface || !strings.HasPrefix(published.Digest, "sha256:") {
		t.Fatalf("publishing the interface: %+v %v", published, err)
	}
	args := strings.Fields(line)
	if len(args) != 8 || strings.Join(args[:3], " ") != "pacto block plan" || args[4] != "--set" || args[6] != "--registry" {
		t.Fatalf("the run line is no adapter plan: %s", line)
	}
	implements, ok := strings.CutPrefix(args[5], "implements=")
	if !ok {
		t.Fatalf("the run line sets no implements: %s", line)
	}
	kind, name, _ := strings.Cut(args[3], "/")
	adapter, err := k.PlanChange(ctx, block.Change{Kind: block.Kind(kind), Name: name, Registry: args[7], Edit: &block.Edit{Set: map[string]any{"implements": implements}}})
	pinned := "oci://" + iface + ":" + published.Version + "@" + published.Digest
	if err != nil || !strings.Contains(string(adapter.Declarations), pinned) {
		t.Fatalf("the run line %q once %s is published: %v\n%s", line, pinned, err, adapter.Declarations)
	}
}
