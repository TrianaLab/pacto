package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/opencontainers/go-digest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// validDigest returns a syntactically valid lower-case sha256 content digest for
// tests, built programmatically so no 64-char body literal drifts. Distinct fill
// characters yield distinct digests (and thus distinct revision keys).
func validDigest(fill string) string {
	return "sha256:" + strings.Repeat(fill, 64/len(fill)+1)[:64]
}

func firstRevKey(t *testing.T, q *fleet.Query) string {
	t.Helper()
	v, err := q.GetService("payment-service")
	if err != nil {
		t.Fatalf("GetService: %v", err)
	}
	return string(v.Revisions[0].Key)
}

// twoDomainDashboardQuery builds a fleet with payment-service in two domains, so
// a bare-name lookup is ambiguous at the product API boundary.
func twoDomainDashboardQuery(t *testing.T) *fleet.Query {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("a", "local", &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: newPaymentBundle(), Domain: "domain-a", ResolvedRef: "oci://a/payment-service@" + validDigest("a"), Digest: validDigest("a"),
		}}}),
		fleet.NewMemorySource("b", "local", &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: newPaymentBundle(), Domain: "domain-b", ResolvedRef: "oci://b/payment-service@" + validDigest("b"), Digest: validDigest("b"),
		}}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestProductEndpoints_Serve(t *testing.T) {
	q := demoFleetQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()

	// Overview.
	var ov fleet.Overview
	getJSON(t, base+"/api/fleet/overview", http.StatusOK, &ov)
	if ov.Meta.SchemaVersion != fleet.ProductSchemaVersion {
		t.Errorf("overview schema = %q", ov.Meta.SchemaVersion)
	}

	// Entities search + comma-separated kinds + bad filters. Kinds and status are
	// enums: an unknown or empty kind and an unknown status are refused up front.
	var ents fleet.EntityList
	getJSON(t, base+"/api/fleet/entities?text=payment&kinds=service,target", http.StatusOK, &ents)
	if ents.Count == 0 {
		t.Error("expected a service entity hit")
	}
	expectStatus(t, base+"/api/fleet/entities?status=Bogus", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/entities?kinds=service,", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/entities?kinds=bogus", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/attention?status=Bogus", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/services?status=Bogus", http.StatusUnprocessableEntity)
	// Values each enum admits can still be refused by the query: a filter that does
	// not apply to the requested kinds, or a negative page.
	expectStatus(t, base+"/api/fleet/entities?kinds=source&status=Compliant", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/services?limit=-1", http.StatusUnprocessableEntity)

	// Entity detail: found, missing (404), unknown kind (422).
	var det fleet.EntityDetail
	getJSON(t, base+"/api/fleet/entities/service?key=payment-service", http.StatusOK, &det)
	if det.Entity.Kind != fleet.KindService {
		t.Errorf("detail kind = %q", det.Entity.Kind)
	}
	expectStatus(t, base+"/api/fleet/entities/service?key=nope", http.StatusNotFound)
	expectStatus(t, base+"/api/fleet/entities/weird?key=x", http.StatusUnprocessableEntity)

	// Neighborhood: found, bad direction (422), missing focus (404), views param.
	var nb fleet.Neighborhood
	getJSON(t, base+"/api/fleet/neighborhood?kind=service&key=payment-service&views=expected,observed", http.StatusOK, &nb)
	if nb.FocusService.Key != "payment-service" || nb.RequestedFocus.Key != "payment-service" {
		t.Errorf("neighborhood focus = %q / %q", nb.RequestedFocus.Key, nb.FocusService.Key)
	}
	expectStatus(t, base+"/api/fleet/neighborhood?kind=service&key=payment-service&direction=sideways", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/neighborhood?kind=service&key=ghost", http.StatusNotFound)

	// Attention with a filter.
	var att fleet.AttentionList
	getJSON(t, base+"/api/fleet/attention?category=non-compliant", http.StatusOK, &att)
	if att.Total == 0 {
		t.Error("expected the non-compliant target in attention")
	}
	// An invalid attention filter is a typed 422, never a silent empty result.
	expectStatus(t, base+"/api/fleet/attention?kind=bogus", http.StatusUnprocessableEntity)
}

// The inventory axes are only usable if they survive the wire: a query param the
// transport accepts but never forwards returns the UNFILTERED list, which reads as
// "every service is in this state". payment-service's only contract is invalid
// (so its owner is unknown, never unowned) and declares no readiness, so each
// axis must include it under one value and exclude it under another — a
// forwarding bug fails at least one half.
func TestProductEntities_OwnershipAndReadinessFiltersReachTheQuery(t *testing.T) {
	q := demoFleetQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()

	for _, tc := range []struct {
		query string
		want  int
	}{
		{"kinds=service&ownership=unknown", 1},
		{"kinds=service&ownership=unowned", 0},
		{"kinds=service&ownership=consistent", 0},
		{"kinds=revision&readiness=not-declared", 1},
		{"kinds=revision&readiness=passing", 0},
	} {
		var list fleet.EntityList
		getJSON(t, base+"/api/fleet/entities?"+tc.query, http.StatusOK, &list)
		if list.Total != tc.want {
			t.Errorf("%s matched %d, want %d", tc.query, list.Total, tc.want)
		}
	}

	// The aggregate travels with the list, over the whole match rather than the page.
	var all fleet.EntityList
	getJSON(t, base+"/api/fleet/entities?kinds=service", http.StatusOK, &all)
	if all.Aggregate.Matched != all.Total || all.Aggregate.Ownership.Unknown != 1 {
		t.Errorf("aggregate = %+v, want the whole match with one owner-unknown service", all.Aggregate)
	}
	// A value outside the enum is a typed 422, never a silently unfiltered page.
	expectStatus(t, base+"/api/fleet/entities?ownership=orphaned", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/entities?readiness=green", http.StatusUnprocessableEntity)
}

// TestFleetEntitiesGapParam: the gap and ownership=unknown values survive the
// wire, the aggregate's knowledge counts the filtered population and a value
// outside the enum is a typed 422.
func TestFleetEntitiesGapParam(t *testing.T) {
	q := demoFleetQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	matched := 0
	for _, gap := range fleet.GapFilterValues() {
		var list fleet.EntityList
		getJSON(t, base+"/api/fleet/entities?kinds=service&gap="+gap, http.StatusOK, &list)
		k := list.Aggregate.Knowledge
		counted := map[string]int{
			fleet.GapNoSummary: k.Gaps.NoSummary, fleet.GapNoDomain: k.Gaps.NoDomain, fleet.GapNoInterfaceDocs: k.Gaps.NoInterfaceDocs,
			fleet.GapNoReadiness: k.Gaps.NoReadiness, fleet.GapNotDeployed: k.Gaps.NotDeployed,
			fleet.GapUnverifiedCapability: k.Gaps.UnverifiedCapability, fleet.GapUnknown: k.Unknown,
		}[gap]
		if counted != list.Total {
			t.Errorf("gap=%s = %d, aggregate %+v", gap, list.Total, k)
		}
		matched += list.Total
	}
	if matched == 0 {
		t.Error("no gap value matched the fixture's service: the param never reached the query")
	}
	var all fleet.EntityList
	getJSON(t, base+"/api/fleet/entities?kinds=service&ownership=unknown", http.StatusOK, &all)
	if all.Total != all.Aggregate.Ownership.Unknown {
		t.Errorf("ownership=unknown = %d, aggregate %+v", all.Total, all.Aggregate.Ownership)
	}
	expectStatus(t, base+"/api/fleet/entities?gap=bogus", http.StatusUnprocessableEntity)
}

// TestFleetEntitiesSourceHealthIncomplete: sourceHealth=incomplete reaches the
// query over the wire and lists every partial, stale or unavailable source.
func TestFleetEntitiesSourceHealthIncomplete(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("local", "local", &fleet.Collection{}),
		fleet.NewMemorySource("old", "oci", &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceStale}}),
		fleet.NewFailingSource("down", "oci", errors.New("unreachable")))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	var list fleet.EntityList
	getJSON(t, base+"/api/fleet/entities?kinds=source&sourceHealth=incomplete", http.StatusOK, &list)
	if list.Total != 2 {
		t.Errorf("incomplete sources = %+v", list.Entities)
	}
	expectStatus(t, base+"/api/fleet/entities?sourceHealth=broken", http.StatusUnprocessableEntity)
}

