package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoAcceptMatchesApp: the tab's offering planner refuses what the
// app's planner refuses, with the same code and in the same order, for
// every input the app judges before it reads a registry: no version, a
// version that is no release, a source that is no contribution. The app's
// declare registry holds nothing, so the kernel's name check passes offline.
func TestDemoAcceptMatchesApp(t *testing.T) {
	k := app.NewService(&testutil.MockBundleStore{}, nil).BlockKernel()
	ctx := app.WithBlockCaller(t.Context(), app.BlockCaller{Declare: app.DeclareRequest{Store: emptyRegistry{}}})
	bucket := demoOfferingRepository + "@" + demoXBucket.digest()
	elsewhere := "ghcr.io/acme/elsewhere@sha256:" + strings.Repeat("a", 64)
	for _, c := range []struct{ version, from, want string }{
		{"", elsewhere, "VersionRequired"},
		{"1.0", elsewhere, "VersionConflict"},
		{"1.0.0-rc.1", bucket, "VersionConflict"},
		{"1.0.0", elsewhere, "OfferingSourceInvalid"},
	} {
		from := block.ParseRef(c.from)
		_, err := k.PlanChange(ctx, block.Change{Kind: block.KindOffering, Name: "s3-bucket", Registry: demoDeclareRegistry, Version: c.version, Owner: "team-storage",
			Start: &block.Start{Inferred: &from}})
		r, _ := refusal.As(err)
		demo := planOffering(dashboard.DeclareWorkload{Offering: "s3-bucket", From: c.from}, &dashboard.OfferingInput{Version: c.version, Owner: "team-storage"})
		if r == nil || string(r.Code) != c.want || code(demo.Refusal) != c.want {
			t.Errorf("%+v: app %v, demo %s", c, err, code(demo.Refusal))
		}
	}
}

// emptyRegistry is a declare registry with no repository: every other
// method panics, so a check that reads more fails the test.
type emptyRegistry struct{ publish.Registry }

func (emptyRegistry) Tags(context.Context, string) ([]string, error) { return nil, nil }

// TestDemoBlockWriterPlansAndRefusesThePublish: Build's create flow plans an
// inferred offering in the tab through the block routes, and a publish of the
// reviewed plan answers that the tab signs nothing; a moved plan is stale.
func TestDemoBlockWriterPlansAndRefusesThePublish(t *testing.T) {
	w := demoBlockWriter{k: demoBlocks(nil)}
	var r *http.Request // the tab's handler records no request
	from := block.ParseRef(demoOfferingRepository + "@" + demoXBucket.digest())
	c := block.Change{Kind: block.KindOffering, Name: "s3-bucket", Version: "0.1.0", Owner: "team-storage", Start: &block.Start{Inferred: &from}}
	p, _, err := w.Plan(r, nil, c)
	if err != nil || p.IntentDigest == "" || !strings.Contains(string(p.Declarations), "name: s3-bucket") {
		t.Fatalf("plan: %v %+v", err, p)
	}
	// the declaration is written at the schema's current pactoVersion, never a literal
	if want := "pactoVersion: \"" + contract.Current() + "\""; !strings.Contains(string(p.Declarations), want) {
		t.Errorf("plan declares no %s: %s", want, p.Declarations)
	}
	codeOf := func(err error) refusal.Code { x, _ := refusal.As(err); return x.Code }
	if _, _, err := w.Publish(r, nil, block.Plan{Kind: c.Kind, Change: c, IntentDigest: "sha256:old"}, ""); codeOf(err) != refusal.PlanStale {
		t.Errorf("a moved plan: %v", err)
	}
	if _, _, err := w.Publish(r, nil, block.Plan{Kind: c.Kind, Change: c, IntentDigest: p.IntentDigest}, ""); codeOf(err) != refusal.PersonSigningUnavailable {
		t.Errorf("publish: %v", err)
	}
}

// TestDemoBlockWriterSignsForAPerson: with a person signed in (the ported
// dashboard signs in as alice) the plan's ticket is its intent and a publish
// of the reviewed plan answers the signed version; an agent still signs nothing.
func TestDemoBlockWriterSignsForAPerson(t *testing.T) {
	who := "alice"
	w := demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return who }}
	from := block.ParseRef(demoOfferingRepository + "@" + demoXBucket.digest())
	c := block.Change{Kind: block.KindOffering, Name: "s3-bucket", Version: "0.1.0", Owner: "team-storage", Start: &block.Start{Inferred: &from}}
	p, ticket, err := w.Plan(nil, nil, c)
	if err != nil || ticket != p.IntentDigest {
		t.Fatalf("plan: %v, ticket %q for %q", err, ticket, p.IntentDigest)
	}
	ref, draft, err := w.Publish(nil, nil, block.Plan{Kind: c.Kind, Change: c, IntentDigest: p.IntentDigest}, "")
	if err != nil || draft || ref.Repo != demoDeclareRegistry+"/s3-bucket" || ref.Version != "0.1.0" || !strings.HasPrefix(ref.Digest, "sha256:") {
		t.Fatalf("publish: %v draft %v ref %+v", err, draft, ref)
	}
	who = "system:serviceaccount:pacto:pay-agent"
	if _, ticket, _ := w.Plan(nil, nil, c); ticket != "" {
		t.Errorf("an agent gets a ticket %q", ticket)
	}
}

// TestDemoBlockWriterPlansAPendingDraft: a pending agent draft plans and
// publishes for the person in the tab as any other change does.
func TestDemoBlockWriterPlansAPendingDraft(t *testing.T) {
	w := demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return "alice" }}
	from := block.ParseRef(demoOfferingRepository + "@" + demoXBucket.digest())
	c := block.Change{Kind: block.KindOffering, Name: "s3-bucket", Version: "0.1.0", Owner: "team-storage", Start: &block.Start{Inferred: &from}}
	p, ticket, err := w.PlanPending(nil, c)
	if err != nil || ticket != p.IntentDigest {
		t.Fatalf("plan: %v, ticket %q for %q", err, ticket, p.IntentDigest)
	}
	if ref, draft, err := w.PublishPending(nil, block.Plan{Kind: c.Kind, Change: c, IntentDigest: p.IntentDigest}); err != nil || draft || ref.Version != "0.1.0" {
		t.Fatalf("publish: %v draft %v ref %+v", err, draft, ref)
	}
}
