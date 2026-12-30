package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/viper"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/boundedmap"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// expect fails the test unless ok.
func TestDashboardIdentityOptions(t *testing.T) {
	v := viper.New()
	id := identityFor(t, v, "127.0.0.1", &rest.Config{Host: "https://k"})
	var o dashboard.Options
	id.options(&o)
	expect(t, o.Delivery != nil && o.DeliveryInstalled != nil, "local options %+v", o)
	expect(t, o.Auth.Local && !o.Auth.Login, "local options %+v", o.Auth)
	expect(t, !o.Auth.State(httptest.NewRequest(http.MethodGet, "/", nil)).SignedIn, "no middleware ran, nobody is signed in")
	api, err := o.Delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "local delivery: %v", err)
	c, err := api.WhoAmI(context.Background())
	expect(t, err == nil && c.User == "alice", "local mode acts as the kubeconfig user: %+v %v", c, err)
	// Installed is asked once a minute.
	calls := 0
	var servedErr error
	id.served = func(cfg *rest.Config, _ string) (bool, error) {
		calls++
		expect(t, cfg.Timeout == discoveryTimeout && id.cluster.Timeout == 0, "discovery gives up after %v, on a copy", cfg.Timeout)
		return servedErr == nil, servedErr
	}
	base := time.Now()
	id.now = func() time.Time { return base }
	_, _ = id.deliveryInstalled(context.Background())
	_, _ = id.deliveryInstalled(context.Background())
	id.now = func() time.Time { return base.Add(2 * time.Minute) }
	ok, err := id.deliveryInstalled(context.Background())
	expect(t, ok && err == nil && calls == 4, "discovery calls %d, two groups a probe", calls)
	// A failed call is returned and kept only a few seconds: a cluster that is
	// down is not asked on every request, and is asked again soon.
	servedErr = errors.New("connection refused")
	id.now = func() time.Time { return base.Add(4 * time.Minute) }
	_, err = id.deliveryInstalled(context.Background())
	expect(t, err != nil, "a discovery failure is an error")
	servedErr = nil
	ok, err = id.deliveryInstalled(context.Background())
	expect(t, !ok && err != nil && calls == 5, "a failure is kept briefly: %d calls", calls)
	id.now = func() time.Time { return base.Add(4*time.Minute + failureTTL + time.Second) }
	ok, err = id.deliveryInstalled(context.Background())
	expect(t, ok && err == nil && calls == 7, "then asked again: %d calls", calls)
	// No cluster: no delivery routes.
	var none dashboard.Options
	identityFor(t, v, "127.0.0.1", nil).options(&none)
	expect(t, none.Delivery == nil, "no cluster, no delivery")
}

func TestDashboardIdentityFactory(t *testing.T) {
	v := viper.New()
	cluster := &rest.Config{Host: "https://k"}
	// Open mode refuses; shared mode needs a session and uses its token.
	v.Set("dashboard.allow-anonymous", true)
	_, err := identityFor(t, v, "0.0.0.0", cluster).delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, isRefusal(err, http.StatusForbidden), "open: %v", err)
	v.Set("dashboard.oidc-issuer-url", "https://idp.example")
	v.Set("dashboard.oidc-client-id", "c")
	v.Set("dashboard.oidc-redirect-url", "https://d/cb")
	shared := identityFor(t, v, "0.0.0.0", cluster)
	_, err = shared.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, isRefusal(err, http.StatusUnauthorized), "signed out: %v", err)
	var got *rest.Config
	shared.newClient = func(c *rest.Config) (dynamic.Interface, error) { got = c; return nil, errors.New("bad config") }
	shared.state = func(context.Context) authn.State { return authn.State{SignedIn: true, Token: "id-token"} }
	_, err = shared.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err != nil, "a client error is passed on")
	expect(t, got.BearerToken == "id-token" && got.Host == "https://k", "shared mode builds the client from the person's token: %+v", got)
	expect(t, got.QPS == callerQPS && got.Burst == callerQPS && got.WrapTransport != nil,
		"one request's reads are not throttled to client-go's default and go through the read cache: %+v", got)
}

func isRefusal(err error, status int) bool {
	var de *dashboard.DeliveryError
	return errors.As(err, &de) && de.Status == status
}

