package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/evidenceoci"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// publishedAt is a planner whose publish answers ref.
type publishedAt struct{ ref block.Ref }

func (p publishedAt) Plan(context.Context, block.Change) (block.Plan, error) {
	return block.Plan{}, nil
}
func (p publishedAt) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return p.ref, nil
}

// TestRemovalWritesItsOwnedRecord: on the real server a retire or a delete
// that published (no draft) writes one removal record through
// ociindex.Record, beside the version it published: "removed" when no
// version of the object is left (block.RemovalAction, the demo's rule too),
// by the person who published it, owned by the team the fleet serves for
// the service, so its team's Audit log keeps it once the fleet forgets the
// service. A version left reads "retired"; a draft records nothing.
func TestRemovalWritesItsOwnedRecord(t *testing.T) {
	e := newSettingsEnv(t)
	reg := e.svc.store(e.person.Declare)
	repo := e.registry + "/payments"
	key := fleet.ServiceKey("acme/payments")
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{key: {Key: key, Name: "payments",
		Owner: contract.Owner{Team: "payments"}, Revisions: []fleet.RevisionKey{"p1"}}}}
	bc := e.person
	bc.Declare.Fleet = snap
	ctx := WithBlockCaller(t.Context(), bc)
	retire := block.Plan{Change: block.Change{Kind: block.KindService, Name: "payments", Action: block.ActionRetire, Version: "1.0.0"}}
	for i, tc := range []struct {
		revisions []fleet.RevisionKey
		a         block.Approval
		want      string
	}{
		{[]fleet.RevisionKey{"p1"}, block.Approval{OnBehalfOf: "ana@acme.com"}, "removed"},
		{[]fleet.RevisionKey{"p1", "p2"}, block.Approval{OnBehalfOf: "ana@acme.com"}, "retired"},
		{[]fleet.RevisionKey{"p1"}, block.Approval{Agent: true, OnBehalfOf: "ana@acme.com"}, ""},
	} {
		snap.Services[key].Revisions = tc.revisions
		d, err := reg.Write(ctx, repo, publish.Blob("application/vnd.pacto.test.v1+json", []byte{byte('a' + i)}, nil))
		if err == nil {
			err = reg.Tag(ctx, repo, d, "1.0."+string(rune('0'+i)))
		}
		if err != nil {
			t.Fatal(err)
		}
		r := removalRecorder{publishedAt{block.Ref{Repo: repo, Version: "1.0.0", Digest: d}}, e.svc}
		if _, err := r.Publish(ctx, retire, tc.a); err != nil {
			t.Fatalf("%s: %v", tc.want, err)
		}
		refs, err := reg.Referrers(ctx, repo, d, removalRecordType)
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" {
			if len(refs) != 0 {
				t.Fatalf("a draft recorded a removal: %v", refs)
			}
			continue
		}
		if len(refs) != 1 {
			t.Fatalf("%s: %d removal records, want 1", tc.want, len(refs))
		}
		_, ann, err := reg.Layer(ctx, repo, refs[0])
		if err != nil {
			t.Fatal(err)
		}
		if ann[ociindex.AnnAction] != tc.want || ann[ociindex.AnnObject] != "payments" || ann[ociindex.AnnOwner] != "team:payments" || ann[ociindex.AnnActor] != "ana@acme.com" {
			t.Fatalf("%s: the record reads %v", tc.want, ann)
		}
	}
}

