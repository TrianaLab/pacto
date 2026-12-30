package auditlog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// fakeRegistry holds tagged manifests per path; every manifest is listed by
// tag, so a referrer is a tagged manifest naming a subject (the tag schema).
type fakeRegistry struct {
	tags map[string]map[string]ociindex.Descriptor
	fail map[string]bool
}

func (f *fakeRegistry) Tags(_ context.Context, path string, fn func([]string) error) error {
	if f.fail[path] {
		return errors.New("unreachable")
	}
	var names []string
	for t := range f.tags[path] {
		names = append(names, t)
	}
	slices.Sort(names)
	return fn(names)
}

func (f *fakeRegistry) Manifest(_ context.Context, path, ref string) (ociindex.Descriptor, error) {
	if d, ok := f.tags[path][ref]; ok {
		return d, nil
	}
	for _, d := range f.tags[path] {
		if d.Digest == ref {
			return d, nil
		}
	}
	return ociindex.Descriptor{}, errors.New("not found")
}

func (f *fakeRegistry) Referrers(context.Context, string, string, func([]ociindex.Descriptor) error) error {
	return ociindex.ErrReferrersUnsupported
}

var now = time.Date(2026, 11, 22, 9, 40, 0, 0, time.UTC)

func dig(s string) string { return "sha256:" + strings.Repeat("0", 64-len(s)) + s }

func desc(name, kind, action, actor, object, subject string, at time.Time) ociindex.Descriptor {
	return ociindex.Descriptor{Digest: dig(name), MediaType: "application/vnd.oci.image.manifest.v1+json", ArtifactType: kind, Subject: subject,
		Annotations: map[string]string{ociindex.AnnAction: action, ociindex.AnnActor: actor, ociindex.AnnObject: object, ociindex.AnnCreated: at.Format(time.RFC3339)}}
}

// fixture: two registries (one unreachable repository in the second), a
// contract with three revisions and their referrers, a dangling referrer and
// an unsigned one.
func fixture(t *testing.T) Reader {
	t.Helper()
	day := func(d int) time.Time { return now.AddDate(0, 0, -d) }
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{
		"ghcr.io/acme/payments": {
			"1.0.0": desc("a1", "contract", "published", "ci", "payments", "", day(3)),
			"1.1.0": desc("a2", "contract", "published", "ci", "payments", "", day(2)),
			"r1":    desc("r1", "decision", "approved", "alice", "payments", dig("a1"), day(2).Add(time.Hour)),
			"r2":    desc("r2", "decision", "promoted", "agent:claude on behalf of ana", "payments", dig("a2"), day(1)),
			"lost":  desc("lost", "decision", "approved", "bob", "payments", dig("gone"), day(1).Add(time.Hour)),
		},
		"ghcr.io/acme/secret": {"1.0.0": desc("s1", "contract", "published", "ci", "secret", "", day(1))},
		"eu.acme.io/platform/offerings": {
			"0.1.0": desc("o1", "offering", "published", "ci", "postgresql", "", day(4)),
		},
		"eu.acme.io/platform/down": {},
	}, fail: map[string]bool{"eu.acme.io/platform/down": true}}
	verdicts := map[string]string{dig("o1"): VerdictUnsigned}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }, Verdict: func(_ context.Context, _ string, d ociindex.Descriptor) string {
		if v, ok := verdicts[d.Digest]; ok {
			return v
		}
		return VerdictVerified
	}})
	paths := []string{"ghcr.io/acme/payments", "ghcr.io/acme/secret", "eu.acme.io/platform/offerings", "eu.acme.io/platform/down"}
	_ = ix.SyncAll(t.Context(), paths) // the unreachable repository fails; the others stay indexed
	return Reader{Index: ix, Paths: paths}
}

func objects(es []Event) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = strings.TrimLeft(strings.TrimPrefix(e.Digest, "sha256:"), "0")
	}
	return out
}

func count(cs []Count, v string) int {
	for _, c := range cs {
		if c.Value == v {
			return c.Count
		}
	}
	return -1
}

