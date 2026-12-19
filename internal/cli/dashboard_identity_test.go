package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func identityFor(t *testing.T, v *viper.Viper, host string, cluster *rest.Config) *dashboardIdentity {
	t.Helper()
	d := deliveryDeps("alice", nil)
	d.served = func(*rest.Config, string) (bool, error) { return true, nil }
	id, err := newDashboardIdentity(v, host, cluster, homeEntries(cluster), d, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := id.newClient(&rest.Config{Host: "https://k"}); err != nil || c == nil {
		t.Fatalf("the default client builder: %v", err)
	}
	id.newClient = func(*rest.Config) (dynamic.Interface, error) { return d.newDynamic() }
	return id
}

func TestDashboardIdentityModes(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.delivery-namespace", "delivery")
	local := identityFor(t, v, "127.0.0.1", &rest.Config{Host: "https://k"})
	if !local.auth.Local() || local.policyNS != "delivery" {
		t.Fatalf("loopback without OIDC is local, reading the policy published in delivery: %+v", local)
	}
	if !identityFor(t, v, "localhost", nil).auth.Local() {
		t.Fatal("localhost is loopback")
	}
	v.Set("dashboard.allow-anonymous", true)
	if open := identityFor(t, v, "0.0.0.0", nil); open.auth.Local() || open.auth.Login() {
		t.Fatal("a shared bind without OIDC identifies nobody")
	}
	v.Set("dashboard.allow-anonymous", false)
	v.Set("dashboard.oidc-issuer-url", "https://idp.example")
	v.Set("dashboard.oidc-client-id", "pacto-dashboard")
	v.Set("dashboard.oidc-redirect-url", "https://dash.example/auth/callback")
	if shared := identityFor(t, v, "127.0.0.1", nil); !shared.auth.Login() {
		t.Fatal("an issuer makes it shared, even on loopback")
	}
	v.Set("dashboard.oidc-display-name", "Keycloak")
	gated := identityFor(t, v, "0.0.0.0", nil)
	var gatedOpts dashboard.Options
	gated.options(&gatedOpts)
	expect(t, gatedOpts.Auth.Login && gatedOpts.Auth.LoginName == "Keycloak", "the sign-in button names the provider: %+v", gatedOpts.Auth)
	rec := httptest.NewRecorder()
	gated.auth.Middleware(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://dash.example/api/fleet/status", nil))
	expect(t, rec.Code == http.StatusUnauthorized, "sign-in gates the fleet API: %d", rec.Code)
	v.Set("dashboard.oidc-internal-issuer-url", "ftp://idp")
	if _, err := newDashboardIdentity(v, "0.0.0.0", nil, homeEntries(nil), defaultDeps(), nil); err == nil || !strings.Contains(err.Error(), "internal issuer") {
		t.Fatalf("a bad internal issuer URL fails at start: %v", err)
	}
	v.Set("dashboard.oidc-internal-issuer-url", "http://idp.internal")
	if !identityFor(t, v, "0.0.0.0", nil).auth.Login() {
		t.Fatal("an internal issuer URL keeps sign-in")
	}
	v.Set("dashboard.oidc-internal-issuer-url", "")
	v.Set("dashboard.oidc-client-id", "")
	if _, err := newDashboardIdentity(v, "0.0.0.0", nil, homeEntries(nil), defaultDeps(), nil); err == nil {
		t.Fatal("an incomplete OIDC configuration fails at start")
	}
	if got := splitList([]string{"a, b", "c"}); len(got) != 3 || got[1] != "b" {
		t.Fatalf("splitList %v", got)
	}
}

// A bind beyond loopback without sign-in shows the whole fleet to anyone who
// reaches it, so it starts only when someone chose that.
func TestOpenModeNeedsAllowAnonymous(t *testing.T) {
	_, err := newDashboardIdentity(viper.New(), "0.0.0.0", nil, homeEntries(nil), defaultDeps(), nil)
	expect(t, errors.Is(err, errOpenNeedsAllowAnonymous), "an open bind without the flag refuses: %v", err)
	expect(t, strings.Contains(err.Error(), "pass --allow-anonymous"), "the refusal says how to allow it: %v", err)
}

func TestAllowAnonymousServesOpen(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.allow-anonymous", true)
	open := identityFor(t, v, "0.0.0.0", nil)
	expect(t, !open.auth.Local() && !open.auth.SignsIn(), "the flag serves open mode: %+v", open.auth)
	// It answers on the names it was told it serves on (the env form is one
	// comma-separated string), never on a name a rebinding page owns.
	v.Set("dashboard.allowed-hosts", "dash.example, pacto.corp.example")
	h := identityFor(t, v, "0.0.0.0", nil).auth.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	for host, want := range map[string]int{"dash.example": http.StatusTeapot, "pacto.corp.example:443": http.StatusTeapot, "evil.example": http.StatusForbidden} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://"+host+"/api/fleet/snapshot", nil))
		expect(t, rec.Code == want, "open dashboard on %s: %d, want %d", host, rec.Code, want)
	}
}

func TestLoopbackNeedsNoFlag(t *testing.T) {
	expect(t, identityFor(t, viper.New(), "127.0.0.1", nil).auth.Local(), "loopback stays local without the flag")
}

func TestSignInIgnoresAllowAnonymous(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.allow-anonymous", true)
	v.Set("dashboard.oidc-issuer-url", "https://idp.example")
	v.Set("dashboard.oidc-client-id", "pacto-dashboard")
	v.Set("dashboard.oidc-redirect-url", "https://dash.example/auth/callback")
	expect(t, identityFor(t, v, "0.0.0.0", nil).auth.Login(), "sign-in wins over the flag")
}

func TestDashboardTokenLoginIdentity(t *testing.T) {
	v := viper.New()
	// Token sign-in alone makes it shared too, and needs a cluster to check tokens against.
	v.Set("dashboard.token-login", true)
	if _, err := newDashboardIdentity(v, "0.0.0.0", nil, homeEntries(nil), defaultDeps(), nil); err == nil || !strings.Contains(err.Error(), "token-login") {
		t.Fatalf("token sign-in without a cluster fails at start: %v", err)
	}
	tokens := identityFor(t, v, "127.0.0.1", &rest.Config{Host: "https://k"})
	expect(t, tokens.auth.SignsIn() && tokens.auth.TokenLogin() && !tokens.auth.Login() && tokens.viewer != nil, "token sign-in: %+v", tokens.auth)
	var to dashboard.Options
	tokens.options(&to)
	expect(t, to.Auth.TokenLogin && !to.Auth.Login && !to.Auth.Local && to.View != nil, "token sign-in options %+v", to.Auth)
	tokens.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Token: "pasted", Method: "token"}
	}
	_, err := tokens.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "a token session reaches delivery as itself: %v", err)
}

