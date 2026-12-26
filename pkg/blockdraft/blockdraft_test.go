package blockdraft

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func TestNotPending(t *testing.T) {
	if r, _ := refusal.As(NotPending("x")); r == nil || r.Code != refusal.NotFound {
		t.Fatalf("%v", r)
	}
}

func TestPage(t *testing.T) {
	ds := []Draft{{ID: "3"}, {ID: "2"}, {ID: "1"}}
	ids := func(p []Draft) (out []string) {
		for _, d := range p {
			out = append(out, d.ID)
		}
		return out
	}
	p, next := Page(ds, "", 2)
	if strings.Join(ids(p), ",") != "3,2" || next != "2" {
		t.Fatalf("first page = %v %q", ids(p), next)
	}
	if p, next = Page(ds, next, 2); strings.Join(ids(p), ",") != "1" || next != "" {
		t.Fatalf("last page = %v %q", ids(p), next)
	}
	// a draft closed since: the position is its ID
	if p, _ = Page([]Draft{{ID: "3"}, {ID: "1"}}, "2", 2); strings.Join(ids(p), ",") != "1" {
		t.Fatalf("after a closed draft = %v", ids(p))
	}
}

func TestOutside(t *testing.T) {
	scope := map[string]bool{"reg.io/acme/orders": true, "reg.io/acme/pg": true}
	pg := block.ParseRef("reg.io/acme/pg:1.0.0@sha256:a")
	hidden := block.ParseRef("reg.io/hidden/pg:1.0.0@sha256:h")
	for _, tc := range []struct {
		want string
		c    block.Change
	}{
		{"", block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme", Edit: &block.Edit{Block: &pg}}},
		{"block", block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme", Edit: &block.Edit{Block: &hidden}}},
		{"name", block.Change{Kind: block.KindOffering, Name: "oci://reg.io/hidden/x:1.0.0", Registry: "reg.io/acme"}},
		{"name", block.Change{Kind: block.KindGoldenPath, Name: "other", Registry: "reg.io/acme"}},
		{"block", block.Change{Kind: block.KindService, Name: "new", Start: &block.Start{GoldenPath: &hidden}}},
		{"", block.Change{Kind: block.KindService, Name: "new", Start: &block.Start{GoldenPath: &pg}}},
		{"", block.Change{Kind: block.KindLadder, Name: "web"}},
		// a revision start pins a version of the service it edits
		{"name", block.Change{Kind: block.KindService, Name: "other", Registry: "reg.io/acme", Start: &block.Start{Revision: &block.Ref{Digest: "sha256:a"}}}},
		{"", block.Change{Kind: block.KindService, Name: "orders", Registry: "reg.io/acme", Start: &block.Start{Revision: &block.Ref{Digest: "sha256:a"}}}},
	} {
		if got := Outside(tc.c, scope); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.c, got, tc.want)
		}
	}
}

// TestJoin: an adapter change then an accounts change of one offering end
// in one change holding both (cold test 12 B4); a later value wins, a reset
// and a set of one key cancel, and a start, a removal or another block do
// not join.
// joinRefusals: a change that starts, removes or names another block, or a
// different overlay, cannot join; a block and an overlay can.
func joinRefusals(t *testing.T, adapter block.Change) {
	t.Helper()
	ref := block.ParseRef("r/b:1@sha256:a")
	for name, pair := range map[string][2]block.Change{
		"start":    {adapter, {Kind: block.KindOffering, Name: "postgresql", Start: &block.Start{}}},
		"delete":   {adapter, {Kind: block.KindOffering, Name: "postgresql", Action: block.ActionDelete}},
		"other":    {adapter, {Kind: block.KindOffering, Name: "redis"}},
		"overlays": {{Kind: block.KindOffering, Name: "p", Edit: &block.Edit{Overlay: []byte("a")}}, {Kind: block.KindOffering, Name: "p", Edit: &block.Edit{Overlay: []byte("b"), Block: &ref}}},
	} {
		if _, ok := Join(pair[0], pair[1]); ok {
			t.Errorf("%s joined", name)
		}
	}
	if j, ok := Join(block.Change{Kind: block.KindOffering, Name: "p", Edit: &block.Edit{Block: &ref}}, block.Change{Kind: block.KindOffering, Name: "p", Edit: &block.Edit{Overlay: []byte("b")}}); !ok || j.Edit.Block != &ref || string(j.Edit.Overlay) != "b" {
		t.Fatalf("a block and an overlay: %+v %v", j, ok)
	}
}

func TestJoin(t *testing.T) {
	adapter := block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapter": "oci://r/aws:1", "x": 1}, Reset: []string{"y", "z"},
		Values: map[string]any{"v": 1}, Environments: map[string]map[string]any{"prod": {"a": 1}}, Accept: []block.AcceptRange{{Field: "f", Range: "^1"}, {Field: "g", Range: "^1"}}}}
	accounts := block.Change{Kind: block.KindOffering, Name: "postgresql", Version: "17.3.0", Edit: &block.Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}, "x": 2, "y": 3},
		Reset: []string{"x"}, Values: map[string]any{"w": 2}, Environments: map[string]map[string]any{"prod": {"b": 2}, "test": {"c": 3}}, Accept: []block.AcceptRange{{Field: "g", Range: "^2"}}}}
	j, ok := Join(adapter, accounts)
	if !ok {
		t.Fatal("two edits of one offering did not join")
	}
	e := j.Edit
	want := map[string]any{"adapter": "oci://r/aws:1", "allowedAccounts": []any{"123456789012"}, "y": 3}
	if !reflect.DeepEqual(e.Set, want) || !slices.Equal(e.Reset, []string{"z", "x"}) || j.Version != "17.3.0" ||
		!reflect.DeepEqual(e.Values, map[string]any{"v": 1, "w": 2}) || !reflect.DeepEqual(e.Environments, map[string]map[string]any{"prod": {"a": 1, "b": 2}, "test": {"c": 3}}) ||
		!slices.Equal(e.Accept, []block.AcceptRange{{Field: "f", Range: "^1"}, {Field: "g", Range: "^2"}}) {
		t.Fatalf("joined = %+v %+v", j, e)
	}
	if adapter.Edit.Set["x"] != 1 || len(adapter.Edit.Environments["prod"]) != 1 {
		t.Fatal("Join changed the open draft's change")
	}
	if j, ok := Join(block.Change{Kind: block.KindOffering, Name: "postgresql"}, accounts); !ok || j.Edit != accounts.Edit {
		t.Fatalf("an empty open draft: %+v %v", j, ok)
	}
	joinRefusals(t, adapter)
}