func TestReadPagesNewestFirstWithFacetsBucketsAndCompleteness(t *testing.T) {
	rd := fixture(t)
	p, err := rd.Read(Filter{Limit: 3}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := objects(p.Events); !slices.Equal(got, []string{"lost", "r2", "s1"}) || p.Next == "" || p.Total != 7 {
		t.Fatalf("page = %v next %q total %d", got, p.Next, p.Total)
	}
	checkRegistries(t, p)
	// the registries alone are the page's, whatever the filter
	if got := rd.Registries(); !reflect.DeepEqual(got, p.Registries) {
		t.Fatalf("Registries() = %+v, a page lists %+v", got, p.Registries)
	}
	// every page counts the chains of every event passing the filter: payments (its referrers and the dangling one
	// under it), secret and the offering
	if p.Chains != 3 {
		t.Fatalf("chains = %d over a page of %d, want 3", p.Chains, len(p.Events))
	}
	if one, _ := rd.Read(Filter{Kinds: []string{"decision"}}, nil); one.Chains != 1 {
		t.Fatalf("decision chains = %d, want 1", one.Chains)
	}
	if !p.Events[0].Dangling || p.Events[1].Dangling {
		t.Fatalf("dangling = %+v", p.Events[:2])
	}
	if len(p.Buckets) != 4 || p.Buckets[3].Count != 3 {
		t.Fatalf("buckets = %+v", p.Buckets)
	}
	// Each day splits its count by action, so the strip can stack them.
	for _, b := range p.Buckets {
		n := 0
		for _, a := range b.Actions {
			n += a.Count
		}
		if n != b.Count {
			t.Fatalf("bucket %v actions %+v do not sum to %d", b.Day, b.Actions, b.Count)
		}
	}
}

func checkRegistries(t *testing.T, p Page) {
	t.Helper()
	if p.Completeness != Partial || len(p.Registries) != 2 || p.Registries[0].Registry != "eu.acme.io" || p.Registries[0].State != RegistryUnknown ||
		len(p.Registries[0].Reasons) != 1 || p.Registries[1].State != RegistryRead || p.Registries[1].Events != 6 || !p.AsOf.Equal(now) {
		t.Fatalf("registries = %+v asOf %v", p.Registries, p.AsOf)
	}
}

func TestReadPagesWithTheCursor(t *testing.T) {
	rd := fixture(t)
	p, _ := rd.Read(Filter{Limit: 3}, nil)
	next, err := rd.Read(Filter{Limit: 3, Cursor: p.Next}, nil)
	if err != nil {
		t.Fatal(err)
	}
	last, _ := rd.Read(Filter{Limit: 3, Cursor: next.Next}, nil)
	if got := append(objects(next.Events), objects(last.Events)...); !slices.Equal(got, []string{"r1", "a2", "a1", "o1"}) || last.Next != "" {
		t.Fatalf("rest = %v", got)
	}
}

func TestReadFacetsCountEveryOtherFilter(t *testing.T) {
	rd := fixture(t)
	p, err := rd.Read(Filter{Actions: []string{"approved", "promoted"}, Kinds: []string{"decision"}, Verdicts: []string{"refused-value"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 0 || len(p.Events) != 0 || p.Events == nil {
		t.Fatalf("no verdict matches: %+v", p)
	}
	if count(p.Facets.Verdicts, VerdictVerified) != 3 || count(p.Facets.Verdicts, FilterDangling) != 1 || count(p.Facets.Verdicts, "refused-value") != 0 {
		t.Fatalf("verdict facet = %+v", p.Facets.Verdicts)
	}
	if count(p.Facets.Actions, "approved") != 0 {
		t.Fatalf("an action facet under a verdict nothing passes counts nothing: %+v", p.Facets.Actions)
	}
}

func TestReadFilterSets(t *testing.T) {
	rd := fixture(t)
	p, _ := rd.Read(Filter{Actions: []string{"approved", "promoted"}}, nil)
	if p.Total != 3 || count(p.Facets.Actions, "published") != 4 || count(p.Facets.Kinds, "decision") != 3 || count(p.Facets.Kinds, "contract") != -1 {
		t.Fatalf("facets = %+v total %d", p.Facets, p.Total)
	}
	p, _ = rd.Read(Filter{Verdicts: []string{FilterDangling}}, nil)
	if got := objects(p.Events); !slices.Equal(got, []string{"lost"}) {
		t.Fatalf("dangling = %v", got)
	}
	p, _ = rd.Read(Filter{Since: now.AddDate(0, 0, -2), Until: now.AddDate(0, 0, -1)}, nil)
	if got := objects(p.Events); !slices.Equal(got, []string{"r1", "a2"}) || len(p.Buckets) != 4 {
		t.Fatalf("time = %v buckets %+v", got, p.Buckets)
	}
}

func TestReadRegistryAndRepositoryFilters(t *testing.T) {
	rd := fixture(t)
	p, _ := rd.Read(Filter{Registries: []string{"eu.acme.io"}, Objects: []string{"postgresql"}, Actors: []string{"ci"}, Repositories: []string{"platform/offerings"}}, nil)
	if got := objects(p.Events); !slices.Equal(got, []string{"o1"}) || p.Events[0].Verdict != VerdictUnsigned || count(p.Facets.Registries, "ghcr.io") != -1 {
		t.Fatalf("narrow = %v facets %+v", got, p.Facets.Registries)
	}
	p, _ = rd.Read(Filter{Repositories: []string{"acme/secret"}}, nil)
	if count(p.Facets.Registries, "ghcr.io") != 1 {
		t.Fatalf("repository is no facet: %+v", p.Facets.Registries)
	}
}

func TestReadMatchesDigestOrObjectAtTag(t *testing.T) {
	rd := fixture(t)
	for match, want := range map[string]string{"PAYMENTS@1.1": "a2", "sha256:" + strings.Repeat("0", 62) + "o1": "o1", "  ": ""} {
		p, _ := rd.Read(Filter{Match: match}, nil)
		if want == "" {
			if p.Total != 7 {
				t.Fatalf("blank match total %d", p.Total)
			}
			continue
		}
		if got := objects(p.Events); !slices.Equal(got, []string{want}) {
			t.Fatalf("match %q = %v", match, got)
		}
	}
}

func TestReadHidesWhatTheReaderMayNotSee(t *testing.T) {
	rd := fixture(t)
	p, err := rd.Read(Filter{}, func(o string) bool { return o != "secret" })
	if err != nil {
		t.Fatal(err)
	}
	if p.Hidden != 1 || p.Total != 6 || count(p.Facets.Objects, "secret") != -1 || slices.Contains(objects(p.Events), "s1") {
		t.Fatalf("hidden %d total %d objects %+v", p.Hidden, p.Total, p.Facets.Objects)
	}
	p, _ = rd.Read(Filter{Kinds: []string{"offering"}}, func(o string) bool { return o != "secret" })
	if p.Hidden != 0 {
		t.Fatalf("a hidden event another filter refuses is not counted: %d", p.Hidden)
	}
}

func TestReadRefusesAForeignCursor(t *testing.T) {
	rd := fixture(t)
	for _, c := range []string{"!!", "e30"} {
		if _, err := rd.Read(Filter{Cursor: c}, nil); !errors.Is(err, ErrBadCursor) {
			t.Fatalf("cursor %q: %v", c, err)
		}
	}
}

func TestFacetKeepsSelectedValuesPastTheCap(t *testing.T) {
	m := map[string]int{}
	for i := range MaxFacetValues + 5 {
		m[fmt.Sprintf("v%03d", i)] = i + 1
	}
	got := facet(m, []string{"v000", "missing"})
	if len(got) != MaxFacetValues+2 || got[0].Value != fmt.Sprintf("v%03d", MaxFacetValues+4) || got[len(got)-1] != (Count{Value: "missing"}) {
		t.Fatalf("facet = %d values, first %+v last %+v", len(got), got[0], got[len(got)-1])
	}
}

func TestExportRoundTripsInBothFormats(t *testing.T) {
	rd := fixture(t)
	events, first, err := rd.Collect(Filter{}, nil)
	if err != nil || len(events) != 7 || first.Total != 7 {
		t.Fatalf("collect = %d events, %v", len(events), err)
	}
	events = append(events, Event{Digest: dig("x"), Verdict: VerdictUnknown})
	for _, format := range []string{FormatNDJSON, FormatCSV} {
		var b bytes.Buffer
		if err := Write(&b, format, events); err != nil {
			t.Fatal(err)
		}
		back, err := ReadExport(&b)
		if err != nil {
			t.Fatal(format, err)
		}
		if len(back) != len(events) || back[0].Digest != events[0].Digest || !back[0].Dangling || !back[0].Time.Equal(events[0].Time) ||
			!slices.Equal(back[3].Tags, events[3].Tags) || !back[7].Time.IsZero() {
			t.Fatalf("%s round trip = %+v", format, back)
		}
	}
	if err := Write(&bytes.Buffer{}, "xml", events); err == nil {
		t.Fatal("an unknown format is refused")
	}
}

// The CSV says where each event happened and what an approval accepted, and
// an export written before those columns still reads (unified audit round 1,
// U38).
func TestCSVExportKeepsWhereAndReadsAnOlderHeader(t *testing.T) {
	var b bytes.Buffer
	if err := Write(&b, FormatCSV, []Event{{Digest: dig("p"), Action: "promoted", Environment: "prod", Cluster: "eu-prod", Accepted: []string{"vuln/a", "budget/b"}}}); err != nil {
		t.Fatal(err)
	}
	if head, _, _ := strings.Cut(b.String(), "\n"); !strings.HasSuffix(head, ",environment,cluster,accepted,approvedPast") {
		t.Fatalf("header = %q", head)
	}
	back, err := ReadExport(&b)
	if err != nil || len(back) != 1 || back[0].Environment != "prod" || back[0].Cluster != "eu-prod" || !slices.Equal(back[0].Accepted, []string{"vuln/a", "budget/b"}) {
		t.Fatalf("read = %+v, %v", back, err)
	}
	old := strings.Join(csvHeader, ",") + "\n,r,repo," + dig("o") + ",,false,k,approved,a,o,verified,\n"
	if back, err := ReadExport(strings.NewReader(old)); err != nil || len(back) != 1 || back[0].Environment != "" {
		t.Fatalf("older header = %+v, %v", back, err)
	}
}

func TestCollectRefusesAnExportPastTheCap(t *testing.T) {
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"r.io/x": {}}}
	for i := range MaxExport + 1 {
		f.tags["r.io/x"][fmt.Sprint(i)] = desc(fmt.Sprint(i), "k", "a", "b", "c", "", now)
	}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	if err := ix.Sync(t.Context(), "r.io/x"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (Reader{Index: ix, Paths: []string{"r.io/x"}}).Collect(Filter{}, nil); !errors.Is(err, ErrExportTooLarge) {
		t.Fatalf("collect = %v", err)
	}
}

func TestCollectReadsEveryPage(t *testing.T) {
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"r.io/x": {}}}
	for i := range MaxLimit + 1 {
		f.tags["r.io/x"][fmt.Sprint(i)] = desc(fmt.Sprint(i), "k", "a", "b", "c", "", now.Add(-time.Duration(i)*time.Second))
	}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	if err := ix.Sync(t.Context(), "r.io/x"); err != nil {
		t.Fatal(err)
	}
	events, _, err := (Reader{Index: ix, Paths: []string{"r.io/x"}}).Collect(Filter{Cursor: "ignored"}, func(string) bool { return true })
	if err != nil || len(events) != MaxLimit+1 {
		t.Fatalf("collect = %d, %v", len(events), err)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteSurfacesWriterErrors(t *testing.T) {
	for _, format := range []string{FormatNDJSON, FormatCSV} {
		if err := Write(failWriter{}, format, []Event{{Digest: "a"}}); err == nil {
			t.Fatalf("%s: a failed write is reported", format)
		}
	}
}

func TestReadExportRefusesWhatItCannotRead(t *testing.T) {
	for in, want := range map[string]string{
		"":               "empty",
		"{\"time\":1}\n": "row 1",
		"a,b\n":          "no \"time\" column",
		"\"x\n":          "quote",
		strings.Join(csvHeader, ",") + "\nnope,,,,,,,,,,,\n": "row 1",
	} {
		if _, err := ReadExport(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ReadExport(%q) = %v, want %q", in, err, want)
		}
	}
}

func TestVerifyReportsRowsThatNoLongerHold(t *testing.T) {
	acc := []string{"vuln/pacto.vulnerabilities"}
	events := []Event{{Digest: "a", Verdict: VerdictVerified}, {Digest: "b", Verdict: VerdictVerified, Registry: "r", Repository: "x"}, {Digest: "c", Verdict: VerdictVerified},
		{Digest: "d", Verdict: VerdictUnsigned}, {Digest: "e", Verdict: VerdictVerified, Accepted: acc}, {Digest: "f", Verdict: VerdictVerified},
		{Digest: "g", Verdict: VerdictVerified, Accepted: acc}} // g says it accepts one, and its manifest names no signed approval
	got := Verify(t.Context(), events, func(_ context.Context, e Event) (Recheck, error) {
		switch e.Digest {
		case "b":
			return Recheck{}, nil
		case "c":
			return Recheck{Present: true}, errors.New("timeout")
		case "e", "f": // the signed record accepts one unknown: e says so, f says none
			return Recheck{Present: true, Verdict: VerdictVerified, Signed: true, Accepted: acc}, nil
		}
		return Recheck{Present: true, Verdict: VerdictVerified}, nil
	})
	if len(got) != 5 || got[0].Row != 2 || !strings.Contains(got[0].Why, "r/x") || !strings.HasPrefix(got[1].Why, "unknown") || !strings.Contains(got[2].Why, "verified now") ||
		got[3].Row != 6 || !strings.Contains(got[3].Why, "the export says no unknown") || got[4].Row != 7 || !strings.HasPrefix(got[4].Why, "unknown: the export says it accepts") {
		t.Fatalf("findings = %+v", got)
	}
	// what an approval approved past is checked as what it accepted is: h matches its signed record, i drops the
	// failure the record approved past, j says one with no signed approval to check it against
	past := []string{"budget/pacto.errorbudget"}
	got = Verify(t.Context(), []Event{{Digest: "h", Verdict: VerdictVerified, ApprovedPast: past}, {Digest: "i", Verdict: VerdictVerified}, {Digest: "j", Verdict: VerdictVerified, ApprovedPast: past}},
		func(_ context.Context, e Event) (Recheck, error) {
			if e.Digest == "j" {
				return Recheck{Present: true, Verdict: VerdictVerified}, nil
			}
			return Recheck{Present: true, Verdict: VerdictVerified, Signed: true, ApprovedPast: past}, nil
		})
	if len(got) != 2 || got[0].Row != 2 || !strings.Contains(got[0].Why, "approves past [\"budget/pacto.errorbudget\"], the export says no failure") ||
		got[1].Row != 3 || !strings.HasPrefix(got[1].Why, "unknown: the export says it approves past") {
		t.Fatalf("approved-past findings = %+v", got)
	}
}

func TestReadEnvironmentFilterKeepsTheEventsAboutIt(t *testing.T) {
	into := func(d ociindex.Descriptor, env string) ociindex.Descriptor {
		d.Annotations[ociindex.AnnEnvironment] = env
		return d
	}
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/payments": {
		"1.0.0": desc("a1", "contract", "published", "ci", "payments", "", now.Add(-3*time.Hour)),
		"r1":    into(desc("r1", "decision", "approved", "alice", "payments", dig("a1"), now.Add(-2*time.Hour)), "test"),
		"r2":    into(desc("r2", "decision", "promoted", "ana", "payments", dig("a1"), now.Add(-time.Hour)), "prod"),
	}}}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	_ = ix.SyncAll(t.Context(), []string{"ghcr.io/acme/payments"})
	p, _ := Reader{Index: ix, Paths: []string{"ghcr.io/acme/payments"}}.Read(Filter{Environments: []string{"prod"}}, nil)
	if got := objects(p.Events); !slices.Equal(got, []string{"r2"}) || p.Total != 1 || p.Events[0].Environment != "prod" {
		t.Fatalf("environment prod = %v total %d", got, p.Total)
	}
	// RC33: who approved is the events the verb names, never the whole log
	if p, _ := (Reader{Index: ix, Paths: []string{"ghcr.io/acme/payments"}}).Read(Filter{Verbs: []string{"approved", "froze"}}, nil); !slices.Equal(objects(p.Events), []string{"r1"}) {
		t.Fatalf("did approved = %v", objects(p.Events))
	}
	// a search finds a row by the environment it shows (round 3 W10)
	if p, _ := (Reader{Index: ix, Paths: []string{"ghcr.io/acme/payments"}}).Read(Filter{Match: "PROD"}, nil); !slices.Equal(objects(p.Events), []string{"r2"}) {
		t.Fatalf("search prod = %v", objects(p.Events))
	}
	// and by who did it and what they did (R12-12, RC60: "claude" found nothing beside rows by "claude (agent)")
	for match, want := range map[string]string{"ANA": "r2", "approved": "r1"} {
		if p, _ := (Reader{Index: ix, Paths: []string{"ghcr.io/acme/payments"}}).Read(Filter{Match: match}, nil); !slices.Equal(objects(p.Events), []string{want}) {
			t.Fatalf("search %q = %v", match, objects(p.Events))
		}
	}
}

