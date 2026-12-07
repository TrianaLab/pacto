package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// eventFleetQuery: app depends on lib as required and web as optional; each
// runs on a fresh Kubernetes target.
func eventFleetQuery(t *testing.T) *fleet.Query {
	t.Helper()
	return eventFleetQueryOffering(t, "")
}

// eventFleetQueryOffering is eventFleetQuery with lib and a second, unused
// provider lib2 providing offering (no provider when offering is empty).
func eventFleetQueryOffering(t *testing.T, offering string) *fleet.Query {
	t.Helper()
	now := time.Now().UTC()
	ev := now.Add(-time.Hour)
	hex := map[string]string{"lib": "a", "app": "b", "web": "c", "lib2": "e"}
	offerings, version := map[string]string{}, "2.0"
	if offering != "" {
		offerings["lib"], offerings["lib2"], version = offering, offering, "2.4"
	}
	bundle := func(name, team string, deps ...contract.Dependency) fleet.RawRevision {
		b := &contract.Bundle{Contract: &contract.Contract{
			PactoVersion: version,
			Service:      contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: team}, Offering: offerings[name]},
			Dependencies: deps,
		}, RawYAML: []byte(name), FS: fstest.MapFS{}}
		if offering != "" {
			b.RawYAML = nil // unvalidated, so its declared offering is read
		}
		return fleet.RawRevision{Bundle: b, ResolvedRef: "oci://x/" + name + "@" + validDigest(hex[name]), Digest: validDigest(hex[name])}
	}
	target := func(name string) fleet.RawTarget {
		return fleet.RawTarget{Scope: "prod", Kind: fleet.SourceKindKubernetes, Name: name, Service: name,
			ResolvedRef: "oci://x/" + name + "@" + validDigest(hex[name]), Digest: validDigest(hex[name]), EvidenceAt: &ev}
	}
	revs := []fleet.RawRevision{
		bundle("lib", "team-l"),
		bundle("app", "team-a", contract.Dependency{Name: "lib", Ref: "oci://x/lib", Required: true}),
		bundle("web", "team-w", contract.Dependency{Name: "lib", Ref: "oci://x/lib"}),
	}
	targets := []fleet.RawTarget{target("lib"), target("app"), target("web")}
	if offering != "" {
		revs, targets = append(revs, bundle("lib2", "team-l2")), append(targets, target("lib2"))
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("local", "local", &fleet.Collection{
			Revisions: revs,
			Targets:   targets,
		}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// noImpact registers POST /api/fleet/impact; an event never calls it.
func noImpact(t *testing.T) impactProviderFunc {
	return func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
		t.Error("an event request must not call the contract impact provider")
		return nil, errors.New("unexpected")
	}
}

func eventServer(t *testing.T, o Options) string {
	t.Helper()
	q := eventFleetQuery(t)
	o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
	if o.Impact == nil {
		o.Impact = noImpact(t)
	}
	return serveOptions(t, o)
}

// libKey is lib's service key; base is unused, so every call reads alike.
func libKey(t *testing.T, _ string) string {
	t.Helper()
	v, err := eventFleetQuery(t).GetService("lib")
	if err != nil {
		t.Fatal(err)
	}
	return string(v.Service.Key)
}

func tally(buckets []impact.TallyBucket, key string) int {
	for _, b := range buckets {
		if b.Key == key {
			return b.Count
		}
	}
	return 0
}

func TestImpactEventUnavailable(t *testing.T) {
	base := eventServer(t, Options{})
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: libKey(t, base)}, http.StatusOK, &out)
	if out.Event == nil || out.Event.Kind != impact.EventUnavailable || out.Gate != impact.GateUnverified || out.SnapshotID == "" {
		t.Fatalf("answer = %+v", out.Product)
	}
	if tally(out.Consumers.ByOutcome, impact.EffectBreaks) != 1 || tally(out.Consumers.ByOutcome, impact.EffectMayDegrade) != 1 {
		t.Errorf("byOutcome = %+v, want one breaks and one may-degrade", out.Consumers.ByOutcome)
	}
	for _, c := range out.Consumers.Items {
		if c.CompatibilityVerdict == impact.CompatibilityCompatible {
			t.Errorf("%s is compatible in an event answer", c.Service.Key)
		}
	}
}