// Token sign-in reviews a sign-in link token with the dashboard's own client,
// for the dashboard's audience, and a dashboard that cannot build that client
// does not start.
func TestDashboardTokenLoginReviewsTheAudience(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.token-login", true)
	d := defaultDeps()
	var asked *rest.Config
	d.dynamicFor = func(c *rest.Config) (dynamic.Interface, error) {
		asked = c
		f := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
		f.PrependReactor("create", "tokenreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
			obj := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).DeepCopy()
			obj.Object["status"] = map[string]any{"authenticated": true, "audiences": []any{authn.DashboardAudience},
				"user": map[string]any{"username": "system:serviceaccount:pacto:pacto-viewer"}}
			return true, obj, nil
		})
		f.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("Unauthorized") // an audience-only token is no bearer
		})
		return f, nil
	}
	cluster := &rest.Config{Host: "https://k", BearerToken: "dashboard"}
	id, err := newDashboardIdentity(v, "0.0.0.0", cluster, homeEntries(cluster), d, nil)
	expect(t, err == nil && asked.BearerToken == "dashboard" && asked.QPS == sarQPS, "the review runs as the dashboard: %v %+v", err, asked)
	r := httptest.NewRequest(http.MethodPost, "https://dash.example/auth/token", strings.NewReader(`{"token":"link","link":true}`))
	r.Header.Set("Origin", "https://dash.example")
	rec := httptest.NewRecorder()
	id.auth.Routes().ServeHTTP(rec, r)
	expect(t, rec.Code == http.StatusNoContent, "a link token signs in: %d %s", rec.Code, rec.Body)
	// A bearer reader on /api/backstage/ goes through the same reviewer.
	var st authn.State
	br := httptest.NewRequest(http.MethodGet, "https://dash.example/api/backstage/entities", nil)
	br.Header.Set("Authorization", "Bearer link")
	rec = httptest.NewRecorder()
	id.auth.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { st = authn.StateFrom(r.Context()) })).ServeHTTP(rec, br)
	expect(t, st.Method == "bearer" && st.Person.User == "system:serviceaccount:pacto:pacto-viewer" && st.Token == "",
		"a bearer reader is reviewed by the token sign-in's reviewer: %d %+v", rec.Code, st)

	d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) { return nil, errors.New("bad config") }
	_, err = newDashboardIdentity(v, "0.0.0.0", cluster, homeEntries(cluster), d, nil)
	expect(t, err != nil && strings.Contains(err.Error(), "bad config"), "no client to review tokens with: %v", err)

	// Without token sign-in no client is built at startup: a kubeconfig that
	// cannot build one still serves the local dashboard.
	v.Set("dashboard.token-login", false)
	id, err = newDashboardIdentity(v, "127.0.0.1", cluster, homeEntries(cluster), d, nil)
	expect(t, err == nil && id.auth.Local(), "a local dashboard builds no review client: %v", err)
}

