package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// fakePlanner records the changes it plans and publishes.
type fakePlanner struct {
	planned, published *block.Change
	approval           *block.Approval
	refuse             error
}

func (f fakePlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	*f.planned = c
	return block.Plan{Name: c.Name, Declarations: []byte("service:\n  name: " + c.Name + "\n"), IntentDigest: "sha256:i"}, f.refuse
}

func (f fakePlanner) Publish(_ context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	*f.published, *f.approval = p.Change, a
	return block.Ref{Repo: "r/acme/" + p.Change.Name, Version: "1.0.0", Digest: "sha256:d"}, nil
}

// fakeRegistry holds one offering at r/acme/offerings/pg:1.0.0@sha256:pg.
type fakeRegistry struct{}

var fakeOffering = block.Block{Ref: block.Ref{Repo: "r/acme/offerings/pg", Version: "1.0.0", Digest: "sha256:pg"}, Kind: block.KindOffering, Name: "pg", Version: "1.0.0",
	Params:   map[string]any{"type": "object", "additionalProperties": false},
	Produces: []block.Output{{Kind: "interface", Name: "sql"}}, Requires: []block.Requirement{{Kind: "external", Name: "dns", Readiness: "dns-ready", Provider: "aws"}},
	Provenance: block.Provenance{Signer: "ana@acme.com"},
	Files:      map[string][]byte{"docs/setup/aws.md": []byte("# Set up DNS on AWS\n"), "docs/setup/agent-prompt.md": []byte("Set up DNS.\n")}}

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
	if q.Cursor != "" { // the last page, read in part
		return block.ListPage{Partial: "the index was partial"}, nil
	}
	return block.ListPage{Blocks: []block.Block{fakeOffering}, Next: "1", Partial: "the index was partial: " + q.Registry}, nil
}

// blockWorld is a pacto block run against a fake kernel.
type blockWorld struct {
	planned, published block.Change
	approval           block.Approval
	refuse             error
}