// TestProductNeighborhood_CombinedProvenanceOverWire proves the combined
// "declared+observed" provenance survives the actual Product Neighborhood HTTP
// transport (not just the in-process projection): the richFleet app->lib edge is both
// declared and observed, so under an expected+observed view the wire response must carry
// provenance "declared+observed" -- the value the OpenAPI enum now declares.
func TestProductNeighborhood_CombinedProvenanceOverWire(t *testing.T) {
	q := richFleetQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	var nb fleet.Neighborhood
	getJSON(t, base+"/api/fleet/neighborhood?kind=service&key=app&direction=dependencies&views=expected,observed", http.StatusOK, &nb)
	var edge *fleet.NeighborhoodEdge
	for i := range nb.Edges {
		if nb.Edges[i].From.Key == "app" && nb.Edges[i].To.Key == "lib" {
			edge = &nb.Edges[i]
		}
	}
	if edge == nil {
		t.Fatalf("app->lib edge missing from wire response (edges %+v)", nb.Edges)
	}
	want := fleet.ProvenanceDeclared + "+" + fleet.ProvenanceObserved
	if edge.Provenance != want {
		t.Errorf("wire app->lib provenance = %q, want %q", edge.Provenance, want)
	}
}

func TestProductEntityDetail_Ambiguous(t *testing.T) {
	q := twoDomainDashboardQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	// A bare ambiguous name is a 422 (qualify it); the domain-qualified key resolves.
	expectStatus(t, base+"/api/fleet/entities/service?key=payment-service", http.StatusUnprocessableEntity)
	var det fleet.EntityDetail
	getJSON(t, base+"/api/fleet/entities/service?key=domain-a%2Fpayment-service", http.StatusOK, &det)
	if det.Entity.Domain != "domain-a" {
		t.Errorf("qualified key domain = %q", det.Entity.Domain)
	}
}

