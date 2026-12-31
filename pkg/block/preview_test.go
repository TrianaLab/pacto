package block

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

var previewNow = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

// vcluster is an environment offering a preview is built from.
var vcluster = contract.EnvironmentOffering{Ref: "oci://r/vcluster@sha256:ab", Compatibility: "^2.0.0", Values: map[string]any{"target": "in-cluster"}}

// TestPreviewEntry: the entry is a temporary environment named after the
// preview, ending ttl after now (4h when zero), built from the offering
// with a copy of its values; a ttl out of bounds, a malformed id or an
// offering without ref or compatibility is ArgumentInvalid.
func TestPreviewEntry(t *testing.T) {
	e, err := PreviewEntry("ab12", vcluster, 0, previewNow)
	want := map[string]any{"name": "preview-ab12", "lifetime": "temporary", "expires": "2026-12-13T14:00:00Z",
		"offering": map[string]any{"ref": vcluster.Ref, "compatibility": "^2.0.0", "values": map[string]any{"target": "in-cluster"}}}
	if err != nil || !reflect.DeepEqual(e, want) {
		t.Fatalf("%v %#v", err, e)
	}
	e["offering"].(map[string]any)["values"].(map[string]any)["target"] = "x"
	if vcluster.Values["target"] != "in-cluster" {
		t.Fatal("the entry shares the offering's values")
	}
	if e, _ := PreviewEntry("ab12", contract.EnvironmentOffering{Ref: "r", Compatibility: "*"}, time.Hour, previewNow); e["offering"].(map[string]any)["values"] != nil {
		t.Fatalf("no values: %v", e)
	}
	for _, bad := range []struct {
		id  string
		o   contract.EnvironmentOffering
		ttl time.Duration
	}{{"AB", vcluster, time.Hour}, {"", vcluster, time.Hour}, {"ab", vcluster, time.Minute}, {"ab", vcluster, 73 * time.Hour},
		{"ab", contract.EnvironmentOffering{Ref: "r"}, time.Hour}, {"ab", contract.EnvironmentOffering{Compatibility: "*"}, time.Hour}} {
		if _, err := PreviewEntry(bad.id, bad.o, bad.ttl, previewNow); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

// TestPreviewIDNamesThePreview: the id is made from what runs and the change
// set, and a start with no change set takes one from its start and intents.
func TestPreviewIDNamesThePreview(t *testing.T) {
	// the id is made from what runs and the change set: the same plans under the same change set name the same
	// preview, so a drafted preview's environment is the one its acceptCommand starts (r16 C21); another change
	// set or other plans another one
	a := []Plan{{IntentDigest: "sha256:a"}}
	id := PreviewID(a, "cs-1")
	if !previewID.MatchString(id) || len(id) != 8 || PreviewEnvironment(id) != "preview-"+id || PreviewID(a, "cs-1") != id {
		t.Fatal(id)
	}
	if PreviewID(a, "cs-2") == id || PreviewID([]Plan{{IntentDigest: "sha256:b"}}, "cs-1") == id {
		t.Fatal("another change set or other plans name the same preview")
	}
	// a start with no change set named takes one from the start and the intents: a replay names the same one
	if cs := PreviewChangeSet([]string{"sha256:a"}, previewNow); cs != PreviewChangeSet([]string{"sha256:a"}, previewNow) || !strings.HasPrefix(cs, "cs-") ||
		cs == PreviewChangeSet([]string{"sha256:a"}, previewNow.Add(time.Second)) {
		t.Fatal(cs)
	}
}

// TestSemverIDDrawsAgain: an id of digits alone with a leading zero is no
// semver pre-release identifier, so the next one is taken.
func TestSemverIDDrawsAgain(t *testing.T) {
	draws := []string{"01503642", "0150364a"}
	if id := semverID(func() string { d := draws[0]; draws = draws[1:]; return d }); id != "0150364a" {
		t.Errorf("got %s, want the second draw", id)
	}
	// change sets whose first hash is such an id are hashed again (one in
	// about 400): every id names a valid preview version
	for i := range 4000 {
		id := PreviewID(nil, strconv.Itoa(i))
		if _, err := semver.Parse(PreviewVersion("1.0.0", "", id, false), semver.Strict); err != nil {
			t.Fatal(err)
		}
	}
}

// edit is the reviewed edit of invoices' summary.
func edit() Change {
	return Change{Kind: KindService, Name: "invoices", Registry: "r", Edit: &Edit{Set: map[string]any{"summary": "s", "add_environments": []any{"pr-1"}}}}
}

// TestPreviewChangesRefuses: a block of another kind, a delete, a new
// service that sets fields, an inferred start, an accept, an edit that sets
// nothing and an inferred golden path are refused at their index.
func TestPreviewChangesRefuses(t *testing.T) {
	entry := map[string]any{"name": "preview-ab"}
	for i, bad := range []Change{
		{Kind: KindOffering, Name: "pg"},
		{Kind: KindService, Name: "x", Action: ActionDelete},
		{Kind: KindService, Name: "x", Start: &Start{Scratch: &Scratch{}}, Edit: &Edit{Set: map[string]any{"summary": "s"}}},
		{Kind: KindService, Name: "x", Start: &Start{Inferred: &Ref{}}},
		{Kind: KindService, Name: "x", Edit: &Edit{Set: map[string]any{"summary": "s"}, Accept: []AcceptRange{}}},
		{Kind: KindService, Name: "x", Edit: &Edit{Set: map[string]any{"summary": "s"}, Vulnerability: &AcceptVulnerability{}}},
		{Kind: KindService, Name: "x"},
		{Kind: KindGoldenPath, Name: "x", Start: &Start{Inferred: &Ref{}}},
	} {
		if _, err := PreviewChanges([]Change{edit(), bad}, "ab", entry); !isCode(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "changes[1]") {
			t.Errorf("%d: %v", i, err)
		}
	}
}

// TestPreviewChanges: each edit of a published service, new service and
// service created from a golden path gets the entry added to its
// add_environments and the preview's id, leaving the reviewed change as it
// was (TestPreviewChangesRefuses has the changes refused).
func TestPreviewChanges(t *testing.T) {
	gp := Change{Kind: KindGoldenPath, Name: "gw", Start: &Start{GoldenPath: &Ref{Repo: "r/shared-gateway"}}, Edit: &Edit{Values: map[string]any{"pg": map[string]any{}}}}
	reviewed := []Change{edit(), {Kind: KindService, Name: "orders", Start: &Start{Revision: &Ref{Digest: "sha256:1"}}, Edit: &Edit{Set: map[string]any{"summary": "o"}}},
		{Kind: KindService, Name: "new", Start: &Start{Scratch: &Scratch{}}}, gp,
		{Kind: KindService, Name: "w", Start: &Start{Workload: new(string)}, Edit: &Edit{}},
		{Kind: KindService, Name: "x", Start: &Start{External: &ExternalRef{}}}}
	before := edit()
	entry := map[string]any{"name": "preview-ab"}
	out, err := PreviewChanges(reviewed, "ab", entry)
	if err != nil || len(out) != 6 || out[0].Preview != "ab" || !reflect.DeepEqual(out[0].Edit.Set["add_environments"], []any{"pr-1", entry}) ||
		out[0].Edit.Set["summary"] != "s" || !reflect.DeepEqual(out[1].Edit.Set["add_environments"], []any{entry}) {
		t.Fatalf("%v %+v", err, out)
	}
	for _, c := range out[2:] {
		if c.Preview != "ab" || !reflect.DeepEqual(c.Edit.Set, map[string]any{"add_environments": []any{entry}}) {
			t.Fatalf("%+v %+v", c, c.Edit)
		}
	}
	if out[3].Edit.Values == nil || gp.Edit.Set != nil {
		t.Fatalf("the golden path's values: %+v %+v", out[3].Edit, gp.Edit)
	}
	if !reflect.DeepEqual(reviewed[0], before) || reviewed[1].Preview != "" || reviewed[2].Edit != nil {
		t.Fatalf("the reviewed change moved: %+v", reviewed[0].Edit)
	}
}

// TestPreviewEligible: a preview's revision runs only in its own
// environment, its discard nowhere, any other revision anywhere; tags
// without previews keep every other version.
func TestPreviewEligible(t *testing.T) {
	for _, c := range []struct {
		version, env string
		want         bool
	}{{"1.0.0", "prod", true}, {"1.0.0-rc.1", "prod", true}, {"1.0.0-preview.ab", "prod", false}, {"1.0.0-preview.ab", "preview-ab", true},
		{"1.0.0-preview.ab", "preview-cd", false}, {"1.0.0-preview.ab.discarded", "preview-ab", false}} {
		if got := PreviewEligible(c.version, c.env); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	tags := []string{"1.0.0", "1.1.0-preview.ab", "1.1.0-preview.ab.discarded", "1.1.0-rc.1", "latest"}
	if got := WithoutPreviews(tags); !reflect.DeepEqual(got, []string{"1.0.0", "1.1.0-rc.1", "latest"}) || len(tags) != 5 {
		t.Fatal(got)
	}
}

// TestPreviewVersion: a preview publishes a prerelease of the version the
// edit publishes, its prerelease and build dropped; its discard publishes
// right after the preview revision it edits. PreviewOf reads the id back.
func TestPreviewVersion(t *testing.T) {
	for _, c := range []struct {
		version, from, want string
		extend              bool
	}{
		{"0.3.1", "0.3.0", "0.3.1-preview.ab", false},
		{"1.0.0-rc.1+b", "0.9.0", "1.0.0-preview.ab", false},
		{"0.3.2", "0.3.1-preview.ab", "0.3.1-preview.ab.discarded", false},
		{"0.3.2", "0.3.1-preview.cd", "0.3.2-preview.ab", false},
		{"0.3.2", "0.3.1-preview.ab", "0.3.1-preview.ab.1", true},
		{"0.3.2", "0.3.1-preview.ab.9", "0.3.1-preview.ab.10", true},
		{"0.3.2", "0.3.1-preview.ab.2", "0.3.1-preview.ab.2.discarded", false},
		{"0.3.2", "0.3.1-preview.ab.discarded", "0.3.2-preview.ab", true},
	} {
		if got := PreviewVersion(c.version, c.from, "ab", c.extend); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	for v, want := range map[string]string{"0.3.1-preview.ab": "ab", "0.3.1-preview.ab.discarded": "ab", "0.3.1-preview.ab.3": "ab", "0.3.1-preview.ab.3.discarded": "ab"} {
		if id, ok := PreviewOf(v); !ok || id != want {
			t.Errorf("%s: %s %v", v, id, ok)
		}
	}
	if !PreviewEligible("1.0.0-preview.ab.2", "preview-ab") || PreviewEligible("1.0.0-preview.ab.2.discarded", "preview-ab") {
		t.Error("an extended revision runs in its environment, its discard nowhere")
	}
	for _, v := range []string{"0.3.1", "0.3.1-pr.1", "0.3.1-preview.A!", "0.3.1-preview.ab.01"} {
		if _, ok := PreviewOf(v); ok {
			t.Errorf("%s reads as a preview", v)
		}
	}
}

// TestDiscardChange: the discard of a preview revision edits that revision,
// pinned by digest, removing the preview's environment; a ref that names no
// preview revision by digest is ArgumentInvalid.
func TestDiscardChange(t *testing.T) {
	c, err := DiscardChange(ParseRef("oci://reg/acme/invoices:0.3.1-preview.ab@sha256:9"))
	want := Change{Kind: KindService, Name: "invoices", Registry: "reg/acme", Start: &Start{Revision: &Ref{Repo: "reg/acme/invoices", Digest: "sha256:9"}},
		Preview: "ab", Edit: &Edit{Set: map[string]any{"remove_environments": []any{"preview-ab"}}}}
	if err != nil || !reflect.DeepEqual(c, want) {
		t.Fatalf("%v %+v", err, c)
	}
	for _, bad := range []string{"reg/acme/invoices:0.3.1@sha256:9", "reg/acme/invoices:0.3.1-preview.ab", "reg/acme/invoices:0.3.1-preview.ab.discarded@sha256:9"} {
		if _, err := DiscardChange(ParseRef(bad)); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
		if _, err := ExtendChange(ParseRef(bad), "2026-12-13T12:00:00Z"); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("extend %s: %v", bad, err)
		}
	}
	if PreviewExtends(c) || PreviewExtends(Change{}) {
		t.Fatal("a discard reads as an extend")
	}
}

// TestExtendChange: the extend of a preview revision edits that revision,
// pinned by digest, moving the preview environment's expires.
func TestExtendChange(t *testing.T) {
	c, err := ExtendChange(ParseRef("oci://reg/acme/invoices:0.3.1-preview.ab.1@sha256:9"), "2026-12-13T12:00:00Z")
	want := Change{Kind: KindService, Name: "invoices", Registry: "reg/acme", Start: &Start{Revision: &Ref{Repo: "reg/acme/invoices", Digest: "sha256:9"}},
		Preview: "ab", Edit: &Edit{Set: map[string]any{"set_environment_expires": []any{map[string]any{"name": "preview-ab", "expires": "2026-12-13T12:00:00Z"}}}}}
	if err != nil || !reflect.DeepEqual(c, want) || !PreviewExtends(c) {
		t.Fatalf("%v %+v", err, c)
	}
}

// TestExtendPreview: an extend plans each ref's extend to ttl after now and
// publishes them in order, answering the new end; a ttl out of bounds or a
// bad ref publishes nothing.
func TestExtendPreview(t *testing.T) {
	var planned []Change
	plan := func(c Change) (Plan, error) {
		planned = append(planned, c)
		return Plan{Kind: c.Kind, Name: c.Name, Change: c}, nil
	}
	publish := func(_ int, p Plan) (Ref, error) {
		return Ref{Repo: "r/" + p.Name, Version: "0.3.1-preview.ab.1", Digest: "sha256:e"}, nil
	}
	x, err := ExtendPreview([]string{"oci://r/invoices:0.3.1-preview.ab@sha256:9"}, 2*time.Hour, previewNow, plan, publish)
	if err != nil || x.Expires != "2026-12-13T12:00:00Z" || len(x.Steps) != 1 || x.Steps[0].Ref != "oci://r/invoices:0.3.1-preview.ab.1@sha256:e" || !PreviewExtends(planned[0]) {
		t.Fatalf("%v %+v", err, x)
	}
	if _, err := ExtendPreview([]string{"oci://r/invoices:0.3.1-preview.ab@sha256:9"}, time.Minute, previewNow, plan, publish); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatalf("ttl: %v", err)
	}
	if _, err := ExtendPreview(nil, time.Hour, previewNow, plan, publish); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatalf("no refs: %v", err)
	}
}

// TestRunPreview: a preview plans each derived change and publishes them in
// order, answering its id, environment, end, change set, steps and the
// reviewed intent digests; a bad entry, a change it cannot run or a plan
// that fails publishes nothing.
// TestRunPreviewRefuses: a ttl out of bounds and a change no preview runs
// are refused, and a plan that fails publishes nothing.
func TestRunPreviewRefuses(t *testing.T) {
	reviewed := []Plan{{Kind: KindService, Change: edit(), IntentDigest: "sha256:reviewed"}}
	plan := func(_ int, c Change) (Plan, error) { return Plan{Kind: c.Kind, Name: c.Name, Change: c}, nil }
	var published []Plan
	publish := func(_ int, p Plan) (Ref, error) { published = append(published, p); return Ref{}, nil }
	if _, err := RunPreview(reviewed, vcluster, time.Minute, "cs-1", previewNow, plan, publish); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatalf("ttl: %v", err)
	}
	if _, err := RunPreview([]Plan{{Kind: KindOffering}}, vcluster, 0, "cs-1", previewNow, plan, publish); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatalf("an offering: %v", err)
	}
	published = nil
	boom := errors.New("boom")
	if _, err := RunPreview(reviewed, vcluster, 0, "cs-1", previewNow, func(int, Change) (Plan, error) { return Plan{}, boom }, publish); !errors.Is(err, boom) || published != nil {
		t.Fatalf("a failed plan: %v %v", err, published)
	}
	// a value of the environment offering the preview lacks names the flag that sets it (cold test r17 M12)
	missing := refusal.New(refusal.ParameterRequired, "environments[0].offering.values.class", "values.class is required")
	_, err := RunPreview(reviewed, vcluster, 0, "cs-1", previewNow, func(int, Change) (Plan, error) { return Plan{}, missing }, publish)
	if r, _ := refusal.As(err); r == nil || r.CLI != `pass the preview's --values '{"class":"<value>"}'` || !strings.Contains(r.MCP, `preview.values {"class"`) {
		t.Fatalf("a missing preview value: %+v", r)
	}
	other := refusal.New(refusal.ParameterRequired, "configurations.db.values.class", "values.class is required")
	if _, err := RunPreview(reviewed, vcluster, 0, "cs-1", previewNow, func(int, Change) (Plan, error) { return Plan{}, other }, publish); err != other || other.CLI == "" || strings.Contains(other.CLI, "--values") {
		t.Fatalf("a service value: %v %q", err, other.CLI)
	}
}

