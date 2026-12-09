package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoStarterFixture: the demo shows who signed each provider of the
// postgresql offering (a GitHub owner and the organization's key, not yet
// accepted, so the row reads unverified), a golden
// path with readiness checks beside one without, an expiring resource as a
// PROVISIONING_EXPIRING warning and one OfferingRefNotPinned warning row.
func TestDemoStarterFixture(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	checkStarterPublishers(t, q)
	checkStarterPaths(t, q)
	checkStarterExpiry(t, q)
	checkStarterUnpinned(t)
	checkStarterImported(t, q)
}

// checkStarterImported: postgresql-ha is a building block imported from the
// acme-platform catalog, tested here and by its publisher; the postgresql row
// names that catalog.
func checkStarterImported(t *testing.T, q *fleet.Query) {
	t.Helper()
	d, err := q.EntityDetail(fleet.KindOffering, "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Offering.Providers.Items {
		im := p.Import
		if imported := p.Service.Label == demoKeySigned; imported != (im != nil) || imported && (im.Catalog != demoImportCatalog || im.LocalVerdict != "passed" || im.PublisherVerdict != "passed") {
			t.Errorf("%s import = %+v", p.Service.Label, im)
		}
	}
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(l.Entities, func(e fleet.EntityRef) bool { return e.Key == "postgresql" }); i < 0 || !slices.Equal(l.Entities[i].ImportedFrom, []string{demoImportCatalog}) {
		t.Errorf("postgresql row importedFrom, want %s", demoImportCatalog)
	}
}

// checkStarterPublishers: postgresql's row names both signers.
func checkStarterPublishers(t *testing.T, q *fleet.Query) {
	t.Helper()
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(l.Entities, func(e fleet.EntityRef) bool { return e.Key == "postgresql" })
	if want := []string{"claims key:" + demoOrgKeyHint[:12] + ", not verified", "trianalab"}; i < 0 || !slices.Equal(l.Entities[i].Publishers, want) || l.Entities[i].Signature != fleet.SignatureUnverified {
		t.Errorf("postgresql row = %+v, want publishers %v, unverified", l.Entities, want)
	}
}

// checkStarterPaths: queue-worker has readiness checks, http-service none.
func checkStarterPaths(t *testing.T, q *fleet.Query) {
	t.Helper()
	paths, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Template: fleet.TemplateOnly, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	noReadiness := map[string]bool{}
	for _, e := range paths.Entities {
		noReadiness[e.Label] = e.NoReadiness
	}
	if r, ok := noReadiness["queue-worker"]; !ok || r || !noReadiness["http-service"] {
		t.Errorf("golden paths noReadiness = %v, want queue-worker false, http-service true", noReadiness)
	}
}

// checkStarterExpiry: gift-cards' database raises one PROVISIONING_EXPIRING
// warning, a code the provisioning category documents.
func checkStarterExpiry(t *testing.T, q *fleet.Query) {
	t.Helper()
	att, err := q.Attention(fleet.AttentionFilter{Category: "provisioning", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var expiring []fleet.AttentionItem
	for _, it := range att.Items {
		if it.Code == "PROVISIONING_EXPIRING" {
			expiring = append(expiring, it)
		}
	}
	when := demoNow().Add(demoExpiresIn).UTC().Format(time.RFC3339)
	if len(expiring) != 1 || expiring[0].Severity != "warning" || expiring[0].Service != "gift-cards" || !strings.Contains(expiring[0].Label, "expires "+when) {
		t.Errorf("PROVISIONING_EXPIRING items = %+v, want one warning on gift-cards expiring %s", expiring, when)
	}
	if doc, err := os.ReadFile("../../docs/operational-graph-reference.md"); err != nil || !strings.Contains(string(doc), "`PROVISIONING_EXPIRING`") {
		t.Errorf("docs/operational-graph-reference.md lists no PROVISIONING_EXPIRING (%v)", err)
	}
}

// checkStarterUnpinned: the validate beat shows one unpinned offering
// reference, a warning under the default profile.
func checkStarterUnpinned(t *testing.T) {
	t.Helper()
	beat, err := os.ReadFile("generated/_beat-13.md")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(beat), "WARN  [OfferingRefNotPinned]"); n != 1 || strings.Contains(string(beat), "ERROR [OfferingRefNotPinned]") {
		t.Errorf("beat 13 shows %d OfferingRefNotPinned warnings, want one and no error", n)
	}
}

// TestDemoGoldenPathUpgrade: queue-worker ships two revisions, receipt-mailer
// came from 1.0.0 and reads behind 1.1.0 with the command that plans its
// upgrade, and the path counts one service on 1.0.0.
func TestDemoGoldenPathUpgrade(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	d, err := q.EntityDetail(fleet.KindService, "receipt-mailer")
	if err != nil {
		t.Fatal(err)
	}
	if b := d.Service.Origin.Behind; b == nil || b.Version != "1.0.0" || b.Newest != "1.1.0" || !strings.Contains(b.Upgrade, "--start upgrade-origin:demo.pacto.local/queue-worker:1.1.0") {
		t.Fatalf("receipt-mailer origin = %+v", d.Service.Origin)
	}
	p, err := q.EntityDetail(fleet.KindService, "queue-worker")
	if err != nil {
		t.Fatal(err)
	}
	if want := []fleet.RevisionUsage{{Version: "1.0.0", Services: 1}}; !slices.Equal(p.Service.Template.ByRevision, want) {
		t.Errorf("queue-worker by revision = %+v", p.Service.Template.ByRevision)
	}
}