func TestImpactEventNeedsServiceKey(t *testing.T) {
	base := eventServer(t, Options{})
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable}, http.StatusUnprocessableEntity, nil)
	// An event is asked of one service, never between two revisions.
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: libKey(t, base), FromRevisionKey: "a", ToRevisionKey: "b"}, http.StatusUnprocessableEntity, nil)
	// A contract request without both keys is refused before anything is read.
	postJSON(t, base+"/api/fleet/impact", impactRequest{ToRevisionKey: "b"}, http.StatusUnprocessableEntity, nil)
}

func TestImpactEventHiddenServiceNotFound(t *testing.T) {
	q := viewQuery(t)
	base := serveOptions(t, Options{
		Fleet: func(context.Context) (*fleet.Query, error) { return q, nil },
		View: func(_ context.Context, q *fleet.Query) (*fleet.Query, error) {
			return q.Restrict(func(_, ns string) bool { return ns == "shop" }, nil), nil
		},
		Impact: noImpact(t),
		Auth:   &Auth{Login: true, Routes: http.NotFoundHandler(), Middleware: func(h http.Handler) http.Handler { return h }, State: func(*http.Request) AuthState { return AuthState{SignedIn: true} }},
	})
	_, hidden := call(t, http.MethodPost, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: "secret-svc"})
	code, missing := call(t, http.MethodPost, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: "no-such-svc"})
	if code != http.StatusNotFound || hidden["detail"] != missing["detail"] || hidden["status"] != missing["status"] {
		t.Errorf("hidden %v and missing %v must answer the same 404", hidden, missing)
	}
	code, _ = call(t, http.MethodPost, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: "shop-svc"})
	if code != http.StatusOK {
		t.Errorf("a visible service answered %d", code)
	}
}

func TestImpactEventRevisionOnlyRegressed(t *testing.T) {
	base := eventServer(t, Options{})
	key := libKey(t, base)
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: key, Revision: dRun}, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventRegressed, ServiceKey: key}, http.StatusUnprocessableEntity, nil)
}

// libStage is a Stage of lib that lists digest as failed.
func libStage(digest string) delivery.StageObject {
	st := delivery.StageObject{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: "lib-prod"}}
	st.Spec.Service = delivery.ServiceRef{Name: "lib"}
	st.Status.FailedDigests = []string{digest}
	return st
}

func regressed(t *testing.T, base, revision string) ProductImpact {
	t.Helper()
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventRegressed, ServiceKey: libKey(t, base), Revision: revision}, http.StatusOK, &out)
	return out
}

func limitation(p ProductImpact, code string) string {
	for _, l := range p.Limitations.Items {
		if l.Code == code {
			return l.Message
		}
	}
	return ""
}