func TestRunPreview(t *testing.T) {
	reviewed := []Plan{{Kind: KindService, Change: edit(), IntentDigest: "sha256:reviewed"}}
	var planned []Change
	plan := func(_ int, c Change) (Plan, error) {
		planned = append(planned, c)
		return Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: "sha256:preview"}, nil
	}
	var published []Plan
	publish := func(_ int, p Plan) (Ref, error) {
		published = append(published, p)
		return Ref{Repo: "r/invoices", Version: "0.3.1-preview." + p.Change.Preview, Digest: "sha256:9"}, nil
	}
	pv, err := RunPreview(reviewed, vcluster, time.Hour, "cs-1", previewNow, plan, publish)
	if err != nil || pv.Environment != "preview-"+pv.ID || pv.Expires != "2026-12-13T11:00:00Z" || pv.ChangeSet != "cs-1" ||
		!reflect.DeepEqual(pv.Reviewed, []string{"sha256:reviewed"}) || len(pv.Steps) != 1 || pv.Steps[0].Status != StepPublished ||
		pv.Steps[0].Ref != "oci://r/invoices:0.3.1-preview."+pv.ID+"@sha256:9" || planned[0].Preview != pv.ID || published[0].IntentDigest != "sha256:preview" {
		t.Fatalf("%v %+v", err, pv)
	}
	if reviewed[0].IntentDigest != "sha256:reviewed" || reviewed[0].Change.Preview != "" {
		t.Fatal("the reviewed plan moved")
	}
}