func TestProductEndpoints_ProviderError(t *testing.T) {
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) {
		return nil, fmt.Errorf("source down")
	}, func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
		return &impact.Result{}, nil
	})
	defer cancel()
	for _, path := range []string{
		"/api/fleet/overview",
		"/api/fleet/entities",
		"/api/fleet/entities/service?key=x",
		"/api/fleet/neighborhood?kind=service&key=x",
		"/api/fleet/attention",
		"/api/fleet/revisions/document?key=x&path=docs/overview.md",
		"/api/fleet/versions?offering=x",
	} {
		expectStatus(t, base+path, http.StatusServiceUnavailable)
	}
	// POST impact also needs the fleet snapshot for parity + ref resolution.
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: "a", ToRevisionKey: "b"}, http.StatusServiceUnavailable, nil)
}

func TestProductEndpoints_NotRegisteredWithoutProvider(t *testing.T) {
	base, cancel := startFleetTestServer(t, nil, nil)
	defer cancel()
	for _, path := range []string{"/api/fleet/overview", "/api/fleet/entities", "/api/fleet/attention"} {
		expectStatus(t, base+path, http.StatusNotFound)
	}
}

func TestProductImpactPost(t *testing.T) {
	q := demoFleetQuery(t)
	revKey := firstRevKey(t, q)
	snapID := q.SnapshotID()

	want := &impact.Result{
		SchemaVersion: impact.SchemaVersion, SnapshotID: snapID, Service: "payment-service", Classification: "BREAKING",
		Consumers: []impact.AffectedConsumer{{
			Service: "order-service", Depth: 1, Direct: true, Path: []string{"order-service", "payment-service"},
			Owner: "team-o", Confidence: impact.ConfidenceContractual, CompatibilityVerdict: "incompatible",
		}},
		Owners: []string{"team-o"}, ActiveTargets: []string{"prod/k8s/pay"},
	}
	var gotOld, gotNew string
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil },
		func(_ context.Context, _ *fleet.FleetSnapshot, oldRef, newRef string, _ bool) (*impact.Result, error) {
			gotOld, gotNew = oldRef, newRef
			return want, nil
		})
	defer cancel()

	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: snapID, FromRevisionKey: revKey, ToRevisionKey: revKey, IncludeObserved: true}, http.StatusOK, &out)
	if gotOld == "" || gotNew == "" {
		t.Error("expected the revision keys to resolve to refs")
	}
	if !out.SnapshotMatch || out.SnapshotID != snapID {
		t.Errorf("snapshot parity wrong: match=%v id=%q", out.SnapshotMatch, out.SnapshotID)
	}
	if out.OldRevision == nil || out.NewRevision == nil {
		t.Fatalf("revisions must be present: %+v", out)
	}
	// gotOld/gotNew are the digest-pinned refs the provider received.
	if _, _, err := fleet.ParseCanonicalOCIRef(gotOld); err != nil {
		t.Errorf("provider must receive a digest-pinned old ref, got %q: %v", gotOld, err)
	}
	if _, _, err := fleet.ParseCanonicalOCIRef(gotNew); err != nil {
		t.Errorf("provider must receive a digest-pinned new ref, got %q: %v", gotNew, err)
	}
	assertImpactShapeAndNavigable(t, out)
}