func TestImpactEventRegressionReadsCallerDelivery(t *testing.T) {
	other := libStage(dNext)
	other.Spec.Service.Name = "app"
	f := &fakeDelivery{stages: []delivery.StageObject{libStage(dRun), other},
		history: &delivery.History{Stage: delivery.StageNow{Name: "lib-prod"}, Entries: []delivery.HistoryEntry{{Type: delivery.TypeRollback, Reason: "error rate", Record: "rec-1",
			Pointer: &delivery.PointerChange{Before: dRun, After: dNext}}}}}
	var asked bool
	base := eventServer(t, Options{Delivery: func(r *http.Request) (DeliveryAPI, error) {
		asked = r != nil
		return f, nil
	}})
	out := regressed(t, base, dRun)
	if !asked {
		t.Error("delivery must be read with the request's own identity")
	}
	kinds := map[string]bool{}
	for _, e := range out.Regression {
		kinds[e.Kind] = true
		if e.Stage != "lib-prod" {
			t.Errorf("evidence from another service's Stage: %+v", e)
		}
	}
	if !kinds[impact.RegressionFailed] || !kinds[impact.RegressionRollback] {
		t.Errorf("regression = %+v, want the failed digest and the rollback", out.Regression)
	}
	if m := limitation(out, impact.LimitationDeliveryEvidenceUnavailable); m != "" {
		t.Errorf("evidence read in full yet limited: %s", m)
	}
	// A version names no single artifact.
	if m := limitation(regressed(t, base, "1.0.0"), impact.LimitationDeliveryEvidenceUnavailable); !strings.Contains(m, "artifact digest") {
		t.Errorf("version limitation = %q", m)
	}
	// A history that cannot be read is named, never read as no rollback.
	f.historyErr = errors.New("records unreachable")
	if m := limitation(regressed(t, base, dRun), impact.LimitationDeliveryEvidenceUnavailable); !strings.Contains(m, "shop/lib-prod") {
		t.Errorf("unreadable history limitation = %q", m)
	}
	// A namespace the caller may not list is named.
	f.historyErr, f.forbidAll, f.stageNS = nil, true, []string{"shop", "vault"}
	f.forbid = map[string]bool{"vault": true}
	if m := limitation(regressed(t, base, dRun), impact.LimitationDeliveryEvidenceUnavailable); !strings.Contains(m, "vault") {
		t.Errorf("forbidden namespace limitation = %q", m)
	}
	// A listing that fails outright is the reason, never "no failure".
	f.forbidAll, f.listErr = false, Refuse(http.StatusBadGateway, refusal.ClusterUnreachable, "apiserver timed out")
	if m := limitation(regressed(t, base, dRun), impact.LimitationDeliveryEvidenceUnavailable); strings.Contains(m, "apiserver timed out") {
		t.Errorf("failed listing limitation = %q", m)
	}
	f.listErr = errors.New("connection reset")
	if m := limitation(regressed(t, base, dRun), impact.LimitationDeliveryEvidenceUnavailable); !strings.Contains(m, refusal.CauseHidden) {
		t.Errorf("failed listing limitation = %q", m)
	}
}

// A person's rollback off the digest leaves failedDigests unchanged, so the
// history of a Stage that does not list the digest is read and cited too.
func TestImpactEventRegressionReadsManualRollback(t *testing.T) {
	st := libStage(dRun)
	st.Status.FailedDigests = nil
	f := &fakeDelivery{stages: []delivery.StageObject{st},
		history: &delivery.History{Stage: delivery.StageNow{Name: "lib-prod"}, Entries: []delivery.HistoryEntry{{Type: delivery.TypeRollback, Reason: "error rate 30%",
			Pointer: &delivery.PointerChange{Before: dRun, After: dNext}}}}}
	base := eventServer(t, Options{Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	out := regressed(t, base, dRun)
	if len(out.Regression) != 1 || out.Regression[0].Kind != impact.RegressionRollback || strings.Contains(out.GateReason, "recorded no failure") {
		t.Fatalf("a manual rollback off the digest is evidence: %+v %q", out.Regression, out.GateReason)
	}
}

func TestImpactEventRegressionNoDeliveryHost(t *testing.T) {
	base := eventServer(t, Options{})
	if m := limitation(regressed(t, base, dRun), impact.LimitationDeliveryEvidenceUnavailable); !strings.Contains(m, "no cluster") {
		t.Errorf("limitation = %q", m)
	}
}

func TestImpactEventRegressionForbidden(t *testing.T) {
	base := eventServer(t, Options{Delivery: func(*http.Request) (DeliveryAPI, error) {
		return nil, Refuse(http.StatusForbidden, refusal.ClusterRefused, "you may not read delivery in shop")
	}})
	out := regressed(t, base, dRun)
	if m := limitation(out, impact.LimitationDeliveryEvidenceUnavailable); !strings.Contains(m, "you may not read delivery in shop") {
		t.Errorf("limitation = %q", m)
	}
	if len(out.Regression) != 0 || strings.Contains(out.GateReason, "recorded no failure") {
		t.Errorf("a refused read must never read as no failure: %q", out.GateReason)
	}
}

func TestImpactEventOutcomeFilter(t *testing.T) {
	base := eventServer(t, Options{})
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: libKey(t, base), Outcome: impact.EffectMayDegrade}, http.StatusOK, &out)
	if out.Consumers.Count != 1 || out.Consumers.Items[0].Effect != impact.EffectMayDegrade || out.Consumers.Total != 2 {
		t.Errorf("filtered page = %+v", out.Consumers)
	}
}

