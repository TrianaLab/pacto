package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// peerStream is the Stage stream eu-prod records for payments in prod.
const peerStream = euProd + "/prod/payments-eu"

// peeredEnv is a hub whose approved member eu-prod records peerStream,
// signed by its recorder key, with one verified promote to to, and the
// member as the promoter's join list carries it.
func peeredEnv(t *testing.T, to string) (*clusterEnv, delivery.ClusterJoinState) {
	t.Helper()
	e := newClusterEnv(t, capabilities.ReferrersNative)
	streams := strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository) + "streams"
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	pem, _ := delivery.PublicKeyPEM(rec.Public())
	svc := delivery.ServiceRef{Name: "payments"}
	m := newJoinMember(euProd, "eu-prod")
	joined := delivery.ClusterJoinState{UID: m.uid, Name: m.name, RecorderKey: &delivery.TrustedKey{PublicKey: pem}, StreamsRepository: streams,
		Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: peerStream}}}
	e.publishJoin(t, m, func(j *delivery.SnapshotJoin) {
		j.RecorderKey, j.StreamsRepository, j.Streams = joined.RecorderKey, joined.StreamsRepository, joined.Streams
	})
	if _, errOut, err := e.approve(t, m); err != nil {
		t.Fatalf("%v %s", err, errOut)
	}
	repo, _ := ocireferrer.Open(streams, ocireferrer.Options{})
	anchor := deliveryrecord.Anchor(peerStream)
	expect(t, ocireferrer.Push(t.Context(), repo, anchor) == nil, "anchor")
	st := delivery.Statement{Type: delivery.StatementType, PredicateType: delivery.PredicateOperation, Predicate: delivery.RecordPredicate{
		Kind: delivery.RecordOperation, Type: &delivery.RecordType{ID: delivery.TypePromote}, Intent: delivery.RecordIntent{Params: &delivery.Params{To: to}},
		Outcome: &delivery.RecordOutcome{Result: delivery.Succeeded, Verification: delivery.Verified},
		Chain:   delivery.Chain{Stream: peerStream, Seq: 1}, Time: delivery.RecordTime{Finished: "2026-12-04T10:00:00Z"}}}
	b, _, err := delivery.SignRecord(t.Context(), edSigner(rec), st)
	expect(t, err == nil, "sign: %v", err)
	expect(t, ocireferrer.Push(t.Context(), repo, ocireferrer.Build(delivery.BundleMediaType, delivery.BundleMediaType, b, &anchor.ManifestDesc,
		map[string]string{deliveryrecord.AnnPredicateType: delivery.PredicateOperation})) == nil, "record")
	return e, joined
}