// assertImpactShapeAndNavigable checks the single-consumer shape and that every
// reference the impact answer returns carries a canonical href.
func assertImpactShapeAndNavigable(t *testing.T, out ProductImpact) {
	t.Helper()
	if out.Consumers.Count != 1 || out.Consumers.Total != 1 || out.Owners.Count != 1 || out.ActiveTargets.Count != 1 {
		t.Fatalf("unexpected shape: %+v", out)
	}
	c := out.Consumers.Items[0]
	if len(c.Path) != 2 || c.PathTotal != 2 || c.PathTruncated {
		t.Errorf("consumer path = %+v, want 2 (untruncated)", c.Path)
	}
	refs := []ProductRef{out.Service, *out.OldRevision, *out.NewRevision, c.Service}
	refs = append(refs, c.Path...)
	refs = append(refs, out.Owners.Items...)
	refs = append(refs, out.ActiveTargets.Items...)
	if !hrefsNonEmpty(refs...) {
		t.Errorf("every reference must be navigable: %+v", refs)
	}
}

func hrefsNonEmpty(refs ...ProductRef) bool {
	for _, r := range refs {
		if r.Href == "" {
			return false
		}
	}
	return true
}

func TestProductImpactPost_Errors(t *testing.T) {
	q := demoFleetQuery(t)
	revKey := firstRevKey(t, q)

	// Snapshot mismatch is rejected rather than silently analyzing another state.
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil },
		func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
			return &impact.Result{}, nil
		})
	defer cancel()
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: "stale-id", FromRevisionKey: revKey, ToRevisionKey: revKey}, http.StatusConflict, nil)

	// An unknown revision key is a 422.
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: "nope@x", ToRevisionKey: revKey}, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: revKey, ToRevisionKey: "nope@x"}, http.StatusUnprocessableEntity, nil)

	// An impact-provider error is mapped like the raw-ref endpoint.
	baseErr, cancelErr := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil },
		func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
			return nil, &oci.InvalidRefError{Ref: "bad", Err: fmt.Errorf("parse")}
		})
	defer cancelErr()
	postJSON(t, baseErr+"/api/fleet/impact", impactRequest{FromRevisionKey: revKey, ToRevisionKey: revKey}, http.StatusUnprocessableEntity, nil)
}

