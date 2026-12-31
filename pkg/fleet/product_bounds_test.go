package fleet

import (
	"errors"
	"fmt"
	"testing"
)

// Every product answer must be genuinely bounded: no answer may carry an
// unbounded copy of snapshot state, every page reports typed page metadata, and
// negative inputs are rejected rather than silently converted to a default
// (requirement: bounded product responses).

func TestBoundSources_CapsAndPrioritizesUnhealthy(t *testing.T) {
	// Under the cap: unchanged, not truncated.
	few := []SourceState{{ID: "a", Status: SourceAvailable}, {ID: "b", Status: SourceStale}}
	got, trunc := boundSources(few)
	if trunc || len(got) != 2 || got[0].ID != "a" {
		t.Errorf("under-cap sources must be returned verbatim: got=%v trunc=%v", got, trunc)
	}

	// Over the cap: capped to MaxMetaSources, truncated, unhealthy first. Cycle
	// through every status so the health ranking is fully exercised.
	statuses := []SourceStatus{SourceAvailable, SourceStale, SourcePartial, SourceUnavailable}
	var many []SourceState
	for i := 0; i < MaxMetaSources+10; i++ {
		many = append(many, SourceState{ID: fmt.Sprintf("s%03d", i), Status: statuses[i%len(statuses)]})
	}
	capped, trunc := boundSources(many)
	if !trunc {
		t.Fatal("over-cap sources must report truncation")
	}
	if len(capped) != MaxMetaSources {
		t.Fatalf("sources not capped: %d", len(capped))
	}
	if capped[0].Status != SourceUnavailable {
		t.Errorf("truncation must keep the unhealthy source first, got %q", capped[0].Status)
	}
}

func TestBoundLimitations_Caps(t *testing.T) {
	few := []Limitation{{Code: "X"}}
	got, trunc := BoundLimitations(few)
	if trunc || len(got) != 1 {
		t.Errorf("under-cap limitations verbatim: %v trunc=%v", got, trunc)
	}
	var many []Limitation
	for i := 0; i < MaxMetaLimitations+5; i++ {
		many = append(many, Limitation{Code: "L"})
	}
	capped, trunc := BoundLimitations(many)
	if !trunc || len(capped) != MaxMetaLimitations {
		t.Errorf("limitations not capped: len=%d trunc=%v", len(capped), trunc)
	}
	// The answer-wide hidden-services limitation survives the cap, in the last place.
	hidden := append(append([]Limitation(nil), many...), Limitation{Code: LimitationHiddenByPermissions})
	capped, trunc = BoundLimitations(hidden)
	if !trunc || len(capped) != MaxMetaLimitations || capped[MaxMetaLimitations-1].Code != LimitationHiddenByPermissions {
		t.Errorf("hidden limitation dropped by the cap: len=%d last=%q", len(capped), capped[len(capped)-1].Code)
	}
	if many[MaxMetaLimitations-1].Code != "L" {
		t.Error("BoundLimitations wrote into its input")
	}
}

// TestBoundLimitationsKeepsNamespaceScope: more than the cap of limitations
// that sort before K8S_ never push out the namespace scope of a source.
func TestBoundLimitationsKeepsNamespaceScope(t *testing.T) {
	var ls []Limitation
	for range MaxMetaLimitations + 5 {
		ls = append(ls, Limitation{Code: "DOMAIN_CONFLICT"})
	}
	ls = append(ls, NamespaceScopeLimitation("c1", []string{"payments"}, 0), NamespaceUnreadableLimitation("c1", "ledger", "forbidden"))
	capped, trunc := BoundLimitations(ls)
	if !trunc || len(capped) != MaxMetaLimitations {
		t.Fatalf("len=%d trunc=%v", len(capped), trunc)
	}
	if got := []string{capped[MaxMetaLimitations-2].Code, capped[MaxMetaLimitations-1].Code}; got[0] != LimitationK8sNamespaceScoped || got[1] != LimitationK8sNamespaceUnreadable {
		t.Errorf("last two = %q, want the namespace scope kept in order", got)
	}
}

func TestProductMeta_UnderCapNotTruncated(t *testing.T) {
	q := productFleet(t)
	m := q.ProductMeta()
	if m.SourcesTruncated || m.LimitationsTruncated {
		t.Errorf("a small fleet must not report truncation: %+v", m)
	}
	if len(m.Sources) == 0 {
		t.Error("expected the fixture's sources in the meta")
	}
}