// Within keeps the events of the objects the Showing scope holds (U37).
func TestReadWithinKeepsTheScopesObjects(t *testing.T) {
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/svc": {
		"p": desc("p1", "contract", "published", "ci", "payments", "", now.Add(-2*time.Hour)),
		"o": desc("o1", "contract", "published", "ci", "orders", "", now.Add(-time.Hour)),
	}}}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	_ = ix.SyncAll(t.Context(), []string{"ghcr.io/acme/svc"})
	p, _ := Reader{Index: ix, Paths: []string{"ghcr.io/acme/svc"}}.Read(Filter{Within: func(o string) bool { return o == "orders" }}, nil)
	if p.Total != 1 || p.Events[0].Object != "orders" {
		t.Fatalf("within orders = %+v", p.Events)
	}
}

func TestEventCodeFromAnnotation(t *testing.T) {
	refused := desc("x1", "decision", "refused", "agent:refunds-agent on behalf of alice@acme.io", "payments", "", now.Add(-time.Hour))
	refused.Annotations[ociindex.AnnCode] = "AgentsMayNotApprove"
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/payments": {
		"refused":   refused,
		"published": desc("x2", "contract", "published", "ci", "payments", "", now.Add(-2*time.Hour)),
	}}}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/payments"); err != nil {
		t.Fatal(err)
	}
	p, err := Reader{Index: ix, Paths: []string{"ghcr.io/acme/payments"}}.Read(Filter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Events) != 2 || p.Events[0].Code != "AgentsMayNotApprove" || p.Events[1].Code != "" {
		t.Fatalf("events = %+v", p.Events)
	}
}

