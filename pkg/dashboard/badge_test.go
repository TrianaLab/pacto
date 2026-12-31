package dashboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

func TestParseBadgeOptIn(t *testing.T) {
	in, err := ParseBadgeOptIn([]string{"team:billing", "dri:ana", "service:invoices"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		owner, service string
		want           bool
	}{
		{"team:billing", "web", true}, {"dri:ana", "web", true}, {"", "invoices", true},
		{"team:payments", "web", false}, {"", "web", false}, {"", "team:billing", false},
	} {
		if got := in(c.owner, c.service); got != c.want {
			t.Errorf("%q %q = %v", c.owner, c.service, got)
		}
	}
	for _, bad := range []string{"billing", "team:", "service:", "group:x", "service: x", "team: x", ""} {
		if _, err := ParseBadgeOptIn([]string{bad}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

const (
	badgeIssuer = "https://token.actions.githubusercontent.com"
	badgeSigner = "https://github.com/acme/invoices/.github/workflows/release.yml@refs/heads/main"
)

// badgeSvc is one revision of the badge fleet: name, registry domain, owner
// team, namespace (none: no target) and whether CI signed it from
// github.com/acme/invoices; partial makes the source that reads it partial.
type badgeSvc struct {
	name, domain, team, ns string
	signed, partial        bool
}

// badgeFleetOf builds a Kubernetes fleet of svcs, marking golden a golden
// path and ghost an inferred service.
func badgeFleetOf(t *testing.T, svcs ...badgeSvc) *fleet.Query {
	t.Helper()
	col := &fleet.Collection{}
	for i, s := range svcs {
		c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: s.name, Version: "1.0.0", Owner: contract.Owner{Team: s.team}}}
		digest := validDigest(fmt.Sprintf("%x", i+10))
		prov := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned}}
		if s.signed {
			prov = &fleet.BundleProvenance{
				Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: badgeSigner, Issuer: badgeIssuer,
					SignerRepository: "https://github.com/acme/invoices", SignerWorkflow: "https://github.com/acme/invoices/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "3407020656", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"},
				Signers: []fleet.VerifiedSigner{{Subject: badgeSigner, Issuer: badgeIssuer, Class: "ci"}}}
		}
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: s.domain, Digest: digest, Provenance: prov})
		if s.partial {
			col.Limitations = append(col.Limitations, fleet.Limitation{Code: "BUNDLE_UNREADABLE", Message: "one bundle could not be read"})
		}
		if s.ns != "" {
			col.Targets = append(col.Targets, fleet.RawTarget{Scope: s.ns, Kind: fleet.SourceKindKubernetes, Name: s.name, Service: s.name, Domain: s.domain, Digest: digest, Compliance: fleet.StatusCompliant})
		}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return statsNowAt.Add(-time.Hour) }},
		fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	for _, svc := range snap.Services {
		switch svc.Name {
		case "golden":
			svc.Template = true
		case "ghost":
			svc.Declaration = fleet.DeclarationInferred
		}
	}
	return fleet.NewQuery(snap)
}

// badgeFleet is invoices (team billing, namespace shop, signed by its own
// workflow from github.com/acme/invoices), vault (billing, namespace
// secret), two dup services in two registries, the golden path golden, the
// inferred ghost (all billing) and optout (team payments).
func badgeFleet(t *testing.T) *fleet.Query {
	t.Helper()
	return badgeFleetOf(t,
		badgeSvc{name: "invoices", team: "billing", ns: "shop", signed: true},
		badgeSvc{name: "vault", team: "billing", ns: "secret"},
		badgeSvc{name: "dup", domain: "ghcr.io/a", team: "billing", ns: "shop"},
		badgeSvc{name: "dup", domain: "ghcr.io/b", team: "billing", ns: "shop"},
		badgeSvc{name: "golden", team: "billing"},
		badgeSvc{name: "ghost", team: "billing", ns: "shop"},
		badgeSvc{name: "optout", team: "payments", ns: "shop"})
}

