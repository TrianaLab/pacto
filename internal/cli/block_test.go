package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// fakePlanner records the changes it plans and publishes.
type fakePlanner struct {
	planned, published *block.Change
	approval           *block.Approval
	refuse             error
	// keyOnly drafts every write, as a key or an ambient token signs it.
	keyOnly bool
	// needsPerson plans every change as one only a person publishes.
	needsPerson bool
}

func (f fakePlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	*f.planned = c
	var files map[string][]byte
	if c.Kind == block.KindOffering { // an inferred offering names the producer its detection observed
		files = map[string][]byte{block.ProducersFile: []byte("observed: {name: " + c.Name + ", detection: k8s:db/" + c.Name + "}\n")}
	}
	p := block.Plan{Name: c.Name, Declarations: []byte("service:\n  name: " + c.Name + "\n"), Files: files, IntentDigest: "sha256:i"}
	if f.needsPerson {
		p.NeedsPerson = []refusal.Code{refusal.BindingNeedsPerson}
	}
	return p, f.refuse
}

func (f fakePlanner) Publish(_ context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	*f.published, *f.approval = p.Change, a
	if a.Agent || f.keyOnly { // an agent's write, or a key's, is a draft, as the engine tags it
		return block.Ref{Repo: "r/acme/" + p.Change.Name, Version: "draft-1", Digest: "sha256:d"}, nil
	}
	return block.Ref{Repo: "r/acme/" + p.Change.Name, Version: "1.0.0", Digest: "sha256:d"}, nil
}

// fakeRegistry holds one offering at r/acme/offerings/pg:1.0.0@sha256:pg.
type fakeRegistry struct{}

var fakeOffering = block.Block{Ref: block.Ref{Repo: "r/acme/offerings/pg", Version: "1.0.0", Digest: "sha256:pg"}, Kind: block.KindOffering, Name: "pg", Version: "1.0.0",
	Params: map[string]any{"type": "object", "additionalProperties": false, "required": []any{"storageGi"}, "properties": map[string]any{
		"storageGi": map[string]any{"type": "integer", "minimum": 10.0, "maximum": 100.0, "default": 20.0, "deprecated": true, "description": "Disk in GiB."},
		"tier":      map[string]any{"type": "string", "enum": []any{"gold"}}}},
	Produces: []block.Output{{Kind: "interface", Name: "sql"}}, Requires: []block.Requirement{{Kind: "external", Name: "dns", Readiness: "dns-ready", Provider: "aws"}},
	Provenance: block.Provenance{Signer: "ana@acme.com"},
	Files: map[string][]byte{"docs/setup/aws.md": []byte("# Set up DNS on AWS\n"), "docs/setup/agent-prompt.md": []byte("Set up DNS.\n"),
		block.ProducersFile: []byte("producers: {staging: \"reg.io/producers/pg:1.0.0@sha256:a\"}\n")}}

func (fakeRegistry) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	if r.Repo != fakeOffering.Ref.Repo {
		return block.Block{}, errors.New("not found")
	}
	return fakeOffering, nil
}

func (fakeRegistry) List(_ context.Context, q block.ListQuery) (block.ListPage, error) {
	if q.Cursor != "" && q.Registry == "" {
		return block.ListPage{}, nil
	}
	if q.Cursor == "more" { // a page that matched nothing, with more to read
		return block.ListPage{Next: "100"}, nil
	}
	if q.Cursor != "" { // the last page, read in part
		return block.ListPage{Partial: "the index was partial"}, nil
	}
	return block.ListPage{Blocks: []block.Block{fakeOffering}, Next: "1", Partial: "the index was partial: " + q.Registry}, nil
}

func (fakeRegistry) Head(context.Context, string) (string, error)           { return "", nil }
func (fakeRegistry) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }

// blockWorld is a pacto block run against a fake kernel.
type blockWorld struct {
	planned, published block.Change
	approval           block.Approval
	refuse             error
	sandbox            block.Sandbox
	inventory          block.Inventory
	// dyn, when set, is the cluster the delivery client reaches.
	dyn dynamic.Interface
	// keyOnly signs as a key does: every write is a draft.
	keyOnly bool
	// needsPerson plans every change as one only a person publishes.
	needsPerson bool
}

func (w *blockWorld) deps() deps {
	d := defaultDeps()
	if w.dyn != nil {
		d.newDynamic = func() (dynamic.Interface, error) { return w.dyn, nil }
	}
	d.blockKernel = func(*app.Service) *block.Kernel {
		p := fakePlanner{planned: &w.planned, published: &w.published, approval: &w.approval, refuse: w.refuse, keyOnly: w.keyOnly, needsPerson: w.needsPerson}
		return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: p, block.KindOffering: p, block.KindGoldenPath: p,
			block.KindSettings: p, block.KindPolicy: p, block.KindAgentAccess: p, block.KindLadder: p},
			Registry: fakeRegistry{}, Sandbox: w.sandbox, Inventory: w.inventory, Facts: func(context.Context) block.Facts {
				return block.Facts{Read: true, Trust: &block.Trust{Signers: []string{"ana@acme.com"}}}
			}})
	}
	d.blockSchema = func(svc *app.Service, ctx context.Context, ref, path, cursor string, limit int) (block.SchemaDetail, error) {
		page, err := d.blockKernel(svc).Schema(ctx, block.ParseRef(ref), path, block.Page{Cursor: cursor, Limit: limit})
		return block.SchemaDetail{Fields: page.Fields, Next: page.Next, AsOf: "2026-11-28T00:00:00Z", Completeness: "complete", Partial: page.Partial}, err
	}
	return d
}

func (w *blockWorld) run(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	return runRoot(t, w.deps(), nil, append([]string{"block"}, args...)...)
}