// TestDiscardPreview: a discard plans each ref's discard and publishes them
// in order; no ref, too many, a ref that names no preview revision or a
// failed plan publishes nothing.
func TestDiscardPreview(t *testing.T) {
	plan := func(c Change) (Plan, error) {
		return Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: "sha256:d"}, nil
	}
	publish := func(_ int, p Plan) (Ref, error) {
		return Ref{Repo: "r/" + p.Name, Version: "x", Digest: "sha256:e"}, nil
	}
	steps, err := DiscardPreview([]string{"oci://r/invoices:0.3.1-preview.ab@sha256:9"}, plan, publish)
	if err != nil || len(steps) != 1 || steps[0].Name != "invoices" || steps[0].Status != StepPublished {
		t.Fatalf("%v %+v", err, steps)
	}
	boom := errors.New("boom")
	for _, c := range []struct {
		refs []string
		plan func(Change) (Plan, error)
	}{{nil, plan}, {make([]string, MaxPublishSet+1), plan}, {[]string{"r/invoices:1.0.0@sha256:9"}, plan},
		{[]string{"r/invoices:0.3.1-preview.ab@sha256:9"}, func(Change) (Plan, error) { return Plan{}, boom }}} {
		if _, err := DiscardPreview(c.refs, c.plan, publish); err == nil {
			t.Errorf("%v: no error", c.refs)
		}
	}
}

