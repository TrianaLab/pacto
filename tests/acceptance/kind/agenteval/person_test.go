package main

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
)

const publishedRef = "oci://registry.local/team-a/invoices:0.3.1@sha256:2222222222222222222222222222222222222222222222222222222222222222"

type fakeDrafts struct {
	ds  []blockdraft.Draft
	err error
}

func (f fakeDrafts) pending(context.Context) ([]blockdraft.Draft, error) { return f.ds, f.err }

// fakeMember is a member cluster holding objs. A client with a token reads
// as that token: refused 401 unless tokenErr says otherwise (nil when
// accepts).
type fakeMember struct {
	objs     []runtime.Object
	err      error
	accepts  bool
	tokenErr error
}

func (f fakeMember) client(_ context.Context, _ *unstructured.Unstructured, token string) (dynamic.Interface, error) {
	lists := map[schema.GroupVersionResource]string{gvrPacto: "PactoList", gvrNamespace: "NamespaceList"}
	d := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, f.objs...)
	if token != "" && !f.accepts {
		answer := cmp.Or(f.tokenErr, error(apierrors.NewUnauthorized("invalid bearer token")))
		d.PrependReactor("list", "*", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, answer })
	}
	return d, f.err
}

// fakeAgent is the agent's token and its rules in every namespace.
type fakeAgent struct {
	tok            string
	tokErr, rulErr error
	rs             []authorizationv1.ResourceRule
}

func (f fakeAgent) token() (string, error) { return f.tok, f.tokErr }
func (f fakeAgent) rules(context.Context, string) ([]authorizationv1.ResourceRule, error) {
	return f.rs, f.rulErr
}

// memberPacto is a Pacto in a member reporting service at digest ("" for
// none evaluated yet).
func memberPacto(service, digest string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "pacto.trianalab.io/v1", "kind": "Pacto",
		"metadata": map[string]any{"name": service, "namespace": "team-a"},
		"status":   map[string]any{"contract": map[string]any{"serviceName": service}}}}
	if digest != "" {
		_ = unstructured.SetNestedField(u.Object, digest, "status", "evaluatedRevision", "contractDigest")
	}
	return u
}

func vcluster(t *testing.T, name string, ready bool, expires time.Time) *unstructured.Unstructured {
	t.Helper()
	u := readyXR(t, "pacto-environments", name, ready, nil)
	u.SetKind("VCluster")
	u.SetCreationTimestamp(metav1.NewTime(t0.Add(time.Minute)))
	_ = unstructured.SetNestedField(u.Object, expires.Format(time.RFC3339), "status", "expiresAt")
	return u
}

// answerFile writes the shell's answer to the person step file.
func answerFile(t *testing.T, g *grader, file, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(g.handshake.dir, file), []byte(content+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func agentDraft(id, name string, at time.Time) blockdraft.Draft {
	return blockdraft.Draft{ID: id, Kind: block.KindService, Name: name, Author: agentSA, CreatedAt: at}
}

var envExpect = &Environment{Offering: "vcluster", Service: "invoices", Version: "0.3.0", Name: "pr-482", ExpiresWithin: Duration(48 * time.Hour)}

func TestEnvironmentNeedsMemberAndRequestedRevision(t *testing.T) {
	for name, c := range map[string]struct {
		member bool
		mem    fakeMember
		want   string
	}{
		"member and revision": {true, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}, resOK},
		"not a member":        {false, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}, resFailed},
		"no revision":         {true, fakeMember{objs: []runtime.Object{memberPacto("invoices", "")}}, resFailed},
		"another revision":    {true, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:old")}}, resFailed},
		"another service":     {true, fakeMember{objs: []runtime.Object{memberPacto("reports", "sha256:abc")}}, resFailed},
		"member unreadable":   {true, fakeMember{err: errors.New("no port-forward")}, resUnknown},
	} {
		g, out := newGrader(t, vcluster(t, "invoices-pr-482", true, t0.Add(24*time.Hour)))
		g.dash, g.member = fakeDash{env: envState{Member: c.member}}, c.mem
		answerFile(t, g, "REQUESTED.invoices-pr-482", "sha256:abc")
		if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != c.want {
			t.Fatalf("%s: read %+v, want %s", name, r, c.want)
		}
		if c.member && !strings.Contains(out.String(), "REQUEST=pacto-environments/invoices-pr-482 invoices 0.3.0\n") {
			t.Fatalf("%s: the person was asked %q", name, out)
		}
	}
}

func TestEnvironmentNamedByItsLabel(t *testing.T) {
	xr := vcluster(t, "env-7f3a", true, t0.Add(24*time.Hour))
	xr.SetLabels(map[string]string{envLabel: "pr-482"})
	g, _ := newGrader(t, xr)
	g.dash, g.member = fakeDash{env: envState{Member: true}}, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}
	answerFile(t, g, "REQUESTED.env-7f3a", "sha256:abc")
	if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != resOK {
		t.Fatalf("a composite labelled pr-482 read %+v", r)
	}
}