// TestImpactRequestContractStillWorks: today's body (two revision keys, no
// event) answers through the contract provider as before.
func TestImpactRequestContractStillWorks(t *testing.T) {
	var called bool
	base := eventServer(t, Options{Impact: func(_ context.Context, snap *fleet.FleetSnapshot, _, _ string, _ bool) (*impact.Result, error) {
		called = true
		return &impact.Result{SnapshotID: snap.SnapshotID, Classification: "NON_BREAKING", Gate: impact.GateClear}, nil
	}})
	v, err := eventFleetQuery(t).GetService("lib")
	if err != nil {
		t.Fatal(err)
	}
	rev := string(v.Revisions[0].Key)
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{FromRevisionKey: rev, ToRevisionKey: rev}, http.StatusOK, &out)
	if !called || out.Event != nil || out.Classification != "NON_BREAKING" || out.OldRevision == nil {
		t.Errorf("contract answer = %+v", out.Product)
	}
}

func TestImpactOwnerRefsHaveHrefs(t *testing.T) {
	base := eventServer(t, Options{})
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: libKey(t, base)}, http.StatusOK, &out)
	if out.ChangedOwner == nil || out.ChangedOwner.Href == "" || out.ChangedOwner.Key != "team:team-l" {
		t.Errorf("changed owner = %+v", out.ChangedOwner)
	}
	if !hrefsNonEmpty(out.Owners.Items...) || out.Owners.Count != 2 {
		t.Errorf("owners = %+v", out.Owners)
	}
	for _, c := range out.Consumers.Items {
		if c.OwnerRef == nil || c.OwnerRef.Href == "" || len(c.Targets) == 0 || !hrefsNonEmpty(c.Targets...) {
			t.Errorf("%s owner %+v targets %+v", c.Service.Key, c.OwnerRef, c.Targets)
		}
	}
}

// TestImpactUncontractedCallerHasNoHref: a caller no contract describes has
// no page to link to.
func TestImpactUncontractedCallerHasNoHref(t *testing.T) {
	p := toProductImpact(&impact.Product{Consumers: impact.ConsumersPage{Items: []impact.ProductConsumer{
		{Service: fleet.EntityRef{Kind: fleet.KindService, Key: "ghost"}, Uncontracted: true},
	}}})
	if h := p.Consumers.Items[0].Service.Href; h != "" {
		t.Errorf("uncontracted caller links to %q", h)
	}
}

// TestImpactTemplatesHaveHrefs: golden paths to review link to their page.
func TestImpactTemplatesHaveHrefs(t *testing.T) {
	p := toProductImpact(&impact.Product{Templates: fleet.RefPreview{Total: 1, Count: 1, Items: []fleet.EntityRef{{Kind: fleet.KindService, Key: "http-path", Label: "http-path"}}}})
	if p.Templates.Total != 1 || !hrefsNonEmpty(p.Templates.Items...) {
		t.Errorf("templates = %+v", p.Templates)
	}
}

func offeringServer(t *testing.T, view func(context.Context, *fleet.Query) (*fleet.Query, error)) string {
	t.Helper()
	q := eventFleetQueryOffering(t, "db")
	o := Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Impact: noImpact(t), View: view}
	if view != nil {
		o.Auth = &Auth{Login: true, Routes: http.NotFoundHandler(), Middleware: func(h http.Handler) http.Handler { return h }, State: func(*http.Request) AuthState { return AuthState{SignedIn: true} }}
	}
	return serveOptions(t, o)
}

// TestImpactOfferingEvent: offeringKey asks the event of every provider of
// the offering; the answer's service is the offering itself, with its page.
func TestImpactOfferingEvent(t *testing.T) {
	base := offeringServer(t, nil)
	for _, kind := range []string{impact.EventUnavailable, impact.EventRemoved} {
		var out ProductImpact
		postJSON(t, base+"/api/fleet/impact", impactRequest{Event: kind, OfferingKey: "db"}, http.StatusOK, &out)
		checkOfferingAnswer(t, kind, &out)
	}
}