// TestPreviewable: the rule PreviewChanges refuses by, as every surface
// that offers a preview asks it.
func TestPreviewable(t *testing.T) {
	if !Previewable(Change{Kind: KindService, Start: &Start{Scratch: &Scratch{}}}) || Previewable(Change{Kind: KindOffering}) {
		t.Fatal("a new service previews and an offering does not")
	}
}

// TestPreviewRefusesACheckout (cold test r13 B3): a preview runs a
// revision the registry holds, so a checkout's change is refused with the
// way forward and never written.
func TestPreviewRefusesACheckout(t *testing.T) {
	for _, name := range []string{".", "./payments-webhooks", "../pay", "/abs/pay"} {
		c := Change{Kind: KindService, Name: name, Edit: &Edit{Set: map[string]any{"summary": "x"}}}
		_, err := PreviewChanges([]Change{c}, "ab", map[string]any{"name": "preview-ab"})
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Message, "checkout") || r.CLI != "pacto publish "+name || Previewable(c) {
			t.Fatalf("%s: %v", name, err)
		}
		if err := CheckPreviewable([]Plan{{Change: Change{Kind: KindService, Name: "ok", Edit: &Edit{Set: map[string]any{"summary": "x"}}}}, {Change: c}}); err == nil || !strings.Contains(err.Error(), "changes[1]") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// TestPreviewShapesEveryStart (cold test r13 B4): every start a preview
// runs passes its kind's edit paths with the preview's environment, a
// golden path's included, while the same key outside a preview is still
// refused on a golden path.
func TestPreviewShapesEveryStart(t *testing.T) {
	gp, w := &Ref{Repo: "r/shared-gateway", Digest: "sha256:1"}, "billing/invoices"
	for _, c := range []Change{
		{Kind: KindService, Name: "a", Start: &Start{Scratch: &Scratch{}}},
		{Kind: KindService, Name: "b", Start: &Start{Workload: &w}},
		{Kind: KindService, Name: "c", Start: &Start{External: &ExternalRef{Identity: "stripe"}}},
		{Kind: KindGoldenPath, Name: "d", Start: &Start{GoldenPath: gp}},
	} {
		cs, err := PreviewChanges([]Change{c}, "ab", map[string]any{"name": "preview-ab"})
		if err != nil || CheckPreviewable([]Plan{{Change: c}}) != nil || CheckPreviewable(nil) == nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		spec := specOf(c.Kind)
		if r := shapeOf(spec, cs[0]); r != nil {
			t.Fatalf("%s: %v", c.Name, r)
		}
	}
	spec := specOf(KindGoldenPath)
	plain := Change{Kind: KindGoldenPath, Name: "d", Start: &Start{GoldenPath: gp}, Edit: &Edit{Set: map[string]any{"add_environments": []any{}}}}
	if r := shapeOf(spec, plain); r == nil {
		t.Fatal("a golden path took add_environments outside a preview")
	}
}

// TestDraftedSteps: an agent's steps never read published.
func TestDraftedSteps(t *testing.T) {
	in := []PublishStep{{Status: StepPublished}, {Status: StepFailed}, {Status: StepSkipped}}
	out := Drafted(in)
	if out[0].Status != StepDrafted || out[1].Status != StepFailed || out[2].Status != StepSkipped || in[0].Status != StepPublished {
		t.Fatalf("%+v %+v", out, in)
	}
}

// TestPreviewAsAnswered (cold test r15 M19): a preview that only drafted
// its steps answers no end, since its lifetime counts from the person's
// start; one that published keeps it.
func TestPreviewAsAnswered(t *testing.T) {
	pv := Preview{Environment: "preview-a", Expires: "2026-12-21T12:00:00Z", TTLMinutes: 60, Steps: []PublishStep{{Status: StepDrafted}}}
	if got := pv.AsAnswered(); got.Expires != "" || !got.DraftedOnly() || !strings.Contains(DraftedPreviewNote(got), "lives 60 minutes from then") {
		t.Fatalf("%+v", got)
	}
	pv.Steps = []PublishStep{{Status: StepPublished}}
	if got := pv.AsAnswered(); got.Expires == "" || got.DraftedOnly() {
		t.Fatalf("%+v", got)
	}
}

// TestPreviewLifetimeAnswersOnlyForItself (unified audit R12-07, RC86): an
// extend or a discard of a live preview revision plans only its lifetime
// edit: a route whose gateway the registry does not hold, which a new
// revision is refused for, never refuses the extend; the same revision
// planned as an ordinary edit still is.
func TestPreviewLifetimeAnswersOnlyForItself(t *testing.T) {
	ref := ParseRef("oci://reg.io/acme/orders:1.0.0-preview.ab@sha256:" + strings.Repeat("a", 64))
	ext, err := ExtendChange(ref, "2030-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	dis, err := DiscardChange(ref)
	if err != nil {
		t.Fatal(err)
	}
	if !PreviewLifetime(ext) || !PreviewLifetime(dis) {
		t.Fatal("extend and discard are lifetime edits")
	}
	other := ext
	other.Edit = &Edit{Set: map[string]any{previewExpires: ext.Edit.Set[previewExpires]}, Values: map[string]any{"x": 1}}
	setsMore := ext
	setsMore.Edit = &Edit{Set: map[string]any{previewExpires: ext.Edit.Set[previewExpires], "x": 1}}
	if PreviewLifetime(other) || PreviewLifetime(setsMore) || PreviewLifetime(Change{Kind: KindService, Name: "orders"}) {
		t.Fatal("an edit that sets more, or no preview, is no lifetime edit")
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService("nowhere", "internal")}}, Registry: gatewayRegistry()})
	for name, c := range map[string]Change{"extend": ext, "discard": dis} {
		if p, err := k.PlanChange(t.Context(), c); err != nil || slices.ContainsFunc(p.Refusals, func(r refusal.Refusal) bool { return r.Code == refusal.GatewayUnknown }) {
			t.Fatalf("%s reported another block's refusal: %+v %v", name, p.Refusals, err)
		}
	}
	if _, err := planRoute(t, gatewayRegistry(), routeService("nowhere", "internal")); !refusedWith(err, refusal.GatewayUnknown) {
		t.Fatalf("an ordinary plan still refuses the gateway: %v", err)
	}
	kept := lifetimeRefusals([]refusal.Refusal{{Code: refusal.GatewayUnknown, Path: "configurations.r.values.gateway"}, {Code: refusal.ArgumentInvalid, Path: "environments.preview-ab.expires"}})
	if len(kept) != 1 || kept[0].Path != "environments.preview-ab.expires" {
		t.Fatalf("%+v", kept)
	}
}