func TestEntities_PageMetadata(t *testing.T) {
	q := productFleet(t)
	full, err := q.Entities(EntityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if full.Total < 4 {
		t.Fatalf("fixture too small to page: %d", full.Total)
	}
	// First page of two reports typed page metadata and a next offset.
	p1, err := q.Entities(EntityFilter{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if p1.Limit != 2 || p1.Offset != 0 || p1.Count != 2 || p1.Total != full.Total {
		t.Errorf("page-1 metadata wrong: %+v", *p1)
	}
	if !p1.Truncated || p1.NextOffset == nil || *p1.NextOffset != 2 {
		t.Errorf("page-1 must report truncation and nextOffset=2: %+v", *p1)
	}
}

func TestEntities_PaginationStability(t *testing.T) {
	q := productFleet(t)
	full, err := q.Entities(EntityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	walked := walkAllEntityPages(t, q, 2)
	if len(walked) != full.Total {
		t.Fatalf("paged walk saw %d entities, want %d", len(walked), full.Total)
	}
	for i, e := range full.Entities {
		if walked[i] != entityID(e) {
			t.Fatalf("pagination unstable at %d: %q vs %q", i, walked[i], entityID(e))
		}
	}
}

func entityID(e EntityRef) string { return string(e.Kind) + "/" + e.Key }

// walkAllEntityPages pages through every entity in fixed-size pages and returns
// the ids seen, asserting the final page is not marked truncated.
func walkAllEntityPages(t *testing.T, q *Query, limit int) []string {
	t.Helper()
	var walked []string
	for off := 0; ; off += limit {
		p, err := q.Entities(EntityFilter{Limit: limit, Offset: off})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range p.Entities {
			walked = append(walked, entityID(e))
		}
		if p.NextOffset == nil {
			if p.Truncated {
				t.Error("last page must not be truncated")
			}
			return walked
		}
	}
}

func TestAttention_RejectsNegativeLimit(t *testing.T) {
	q := productFleet(t)
	if _, err := q.Attention(AttentionFilter{Limit: -1}); err == nil {
		t.Error("a negative attention limit must be rejected, not silently defaulted")
	}
	var iqe *InvalidQueryError
	if _, err := q.Attention(AttentionFilter{Kind: "bogus"}); !errors.As(err, &iqe) {
		t.Errorf("an invalid attention kind must be a typed InvalidQueryError, got %v", err)
	}
	if _, err := q.Attention(AttentionFilter{Status: "bogus"}); !errors.As(err, &iqe) {
		t.Errorf("an invalid attention status must be a typed InvalidQueryError, got %v", err)
	}
}

func TestAttention_CapsAndReportsLimit(t *testing.T) {
	q := productFleet(t)
	list, err := q.Attention(AttentionFilter{Limit: 10_000})
	if err != nil {
		t.Fatal(err)
	}
	if list.Limit != MaxAttentionLimit {
		t.Errorf("an excessive attention limit must be capped to %d, got %d", MaxAttentionLimit, list.Limit)
	}
	// A default (unset) limit is reported too.
	def, err := q.Attention(AttentionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if def.Limit != DefaultAttentionLimit {
		t.Errorf("default attention limit not reported: %d", def.Limit)
	}
}

// TestBoundLimitationsFoldsOwnerBlocked (cold test r17 C24): more than a few
// services whose owner the owner rule could not check answer one limitation
// naming the count and some of them, in place of the first, never one each;
// a few stay one each, and other limitations keep their place.
func TestBoundLimitationsFoldsOwnerBlocked(t *testing.T) {
	owner := func(name string) Limitation {
		return Limitation{Code: LimitationOwnerDeclarationUnverified, Source: "fleet", Message: name + ": 1 registry revision(s) set an owner the owner rule could not check, so that owner is not used"}
	}
	other := Limitation{Code: LimitationClustersUnread, Message: "clusters"}
	got, _ := BoundLimitations([]Limitation{owner("a"), other, owner("b"), owner("c"), owner("c"), owner("d"), owner("e")})
	if len(got) != 2 || got[1] != other || got[0].Message != "5 services have registry revisions that set an owner the owner rule could not check, so that owner is not used: a, b, c, 2 more" {
		t.Fatalf("%+v", got)
	}
	few := []Limitation{owner("a"), owner("b"), other}
	if got, _ := BoundLimitations(few); len(got) != 3 {
		t.Fatalf("%+v", got)
	}
}
