package app

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
)

// TestBlockRepoFindsTheCatalogInterface: an interface or adapter named
// bare is the one the organization index lists under interfaces/ or
// adapters/, never the offering of the same name at <registry>/<name>
// (unified audit U22); one the index does not list there, a service and an
// oci:// name keep subjectRepo's repository.
func TestBlockRepoFindsTheCatalogInterface(t *testing.T) {
	s := NewService(nil, nil)
	reg := "r.example/acme"
	key := strings.Join(indexCandidates("", reg+"/_"), " ")
	s.indexListings.reads = map[string]*indexRead{key: {at: time.Now(), entries: []orgindex.Entry{
		{Name: "postgresql", Bundle: reg + "/postgresql@sha256:1"},
		{Name: "postgresql", Bundle: reg + "/interfaces/postgresql@sha256:2"},
		{Name: "postgresql-aws-rds", Bundle: reg + "/adapters/postgresql/aws-rds@sha256:3"},
	}}}
	for _, tc := range []struct {
		c    block.Change
		want string
	}{
		{block.Change{Kind: block.KindInterface, Name: "postgresql"}, reg + "/interfaces/postgresql"},
		{block.Change{Kind: block.KindAdapter, Name: "postgresql-aws-rds"}, reg + "/adapters/postgresql/aws-rds"},
		{block.Change{Kind: block.KindOffering, Name: "postgresql"}, reg + "/postgresql"},
		{block.Change{Kind: block.KindInterface, Name: "mine"}, reg + "/mine"},
		{block.Change{Kind: block.KindInterface, Name: "oci://h/x/interfaces/y:1"}, "h/x/interfaces/y"},
	} {
		if got := s.blockRepo(t.Context(), tc.c, reg); got != tc.want {
			t.Errorf("%s %s: %s, want %s", tc.c.Kind, tc.c.Name, got, tc.want)
		}
	}
	if got := s.blockRepo(t.Context(), block.Change{Kind: block.KindInterface, Name: "postgresql"}, ""); got != "" {
		t.Errorf("no registry: %q", got)
	}
}
