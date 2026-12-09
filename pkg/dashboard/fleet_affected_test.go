package dashboard

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// TestAffectedRoute: the route answers what Query.Affected answers, a page
// at a time with the cursor each page names. Only the wide fixture's
// revision carries an SBOM its signed bundle vouches for, so it alone reads
// notFound and every other revision reads unknown, and the summary says so.
func TestAffectedRoute(t *testing.T) {
	q := genQuery(t, 50)
	base := mapServer(t, Options{Fleet: fleetOf(q)})
	path := base + "/api/fleet/affected?query=" + url.QueryEscape("openssl@*")
	want, err := q.Affected(fleet.AffectedQuery{Query: "openssl@*"})
	if err != nil {
		t.Fatal(err)
	}
	var first, second ProductAffected
	getJSON(t, path+"&pageSize=1", http.StatusOK, &first)
	if len(first.Items) != 1 || first.Total != want.Total || first.NextCursor == "" || first.Summary.Unknown != want.Summary.Unknown ||
		!maps.Equal(first.Summary.UnknownByReason, want.Summary.UnknownByReason) || want.Summary.UnknownByReason[vuln.ReasonNoSbom] == 0 || first.Kind != "package" {
		t.Fatalf("first page = %+v", first)
	}
	getJSON(t, path+"&pageSize=1&cursor="+first.NextCursor, http.StatusOK, &second)
	if len(second.Items) != 1 || second.Items[0].Revision.Key != want.Items[1].Revision.Key {
		t.Errorf("second page = %+v, want %s", second.Items, want.Items[1].Revision.Key)
	}
	expectStatus(t, path+"&maxScanAge=soon", http.StatusUnprocessableEntity)
	expectStatus(t, path+"&cursor=garbage", http.StatusUnprocessableEntity)
	expectStatus(t, path+"&pageSize="+strconv.Itoa(fleet.Budgets().Defaults.MaxPageSize+1), http.StatusUnprocessableEntity)
	expectStatus(t, path+"&pageSize=1&running=true&cursor="+first.NextCursor, http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/affected?query="+url.QueryEscape("openssl@not a range"), http.StatusBadRequest)
	expectStatus(t, path+"&maxScanAge=-1h", http.StatusBadRequest)
	errBase := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, context.Canceled }})
	expectStatus(t, errBase+"/api/fleet/affected?query=x@*", http.StatusServiceUnavailable)
	denied := mapServer(t, Options{Fleet: fleetOf(q), View: func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, context.Canceled }})
	expectStatus(t, denied+"/api/fleet/affected?query=x@*", http.StatusServiceUnavailable)
}

// TestAffectedRouteFilter: the status, running and scan-age filters keep
// what Query.Affected keeps: the wide fixture's notFound alone, with the
// unknown revisions still counted in the summary.
func TestAffectedRouteFilter(t *testing.T) {
	q := genQuery(t, 50)
	base := mapServer(t, Options{Fleet: fleetOf(q)})
	path := base + "/api/fleet/affected?query=" + url.QueryEscape("openssl@*")
	var all ProductAffected
	getJSON(t, path+"&status=notFound&status=affected&running=true&maxScanAge=72h", http.StatusOK, &all)
	wantAll, err := q.Affected(fleet.AffectedQuery{Query: "openssl@*", Status: []string{vuln.StatusNotFound, vuln.StatusAffected}, Running: true, MaxScanAge: 72 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if all.NextCursor != "" || all.Total != wantAll.Total || all.Total != 1 || all.Items[0].Status != vuln.StatusNotFound || all.Summary.Unknown == 0 {
		t.Errorf("filtered = %+v", all)
	}
}

// TestAffectedRouteInstallationScanAge: a query that names no scan age gets
// the installation's vulnerabilities.scanMaxAge, and one that names it wins.
func TestAffectedRouteInstallationScanAge(t *testing.T) {
	q := genQuery(t, 50)
	cfg := func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return &fleet.InstallationDeclared{ScanMaxAge: 72 * time.Hour}, fleet.SourceState{}
	}
	path := mapServer(t, Options{Fleet: fleetOf(q), InstallationConfig: cfg}) + "/api/fleet/affected?query=" + url.QueryEscape("openssl@*")
	var got ProductAffected
	if getJSON(t, path, http.StatusOK, &got); got.MaxScanAge != "72h" {
		t.Errorf("no scan age named: %q, want the installation's 72h", got.MaxScanAge)
	}
	if getJSON(t, path+"&maxScanAge=24h", http.StatusOK, &got); got.MaxScanAge != "24h" {
		t.Errorf("a named scan age: %q, want 24h", got.MaxScanAge)
	}
}