// TestOutsidePlanEventNamesWhere: a change recorded outside a plan reads its
// action, environment and cluster from the record's annotations, so the
// Audit log can badge it and say where it was seen.
func TestOutsidePlanEventNamesWhere(t *testing.T) {
	d := desc("o1", "outside-plan", "outsidePlanApplied", "kubectl:alice", "Deployment payments/payments", "", now.Add(-time.Hour))
	d.Annotations[ociindex.AnnEnvironment] = "prod"
	d.Annotations[ociindex.AnnCluster] = "eu-prod"
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/pacto-targets": {"o1": d}}}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/pacto-targets"); err != nil {
		t.Fatal(err)
	}
	p, err := Reader{Index: ix, Paths: []string{"ghcr.io/acme/pacto-targets"}}.Read(Filter{}, nil)
	if err != nil || len(p.Events) != 1 || p.Events[0].Action != "outsidePlanApplied" || p.Events[0].Environment != "prod" || p.Events[0].Cluster != "eu-prod" {
		t.Fatalf("events = %+v %v", p.Events, err)
	}
}

// TestVersionOfStripsEveryActionWord (R16-14, RC22): a record's tag that
// spells its version with what happened to it (1.2.0-accepted-2, the demo's
// exception) names the version for every action the vocabulary records, so
// no row reads a tag plus an action as the version. A prerelease stays.
func TestVersionOfStripsEveryActionWord(t *testing.T) {
	for k, m := range Actions {
		for _, s := range []string{k, m.Words} {
			if f := strings.Fields(s); len(f) > 0 {
				if got := VersionOf([]string{"1.2.0-" + f[0] + "-2"}, "payments"); got != "1.2.0" {
					t.Errorf("the tag of a %q record, 1.2.0-%s-2, names %q, not 1.2.0", k, f[0], got)
				}
			}
		}
	}
	if got := VersionOf([]string{"1.2.0-beta.2"}, "payments"); got != "1.2.0-beta.2" {
		t.Errorf("a prerelease names %q", got)
	}
}