func localAPI(t *testing.T) (*dashboardIdentity, dashboard.DeliveryAPI) {
	t.Helper()
	id := identityFor(t, viper.New(), "127.0.0.1", &rest.Config{Host: "https://k"})
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "local delivery: %v", err)
	return id, api
}

// An accept-unknown from the dashboard is an Approval that says accept-unknown,
// bound to the held operation and signed by the caller: what the promoter
// matches against an Unknown hold.
func TestDashDeliveryAcceptUnknownApproval(t *testing.T) {
	id, _ := localAPI(t)
	var spec map[string]any
	next := id.newClient
	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		c, err := next(cfg)
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "approvals", func(a k8stesting.Action) (bool, runtime.Object, error) {
			spec = a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object["spec"].(map[string]any)
			return false, nil, nil
		})
		return c, err
	}
	api, err := id.delivery(httptest.NewRequest(http.MethodPost, "/", nil))
	expect(t, err == nil, "delivery: %v", err)
	n, err := api.Approve(context.Background(), "prod", "held", delivery.AcceptUnknown, "gates stay Unknown, ship it", nil)
	expect(t, err == nil && n == "held-1", "accept-unknown %q %v", n, err)
	expect(t, spec["decision"] == "accept-unknown" && spec["operation"] == "held" && spec["intentDigest"] == "sha256:i" &&
		spec["by"] == "alice" && spec["authTime"] != "" && spec["note"] == "gates stay Unknown, ship it",
		"the Approval the promoter reads: %v", spec)
}

func TestDashDeliveryAdapterReads(t *testing.T) {
	_, api := localAPI(t)
	ctx := context.Background()
	stages, err := api.Stages(ctx, "prod")
	expect(t, err == nil && len(stages) == 1, "stages %v %v", stages, err)
	ops, err := api.Operations(ctx, "prod")
	expect(t, err == nil && len(ops) == 1, "ops %v %v", ops, err)
	op, err := api.Get(ctx, "prod", "held")
	expect(t, err == nil && op.Status.Phase == delivery.PhaseHeld, "get %v %v", op, err)
	e, err := api.Explain(ctx, "prod", "held")
	expect(t, err == nil && e.Operation == "prod/held", "explain %v %v", e, err)
	_, err = api.History(ctx, "prod", "payments-prod", nil)
	expect(t, err == nil, "history %v", err)
	h, err := api.History(ctx, "prod", "payments-prod", &stages[0])
	expect(t, err == nil && h.Stage.Name == "payments-prod", "history of the listed Stage %v %v", h, err)
	st, err := api.Stage(ctx, "prod", "payments-prod")
	expect(t, err == nil && st.Metadata.Name == "payments-prod", "stage %v %v", st, err)
	b, err := api.Blame(ctx, "prod", "payments-prod", "")
	expect(t, err == nil && b.Stage.Name == "payments-prod", "blame %v %v", b, err)
	_, err = api.Record(ctx, "prod", "payments-prod", "sha256:r")
	expect(t, isRefusal(err, http.StatusUnprocessableEntity) && strings.Contains(err.Error(), "has no records"), "record of a Stage with no stream: %v", err)
	_, err = api.Undo(ctx, "prod", "missing", "")
	expect(t, isRefusal(err, http.StatusNotFound), "undo of an operation that is not there keeps the 404: %v", err)
	renew, duration, err := api.Heartbeat(ctx)
	expect(t, err == nil && renew != nil && duration != nil && *duration == 90, "the promoter heartbeat %v %v %v", renew, duration, err)
}

