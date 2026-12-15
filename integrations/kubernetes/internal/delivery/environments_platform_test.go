package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/signing"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// twoLadders shares dev and production: shop services take staging
// between them, every other service qa.
var twoLadders = block.PlatformMap{
	Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "staging"}, {Name: "qa"}, {Name: "production"}},
	Ladders:      []block.MapLadder{{Name: "web", Path: []string{"dev", "staging", "production"}}, {Name: "data", Path: []string{"dev", "qa", "production"}}},
	Assignments:  []block.MapAssignment{{Ladder: "web", Domain: "shop"}, {Ladder: "data", Default: true}},
}

// signedMap is m signed keyless by ana@acme.com as kind's declaration.
func signedMap(t *testing.T, ss *sigtest.Sigstore, m block.PlatformMap, kind string, agent bool) []byte {
	t.Helper()
	doc, _ := yaml.Marshal(m.Values())
	return signedDoc(t, ss, string(doc), kind, agent)
}

// signedDoc is the document doc signed keyless by ana@acme.com as kind's
// declaration.
func signedDoc(t *testing.T, ss *sigtest.Sigstore, doc, kind string, agent bool) []byte {
	t.Helper()
	return signedDocAt(t, ss, delivery.SettingsDeclaration{Values: doc, Kind: kind, Agent: agent})
}

// signedDocAt is d signed keyless by ana@acme.com.
func signedDocAt(t *testing.T, ss *sigtest.Sigstore, d delivery.SettingsDeclaration) []byte {
	t.Helper()
	signer, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) { return sigtest.Token("ana@acme.com", personIssuer), nil }, ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := delivery.SignSettings(t.Context(), signer, d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestOlderDeclarationsAreNeverRead: once the promoter verified a
// declaration of a platform map, gate block or placement, one of a lower
// sequence (an older one a person signed, read as the newest after the newer
// tags were deleted) is never used: the last verified one stays
// (sec-c p12 F1, F5).
func TestOlderDeclarationsAreNeverRead(t *testing.T) {
	ss := sigtest.New(t)
	doc, _ := yaml.Marshal(twoLadders.Values())
	ladder := func(tag string) []byte {
		return signedDocAt(t, ss, delivery.SettingsDeclaration{Values: string(doc), Kind: string(block.KindLadder), Tag: tag})
	}
	gate := func(tag string) []byte {
		return signedDocAt(t, ss, delivery.SettingsDeclaration{Values: "type: approval\napprovers: [platform]\n", Kind: string(block.KindPolicy), Tag: tag})
	}
	here := "environment: staging\ntarget: {cluster: team-a, namespace: team-a-staging}\n"
	place := func(tag string) []byte {
		return signedDocAt(t, ss, delivery.SettingsDeclaration{Values: here, Kind: string(block.KindPlacement), Tag: tag})
	}
	var mapB, gateB, placeB []byte
	r := &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss), ClusterName: "team-a",
		Platform: func(context.Context) ([]byte, string, error) {
			return mapB, "sha256:" + string(mapB[len(mapB)-8:]), nil
		},
		Gate:       func(context.Context, string) ([]byte, string, error) { return gateB, "reg/pacto-gates@sha256:g", nil },
		Placements: func(context.Context) (map[string][]byte, error) { return map[string][]byte{"staging-a": placeB}, nil }}
	mapB, gateB, placeB = ladder("ladder-2"), gate("prod-approval-2"), place("staging-a-2")
	if m, unread := r.platformReader().readPlatform(t.Context()); m == nil || unread != "" {
		t.Fatal(unread)
	}
	if g := r.gateBlock(t.Context(), "prod-approval"); g.Unread != "" {
		t.Fatal(g.Unread)
	}
	if rules, why := r.platformReader().placementRules(t.Context()); len(rules) != 1 || why != "" {
		t.Fatal(why)
	}
	mapB, gateB, placeB = ladder("ladder-1"), gate("prod-approval-1"), place("staging-a-1")
	if _, unread := r.platformReader().readPlatform(t.Context()); !strings.Contains(unread, "ladder-1, older than ladder-2") || !strings.Contains(unread, "stays") {
		t.Fatal(unread)
	}
	if g := r.gateBlock(t.Context(), "prod-approval"); !strings.Contains(g.Unread, "prod-approval-1, older than prod-approval-2") {
		t.Fatal(g.Unread)
	}
	if rules, why := r.platformReader().placementRules(t.Context()); len(rules) != 0 || !strings.Contains(why, "staging-a-1, older than staging-a-2") {
		t.Fatal(why)
	}
	// A newer one is read again.
	mapB = ladder("ladder-3")
	if m, unread := r.platformReader().readPlatform(t.Context()); m == nil || unread != "" {
		t.Fatal(unread)
	}
}