func (w *blockWorld) deps() deps {
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel {
		p := fakePlanner{planned: &w.planned, published: &w.published, approval: &w.approval, refuse: w.refuse}
		return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: p, block.KindOffering: p, block.KindGoldenPath: p},
			Registry: fakeRegistry{}, Facts: func(context.Context) block.Facts {
				return block.Facts{Read: true, Trust: &block.Trust{Signers: []string{"ana@acme.com"}}}
			}})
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
	if strings.Join(names, " ") != "check get list plan publish test" {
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
	} {
		start, err := parseBlockStart(c.start, "payments")
		if err != nil || start.Name() != c.want {
			t.Errorf("%s: %v %+v", c.start, err, start)
		}
	}
	if s, _ := parseBlockStart("wrap:"+wrap, ""); s.Wrap.Name != "redis" || s.Wrap.Values["replicas"] != float64(2) || s.Wrap.Choices[0].Tier != "tunable" {
		t.Fatalf("%+v", s.Wrap)
	}
	if s, _ := parseBlockStart("external:stripe", "payments"); s.External.Offering != "payments" {
		t.Fatalf("%+v", s.External)
	}
	if s, err := parseBlockStart("", ""); s != nil || err != nil {
		t.Fatal(s, err)
	}
	badYAML, notWrap := writeFile(t, "bad.yaml", "a: [\n"), writeFile(t, "list.yaml", "[1]\n")
	for _, bad := range []string{"nope:x", "wrap:" + filepath.Join(t.TempDir(), "missing.yaml"), "wrap:" + badYAML, "wrap:" + notWrap} {
		if _, err := parseBlockStart(bad, ""); !isCode(err, refusal.ArgumentInvalid) {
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
	} {
		if _, _, err := w.run(t, append([]string{"plan", "golden-path/invoices"}, args...)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: %v", args, err)
		}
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

func isCode(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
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
	if err != nil || out != "plan: offering pg\nservice:\n  name: pg\nintent: sha256:i\nnothing was written: run pacto block publish with the same arguments and --intent sha256:i\n" {
		t.Fatalf("%v %q", err, out)
	}
	out, _, err = w.run(t, "plan", "offering/pg", "--start", "inferred:r/x:1", "-o", "json")
	var v blockPlanView
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || v.Declarations != "service:\n  name: pg\n" || v.IntentDigest != "sha256:i" || v.Change.Start.Inferred == nil {
		t.Fatalf("%v %s", err, out)
	}
}

func TestBlockCLIPlanRefused(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	// A refused plan returns the refusal and names no publish step.
	w.refuse = refusal.New(refusal.OwnerRequired, "--owner", "an owner")
	if out, _, err := w.run(t, "plan", "service/stripe", "--start", "external:stripe"); !isCode(err, refusal.OwnerRequired) || strings.Contains(out, "nothing was written") {
		t.Fatalf("%v %q", err, out)
	}
	if _, stderr, err := w.run(t, "plan", "service/stripe", "--start", "external:stripe", "-o", "yaml"); !isCode(err, refusal.OwnerRequired) || stderr != "intent: sha256:i\n" {
		t.Fatalf("%v %q", err, stderr)
	}
}

func TestBlockPlanPrintsWrapFilesAndPerson(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	p := block.Plan{Kind: block.KindOffering, Name: "redis", Declarations: []byte("x\n"), Files: map[string][]byte{"a.json": []byte("{}")},
		NeedsPerson: []refusal.Code{refusal.DestructiveNeedsPerson}, Notes: []block.Note{{Code: refusal.AllowedListUnchecked, Path: "host", Message: "allowed list not read"}}}
	if err := printBlockPlan(cmd, viper.New(), "text", p, nil); err != nil || !strings.Contains(buf.String(), "needs a person: DestructiveNeedsPerson\n  host: allowed list not read\n") {
		t.Fatal(err, buf.String())
	}
	if v := viewOfPlan(p); v.Files["a.json"] != "{}" || len(v.Notes) != 1 {
		t.Fatal(v)
	}
	buf.Reset()
	if err := printBlockPlan(cmd, viper.New(), "yaml", block.Plan{}, nil); err != nil || buf.String() != "" {
		t.Fatal(err, buf.String())
	}
}

func TestBlockPublish(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	out, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana")
	if err != nil || out != "published oci://r/acme/pg:1.0.0@sha256:d\n" || w.published.Name != "pg" || !w.approval.Agent || w.approval.OnBehalfOf != "ana" {
		t.Fatalf("%v %q %+v", err, out, w.approval)
	}
	// Without an intent nothing is published: a person reviews the plan first.
	if _, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1"); !isCode(err, refusal.IntentRequired) {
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
	if _, _, err := w.run(t, "publish", "service", "--start", "workload:invoices", "--registry", "r", "--intent", "sha256:i"); err == nil ||
		!strings.Contains(err.Error(), "planning a workload reads the cluster: no kubeconfig") {
		t.Fatal(err)
	}
}

func TestBlockPublishPrintsTheEngineResult(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	res := &app.DeclareResult{Plan: app.DeclarePlan{Service: "invoices", AcceptCLI: "pacto declare invoices --from-draft draft-1"}, Executed: true, Draft: true,
		Tag: "draft-1", Published: "r/invoices@sha256:d"}
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, &app.BlockSeen{Declared: res}, nil); err != nil ||
		buf.String() != "wrote draft-1 (r/invoices@sha256:d): a person accepts it with pacto declare invoices --from-draft draft-1\n" {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, &app.BlockSeen{}, nil); err != nil || buf.String() != "published \n" {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	cat := &app.BlockSeen{Catalog: []app.CatalogPublished{{Name: "pg", Action: "copy", Target: "r/pg:1.0.0@sha256:a", Index: "not indexed in r/pacto-index: denied"}}}
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, cat, nil); err != nil || buf.String() != "copy pg: r/pg:1.0.0@sha256:a\n  not indexed in r/pacto-index: denied\n" {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	if err := printBlockPublished(cmd, viper.New(), "json", block.Ref{}, cat, nil); err != nil || strings.Contains(buf.String(), `"ref"`) || !strings.Contains(buf.String(), `"target": "r/pg:1.0.0@sha256:a"`) {
		t.Fatal(err, buf.String())
	}
	want := errors.New("refused")
	if err := printBlockPublished(cmd, viper.New(), "text", block.Ref{}, &app.BlockSeen{}, want); !errors.Is(err, want) {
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
	if _, err := a.caller(cmd, svc, defaultDeps(), inferred); err == nil || !strings.Contains(err.Error(), "reading the detection k8s:pacto-system/detected reads the cluster") {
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
}

const fakeRef = "oci://r/acme/offerings/pg:1.0.0@sha256:pg"

func TestBlockGet(t *testing.T) {
	w := &blockWorld{}
	ref := fakeRef
	out, _, err := w.run(t, "get", ref)
	if err != nil || out != "offering pg\n  ref: r/acme/offerings/pg:1.0.0@sha256:pg\n  signer: ana@acme.com\n  produces interface sql\n  requires external dns\n  setup steps: aws\n" {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "get", ref, "-o", "json"); err != nil || !strings.Contains(out, `"setup": [`) || !strings.Contains(out, `"inputSchema": {`) {
		t.Fatalf("%v %s", err, out)
	}
	if _, _, err = w.run(t, "get", "oci://r/acme/offerings/pg:1.0.0"); !isCode(err, refusal.BlockRefNotPinned) {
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
	if err != nil || !strings.HasPrefix(out, "r/acme/offerings/pg:1.0.0@sha256:pg: incomplete\n") || !strings.Contains(out, "   7 upgrade      not run\n") {
		t.Fatalf("%v %q", err, out)
	}
	out, _, err = w.run(t, "test", "oci://r/acme/other:1.0.0@sha256:o")
	if !isCode(err, refusal.RegistryUnreadable) || !strings.Contains(out, ": failed\n") || !strings.Contains(out, "RegistryUnreadable") {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "test", ref, "-o", "json"); err != nil || !strings.Contains(out, `"Verdict": "incomplete"`) {
		t.Fatalf("%v %s", err, out)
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

// TestDeclareSubjectsRemoved: pacto declare reads a workload; the removed
// subjects name the pacto block plan start that plans them.
func TestDeclareSubjectsRemoved(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	d := declareDeps(t, &got, declarePlanFixture(), nil, nil)
	for arg, next := range map[string]string{
		"offering:xbucket":                    "pacto block plan offering/xbucket --start inferred:<ref>",
		"template:default/springboot-service": "pacto block plan golden-path/<name> --start inferred:default/springboot-service",
		"external:stripe":                     "pacto block plan service/<name> --start external:stripe",
		"service:x":                           "pacto block plan --help",
	} {
		_, _, err := runRoot(t, d, nil, "declare", arg)
		r, ok := refusal.As(err)
		if !ok || r.Code != refusal.ArgumentInvalid || r.CLI != next {
			t.Errorf("%s: %+v", arg, r)
		}
	}
	if _, _, err := runRoot(t, d, nil, "declare", "k8s:billing/Deployment/invoices"); err != nil || got.Service != "billing/Deployment/invoices" {
		t.Fatalf("%v %+v", err, got)
	}
	help, _, _ := runRoot(t, d, nil, "declare", "--help")
	for _, gone := range []string{"offering:", "template:", "external:", "--backstage-url", "--contribution-trust"} {
		if strings.Contains(help, gone) {
			t.Errorf("help names %s", gone)
		}
	}
}

// TestBlockStartParity (CLI half): pacto declare <workload> and pacto block
// plan service --start workload:<name> plan through the same kernel and
// print the same intent digest; so do pacto claim and the external start.
func TestBlockStartParity(t *testing.T) {
	e := newDeclareE2E(t)
	reg := e.host + "/acme"
	digest := func(args ...string) string {
		t.Helper()
		out, err := e.run(t, args...)
		var doc struct {
			IntentDigest string `json:"intentDigest"`
		}
		if err != nil || json.Unmarshal([]byte(out), &doc) != nil || doc.IntentDigest == "" {
			t.Fatalf("%v %v\n%s", args, err, out)
		}
		return doc.IntentDigest
	}
	declared := digest("declare", "invoices", "--namespace", "billing", "--registry", reg, "--output-format", "json")
	planned := digest("block", "plan", "service", "--start", "workload:invoices", "--namespace", "billing", "--registry", reg, "-o", "json")
	if declared != planned {
		t.Fatalf("declare %s, block plan %s", declared, planned)
	}
	claimed := digest("claim", "stripe", "--owner", "team-platform", "--registry", reg, "--output-format", "json")
	external := digest("block", "plan", "service", "--start", "external:stripe", "--owner", "team-platform", "--registry", reg, "-o", "json")
	if claimed != external {
		t.Fatalf("claim %s, block plan %s", claimed, external)
	}
}