func TestDashDeliveryAdapterActions(t *testing.T) {
	_, api := localAPI(t)
	ctx := context.Background()
	p, err := api.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB})
	expect(t, err == nil && p.IntentDigest != "" && len(p.Next) > 0, "plan answers what proposing leads to: %v %v", p, err)
	_, _, err = api.Propose(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB, IntentDigest: "sha256:old"})
	expect(t, isRefusal(err, http.StatusConflict) && len(err.(*dashboard.DeliveryError).Plan.Next) > 0,
		"a stale plan is a 409 with the fresh plan and its next: %v", err)
	n, err := api.Approve(ctx, "prod", "held", delivery.Approve, "", nil)
	expect(t, err == nil && n == "held-1", "approve %q %v", n, err)
	err = api.Cancel(ctx, "prod", "missing")
	expect(t, isRefusal(err, http.StatusNotFound), "the apiserver's 404 keeps its status: %v", err)
	expect(t, deliveryRefusalOf(nil) == nil, "no error, no refusal")
	err = deliveryRefusalOf(errors.New("--to is required"))
	expect(t, isRefusal(err, http.StatusUnprocessableEntity) && err.(*dashboard.DeliveryError).Detail == "--to is required.",
		"a plain refusal keeps its reason: %v", err)
	err = deliveryRefusalOf(fmt.Errorf("asking the apiserver who you are: %w", &net.OpError{Op: "dial", Err: errors.New("connection refused")}))
	expect(t, isRefusal(err, http.StatusServiceUnavailable) && strings.Contains(err.(*dashboard.DeliveryError).Detail, "connection refused"),
		"a transport failure says the cluster is unreachable, and why: %v", err)
	err = deliveryRefusalOf(fmt.Errorf("listing: %w", context.DeadlineExceeded))
	expect(t, isRefusal(err, http.StatusServiceUnavailable), "a timeout says the cluster is unreachable: %v", err)
	err = deliveryRefusalOf(apierrors.NewForbidden(schema.GroupResource{Resource: "approvals"}, "", errors.New("spec.groups must be the groups of the user")))
	expect(t, isRefusal(err, http.StatusForbidden) && err.(*dashboard.DeliveryError).Code == refusal.ClusterRefused, "a VAP refusal keeps its status and message: %v", err)
	// The API server's text is a cause kept apart: served, it reads fixed
	// words (sec-c p12 fixF item 2).
	served := err.(*dashboard.DeliveryError).Served()
	expect(t, strings.Contains(err.Error(), "spec.groups") && !strings.Contains(served.Message, "spec.groups") && strings.HasPrefix(served.Message, "The cluster answered Forbidden: "),
		"the API server's text is the cause: %q served %q", err, served.Message)
	// Delivery's own words reach a remote caller; an error it wraps (a
	// registry, cluster or signing call) is a cause kept apart (sec-c p12 fixG).
	err = deliveryRefusalOf(fmt.Errorf("read the Stage prod/payments: %w", errors.New("dial tcp 10.0.0.1:443: connection refused")))
	served = err.(*dashboard.DeliveryError).Served()
	expect(t, isRefusal(err, http.StatusUnprocessableEntity) && strings.Contains(err.Error(), "10.0.0.1") &&
		served.Message == "Read the Stage prod/payments: "+refusal.CauseHidden+".", "a wrapped cause is kept apart: %q served %q", err, served.Message)
	// Several causes (errors.Join, several %w) each stay apart from the
	// words delivery adds around them (sec-c p12 fixH).
	dial, sign := errors.New("dial tcp 10.0.0.1:443: connection refused"), errors.New("x509: certificate signed by 10.0.0.2")
	for in, want := range map[error]string{
		errors.Join(fmt.Errorf("consumers in member eu are unknown: %w", dial), errors.New("the policy names no signer")): "Consumers in member eu are unknown; the policy names no signer: " + refusal.CauseHidden + ".",
		fmt.Errorf("the Stage prod/payments was not read: %w; its policy: %w", dial, sign):                                "The Stage prod/payments was not read; its policy: " + refusal.CauseHidden + ".",
		fmt.Errorf("%w; %w", dial, sign): "Delivery refused the request: " + refusal.CauseHidden + ".",
		errors.Join(errors.New("the Stage prod/payments is frozen"), errors.New("the Stage prod/payments has no owner")): "The Stage prod/payments is frozen; the Stage prod/payments has no owner.",
	} {
		served = deliveryRefusalOf(in).(*dashboard.DeliveryError).Served()
		expect(t, served.Message == want, "%q served %q, want %q", in, served.Message, want)
	}
	err = deliveryRefusalOf(errors.New("the Stage prod/payments holds no such operation"))
	served = err.(*dashboard.DeliveryError).Served()
	expect(t, served.Message == "The Stage prod/payments holds no such operation.", "delivery's own words stay whole: %q", served.Message)
	err = deliveryRefusalOf(&app.PrincipalError{Refusal: refusal.New(refusal.NoPrincipal, "--on-behalf-of", "name the person"), Agent: "bot"})
	expect(t, isRefusal(err, http.StatusForbidden) && err.(*dashboard.DeliveryError).Code == "NoPrincipal" && err.(*dashboard.DeliveryError).Detail == "Name the person.",
		"an agent naming no person is a 403 with its code: %v", err)
	var _ app.DeliveryRegistry = cliRegistry{}
}