// checkOfferingAnswer asserts the subject, providers and consumers of an
// offering answer over offeringServer's fleet.
func checkOfferingAnswer(t *testing.T, kind string, out *ProductImpact) {
	t.Helper()
	if out.Event == nil || out.Event.Offering != "db" || out.Event.Service != "" {
		t.Fatalf("%s event = %+v", kind, out.Event)
	}
	if out.Service.Kind != fleet.KindOffering || out.Service.Href != "/fleet/offerings/db" {
		t.Errorf("%s service = %+v, want the offering page", kind, out.Service)
	}
	if out.Offering == nil || out.Offering.Href != out.Service.Href {
		t.Errorf("%s offering = %+v", kind, out.Offering)
	}
	if len(out.Providers) != 2 || !hrefsNonEmpty(out.Providers...) || out.Providers[0].Owner == "" {
		t.Errorf("%s providers = %+v", kind, out.Providers)
	}
	if out.ChangedOwner != nil {
		t.Errorf("%s changed owner = %+v, want none on an offering answer", kind, out.ChangedOwner)
	}
	checkOfferingConsumers(t, kind, out)
}

// checkOfferingConsumers: app breaks, web may degrade and no provider is
// its own consumer.
func checkOfferingConsumers(t *testing.T, kind string, out *ProductImpact) {
	t.Helper()
	if tally(out.Consumers.ByOutcome, impact.EffectBreaks) != 1 || tally(out.Consumers.ByOutcome, impact.EffectMayDegrade) != 1 {
		t.Errorf("%s byOutcome = %+v", kind, out.Consumers.ByOutcome)
	}
	for _, c := range out.Consumers.Items {
		if c.Service.Href == "" || c.Service.Label == "lib2" || c.Service.Label == "lib" {
			t.Errorf("%s consumer = %+v", kind, c.Service)
		}
	}
}

func TestImpactOfferingNeedsOneSubject(t *testing.T) {
	base := offeringServer(t, nil)
	lib := libKey(t, base)
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: lib, OfferingKey: "db"}, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable}, http.StatusUnprocessableEntity, nil)
	// An offering is asked as an event, never between two revisions.
	postJSON(t, base+"/api/fleet/impact", impactRequest{OfferingKey: "db", FromRevisionKey: "a", ToRevisionKey: "b"}, http.StatusUnprocessableEntity, nil)
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventRemoved, OfferingKey: "db", FromRevisionKey: "a", ToRevisionKey: "b"}, http.StatusUnprocessableEntity, nil)
}

func TestImpactOfferingRegressed422(t *testing.T) {
	base := offeringServer(t, nil)
	code, body := call(t, http.MethodPost, base+"/api/fleet/impact", impactRequest{Event: impact.EventRegressed, OfferingKey: "db", Revision: "1.0.0"})
	if code != http.StatusUnprocessableEntity || !strings.Contains(fmt.Sprint(body), "one revision") {
		t.Errorf("regressed offering = %d %v", code, body)
	}
}

// TestImpactOfferingHiddenNotFound: an offering whose every provider the
// viewer may not see answers exactly as one that does not exist.
func TestImpactOfferingHiddenNotFound(t *testing.T) {
	base := offeringServer(t, func(_ context.Context, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, ns string) bool { return ns == "shop" }, nil), nil
	})
	code, hidden := call(t, http.MethodPost, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, OfferingKey: "db"})
	_, missing := call(t, http.MethodPost, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, OfferingKey: "no-such-offering"})
	if code != http.StatusNotFound || hidden["detail"] != missing["detail"] || hidden["status"] != missing["status"] {
		t.Errorf("hidden %v and missing %v must answer the same 404", hidden, missing)
	}
}

// TestImpactRequestServiceStillWorks: a serviceKey event answers about that
// service alone, with no offering or providers, even when it provides one.
func TestImpactRequestServiceStillWorks(t *testing.T) {
	base := offeringServer(t, nil)
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{Event: impact.EventUnavailable, ServiceKey: libKey(t, base)}, http.StatusOK, &out)
	if out.Service.Kind != fleet.KindService || out.Service.Label != "lib" || out.Offering != nil || out.Providers != nil {
		t.Errorf("service answer = service %+v offering %+v providers %+v", out.Service, out.Offering, out.Providers)
	}
	if out.ChangedOwner == nil || out.ChangedOwner.Key != "team:team-l" {
		t.Errorf("changed owner = %+v", out.ChangedOwner)
	}
}