// TestRemovalRecordEdges: a removal published as a draft, or that wrote
// nowhere, records nothing; one with no version to refer to is a version of
// its repository of its own; one whose record cannot be written says so;
// with no fleet (the CLI) a service's record is owned as the contract it
// published declares, and by nobody when that contract cannot be read.
func TestRemovalRecordEdges(t *testing.T) {
	e := newSettingsEnv(t)
	reg := e.svc.store(e.person.Declare)
	repo := e.registry + "/orders"
	retire := block.Plan{Change: block.Change{Kind: block.KindService, Name: "orders", Action: block.ActionRetire, Version: "1.0.0"}}
	ctx := WithBlockCaller(t.Context(), e.person)
	// a draft the planner reports (Seen.Declared.Draft) and a removal that wrote nowhere
	draft := e.person
	draft.Seen = &BlockSeen{Declared: &DeclareResult{Draft: true}}
	if _, err := (removalRecorder{publishedAt{block.Ref{Repo: repo}}, e.svc}).Publish(WithBlockCaller(t.Context(), draft), retire, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if _, err := (removalRecorder{publishedAt{block.Ref{}}, e.svc}).Publish(ctx, retire, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if tags, _ := reg.Tags(ctx, repo); len(tags) != 0 {
		t.Fatalf("a draft or a write to nowhere recorded: %v", tags)
	}
	// no version to refer to: a tagged record of its own
	if _, err := (removalRecorder{publishedAt{block.Ref{Repo: repo}}, e.svc}).Publish(ctx, retire, block.Approval{OnBehalfOf: "ana@acme.com"}); err != nil {
		t.Fatal(err)
	}
	if tags, err := reg.Tags(ctx, repo); err != nil || len(tags) != 1 || !strings.HasPrefix(tags[0], "removed-orders-") {
		t.Fatalf("own version: %v %v", tags, err)
	}
	// a version the registry does not hold: the record cannot be written, and the publish says so
	missing := "sha256:" + strings.Repeat("0", 64)
	if _, err := (removalRecorder{publishedAt{block.Ref{Repo: repo, Digest: missing}}, e.svc}).Publish(ctx, retire, block.Approval{}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("unwritable record: %v", err)
	}
	// no fleet: the owner the published contract declares, none when it cannot be read
	for _, tc := range []struct {
		pull func(context.Context, string) (*contract.Bundle, error)
		want string
	}{
		{func(context.Context, string) (*contract.Bundle, error) {
			return &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "orders", Owner: contract.Owner{Team: "orders"}}}}, nil
		}, "team:orders"},
		{func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("unreadable") }, ""},
	} {
		e.svc.BundleStore = &mockBundleStore{PullFn: tc.pull}
		d, err := reg.Write(ctx, repo, publish.Blob("application/vnd.pacto.test.v1+json", []byte(tc.want), nil))
		if err == nil {
			err = reg.Tag(ctx, repo, d, "v"+strconv.Itoa(len(tc.want)))
		}
		if err == nil {
			_, err = (removalRecorder{publishedAt{block.Ref{Repo: repo, Digest: d}}, e.svc}).Publish(ctx, retire, block.Approval{})
		}
		if err != nil {
			t.Fatal(err)
		}
		refs, _ := reg.Referrers(ctx, repo, d, removalRecordType)
		if len(refs) != 1 {
			t.Fatalf("%q: %d records", tc.want, len(refs))
		}
		if _, ann, _ := reg.Layer(ctx, repo, refs[0]); ann[ociindex.AnnOwner] != tc.want {
			t.Fatalf("owner %q, want %q", ann[ociindex.AnnOwner], tc.want)
		}
	}
}

// TestRemovalSignerIsWhoPublished: the actor of a removal record is who
// signed the publish the planner saw: the declared one, else the planned
// one, else nobody the planner names.
func TestRemovalSignerIsWhoPublished(t *testing.T) {
	signed := SignerView{Subject: "ana@acme.com"}
	for sn, want := range map[*BlockSeen]string{
		{Declared: &DeclareResult{Plan: DeclarePlan{Signer: signed}}}: "ana@acme.com",
		{DeclarePlan: &DeclarePlan{Signer: signed}}:                   "ana@acme.com",
		{}: "",
	} {
		if got := signerOf(sn); got != want {
			t.Errorf("signerOf(%+v) = %q, want %q", sn, got, want)
		}
	}
}

// TestEvidenceOwnerIsTheSubjectContracts: an accepted record is owned as the
// contract revision it is stored on declares, and by nobody when that
// contract cannot be read.
func TestEvidenceOwnerIsTheSubjectContracts(t *testing.T) {
	subj := evidenceoci.Subject{Registry: "r.example", Repository: "x/orders", Digest: "sha256:" + strings.Repeat("a", 64)}
	owned := &Service{BundleStore: &mockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) {
		return &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "orders", Owner: contract.Owner{Team: "orders"}}}}, nil
	}}}
	unreadable := &Service{BundleStore: &mockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("down") }}}
	if got := owned.evidenceOwner(t.Context(), subj); got != "team:orders" {
		t.Fatalf("owned: %q", got)
	}
	if got := unreadable.evidenceOwner(t.Context(), subj); got != "" {
		t.Fatalf("unreadable: %q", got)
	}
}