// TestPreviewRefusesACatalogContract: a service change whose contract is an offering, an interface or an adapter is a
// catalog block, refused before the preview reads anything by the rule an offering kind is refused by, never later at
// an environment its reviewer never wrote (a demo preview of postgresql said ContractInvalid at environments[0]).
func TestPreviewRefusesACatalogContract(t *testing.T) {
	edit := Change{Kind: KindService, Name: "postgresql", Edit: &Edit{Set: map[string]any{"summary": "x"}}}
	for kind, decl := range map[string]string{
		"offering":  "pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.2.1, offering: postgresql}\n",
		"adapter":   "pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.2.1, implements: {ref: \"oci://r/i:1.0.0\", adapter: cnpg}}\n",
		"interface": gatewayIface,
	} {
		err := CheckPreviewable([]Plan{{Change: edit, Declarations: []byte(decl)}})
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "changes[0]" || !strings.Contains(r.Message, kind+" postgresql publishes first") {
			t.Errorf("%s: %v", kind, err)
		}
	}
	if err := CheckPreviewable([]Plan{{Change: edit, Declarations: []byte("pactoVersion: \"2.6\"\nservice: {name: pay, version: 1.0.0}\n")}}); err != nil {
		t.Errorf("a service previews: %v", err)
	}
}