// TestNewestDeclarationTagsSurviveARestart: the newest platform map, gate
// block and placement tags a promoter verified are kept in the private
// state, so a promoter started after the newer tags were deleted still
// refuses the older declarations (DeclarationReplayed), and one that cannot
// read the private state takes none as newer (sec-c p12 F1, F5).
func TestNewestDeclarationTagsSurviveARestart(t *testing.T) {
	ss := sigtest.New(t)
	doc, _ := yaml.Marshal(twoLadders.Values())
	sign := func(values, kind, tag string) []byte {
		return signedDocAt(t, ss, delivery.SettingsDeclaration{Values: values, Kind: kind, Tag: tag})
	}
	here := "environment: staging\ntarget: {cluster: team-a, namespace: team-a-staging}\n"
	var mapB, gateB, placeB []byte
	f := newEnvFixture(t, interceptor.Funcs{})
	wire := func(r *EnvironmentReconciler) {
		r.Policy, r.ClusterName = withSigners(delivery.ClassPolicy{}, ss), "team-a"
		r.Platform = func(context.Context) ([]byte, string, error) { return mapB, "sha256:m", nil }
		r.Gate = func(context.Context, string) ([]byte, string, error) { return gateB, "reg/pacto-gates@sha256:g", nil }
		r.Placements = func(context.Context) (map[string][]byte, error) { return map[string][]byte{"staging-a": placeB}, nil }
	}
	wire(f.r)
	mapB = sign(string(doc), string(block.KindLadder), "ladder-2")
	gateB = sign("type: approval\napprovers: [platform]\n", string(block.KindPolicy), "prod-approval-2")
	placeB = sign(here, string(block.KindPlacement), "staging-a-2")
	if m, unread := f.r.platformReader().readPlatform(t.Context()); m == nil || unread != "" {
		t.Fatal(unread)
	}
	if g := f.r.gateBlock(t.Context(), "prod-approval"); g.Unread != "" {
		t.Fatal(g.Unread)
	}
	if rules, why := f.r.platformReader().placementRules(t.Context()); len(rules) != 1 || why != "" {
		t.Fatal(why)
	}
	if err := f.r.writePlacements(t.Context(), nil, &placementState{}); err != nil {
		t.Fatal(err)
	}
	// A restart: a new promoter over the same private state.
	restarted := &EnvironmentReconciler{Client: f.c, APIReader: f.c, Namespace: deliveryNS}
	wire(restarted)
	mapB = sign(string(doc), string(block.KindLadder), "ladder-1")
	gateB = sign("type: approval\napprovers: [platform]\n", string(block.KindPolicy), "prod-approval-1")
	placeB = sign(here, string(block.KindPlacement), "staging-a-1")
	if m, unread := restarted.platformReader().readPlatform(t.Context()); m != nil || !strings.Contains(unread, "DeclarationReplayed: it is ladder-1, older than ladder-2") {
		t.Fatal(unread)
	}
	if g := restarted.gateBlock(t.Context(), "prod-approval"); !strings.Contains(g.Unread, "prod-approval-1, older than prod-approval-2") {
		t.Fatal(g.Unread)
	}
	if rules, why := restarted.platformReader().placementRules(t.Context()); len(rules) != 0 || !strings.Contains(why, "staging-a-1, older than staging-a-2") {
		t.Fatal(why)
	}
	// A private state that cannot be read takes no declaration as newer.
	broken := &EnvironmentReconciler{APIReader: interceptor.NewClient(f.c, interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return errors.New("apiserver down")
		}}), Namespace: deliveryNS}
	wire(broken)
	mapB = sign(string(doc), string(block.KindLadder), "ladder-3")
	if _, unread := broken.platformReader().readPlatform(t.Context()); !strings.Contains(unread, "could not be read (apiserver down)") {
		t.Fatal(unread)
	}
}

