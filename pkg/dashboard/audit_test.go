package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// auditRegistry lists every manifest of a path by tag (the tag schema).
type auditRegistry map[string]map[string]ociindex.Descriptor

func (f auditRegistry) Tags(_ context.Context, path string, fn func([]string) error) error {
	var names []string
	for t := range f[path] {
		names = append(names, t)
	}
	return fn(names)
}

func (f auditRegistry) Manifest(_ context.Context, path, ref string) (ociindex.Descriptor, error) {
	return f[path][ref], nil
}

func (auditRegistry) Referrers(context.Context, string, string, func([]ociindex.Descriptor) error) error {
	return ociindex.ErrReferrersUnsupported
}

func auditDesc(d, action, object string, at time.Time) ociindex.Descriptor {
	return ociindex.Descriptor{Digest: "sha256:" + strings.Repeat(d, 64), ArtifactType: "application/vnd.pacto.bundle.v1",
		Annotations: map[string]string{ociindex.AnnAction: action, ociindex.AnnActor: "ci", ociindex.AnnObject: object, ociindex.AnnCreated: at.Format(time.RFC3339)}}
}

func auditReader(t *testing.T) *auditlog.Reader {
	t.Helper()
	reg := auditRegistry{"ghcr.io/acme/svc": {
		"orders-1":  auditDesc("a", "published", "orders", ago(30)),
		"billing-1": auditDesc("b", "published", "billing", ago(20)),
		"offering":  auditDesc("c", "published", "postgresql", ago(10)),
	}}
	ix := ociindex.New(reg, ociindex.Options{Now: func() time.Time { return statsNowAt }})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/svc"); err != nil {
		t.Fatal(err)
	}
	return &auditlog.Reader{Index: ix, Paths: []string{"ghcr.io/acme/svc"}}
}

func auditPage(t *testing.T, opts Options, query string) auditlog.Page {
	t.Helper()
	code, raw := fetch(t, statsServer(t, opts), "/api/audit"+query)
	if code != http.StatusOK {
		t.Fatalf("GET /api/audit%s = %d: %s", query, code, raw)
	}
	var p auditlog.Page
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAuditNotServedWithoutAnIndex(t *testing.T) {
	srv := statsServer(t, Options{})
	for _, p := range []string{"/api/audit", "/api/audit/export"} {
		if code, _ := fetch(t, srv, p); code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", p, code)
		}
	}
	code, raw := fetch(t, srv, "/api/capabilities")
	if code != http.StatusOK || !strings.Contains(raw, `"auditLog":false`) {
		t.Fatalf("capabilities = %d %s", code, raw)
	}
}

// TestAuditCapabilityAndRoute pins what a CI comment's Audit log link needs:
// capabilities.auditLog and the #/audit route in the UI's view registry.
func TestAuditCapabilityAndRoute(t *testing.T) {
	code, raw := fetch(t, statsServer(t, Options{Audit: auditReader(t)}), "/api/capabilities")
	if code != http.StatusOK || !strings.Contains(raw, `"auditLog":true`) {
		t.Fatalf("capabilities = %d %s", code, raw)
	}
	views, err := os.ReadFile("frontend/views.yaml")
	if err != nil || !strings.Contains(string(views), "view: audit\n    url: '#/audit'") {
		t.Fatalf("views.yaml routes the Audit log elsewhere (%v)", err)
	}
}

func TestAuditFiltersPagesAndCounts(t *testing.T) {
	opts := Options{Audit: auditReader(t)}
	p := auditPage(t, opts, "?object=orders,postgresql&limit=1")
	if p.Total != 2 || len(p.Events) != 1 || p.Events[0].Object != "postgresql" || p.Next == "" || p.Completeness != auditlog.Complete {
		t.Fatalf("page = %+v", p)
	}
	p = auditPage(t, opts, "?since="+ago(25).Format(time.RFC3339)+"&until="+ago(5).Format(time.RFC3339))
	if p.Total != 2 || len(p.Buckets) == 0 {
		t.Fatalf("time page = %+v", p)
	}
	for _, q := range []string{"?since=yesterday", "?until=never", "?cursor=!!", "?did=waved"} {
		if code, _ := fetch(t, statsServer(t, opts), "/api/audit"+q); code != http.StatusUnprocessableEntity {
			t.Fatalf("%s = %d, want 422", q, code)
		}
	}
}

