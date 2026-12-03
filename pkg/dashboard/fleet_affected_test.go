package dashboard

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// TestAffectedRoute: the route answers what Query.Affected answers, a page
// at a time with the cursor each page names; no generated revision carries
// an SBOM, so every one reads unknown and the summary says so.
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
	var all ProductAffected
	getJSON(t, path+"&status=notFound&status=affected&running=true&maxScanAge=72h", http.StatusOK, &all)
	if all.NextCursor != "" || all.Total != 0 || all.Summary.Unknown == 0 {
		t.Errorf("filtered = %+v", all)
	}
	expectStatus(t, path+"&maxScanAge=soon", http.StatusUnprocessableEntity)
	expectStatus(t, path+"&cursor=garbage", http.StatusUnprocessableEntity)
	expectStatus(t, path+"&pageSize=1&running=true&cursor="+first.NextCursor, http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/affected?query="+url.QueryEscape("openssl@not a range"), http.StatusBadRequest)
	expectStatus(t, path+"&maxScanAge=-1h", http.StatusBadRequest)
	errBase := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, context.Canceled }})
	expectStatus(t, errBase+"/api/fleet/affected?query=x@*", http.StatusServiceUnavailable)
	denied := mapServer(t, Options{Fleet: fleetOf(q), View: func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, context.Canceled }})
	expectStatus(t, denied+"/api/fleet/affected?query=x@*", http.StatusServiceUnavailable)
}