// TestClientPlansReadPeerStagesAsThePromoter: pacto delivery plan, the MCP
// plan tool and the dashboard's POST /api/delivery/plan read the Stages the
// hub's approved members record through the promoter's own reader, so each
// reads exactly what the promoter's pacto.waves reads: eu-prod's verified
// Stage, VerifiedAt carried. Without the hub's detection none is read, and
// remote MCP reads them only when it reads the hub (--k8s --detected k8s:).
func TestClientPlansReadPeerStagesAsThePromoter(t *testing.T) {
	e, joined := peeredEnv(t, cliB)
	svc := delivery.ServiceRef{Name: "payments"}
	open := func(p string) (*remote.Repository, error) { return ocireferrer.Open(p, ocireferrer.Options{}) }
	want, err := deliveryrecord.PeerStages(t.Context(), []delivery.ClusterJoinState{joined}, clusterHubUID, svc, "prod", open, signing.OpenKey)
	expect(t, err == nil && len(want) == 1 && want[0].Status.VerifiedAt == "2026-12-04T10:00:00Z" && slices.Contains(want[0].Status.Verified, cliB),
		"the promoter reads eu-prod's Stage: %+v %v", want, err)

	cmd := newDeliveryCommand(app.NewService(nil, nil), viper.New(), e.d)
	c, _, err := deliveryClientFor(cmd, e.d, e.hub())
	expect(t, err == nil && c.PeerStages == nil, "no --detected, no peers: %v", err)
	expect(t, cmd.ParseFlags([]string{"--detected", detectedFile(t, e.repo)}) == nil, "flags")
	c, _, err = deliveryClientFor(cmd, e.d, e.hub())
	expect(t, err == nil && c.PeerStages != nil, "peers: %v", err)
	cli, err := c.PeerStages(t.Context(), svc, "prod")
	expect(t, err == nil && reflect.DeepEqual(cli, want), "cli reads %+v %v, the promoter %+v", cli, err, want)

	d := e.d
	d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) { return e.hub(), nil }
	id := identityFor(t, viper.New(), "127.0.0.1", &rest.Config{Host: "https://k"})
	s := app.NewService(nil, nil)
	id.planPeers = s.PlanPeerStages(dashboardJoins(d, &rest.Config{}, detectedFile(t, e.repo), delivery.PolicyNamespace))
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "delivery: %v", err)
	dash, err := api.(dashDelivery).act.PeerStages(t.Context(), svc, "prod")
	expect(t, err == nil && reflect.DeepEqual(dash, want), "dashboard reads %+v %v", dash, err)
	mcp, err := deliveryClientsFor(id.trust, id.policyNS, "", nil, id.planPeers, nil, nil, nil, d)(e.hub()).PeerStages(t.Context(), svc, "prod")
	expect(t, err == nil && reflect.DeepEqual(mcp, want), "mcp reads %+v %v", mcp, err)

	mcpCmd := newMCPCommand(s, "test", d)
	clients, err := remoteDeliveryClients(mcpCmd, s, d)
	expect(t, err == nil && clients(e.hub()).PeerStages == nil, "remote MCP reads no hub without --k8s --detected: %v", err)
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{}, nil }
	expect(t, mcpCmd.ParseFlags([]string{"--k8s", "--detected", "k8s:pacto-system/pacto-operator-detected"}) == nil, "flags")
	clients, err = remoteDeliveryClients(mcpCmd, s, d)
	expect(t, err == nil && clients(e.hub()).PeerStages != nil, "remote MCP reads the hub's peers: %v", err)
}

// On a member cluster a client cannot review the hub's member list as the
// member's promoter does, so it reads the peers unknown: the waves hold for
// a person, never proceed on what it could not read.
func TestClientPlanOnAMemberReadsPeersUnknown(t *testing.T) {
	e, _ := peeredEnv(t, cliB)
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: clusterHubUID,
		Installation: &detect.Installation{Registry: "r", Targets: e.repo, Member: true}})
	path := filepath.Join(t.TempDir(), "detected.json")
	expect(t, os.WriteFile(path, b, 0o600) == nil, "write")
	cmd := newDeliveryCommand(app.NewService(nil, nil), viper.New(), e.d)
	expect(t, cmd.ParseFlags([]string{"--detected", path}) == nil, "flags")
	c, _, err := deliveryClientFor(cmd, e.d, e.hub())
	expect(t, err == nil, "client: %v", err)
	_, err = c.PeerStages(t.Context(), delivery.ServiceRef{Name: "payments"}, "prod")
	expect(t, err != nil && strings.Contains(err.Error(), "member of a hub"), "a member reads its peers unknown: %v", err)
}