func TestAuditRestrictedViewerSeesNoHiddenService(t *testing.T) {
	q := statsFleetQuery(t, false)
	// A restricted viewer sees the services in their view; billing and the
	// platform's own postgresql offering are counted in hidden, never named.
	p := auditPage(t, Options{Audit: auditReader(t), Fleet: fleetOf(q), View: shopView}, "")
	if p.Hidden != 2 || p.Total != 1 || strings.Contains(mustJSON(t, p), "billing") || strings.Contains(mustJSON(t, p), "postgresql") {
		t.Fatalf("restricted page = %+v", p)
	}
	// A view that hides no service reads the platform's objects too.
	whole := func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }
	if p := auditPage(t, Options{Audit: auditReader(t), Fleet: fleetOf(q), View: whole}, ""); p.Hidden != 0 || p.Total != 3 {
		t.Fatalf("whole-view page = %+v", p)
	}
	if p := auditPage(t, Options{Audit: auditReader(t), Fleet: fleetOf(q)}, ""); p.Hidden != 0 || p.Total != 3 {
		t.Fatalf("local page = %+v", p)
	}
	broken := func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }
	for _, path := range []string{"/api/audit", "/api/audit/export"} {
		if code, _ := fetch(t, statsServer(t, Options{Audit: auditReader(t), Fleet: broken, View: shopView}), path); code != http.StatusServiceUnavailable {
			t.Fatalf("%s with no snapshot = %d, want 503", path, code)
		}
	}
}

// TestAuditReadsTheShowingScope is U37: the Audit log and its export read
// the one scope every page reads, so a team's log leaves out the events of
// other teams' services, and a scope that cannot be resolved keeps the whole
// log. R9-01: an object that is no service (the postgresql offering) belongs
// to no team, so a team's log counts only its services, as its page does.
func TestAuditReadsTheShowingScope(t *testing.T) {
	opts := Options{Audit: auditReader(t), Fleet: fleetOf(statsFleetQuery(t, false))}
	if p := auditPage(t, opts, "?scope=teams&teams=team:t"); p.Total != 2 || slices.ContainsFunc(p.Events, func(e auditlog.Event) bool { return e.Object == "postgresql" }) {
		t.Fatalf("team t's log = %+v", p)
	}
	if p := auditPage(t, opts, "?scope=teams&teams=team:nobody"); p.Total != 0 || p.Hidden != 0 {
		t.Fatalf("a team with no service = %+v", p)
	}
	if p := auditPage(t, opts, "?scope=me"); p.Total != 3 {
		t.Fatalf("an unresolved scope keeps the log: %+v", p)
	}
	if p := auditPage(t, Options{Audit: auditReader(t)}, "?scope=teams&teams=team:t"); p.Total != 3 {
		t.Fatalf("with no fleet the scope keeps the log: %+v", p)
	}
	srv := statsServer(t, opts)
	if code, raw := fetch(t, srv, "/api/audit/export?format=csv&scope=teams&teams=team:nobody"); code != http.StatusOK || strings.Contains(raw, "orders") {
		t.Fatalf("another team's export = %d %s", code, raw)
	}
	if code, raw := fetch(t, srv, "/api/audit/export?format=csv&scope=teams&teams=team:t"); code != http.StatusOK || !strings.Contains(raw, "orders") {
		t.Fatalf("team export = %d %s", code, raw)
	}
	for _, path := range []string{"/api/audit?scope=teams&teams=bad", "/api/audit/export?scope=teams&teams=bad"} {
		if code, _ := fetch(t, srv, path); code != http.StatusBadRequest {
			t.Fatalf("%s = %d, want 400", path, code)
		}
	}
	broken := func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }
	if code, _ := fetch(t, statsServer(t, Options{Audit: auditReader(t), Fleet: broken}), "/api/audit?scope=teams&teams=team:t"); code != http.StatusServiceUnavailable {
		t.Fatalf("scope with no snapshot = %d, want 503", code)
	}
}

