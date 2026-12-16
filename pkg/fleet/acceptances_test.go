package fleet

import "testing"

// A restricted view drops the accepted breaks of hidden providers and counts
// them; the snapshot's revision is never changed.
func TestWithoutHiddenBreaks(t *testing.T) {
	r := &ContractRevision{Provenance: &BundleProvenance{Acceptances: &RevisionAcceptances{
		Ranges: []RevisionAcceptance{{Record: "r"}},
		Breaks: []RevisionAcceptance{{Record: "a", Provider: "ledger"}, {Record: "b", Provider: "billing"}}}}}
	if got := withoutHiddenBreaks(r, map[ServiceKey]bool{"other": true}); got != r {
		t.Fatal("cloned a revision with nothing hidden")
	}
	got := withoutHiddenBreaks(r, map[ServiceKey]bool{"ledger": true}).Provenance.Acceptances
	if len(got.Breaks) != 1 || got.Breaks[0].Provider != "billing" || got.HiddenBreaks != 1 || len(got.Ranges) != 1 {
		t.Fatalf("restricted = %+v", got)
	}
	if len(r.Provenance.Acceptances.Breaks) != 2 {
		t.Fatalf("snapshot revision changed: %+v", r.Provenance.Acceptances)
	}
	if bare := (&ContractRevision{}); withoutHiddenBreaks(bare, map[ServiceKey]bool{"ledger": true}) != bare {
		t.Fatal("cloned a revision with no provenance")
	}
}