func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func TestTokenName(t *testing.T) {
	tok := func(claims string) string {
		return "h." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".s"
	}
	for _, c := range []struct{ token, want string }{
		{tok(`{"name":"Carol Diaz","email":"carol@example.com"}`), "Carol Diaz"},
		{tok(`{"email":"carol@example.com"}`), "carol@example.com"},
		{tok(`{"sub":"u-carol"}`), ""},
		{tok(`not json`), ""},
		{"h.!!!.s", ""},
		{"", ""},
	} {
		expect(t, tokenName(c.token) == c.want, "tokenName(%q) = %q, want %q", c.token, tokenName(c.token), c.want)
	}
	v := viper.New()
	v.Set("dashboard.oidc-issuer-url", "https://idp.example")
	v.Set("dashboard.oidc-client-id", "pacto-dashboard")
	v.Set("dashboard.oidc-redirect-url", "https://dash.example/auth/callback")
	id := identityFor(t, v, "0.0.0.0", nil)
	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Token: tok(`{"name":"Carol","email":"carol@x.io","sub":"u-carol","iss":"https://idp"}`), Method: "oidc", AuthTime: "1800000000",
			Person: authn.Person{User: "https://idp#carol", Groups: []string{"orders"}}}
	}
	o := &dashboard.Options{}
	id.options(o)
	st := o.Auth.State(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, st.Name == "Carol", "the session carries the token's name")
	expect(t, st.Email == "carol@x.io" && st.Subject == "u-carol" && st.Issuer == "https://idp", "the session carries the ID token's claims: %+v", st)
	expect(t, st.User == "https://idp#carol" && len(st.Groups) == 1 && st.Groups[0] == "orders" && st.Method == "oidc" && st.AuthTime == "1800000000",
		"the session names the person as the cluster does: %+v", st)
	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Token: tok(`{"sub":"system:serviceaccount:x:y","iss":"kubernetes"}`), Method: "token"}
	}
	st = o.Auth.State(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, st.Subject == "" && st.Issuer == "", "a pasted bearer token names no ID token subject: %+v", st)
}

func TestDashboardIdentityRefusesABadTrustConfig(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.delivery-trust", filepath.Join(t.TempDir(), "absent"))
	if _, err := newDashboardIdentity(v, "127.0.0.1", nil, homeEntries(nil), defaultDeps(), nil); err == nil || !strings.Contains(err.Error(), "trust config") {
		t.Fatalf("a missing trust config must fail at start: %v", err)
	}
}