// TestProductImpactPost_Proposal: a proposal no fleet source names yet is
// compared by its digest-pinned reference, as a revision of the old one's
// service, with the version its contract declares.
func TestProductImpactPost_Proposal(t *testing.T) {
	q := demoFleetQuery(t)
	revKey := firstRevKey(t, q)
	proposal := "oci://ghcr.io/acme/proposed@sha256:" + strings.Repeat("ab", 32)
	var gotNew string
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil },
		func(_ context.Context, _ *fleet.FleetSnapshot, _, newRef string, _ bool) (*impact.Result, error) {
			gotNew = newRef
			return &impact.Result{SchemaVersion: impact.SchemaVersion, SnapshotID: q.SnapshotID(), NewVersion: "9.0.0"}, nil
		})
	defer cancel()
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: revKey, ToRef: proposal}, http.StatusOK, &out)
	if gotNew != proposal || out.NewRevision == nil || out.NewRevision.Version != "9.0.0" || !strings.HasSuffix(out.NewRevision.Key, "@sha256:"+strings.Repeat("ab", 32)) {
		t.Fatalf("provider got %q; new revision %+v", gotNew, out.NewRevision)
	}
	for _, bad := range []impactRequest{
		{FromRevisionKey: revKey, ToRevisionKey: revKey, ToRef: proposal},                                // one of the two
		{FromRevisionKey: revKey, ToRef: "ghcr.io/acme/proposed:latest"},                                 // not digest-pinned
		{FromRevisionKey: "nope@x", ToRef: proposal},                                                     // no old revision
		{FromRevisionKey: revKey, ToRef: proposal, ToContract: "service:\n  name: x\n"},                  // one of the two
		{FromRevisionKey: revKey, ToContract: "service: [not a contract"},                                // does not parse
		{FromRevisionKey: revKey, ToContract: "pactoVersion: \"2.0\"\nservice:\n  name: someone-else\n"}, // another service
	} {
		postJSON(t, base+"/api/fleet/impact", bad, http.StatusUnprocessableEntity, nil)
	}
}

// TestProductImpactPost_Contract: an unpublished contract's text is read as
// a revision of the old one's service: the provider gets no new reference and
// the text through ProposedContract, and the new revision is keyed by the
// text's digest and names the version its contract declares.
func TestProductImpactPost_Contract(t *testing.T) {
	q := demoFleetQuery(t)
	revKey := firstRevKey(t, q)
	name := q.SnapshotForSerialization().Revisions[fleet.RevisionKey(revKey)].Service
	text := "pactoVersion: \"2.0\"\nservice:\n  name: " + name + "\n  version: 9.1.0\n"
	var gotNew string
	var gotDoc []byte
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil },
		func(ctx context.Context, _ *fleet.FleetSnapshot, _, newRef string, _ bool) (*impact.Result, error) {
			gotNew, gotDoc = newRef, ProposedContract(ctx)
			return &impact.Result{SchemaVersion: impact.SchemaVersion, SnapshotID: q.SnapshotID(), NewVersion: "9.1.0"}, nil
		})
	defer cancel()
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: revKey, ToContract: text}, http.StatusOK, &out)
	if gotNew != "" || string(gotDoc) != text || out.NewRevision == nil || out.NewRevision.Version != "9.1.0" || !strings.HasSuffix(out.NewRevision.Key, "@"+digest.FromString(text).String()) {
		t.Fatalf("provider got %q %q; new revision %+v", gotNew, gotDoc, out.NewRevision)
	}
}

func TestProductImpactPost_NotRegisteredWithoutImpactProvider(t *testing.T) {
	q := demoFleetQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: "a", ToRevisionKey: "b"}, http.StatusNotFound, nil)
}