// TestReadPlatformVerifiesTheMap: a person's map is used as it is, the
// chart ladder no second store beside it; one not published is none; an unreadable,
// unverified, agent-published or unchecked map is unread and says why.
func TestReadPlatformVerifiesTheMap(t *testing.T) {
	ss := sigtest.New(t)
	serve := func(b []byte, dgst string, err error) func(context.Context) ([]byte, string, error) {
		return func(context.Context) ([]byte, string, error) { return b, dgst, err }
	}
	r := &EnvironmentReconciler{Ladder: []string{"dev", "production"}, Policy: withSigners(delivery.ClassPolicy{}, ss)}
	if m, why := r.platformReader().readPlatform(t.Context()); m != nil || why != "" {
		t.Fatalf("no reader: %v %q", m, why)
	}
	r.Platform = serve(signedMap(t, ss, twoLadders, "ladder", false), "sha256:a", nil)
	m, why := r.platformReader().readPlatform(t.Context())
	if why != "" || m == nil || len(m.Ladders) != 2 || slices.ContainsFunc(m.Ladders, func(l block.MapLadder) bool { return l.Name == "default" }) {
		t.Fatalf("%+v %q", m, why)
	}
	selfUp := twoLadders
	selfUp.Environments = []block.MapEnvironment{{Name: "dev", Upstreams: []string{"dev"}}, {Name: "staging"}, {Name: "qa"}, {Name: "production"}}
	for want, read := range map[string]func(context.Context) ([]byte, string, error){
		"":                                serve(nil, "", nil),
		"could not be read: down":         serve(nil, "", errors.New("down")),
		"declares settings, not ladder":   serve(signedMap(t, ss, twoLadders, "", false), "sha256:b", nil),
		"published by an agent":           serve(signedMap(t, ss, twoLadders, "ladder", true), "sha256:c", nil),
		"does not check: EnvironmentSelf": serve(signedMap(t, ss, selfUp, "ladder", false), "sha256:d", nil),
	} {
		r.Platform, r.kept = read, keptDeclarations{}
		if m, why := r.platformReader().readPlatform(t.Context()); m != nil || !strings.Contains(why, want) || (want == "") != (why == "") {
			t.Errorf("%q: %+v %q", want, m, why)
		}
	}
	r.Policy, r.kept = delivery.ClassPolicy{}, keptDeclarations{}
	r.Platform = serve(signedMap(t, ss, twoLadders, "ladder", false), "sha256:a", nil)
	if m, why := r.platformReader().readPlatform(t.Context()); m != nil || !strings.Contains(why, "no approver signer") {
		t.Fatalf("%+v %q", m, why)
	}
}