// TestAuditKeepsARetiredServiceInItsTeam: a service the fleet no longer
// knows (retired) keeps its events in the team it belonged to when they were
// recorded (ociindex.AnnOwner), so its history stays findable under that
// team's scope and no other; the platform's own objects carry no owner and
// stay out of every team. The scope's figure (audit.events) and its export
// hold exactly the page's rows.
func TestAuditKeepsARetiredServiceInItsTeam(t *testing.T) {
	owned := func(d ociindex.Descriptor, owner string) ociindex.Descriptor {
		d.Annotations[ociindex.AnnOwner] = owner
		return d
	}
	reg := auditRegistry{"ghcr.io/acme/svc": {
		"orders-1":   auditDesc("a", "published", "orders", ago(30)),
		"retired-1":  owned(auditDesc("b", "published", "retired-svc", ago(20)), "team:t"),
		"retired-2":  owned(auditDesc("c", "removed", "retired-svc", ago(15)), "team:T-team"), // one team in another spelling
		"other-1":    owned(auditDesc("d", "removed", "elsewhere-svc", ago(12)), "team:other"),
		"platform-1": auditDesc("e", "published", "postgresql", ago(10)),
	}}
	ix := ociindex.New(reg, ociindex.Options{Now: func() time.Time { return statsNowAt }})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/svc"); err != nil {
		t.Fatal(err)
	}
	opts := Options{Audit: &auditlog.Reader{Index: ix, Paths: []string{"ghcr.io/acme/svc"}}, Fleet: fleetOf(statsFleetQuery(t, false))}
	objects := func(p auditlog.Page) []string {
		var out []string
		for _, e := range p.Events {
			out = append(out, e.Object)
		}
		slices.Sort(out)
		return out
	}
	for q, want := range map[string][]string{
		"scope=teams&teams=team:t":      {"orders", "retired-svc", "retired-svc"},
		"scope=teams&teams=team:other":  {"elsewhere-svc"},
		"scope=teams&teams=team:nobody": nil,
		"":                              {"elsewhere-svc", "orders", "postgresql", "retired-svc", "retired-svc"},
	} {
		p := auditPage(t, opts, "?"+q)
		if got := objects(p); !slices.Equal(got, want) || p.Total != len(want) {
			t.Errorf("%q: %v (total %d), want %v", q, got, p.Total, want)
		}
		code, raw := fetch(t, statsServer(t, opts), "/api/facts?keys=audit.events&object="+url.QueryEscape(q))
		var a facts.Answer
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &a) != nil || len(a.Facts) != 1 || !a.Facts[0].Known || a.Facts[0].Total != p.Total {
			t.Errorf("%q: audit.events = %d %s, the page holds %d rows", q, code, raw, p.Total)
		}
		code, csv := fetch(t, statsServer(t, opts), "/api/audit/export?format=csv&"+q)
		if code != http.StatusOK || strings.Contains(csv, "retired-svc") != slices.Contains(want, "retired-svc") {
			t.Errorf("%q: export = %d %s", q, code, csv)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAuditExportIsExactlyTheFilters(t *testing.T) {
	srv := statsServer(t, Options{Audit: auditReader(t)})
	for format, ct := range map[string]string{"ndjson": "application/x-ndjson", "csv": "text/csv; charset=utf-8"} {
		resp, err := http.Get(srv.URL + "/api/audit/export?format=" + format + "&object=orders,billing")
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		_ = resp.Body.Close()
		events, err := auditlog.ReadExport(&b)
		if err != nil || resp.Header.Get("Content-Type") != ct || resp.Header.Get("X-Pacto-Rows") != "2" || len(events) != 2 {
			t.Fatalf("%s export = %s %s %d events %v", format, resp.Header.Get("Content-Type"), resp.Header.Get("X-Pacto-Rows"), len(events), err)
		}
	}
	if code, _ := fetch(t, srv, "/api/audit/export?since=x"); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad since = %d", code)
	}
}