func writeFile(t *testing.T, name, data string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBlockHelpListsTheFamily(t *testing.T) {
	var names []string
	for _, c := range newBlockCommand(nil, viper.New(), defaultDeps()).Commands() {
		names = append(names, c.Name())
	}
	if strings.Join(names, " ") != "check drafts get list plan preview publish starter test" {
		t.Fatal(names)
	}
}

func TestBlockCLIGrammar(t *testing.T) {
	noKube(t)
	wrap := writeFile(t, "wrap.yaml", "kind: helm\nname: redis\nvalues: {replicas: 2}\nchoices: [{path: replicas, tier: tunable}]\n")
	for _, c := range []struct {
		start string
		want  string
	}{
		{"scratch:./pg", "scratch"}, {"workload:billing/invoices", "workload"}, {"inferred:r/acme/x:1@sha256:a", "inferred"},
		{"golden-path:r/acme/paths/http:1.0.0", "golden-path"}, {"external:stripe", "external"}, {"catalog:r/c:1", "catalog"},
		{"import:r/i:1", "import"}, {"wrap:" + wrap, "wrap"},
		{"upgrade-origin:oci://r/x:2.0.0@sha256:o", "upgrade-origin"}, {"revision:sha256:v", "revision"},
	} {
		start, err := parseBlockStart(c.start, "payments", "")
		if err != nil || start.Name() != c.want {
			t.Errorf("%s: %v %+v", c.start, err, start)
		}
	}
	if s, _ := parseBlockStart("wrap:"+wrap, "", ""); s.Wrap.Name != "redis" || s.Wrap.Values["replicas"] != float64(2) || s.Wrap.Choices[0].Tier != "tunable" {
		t.Fatalf("%+v", s.Wrap)
	}
	if s, _ := parseBlockStart("external:stripe", "payments", ""); s.External.Offering != "payments" {
		t.Fatalf("%+v", s.External)
	}
	if s, err := parseBlockStart("", "", ""); s != nil || err != nil {
		t.Fatal(s, err)
	}
	badYAML, notWrap := writeFile(t, "bad.yaml", "a: [\n"), writeFile(t, "list.yaml", "[1]\n")
	for _, bad := range []string{"nope:x", "wrap:" + filepath.Join(t.TempDir(), "missing.yaml"), "wrap:" + badYAML, "wrap:" + notWrap} {
		if _, err := parseBlockStart(bad, "", ""); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestBlockCLIFlags(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	if _, _, err := w.run(t, "plan", "offering/pg", "--start", "inferred:r/x:1", "--param", "a=b"); err == nil || !strings.Contains(err.Error(), "unknown flag: --param") {
		t.Fatal(err)
	}
	vals := writeFile(t, "v.yaml", "pg: {storageGi: 40}\n")
	for _, args := range [][]string{
		{"--start", "golden-path:r/p:1@sha256:p", "--values", vals, "--values-json", `{}`},
		{"--start", "golden-path:r/p:1@sha256:p", "--values-json", `[`},
		{"--start", "golden-path:r/p:1@sha256:p", "--values", filepath.Join(t.TempDir(), "missing.yaml")},
		{"--start", "golden-path:r/p:1@sha256:p", "--environment-values", "prod"},
		{"--start", "golden-path:r/p:1@sha256:p", "--environment-values", "prod=" + filepath.Join(t.TempDir(), "missing.yaml")},
		{"--start", "inferred:r/x:1", "--values-json", `{"a":1}`},
		{"--start", "nope:x"},
		{"--action", "rename"},
	} {
		if _, _, err := w.run(t, append([]string{"plan", "golden-path/invoices"}, args...)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: %v", args, err)
		}
	}
	missing := filepath.Join(t.TempDir(), "missing.json")
	if _, _, err := w.run(t, "plan", "offering/pg", "--start", "import:r/p:1@sha256:p", "--overlay", missing); !isCode(err, refusal.ArgumentInvalid) ||
		!strings.Contains(err.Error(), "--overlay") || !strings.Contains(err.Error(), missing) {
		t.Errorf("unreadable --overlay: %v", err)
	}
}

func TestBlockCLIValues(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	vals := writeFile(t, "v.yaml", "pg: {storageGi: 40}\n")
	prod := writeFile(t, "prod.yaml", "pg: {storageGi: 60}\n")
	if _, _, err := w.run(t, "plan", "golden-path/invoices", "--start", "golden-path:r/p:1@sha256:p", "--values", vals, "--environment-values", "prod="+prod,
		"--registry", "r/acme", "--owner", "billing"); err != nil {
		t.Fatal(err)
	}
	e := w.planned.Edit
	if w.planned.Name != "invoices" || w.planned.Owner != "billing" || w.planned.Registry != "r/acme" || e.Values["pg"].(map[string]any)["storageGi"] != float64(40) ||
		e.Environments["prod"]["pg"].(map[string]any)["storageGi"] != float64(60) {
		t.Fatalf("%+v %+v", w.planned, e)
	}
	if _, _, err := w.run(t, "plan", "golden-path/invoices", "--start", "golden-path:r/p:1@sha256:p", "--values-json", `{"pg":{"storageGi":41}}`); err != nil ||
		w.planned.Edit.Values["pg"].(map[string]any)["storageGi"] != float64(41) {
		t.Fatal(err, w.planned.Edit)
	}
}

// TestBlockCLIWholeDocumentValues: settings, policy, agent access and the ladder plan the values as their whole
// document, with no block or start; a service's values still fill a named block.
func TestBlockCLIWholeDocumentValues(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	for _, kind := range []string{"settings", "policy", "agent-access", "ladder"} {
		if _, _, err := w.run(t, "plan", kind, "--values-json", `{"replicaCount":2}`); err != nil || w.planned.Edit.Values["replicaCount"] != float64(2) {
			t.Fatalf("%s: %v %+v", kind, err, w.planned.Edit)
		}
	}
	if _, _, err := w.run(t, "plan", "service/stripe", "--start", "external:stripe", "--values-json", `{"a":1}`); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

func isCode(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}

// planNamesPreviewAndJSON: a service plan also names the preview (cold test
// r11, lane agent), and -o json answers the plan document.
func planNamesPreviewAndJSON(t *testing.T, w *blockWorld) {
	t.Helper()
	if out, _, err := w.run(t, "plan", "service/pg", "--start", "scratch"); err != nil || !strings.HasSuffix(out, "or try it first in a temporary environment: run pacto block preview --plan plan.json --values '"+block.PreviewValuesJSON+"'\n  an agent runs pacto block preview --draft --on-behalf-of <person> --sign-key <agent key> --plan plan.json --values '"+block.PreviewValuesJSON+"'\n") {
		t.Fatalf("%v %q", err, out)
	}
	out, _, err := w.run(t, "plan", "offering/pg", "--start", "inferred:r/x:1", "-o", "json")
	var v app.BlockPlanDoc
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || v.Declarations != "service:\n  name: pg\n" || v.IntentDigest != "sha256:i" || v.Change.Start.Inferred == nil {
		t.Fatalf("%v %s", err, out)
	}
	// R7-33: the footer says to save the plan with --out plan.json, so --out writes the very document -o json prints
	file := filepath.Join(t.TempDir(), "plan.json")
	if _, _, err := w.run(t, "plan", "offering/pg", "--start", "inferred:r/x:1", "--out", file); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(file)
	var s app.BlockPlanDoc
	if json.Unmarshal(saved, &s) != nil || s.IntentDigest != v.IntentDigest || s.Declarations != v.Declarations {
		t.Fatalf("--out wrote %s", saved)
	}
}

func TestBlockCLIPlanMatchesKernel(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	out, stderr, err := w.run(t, "plan", "offering/pg", "--start", "inferred:r/acme/pacto-inferred/p/services:g1", "--registry", "r/acme/offerings",
		"--version", "1.0.0", "--owner", "team-data", "-o", "yaml")
	if err != nil || out != "service:\n  name: pg\n" || stderr != "intent: sha256:i\n" {
		t.Fatalf("%v %q %q", err, out, stderr)
	}
	if c := w.planned; c.Kind != block.KindOffering || c.Version != "1.0.0" || c.Owner != "team-data" || c.Start.Inferred.Repo != "r/acme/pacto-inferred/p/services" {
		t.Fatalf("%+v", c)
	}
	out, _, err = w.run(t, "plan", "offering/pg", "--start", "inferred:r/x:1")
	if err != nil || out != "plan: offering pg\nservice:\n  name: pg\nintent: sha256:i\nnothing was written: save the plan with --out plan.json (the same arguments), then a person runs pacto block publish --plan plan.json\n  an agent runs pacto block publish --draft --on-behalf-of <person> --sign-key <agent key> --plan plan.json, which writes a draft the person accepts\n" {
		t.Fatalf("%v %q", err, out)
	}
	planNamesPreviewAndJSON(t, w)
}

func TestBlockCLIPlanRefused(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	// A refused plan returns the refusal and names no publish step.
	w.refuse = refusal.New(refusal.OwnerRequired, "--owner", "an owner")
	if out, _, err := w.run(t, "plan", "service/stripe", "--start", "external:stripe"); !isCode(err, refusal.OwnerRequired) || strings.Contains(out, "nothing was written") {
		t.Fatalf("%v %q", err, out)
	}
	if _, stderr, err := w.run(t, "plan", "service/stripe", "--start", "external:stripe", "-o", "yaml"); !isCode(err, refusal.OwnerRequired) || stderr != "" { // a refused plan carries no intent (cold test r13 B2)
		t.Fatalf("%v %q", err, stderr)
	}
}

func TestBlockPlanPrintsWrapFilesAndPerson(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	p := block.Plan{Kind: block.KindOffering, Name: "redis", Declarations: []byte("x\n"), Files: map[string][]byte{"a.json": []byte("{}")},
		NeedsPerson: []refusal.Code{refusal.DestructiveNeedsPerson}, Notes: []block.Note{{Code: refusal.AllowedListUnchecked, Path: "host", Message: "allowed list not read"},
			{Code: refusal.CertificateNeverServed, Path: "web", Message: "never served", Next: "drop it", Command: "pacto block plan x"}},
		Impact:      []block.Affected{{Service: "shop", Why: "moves to postgresql"}},
		RemoveParts: &block.PartRemoval{Heading: "Remove the LGTM stack and the parts only it uses", Configurations: []string{"backups", "grafana-db"}}}
	if err := printBlockPlan(cmd, viper.New(), "text", p, &app.BlockSeen{}, refusal.Next{}, nil); err != nil ||
		!strings.Contains(buf.String(), "needs a person: DestructiveNeedsPerson\nwarning CERTIFICATE_NEVER_SERVED at web: never served\n  next: drop it\n  run: pacto block plan x\n"+
			"note ALLOWED_LIST_UNCHECKED at host: allowed list not read\nreaches: shop: moves to postgresql\n"+
			"proposes: Remove the LGTM stack and the parts only it uses: backups, grafana-db (plan again without them to remove them)\n") {
		t.Fatal(err, buf.String())
	}
	if v := app.BlockPlanView(p, &app.BlockSeen{}); v.Files["a.json"] != "{}" || len(v.Notes) != 2 || len(v.Impact) != 1 || v.RemoveParts != p.RemoveParts {
		t.Fatal(v)
	}
	// A wrap's running secret never reaches the printed change; its source is left as given.
	src := &block.WrapSource{Kind: "helm", Name: "web", Chart: "web", Values: map[string]any{"auth": map[string]any{"password": "hunter2"}, "replicaCount": 2},
		Choices: []block.WrapChoice{{Path: "replicaCount", Tier: "tunable"}}}
	p.Change = block.Change{Start: &block.Start{Wrap: src}}
	if v := app.BlockPlanView(p, &app.BlockSeen{}); strings.Contains(fmt.Sprint(v.Change.Start.Wrap.Values), "hunter2") ||
		v.Change.Start.Wrap.Values["replicaCount"] != float64(2) || src.Values["auth"].(map[string]any)["password"] != "hunter2" {
		t.Fatal(v.Change.Start.Wrap.Values, src.Values)
	}
	buf.Reset()
	if err := printBlockPlan(cmd, viper.New(), "yaml", block.Plan{}, &app.BlockSeen{}, refusal.Next{}, nil); err != nil || buf.String() != "" {
		t.Fatal(err, buf.String())
	}
}

func TestBlockPublish(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	out, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana")
	// with no registry to keep the draft pending under, the plan file is the route and the line says why (cold test r17 C21)
	if err != nil || !strings.HasPrefix(out, "wrote the draft oci://r/acme/pg:draft-1@sha256:d;") || !strings.Contains(out, "pacto block publish --plan plan.json (not kept as a pending draft: ") ||
		w.published.Name != "pg" || !w.approval.Agent || w.approval.OnBehalfOf != "ana" {
		t.Fatalf("%v %q %+v", err, out, w.approval)
	}
	// Without an intent it plans, prints the plan, then publishes it.
	if out, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1"); err != nil ||
		out != "plan: offering pg\nservice:\n  name: pg\nintent: sha256:i\npublished oci://r/acme/pg:1.0.0@sha256:d\n" {
		t.Fatalf("%v %q", err, out)
	}
	w.refuse = refusal.New(refusal.NoRegistry, "registry", "no registry")
	if _, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1"); !isCode(err, refusal.NoRegistry) {
		t.Fatal(err)
	}
	w.refuse = nil
	if _, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--draft", "--from-draft", "draft-1"); err != errDraftAndFromDraft {
		t.Fatal(err)
	}
	if _, _, err := w.run(t, "publish"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

func TestBlockPublishPlanFile(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	plan, _, _ := w.run(t, "plan", "service/stripe", "--start", "external:stripe", "-o", "json")
	file := writeFile(t, "plan.json", plan)
	w.published = block.Change{}
	out, _, err := w.run(t, "publish", "--plan", file, "-o", "json")
	if err != nil || w.published.Start.External.Identity != "stripe" || !strings.Contains(out, `"ref": "oci://r/acme/stripe:1.0.0@sha256:d"`) {
		t.Fatalf("%v %s", err, out)
	}
	if _, _, err := w.run(t, "publish", "--plan", filepath.Join(t.TempDir(), "missing.json")); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	if _, _, err := w.run(t, "publish", "offering/pg", "--start", "nope:x"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	if _, _, err := w.run(t, "plan", "service", "--start", "workload:invoices", "--registry", "r"); err == nil {
		t.Fatal("planned a workload with no cluster")
	}
	// a coded refusal whose next step points a context at a cluster, never retry (unified audit R5-35)
	if _, _, err := w.run(t, "publish", "service", "--start", "workload:invoices", "--registry", "r", "--intent", "sha256:i"); !isCode(err, refusal.ClusterUnreachable) ||
		!strings.Contains(err.Error(), "This plan reads the cluster (planning a workload), and no kubeconfig context reaches one: no kubeconfig") {
		t.Fatal(err)
	} else if r, _ := refusal.As(err); r.CLI != ClusterContextNext {
		t.Fatal(r.CLI)
	}
}

func TestBlockPublishPrintsTheEngineResult(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	res := &app.DeclareResult{Plan: app.DeclarePlan{Service: "invoices", AcceptCLI: "pacto block plan service --start workload:invoices --from-draft draft-1"}, Executed: true, Draft: true,
		Tag: "draft-1", Published: "r/invoices@sha256:d"}
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, &app.BlockSeen{Declared: res}, pendingKept{}, nil); err != nil ||
		buf.String() != "wrote draft-1 (r/invoices@sha256:d): a person accepts it with pacto block plan service --start workload:invoices --from-draft draft-1\n" {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, &app.BlockSeen{}, pendingKept{}, nil); err != nil || buf.String() != "published \n" {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	cat := &app.BlockSeen{Catalog: []app.CatalogPublished{{Name: "pg", Action: "copy", Target: "r/pg:1.0.0@sha256:a", Index: "not indexed in r/pacto-index: denied"}}}
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, cat, pendingKept{}, nil); err != nil || buf.String() != "copy pg: r/pg:1.0.0@sha256:a\n  not indexed in r/pacto-index: denied\n" {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	if err := printBlockPublished(cmd, viper.New(), "json", block.Ref{}, cat, pendingKept{}, nil); err != nil || strings.Contains(buf.String(), `"ref"`) || !strings.Contains(buf.String(), `"target": "r/pg:1.0.0@sha256:a"`) {
		t.Fatal(err, buf.String())
	}
	want := errors.New("refused")
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, &app.BlockSeen{}, pendingKept{}, want); !errors.Is(err, want) {
		t.Fatal(err)
	}
}

func TestBlockCaller(t *testing.T) {
	calls := noKube(t)
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	cmd.SetErr(&strings.Builder{})
	svc := app.NewService(nil, nil)
	a := &blockArgs{req: app.DeclareRequest{Registry: "r", Detected: "k8s:pacto-system/detected"}}
	inferred := block.Change{Kind: block.KindOffering, Start: &block.Start{Inferred: &block.Ref{Repo: "r/x"}}}
	if _, err := a.caller(cmd, svc, defaultDeps(), inferred); err == nil || !strings.Contains(err.Error(), "This plan reads the cluster (reading the detection k8s:pacto-system/detected)") {
		t.Fatal(err)
	}
	a.req.Detected = "detected.json"
	bc, err := a.caller(cmd, svc, defaultDeps(), inferred)
	if err != nil || bc.Declare.Dynamic != nil || bc.Seen == nil || *calls != 2 {
		t.Fatal(err, bc, *calls)
	}
	bc.Declare.Signing.Prompt("login")
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	initDynamic = func() (dynamic.Interface, error) { return dyn, nil }
	if bc, err = a.caller(cmd, svc, defaultDeps(), inferred); err != nil || bc.Declare.Dynamic != dyn {
		t.Fatal(err)
	}
	// A template accepted as a golden path is read from its catalog first.
	url := templateCatalog(t)
	a.req.BackstageURL = url
	tpl := block.Change{Kind: block.KindGoldenPath, Start: &block.Start{Inferred: &block.Ref{Repo: "default/springboot-service"}}}
	if bc, err = a.caller(cmd, svc, defaultDeps(), tpl); err != nil || bc.Declare.Template == nil || bc.Declare.Template.Name != "springboot-service" {
		t.Fatal(err, bc.Declare.Template)
	}
	tpl.Start.Inferred.Repo = "default/other"
	if _, err = a.caller(cmd, svc, defaultDeps(), tpl); !isCode(err, refusal.TemplateNotFound) {
		t.Fatal(err)
	}
}

// A producer resolves its members on the hub the cluster client reaches.
func TestBlockCallerProducer(t *testing.T) {
	noKube(t)
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	cmd.SetErr(&strings.Builder{})
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	initDynamic = func() (dynamic.Interface, error) { return dyn, nil }
	a := &blockArgs{req: app.DeclareRequest{Registry: "r", Detected: "detected.json"}}
	prod := block.Change{Kind: block.KindProducer, Name: "provider-aws"}
	bc, err := a.caller(cmd, app.NewService(nil, nil), defaultDeps(), prod)
	if err != nil || bc.Joins == nil || bc.Joins.Resolve == nil {
		t.Fatal(err, bc.Joins)
	}
	if _, err = bc.Joins.Resolve(t.Context()); err == nil {
		t.Fatal("a fake cluster names no hub id")
	}
	pa := &blockArgs{valuesJSON: `{"package":"p"}`}
	if c, err := pa.change("producer/provider-aws"); err != nil || c.Edit == nil || c.Edit.Values["package"] != "p" {
		t.Fatal(err, c)
	}
}

// TestBlockCallerSettings: a settings change reads the operator Deployment of the detection, whose managers tell
// who applies the release.
func TestBlockCallerSettings(t *testing.T) {
	noKube(t)
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	cmd.SetErr(&strings.Builder{})
	svc := app.NewService(nil, nil)
	a := &blockArgs{req: app.DeclareRequest{Registry: "r"}}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	initDynamic = func() (dynamic.Interface, error) { return dyn, nil }
	settings := block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{"replicaCount": 2}}}
	a.req.Detected = "k8s:pacto-system/pacto-operator-detected"
	if _, err := a.caller(cmd, svc, defaultDeps(), settings); err == nil || !strings.Contains(err.Error(), "operator Deployment") {
		t.Fatal(err)
	}
	dep := &unstructured.Unstructured{}
	dep.SetAPIVersion("apps/v1")
	dep.SetKind("Deployment")
	dep.SetNamespace("pacto-system")
	dep.SetName("pacto-operator")
	dyn = dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), dep)
	bc, err := a.caller(cmd, svc, defaultDeps(), settings)
	if err != nil || bc.Release == nil || bc.Release.Name != "pacto-operator" {
		t.Fatal(err, bc.Release)
	}
	_, _ = bc.Managed(t.Context()) // the kernel's inventory, whatever it answers
	// A release Helm installed adds what it runs with; an unreadable one adds nothing.
	dep.SetLabels(map[string]string{"app.kubernetes.io/instance": "pacto"})
	secret := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"name": "sh.helm.release.v1.pacto.v1", "namespace": "pacto-system", "labels": map[string]any{"owner": "helm", "name": "pacto", "status": "deployed", "version": "1"}},
		"data":     map[string]any{"release": "%%%"}}}
	dyn = dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), dep, secret)
	if bc, err = a.caller(cmd, svc, defaultDeps(), settings); err != nil || bc.Live != nil {
		t.Fatal(err, bc.Live)
	}
}