// TestReadPlatformKeepsTheLastVerifiedMap: once a map verified, a registry
// that goes down or a newer map that does not verify keeps it, said as
// unread, so the cluster hosts its steps (never the chart ladder's) while
// every promotion waits; a gate block keeps its last verified reference
// the same way and its step holds.
func TestReadPlatformKeepsTheLastVerifiedMap(t *testing.T) {
	ss := sigtest.New(t)
	good := signedMap(t, ss, twoLadders, "ladder", false)
	r := &EnvironmentReconciler{Ladder: []string{"dev", "production"}, Policy: withSigners(delivery.ClassPolicy{}, ss)}
	r.Platform = func(context.Context) ([]byte, string, error) { return good, "sha256:a", nil }
	if m, why := r.platformReader().readPlatform(t.Context()); m == nil || why != "" {
		t.Fatalf("%+v %q", m, why)
	}
	for _, read := range []func(context.Context) ([]byte, string, error){
		func(context.Context) ([]byte, string, error) { return nil, "", errors.New("down") },
		func(context.Context) ([]byte, string, error) {
			return signedMap(t, ss, twoLadders, "ladder", true), "sha256:b", nil
		},
	} {
		r.Platform = read
		st := &placementState{}
		unread := r.platformReader().usePlatform(t.Context(), st, nil)
		if st.platform == nil || len(st.ladder) != 4 || len(unread) != 1 || !strings.Contains(unread[0], "last verified platform map sha256:a stays") {
			t.Fatalf("%v %+v", unread, st)
		}
		if _, why := st.rungsFor(contract.Service{Domain: "shop"}); !strings.HasPrefix(why, "waiting: ") {
			t.Errorf("a kept map still promotes: %q", why)
		}
	}
	if got := r.kept.gate("prod-approval", "reg/pacto-gates@sha256:1", ""); got != "" {
		t.Fatal(got)
	}
	if got := r.kept.gate("prod-approval", "reg/pacto-gates@sha256:2", "does not verify"); !strings.Contains(got, "last verified gate block reg/pacto-gates@sha256:1 stays") {
		t.Errorf("%q", got)
	}
	if got := r.kept.gate("other", "", "none is published"); got != "none is published" {
		t.Errorf("%q", got)
	}
}

// TestEachServicePromotesAlongItsLadder: with two ladders sharing dev and
// production, the cluster hosts every step in an order each ladder keeps,
// a shop service promotes dev, staging, production and any other dev, qa,
// production; with no map every service follows the installation ladder,
// and an unread map holds every service.
func TestEachServicePromotesAlongItsLadder(t *testing.T) {
	m := twoLadders
	st := &placementState{platform: &m, ladder: mapRungs(&m)}
	hosted := make([]string, 0, len(st.ladder))
	for _, r := range st.ladder {
		hosted = append(hosted, r.Name)
	}
	if !slices.Equal(hosted, []string{"dev", "qa", "staging", "production"}) {
		t.Fatalf("hosted %v", hosted)
	}
	path := func(s contract.Service) []string {
		rungs, why := st.rungsFor(s)
		if why != "" {
			t.Fatal(why)
		}
		desired := delivery.DesiredEnvironments(rungs, nil, time.Now())
		out := make([]string, 0, len(desired))
		for _, d := range desired {
			out = append(out, d.Upstream+">"+d.Name)
		}
		return out
	}
	if got := path(contract.Service{Name: "cart", Domain: "shop"}); !slices.Equal(got, []string{">dev", "dev>staging", "staging>production"}) {
		t.Errorf("cart %v", got)
	}
	if got := path(contract.Service{Name: "etl", Domain: "analytics"}); !slices.Equal(got, []string{">dev", "dev>qa", "qa>production"}) {
		t.Errorf("etl %v", got)
	}
	rungs, _ := st.rungsFor(contract.Service{})
	if !strings.Contains(rungs[1].Source, "ladder data of the platform map (default)") {
		t.Errorf("%+v", rungs[1])
	}

	chart := []delivery.LadderRung{{Name: "dev"}, {Name: "production", Upstream: "dev"}}
	if rungs, why := (&placementState{ladder: chart}).rungsFor(contract.Service{Domain: "shop"}); why != "" || !slices.Equal(rungs, chart) {
		t.Errorf("no map: %+v %q", rungs, why)
	}
	if _, why := (&placementState{ladder: chart, platformUnread: "the platform map could not be read: down"}).rungsFor(contract.Service{}); why != "waiting: the platform map could not be read: down" {
		t.Errorf("unread: %q", why)
	}
	none := block.PlatformMap{Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}, {Name: "data", Path: []string{"dev"}}}}
	if _, why := (&placementState{platform: &none}).rungsFor(contract.Service{}); !strings.Contains(why, "no ladder of the platform map applies") {
		t.Errorf("none: %q", why)
	}
}