func TestAuditExportRefusesPastTheCap(t *testing.T) {
	reg := auditRegistry{"r.io/x": {}}
	for i := range auditlog.MaxExport + 1 {
		d := auditDesc("a", "published", "o", ago(1))
		d.Digest = fmt.Sprintf("sha256:%064d", i)
		reg["r.io/x"][strconv.Itoa(i)] = d
	}
	ix := ociindex.New(reg, ociindex.Options{Now: func() time.Time { return statsNowAt }})
	if err := ix.Sync(t.Context(), "r.io/x"); err != nil {
		t.Fatal(err)
	}
	code, raw := fetch(t, statsServer(t, Options{Audit: &auditlog.Reader{Index: ix, Paths: []string{"r.io/x"}}}), "/api/audit/export")
	if code != http.StatusUnprocessableEntity || !strings.Contains(raw, "narrow") {
		t.Fatalf("export past the cap = %d %s", code, raw)
	}
}

func TestAuditVerifyAgain(t *testing.T) {
	check := func(_ context.Context, e auditlog.Event) (bool, string, error) {
		switch e.Digest {
		case "gone":
			return false, "", nil
		case "down":
			return false, "", errors.New("timeout")
		}
		return true, auditlog.VerdictVerified, nil
	}
	srv := statsServer(t, Options{Audit: auditReader(t), AuditCheck: check})
	for digest, want := range map[string]string{"held": `"held":true`, "gone": "no longer", "down": `"verdict":"unknown"`} {
		body := `{"registry":"r.io","repository":"x","digest":"` + digest + `","verdict":"verified"}`
		resp, err := http.Post(srv.URL+"/api/audit/verify", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(b.String(), want) {
			t.Fatalf("verify %s = %d %s, want %s", digest, resp.StatusCode, b.String(), want)
		}
	}
	if code, _ := fetch(t, statsServer(t, Options{Audit: auditReader(t)}), "/api/audit/verify"); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Fatalf("verify without a checker = %d", code)
	}
}

// TestAuditEventsFactIsThePageCount: the fact audit.events and its parts
// audit.events.<group> (Live.AuditEvents) count the events the page counts for
// the same filters, and the parts, asked in one request with it, add up to it;
// filters the log refuses are a refusal.
func TestAuditEventsFactIsThePageCount(t *testing.T) {
	opts := Options{Audit: auditReader(t), Fleet: fleetOf(statsFleetQuery(t, false))}
	srv := statsServer(t, opts)
	facts1 := func(keys []string, object string) (int, map[string]facts.Fact) {
		t.Helper()
		code, raw := fetch(t, srv, "/api/facts?keys="+strings.Join(keys, ",")+"&object="+url.QueryEscape(object))
		var a facts.Answer
		out := map[string]facts.Fact{}
		if code == http.StatusOK {
			if err := json.Unmarshal([]byte(raw), &a); err != nil || len(a.Facts) != len(keys) {
				t.Fatalf("%v %q: %s", keys, object, raw)
			}
			for _, f := range a.Facts {
				out[f.Key] = f
			}
		}
		return code, out
	}
	fact := func(key, object string) (int, facts.Fact) {
		code, m := facts1([]string{key}, object)
		return code, m[key]
	}
	keys := []string{"audit.events"}
	for _, g := range auditlog.Groups {
		keys = append(keys, "audit.events."+g)
	}
	for _, q := range []string{"", "object=orders,postgresql", "scope=teams&teams=team:t", "action=published&since=" + ago(25).Format(time.RFC3339)} {
		want := auditPage(t, opts, "?"+q).Total
		_, m := facts1(keys, q)
		if f := m["audit.events"]; !f.Known || f.Total != want {
			t.Errorf("%q: audit.events %+v, the page counts %d", q, f, want)
		}
		sum := 0
		for _, g := range auditlog.Groups {
			sum += m["audit.events."+g].Total
		}
		if sum != want || m["audit.events."+auditlog.GroupApproved].Total != 0 {
			t.Errorf("%q: the groups add up to %d over %d", q, sum, want)
		}
	}
	for _, bad := range []string{"since=yesterday", "nosuch=1", "%zz"} {
		if code, _ := fact("audit.events", bad); code != http.StatusUnprocessableEntity {
			t.Errorf("%q answered %d, want 422", bad, code)
		}
	}
	if code, _ := fact("audit.events", "scope=teams&teams=bad"); code < 400 {
		t.Errorf("a scope the fleet refuses answered %d", code)
	}
}