// planRec is an impact run of service from repo on ref whose gate reached
// verdict at at.
func planRec(service, repo, ref, verdict string, at time.Time) runrecord.Record {
	r := ciRec(runrecord.KindImpact, service, sha('a'), sha('b'), at)
	r.Gate, r.Repository, r.Ref = &runrecord.Gate{Verdict: verdict}, repo, ref
	return r
}

func badgeOpts(q *fleet.Query, set *stats.RecordSet) Options {
	o := Options{Fleet: fleetOf(q), Badges: []string{"team:billing"}, Now: func() time.Time { return statsNowAt }}
	if set != nil {
		o.Stats = fixedSet(*set)
	}
	return o
}

func badgeGet(o Options, path string, header ...string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	NewServer(o).APIHandler().ServeHTTP(rec, r)
	return rec
}

// sameAnswer reports whether a and b have the same status, headers and body.
func sameAnswer(a, b *httptest.ResponseRecorder) bool {
	return a.Code == b.Code && a.Body.String() == b.Body.String() && maps.EqualFunc(a.Header(), b.Header(), slices.Equal)
}

func TestBadgeRouteServesOptedIn(t *testing.T) {
	rec := badgeGet(badgeOpts(badgeFleet(t), nil), "/badge/invoices/completeness.svg")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(body, "<title>completeness: ") || !strings.HasPrefix(body, "<svg") ||
		rec.Header().Get("Content-Security-Policy") != "default-src 'none'; style-src 'unsafe-inline'" {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), body)
	}
}

// TestBadgeNotOptedInAnswersLikeMissing: a missing, hidden, ambiguous,
// inferred, golden-path or opted-out service and a bad metric get one
// answer, byte for byte, headers included.
func TestBadgeNotOptedInAnswersLikeMissing(t *testing.T) {
	q := badgeFleet(t)
	o := badgeOpts(q, &stats.RecordSet{})
	missing := badgeGet(o, "/badge/no-such-service/ci-plan.svg")
	if missing.Code != http.StatusNotFound || missing.Header().Get("ETag") != "" || missing.Header().Get("Cache-Control") != "no-store" ||
		missing.Header().Get("X-Content-Type-Options") != "nosniff" || missing.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("missing: %d %v", missing.Code, missing.Header())
	}
	viewer := o
	viewer.View = shopView
	for name, got := range map[string]*httptest.ResponseRecorder{
		"hidden":      badgeGet(viewer, "/badge/vault/ci-plan.svg"),
		"ambiguous":   badgeGet(o, "/badge/dup/ci-plan.svg"),
		"inferred":    badgeGet(o, "/badge/ghost/ci-plan.svg"),
		"golden path": badgeGet(o, "/badge/golden/ci-plan.svg"),
		"opted out":   badgeGet(o, "/badge/optout/ci-plan.svg"),
		"bad metric":  badgeGet(o, "/badge/invoices/coverage.svg"),
		"no .svg":     badgeGet(o, "/badge/invoices/ci-plan"),
		"png":         badgeGet(o, "/badge/invoices/ci-plan.png"),
	} {
		if !sameAnswer(got, missing) {
			t.Errorf("%s: %d %v %q", name, got.Code, got.Header(), got.Body)
		}
	}
	if got := badgeGet(o, "/badge/vault/ci-plan.svg"); got.Code != http.StatusOK {
		t.Fatalf("the fixture hides vault unrestricted: %d", got.Code)
	}
}

// TestBadgeRestrictedViewHidesService: a caller whose view does not reach
// an opted-in service's namespace gets the constant 404.
func TestBadgeRestrictedViewHidesService(t *testing.T) {
	o := badgeOpts(badgeFleet(t), nil)
	o.Badges = []string{"service:vault"}
	if got := badgeGet(o, "/badge/vault/match.svg"); got.Code != http.StatusOK {
		t.Fatalf("unrestricted: %d", got.Code)
	}
	o.View = shopView
	if !sameAnswer(badgeGet(o, "/badge/vault/match.svg"), badgeGet(o, "/badge/missing/match.svg")) {
		t.Fatal("a hidden service answered unlike a missing one")
	}
}

