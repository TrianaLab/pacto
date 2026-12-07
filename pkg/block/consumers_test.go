package block

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pathVersions is a golden path published at 1.0.0, 1.1.0 and 2.0.0.
func pathVersions() *fakeRegistry {
	f := &fakeRegistry{}
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		f.add(Block{Ref: Ref{Repo: "reg.io/acme/paths/web", Version: v, Digest: "sha256:" + v}, Version: v, Kind: KindGoldenPath, Name: "web"})
	}
	return f
}

// TestConsumersPagesUsesAndMarksBehind: the consumers detail names who
// uses any revision of the block, marks a use made from an older revision
// behind, counts a hidden use and one the caller may not see, and pages.
func TestConsumersPagesUsesAndMarksBehind(t *testing.T) {
	var asked Ref
	k := NewKernel(Options{Registry: pathVersions(), Uses: func(_ context.Context, kind Kind, r Ref) ([]Use, error) {
		asked = r
		return []Use{{Service: "a", Revision: "1.0.0"}, {Service: "b", Revision: "2.0.0"}, {Service: "secret"}, {Hidden: true}}, nil
	}})
	r := Ref{Repo: "reg.io/acme/paths/web", Version: "2.0.0", Digest: "sha256:2.0.0"}
	visible := func(u Use) bool { return u.Service != "secret" }
	got, err := k.Consumers(t.Context(), r, Page{Limit: 1}, visible, time.Unix(0, 0))
	if err != nil || asked.Version != "" || got.Hidden != 2 || got.Next != "1" || got.Completeness != completenessComplete ||
		len(got.Consumers) != 1 || got.Consumers[0] != (Consumer{Service: "a", Revision: "1.0.0", Behind: true}) {
		t.Fatalf("%+v %v (asked %v)", got, err, asked)
	}
	if got, _ = k.Consumers(t.Context(), r, Page{Cursor: got.Next}, visible, time.Now()); got.Next != "" || len(got.Consumers) != 1 || got.Consumers[0].Behind {
		t.Fatalf("%+v", got)
	}
	if _, err = k.Consumers(t.Context(), r, Page{Cursor: "9"}, nil, time.Now()); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestConsumersUnreadIsPartialNeverEmpty: uses that could not be read, or a
// kind whose uses Pacto cannot read, answer partial, never "nothing uses it".
func TestConsumersUnreadIsPartialNeverEmpty(t *testing.T) {
	r := Ref{Repo: "reg.io/acme/paths/web", Version: "2.0.0", Digest: "sha256:2.0.0"}
	k := NewKernel(Options{Registry: pathVersions()}) // no Uses port
	if got, err := k.Consumers(t.Context(), r, Page{}, nil, time.Now()); err != nil || got.Completeness != completenessPartial || got.Partial == "" {
		t.Fatalf("%+v %v", got, err)
	}
	env := Ref{Repo: "reg.io/acme/environments/dev", Version: "1.0.0", Digest: "sha256:e"}
	k = NewKernel(Options{Registry: (&fakeRegistry{}).add(Block{Ref: env, Kind: KindEnvironmentOffering, Name: "dev"})})
	if got, err := k.Consumers(t.Context(), env, Page{}, nil, time.Now()); err != nil || got.Completeness != completenessPartial {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := k.Consumers(t.Context(), Ref{Repo: env.Repo, Version: "1.0.0"}, Page{}, nil, time.Now()); !isCode(err, refusal.BlockRefNotPinned) {
		t.Fatal(err)
	}
}

// TestHistoryWalksPublishedVersions: the history detail lists the
// published versions newest first from the block read, pages by version,
// names the repository's head and turns partial when the registry fails.
func TestHistoryWalksPublishedVersions(t *testing.T) {
	reg := pathVersions()
	k := NewKernel(Options{Registry: reg})
	r := Ref{Repo: "reg.io/acme/paths/web", Version: "2.0.0", Digest: "sha256:2.0.0"}
	got, err := k.History(t.Context(), r, Page{Limit: 2}, time.Now())
	if err != nil || got.Head != "sha256:2.0.0" || got.Next != "1.1.0" || len(got.Versions) != 2 || got.Versions[1].Ref != "reg.io/acme/paths/web:1.1.0@sha256:1.1.0" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err = k.History(t.Context(), r, Page{Cursor: got.Next}, time.Now()); err != nil || got.Next != "" || len(got.Versions) != 1 || got.Versions[0].Version != "1.0.0" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = k.History(t.Context(), r, Page{Cursor: "latest"}, time.Now()); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestHistoryUnreadRegistryIsPartial: a registry that fails turns the
// history partial with what was read, never a shorter complete one.
func TestHistoryUnreadRegistryIsPartial(t *testing.T) {
	reg := pathVersions()
	k := NewKernel(Options{Registry: reg})
	r := Ref{Repo: "reg.io/acme/paths/web", Version: "2.0.0", Digest: "sha256:2.0.0"}
	reg.prevErr, reg.headErr = errors.New("registry down"), errors.New("registry down")
	if got, err := k.History(t.Context(), r, Page{}, time.Now()); err != nil || got.Completeness != completenessPartial || len(got.Versions) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := k.History(t.Context(), r, Page{Cursor: "2.0.0"}, time.Now()); err != nil || got.Completeness != completenessPartial || len(got.Versions) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

// TestHistoryUnresolvedBlockIsRefused: a block that does not resolve has
// no history.
func TestHistoryUnresolvedBlockIsRefused(t *testing.T) {
	k := NewKernel(Options{Registry: pathVersions()})
	if _, err := k.History(t.Context(), Ref{Repo: "reg.io/acme/paths/gone", Version: "1.0.0", Digest: "sha256:gone"}, Page{}, time.Now()); err == nil {
		t.Fatal("an unresolved block had a history")
	}
}

// TestUseInNamesOnlyServicesInView: a service named after a repository of
// the view is in it; a place, or a service of another repository, is not.
func TestUseInNamesOnlyServicesInView(t *testing.T) {
	in := UseIn(map[string]bool{"reg.io/acme/payments": true})
	if !in(Use{Service: "payments"}) || in(Use{Service: "orders"}) || in(Use{}) {
		t.Fatal("UseIn")
	}
}

// TestConsumersReadInPartListsWhatWasRead: uses read in part list the uses
// read, partial with the reason.
func TestConsumersReadInPartListsWhatWasRead(t *testing.T) {
	k := NewKernel(Options{Registry: pathVersions(), Uses: func(context.Context, Kind, Ref) ([]Use, error) {
		return nil, &PartialUses{Uses: []Use{{Service: "a"}}, Reason: "reports disagree"}
	}})
	got, err := k.Consumers(t.Context(), Ref{Repo: "reg.io/acme/paths/web", Version: "2.0.0", Digest: "sha256:2.0.0"}, Page{}, nil, time.Now())
	if err != nil || got.Completeness != completenessPartial || !strings.Contains(got.Partial, "read in part: reports disagree") ||
		len(got.Consumers) != 1 || got.Consumers[0].Service != "a" {
		t.Fatalf("%+v %v", got, err)
	}
}