func postJSON(t *testing.T, url string, body any, wantStatus int, into any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != wantStatus {
		msg, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST %s: expected %d, got %d: %s", url, wantStatus, resp.StatusCode, msg)
	}
	if into != nil {
		if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
	}
}

// ownerCollisionQuery builds a two-service fleet whose owner keys collide as
// substrings: team-a owns app, team-a-platform owns lib. Both services have a
// non-compliant target, so each also owns a share of the attention backlog.
func ownerCollisionQuery(t *testing.T) *fleet.Query {
	t.Helper()
	bundle := func(name, team string) *contract.Bundle {
		return &contract.Bundle{Contract: &contract.Contract{
			PactoVersion: "2.0",
			Service:      contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: team}},
		}, RawYAML: []byte(name), FS: fstest.MapFS{}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("local", "local", &fleet.Collection{
			Revisions: []fleet.RawRevision{
				{Bundle: bundle("app", "team-a"), ResolvedRef: "oci://x/app@" + validDigest("a"), Digest: validDigest("a")},
				{Bundle: bundle("lib", "team-a-platform"), ResolvedRef: "oci://x/lib@" + validDigest("b"), Digest: validDigest("b")},
			},
			Targets: []fleet.RawTarget{
				{Scope: "prod", Kind: "k8s", Name: "app-1", Service: "app", Compliance: fleet.StatusNonCompliant},
				{Scope: "prod", Kind: "k8s", Name: "lib-1", Service: "lib", Compliance: fleet.StatusNonCompliant},
			},
		}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// Owner SEARCH and owner IDENTITY are two different questions, and the transport has
// to carry both or the distinction dies at the wire: a canonical owner link sends
// ownerKey, and if the server dropped it the reply would be the UNFILTERED list --
// the failure mode that reads as "team-a owns all of this".
func TestProductOwnerKey_IsAnExactFilterOverTheWire(t *testing.T) {
	q := ownerCollisionQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()

	for _, tc := range []struct{ query, want string }{
		// The search is generous by design: team-a is a substring of team-a-platform.
		{"kinds=service&owner=team-a", "[app lib]"},
		// The identity is exact, and it is what an owner page's links carry.
		{"kinds=service&ownerKey=team:team-a", "[app]"},
		{"kinds=service&ownerKey=team:team-a-platform", "[lib]"},
		// They compose rather than override: an exact owner narrowed by a search.
		{"kinds=service&ownerKey=team:team-a&owner=platform", "[]"},
	} {
		var list fleet.EntityList
		getJSON(t, base+"/api/fleet/entities?"+tc.query, http.StatusOK, &list)
		keys := []string{}
		for _, e := range list.Entities {
			keys = append(keys, e.Key)
		}
		if got := fmt.Sprint(keys); got != tc.want {
			t.Errorf("%s listed %s, want %s", tc.query, got, tc.want)
		}
	}

	// The same two questions on the attention backlog, where an owner page's
	// "View all for this owner" and every posture bar land.
	var fuzzy, exact fleet.AttentionList
	getJSON(t, base+"/api/fleet/attention?owner=team-a", http.StatusOK, &fuzzy)
	getJSON(t, base+"/api/fleet/attention?ownerKey=team:team-a", http.StatusOK, &exact)
	if fuzzy.Total == 0 || exact.Total == 0 || exact.Total >= fuzzy.Total {
		t.Errorf("attention: ownerKey matched %d of the %d the search matched, want a strict subset",
			exact.Total, fuzzy.Total)
	}
	for _, it := range exact.Items {
		if it.Service != "app" {
			t.Errorf("ownerKey=team-a returned an item for %s, which team-a does not own", it.Service)
		}
	}
}

// goldenPathDashboardQuery: the http-service golden path, gift-cards created
// from it and an ordinary service, read from one local source.
func goldenPathDashboardQuery(t *testing.T) *fleet.Query {
	t.Helper()
	digest := validDigest("a")
	path := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "http-service", Version: "1.0.0", Template: &contract.Template{}}}
	created := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "gift-cards", Version: "0.1.0",
		Origin: &contract.Origin{Ref: "oci://ghcr.io/acme/http-service:1.0.0", Digest: digest}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: path}, Digest: digest},
			{Bundle: &contract.Bundle{Contract: created}, Digest: validDigest("b")},
			{Bundle: newPaymentBundle(), Digest: validDigest("c")},
		}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestProductEntities_TemplateFilters(t *testing.T) {
	q := goldenPathDashboardQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()

	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"template=only", []string{"http-service"}},
		{"kinds=service&template=exclude", []string{"gift-cards", "payment-service"}},
		{"createdFrom=http-service", []string{"gift-cards"}},
	} {
		var list fleet.EntityList
		getJSON(t, base+"/api/fleet/entities?"+tc.query, http.StatusOK, &list)
		var got []string
		for _, e := range list.Entities {
			got = append(got, e.Key)
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s = %v, want %v", tc.query, got, tc.want)
		}
	}
	var search fleet.SearchResult
	getJSON(t, base+"/api/fleet/services?template=only", http.StatusOK, &search)
	if search.Total != 1 || !search.Services[0].Template {
		t.Errorf("search template=only = %+v", search.Services)
	}
	expectStatus(t, base+"/api/fleet/entities?template=bogus", http.StatusUnprocessableEntity)
	expectStatus(t, base+"/api/fleet/services?template=bogus", http.StatusUnprocessableEntity)
}

