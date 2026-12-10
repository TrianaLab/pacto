package fleet

import (
	"testing"
)

// preReleaseQuery is invoices with a release and two pre-releases, and
// reports with a release only.
func preReleaseQuery() *Query {
	revs := map[RevisionKey]*ContractRevision{
		"inv-1": {Key: "inv-1", Service: "invoices", Version: "0.3.0"},
		"inv-2": {Key: "inv-2", Service: "invoices", Version: "0.3.1-pr.482", RequestedRef: "oci://reg/acme/invoices:0.3.1-pr.482"},
		"inv-3": {Key: "inv-3", Service: "invoices", Version: "0.3.1-rc.1", ResolvedRef: "reg/acme/invoices@sha256:ab"},
		"rep-1": {Key: "rep-1", Service: "reports", Domain: "reg", Version: "0.1.0"},
		"odd":   {Key: "odd", Service: "invoices", Version: "not-semver"},
	}
	return NewQuery(&FleetSnapshot{Revisions: revs, Services: map[ServiceKey]*ServiceRecord{
		"invoices": {Key: "invoices", Name: "invoices", Revisions: []RevisionKey{"inv-1", "inv-2", "inv-3", "odd"}},
		"reports":  {Key: "reports", Name: "reports", Revisions: []RevisionKey{"rep-1"}},
	}})
}

// TestSearchFindsPreReleases: the preview-environment run searched pr-482
// and found nothing. Text matches a pre-release part with or without its
// separators, the hit names the matching pre-releases, and text no name or
// pre-release holds finds nothing.
func TestSearchFindsPreReleases(t *testing.T) {
	q := preReleaseQuery()
	for _, text := range []string{"pr-482", "PR.482", "482"} {
		res, err := q.Search(SearchFilter{Text: text})
		if err != nil || len(res.Services) != 1 || res.Services[0].Name != "invoices" || len(res.Services[0].PreReleases) != 1 ||
			res.Services[0].PreReleases[0] != (PreRelease{Version: "0.3.1-pr.482", Revision: "inv-2", Ref: "oci://reg/acme/invoices:0.3.1-pr.482"}) {
			t.Fatalf("%s: %+v %v", text, res, err)
		}
	}
	if res, _ := q.Search(SearchFilter{Text: "zzz"}); len(res.Services) != 0 {
		t.Fatalf("zzz: %+v", res.Services)
	}
	if res, _ := q.Search(SearchFilter{Text: "reports"}); len(res.Services) != 1 || res.Services[0].PreReleases != nil {
		t.Fatalf("a name match names no pre-release: %+v", res.Services)
	}
}

// TestPreReleasesOfAService: every pre-release of a service in a domain,
// newest first, bounded.
func TestPreReleasesOfAService(t *testing.T) {
	q := preReleaseQuery()
	got := q.PreReleases("invoices", "")
	if len(got) != 2 || got[0].Version != "0.3.1-rc.1" || got[0].Ref != "reg/acme/invoices@sha256:ab" || got[1].Version != "0.3.1-pr.482" {
		t.Fatalf("%+v", got)
	}
	if got := q.PreReleases("invoices", "other"); len(got) != 0 {
		t.Fatalf("another domain: %+v", got)
	}
	var revs []*ContractRevision
	for i := range MaxPreReleases + 2 {
		revs = append(revs, &ContractRevision{Key: RevisionKey(rune('a' + i)), Version: "1.0.0-rc." + string(rune('1'+i))})
	}
	if got := preReleases(revs, ""); len(got) != MaxPreReleases || got[0].Version != "1.0.0-rc.7" {
		t.Fatalf("bounded: %+v", got)
	}
}