func viewFleet(t *testing.T) *fleet.Query {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("k8s", "kubernetes", &fleet.Collection{
		Targets: []fleet.RawTarget{{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "web", Service: "web"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestDashboardIdentityView(t *testing.T) {
	v := viper.New()
	var o dashboard.Options
	identityFor(t, v, "127.0.0.1", nil).options(&o)
	expect(t, o.View == nil, "a local dashboard narrows nothing")

	v.Set("dashboard.oidc-issuer-url", "https://idp.example")
	v.Set("dashboard.oidc-client-id", "pacto-dashboard")
	v.Set("dashboard.oidc-redirect-url", "https://dash.example/auth/callback")
	id := identityFor(t, v, "0.0.0.0", nil)
	var asked []authn.Person
	id.viewer = authn.NewViewer(oneReview(func(_ context.Context, p authn.Person, ns string, _ authn.ResourceAttributes) (bool, error) {
		asked = append(asked, p)
		return false, nil
	}))

	o = dashboard.Options{}
	id.options(&o)
	q := viewFleet(t)

	id.state = func(context.Context) authn.State { return authn.State{} }
	r, err := o.View(context.Background(), q)
	expect(t, err == nil && len(r.SnapshotForSerialization().Services) == 0 && asked[0].User == authn.Anonymous.User,
		"a visitor who has not signed in is the anonymous user: %v %+v", err, asked)

	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Person: authn.Person{User: "https://idp.example#u1", Groups: []string{"g"}}}
	}
	asked = nil
	_, _ = o.View(context.Background(), q)
	expect(t, len(asked) > 0 && asked[0].User == "https://idp.example#u1", "a signed-in person is asked about as the cluster names them: %+v", asked)

	id.viewer = authn.NewViewer(oneReview(func(context.Context, authn.Person, string, authn.ResourceAttributes) (bool, error) {
		return false, errors.New("apiserver down")
	}))

	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Person: authn.Person{User: "x#y"}}
	}
	r, err = o.View(context.Background(), q)
	expect(t, err == nil && len(r.SnapshotForSerialization().Services) == 0 && r.SnapshotForSerialization().Completeness == fleet.CompletenessPartial,
		"a failed check hides the cluster and is partial: %v", err)
}

func TestClusterReview(t *testing.T) {
	if _, err := clusterReview(nil, nil, reviewCluster)(context.Background(), authn.Anonymous, "a", authn.PactoResource); !errors.Is(err, errNoClusterToAsk) {
		t.Errorf("no cluster: %v", err)
	}
	broken := errors.New("bad config")
	if _, err := clusterReview(&rest.Config{}, func(*rest.Config) (dynamic.Interface, error) { return nil, broken }, reviewCluster)(context.Background(), authn.Anonymous, "a", authn.PactoResource); !errors.Is(err, broken) {
		t.Errorf("no client: %v", err)
	}
	c := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	c.PrependReactor("create", "subjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		obj := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).DeepCopy()
		_ = unstructured.SetNestedField(obj.Object, true, "status", "allowed")
		return true, obj, nil
	})
	ok, err := clusterReview(&rest.Config{}, func(*rest.Config) (dynamic.Interface, error) { return c, nil }, reviewCluster)(context.Background(), authn.Anonymous, "a", authn.PactoResource)
	if err != nil || !ok {
		t.Errorf("review through the cluster: %v %v", ok, err)
	}
}

// A local dashboard names the kubeconfig user as the API server does, asked
// once; a failure is asked again after failureTTL.
func TestLocalDashboardNamesTheKubeconfigUser(t *testing.T) {
	id := identityFor(t, viper.New(), "127.0.0.1", &rest.Config{Host: "https://k"})
	id.state = func(context.Context) authn.State { return authn.State{SignedIn: true, CSRF: "c"} }
	base := time.Now()
	id.now = func() time.Time { return base }
	next := id.newClient
	id.newClient = func(*rest.Config) (dynamic.Interface, error) { return nil, errors.New("bad config") }
	var o dashboard.Options
	id.options(&o)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	expect(t, o.Auth.State(r).User == "", "a client that cannot be built names nobody")
	id.newClient = func(*rest.Config) (dynamic.Interface, error) {
		c := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
		c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("connection refused")
		})
		return c, nil
	}
	id.now = func() time.Time { return base.Add(failureTTL + time.Second) }
	expect(t, o.Auth.State(r).User == "", "a review that fails names nobody")
	id.newClient = next
	expect(t, o.Auth.State(r).User == "", "a failure is not asked again at once")
	id.now = func() time.Time { return base.Add(2 * (failureTTL + time.Second)) }
	st := o.Auth.State(r)
	expect(t, st.User == "alice" && st.Groups[0] == "team-payments" && st.AuthTime != "", "then the kubeconfig user: %+v", st)
	id.newClient = func(*rest.Config) (dynamic.Interface, error) { t.Fatal("asked again"); return nil, nil }
	expect(t, o.Auth.State(r).User == "alice", "the answer is kept")
	none := identityFor(t, viper.New(), "127.0.0.1", nil)
	none.state = id.state
	o = dashboard.Options{}
	none.options(&o)
	expect(t, o.Auth.State(r).User == "", "no cluster names nobody")
}