func TestAuditKnownNeedsARegistryRead(t *testing.T) {
	regs := []auditlog.RegistryState{{Registry: "a", State: auditlog.RegistryRead}, {Registry: "b", State: auditlog.RegistryUnknown}}
	for named, want := range map[string]bool{"": true, "a": true, "b": false, "c": true} {
		if got := auditKnown(regs, strings.Fields(named)); got != want {
			t.Errorf("named %q: known %v, want %v", named, got, want)
		}
	}
}

// TestAuditDidServesEveryVerb (RC33): the did filter's values are the verbs
// the Audit log answers (auditlog.Verbs), each one, so the client's question
// is typed from them and never keeps a table of action ids; the facts read of
// a figure refuses an unknown verb as the page does.
func TestAuditDidServesEveryVerb(t *testing.T) {
	f, _ := reflect.TypeFor[AuditFilterParams]().FieldByName("Did")
	if got, want := strings.Split(f.Tag.Get("enum"), ","), slices.Sorted(maps.Keys(auditlog.Verbs)); !slices.Equal(got, want) {
		t.Fatalf("did enum %v, want the verbs %v", got, want)
	}
	in, err := auditParams("did=approved,froze")
	if err != nil || !slices.Equal(in.Did, []string{"approved", "froze"}) {
		t.Fatalf("auditParams did = %v, %v", in.Did, err)
	}
	if _, err := (AuditFilterParams{Did: []string{"waved"}}).filter(); err == nil {
		t.Fatal("an unknown verb filters")
	}
}

// TestAuditObjectKind: an event about a data source or a member cluster's
// target snapshot says so (objectKind), read from the fleet's sources and
// never from the shape of its name; a service, a block or a name the fleet
// holds no source of says nothing, and with no fleet read nothing is said.
func TestAuditObjectKind(t *testing.T) {
	reg := auditRegistry{"ghcr.io/acme/svc": {
		"a": auditDesc("a", "published", "mesh-eu", ago(30)),
		"b": auditDesc("b", "published", "targets-eu", ago(20)),
		"c": auditDesc("c", "published", "orders", ago(10)),
	}}
	ix := ociindex.New(reg, ociindex.Options{Now: func() time.Time { return statsNowAt }})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/svc"); err != nil {
		t.Fatal(err)
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("mesh-eu", "mesh", &fleet.Collection{}),
		fleet.NewMemorySource("targets-eu", fleet.SourceKindTargetSnapshot, &fleet.Collection{}))
	if err != nil {
		t.Fatal(err)
	}
	r := &auditlog.Reader{Index: ix, Paths: []string{"ghcr.io/acme/svc"}}
	got := map[string]string{}
	for _, e := range auditPage(t, Options{Audit: r, Fleet: fleetOf(fleet.NewQuery(snap))}, "").Events {
		got[e.Object] = e.ObjectKind
	}
	if want := map[string]string{"mesh-eu": "source", "targets-eu": "cluster", "orders": ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("object kinds = %v, want %v", got, want)
	}
	broken := func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }
	for _, e := range auditPage(t, Options{Audit: r, Fleet: broken}, "").Events {
		if e.ObjectKind != "" {
			t.Errorf("with no fleet read %s = %q", e.Object, e.ObjectKind)
		}
	}
}