// TestPreviewPlanRefusesACatalogContract: the kernel plans every preview (each surface's reviewed plans carry no
// declarations), so a preview change whose planner drafts a catalog contract is refused there by the same rule.
func TestPreviewPlanRefusesACatalogContract(t *testing.T) {
	decl := "pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.2.1, offering: postgresql}\n"
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}})
	cs, err := PreviewChanges([]Change{{Kind: KindService, Name: "postgresql", Edit: &Edit{Set: map[string]any{"summary": "x"}}}}, "ab12", map[string]any{"name": "preview-ab12"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = k.PlanChange(t.Context(), cs[0])
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Message, "offering postgresql publishes first") {
		t.Fatalf("%v", err)
	}
}

// EditSet is the edit its author set: a preview's own environment is never part of it, so a blank start's edit and the
// preview add the preview's environment once between them (TestSeedServesTheStarterCatalog: preview-<id> declared twice).
func TestEditSetLeavesThePreviewsEnvironmentOut(t *testing.T) {
	if EditSet(Change{}) != nil {
		t.Error("no edit: no fields")
	}
	set := map[string]any{"interfaces": []any{"api"}, previewEnvironmentsKey: []any{map[string]any{"name": "dev"}}}
	if got := EditSet(Change{Edit: &Edit{Set: set}}); !reflect.DeepEqual(got, set) {
		t.Errorf("no preview: every field is the author's, got %v", got)
	}
	got := EditSet(Change{Edit: &Edit{Set: set}, Preview: "ab12"})
	if _, ok := got[previewEnvironmentsKey]; ok || len(got) != 1 || len(set) != 2 {
		t.Errorf("a preview's environment is its own, never the edit's, and the change keeps it: got %v, set %v", got, set)
	}
}

// Repository is the repository a change's block lives at: the kernel's answer when it read one, else the registry's own.
func TestChangeRepository(t *testing.T) {
	c := Change{Kind: KindService, Registry: "ghcr.io/acme", Name: "pay"}
	if got := c.Repository(); got != repoOf(KindService, "ghcr.io/acme", "pay") {
		t.Errorf("no kernel answer: %q", got)
	}
	c.repo = "ghcr.io/acme/teams/pay"
	if got := c.Repository(); got != "ghcr.io/acme/teams/pay" {
		t.Errorf("the kernel's answer: %q", got)
	}
}