// TestUsePlatformSetsTheLadderOrSaysWhy: a used map sets the ladder from
// its rungs; an unread one adds why to unread; none leaves both alone.
func TestUsePlatformSetsTheLadderOrSaysWhy(t *testing.T) {
	ss := sigtest.New(t)
	r := &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss)}
	r.Platform = func(context.Context) ([]byte, string, error) {
		return signedMap(t, ss, twoLadders, "ladder", false), "sha256:a", nil
	}
	st := &placementState{}
	if unread := r.platformReader().usePlatform(t.Context(), st, nil); len(unread) != 0 || st.platform == nil || len(st.ladder) == 0 {
		t.Fatalf("used map: %v %+v", unread, st)
	}
	r.Platform = func(context.Context) ([]byte, string, error) { return nil, "", errors.New("down") }
	st = &placementState{}
	if unread := r.platformReader().usePlatform(t.Context(), st, []string{"x"}); len(unread) != 2 || !strings.Contains(unread[1], "could not be read: down") {
		t.Fatalf("unread map: %v", unread)
	}
}

// TestNamespaceGetsTheEnvironmentLimits: under profile platform the
// namespace Pacto creates for an environment carries the platform map's
// limits for it, the quota, limit range and default deny created and
// recorded beside it, with its labels and node selector; an environment
// with no limits gets the namespace alone, and an object Pacto cannot
// create says why.
// wantLimitedNamespace: the namespace exists with the staging labels and
// node selector, managed and kept by Pacto.
func wantLimitedNamespace(t *testing.T, pe *placeEnv, name string) {
	t.Helper()
	n := &corev1.Namespace{}
	if !pe.has(t, n, "", name) || n.Labels["tier"] != "staging" || n.Labels[delivery.ManagedLabel] != delivery.ManagedBy ||
		n.Annotations["scheduler.alpha.kubernetes.io/node-selector"] != "pool=shared" || n.Annotations[delivery.KeepAnnotation] != "true" {
		t.Fatalf("namespace %+v", n.ObjectMeta)
	}
}

func TestNamespaceGetsTheEnvironmentLimits(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{})
	pe.r.CreateNamespaces = true
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "staging", Limits: &block.EnvLimits{
		ResourceQuota: &struct {
			Hard map[string]string `json:"hard,omitempty"`
		}{Hard: map[string]string{"pods": "20"}},
		LimitRange:  []map[string]any{{"type": "Container", "max": map[string]any{"cpu": "2"}}},
		DefaultDeny: true, NamespaceLabels: map[string]string{"tier": "staging"}, NodeSelector: map[string]string{"pool": "shared"}}}}}
	st := &placementState{platform: &m, namespaces: map[string]bool{}, candidates: map[string]bool{}}
	svc := delivery.ServiceRef{Name: "payments"}
	if why := pe.r.ensureNamespace(t.Context(), st, svc, "staging", &delivery.Placement{Namespace: "team-a"}); why != "" {
		t.Fatal(why)
	}
	wantLimitedNamespace(t, pe, "team-a")
	kinds := make([]string, 0, len(st.state.Objects))
	for _, o := range st.state.Objects {
		kinds = append(kinds, o.Kind)
	}
	if !slices.Equal(kinds, []string{"Namespace", "ResourceQuota", "LimitRange", "NetworkPolicy", "NetworkPolicy"}) {
		t.Fatalf("recorded %v", kinds)
	}
	if q := (&corev1.ResourceQuota{}); !pe.has(t, q, "team-a", "pacto-staging") || q.Spec.Hard.Pods().String() != "20" {
		t.Fatalf("quota %+v", q)
	}
	if np := (&networkingv1.NetworkPolicy{}); !pe.has(t, np, "team-a", "pacto-staging") || len(np.Spec.PolicyTypes) != 2 {
		t.Fatalf("network policy %+v", np)
	}
	if np := (&networkingv1.NetworkPolicy{}); !pe.has(t, np, "team-a", "pacto-staging-dns") || len(np.Spec.Egress) != 1 {
		t.Fatalf("kube-dns %+v", np)
	}
	if why := pe.r.ensureNamespace(t.Context(), st, svc, "dev", &delivery.Placement{Namespace: "team-a-dev"}); why != "" || len(st.state.Objects) != 6 {
		t.Fatalf("no limits: %q %+v", why, st.state.Objects)
	}
	pe.r.Client = interceptor.NewClient(pe.c, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if o.GetObjectKind().GroupVersionKind().Kind == "LimitRange" {
				return errors.New("forbidden")
			}
			return c.Create(ctx, o, opts...)
		}})
	if why := pe.r.ensureNamespace(t.Context(), st, svc, "staging", &delivery.Placement{Namespace: "team-b"}); why != "the LimitRange pacto-staging in team-b could not be created: forbidden" {
		t.Fatalf("%q", why)
	}
}

