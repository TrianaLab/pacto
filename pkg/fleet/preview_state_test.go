package fleet

import (
	"context"
	"errors"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

const pvEnv = "preview-ab12"

// pvRev is service at its preview version declaring preview-ab12 (ending
// in ttl) on environment-vcluster, signed by dev@acme.io.
func pvRev(service string, ttl time.Duration, edit func(*contract.Contract)) RawRevision {
	c := svc24(service, "1.0.0-preview.ab12", "")
	c.PactoVersion = "2.6"
	c.Environments = []contract.Environment{{Name: pvEnv, Lifetime: contract.EnvironmentTemporary, Expires: fixedNow().Add(ttl).Format(time.RFC3339),
		Offering: &contract.EnvironmentOffering{Ref: "oci://" + acme + "/env-vcluster@" + testDigest(acme, "env-vcluster", "1.0.0"), Compatibility: "^1.0.0"}}}
	edit(c)
	r := ociRev(acme, c, nil)
	r.Provenance = &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Signer: "dev@acme.io"}}
	return r
}

// pvReport is the adapter's report of configuration name of service's
// preview revision in phase.
func pvReport(service, name string, phase evidence.ProvisionPhase, mod func(*RawProvisioning)) RawProvisioning {
	return report(func(r *RawProvisioning) {
		r.Service, r.Digest, r.Name, r.Environment, r.Phase = service, testDigest(acme, service, "1.0.0-preview.ab12"), name, pvEnv, string(phase)
		mod(r)
	})
}

// pvFleet is shop and orders previewed in preview-ab12, which joined: shop
// runs there with a route that is Ready and a database that Failed; orders
// runs in prod only.
func pvFleet(t *testing.T, extra ...Source) *Query {
	t.Helper()
	shop := pvRev("shop", time.Hour, func(c *contract.Contract) {
		c.Environments = append(c.Environments, contract.Environment{Name: "staging", Lifetime: contract.EnvironmentPersistent})
		c.Service.Owner.Team = "team-shop"
		c.Configurations = []contract.Configuration{
			{Name: "web", Ref: "oci://" + acme + "/http-route@" + testDigest(acme, "http-route", "1.0.0"), Values: map[string]any{"host": "shop.example.com", "visibility": "public", "tls": map[string]any{"certificate": "c"}, "path": "/app"}},
			{Name: "db", Ref: "oci://" + acme + "/postgresql@" + testDigest(acme, "postgresql", "1.0.0")},
			{Name: "cache", Ref: "oci://" + acme + "/postgresql@" + testDigest(acme, "postgresql", "1.0.0")},
			{Name: "cfg", Schema: "s.json"},
		}
		c.Dependencies = []contract.Dependency{{Name: "orders", Ref: "oci://" + acme + "/orders", Compatibility: "^1.0.0-0", Required: true}}
	})
	orders := pvRev("orders", 2*time.Hour, func(*contract.Contract) {})
	member := clusterOf(clusterA, pvEnv, ClusterNameFromApproval)
	member.ProducedBy = &EnvironmentRef{Name: pvEnv, Revision: testDigest(acme, "env-vcluster", "1.0.0")}
	env := pvReport("shop", EnvironmentUse, evidence.PhaseReady, func(r *RawProvisioning) {
		r.Cluster = &evidence.ProducedCluster{UID: clusterA, OIDCIssuer: "https://pv.example", MemberKeyID: "sha256:ab", KubeconfigSecret: "pacto-env/pv-kubeconfig"}
	})
	web := pvReport("shop", "web", evidence.PhaseReady, func(*RawProvisioning) {})
	db := pvReport("shop", "db", evidence.PhaseFailed, func(r *RawProvisioning) { r.ExternalRef = "shop-db" })
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, append([]Source{
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{vclusterRev(), shop, orders, ociRev(acme, svc24("http-route", "1.0.0", "http-route"), nil), ociRev(acme, svc24("postgresql", "1.0.0", "postgresql"), nil)}}),
		NewMemorySource("evidence", "evidence-http", &Collection{Provisioning: []RawProvisioning{env, web, db}}),
		NewMemorySource("member", SourceKindTargetSnapshot, &Collection{Cluster: member, Targets: []RawTarget{previewTarget("shop", "1.0.0-preview.ab12", "shop", pvEnv)}}),
		NewMemorySource("hub", SourceKindKubernetes, &Collection{Targets: []RawTarget{previewTarget("orders", "1.0.0", "orders", "prod")}}),
	}, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