func TestBadgeRouteAbsentWithoutOptIn(t *testing.T) {
	q := badgeFleet(t)
	for _, badges := range [][]string{nil, {"nonsense"}} {
		o := Options{Fleet: fleetOf(q), Badges: badges, UI: testUI()}
		if rec := badgeGet(o, "/badge/invoices/ci-plan.svg"); strings.HasPrefix(rec.Body.String(), "<svg") {
			t.Errorf("%v served a badge", badges)
		}
	}
}

// TestBadgeUnavailableFleetIs503ForEveryName: a fleet that is not there
// answers one 503 for every name.
func TestBadgeUnavailableFleetIs503ForEveryName(t *testing.T) {
	for name, fl := range map[string]func(context.Context) (*fleet.Query, error){
		"error": func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") },
		"nil":   func(context.Context) (*fleet.Query, error) { return nil, nil },
	} {
		o := Options{Fleet: fl, Badges: []string{"team:billing"}}
		first := badgeGet(o, "/badge/invoices/ci-plan.svg")
		if first.Code != http.StatusServiceUnavailable || first.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %v", name, first.Code, first.Header())
		}
		for _, path := range []string{"/badge/vault/match.svg", "/badge/no-such/completeness.svg", "/badge/invoices/coverage.svg"} {
			if !sameAnswer(badgeGet(o, path), first) {
				t.Errorf("%s %s answers differently", name, path)
			}
		}
	}
}

// TestBadgeViewErrorIs503NeverBase: a view that fails is the constant 503,
// never the whole fleet's badge; so is a run-record read that fails.
func TestBadgeViewErrorIs503NeverBase(t *testing.T) {
	q := badgeFleet(t)
	down := badgeGet(Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }, Badges: []string{"team:billing"}}, "/badge/invoices/ci-plan.svg")
	o := badgeOpts(q, nil)
	o.View = func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, errors.New("no review") }
	for _, path := range []string{"/badge/invoices/ci-plan.svg", "/badge/missing/ci-plan.svg"} {
		if got := badgeGet(o, path); !sameAnswer(got, down) {
			t.Errorf("view error %s: %d %q", path, got.Code, got.Body)
		}
	}
	o = badgeOpts(q, nil)
	o.Stats = func(context.Context, []string) (stats.RecordSet, error) {
		return stats.RecordSet{}, errors.New("dial tcp secret.internal")
	}
	if got := badgeGet(o, "/badge/invoices/ci-plan.svg"); !sameAnswer(got, down) {
		t.Errorf("run-record read error: %d %q", got.Code, got.Body)
	}
}

// TestBadgeServedHeadersAndETag: a served badge is cached privately, varies
// by cookie, carries an ETag and answers a matching If-None-Match with 304;
// an open host caches publicly.
func TestBadgeServedHeadersAndETag(t *testing.T) {
	o := badgeOpts(badgeFleet(t), nil)
	got := badgeGet(o, "/badge/invoices/match.svg")
	etag := got.Header().Get("ETag")
	if got.Code != http.StatusOK || got.Header().Get("Cache-Control") != "private, max-age=60, must-revalidate" || got.Header().Get("Vary") != "Cookie" ||
		!strings.HasPrefix(etag, `"`) || got.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", got.Code, got.Header())
	}
	if again := badgeGet(o, "/badge/invoices/match.svg"); again.Header().Get("ETag") != etag {
		t.Error("the same badge changed its ETag")
	}
	nm := badgeGet(o, "/badge/invoices/match.svg", "If-None-Match", etag)
	if nm.Code != http.StatusNotModified || nm.Body.Len() != 0 || nm.Header().Get("ETag") != etag || nm.Header().Get("Vary") != "Cookie" {
		t.Errorf("If-None-Match: %d %v %q", nm.Code, nm.Header(), nm.Body)
	}
	if other := badgeGet(o, "/badge/invoices/match.svg", "If-None-Match", `"other"`); other.Code != http.StatusOK {
		t.Errorf("a stale ETag: %d", other.Code)
	}
	o.Auth = &Auth{Routes: http.NotFoundHandler(), Middleware: func(h http.Handler) http.Handler { return h }}
	if got := badgeGet(o, "/badge/invoices/match.svg"); got.Header().Get("Cache-Control") != "public, max-age=60, must-revalidate" {
		t.Errorf("open host: %v", got.Header())
	}
}