// TestVersionOf (R15-fields): the version an event names is served, the rule
// the dashboard's audit rows read instead of parsing a tag.
func TestVersionOf(t *testing.T) {
	for _, c := range []struct {
		tags   []string
		object string
		want   string
	}{
		{nil, "x", ""},
		{[]string{"0.2.0-refused"}, "x", "0.2.0"},
		{[]string{"0.2.0-approved-ab12"}, "x", "0.2.0"},
		{[]string{"1.4.0-signed"}, "x", "1.4.0"},
		{[]string{"2.1.3-today"}, "x", "2.1.3"},
		{[]string{"vuln-5"}, "vuln", "revision 5"},
		{[]string{"1.0.0-rc.1"}, "x", "1.0.0-rc.1"},
		{[]string{"v1.2.3", "latest"}, "x", "v1.2.3"},
		{[]string{"readiness-6"}, "readiness", "revision 6"},
		{[]string{"readiness-six"}, "readiness", ""},
		{[]string{"run-0012-promoted"}, "run", ""},
		{[]string{"latest"}, "", ""},
		{[]string{"7"}, "", ""},
	} {
		if got := VersionOf(c.tags, c.object); got != c.want {
			t.Errorf("VersionOf(%q, %q) = %q, want %q", c.tags, c.object, got, c.want)
		}
	}
}