func TestDashDeliveryDescribeCache(t *testing.T) {
	id, api := localAPI(t)
	ctx := context.Background()
	stages, _ := api.Stages(ctx, "prod")
	r := api.Describe(ctx, &stages[0], cliB)
	key := func(s delivery.StageObject, d string) string {
		return s.Spec.ApplyRef.Name + "/" + s.Metadata.Namespace + "@" + d
	}
	_, kept := id.revisions.Get(key(stages[0], cliB))
	expect(t, r.Bundle != nil && kept, "describe %+v", r)
	expect(t, api.Describe(ctx, &stages[0], cliB).Bundle == r.Bundle, "a second describe is cached")
	gone := stages[0]
	gone.Spec.ApplyRef.Name = "missing"
	api.Describe(ctx, &gone, cliA)
	_, kept = id.revisions.Get(key(gone, cliA))
	expect(t, !kept, "a failed read is not cached")
	id.revisions = boundedmap.Map[string, delivery.Revision]{}
	for i := 0; i < maxRevisions; i++ {
		id.revisions.Put(string(rune(i)), delivery.Revision{}, maxRevisions)
	}
	api.Describe(ctx, &stages[0], cliA)
	_, filler := id.revisions.Get(string(rune(0)))
	_, kept = id.revisions.Get(key(stages[0], cliA))
	expect(t, !filler && kept, "a full cache resets")
}

// The published config schema names only variables the dashboard reads: every
// PACTO_DASHBOARD_* property is a bound flag (or one of the env-only settings),
// and the delivery settings are in it.
func TestDashboardConfigSchemaMatchesTheFlags(t *testing.T) {
	cmd := newDashboardCommand(app.NewService(nil, nil), viper.New(), "test", defaultDeps())
	data, err := dashboard.ExportConfigSchema()
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	envOnly := map[string]bool{"PACTO_DASHBOARD_REPO": true, "PACTO_DASHBOARD_OIDC_CLIENT_SECRET": true, "PACTO_DASHBOARD_SIGN_CLIENT_SECRET": true}
	for k := range s.Properties {
		rest, ok := strings.CutPrefix(k, "PACTO_DASHBOARD_")
		if !ok || envOnly[k] {
			continue
		}
		if cmd.Flags().Lookup(strings.ToLower(strings.ReplaceAll(rest, "_", "-"))) == nil {
			t.Errorf("schema lists %s but the dashboard reads no such setting", k)
		}
	}
	for _, k := range []string{"PACTO_DASHBOARD_DELIVERY_NAMESPACE", "PACTO_DASHBOARD_DELIVERY_TRUST", "PACTO_DASHBOARD_SIGN_CLIENT_ID",
		"PACTO_DASHBOARD_SIGN_CLIENT_SECRET", "PACTO_DASHBOARD_SIGN_REDIRECT_URL", "PACTO_DASHBOARD_FULCIO_URL", "PACTO_DASHBOARD_REKOR_URL",
		"PACTO_DASHBOARD_TIMESTAMP_URL", "PACTO_DASHBOARD_TRUSTED_ROOT", "PACTO_DASHBOARD_REGISTRY", "PACTO_DASHBOARD_DECLARE_REGISTRY_CONFIG"} {
		if s.Properties[k] == nil {
			t.Errorf("schema leaves out %s", k)
		}
	}
}

