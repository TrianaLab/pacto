package dashboard

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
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

// TestAffectedRouteGates (R15-fields): each item carries what the
// vulnerability gate of each Stage of its service says of it, the verdict
// delivery.VulnerabilityVerdict (the promotion gate's own rule) gives its
// evidence under the published policy; a delivery read that fails says so.
func TestAffectedRouteGates(t *testing.T) {
	q := genQuery(t, 50)
	all, err := q.Affected(fleet.AffectedQuery{Query: "openssl@*"})
	if err != nil || len(all.Items) == 0 {
		t.Fatal(err)
	}
	it := all.Items[0]
	_, name := fleet.ParseServiceKey(it.ServiceKey)
	gate := &delivery.VulnerabilityGate{MinSeverity: "high"}
	st := stage("eu-prod", name+"-prod", name, delivery.StageStatus{})
	st.Spec.Gates.Vulnerabilities = gate
	pol := &delivery.ClassPolicy{Vulnerabilities: delivery.VulnerabilityDefaults{ScanMaxAge: "72h"}}
	f := &fakeDelivery{stages: []delivery.StageObject{st}, policy: pol}
	path := "/api/fleet/affected?query=" + url.QueryEscape("openssl@*") + "&pageSize=1"
	var got ProductAffected
	getJSON(t, mapServer(t, Options{Fleet: fleetOf(q), Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})+path, http.StatusOK, &got)
	v := delivery.VulnerabilityVerdict(pol.Vulnerabilities, *gate, it.Evidence, all.AsOf)
	want := []fleet.AffectedGate{{Environment: "eu-prod", Production: true, Result: string(v.Result), Code: v.Citation["code"], Message: v.Message, MinSeverity: "high", MaxScanAge: "72h"}}
	if got.GatesUnread != "" || len(got.Items) != 1 || !reflect.DeepEqual(got.Items[0].Gates, want) {
		t.Errorf("served %+v (unread %q), want %+v", got.Items, got.GatesUnread, want)
	}
	// an in-process read (the CLI and MCP run it) reads the same Stages, with no request of its own
	in := NewServer(Options{Fleet: fleetOf(q), Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }}).AffectedGates(context.Background())
	if in.Unread != "" || len(in.Stages) != 1 || in.Defaults != pol.Vulnerabilities {
		t.Errorf("in process: %+v", in)
	}
	for _, f := range []*fakeDelivery{{callerErr: errors.New("down")}, {listErr: errors.New("down")}} {
		got = ProductAffected{}
		getJSON(t, mapServer(t, Options{Fleet: fleetOf(q), Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})+path, http.StatusOK, &got)
		if got.GatesUnread != delivery.GatesUnread || got.Items[0].Gates != nil {
			t.Errorf("an unread delivery judges nothing and says why: %+v", got)
		}
	}
	got = ProductAffected{}
	if getJSON(t, mapServer(t, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &got); got.GatesUnread != delivery.GatesUnread {
		t.Errorf("a host with no delivery says so: %q", got.GatesUnread)
	}
	assertAffectedGatesReadTheMap(t, q, st, pol)
}

// assertAffectedGatesReadTheMap (root-cause debt 3): where blocks are served, the platform map and its gate blocks are
// what a promote judges by too; a map that cannot be read judges nothing, since a gate block on it may refuse what the
// Stages pass.
func assertAffectedGatesReadTheMap(t *testing.T, q *fleet.Query, st delivery.StageObject, pol *delivery.ClassPolicy) {
	t.Helper()
	f := &fakeDelivery{stages: []delivery.StageObject{st}, policy: pol}
	pm := block.Block{Kind: block.KindLadder, Name: "platform-map", Ref: block.Ref{Repo: "reg.io/acme/platform-map", Digest: "sha256:pm"},
		Files: map[string][]byte{"ladder.yaml": []byte("ladders:\n  - name: main\n    path: [eu-test, eu-prod]\n    gates:\n      eu-test>eu-prod: [cves]\n")}}
	cves := block.Block{Kind: block.KindPolicy, Name: "cves", Ref: block.Ref{Repo: "reg.io/acme/cves", Digest: "sha256:cves"},
		Files: map[string][]byte{"policy.yaml": []byte("type: vulnerability\nminSeverity: low\n")}}
	with := NewServer(Options{Fleet: fleetOf(q), Blocks: block.NewKernel(block.Options{Registry: &testBlocks{blocks: []block.Block{pm, cves}}}),
		Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }}).AffectedGates(context.Background())
	if with.Unread != "" || with.Map == nil || with.Blocks["cves"]["minSeverity"] != "low" {
		t.Errorf("the map and its gate blocks are read: %+v", with)
	}
	down := NewServer(Options{Fleet: fleetOf(q), Blocks: block.NewKernel(block.Options{Registry: &kindBlocks{kind: block.KindLadder}}),
		Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }}).AffectedGates(context.Background())
	if down.Unread != delivery.GatesUnread {
		t.Errorf("a map that cannot be read judges nothing: %+v", down)
	}
}