// TestWhoIsOneRowPerIdentity (R17-20, RC38): the Who facet counts and filters by the one identity record (pkg/identity), so
// a person's events under their login and under oidc:<login>, and an agent's under its service account and on behalf of a
// person, are one row each, and a filter in any spelling selects every one of them.
func TestWhoIsOneRowPerIdentity(t *testing.T) {
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/payments": {
		"a": desc("a", "decision", "approved", "alice@example.com", "payments", "", now.Add(-4*time.Hour)),
		"b": desc("b", "decision", "approved", "oidc:Alice@example.com", "payments", "", now.Add(-3*time.Hour)),
		"c": desc("c", "decision", "promoted", "agent:claude on behalf of alice@example.com", "payments", "", now.Add(-2*time.Hour)),
		"d": desc("d", "decision", "promoted", "system:serviceaccount:agents:claude", "payments", "", now.Add(-time.Hour)),
	}}}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	paths := []string{"ghcr.io/acme/payments"}
	if err := ix.SyncAll(t.Context(), paths); err != nil {
		t.Fatal(err)
	}
	rd := Reader{Index: ix, Paths: paths}
	p, err := rd.Read(Filter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Facets.Actors) != 2 || count(p.Facets.Actors, "alice@example.com") != 2 || count(p.Facets.Actors, "agent:claude") != 2 {
		t.Fatalf("Who = %+v, want alice@example.com 2 and agent:claude 2", p.Facets.Actors)
	}
	if q, _ := rd.Read(Filter{Actors: []string{"oidc:alice@example.com"}}, nil); q.Total != 2 {
		t.Fatalf("a Who filter in another spelling selects %d events, want 2", q.Total)
	}
}