// TestDashboardIdentityView: with sign-in, the fleet views ask Kubernetes RBAC
// as the signed-in person, or as the anonymous user; without it, nothing is
// narrowed.
// StageNamespaces: the namespaces the dashboard lists where the caller's own
// access review allows listing Stages, kept a minute; a dashboard that may not
// list namespaces says it cannot tell.
func TestDashDeliveryStageNamespaces(t *testing.T) {
	id, _ := localAPI(t)
	var reviews atomic.Int32
	var nsErr error
	id.newClient = func(*rest.Config) (dynamic.Interface, error) {
		c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
			map[schema.GroupVersionResource]string{gvrNamespaces: "NamespaceList"})
		c.PrependReactor("list", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
			l := &unstructured.UnstructuredList{}
			for _, n := range []string{"team-orders", "kube-system", "prod"} {
				l.Items = append(l.Items, unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"name": n}}})
			}
			if nsErr != nil {
				return true, nil, nsErr
			}
			return true, l, nil
		})
		c.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
			reviews.Add(1)
			attrs, _, _ := unstructured.NestedMap(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "resourceAttributes")
			ok := attrs["verb"] == "list" && attrs["resource"] == "stages" && attrs["namespace"] != "kube-system"
			return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": ok}}}, nil
		})
		return c, nil
	}
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "delivery: %v", err)
	ctx := context.Background()
	got, err := api.StageNamespaces(ctx)
	expect(t, err == nil && strings.Join(got, ",") == "prod,team-orders", "stage namespaces %v %v", got, err)
	ok, err := api.Can(ctx, "list", "stages", "kube-system")
	expect(t, err == nil && !ok, "can %v %v", ok, err)
	n := reviews.Load()
	got, _ = api.StageNamespaces(ctx)
	expect(t, reviews.Load() == n && len(got) == 2, "kept a minute: %d reviews, %v", reviews.Load()-n, got)
	id.nsAt, id.stageNS = time.Time{}, map[string]stageNamespaces{}
	nsErr = apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, "", errors.New("no"))
	got, err = api.StageNamespaces(ctx)
	expect(t, err == nil && got == nil, "may not list namespaces: %v %v", got, err)
	nsErr = errors.New("down")
	_, err = api.StageNamespaces(ctx)
	expect(t, err != nil, "a failed namespace list is an error")

	// A full table starts over; a failed review is an error, never "none".
	nsErr, id.stageNS = nil, map[string]stageNamespaces{}
	for i := range maxCallers {
		id.stageNS[strconv.Itoa(i)] = stageNamespaces{}
	}
	_, err = api.StageNamespaces(ctx)
	expect(t, err == nil && len(id.stageNS) == 1, "a full table starts over: %d %v", len(id.stageNS), err)
	id.stageNS = map[string]stageNamespaces{}
	api.(dashDelivery).d.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "selfsubjectaccessreviews",
		func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("review down") })
	_, err = api.StageNamespaces(ctx)
	expect(t, err != nil, "a failed review is an error")

	id.nsAt = time.Time{}
	id.newClient = func(*rest.Config) (dynamic.Interface, error) { return nil, errors.New("no config") }
	_, err = api.StageNamespaces(ctx)
	expect(t, err != nil, "a client that cannot be built is an error")
}

// TestRefusalCarriesDiffers: a PlanStale refusal tells the dashboard which
// bound field alone explains the difference, so the panel can re-propose.
func TestRefusalCarriesDiffers(t *testing.T) {
	err := deliveryRefusalOf(&app.PlanStaleError{Plan: delivery.PlanAnswer{Plan: delivery.Plan{IntentDigest: "sha256:new"}}, Differs: "reason"})
	var d *dashboard.DeliveryError
	expect(t, errors.As(err, &d) && d.Code == "PlanStale" && d.Differs == "reason" && d.Plan.IntentDigest == "sha256:new",
		"a stale refusal names what differs: %v", err)
	err = deliveryRefusalOf(&app.PlanStaleError{})
	expect(t, errors.As(err, &d) && d.Differs == "", "a real move names nothing: %v", err)
}

// A sign-in link session has no credential to act with: delivery refuses it
// before any client is built.
func TestLinkSessionDeliveryRefused(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.token-login", true)
	id := identityFor(t, v, "0.0.0.0", &rest.Config{Host: "https://k"})
	built := false
	id.newClient = func(*rest.Config) (dynamic.Interface, error) { built = true; return nil, errors.New("unexpected") }
	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Method: "token", Person: authn.Person{User: "system:serviceaccount:pacto:pacto-viewer"}}
	}
	_, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	var de *dashboard.DeliveryError
	expect(t, errors.As(err, &de) && de.Status == http.StatusForbidden && de.Code == "SignInLinkReadsFleet" && !built,
		"a link session reads the fleet only: %v built=%v", err, built)
}