func TestBlockList(t *testing.T) {
	w := &blockWorld{}
	out, _, err := w.run(t, "list", "--registry", "r/acme", "--kind", "offering", "--limit", "5")
	if err != nil || out != "offering\tpg\tr/acme/offerings/pg:1.0.0@sha256:pg\npartial: the index was partial: r/acme\nnext page: --cursor 1\n" {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "list", "-o", "json"); err != nil || !strings.Contains(out, `"next": "1"`) || !strings.Contains(out, `"kind": "offering"`) {
		t.Fatalf("%v %s", err, out)
	}
	if _, _, err = w.run(t, "list", "--registry", "r"); err != nil {
		t.Fatal(err)
	}
	if out, _, err = w.run(t, "list", "--source", "catalogs", "--state", "built", "--consumable"); err != nil || !strings.Contains(out, "partial: no catalog reader is configured") {
		t.Fatalf("%v %q", err, out)
	}
	if _, _, err = w.run(t, "list", "--state", "half"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	// A page that matched nothing says so (cold test r13 M18).
	if out, _, err = w.run(t, "list", "--registry", "r", "--cursor", "more"); err != nil || out != "no block matched on this page; the index holds more entries, which the next page reads\nnext page: --cursor 100\n" {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "list", "--registry", "r", "--cursor", "1"); err != nil || !strings.HasSuffix(out, "no block matches\n") {
		t.Fatalf("%v %q", err, out)
	}
}

// touchedInventory answers one page of every relation, the managed
// object still on the legacy managed-by value.
type touchedInventory struct{ got *block.ListQuery }

func (f touchedInventory) Touched(_ context.Context, q block.ListQuery) (block.TouchedPage, error) {
	*f.got = q
	return block.TouchedPage{Objects: []block.TouchedObject{
		{GVK: block.GVK{Group: "apps", Version: "v1", Kind: "Deployment"}, Namespace: "billing", Name: "invoices", Relation: block.RelationManaged, Block: "pg", Legacy: true},
		{GVK: block.GVK{Version: "v1", Kind: "Service"}, Namespace: "billing", Name: "invoices", Relation: block.RelationObserved},
	}, Next: "2", Partial: "the snapshot was read in part"}, nil
}

func TestBlockListTouchedCLI(t *testing.T) {
	var got block.ListQuery
	w := &blockWorld{inventory: touchedInventory{&got}}
	out, _, err := w.run(t, "list", "--touched", "--relation", "managed", "-o", "json")
	if err != nil || got.Relation != block.RelationManaged || !got.Touched || !strings.Contains(out, `"legacy": true`) || !strings.Contains(out, `"relation": "managed"`) {
		t.Fatalf("%v %+v %s", err, got, out)
	}
	wantGVKShape(t, out)
	if out, _, err = w.run(t, "list", "--touched"); err != nil ||
		out != "managed\tDeployment\tbilling/invoices\tpg\tlegacy\nobserved\tService\tbilling/invoices\t\npartial: the snapshot was read in part\nnext page: --cursor 2\n" {
		t.Fatalf("%v %q", err, out)
	}
	if _, _, err = w.run(t, "list", "--relation", "managed"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	if _, _, err = w.run(t, "list", "--touched", "--relation", "owned"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	// No inventory: an empty page that says it is partial, never complete.
	if out, _, err = (&blockWorld{}).run(t, "list", "--touched", "-o", "json"); err != nil || !strings.Contains(out, `"objects": []`) || !strings.Contains(out, "no inventory source is configured") {
		t.Fatalf("%v %s", err, out)
	}
}

// TestBlockListTouchedFiltersCLI: --q and --environment narrow the page;
// --installation names one the inventory does not read; --environment
// without --touched is refused (A38).
func TestBlockListTouchedFiltersCLI(t *testing.T) {
	var got block.ListQuery
	w := &blockWorld{inventory: touchedInventory{&got}}
	out, _, err := w.run(t, "list", "--touched", "--q", "INVOICES", "-o", "json")
	if err != nil || got.Q != "INVOICES" || !strings.Contains(out, `"name": "invoices"`) {
		t.Fatalf("q: %v %+v %s", err, got, out)
	}
	if out, _, err = w.run(t, "list", "--touched", "--installation", "eu-child", "-o", "json"); err != nil || !strings.Contains(out, "another installation") {
		t.Fatalf("installation: %v %s", err, out)
	}
	if _, _, err = w.run(t, "list", "--environment", "prod"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// wantGVKShape: a touched page's gvk objects are camelCase like the rest,
// and an empty group is left out.
func wantGVKShape(t *testing.T, out string) {
	t.Helper()
	var shape struct {
		Objects []struct {
			GVK map[string]string `json:"gvk"`
		} `json:"objects"`
	}
	if json.Unmarshal([]byte(out), &shape) != nil || len(shape.Objects) != 2 ||
		fmt.Sprint(shape.Objects[0].GVK) != "map[group:apps kind:Deployment version:v1]" || fmt.Sprint(shape.Objects[1].GVK) != "map[kind:Service version:v1]" {
		t.Fatalf("gvk shape: %s", out)
	}
}

func TestParseStartUpgradeOriginAndRevision(t *testing.T) {
	s, err := parseBlockStart("upgrade-origin:oci://r/x:2.0.0@sha256:o", "", "")
	if err != nil || *s.UpgradeOrigin != (block.Ref{Repo: "r/x", Version: "2.0.0", Digest: "sha256:o"}) {
		t.Fatal(err, s)
	}
	var a blockArgs
	a.start, a.req.Registry = "revision:sha256:v", "r/acme"
	c, err := a.change("golden-path/x")
	if err != nil || *c.Start.Revision != (block.Ref{Repo: "r/acme/x", Digest: "sha256:v"}) {
		t.Fatal(err, c.Start)
	}
	if _, err := parseBlockStart("nope:x", "", ""); err == nil || !strings.Contains(err.Error(), "upgrade-origin:, revision: or adopt-live") {
		t.Fatal(err)
	}
}

// TestUnregisteredStartIsNoStart: the service's own planners register no
// revision start yet (511-S9), so a plan names it; the golden-path planner
// reads an upgrade-origin start's working tree.
func TestUnregisteredStartIsNoStart(t *testing.T) {
	noKube(t)
	t.Chdir(t.TempDir())
	for args, want := range map[string]string{
		"--start=upgrade-origin:oci://r/x:2.0.0@sha256:o": "Reading the service's contract",
		"--upgrade-origin":          "Reading the service's contract",
		"--start=revision:sha256:v": "No revision start is registered for kind golden-path",
	} {
		_, _, err := runRoot(t, defaultDeps(), nil, "block", "plan", "golden-path/x", args)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || !strings.HasPrefix(r.Message, want) {
			t.Errorf("%s: %v", args, err)
		}
	}
	_, _, err := runRoot(t, defaultDeps(), nil, "block", "plan", "golden-path/x", "--upgrade-origin", "--start", "revision:sha256:v")
	if r, ok := refusal.As(err); !ok || r.Path != "--upgrade-origin" {
		t.Errorf("both: %v", err)
	}
}

// TestPrintUpgradePlan: an upgrade plan names the files it writes.
func TestPrintUpgradePlan(t *testing.T) {
	cmd := &cobra.Command{}
	var b bytes.Buffer
	cmd.SetOut(&b)
	p := block.Plan{Kind: block.KindGoldenPath, Name: "a", Declarations: []byte("x: 1\n"), Files: map[string][]byte{"b.txt": nil, "a.txt": nil},
		Change: block.Change{Start: &block.Start{UpgradeOrigin: &block.Ref{}}}}
	_ = printBlockPlan(cmd, viper.New(), "text", p, &app.BlockSeen{}, refusal.Next{}, nil)
	if !strings.Contains(b.String(), "writes: a.txt\nwrites: b.txt\n") {
		t.Fatal(b.String())
	}
}

const fakeRef = "oci://r/acme/offerings/pg:1.0.0@sha256:pg"

func TestBlockGet(t *testing.T) {
	w := &blockWorld{}
	ref := fakeRef
	out, _, err := w.run(t, "get", ref)
	// its price, as the summary words it: an adapter Pacto cannot read is an unknown price, never a free one
	if err != nil || out != "offering pg\n  ref: r/acme/offerings/pg:1.0.0@sha256:pg\n  signer: ana@acme.com\n  produces interface sql\n  requires external dns\n  setup steps: aws\n  price in staging: price unknown\n" {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "get", ref, "-o", "json"); err != nil || !strings.Contains(out, `"setup": [`) || !strings.Contains(out, `"inputSchema": {`) {
		t.Fatalf("%v %s", err, out)
	}
	// --detail input_schema answers the JSON Schema pacto_block_get detail input_schema does (cold test 5, M17)
	if out, _, err = w.run(t, "get", ref, "--detail", "input_schema"); err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, `"properties"`) {
		t.Fatalf("input_schema: %v %s", err, out)
	}
	_, _, err = w.run(t, "get", "oci://r/acme/offerings/pg:1.0.0")
	// its next step is the listing, never pacto block get again (cold test r15 M17)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.BlockRefNotPinned || !strings.HasPrefix(r.CLI, "pacto block list") || !strings.HasPrefix(r.MCP, "pacto_block_list") {
		t.Fatal(err)
	}
}

// TestBlockGetDetailSchemaCLI: --detail schema explains a block's fields,
// as text, JSON or YAML, one page at a time; --path narrows it to a field,
// and TestBlockGetDetailSchemaRefusedCLI covers the refusals.
func TestBlockGetDetailSchemaCLI(t *testing.T) {
	w := &blockWorld{}
	out, _, err := w.run(t, "get", fakeRef, "--detail", "schema", "--path", "storageGi", "-o", "json")
	if err != nil || !strings.Contains(out, `"path": "storageGi"`) || !strings.Contains(out, `"binding": "spec.storageGi"`) || !strings.Contains(out, `"reference": "none"`) || !strings.Contains(out, `"completeness": "complete"`) {
		t.Fatalf("%v %s", err, out)
	}
	if out, _, err = w.run(t, "get", fakeRef, "--detail", "schema", "-o", "yaml"); err != nil || !strings.Contains(out, "path: tier") || !strings.Contains(out, "asOf:") {
		t.Fatalf("%v %s", err, out)
	}
	want := "storageGi  integer  required  deprecated  minimum 10  maximum 100  default 20\n  Disk in GiB.\n  binds to: spec.storageGi\n  reference: none\nnext page: --cursor 1\n"
	if out, _, err = w.run(t, "get", fakeRef, "--detail", "schema", "--limit", "1"); err != nil || out != want {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "get", fakeRef, "--detail", "schema", "--cursor", "1"); err != nil || out != "tier  string  enum [gold]\n  binds to: spec.tier\n  reference: none\n" {
		t.Fatalf("%v %q", err, out)
	}
}

// TestBlockGetDetailSchemaRefusedCLI: a detail no one knows, a --path
// without --detail schema, or a path naming no field is refused.
func TestBlockGetDetailSchemaRefusedCLI(t *testing.T) {
	w := &blockWorld{}
	for _, args := range [][]string{{"--detail", "live"}, {"--path", "storageGi"}, {"--detail", "schema", "--path", "storage"}} {
		if _, _, err := w.run(t, append([]string{"get", fakeRef}, args...)...); !isCode(err, refusal.ArgumentInvalid) && !isCode(err, refusal.ParameterNotDeclared) {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// TestBlockSchemaPrintsPartial: a page whose parameters were not read
// whole says so after its fields.
func TestBlockSchemaPrintsPartial(t *testing.T) {
	cmd := &cobra.Command{}
	var out strings.Builder
	cmd.SetOut(&out)
	if err := printBlockSchema(cmd, viper.New(), "text", block.SchemaDetail{Partial: "a ref"}, "--cursor "); err != nil || out.String() != "partial: a ref\n" {
		t.Fatalf("%v %q", err, out.String())
	}
}

// TestBlockPlanExplainCLI: --explain prints the detail of a field of the
// block the start pins and plans nothing; a start that pins no block is
// ArgumentInvalid.
func TestBlockPlanExplainCLI(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	out, _, err := w.run(t, "plan", "golden-path/invoices", "--start", "golden-path:"+fakeRef, "--explain", "tier")
	if err != nil || out != "tier  string  enum [gold]\n  binds to: spec.tier\n  reference: none\n" || w.planned.Kind != "" {
		t.Fatalf("%v %q %+v", err, out, w.planned)
	}
	// An inferred start names a contribution or a Backstage template, never a
	// published block: it pins nothing to explain.
	for _, start := range []string{"workload:billing/invoices", "inferred:ghcr.io/acme/pacto-inferred/xrd/services:g1", "inferred:default/http"} {
		if _, _, err = w.run(t, "plan", "service", "--start", start, "--explain", "tier"); !isCode(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s: %v", start, err)
		}
	}
	if _, _, err = w.run(t, "plan", "service", "--start", "catalog:"+fakeRef, "--explain", "nope"); !isCode(err, refusal.ParameterNotDeclared) {
		t.Fatal(err)
	}
}

// TestSetupSameTextEverySurface: pacto block get --setup prints the text
// the kernel's one loader reads from the bundle, by reference or by
// kind/name, as text and as JSON.
func TestSetupSameTextEverySurface(t *testing.T) {
	w := &blockWorld{}
	want, err := block.Setup(fakeOffering, "aws")
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{fakeRef, "offering/pg"} {
		out, _, err := w.run(t, "get", arg, "--registry", "r/acme", "--setup", "aws")
		if err != nil || out != want.Steps+"\nAgent prompt:\n"+want.AgentPrompt+"\nPost-setup check: readiness dns-ready\n" {
			t.Fatalf("%s: %v %q", arg, err, out)
		}
	}
	out, _, err := w.run(t, "get", fakeRef, "--setup", "aws", "-o", "json")
	var got block.SetupDoc
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.Steps != want.Steps || got.AgentPrompt != want.AgentPrompt || got.Provider != "aws" {
		t.Fatalf("%v %s", err, out)
	}
	if _, _, err := w.run(t, "get", fakeRef, "--setup", "gcp"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestBlockPlanExplainNextPage: plan has no --cursor, so a page with more
// fields names the pacto block get command that reads the next.
func TestBlockPlanExplainNextPage(t *testing.T) {
	cmd := &cobra.Command{}
	var out strings.Builder
	cmd.SetOut(&out)
	w := &blockWorld{}
	d := w.deps()
	d.blockSchema = func(*app.Service, context.Context, string, string, string, int) (block.SchemaDetail, error) {
		return block.SchemaDetail{Next: "50"}, nil
	}
	a := &blockArgs{start: "catalog:" + fakeRef}
	c := block.Change{Start: &block.Start{Catalog: &block.Ref{}}}
	if err := explainBlock(cmd, nil, viper.New(), d, a, c, "service"); err != nil || out.String() != "next page: pacto block get "+fakeRef+" --detail schema --path service --cursor 50\n" {
		t.Fatalf("%v %q", err, out.String())
	}
}

// TestBlockGetByName: kind/name is looked up in the organization index;
// a name it does not list is NotFound, saying the index was read in part.
func TestBlockGetByName(t *testing.T) {
	w := &blockWorld{}
	if out, _, err := w.run(t, "get", "offering/pg", "--registry", "r/acme"); err != nil || !strings.HasPrefix(out, "offering pg\n") {
		t.Fatalf("%v %q", err, out)
	}
	_, _, err := w.run(t, "get", "offering/nope", "--registry", "r/acme")
	if !isCode(err, refusal.NotFound) || !strings.Contains(err.Error(), "read in part") {
		t.Fatal(err)
	}
	_, _, err = w.run(t, "get", "offering/nope")
	if !isCode(err, refusal.NotFound) || strings.Contains(err.Error(), "read in part") || !strings.Contains(err.Error(), "the configured registry") {
		t.Fatal(err)
	}
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return block.NewKernel(block.Options{}) }
	if _, _, err := runRoot(t, d, nil, "block", "get", "offering/pg"); !isCode(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
}

func TestBlockTest(t *testing.T) {
	w := &blockWorld{}
	ref := fakeRef
	out, _, err := w.run(t, "test", ref)
	if err != nil || !strings.HasPrefix(out, "r/acme/offerings/pg:1.0.0@sha256:pg: incomplete\n") || !strings.Contains(out, "   7 upgrade      passed\n") {
		t.Fatalf("%v %q", err, out)
	}
	out, _, err = w.run(t, "test", "oci://r/acme/other:1.0.0@sha256:o")
	if !isCode(err, refusal.RegistryUnreadable) || !strings.Contains(out, ": failed\n") || !strings.Contains(out, "RegistryUnreadable") {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "test", ref, "-o", "json"); err != nil || !strings.Contains(out, `"verdict": "incomplete"`) {
		t.Fatalf("%v %s", err, out)
	}
}

// TestBlockTestAttach: --attach attaches the signed report of a published
// block and says where; an attach that fails exits with its error, and a
// plan's draft has no digest to attach to.
func TestBlockTestAttach(t *testing.T) {
	w := &blockWorld{}
	var got block.Report
	attachErr := error(nil)
	d := w.deps()
	d.attachBlockTest = func(_ *app.Service, _ context.Context, rep block.Report) (string, error) {
		got = rep
		return "sha256:verdict", attachErr
	}
	_, errOut, err := runRoot(t, d, nil, "block", "test", fakeRef, "--attach")
	if err != nil || got.Ref.Digest != "sha256:pg" || !strings.Contains(errOut, "attached the signed verdict sha256:verdict to r/acme/offerings/pg:1.0.0@sha256:pg") {
		t.Fatalf("%v %q %+v", err, errOut, got)
	}
	attachErr = errors.New("no signer")
	if _, _, err := runRoot(t, d, nil, "block", "test", fakeRef, "--attach"); err == nil || err.Error() != "no signer" {
		t.Fatal(err)
	}
	// R10-31: a kind/name with no published version is refused before any test runs
	if _, _, err := runRoot(t, d, nil, "block", "test", "offering/nothing-published"); err == nil {
		t.Fatal("a kind/name with no published version tested")
	}
	if _, _, err := w.run(t, "test", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--attach"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	if _, _, err := w.run(t, "test", fakeRef, "--detected", filepath.Join(t.TempDir(), "none.yaml"), "--trust-file", filepath.Join(t.TempDir(), "none.yaml")); err == nil {
		t.Fatal("an unreadable trust file tested")
	}
}

// fakeSandbox starts sandbox-1, or answers err.
type fakeSandbox struct{ err error }

func (f fakeSandbox) Start(context.Context, block.Block, map[string]any, time.Time) (string, error) {
	return "sandbox-1", f.err
}

// TestBlockTestSandboxCLI: --sandbox starts a test instance that expires,
// says why none started, and exits 1 when it was refused.
func TestBlockTestSandboxCLI(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	out, _, err := w.run(t, "test", fakeRef, "--sandbox")
	if err != nil || !strings.Contains(out, "sandbox: not started: no sandbox is configured") || !strings.Contains(out, "  11 parameters render not run\n     no renderer") {
		t.Fatalf("%v %q", err, out)
	}
	w.sandbox = fakeSandbox{}
	if out, _, err = w.run(t, "test", fakeRef, "--sandbox"); err != nil || !strings.Contains(out, "sandbox: sandbox-1, expires 20") {
		t.Fatalf("%v %q", err, out)
	}
	w.sandbox = fakeSandbox{err: refusal.New(refusal.ProvisionTooLarge, "sandbox", "too big")}
	if out, _, err = w.run(t, "test", fakeRef, "--sandbox"); !isCode(err, refusal.ProvisionTooLarge) || !strings.Contains(out, "sandbox: ProvisionTooLarge: Too big.") {
		t.Fatalf("%v %q", err, out)
	}
}

// TestBlockTestSandboxStageCLI: --stage names the Stage the sandbox is
// proposed on, as namespace/name, and only with --sandbox.
func TestBlockTestSandboxStageCLI(t *testing.T) {
	noKube(t)
	w := &blockWorld{sandbox: fakeSandbox{}, dyn: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())}
	if out, _, err := w.run(t, "test", fakeRef, "--sandbox", "--stage", "team-a/pg-dev"); err != nil || !strings.Contains(out, "sandbox: sandbox-1, expires 20") {
		t.Fatalf("--stage: %v %q", err, out)
	}
	for _, args := range [][]string{{"--sandbox", "--stage", "pg-dev"}, {"--sandbox", "--stage", "team-a/"}, {"--stage", "team-a/pg-dev"}} {
		if _, _, err := w.run(t, append([]string{"test", fakeRef}, args...)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: %v", args, err)
		}
	}
	// With no cluster to reach, --stage says so.
	d := deps{newDynamic: func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }}
	if _, err := blockSandboxOn(&cobra.Command{}, d, true, "team-a/pg-dev"); err == nil || err.Error() != "no kubeconfig" {
		t.Errorf("no cluster: %v", err)
	}
}

// TestBlockTestIntentCLI: with --intent the draft of the reviewed plan is
// tested, and a plan that moved is refused.
func TestBlockTestIntentCLI(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	if out, _, err := w.run(t, "test", "offering/pg", "--start", "inferred:r/x:1", "--registry", "r/acme", "--version", "1.1.0", "--intent", "sha256:i"); err != nil || !strings.HasPrefix(out, "r/acme/pg:1.1.0: incomplete\n") || w.planned.Name != "pg" {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err := w.run(t, "test", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:old"); !isCode(err, refusal.PlanStale) {
		t.Fatalf("%v %q", err, out)
	}
	for _, args := range [][]string{{"test"}, {"test", "--intent", "sha256:i"}, {"test", "service", "--start", "workload:billing/invoices", "--registry", "r/acme", "--intent", "sha256:i"}} {
		if _, _, err := w.run(t, args...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}

func TestBlockListWithoutRegistryFails(t *testing.T) {
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return block.NewKernel(block.Options{}) }
	if _, _, err := runRoot(t, d, nil, "block", "list"); !isCode(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
}

// TestBlockCheckMatchesPactoCheck: pacto block check runs the checks
// pacto validate runs, with the same codes, paths and exit.
func TestBlockCheckMatchesPactoCheck(t *testing.T) {
	dir := filepath.Join(offeringTree(t), "orders")
	want, wantErr := runLocal(t, "validate", dir)
	got, err := runLocal(t, "block", "check", dir)
	if got != want || (err == nil) != (wantErr == nil) || !strings.Contains(got, "TierNotTunable") {
		t.Fatalf("%v %v\n%s\n---\n%s", err, wantErr, got, want)
	}
}

// TestMCPBlockToolsOverStdio: a stdio pacto mcp serves the block tools over
// the kernel, plans through it with this machine's caller and publishes
// the plan as an agent's draft for the person named; over HTTP they stay
// off.
func TestMCPBlockToolsOverStdio(t *testing.T) {
	w := &blockWorld{}
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", w.deps())
	cmd.SetContext(context.Background())
	server, err := buildMCPServer(cmd, svc, "v", nil, w.deps())
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	call := func(name string, args map[string]any) string {
		res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", name, err, res)
		}
		return res.Content[0].(*mcpsdk.TextContent).Text
	}
	if out := call("pacto_block_plan", map[string]any{"kind": "service", "name": "orders", "start": map[string]any{"workload": "billing/orders"}}); !strings.Contains(out, `"intentDigest":"sha256:i"`) {
		t.Fatal(out)
	}
	out := call("pacto_block_publish", map[string]any{"intent_digest": "sha256:i", "on_behalf_of": "ana"})
	if !strings.Contains(out, `"draft":true`) || !w.approval.Agent || w.approval.OnBehalfOf != "ana" || *w.published.Start.Workload != "billing/orders" {
		t.Fatalf("%s %+v", out, w.approval)
	}
	// A stdio server lands a sandbox on the Stage named through this
	// machine's delivery client (A37).
	res, _ := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_block_test",
		Arguments: map[string]any{"ref": "oci://r/pg:1.0.0@sha256:p", "sandbox": true, "stage": "team-a/dev"}})
	expect(t, !strings.Contains(fmt.Sprint(res.StructuredContent), string(refusal.ExecuteNeedsStdio)), "sandbox over stdio: %+v", res)
	if err := cmd.Flags().Set("transport", "http"); err != nil {
		t.Fatal(err)
	}
	if m, err := mcpModes(cmd, svc, "v", nil, w.deps()); err != nil || m.Blocks != nil {
		t.Fatalf("over HTTP: %+v %v", m.Blocks, err)
	}
}

// TestBlockLanguageGoesWithAGoldenPathStart: --language picks the skeleton
// a golden-path start creates the service in, and is refused with any
// other start.
func TestBlockLanguageGoesWithAGoldenPathStart(t *testing.T) {
	a := blockArgs{start: "golden-path:oci://r/p:1.0.0@sha256:p", language: "python"}
	if c, err := a.change("golden-path/x"); err != nil || c.Start.Skeleton != "python" {
		t.Fatal(err, c.Start)
	}
	a.start = "revision:sha256:v"
	if _, err := a.change("golden-path/x"); err == nil || !strings.Contains(err.Error(), "--language picks a golden path's skeleton") {
		t.Fatal(err)
	}
}

// TestBlockWithoutGoesWithAGoldenPathStart: --without leaves offerings out
// of a golden-path start, and is refused with any other start.
func TestBlockWithoutGoesWithAGoldenPathStart(t *testing.T) {
	a := blockArgs{start: "golden-path:oci://r/p:1.0.0@sha256:p", without: []string{"postgresql"}}
	if c, err := a.change("golden-path/x"); err != nil || !slices.Equal(c.Start.Without, []string{"postgresql"}) {
		t.Fatal(err, c.Start)
	}
	a.start = "revision:sha256:v"
	if _, err := a.change("golden-path/x"); err == nil || !strings.Contains(err.Error(), "--without leaves out what a golden path requests") {
		t.Fatal(err)
	}
}

func TestBlockGetInstallDetail(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	d := w.deps()
	var gotCluster string
	d.producerInstall = func(_ *app.Service, _ context.Context, ref, cluster string) (block.InstallDetail, error) {
		gotCluster = cluster
		if strings.Contains(ref, "missing") {
			return block.InstallDetail{}, refusal.New(refusal.ArgumentInvalid, "ref", "no producer")
		}
		return block.InstallDetail{Producer: ref, Completeness: "complete", Clusters: []block.ClusterInstall{
			{Member: "eu-prod", State: "missing", Code: "ProducerNotInstalled", Identity: &block.CloudIdentity{Source: "IRSA", Principal: "arn", CloudPolicy: block.CloudPolicy{Cloud: "aws"}}, Manifests: "kind: Provider\n"},
			{Member: "hub", State: "unread", Manifests: "kind: Provider\n"}}}, nil
	}
	ref := "oci://r/acme/platform/producers/provider-aws:1.14.0@sha256:a"
	out, _, err := runRoot(t, d, nil, "block", "get", ref, "--detail", "install", "--cluster", "eu-prod")
	if err != nil || gotCluster != "eu-prod" || !strings.Contains(out, "# eu-prod: missing ProducerNotInstalled") || !strings.Contains(out, "# cloud identity: aws IRSA arn") {
		t.Fatalf("text %q, %v", out, err)
	}
	for format, want := range map[string]string{"json": `"state": "missing"`, "yaml": "state: missing"} {
		if out, _, err := runRoot(t, d, nil, "block", "get", ref, "--detail", "install", "-o", format); err != nil || !strings.Contains(out, want) {
			t.Fatalf("%s: %q, %v", format, out, err)
		}
	}
	if _, _, err := runRoot(t, d, nil, "block", "get", "oci://r/missing@sha256:a", "--detail", "install"); err == nil {
		t.Fatal("a refused read printed")
	}
	if _, _, err := runRoot(t, d, nil, "block", "get", ref, "--cluster", "eu-prod"); err == nil || !strings.Contains(err.Error(), "--detail install") {
		t.Fatalf("--cluster without --detail install: %v", err)
	}
}

// TestBlockVariablesGoWithAGoldenPathStart: --variables is refused with any
// other start, and a file it cannot read names the file.
func TestBlockVariablesGoWithAGoldenPathStart(t *testing.T) {
	a := blockArgs{start: "revision:sha256:v", variables: "/nope.yaml"}
	if _, err := a.change("golden-path/x"); err == nil || !strings.Contains(err.Error(), "--variables sets a golden path's template variables") {
		t.Fatal(err)
	}
	a.start = "golden-path:oci://r/p:1.0.0@sha256:p"
	if _, err := a.change("golden-path/x"); err == nil || !strings.Contains(err.Error(), "Reading /nope.yaml") {
		t.Fatal(err)
	}
}

// TestBlockSetResetAndAdoptLive: --set reaches the change as a path set,
// its value read as JSON or else as the string typed, --reset as the keys
// reset and --start adopt-live as the live start (A36, DM-28).
func TestBlockSetResetAndAdoptLive(t *testing.T) {
	a := blockArgs{set: []string{"environments.dev.offerings=[\"pg\"]", "ladders.default.path=dev"}, reset: []string{"replicas"}, start: "adopt-live"}
	c, err := a.change("ladder/default")
	if err != nil || !c.Start.AdoptLive || c.Edit.Set["ladders.default.path"] != "dev" || len(c.Edit.Set["environments.dev.offerings"].([]any)) != 1 || c.Edit.Reset[0] != "replicas" {
		t.Fatalf("%v %+v %+v", err, c.Start, c.Edit)
	}
	a = blockArgs{set: []string{"no-value"}}
	if _, err := a.change("ladder/default"); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestBlockTestLiveFlags: --live reaches the kernel's live leg (an
// offering has none, so it fails with the leg's refusal), and --binding
// without --live, or beside --values, is refused before anything runs.
func TestBlockTestLiveFlags(t *testing.T) {
	w := &blockWorld{dyn: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())}
	ref := "oci://" + fakeOffering.Ref.String()
	out, _, err := w.run(t, "test", ref, "--live", "--binding", "pg@staging")
	if !isCode(err, refusal.ArgumentInvalid) || !strings.Contains(out, "live: failed") {
		t.Fatalf("live on an offering: %v %s", err, out)
	}
	if _, _, err := w.run(t, "test", ref, "--binding", "pg@staging"); !isCode(err, refusal.ArgumentInvalid) {
		t.Errorf("--binding without --live: %v", err)
	}
	values := writeFile(t, "platform.yaml", "team: shop\n")
	if _, _, err := w.run(t, "test", ref, "--live", "--binding", "pg@staging", "--values", values); !isCode(err, refusal.ArgumentInvalid) {
		t.Errorf("--binding beside --values: %v", err)
	}
}

// liveRegistry resolves one adapter block.
type liveRegistry struct {
	fakeRegistry
	adapter block.Block
}

func (r liveRegistry) Resolve(context.Context, block.Ref) (block.Block, error) { return r.adapter, nil }

// TestBlockTestLiveAttach: a passed live leg prints what it verified and
// the brownfield hashes, and --attach attaches the conformance proof before
// the verdict; a proof that fails to attach, a cluster that cannot be
// reached and --values that cannot be read each exit with their error.
func TestBlockTestLiveAttach(t *testing.T) {
	adapter := block.Block{Ref: block.Ref{Repo: "r/acme/adapters/pg", Version: "1.0.0", Digest: "sha256:ad"}, Kind: block.KindAdapter, Name: "pg", Version: "1.0.0"}
	const ref = "oci://r/acme/adapters/pg:1.0.0@sha256:ad"
	d := (&blockWorld{dyn: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())}).deps()
	d.blockKernel = func(*app.Service) *block.Kernel {
		return block.NewKernel(block.Options{Registry: liveRegistry{adapter: adapter}, Live: func(context.Context, block.Block, block.LiveTest) (*adapterkit.LiveReport, error) {
			return &adapterkit.LiveReport{Result: adapterkit.ResultPassed, Verified: []string{"secret keys", "status"},
				Brownfield: &adapterkit.Brownfield{XRD: "sha256:x", Compositions: map[string]string{"small": "sha256:c"}, Cluster: "uid-a"}}, nil
		}})
	}
	var attached []string
	proofErr := error(nil)
	d.attachConformance = func(*app.Service, context.Context, block.Report) error {
		attached = append(attached, "proof")
		return proofErr
	}
	d.attachBlockTest = func(*app.Service, context.Context, block.Report) (string, error) {
		attached = append(attached, "verdict")
		return "sha256:verdict", nil
	}
	out, errOut, _ := runRoot(t, d, nil, "block", "test", ref, "--live", "--binding", "pg@staging", "--attach")
	if !strings.Contains(out, "live: passed\n  verified: secret keys, status\n  brownfield: XRD sha256:x, 1 Compositions, cluster uid-a\n") {
		t.Fatalf("%q", out)
	}
	if !slices.Equal(attached, []string{"proof", "verdict"}) || !strings.Contains(errOut, "attached the signed conformance proof to r/acme/adapters/pg:1.0.0@sha256:ad") {
		t.Fatalf("%v %q", attached, errOut)
	}
	proofErr = errors.New("no signer")
	if _, _, err := runRoot(t, d, nil, "block", "test", ref, "--live", "--binding", "pg@staging", "--attach"); err == nil || err.Error() != "no signer" {
		t.Fatal(err)
	}
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	if _, _, err := runRoot(t, d, nil, "block", "test", ref, "--live", "--binding", "pg@staging"); err == nil || err.Error() != "the live leg reads your cluster: no kubeconfig" {
		t.Fatal(err)
	}
	if _, _, err := runRoot(t, d, nil, "block", "test", ref, "--live", "--values", filepath.Join(t.TempDir(), "none.yaml")); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestAcceptWayNeverEmpty (cold test r14): a draft names how a person
// accepts it, a command, a page or the page by name, never an empty command.
func TestAcceptWayNeverEmpty(t *testing.T) {
	for want, p := range map[string]app.DeclarePlan{
		"with pacto x":        {AcceptCLI: "pacto x"},
		"on https://d/create": {AcceptURL: "https://d/create"},
		"in the dashboard's Create service, where it is reviewed and signed": {},
	} {
		if got := acceptWay(p); got != want {
			t.Errorf("%+v: %q", p, got)
		}
	}
}

// TestBlockPlanHelpStatesFieldOwners (unified audit R9-26): pacto block
// plan --help states the field-owner rule pacto_block_plan states.
func TestBlockPlanHelpStatesFieldOwners(t *testing.T) {
	long := strings.Join(strings.Fields(newBlockPlanCommand(nil, viper.New(), defaultDeps()).Long), " ")
	if !strings.Contains(long, block.RuleFieldOwners) || !strings.Contains(newBlockCommand(nil, viper.New(), defaultDeps()).Long, "platform-owned") {
		t.Fatal("the help never says who sets which field")
	}
}

// TestBareDocumentKindReadsItsSchema (unified audit R9-33): for every
// whole-document kind, pacto block get <kind> reads the fields its document
// takes, as its help says, never only the kind's name and ref; a gate's
// tagged oneOf is read branch by branch, nothing left unread.
func TestBareDocumentKindReadsItsSchema(t *testing.T) {
	noKube(t)
	for _, k := range block.WholeDocumentKinds {
		out, _, err := runRoot(t, defaultDeps(), nil, "block", "get", string(k))
		if err != nil || strings.HasPrefix(out, string(k)+" "+string(k)+"\n") || !strings.Contains(out, "reference:") {
			t.Errorf("%s: %v\n%s", k, err, out)
		}
		if k == block.KindPolicy && (strings.Contains(out, "were not read") || !strings.Contains(out, "minScore  integer  required  when type: readiness")) {
			t.Errorf("a gate's branches are not explained:\n%s", out)
		}
	}
}

// R17-30 (RC80): a text get of a whole-document kind prints its document, so a ladder edit sees the environments,
// offerings and gates it must restate, as -o json does.
func TestPrintBlockPrintsItsDocument(t *testing.T) {
	var b strings.Builder
	printBlock(&b, blockView{Kind: block.KindLadder, Name: "default", Ref: "r/ladders/default:1.0.0", Values: map[string]any{"environments": []any{map[string]any{"name": "test", "gates": []any{"check"}}}}})
	if want := "ladder default\n  ref: r/ladders/default:1.0.0\n  values:\n    environments:\n        - gates:\n            - check\n          name: test\n"; b.String() != want {
		t.Fatalf("%q", b.String())
	}
	b.Reset()
	printDoc(&b, "values", nil)
	if b.Len() != 0 {
		t.Fatal(b.String())
	}
}