// Every event carries the label a person reads (maintainer finding 2026-12-29: the chain view titled an untagged
// revision by its digest, then "revision not named" on promotions of known versions): its version from its tags, else
// the fleet's revision index by its digest (NameRevisions), else none; never a digest.
func TestEventLabelIsVersionOrWords(t *testing.T) {
	d := "sha256:" + strings.Repeat("a", 64)
	for _, c := range []struct {
		tags []string
		want string
	}{{nil, ""}, {[]string{"run-0012-promoted"}, ""}, {[]string{"1.2.0"}, "1.2.0"}, {[]string{"check-4"}, "revision 4"}} {
		e := event(&ociindex.Entry{Digest: d, Object: "check", Tags: c.tags}, false)
		if e.Label != c.want || strings.Contains(e.Label, "sha256:") {
			t.Errorf("tags %v: label %q, want %q", c.tags, e.Label, c.want)
		}
	}
	// a promotion of a published version names it from the index by the revision it refers to
	idx := map[string]string{"sha256:pub": "1.4.0"}
	evs := []Event{{Digest: "sha256:rec", Subject: "sha256:pub"}, {Digest: "sha256:unknown"}, {Digest: d, Version: "2.0.0"}}
	NameRevisions(evs, func(x string) string { return idx[x] })
	if evs[0].Label != "1.4.0" || evs[0].Version != "1.4.0" || evs[1].Label != "" || evs[2].Label != "2.0.0" {
		t.Errorf("named: %+v", evs)
	}
}