// TestOpen: a person's open draft on a block, never another author's,
// another block's or a nameless one.
func TestOpen(t *testing.T) {
	ds := []Draft{{ID: "3", Author: "bob", Kind: block.KindOffering, Name: "postgresql"}, {ID: "2", Author: "alice", Kind: block.KindOffering, Name: "redis"},
		{ID: "1", Author: "alice", Kind: block.KindOffering, Name: "postgresql"}, {ID: "0", Author: "alice", Kind: block.KindSettings}}
	if d := Open(ds, "alice", block.KindOffering, "postgresql"); d == nil || d.ID != "1" {
		t.Fatalf("open = %+v", d)
	}
	if Open(ds, "alice", block.KindService, "postgresql") != nil || Open(ds, "alice", block.KindSettings, "") != nil {
		t.Fatal("found a draft on another block")
	}
}

// TestAcceptCommand: every draft names its one accept command: a publish
// draft publishes with --pending, one preview's drafts start together with
// the preview's own flags (cold test r17 C21 and M14).
func TestAcceptCommand(t *testing.T) {
	if got := AcceptCommand("r/acme"); got != "" {
		t.Fatalf("no drafts: %q", got)
	}
	if got := AcceptCommand("r/acme", Draft{ID: "a"}, Draft{ID: "b"}); got != "pacto block publish --pending a --registry r/acme && pacto block publish --pending b --registry r/acme" {
		t.Fatal(got)
	}
	flags := PreviewFlags("vcluster", "^2.0.0", map[string]any{"class": "vcluster-small"}, 2*time.Hour, "cs-1")
	if flags != ` --offering vcluster --compatibility '^2.0.0' --values '{"class":"vcluster-small"}' --ttl 120m --change-set cs-1` {
		t.Fatal(flags)
	}
	if got := AcceptCommand("r/acme", Draft{ID: "a", Preview: "preview-x", PreviewFlags: flags}, Draft{ID: "b", Preview: "preview-x"}); got != "pacto block preview --pending a --pending b --registry r/acme"+flags {
		t.Fatal(got)
	}
	if PreviewFlags("", "", nil, 0, "") != "" {
		t.Fatal("no flags")
	}
}

// TestAcceptCommandOf: a preview's draft names every draft of its preview,
// itself included when all lacks it; a publish draft names itself alone.
func TestAcceptCommandOf(t *testing.T) {
	all := []Draft{{ID: "a", Preview: "p"}, {ID: "b"}, {ID: "c", Preview: "p"}, {ID: "d", Preview: "q"}}
	for _, tc := range []struct {
		d    Draft
		want string
	}{
		{Draft{ID: "b"}, "pacto block publish --pending b --registry r"},
		{all[0], "pacto block preview --pending a --pending c --registry r"},
		{Draft{ID: "e", Preview: "p"}, "pacto block preview --pending a --pending c --pending e --registry r"},
	} {
		if got := AcceptCommandOf("r", tc.d, all); got != tc.want {
			t.Errorf("AcceptCommandOf(%s) = %q, want %q", tc.d.ID, got, tc.want)
		}
	}
}

// TestMatching (unified audit R8-32): a listing's q keeps the drafts whose
// name holds it, ignoring case; an empty q keeps none.
func TestMatching(t *testing.T) {
	ds := []Draft{{ID: "1", Name: "team-postgres"}, {ID: "2", Name: "orders"}}
	if got := Matching(ds, "POSTGRES"); len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("%+v", got)
	}
	if Matching(ds, "") != nil || Matching(ds, "zz") != nil {
		t.Fatal("an empty or unmatched q keeps none")
	}
}

// TestRepeatIsOneDraftPerIntent: one action is one draft (R14-08, R14-32):
// a draft repeats the pending one with its intent, author, person and
// preview; a draft with no intent digest repeats nothing, and every
// listing names its author and the person it is for alike.
func TestRepeatIsOneDraftPerIntent(t *testing.T) {
	a := Draft{IntentDigest: "sha256:1", Author: "bot", ActorClass: "agent", OnBehalfOf: "dana"}
	b := a
	b.Change.OnBehalfOf, b.OnBehalfOf = "dana", ""
	other := a
	other.Preview = "dev"
	ds := []Draft{other, a}
	if got := Repeat(ds, b); got != &ds[1] {
		t.Fatalf("repeat: %+v", got)
	}
	if Repeat(ds, Draft{Author: "bot"}) != nil || Repeat(nil, a) != nil {
		t.Fatal("a draft with no intent, or no pending draft, repeated one")
	}
	if got := Byline(a); got != "bot (agent) for dana" {
		t.Fatal(got)
	}
	if got := Byline(Draft{Author: "ana", ActorClass: "human"}); got != "ana (human)" {
		t.Fatal(got)
	}
}