func TestFleetExternalAPIInferredSources(t *testing.T) {
	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{{Digest: "sha256:checkout", Bundle: &contract.Bundle{Contract: &contract.Contract{
			PactoVersion: "2.4", Workload: contract.WorkloadService, Service: contract.Service{Name: "checkout", Version: "1.0.0"}}}}},
		Targets: []fleet.RawTarget{{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "checkout", Service: "checkout", Digest: "sha256:checkout"}},
		ExternalUses: []fleet.RawExternalUse{{Service: "checkout", Namespace: "shop", Identity: "stripe", Confidence: "likely",
			Kind: "configMap", Where: "deployment/checkout configMap payments/STRIPE_URL", Host: "api.stripe.com:443", Entry: "stripe"}},
		Observed: []fleet.ObservedEdge{{From: "checkout", To: "api.stripe.com", Count: 2}},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	var det fleet.EntityDetail
	getJSON(t, base+"/api/fleet/entities/external?key=stripe", http.StatusOK, &det)
	ev := det.External.ExternalEvidence
	if len(ev.InferredSources) != 1 || ev.InferredSources[0].Kind != "configMap" || ev.InferredSources[0].Host != "api.stripe.com:443" ||
		ev.InferredSources[0].Service != "checkout" || len(ev.ObservedSources) != 1 || ev.ObservedSources[0].Count != 2 {
		t.Errorf("external evidence over the wire = %+v", ev)
	}
}

func TestOverviewCarriesMatch(t *testing.T) {
	q := demoFleetQuery(t)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	var ov struct {
		Summary struct {
			Match *struct {
				Services     map[string]int `json:"services"`
				Dependencies map[string]int `json:"dependencies"`
				Percent      *int           `json:"percent"`
				Completeness string         `json:"completeness"`
			} `json:"match"`
		} `json:"summary"`
	}
	getJSON(t, base+"/api/fleet/overview", http.StatusOK, &ov)
	m := ov.Summary.Match
	want := q.Match()
	if m == nil || m.Services["matched"] != want.Services.Matched || m.Services["matched"] == 0 || m.Dependencies["matched"] != want.Dependencies.Matched ||
		m.Percent == nil || *m.Percent != *want.Percent || m.Completeness != string(want.Completeness) {
		t.Fatalf("summary.match %+v, want %+v", m, want)
	}
}