// TestBadgeBehindAuth: the badge route sits behind the identity layer, so
// a dashboard that refuses a signed-out caller refuses every name alike.
func TestBadgeBehindAuth(t *testing.T) {
	o := badgeOpts(badgeFleet(t), nil)
	o.Auth = &Auth{Login: true, Routes: http.NotFoundHandler(), State: func(*http.Request) AuthState { return AuthState{} },
		Middleware: func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "sign in", http.StatusUnauthorized) })
		}}
	base := serveOptions(t, o)
	var first string
	for _, path := range []string{"/badge/invoices/ci-plan.svg", "/badge/no-such/ci-plan.svg", "/badge/vault/match.svg"} {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || (first != "" && string(body) != first) {
			t.Errorf("%s: %d %q", path, resp.StatusCode, body)
		}
		first = string(body)
	}
}

// TestBadgeHandlerReadsRuns: the ci-plan badge reads the stats repository
// through the dashboard's reader.
func TestBadgeHandlerReadsRuns(t *testing.T) {
	set := recordSet(planRec("invoices", "acme/invoices", "refs/heads/main", runrecord.VerdictClear, ago(2)))
	got := badgeGet(badgeOpts(badgeFleet(t), &set), "/badge/invoices/ci-plan.svg")
	if body := got.Body.String(); got.Code != http.StatusOK || !strings.Contains(body, ">checked</text>") || !strings.Contains(body, "refs/heads/main") {
		t.Fatalf("%d %s", got.Code, body)
	}
}

// TestBadgeFutureDatedRunIsNotChecked: a run dated past the clock skew is
// dropped, so the badge stays unknown.
func TestBadgeFutureDatedRunIsNotChecked(t *testing.T) {
	set := recordSet(planRec("invoices", "acme/invoices", "refs/heads/main", runrecord.VerdictClear, statsNowAt.Add(24*time.Hour)))
	got := badgeGet(badgeOpts(badgeFleet(t), &set), "/badge/invoices/ci-plan.svg")
	if body := got.Body.String(); got.Code != http.StatusOK || !strings.Contains(body, ">unknown</text>") || !strings.Contains(body, `fill="`+badgeFill[fleet.BadgeToneUnknown]+`"`) {
		t.Fatalf("%d %s", got.Code, body)
	}
}