// TestDashDeliveryEnvironmentsRefusal: the installation ladder is read with
// the caller's client, and a refused read reaches the dashboard as a
// DeliveryError with the apiserver's status.
func TestDashDeliveryEnvironmentsRefusal(t *testing.T) {
	id, _ := localAPI(t)
	id.policyNS = "ops"
	next := id.newClient
	var asked string
	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		c, err := next(cfg)
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "configmaps", func(a k8stesting.Action) (bool, runtime.Object, error) {
			asked = a.GetNamespace() + "/" + a.(k8stesting.GetAction).GetName()
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, delivery.EnvironmentsConfigMap, errors.New("no"))
		})
		return c, err
	}
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "delivery: %v", err)
	v, rows, readable, err := api.Environments(context.Background())
	var de *dashboard.DeliveryError
	expect(t, errors.As(err, &de) && de.Status == http.StatusForbidden && v == nil && rows == nil && !readable && asked == "ops/"+delivery.EnvironmentsConfigMap,
		"refused: %v %q", err, asked)
}

// TestDashboardDeliveryFollowsTheServedVersion: a chart-6 cluster serves the
// Pacto groups at v1alpha1 only. The dashboard finds each group there and its
// client addresses them at that version; a cluster whose delivery CRDs were
// upgraded before the Pacto ones addresses each group at its own version; a
// cluster serving neither has no delivery and no versions.
func TestDashboardDeliveryFollowsTheServedVersion(t *testing.T) {
	id := identityFor(t, viper.New(), "127.0.0.1", &rest.Config{Host: "https://k"})
	served := map[string]bool{deliveryGroup + "/v1alpha1": true, "pacto.trianalab.io/v1alpha1": true}
	var asked []string
	id.served = func(_ *rest.Config, gv string) (bool, error) {
		asked = append(asked, gv)
		return served[gv], nil
	}
	expect(t, id.versions() == nil, "nothing asked yet: %v", id.versions())
	ok, err := id.deliveryInstalled(context.Background())
	expect(t, ok && err == nil && strings.Join(asked, ",") == deliveryGroup+"/v1,"+deliveryGroup+"/v1alpha1,pacto.trianalab.io/v1,pacto.trianalab.io/v1alpha1",
		"installed %v %v, asked %v", ok, err, asked)
	want := map[string]string{deliveryGroup: "v1alpha1", "pacto.trianalab.io": "v1alpha1"}
	expect(t, fmt.Sprint(id.versions()) == fmt.Sprint(want), "versions %v", id.versions())
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil && fmt.Sprint(api.(dashDelivery).act.Versions) == fmt.Sprint(want), "client versions: %v", err)
	served = map[string]bool{deliveryGroup + "/v1": true, "pacto.trianalab.io/v1alpha1": true}
	id.checked = time.Time{}
	_, _ = id.deliveryInstalled(context.Background())
	want = map[string]string{deliveryGroup: "v1", "pacto.trianalab.io": "v1alpha1"}
	expect(t, fmt.Sprint(id.versions()) == fmt.Sprint(want), "each group at its own version: %v", id.versions())
	served = nil
	id.checked = time.Time{}
	ok, err = id.deliveryInstalled(context.Background())
	expect(t, !ok && err == nil && id.versions() == nil, "served at neither: %v %v %v", ok, err, id.versions())
}

// TestAPIServerRefusalIsClusterRefused: an apiserver refusal relays as
// ClusterRefused, its reason at the start of the detail (the cluster answered Forbidden).
func TestAPIServerRefusalIsClusterRefused(t *testing.T) {
	err := deliveryRefusalOf(apierrors.NewForbidden(schema.GroupResource{Resource: "approvals"}, "", errors.New("spec.groups must be the groups of the user")))
	d, ok := err.(*dashboard.DeliveryError)
	if !ok || d.Status != http.StatusForbidden || d.Code != refusal.ClusterRefused || !strings.HasPrefix(d.Detail, "The cluster answered Forbidden: ") || !strings.Contains(d.Detail, "spec.groups") {
		t.Fatalf("got %#v", err)
	}
	// A timeout leaves open whether the write landed: CallFailed, read back
	// before a retry, never a definite refusal.
	err = deliveryRefusalOf(apierrors.NewTimeoutError("the operation was stored, the answer timed out", 1))
	if d, ok := err.(*dashboard.DeliveryError); !ok || d.Code != refusal.CallFailed || d.Status != http.StatusGatewayTimeout || !strings.HasPrefix(d.Detail, "The cluster answered Timeout: ") {
		t.Fatalf("timeout: %#v", err)
	}
}