// A restricted reader's plan never names a member cluster they may not see,
// nor lets the waves pass on it: a peer Stage there reads unknown.
func TestViewedPeerStagesHideClustersTheReaderMayNotSee(t *testing.T) {
	peer := func(uid string) delivery.StageObject {
		return delivery.StageObject{Metadata: delivery.ObjectMeta{Cluster: uid, Namespace: "prod", Name: "payments"}}
	}
	eu := func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error) {
		return []delivery.StageObject{peer("uid-eu")}, nil
	}
	both := func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error) {
		return []delivery.StageObject{peer("uid-eu"), peer("uid-us")}, nil
	}
	expect(t, viewedPeerStages(nil, eu, personFrom) != nil && viewedPeerStages(authn.NewViewer(nil), nil, personFrom) == nil, "no viewer, no restriction")
	rr := &remoteReviews{allow: func(_ authn.Person, ns string, res authn.ResourceAttributes) (bool, error) {
		return ns == "" && res.Resource == authn.PactoResource.Resource, nil
	}}
	v := authn.NewViewer(rr.reviews)
	id := &dashboardIdentity{state: func(context.Context) authn.State { return authn.State{Person: dave} }}
	asDave := id.personOf(httptest.NewRequest(http.MethodGet, "/", nil))
	svc := delivery.ServiceRef{Name: "payments"}
	got, err := viewedPeerStages(v, eu, asDave)(t.Context(), svc, "prod")
	expect(t, err == nil && len(got) == 1, "dave sees eu: %+v %v", got, err)
	_, err = viewedPeerStages(v, both, asDave)(t.Context(), svc, "prod")
	expect(t, err != nil && strings.Contains(err.Error(), "may not see"), "a peer in us is unknown to dave: %v", err)
	_, err = viewedPeerStages(v, eu, personFrom)(t.Context(), svc, "prod")
	expect(t, err != nil, "an unnamed request sees no peer: %v", err)
}

// TestWavesPlanReadsPeerStages: a Stage of the second wave whose own
// cluster's first wave verified the version plans WavePending, as the
// promoter does, while a member cluster's Stage of the first wave has not:
// without the peers a client would predict it proceeds. The dashboard API
// answers the same verdict as the client.
func TestWavesPlanReadsPeerStages(t *testing.T) {
	d := wavedDeps(t, cliB)
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		ns := u("v1", "Namespace", "kube-system", nil)
		ns.SetNamespace("")
		ns.SetUID(clusterHubUID)
		_, cerr := c.(*dynamicfake.FakeDynamicClient).Resource(schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}).
			Create(context.Background(), ns, metav1.CreateOptions{})
		expect(t, cerr == nil, "kube-system: %v", cerr)
		return c, err
	}
	pending := delivery.StageObject{Metadata: delivery.ObjectMeta{Cluster: euProd, Namespace: "prod", Name: "payments-eu"},
		Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}}} // the Stages of wavedDeps name no environment
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB}
	plan := func(peers func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error)) delivery.Verdict {
		act := actFor(t, d)
		act.PeerStages = peers
		p, _, err := act.Plan(t.Context(), req)
		expect(t, err == nil, "plan: %v", err)
		i := slices.IndexFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateWaves })
		expect(t, i >= 0, "no waves verdict: %+v", p.Verdicts)
		return p.Verdicts[i]
	}
	alone := plan(nil)
	expect(t, alone.Result == delivery.Pass, "without peers the client predicts it proceeds: %+v", alone)
	peers := func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error) {
		return []delivery.StageObject{pending}, nil
	}
	v := plan(peers)
	expect(t, v.Result == delivery.Unknown && v.Citation["code"] == string(refusal.WavePending), "a pending peer waits: %+v", v)

	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	act := actFor(t, d)
	act.PeerStages = peers
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) {
		return newDashDelivery(id, act, ""), nil
	}}).APIHandler()
	body, _ := json.Marshal(req)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/delivery/plan", strings.NewReader(string(body))))
	var route delivery.PlanAnswer
	expect(t, rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &route) == nil, "route: %d %s", rec.Code, rec.Body.String())
	i := slices.IndexFunc(route.Verdicts, func(x delivery.Verdict) bool { return x.Gate == delivery.GateWaves })
	expect(t, i >= 0 && reflect.DeepEqual(route.Verdicts[i], v), "the dashboard answers %+v, the client %+v", route.Verdicts, v)
}