// TestBadgeEveryStateOfEveryMetric: over HTTP each state of each metric
// shows its word, its fill and the reason in its title; every unknown is
// grey.
func TestBadgeEveryStateOfEveryMetric(t *testing.T) {
	q := badgeFleet(t)
	run := func(verdict, ref string) *stats.RecordSet {
		set := recordSet(planRec("invoices", "acme/invoices", ref, verdict, ago(2)))
		return &set
	}
	cases := []struct {
		name, path string
		set        *stats.RecordSet
		word, tone string
		title      []string
	}{
		{"ci-plan clear", "invoices/ci-plan", run(runrecord.VerdictClear, "refs/heads/main"), "checked", fleet.BadgeToneOK, []string{"refs/heads/main", "from unsigned CI run records"}},
		{"ci-plan blocked", "invoices/ci-plan", run(runrecord.VerdictBlocked, "refs/tags/v1"), "blocked", fleet.BadgeToneErr, []string{"refs/tags/v1", "from unsigned CI run records"}},
		{"ci-plan unverified", "invoices/ci-plan", run(runrecord.VerdictUnverified, "refs/heads/main"), "unknown", fleet.BadgeToneUnknown, []string{"refs/heads/main", "from unsigned CI run records"}},
		{"ci-plan pull request only", "invoices/ci-plan", run(runrecord.VerdictClear, "refs/pull/7"), "unknown", fleet.BadgeToneUnknown, []string{"on a branch or tag"}},
		{"ci-plan no stats repository", "invoices/ci-plan", nil, "unknown", fleet.BadgeToneUnknown, []string{"no stats repository"}},
		{"ci-plan not signed", "optout/ci-plan", run(runrecord.VerdictClear, "refs/heads/main"), "unknown", fleet.BadgeToneUnknown, []string{"no verified CI publish"}},
		{"match checked", "invoices/match", nil, "checked", fleet.BadgeToneOK, []string{"run as declared"}},
		{"match blocked", "idle/match", nil, "blocked", fleet.BadgeToneErr, []string{"declared and observed differ"}},
		{"match partial", "patchy/match", nil, "unknown", fleet.BadgeToneUnknown, []string{"is partial"}},
		{"completeness percent", "invoices/completeness", nil, "%", fleet.BadgeToneNeutral, []string{"of the applicable contract sections"}},
		{"completeness partial", "patchy/completeness", nil, "unknown", fleet.BadgeToneUnknown, []string{"is partial"}},
	}
	for _, c := range cases {
		o := badgeOpts(q, c.set)
		o.Badges = []string{"team:billing", "team:payments"}
		switch strings.Split(c.path, "/")[0] {
		case "idle": // declared, runs nowhere
			o.Fleet = fleetOf(badgeFleetOf(t, badgeSvc{name: "idle", team: "billing"}))
		case "patchy":
			o.Fleet = fleetOf(badgeFleetOf(t, badgeSvc{name: "patchy", team: "billing", ns: "shop", partial: true}))
		}
		got := badgeGet(o, "/badge/"+c.path+".svg")
		body := got.Body.String()
		if got.Code != http.StatusOK || !strings.Contains(body, c.word+"</text>") || !strings.Contains(body, `fill="`+badgeFill[c.tone]+`"`) {
			t.Errorf("%s: %d %s", c.name, got.Code, body)
		}
		for _, w := range c.title {
			if !strings.Contains(body, w) {
				t.Errorf("%s: the title lacks %q: %s", c.name, w, body)
			}
		}
		if c.tone == fleet.BadgeToneUnknown && strings.Contains(body, badgeFill[fleet.BadgeToneOK]) {
			t.Errorf("%s: an unknown badge is green", c.name)
		}
	}
}

// TestRenderBadgeEscapes: each tone has its fill, unknown is never the
// green one, and the label, value and reason are escaped.
func TestRenderBadgeEscapes(t *testing.T) {
	green := badgeFill[fleet.BadgeToneOK]
	for _, tone := range []string{fleet.BadgeToneOK, fleet.BadgeToneErr, fleet.BadgeToneNeutral, fleet.BadgeToneUnknown} {
		svg := string(renderBadge("ci <plan>", `w&"`, tone, `a <b> & "c"`))
		title := "ci &lt;plan&gt;: w&amp;&#34;, a &lt;b&gt; &amp; &#34;c&#34;"
		if !strings.Contains(svg, `fill="`+badgeFill[tone]+`"`) || !strings.Contains(svg, "<title>"+title+"</title>") ||
			!strings.Contains(svg, `aria-label="`+title+`"`) || !strings.Contains(svg, ">ci &lt;plan&gt;</text>") || !strings.Contains(svg, ">w&amp;&#34;</text>") {
			t.Errorf("%s: %s", tone, svg)
		}
		if tone != fleet.BadgeToneOK && strings.Contains(svg, green) {
			t.Errorf("%s uses the green fill", tone)
		}
	}
}
