package block

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCheckChangeSet: an empty id names none, a well-formed one passes, and
// one too long or with a character outside its form is ArgumentInvalid at
// changeSet; a fresh id is well formed.
func TestCheckChangeSet(t *testing.T) {
	for _, ok := range []string{"", "cs-1", "canvas.2026-12-13_a", strings.Repeat("a", MaxChangeSet), NewChangeSet()} {
		if err := CheckChangeSet(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{strings.Repeat("a", MaxChangeSet+1), "-lead", "a b", "a/b", "é"} {
		if r, ok := refusal.As(CheckChangeSet(bad)); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "changeSet" {
			t.Errorf("%q: %v", bad, r)
		}
	}
	if a, b := NewChangeSet(), NewChangeSet(); a == b || !strings.HasPrefix(a, "cs-") {
		t.Fatal(a, b)
	}
	// a change set at an instant is well formed, the same at the same instant and another at another (r16 C21)
	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if a := ChangeSetAt(at); CheckChangeSet(a) != nil || a != ChangeSetAt(at) || a == ChangeSetAt(at.Add(time.Nanosecond)) || len(a) != len(NewChangeSet()) {
		t.Fatal(a)
	}
}

// TestKernelPublishRefusesAMalformedChangeSet: the kernel refuses a change
// set id out of form before it writes anything, and passes a good one to the
// planner with the approval.
func TestKernelPublishRefusesAMalformedChangeSet(t *testing.T) {
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}})
	p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "invoices"})
	if _, err := k.Publish(t.Context(), p, Approval{ChangeSet: "a b"}); err == nil || len(pl.approvals) != 0 {
		t.Fatalf("%v %v", err, pl.approvals)
	}
	if _, err := k.Publish(t.Context(), p, Approval{ChangeSet: "cs-1"}); err != nil || pl.approvals[0].ChangeSet != "cs-1" {
		t.Fatalf("%v %v", err, pl.approvals)
	}
}

// TestPublishSet: the blocks publish in dependency order, kinds of one rank
// in the order given and an unknown kind last; the first failure stops the
// rest, and a retry from the failed step skips what landed and resumes.
// stepStatus is each step as name=status.
func stepStatus(steps []PublishStep) (out []string) {
	for _, s := range steps {
		out = append(out, s.Name+"="+s.Status)
	}
	return out
}

// TestPublishSetResumes: a set resumed at the failed step skips the steps
// before it, and a step that writes nothing fails with no code.
func TestPublishSetResumes(t *testing.T) {
	plans := []Plan{{Kind: KindStage, Name: "web-prod"}, {Kind: KindService, Name: "gateway"}, {Kind: KindService, Change: Change{Name: "checkout"}},
		{Kind: "custom", Name: "x"}, {Kind: KindOffering, Name: "postgresql"}, {Kind: KindLadder, Name: "web"}, {Kind: KindPolicy, Name: "p"}}
	var seen []string
	fail := "checkout"
	publish := func(i int, p Plan) (Ref, error) {
		name := plans[i].Name + plans[i].Change.Name
		seen = append(seen, name)
		if name == fail {
			return Ref{}, refusal.New(refusal.PlanStale, "intentDigest", "moved")
		}
		return Ref{Repo: "r/" + name, Version: "1.0.0", Digest: "sha256:" + name}, nil
	}
	seen, fail = nil, ""
	steps, _ := PublishSet(plans, 3, func(i int, p Plan) (Ref, error) {
		if _, err := publish(i, p); err != nil {
			return Ref{}, err
		}
		return Ref{}, errors.New("no write")
	})
	if !slices.Equal(seen, []string{"checkout"}) || steps[3].Code != "" || steps[4].Status != StepSkipped {
		t.Fatalf("%v %+v", seen, steps)
	}
	seen = nil
	steps, _ = PublishSet(plans, 3, publish)
	if !slices.Equal(seen, []string{"checkout", "p", "web-prod", "x"}) || steps[0].Status != StepSkipped || steps[6].Status != StepPublished {
		t.Fatalf("%v %+v", seen, steps)
	}
}