func TestPreviewState(t *testing.T) {
	q := pvFleet(t)
	st, err := q.PreviewState(pvEnv, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	checkPreviewHeader(t, st)
	checkPreviewBoxes(t, st)
	if len(st.Refs) != 2 || !strings.Contains(st.Refs[0], "@"+testDigest(acme, "orders", "1.0.0-preview.ab12")) {
		t.Errorf("refs %v, want orders then shop pinned to their digests", st.Refs)
	}
	if len(st.Connections) != 4 || st.Connections[0].OK != nil || st.Connections[0].Why == "" {
		t.Fatalf("connections %+v", st.Connections)
	}
	call := st.Connections[3]
	if call.From != "shop" || call.To != "orders" || call.OK != nil {
		t.Fatalf("call %+v", call)
	}
}

// TestPreviewStateObservedCall: once a call between two previewed services
// is observed in the environment, it works; past its expiry no time is left.
func TestPreviewStateObservedCall(t *testing.T) {
	q := pvFleet(t)
	// once a call between them is observed in the environment, it works
	var shopT TargetKey
	for k, tr := range q.snap.Targets {
		if tr.Service == "shop" {
			shopT = k
		}
	}
	from, to := serviceKeyOf(t, q, "shop"), serviceKeyOf(t, q, "orders")
	q.snap.Relationships = append(q.snap.Relationships, Relationship{FromService: from, ToService: to, Provenance: ProvenanceObserved, envPairs: []envPair{{from: shopT, to: shopT}}})
	if st, _ := q.PreviewState(pvEnv, fixedNow().Add(2*time.Hour)); st.Connections[3].OK == nil || !*st.Connections[3].OK || st.TTLLeft != 0 {
		t.Errorf("observed call: %+v ttl %d", st.Connections[3], st.TTLLeft)
	}
}

// checkPreviewHeader holds st's environment, owner, expiry and origin to
// what the preview fleet declares.
func checkPreviewHeader(t *testing.T, st *PreviewState) {
	t.Helper()
	if st.Environment != pvEnv || st.Owner != "dev@acme.io" || st.Expires != fixedNow().Add(time.Hour).Format(time.RFC3339) || st.TTLLeft != 3600 || st.Ready || st.Unread != "" {
		t.Errorf("state %+v", st)
	}
	if st.From != "prod" {
		t.Errorf("from %q, want prod (orders, sorted first, runs there)", st.From)
	}
}

// checkPreviewBoxes holds st's boxes to what the preview fleet runs.
func checkPreviewBoxes(t *testing.T, st *PreviewState) {
	t.Helper()
	want := map[string]PreviewBox{
		"orders":     {Service: "orders", Kind: BoxService, State: BoxUnknown},
		"shop":       {Service: "shop", Kind: BoxService, State: BoxReady, Namespace: "shop"},                                                       // where its status and logs are read (r5 C11)
		"shop/web":   {Service: "shop", Configuration: "web", Kind: BoxOffering, State: BoxReady, URL: "https://preview-ab12.shop.example.com/app"}, // its own host (audit r3 W07)
		"shop/db":    {Service: "shop", Configuration: "db", Kind: BoxOffering, State: BoxFailed},
		"shop/cache": {Service: "shop", Configuration: "cache", Kind: BoxOffering, State: BoxUnknown},
	}
	if len(st.Boxes) != len(want) || st.Boxes[0].Version != "1.0.0-preview.ab12" {
		t.Fatalf("boxes %+v", st.Boxes)
	}
	for _, b := range st.Boxes {
		k := b.Service
		if b.Configuration != "" {
			k += "/" + b.Configuration
		}
		w := want[k]
		if b.Kind != w.Kind || b.State != w.State || b.URL != w.URL || b.Namespace != w.Namespace || (b.State == BoxReady) != (b.Why == "") {
			t.Errorf("%s: %+v", k, b)
		}
	}
}

func serviceKeyOf(t *testing.T, q *Query, name string) ServiceKey {
	t.Helper()
	for k, s := range q.snap.Services {
		if s.Name == name {
			return k
		}
	}
	t.Fatalf("no service %s", name)
	return ""
}

func TestPreviewStateUnreadAndNotFound(t *testing.T) {
	broken := withCollect(NewMemorySource("down", "oci", nil), func(context.Context) (*Collection, error) { return nil, errors.New("unreachable") })
	q := pvFleet(t, broken)
	if st, err := q.PreviewState(pvEnv, fixedNow()); err != nil || st.Unread == "" || st.Ready {
		t.Errorf("partial: %+v %v", st, err)
	}
	var nf *NotFoundError
	for _, env := range []string{"staging", "preview-zz"} {
		if _, err := q.PreviewState(env, fixedNow()); !errors.As(err, &nf) {
			t.Errorf("%s: %v", env, err)
		}
	}
	// a preview the fleet does not hold says it starts once a person
	// publishes its drafts, never to search the fleet (cold test r15 M20)
	_, err := q.PreviewState("preview-zz", fixedNow())
	if KeyText("reg.io%2Facme/pay") != "reg.io/acme/pay" {
		t.Error("KeyText")
	}
	if r, ok := refusal.As(err); !ok || r.CLI != PreviewNotStartedCLI || r.MCP != PreviewNotStartedMCP || !strings.Contains(r.Message, "acceptCommand") {
		t.Errorf("%+v", r)
	}
}

func TestPreviewBoxStates(t *testing.T) {
	rev := &ContractRevision{Service: "shop", ServiceKey: "acme/shop", Digest: "d1"}
	mk := func(c string, mod func(*TargetRecord)) *TargetRecord {
		tr := &TargetRecord{ServiceKey: "acme/shop", Compliance: c, Digest: "d1"}
		mod(tr)
		return tr
	}
	for _, tc := range []struct {
		targets []*TargetRecord
		env     *ProvisioningStatus
		want    string
	}{
		{nil, nil, BoxUnknown},
		{nil, &ProvisioningStatus{Phase: "Provisioning"}, BoxProvisioning},
		{nil, &ProvisioningStatus{Phase: "Failed"}, BoxFailed},
		{nil, &ProvisioningStatus{Phase: "Ready"}, BoxUnknown},
		{[]*TargetRecord{mk(StatusCompliant, func(*TargetRecord) {}), {ServiceKey: "acme/other"}}, nil, BoxReady},
		{[]*TargetRecord{mk(StatusWarning, func(r *TargetRecord) { r.Digest = "d0" })}, nil, BoxProvisioning},
		{[]*TargetRecord{mk(StatusCompliant, func(r *TargetRecord) { r.Stale = true })}, nil, BoxUnknown},
		{[]*TargetRecord{mk(StatusUnknown, func(*TargetRecord) {})}, nil, BoxUnknown},
		{[]*TargetRecord{mk(StatusCompliant, func(*TargetRecord) {}), mk(StatusNonCompliant, func(*TargetRecord) {})}, nil, BoxFailed},
	} {
		if got := serviceBox(rev, tc.targets, tc.env); got.State != tc.want {
			t.Errorf("%+v %+v: %+v, want %s", tc.targets, tc.env, got, tc.want)
		}
	}
}

func TestPreviewFromAndTemporaryOwner(t *testing.T) {
	q := pvFleet(t)
	alone := &ContractRevision{ServiceKey: "acme/nobody", Contract: &contract.Contract{}}
	if got := q.previewFrom(envDeclaration{rev: alone, env: contract.Environment{Name: pvEnv}}); got != "" {
		t.Errorf("from %q", got)
	}
	shop := q.snap.Revisions[q.snap.Services[serviceKeyOf(t, q, "shop")].Revisions[0]]
	if got := q.previewFrom(envDeclaration{rev: shop, env: shop.Contract.Environments[0]}); got != "staging" {
		t.Errorf("shop from %q", got)
	}
	// a temporary environment names its owner team, else the signer, and a
	// preview the environment it previews from
	// the preview's own answer and the temporary environment list name the
	// one team that extends or discards it, its service's, prefix stripped
	st, err := q.PreviewState(pvEnv, fixedNow())
	if err != nil || st.Team != "shop" {
		t.Fatalf("preview team %+v %v", st, err)
	}
	for _, e := range q.TemporaryEnvironments(fixedNow()) {
		if e.Name == pvEnv && (e.Owner != "dev@acme.io" || e.From == "" || e.Team != st.Team) {
			t.Errorf("%+v", e)
		}
	}
	snap := previewFleet(t, evidence.PhaseReady, true)
	for _, e := range snap.TemporaryEnvironments(fixedNow()) {
		if e.Owner != "team-payments" || e.From != "" {
			t.Errorf("%+v", e)
		}
	}
}

// TestPreviewHelpers: a preview's pinned ref, a provisioning phase as a box
// state and a route's address.
func TestPreviewHelpers(t *testing.T) {
	for _, c := range []struct {
		rev  ContractRevision
		want string
	}{
		{ContractRevision{RequestedRef: "oci://r/a:1", Version: "1.0.0-preview.ab", Digest: "sha256:d"}, "oci://r/a:1.0.0-preview.ab@sha256:d"},
		{ContractRevision{ResolvedRef: "oci://r:5000/a@sha256:d", Version: "2.0.0", Digest: "sha256:d"}, "oci://r:5000/a:2.0.0@sha256:d"},
		{ContractRevision{RequestedRef: "oci://r/a:1"}, "oci://r/a"},
		{ContractRevision{}, ""},
	} {
		if got := previewRef(&c.rev); got != c.want {
			t.Errorf("previewRef(%+v) = %q, want %q", c.rev, got, c.want)
		}
	}
	for phase, want := range map[string]string{"Ready": BoxReady, "Requested": BoxProvisioning, "Deleting": BoxUnknown, StatusUnknown: BoxUnknown} {
		if got, _ := phaseBox(phase, "why"); got != want {
			t.Errorf("%s: %s", phase, got)
		}
	}
	if b := offeringBox("shop", "", contract.Configuration{Name: "web", Values: map[string]any{"host": "a.example", "gateway": "edge"}}, ProvisioningStatus{Phase: "Ready", Stale: true}); b.State != BoxUnknown || b.URL != "https://a.example/" {
		t.Errorf("stale route %+v", b)
	}
	// audit r3 W07 (RC17): a temporary environment's route answers at its own host, never another environment's
	if u := PreviewRouteURL("preview-ab12", map[string]any{"host": "a.example", "visibility": "public"}); u != "http://preview-ab12.a.example/" {
		t.Errorf("preview route %q", u)
	}
	// a certificate declares a host too, and it is no address of the app (unified audit U19)
	if RouteURL(map[string]any{"host": "postgresql.example", "issuer": "internal-ca"}) != "" {
		t.Error("a certificate's host read as the app's address")
	}
	if RouteURL(nil) != "" {
		t.Error("no host has an address")
	}
	if previewWord(&PreviewState{Ready: true}) != BoxReady || previewWord(&PreviewState{}) != "starting" {
		t.Error("a ready preview reads ready, one not yet ready starting")
	}
	if serviceTeam(&ContractRevision{}) != "" {
		t.Error("a revision with no contract names a team")
	}
}

// TestPreviewConnectionAndRequester: a wired connection, who asked for the
// preview and its time left.
func TestPreviewConnectionAndRequester(t *testing.T) {
	if c := wiredConnection("shop", "db", ProvisioningStatus{Wired: wiredYes}); c.OK == nil || !*c.OK || c.To != "shop/db" {
		t.Errorf("wired %+v", c)
	}
	if c := wiredConnection("shop", "db", ProvisioningStatus{Wired: wiredNo, Secret: "s"}); c.OK == nil || *c.OK || c.Why == "" {
		t.Errorf("not wired %+v", c)
	}
	if got := requester(&ContractRevision{Provenance: &BundleProvenance{Signers: []VerifiedSigner{{Subject: "alice@acme.io"}}}}); got != "alice@acme.io" {
		t.Errorf("requester %q", got)
	}
	if previewTTL("soon", fixedNow()) != 0 {
		t.Error("an unparsed expiry has time left")
	}
}

// TestPreviewStateExtended: an extend publishes the preview's next
// revision with a later expires, which supersedes the one it extends: the
// state reads the extended expires and the seconds left until it.
func TestPreviewStateExtended(t *testing.T) {
	first := pvRev("solo", time.Hour, func(*contract.Contract) {})
	extended := pvRev("solo", 5*time.Hour, func(c *contract.Contract) { c.Service.Version = "1.0.0-preview.ab12.1" })
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{vclusterRev(), first, extended}}))
	if err != nil {
		t.Fatal(err)
	}
	st, err := NewQuery(snap).PreviewState(pvEnv, fixedNow())
	if err != nil || st.Expires != fixedNow().Add(5*time.Hour).Format(time.RFC3339) || st.TTLLeft != 5*3600 {
		t.Fatalf("%v %+v", err, st)
	}
}