// TestPublishedPlacementPlacesTheEnvironment: a placement a person
// published for a namespace on this cluster places every service of its
// environment there, declared; one for another cluster or the whole
// cluster places nothing; one that cannot be read, does not verify, an
// agent published or names no environment leaves the step unknown.
func TestPublishedPlacementPlacesTheEnvironment(t *testing.T) {
	ss := sigtest.New(t)
	here := "environment: staging\ntarget: {cluster: team-a, namespace: team-a-staging}\n"
	pe := newPlaceEnv(t, interceptor.Funcs{}, namespace("staging"), namespace("team-a-staging"))
	pe.r.ClusterName, pe.r.Policy = "team-a", withSigners(delivery.ClassPolicy{}, ss)
	serve := func(b map[string][]byte, err error) func(context.Context) (map[string][]byte, error) {
		return func(context.Context) (map[string][]byte, error) { return b, err }
	}
	pe.r.Placements = serve(map[string][]byte{"staging-team-a": signedDoc(t, ss, here, "placement", false),
		"staging-team-b": signedDoc(t, ss, "environment: staging\ntarget: {cluster: team-b, namespace: b-staging}\n", "placement", false),
		"staging-whole":  signedDoc(t, ss, "environment: staging\ntarget: {cluster: team-a}\n", "placement", false)}, nil)
	pe.publish(t, "payments", delivered("payments"), nil)
	pe.pass(t)
	if p := rowOf(t, pe.rows(t), "payments", "staging").Placement; p.Namespace != "team-a-staging" || p.Provenance != delivery.PlacementDeclared ||
		!strings.Contains(p.Evidence, "placement/staging-team-a") {
		t.Fatalf("%+v", p)
	}
	for want, read := range map[string]func(context.Context) (map[string][]byte, error){
		"could not be read: down": serve(nil, errors.New("down")),
		"is not used: an agent":   serve(map[string][]byte{"a": signedDoc(t, ss, here, "placement", true)}, nil),
		"declares settings":       serve(map[string][]byte{"a": signedDoc(t, ss, here, "", false)}, nil),
		"names no environment":    serve(map[string][]byte{"a": signedDoc(t, ss, "target: {cluster: team-a}\n", "placement", false)}, nil),
		"cannot unmarshal":        serve(map[string][]byte{"a": signedDoc(t, ss, "environment: [x]\n", "placement", false)}, nil),
		"is not used: yaml":       serve(map[string][]byte{"a": signedDoc(t, ss, "{", "placement", false)}, nil),
	} {
		pe.r.Placements = read
		if v := pe.pass(t); !strings.Contains(v.CompletenessReason, want) {
			t.Errorf("%q: %q", want, v.CompletenessReason)
		}
		if p := rowOf(t, pe.rows(t), "payments", "staging").Placement; p.Provenance != delivery.PlacementUnknown {
			t.Errorf("%q: %+v", want, p)
		}
	}
	pe.r.Policy, pe.r.Placements = delivery.ClassPolicy{}, serve(map[string][]byte{"a": signedDoc(t, ss, here, "placement", false)}, nil)
	if v := pe.pass(t); !strings.Contains(v.CompletenessReason, "no approver signer") {
		t.Fatalf("%q", v.CompletenessReason)
	}
}