func TestPublishSet(t *testing.T) {
	plans := []Plan{{Kind: KindStage, Name: "web-prod"}, {Kind: KindService, Name: "gateway"}, {Kind: KindService, Change: Change{Name: "checkout"}},
		{Kind: "custom", Name: "x"}, {Kind: KindOffering, Name: "postgresql"}, {Kind: KindLadder, Name: "web"}, {Kind: KindPolicy, Name: "p"}}
	var seen []string
	fail := "checkout"
	publish := func(i int, p Plan) (Ref, error) {
		name := plans[i].Name + plans[i].Change.Name
		seen = append(seen, name)
		if name == fail {
			return Ref{}, refusal.New(refusal.PlanStale, "intentDigest", "moved")
		}
		return Ref{Repo: "r/" + name, Version: "1.0.0", Digest: "sha256:" + name}, nil
	}
	steps, err := PublishSet(plans, 0, publish)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"web", "postgresql", "gateway", "checkout"}
	if !slices.Equal(seen, want) {
		t.Fatalf("published %v, want %v", seen, want)
	}
	if got := stepStatus(steps); !slices.Equal(got, []string{"web=published", "postgresql=published", "gateway=published", "checkout=failed", "p=skipped", "web-prod=skipped", "x=skipped"}) {
		t.Fatal(got)
	}
	if s, f := steps[0], steps[3]; s.Ref != "oci://r/web:1.0.0@sha256:web" || s.Digest != "sha256:web" || f.Code != refusal.PlanStale || f.Error == "" || f.Ref != "" {
		t.Fatalf("%+v %+v", s, f)
	}
}

// TestPublishSetBounds: no plans, too many, or a resume point outside the
// steps is ArgumentInvalid and publishes nothing.
func TestPublishSetBounds(t *testing.T) {
	never := func(int, Plan) (Ref, error) { t.Fatal("published"); return Ref{}, nil }
	for _, c := range []struct {
		plans []Plan
		from  int
	}{{nil, 0}, {make([]Plan, MaxPublishSet+1), 0}, {make([]Plan, 2), 2}, {make([]Plan, 2), -1}} {
		if _, err := PublishSet(c.plans, c.from, never); err == nil {
			t.Errorf("%d plans from %d published", len(c.plans), c.from)
		}
	}
}

// TestCheckInterfaces: inline interfaces within bounds pass; too many, an
// unnamed or repeated name, a port outside 1 to 65535 or a protocol other
// than http or grpc is ArgumentInvalid at its field.
func TestCheckInterfaces(t *testing.T) {
	if err := CheckInterfaces("f", []InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}, {Name: "rpc", Port: 65535, Protocol: "grpc"}}); err != nil {
		t.Fatal(err)
	}
	many := make([]InlineInterface, MaxInlineInterfaces+1)
	for _, c := range []struct {
		in   []InlineInterface
		path string
	}{
		{many, "f"},
		{[]InlineInterface{{Name: "", Port: 1, Protocol: "http"}}, "f[0].name"},
		{[]InlineInterface{{Name: "a", Port: 1, Protocol: "http"}, {Name: "a", Port: 2, Protocol: "http"}}, "f[1].name"},
		{[]InlineInterface{{Name: "a", Port: 65536, Protocol: "http"}}, "f[0].port"},
		{[]InlineInterface{{Name: "a", Port: 1, Protocol: "tcp"}}, "f[0].protocol"},
	} {
		if r, ok := refusal.As(CheckInterfaces("f", c.in)); !ok || r.Path != c.path {
			t.Errorf("%v: %v", c.in, r)
		}
	}
}

// TestStartInlineInterfaces: a scratch and an external start carry the
// interfaces they name inline.
func TestStartInlineInterfaces(t *testing.T) {
	c, err := ChangeArgs{Kind: "service", Start: []byte(`{"scratch":{"interfaces":[{"name":"api","port":8080,"protocol":"http"}],"domain":"shop"}}`)}.Change()
	if err != nil || len(c.Start.Scratch.Interfaces) != 1 || c.Start.Scratch.Interfaces[0].Port != 8080 || c.Start.Scratch.Domain != "shop" {
		t.Fatalf("%+v %v", c.Start, err)
	}
	c, err = ChangeArgs{Kind: "service", Start: []byte(`{"external":{"identity":"stripe","interfaces":[{"name":"api","port":443,"protocol":"http"}]}}`)}.Change()
	if err != nil || len(c.Start.External.Interfaces) != 1 || c.Start.External.Interfaces[0].Name != "api" {
		t.Fatalf("%+v %v", c.Start, err)
	}
}

// TestDraftTagged (cold test r14): a step written under a draft tag is
// drafted, never published; a version stays published.
func TestDraftTagged(t *testing.T) {
	got := DraftTagged([]PublishStep{{Status: StepPublished, Ref: "oci://reg.io/acme/orders:draft-1@sha256:d"}, {Status: StepPublished, Ref: "oci://reg.io/acme/orders:1.0.0@sha256:d"}, {Status: StepFailed}}, "draft-")
	if got[0].Status != StepDrafted || got[1].Status != StepPublished || got[2].Status != StepFailed {
		t.Fatalf("%+v", got)
	}
}