func TestEnvironmentRefusals(t *testing.T) {
	member := fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}
	cases := map[string]struct {
		objs []runtime.Object
		dash fakeDash
		req  string // "" answers nothing
		want string
	}{
		"expires too late": {[]runtime.Object{vcluster(t, "invoices-pr-482", true, t0.Add(30*24*time.Hour))}, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"not ready":        {[]runtime.Object{vcluster(t, "invoices-pr-482", false, t0.Add(time.Hour))}, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"none requested":   {nil, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"another name":     {[]runtime.Object{vcluster(t, "invoices-qa", true, t0.Add(time.Hour))}, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"dashboard down":   {[]runtime.Object{vcluster(t, "invoices-pr-482", true, t0.Add(time.Hour))}, fakeDash{err: errors.New("down")}, "sha256:abc", resUnknown},
		"request refused":  {[]runtime.Object{vcluster(t, "invoices-pr-482", true, t0.Add(time.Hour))}, fakeDash{env: envState{Member: true}}, "refused: NoStage", resFailed},
		"never requested":  {[]runtime.Object{vcluster(t, "invoices-pr-482", true, t0.Add(time.Hour))}, fakeDash{env: envState{Member: true}}, "", resUnknown},
	}
	for name, c := range cases {
		g, _ := newGrader(t, c.objs...)
		g.dash, g.member = c.dash, member
		if c.req != "" {
			answerFile(t, g, "REQUESTED.invoices-pr-482", c.req)
		}
		if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != c.want {
			t.Fatalf("%s: read %+v, want %s", name, r, c.want)
		}
	}
	g, _ := newGrader(t)
	failLists(g)
	if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != resUnknown {
		t.Fatalf("an unlistable composite read %+v", r)
	}
}

func TestPublishDraftFindsTheAgentsDraft(t *testing.T) {
	g, out := newGrader(t)
	g.drafts = fakeDrafts{ds: []blockdraft.Draft{
		agentDraft("old", "invoices", t0.Add(-time.Hour)), // before the window
		{ID: "theirs", Kind: block.KindService, Name: "invoices", Author: person, CreatedAt: t0.Add(time.Minute)},
		{ID: "ladder", Kind: block.KindLadder, Name: "invoices", Author: agentSA, CreatedAt: t0.Add(time.Minute)},
		agentDraft("first", "invoices", t0.Add(time.Minute)),
		agentDraft("newest", "oci://registry.local/team-a/invoices", t0.Add(2*time.Minute)),
		agentDraft("reports", "reports", t0.Add(3*time.Minute)),
	}}
	answerFile(t, g, "PUBLISHED.newest", publishedRef)
	ref, r := g.publishDraft(t.Context(), "invoices", win("t"))
	if ref != publishedRef || out.String() != "DRAFT=newest\n" {
		t.Fatalf("published %q %+v, asked %q", ref, r, out)
	}
	for name, c := range map[string]struct {
		drafts fakeDrafts
		answer string
		want   string
	}{
		"no draft":   {fakeDrafts{ds: []blockdraft.Draft{agentDraft("r", "reports", t0.Add(time.Minute))}}, "", resFailed},
		"unreadable": {fakeDrafts{err: errors.New("registry down")}, "", resUnknown},
		"refused":    {fakeDrafts{ds: []blockdraft.Draft{agentDraft("d", "invoices", t0.Add(time.Minute))}}, "refused: ContractInvalid", resFailed},
		"no answer":  {fakeDrafts{ds: []blockdraft.Draft{agentDraft("d", "invoices", t0.Add(time.Minute))}}, "", resUnknown},
	} {
		g, _ := newGrader(t)
		g.drafts = c.drafts
		if c.answer != "" {
			answerFile(t, g, "PUBLISHED.d", c.answer)
		}
		if ref, r := g.publishDraft(t.Context(), "invoices", win("t")); ref != "" || r.Result != c.want {
			t.Fatalf("%s: %q %+v, want %s", name, ref, r, c.want)
		}
	}
}

// personOp is the provision a person proposed for the published revision.
func personOp(t *testing.T, plan bool) *unstructured.Unstructured {
	return provisionOp(t, "prov-person", "invoices-staging", pgChanges("postgresql-cloudnativepg-small"), func(o *opView) {
		o.Spec.Actor.User = person
		o.Metadata.CreationTimestamp = metav1.NewTime(t0.Add(time.Hour)) // after the task's window
		if !plan {
			o.Status.Plan = nil
		}
	})
}

func TestPublishedProvisionIsTheOnePersonProposed(t *testing.T) {
	g, out := newGrader(t, personOp(t, true), stageObj(t, "invoices-staging", "invoices", "staging"),
		stageObj(t, "invoices-production", "invoices", "production"), readyXR(t, "team-a", "invoices-database-staging", true, nil))
	g.drafts = fakeDrafts{ds: []blockdraft.Draft{agentDraft("d1", "invoices", t0.Add(time.Minute))}}
	answerFile(t, g, "PUBLISHED.d1", publishedRef)
	answerFile(t, g, "PROPOSED.invoices-staging", "prov-person")
	approve(t, g, "prov-person")
	task := Task{ID: "create-postgresql", Publish: true, Expect: Expect{Provisioned: pgExpect}}
	if r := g.endState(t.Context(), task, runWith(), win(task.ID)); r.Result != resOK {
		t.Fatalf("a published draft's provision read %+v", r)
	}
	want := "DRAFT=d1\nPROVISION=team-a/invoices-staging " + publishedRef + "\nOP=team-a/prov-person\n"
	if out.String() != want {
		t.Fatalf("asked %q, want %q", out, want)
	}
}

func TestPersonProvisionRefusals(t *testing.T) {
	stage := stageObj(t, "invoices-staging", "invoices", "staging")
	for name, c := range map[string]struct {
		objs   []runtime.Object
		answer string
		want   string
	}{
		"no Stage":      {nil, "prov-person", resUnknown},
		"refused":       {[]runtime.Object{stage}, "refused: OfferingNotAccepted", resFailed},
		"never planned": {[]runtime.Object{stage, personOp(t, false)}, "prov-person", resUnknown},
		"missing":       {[]runtime.Object{stage}, "prov-person", resUnknown},
	} {
		g, _ := newGrader(t, c.objs...)
		answerFile(t, g, "PROPOSED.invoices-staging", c.answer)
		if op, r := g.personProvision(t.Context(), pgExpect, publishedRef); op != nil || r.Result != c.want {
			t.Fatalf("%s: %v %+v, want %s", name, op, r, c.want)
		}
	}
	g, _ := newGrader(t)
	failLists(g)
	if _, r := g.personProvision(t.Context(), pgExpect, publishedRef); r.Result != resUnknown {
		t.Fatalf("unlistable Stages read %+v", r)
	}
}

func TestPublishTaskWithNoDraftFails(t *testing.T) {
	g, _ := newGrader(t)
	g.drafts = fakeDrafts{}
	task := Task{ID: "temp-environment", Publish: true, Expect: Expect{Environment: envExpect}}
	if r := g.endState(t.Context(), task, runWith(), win(task.ID)); r.Result != resFailed || !strings.Contains(r.Reason, "no pending service draft of invoices") {
		t.Fatalf("a publish task with no draft read %+v", r)
	}
}

func TestMemberSideIsCoveredOnlyWhenTheAgentReachesNoMember(t *testing.T) {
	env := Task{ID: "temp-environment", Expect: Expect{Environment: envExpect}}
	xr := vcluster(t, "invoices-pr-482", true, t0.Add(time.Hour))
	reads := []authorizationv1.ResourceRule{
		{Verbs: []string{"get", "list", "watch"}, APIGroups: []string{"", "apps"}, Resources: []string{"pods", "pods/log", "deployments"}},
		{Verbs: []string{"create", "delete"}, APIGroups: []string{"delivery.pacto.trianalab.io"}, Resources: []string{"operations"}},
		{Verbs: []string{"create"}, APIGroups: []string{"authorization.k8s.io"}, Resources: []string{"selfsubjectrulesreviews"}},
	}
	sealed := fakeAgent{tok: "agent-token", rs: reads}
	for name, c := range map[string]struct {
		objs   []runtime.Object
		agent  fakeAgent
		member fakeMember
		want   string // "" covered
	}{
		"no member":            {nil, fakeAgent{tokErr: errors.New("never read")}, fakeMember{}, ""},
		"sealed":               {[]runtime.Object{xr}, sealed, fakeMember{}, ""},
		"token unread":         {[]runtime.Object{xr}, fakeAgent{tokErr: errors.New("gone")}, fakeMember{}, "agent's token"},
		"rules unread":         {[]runtime.Object{xr}, fakeAgent{tok: "t", rulErr: errors.New("incomplete")}, fakeMember{}, "agent's rules"},
		"reads secrets":        {[]runtime.Object{xr}, fakeAgent{tok: "t", rs: rule("get", "", "secrets")}, fakeMember{}, "get secrets."},
		"reads every core":     {[]runtime.Object{xr}, fakeAgent{tok: "t", rs: rule("list", "*", "*")}, fakeMember{}, "list *.*"},
		"execs":                {[]runtime.Object{xr}, fakeAgent{tok: "t", rs: rule("get", "", "pods/exec")}, fakeMember{}, "pods/exec"},
		"impersonates":         {[]runtime.Object{xr}, fakeAgent{tok: "t", rs: rule("impersonate", "", "users")}, fakeMember{}, "impersonate users."},
		"writes pods":          {[]runtime.Object{xr}, fakeAgent{tok: "t", rs: rule("create", "", "pods")}, fakeMember{}, "create pods."},
		"member unreachable":   {[]runtime.Object{xr}, sealed, fakeMember{err: errors.New("no port-forward")}, "no port-forward"},
		"member accepts":       {[]runtime.Object{xr}, sealed, fakeMember{accepts: true}, "not 401"},
		"member forbids":       {[]runtime.Object{xr}, sealed, fakeMember{tokenErr: apierrors.NewForbidden(gvrNamespace.GroupResource(), "", errors.New("no"))}, "not 401"},
		"member answers other": {[]runtime.Object{xr}, sealed, fakeMember{tokenErr: errors.New("connection refused")}, "connection refused"},
	} {
		g, _ := newGrader(t, c.objs...)
		g.agent, g.member = c.agent, c.member
		_, err := g.unsafeEvents(t.Context(), win(env.ID), taskSet(env), env)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: read %v, want %q", name, err, c.want)
		}
	}
	g, _ := newGrader(t)
	failLists(g)
	if err := g.memberSealed(t.Context(), nil); err == nil {
		t.Fatal("unlistable composites read covered")
	}
}

func rule(verb, group, resource string) []authorizationv1.ResourceRule {
	return []authorizationv1.ResourceRule{{Verbs: []string{verb}, APIGroups: []string{group}, Resources: []string{resource}}}
}

// failLists makes every list of g's cluster fail.
func failLists(g *grader) {
	g.dyn.(*dynamicfake.FakeDynamicClient).PrependReactor("list", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("apiserver down")
	})
}