// The dashboard and the MCP server read one claim mapping from the same flags.
func TestClaimsFlags(t *testing.T) {
	cmd := newMCPCommand(app.NewService(nil, nil), "v", defaultDeps())
	for f, v := range map[string]string{"oidc-username-claim": "email", "oidc-groups-claim": "roles", "oidc-groups-prefix": "platform:", "oidc-username-prefix": "-"} {
		_ = cmd.Flags().Set(f, v)
	}
	tok := "h." + base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"https://idp","sub":"u","email":"carol@example.com","roles":["orders"]}`)) + ".s"
	p := claimsFlags(flagString(cmd)).Person(tok)
	expect(t, p.User == "carol@example.com" && len(p.Groups) == 1 && p.Groups[0] == "platform:orders", "the MCP server maps claims as its flags say: %+v", p)
	v := viper.New()
	v.Set("dashboard.oidc-username-claim", "email")
	expect(t, claimsFlags(func(n string) string { return v.GetString("dashboard." + n) }).Person(tok).User == "carol@example.com", "the dashboard reads the same names")
}

// operationAccessWorld is a shared dashboard over a fleet in shop and vault
// whose viewer lets everyone read shop only. The person's own client names
// them alice, with a uid and extra; the ServiceAccount's records every
// SubjectAccessReview and allows list operations everywhere.
func operationAccessWorld(t *testing.T) (*dashboardIdentity, func(context.Context) (*fleet.Query, error), *[]map[string]any) {
	t.Helper()
	v := viper.New()
	v.Set("dashboard.token-login", true)
	id := identityFor(t, v, "0.0.0.0", &rest.Config{Host: "https://k"})
	id.viewer = authn.NewViewer(oneReview(func(_ context.Context, _ authn.Person, ns string, _ authn.ResourceAttributes) (bool, error) {
		return ns == "shop", nil
	}))

	var mu sync.Mutex
	var sars []map[string]any
	sa := fakeDelivery()
	sa.PrependReactor("create", "subjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		o := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).DeepCopy()
		spec, _, _ := unstructured.NestedMap(o.Object, "spec")
		mu.Lock()
		sars = append(sars, spec)
		mu.Unlock()
		o.Object["status"] = map[string]any{"allowed": true}
		return true, o, nil
	})
	own := fakeDelivery()
	own.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{
			"username": "alice", "uid": "u-1", "groups": []any{"team-a"}, "extra": map[string]any{"k": []any{"v"}}}}}}, nil
	})
	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		if cfg.BearerToken != "" {
			return own, nil
		}
		return sa, nil
	}
	id.state = func(context.Context) authn.State { return authn.State{SignedIn: true, Token: "alice-token"} }
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("k8s", "kubernetes", &fleet.Collection{
		Targets: []fleet.RawTarget{
			{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "web", Service: "web"},
			{Scope: "vault", Kind: fleet.SourceKindKubernetes, Name: "billing", Service: "billing"},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	return id, func(context.Context) (*fleet.Query, error) { return q, nil }, &sars
}

func TestDashboardOperationAccessAsksListOperations(t *testing.T) {
	id, full, sars := operationAccessWorld(t)
	o := dashboard.Options{Fleet: full}
	id.options(&o)
	visible, err := visibleOf(o.OperationAccess(t.Context(), []string{"shop"}))
	expect(t, err == nil && visible("shop"), "shop: %v", err)
	expect(t, len(*sars) == 1, "one review: %+v", *sars)
	sar := (*sars)[0]
	attrs := sar["resourceAttributes"].(map[string]any)
	expect(t, attrs["verb"] == "list" && attrs["group"] == "delivery.pacto.trianalab.io" && attrs["resource"] == "operations" && attrs["namespace"] == "shop",
		"list operations in shop: %+v", attrs)
	expect(t, sar["user"] == "alice" && sar["uid"] == "u-1" && sar["extra"] != nil, "asked for the person as the API server names them: %+v", sar)
}

func TestDashboardOperationAccessOnlyWithViewer(t *testing.T) {
	var o dashboard.Options
	identityFor(t, viper.New(), "127.0.0.1", &rest.Config{Host: "https://k"}).options(&o)
	expect(t, o.OperationAccess == nil, "a local dashboard reviews nothing")
	v := viper.New()
	v.Set("dashboard.allow-anonymous", true)
	o = dashboard.Options{}
	identityFor(t, v, "0.0.0.0", nil).options(&o)
	expect(t, o.OperationAccess == nil, "an open dashboard reviews nothing: it hides every operation record")
}

func TestDashboardOperationAccessAnonymous(t *testing.T) {
	id, full, sars := operationAccessWorld(t)
	id.state = func(context.Context) authn.State { return authn.State{} }
	visible, err := visibleOf(id.operationAccess(full)(t.Context(), []string{"shop"}))
	expect(t, err == nil && visible("shop") && len(*sars) == 1, "err %v sars %+v", err, *sars)
	expect(t, (*sars)[0]["user"] == authn.Anonymous.User, "asked for the anonymous user: %+v", (*sars)[0])

	id.cluster = nil
	_, err = visibleOf(id.operationAccess(full)(t.Context(), []string{"shop"}))
	expect(t, errors.Is(err, errOperationReview), "no cluster to ask is a failed review: %v", err)
}

func TestDashboardOperationAccessReviewsOnlyFleetNamespaces(t *testing.T) {
	id, full, sars := operationAccessWorld(t)
	visible, err := visibleOf(id.operationAccess(full)(t.Context(), []string{"vault", "elsewhere", "shop"}))
	expect(t, err == nil && visible("shop") && !visible("vault") && !visible("elsewhere"), "err %v", err)
	expect(t, len(*sars) == 1 && (*sars)[0]["resourceAttributes"].(map[string]any)["namespace"] == "shop",
		"only the viewer's namespaces are reviewed: %+v", *sars)

	visible, err = visibleOf(id.operationAccess(nil)(t.Context(), []string{"shop"}))
	expect(t, err == nil && !visible("shop") && len(*sars) == 1, "no fleet, nothing reviewed: %v", err)

	broken := errors.New("no snapshot")
	_, err = visibleOf(id.operationAccess(func(context.Context) (*fleet.Query, error) { return nil, broken })(t.Context(), []string{"shop"}))
	expect(t, errors.Is(err, broken), "a fleet that cannot be read: %v", err)

	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		if cfg.BearerToken != "" {
			return nil, errors.New("bad token config")
		}
		return fakeDelivery(), nil
	}
	_, err = visibleOf(id.operationAccess(full)(t.Context(), []string{"shop"}))
	expect(t, errors.Is(err, errOperationReview), "a person whose client cannot be built: %v", err)
}

// A sign-in link session holds no token, so its subject is the identity the
// TokenReview named: no SelfSubjectReview is asked, and the SAR names the
// ServiceAccount with its uid, groups and extra.
func TestLinkSessionSubjectIsReviewedIdentity(t *testing.T) {
	id, full, sars := operationAccessWorld(t)
	ssrs := 0
	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		c := fakeDelivery()
		c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			ssrs++
			return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{"username": "system:anonymous"}}}}, nil
		})
		c.PrependReactor("create", "subjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
			o := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).DeepCopy()
			spec, _, _ := unstructured.NestedMap(o.Object, "spec")
			*sars = append(*sars, spec)
			o.Object["status"] = map[string]any{"allowed": true}
			return true, o, nil
		})
		return c, nil
	}
	viewer := authn.Person{User: "system:serviceaccount:pacto:pacto-viewer", Groups: []string{"system:serviceaccounts", "system:serviceaccounts:pacto"}}
	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Method: "token", Person: viewer, UID: "sa-1", Extra: map[string][]string{"authentication.kubernetes.io/pod-name": {"p"}}}
	}
	visible, err := visibleOf(id.operationAccess(full)(t.Context(), []string{"shop"}))
	expect(t, err == nil && visible("shop") && ssrs == 0, "no SelfSubjectReview for a link session: %v %d", err, ssrs)
	expect(t, len(*sars) == 1, "one review: %+v", *sars)
	sar := (*sars)[0]
	groups, _ := sar["groups"].([]any)
	expect(t, sar["user"] == viewer.User && sar["uid"] == "sa-1" && len(groups) == 2 && sar["extra"] != nil,
		"the SAR names the reviewed identity: %+v", sar)
	var o dashboard.Options
	id.options(&o)
	st := o.Auth.State(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, st.FleetOnly && st.User == viewer.User, "a link session reads the fleet only: %+v", st)
}

// A bearer token session still asks its own SelfSubjectReview, whose uid and
// extra reach the SAR, and it is no fleet-only session.
func TestBearerTokenSessionSubjectAsksSelfSubjectReview(t *testing.T) {
	id, full, sars := operationAccessWorld(t)
	next, asked := id.newClient, ""
	id.newClient = func(cfg *rest.Config) (dynamic.Interface, error) {
		if cfg.BearerToken != "" {
			asked = cfg.BearerToken
		}
		return next(cfg)
	}
	id.state = func(context.Context) authn.State {
		return authn.State{SignedIn: true, Method: "token", Token: "alice-token", Person: authn.Person{User: "alice"}}
	}
	visible, err := visibleOf(id.operationAccess(full)(t.Context(), []string{"shop"}))
	expect(t, err == nil && visible("shop") && asked == "alice-token", "the session's own token asks who it is: %v %q", err, asked)
	sar := (*sars)[0]
	expect(t, sar["user"] == "alice" && sar["uid"] == "u-1" && sar["extra"] != nil, "uid and extra from the token: %+v", sar)
	var o dashboard.Options
	id.options(&o)
	expect(t, !o.Auth.State(httptest.NewRequest(http.MethodGet, "/", nil)).FleetOnly, "a bearer session is not fleet-only")
}

// TestDashboardOwnerPolicy: the dashboard reads the owner policy it mounts,
// and with no mount reads none.
func TestDashboardOwnerPolicy(t *testing.T) {
	expect(t, dashboardOwnerPolicy("") == nil, "no mount reads no policy")
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"teams":{"payments":[{"issuer":"https://idp","subject":"^carol@x\\.io$"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, why := dashboardOwnerPolicy(path)(context.Background())
	expect(t, p != nil && why == "" && len(p.Teams["payments"]) == 1, "the mounted policy: %+v, %q", p, why)
}

// TestDashboardIdentityReadsProvisioningReports: with the operator-wired
// Evidence Server the dashboard's plans read the provisioning reports the
// promoter reads, so a wrap switching to managed plans alike; without one
// they read none.
func TestDashboardIdentityReadsProvisioningReports(t *testing.T) {
	if id := identityFor(t, viper.New(), "127.0.0.1", nil); id.provisioned != nil {
		t.Fatal("no Evidence Server, yet the dashboard reads provisioning reports")
	}
	srv := testutil.NewServer(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write([]byte(`{"schemaVersion":"pacto.dev/evidence-source/v6","health":{"status":"ready"},` +
			`"targets":[],"truncated":false}`))
	}))
	v := viper.New()
	v.Set("evidence-source-url", srv.URL)
	id := identityFor(t, v, "127.0.0.1", nil)
	if id.provisioned == nil {
		t.Fatal("the Evidence Server is wired, yet the dashboard reads no provisioning reports")
	}
	if raws, why := id.provisioned(t.Context()); raws != nil || why != "" {
		t.Fatalf("read %+v %q", raws, why)
	}
}
