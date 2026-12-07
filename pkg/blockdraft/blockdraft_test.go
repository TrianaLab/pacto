package blockdraft

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