// TestPreviewStateOutlivesTheNextPublish (cold test 6, B4 and C10): a
// version the service publishes after its preview never ends the preview: it
// keeps its end and its refs, so Discard and Extend still name it, until a
// discard revision supersedes it.
func TestPreviewStateOutlivesTheNextPublish(t *testing.T) {
	first := pvRev("solo", time.Hour, func(*contract.Contract) {})
	next := ociRev(acme, svc24("solo", "1.1.0", ""), nil)
	build := func(revs ...RawRevision) (*PreviewState, error) {
		snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", &Collection{Revisions: append([]RawRevision{vclusterRev()}, revs...)}))
		if err != nil {
			t.Fatal(err)
		}
		return NewQuery(snap).PreviewState(pvEnv, fixedNow())
	}
	st, err := build(first, next)
	if err != nil || len(st.Refs) != 1 || st.TTLLeft != 3600 {
		t.Fatalf("after 1.1.0: %v %+v", err, st)
	}
	gone := pvRev("solo", time.Hour, func(c *contract.Contract) { c.Service.Version = "1.0.0-preview.ab12.discarded"; c.Environments = nil })
	if st, err := build(first, next, gone); err == nil && len(st.Refs) != 0 {
		t.Fatalf("discarded: %+v", st)
	}
}

// TestPreviewIsItsOwnRecord (audit r3 W07, RC17): through its lifecycle a
// preview is its own record: PreviewState and the temporary environments
// read it, and the service's deployments (where it runs) never list it, so
// no page says the preview's version runs in an environment of the service.
func TestPreviewIsItsOwnRecord(t *testing.T) {
	q := pvFleet(t)
	if _, err := q.PreviewState(pvEnv, fixedNow()); err != nil {
		t.Fatalf("the preview reads as its own record: %v", err)
	}
	if !slices.ContainsFunc(q.TemporaryEnvironments(fixedNow()), func(e TemporaryEnvironment) bool { return e.Name == pvEnv }) {
		t.Errorf("the temporary environments list no %s", pvEnv)
	}
	for _, svc := range []string{"shop", "orders"} {
		d, err := q.EntityDetail(KindService, svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range d.Service.Deployments.Items {
			if IsPreviewEnvironment(x.Environment) || strings.Contains(x.Key, pvEnv) {
				t.Errorf("%s lists the preview as a deployment: %+v", svc, x)
			}
		}
	}
	if IsPreviewEnvironment("prod") || !IsPreviewEnvironment(pvEnv) {
		t.Error("IsPreviewEnvironment")
	}
}