// TestWavesPeersEndToEnd drives pacto delivery plan --detected, the stdio
// MCP plan tool (pacto mcp --delivery --detected) and POST
// /api/delivery/plan, each built as it is served, against one hub: a waved
// Stage in wave 2 whose own first wave verified cliB, and an approved member
// eu-prod whose signed stream records a Stage of the same service and
// environment that verified only cliA. All three plan WavePending with the
// member's Stage in wave 1, the verdict the promoter's reader gives; without
// the detection they would all predict the wave proceeds.
func TestWavesPeersEndToEnd(t *testing.T) {
	e, joined := peeredEnv(t, cliA)
	d := wavedDeps(t, cliB)
	waved := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := waved()
		f := c.(*dynamicfake.FakeDynamicClient)
		ns := u("v1", "Namespace", "kube-system", nil)
		ns.SetNamespace("")
		ns.SetUID(clusterHubUID)
		_, nerr := f.Resource(schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}).Create(context.Background(), ns, metav1.CreateOptions{})
		policy, _ := json.Marshal(e.policy) // the approver who approved eu-prod
		cm := u("v1", "ConfigMap", delivery.PolicyConfigMap, map[string]any{"data": map[string]any{delivery.PolicyKey: string(policy)}})
		cm.SetNamespace(delivery.PolicyNamespace)
		_, cerr := f.Resource(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}).Namespace(delivery.PolicyNamespace).Create(context.Background(), cm, metav1.CreateOptions{})
		stages := f.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		for _, name := range []string{"payments-prod", "payments-canary"} { // the environment eu-prod's stream names
			s, gerr := stages.Get(context.Background(), name, metav1.GetOptions{})
			expect(t, gerr == nil, "stage %s: %v", name, gerr)
			_ = unstructured.SetNestedField(s.Object, "prod", "spec", "environment")
			_, gerr = stages.Update(context.Background(), s, metav1.UpdateOptions{})
			expect(t, gerr == nil, "stage %s: %v", name, gerr)
		}
		expect(t, nerr == nil && cerr == nil, "hub: %v %v", nerr, cerr)
		f.PrependReactor("create", "subjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
			user, _, _ := unstructured.NestedString(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "user")
			ok, rerr := e.userReview(user) // the approver may still approve
			return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": ok}}}, rerr
		})
		return c, err
	}
	waves := func(p delivery.PlanAnswer) delivery.Verdict {
		i := slices.IndexFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateWaves })
		expect(t, i >= 0, "no waves verdict: %+v", p.Verdicts)
		return p.Verdicts[i]
	}

	c, m, r := wavesAnswers(t, d, "")
	for _, p := range []delivery.PlanAnswer{c, m, r} {
		expect(t, waves(p).Result == delivery.Pass, "without the detection a client predicts it proceeds: %+v", waves(p))
	}

	act := actFor(t, d)
	act.PeerStages = func(ctx context.Context, svc delivery.ServiceRef, env string) ([]delivery.StageObject, error) {
		open := func(p string) (*remote.Repository, error) { return ocireferrer.Open(p, ocireferrer.Options{}) }
		return deliveryrecord.PeerStages(ctx, []delivery.ClusterJoinState{joined}, clusterHubUID, svc, env, open, signing.OpenKey)
	}
	promoter, _, err := act.Plan(t.Context(), delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB})
	expect(t, err == nil, "promoter plan: %v", err)
	want := waves(promoter)
	expect(t, want.Result == delivery.Unknown && want.Citation["code"] == string(refusal.WavePending), "the promoter waits: %+v", want)

	c, m, r = wavesAnswers(t, d, detectedFile(t, e.repo))
	for i, p := range []delivery.PlanAnswer{c, m, r} {
		surface := []string{"cli", "mcp", "dashboard"}[i]
		expect(t, reflect.DeepEqual(waves(p), want), "%s plans %+v, the promoter %+v", surface, waves(p), want)
		expect(t, reflect.DeepEqual(p.Waves, promoter.Waves), "%s waves %+v, the promoter %+v", surface, p.Waves, promoter.Waves)
	}
	expect(t, slices.ContainsFunc(c.Waves.Waves[0].Stages, func(s delivery.WaveTarget) bool { return strings.Contains(s.Stage, "payments-eu") }),
		"eu-prod's Stage is in wave 1: %+v", c.Waves)
}