// TestChartLadderOnlySeedsThePlatformMap is the migration from the chart
// ladder to the platform map: with no map published the chart value seeds
// the installation and the view offers it as a platform map draft a person
// signs; once a person publishes a map, the declared ladder, its production
// rungs and the production every gate reads come from the map alone.
// wantChartSeed: the seed is a valid platform map draft whose one default
// ladder is the chart's.
func wantChartSeed(t *testing.T, values map[string]any) {
	t.Helper()
	seed, err := block.ParsePlatformMap(values)
	if err != nil || len(seed.Ladders) != 1 || seed.Ladders[0].Name != "default" || !slices.Equal(seed.Ladders[0].Path, []string{"staging", "live"}) || len(seed.Check()) > 0 {
		t.Fatalf("the seed draft: %+v %v", seed, err)
	}
}

func TestChartLadderOnlySeedsThePlatformMap(t *testing.T) {
	ss := sigtest.New(t)
	f := newEnvFixture(t, interceptor.Funcs{})
	f.r.Ladder, f.r.Policy = []string{"staging", "live"}, withSigners(delivery.ClassPolicy{}, ss)
	v := f.pass(t)
	wantChartSeed(t, v.Seed)
	if got := v.Production(); !slices.Equal(got, []string{"live"}) {
		t.Fatalf("seeded production %v", got)
	}
	if p := f.r.withProduction(t.Context(), delivery.ClassPolicy{ProductionEnvironments: []string{"production"}}); !slices.Equal(p.ProductionEnvironments, []string{"production", "live"}) {
		t.Fatalf("seeded policy production %v", p.ProductionEnvironments)
	}

	f.r.Platform = func(context.Context) ([]byte, string, error) {
		return signedMap(t, ss, twoLadders, "ladder", false), "sha256:a", nil
	}
	v = f.pass(t)
	if v.Seed != nil || slices.ContainsFunc(v.Declared, func(r delivery.LadderRung) bool { return r.Name == "live" || r.Source == ladderSource }) {
		t.Fatalf("the chart ladder still declares beside the map: %+v %+v", v.Seed, v.Declared)
	}
	if got := v.Production(); !slices.Equal(got, []string{"production"}) {
		t.Fatalf("map production %v, want the end of both ladders", got)
	}
	if got := v.Rungs(); !slices.Equal(slices.Compact(slices.Sorted(slices.Values(got))), []string{"dev", "production", "qa", "staging"}) {
		t.Fatalf("map rungs %v", got)
	}
	if p := f.r.withProduction(t.Context(), delivery.ClassPolicy{ProductionEnvironments: []string{"production"}}); slices.Contains(p.ProductionEnvironments, "live") {
		t.Fatalf("the readiness gate still reads the chart ladder: %v", p.ProductionEnvironments)
	}
	if p := (*EnvironmentReconciler)(nil).withProduction(t.Context(), delivery.ClassPolicy{ProductionEnvironments: []string{"production"}}); !slices.Equal(p.ProductionEnvironments, []string{"production"}) {
		t.Fatalf("no reconciler: %v", p.ProductionEnvironments)
	}

	f.r.Platform, f.r.kept = func(context.Context) ([]byte, string, error) { return nil, "", errors.New("down") }, keptDeclarations{}
	if v = f.pass(t); v.Seed != nil || v.Declared != nil {
		t.Fatalf("an unread map with none kept falls back to the chart ladder: %+v %+v", v.Seed, v.Declared)
	}
}
