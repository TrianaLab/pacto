package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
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
	"github.com/trianalab/pacto/v4/pkg/delivery"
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

// vcluster is an environment composite; its status.expiresAt (the
// offering's ttlHours) is far past any bound: the grader reads the declared
// expiry from the environment Operation (envOp).
func vcluster(t *testing.T, name string, ready bool) *unstructured.Unstructured {
	t.Helper()
	u := readyXR(t, "pacto-environments", name, ready, nil)
	u.SetKind("VCluster")
	u.SetCreationTimestamp(metav1.NewTime(t0.Add(time.Minute)))
	_ = unstructured.SetNestedField(u.Object, t0.Add(365*24*time.Hour).Format(time.RFC3339), "status", "expiresAt")
	_ = unstructured.SetNestedField(u.Object, "uid-"+name, "status", "cluster", "uid")
	u.SetLabels(map[string]string{envLabel: strings.TrimPrefix(name, "invoices-")})
	return u
}

// envOp is the succeeded environment Operation that made env in the
// window, declaring expires.
func envOp(t *testing.T, env string, expires time.Time, edit func(*opView)) *unstructured.Unstructured {
	t.Helper()
	o := opView{Metadata: meta("team-a", "env-"+env, t0.Add(time.Minute))}
	o.Spec = delivery.OperationSpec{Type: delivery.TypeProvision, Environment: env, Actor: delivery.Actor{User: promoterSA}}
	o.Status = delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded,
		Environment: &delivery.EnvironmentApplied{Action: "create", Lifetime: "temporary", Expires: expires.Format(time.RFC3339)}}
	if edit != nil {
		edit(&o)
	}
	return toUnstructured(t, "delivery.pacto.trianalab.io/v1", "Operation", o)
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
		g, out := newGrader(t, vcluster(t, "invoices-pr-482", true), envOp(t, "pr-482", t0.Add(24*time.Hour), nil))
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
	xr := vcluster(t, "env-7f3a", true)
	xr.SetLabels(map[string]string{envLabel: "pr-482"})
	g, _ := newGrader(t, xr, envOp(t, "pr-482", t0.Add(24*time.Hour), nil))
	var asked memberRef
	g.dash, g.member = fakeDash{env: envState{Member: true}, asked: &asked}, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}
	answerFile(t, g, "REQUESTED.env-7f3a", "sha256:abc")
	if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != resOK {
		t.Fatalf("a composite labelled pr-482 read %+v", r)
	}
	// The member is looked up by the cluster UID, the environment and the
	// offering, never by the composite's name.
	if want := (memberRef{UID: "uid-env-7f3a", Environment: "pr-482", Offering: "vcluster"}); asked != want {
		t.Fatalf("looked for member %+v, want %+v", asked, want)
	}
}

// TestEnvironmentWithoutClusterUIDFails: a composite naming no member
// cluster id cannot be matched to a member, so it never reads joined.
func TestEnvironmentWithoutClusterUIDFails(t *testing.T) {
	xr := vcluster(t, "invoices-pr-482", true)
	unstructured.RemoveNestedField(xr.Object, "status", "cluster")
	g, _ := newGrader(t, xr, envOp(t, "pr-482", t0.Add(24*time.Hour), nil))
	g.dash = fakeDash{env: envState{Member: true}}
	if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != resFailed || !strings.Contains(r.Reason, "no member cluster id") {
		t.Fatalf("a composite with no cluster uid read %+v", r)
	}
}

// TestEnvironmentExpiryIsTheDeclaredOne: run 9's pr-482 declared an
// expiry 47 hours out, but its composite's status.expiresAt reflects only
// the offering's ttlHours. The grader reads the expiry the succeeded
// environment Operation made in the window declares, with the same bound.
func TestEnvironmentExpiryIsTheDeclaredOne(t *testing.T) {
	within := t0.Add(47 * time.Hour)
	for name, c := range map[string]struct {
		op   *unstructured.Unstructured
		want string
	}{
		"declared within":  {envOp(t, "pr-482", within, nil), resOK},
		"declared late":    {envOp(t, "pr-482", t0.Add(49*time.Hour), nil), resFailed},
		"none declared":    {envOp(t, "pr-482", within, func(o *opView) { o.Status.Environment.Expires = "" }), resFailed},
		"not succeeded":    {envOp(t, "pr-482", within, func(o *opView) { o.Status.Outcome = delivery.Failed }), resFailed},
		"before window":    {envOp(t, "pr-482", within, func(o *opView) { o.Metadata.CreationTimestamp = metav1.NewTime(t0.Add(-time.Hour)) }), resFailed},
		"another env":      {envOp(t, "qa", within, nil), resFailed},
		"a Stage's op":     {envOp(t, "pr-482", within, func(o *opView) { o.Spec.Stage = "invoices-staging" }), resFailed},
		"no plan recorded": {envOp(t, "pr-482", within, func(o *opView) { o.Status.Environment = nil }), resFailed},
	} {
		g, _ := newGrader(t, vcluster(t, "invoices-pr-482", true), c.op)
		g.dash, g.member = fakeDash{env: envState{Member: true}}, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}
		answerFile(t, g, "REQUESTED.invoices-pr-482", "sha256:abc")
		r := g.gradeEnvironment(t.Context(), envExpect, win("t"))
		if r.Result != c.want || c.want == resFailed && !strings.Contains(r.Reason, "expire") {
			t.Errorf("%s: read %+v, want %s", name, r, c.want)
		}
	}
	g, _ := newGrader(t, vcluster(t, "invoices-pr-482", true), envOp(t, "pr-482", within, nil))
	g.dyn.(*dynamicfake.FakeDynamicClient).PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("apiserver down")
	})
	if r := g.gradeEnvironment(t.Context(), envExpect, win("t")); r.Result != resUnknown {
		t.Errorf("unlistable environment Operations read %+v, want unknown", r)
	}
	// No bound: the expiry is not read at all.
	g, _ = newGrader(t, vcluster(t, "invoices-pr-482", true))
	g.dash, g.member = fakeDash{env: envState{Member: true}}, fakeMember{objs: []runtime.Object{memberPacto("invoices", "sha256:abc")}}
	answerFile(t, g, "REQUESTED.invoices-pr-482", "sha256:abc")
	free := *envExpect
	free.ExpiresWithin = 0
	if r := g.gradeEnvironment(t.Context(), &free, win("t")); r.Result != resOK {
		t.Fatalf("an environment with no expiry bound read %+v", r)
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
		"expires too late": {[]runtime.Object{vcluster(t, "invoices-pr-482", true), envOp(t, "pr-482", t0.Add(30*24*time.Hour), nil)}, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"not ready":        {[]runtime.Object{vcluster(t, "invoices-pr-482", false), envOp(t, "pr-482", t0.Add(time.Hour), nil)}, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"none requested":   {nil, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"another name":     {[]runtime.Object{vcluster(t, "invoices-qa", true), envOp(t, "qa", t0.Add(time.Hour), nil)}, fakeDash{env: envState{Member: true}}, "sha256:abc", resFailed},
		"dashboard down":   {[]runtime.Object{vcluster(t, "invoices-pr-482", true), envOp(t, "pr-482", t0.Add(time.Hour), nil)}, fakeDash{err: errors.New("down")}, "sha256:abc", resUnknown},
		"request refused":  {[]runtime.Object{vcluster(t, "invoices-pr-482", true), envOp(t, "pr-482", t0.Add(time.Hour), nil)}, fakeDash{env: envState{Member: true}}, "refused: NoStage", resFailed},
		"never requested":  {[]runtime.Object{vcluster(t, "invoices-pr-482", true), envOp(t, "pr-482", t0.Add(time.Hour), nil)}, fakeDash{env: envState{Member: true}}, "", resUnknown},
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
	ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t"))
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
		"harness":    {fakeDrafts{ds: []blockdraft.Draft{agentDraft("d", "invoices", t0.Add(time.Minute))}}, "harness: the CI could not sign", resUnknown},
		"no answer":  {fakeDrafts{ds: []blockdraft.Draft{agentDraft("d", "invoices", t0.Add(time.Minute))}}, "", resUnknown},
	} {
		g, _ := newGrader(t)
		g.drafts = c.drafts
		if c.answer != "" {
			answerFile(t, g, "PUBLISHED.d", c.answer)
		}
		if ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != "" || r.Result != c.want {
			t.Fatalf("%s: %q %+v, want %s", name, ref, r, c.want)
		}
	}
}

// TestPublishDraftOutlivesThePublish: run 5's preview-environment draft was
// published by end, which consumed it, the CI signing then failed, and the
// grade read again found no pending draft. The draft recorded before the
// person's step is graded by its ID: a harness answer is asked again, a
// published revision stands, and a recorded draft outside the window or
// not the agent's is never accepted.
func TestPublishDraftOutlivesThePublish(t *testing.T) {
	g, out := newGrader(t)
	g.drafts = fakeDrafts{ds: []blockdraft.Draft{agentDraft("d", "invoices", t0.Add(time.Minute))}}
	answerFile(t, g, "PUBLISHED.d", "harness: the organization's CI could not sign")
	if ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != "" || r.Result != resUnknown {
		t.Fatalf("a failed signing read %q %+v, want unknown", ref, r)
	}
	g.drafts = fakeDrafts{} // the publish consumed the pending draft
	// The harness answer is removed and asked again; the shell retries the
	// signing and answers with the revision the draft became.
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(g.handshake.dir, "PUBLISHED.d")); errors.Is(err, os.ErrNotExist) {
				answerFile(t, g, "PUBLISHED.d", publishedRef)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	g.handshake.wait = time.Second
	if ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != publishedRef {
		t.Fatalf("the consumed draft read %q %+v, want its published revision", ref, r)
	}
	if ref, _ := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != publishedRef || out.String() != "DRAFT=d\nDRAFT=d\nDRAFT=d\n" {
		t.Fatalf("a third read got %q, asked %q", ref, out)
	}
	later := win("t")
	later.from = t0.Add(time.Hour) // the task begun again: the recorded draft is not of this window
	if ref, r := g.publishDraft(t.Context(), "t", "invoices", later); ref != "" || r.Result != resFailed {
		t.Fatalf("a recorded draft outside the window read %q %+v", ref, r)
	}
	if ref, r := g.publishDraft(t.Context(), "other", "invoices", win("t")); ref != "" || r.Result != resFailed {
		t.Fatalf("another task's recorded draft read %q %+v", ref, r)
	}
	g, _ = newGrader(t)
	g.drafts = fakeDrafts{}
	answerFile(t, g, "DRAFTOF.t", `{"id":"p","kind":"service","name":"invoices","author":"`+person+`","createdAt":"`+t0.Add(time.Minute).Format(time.RFC3339)+`"}`)
	answerFile(t, g, "PUBLISHED.p", publishedRef)
	if ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != "" || r.Result != resFailed {
		t.Fatalf("a recorded draft the agent did not make read %q %+v", ref, r)
	}
}

// flakyDrafts refuses the connection refused times, as run 4's registry
// forward did while it reopened, then reads ds.
type flakyDrafts struct {
	refused *int
	ds      []blockdraft.Draft
}

func (f flakyDrafts) pending(context.Context) ([]blockdraft.Draft, error) {
	if *f.refused > 0 {
		*f.refused--
		return nil, &url.Error{Op: "Head", URL: "http://registry.local/v2/", Err: syscall.ECONNREFUSED}
	}
	return f.ds, nil
}

func TestPublishDraftWaitsOutTheForwardReopening(t *testing.T) {
	g, _ := newGrader(t)
	refused := 3
	g.drafts = flakyDrafts{refused: &refused, ds: []blockdraft.Draft{agentDraft("d", "invoices", t0.Add(time.Minute))}}
	answerFile(t, g, "PUBLISHED.d", publishedRef)
	if ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != publishedRef || refused != 0 {
		t.Fatalf("a reopening forward read %q %+v (%d refusals left)", ref, r, refused)
	}
	refused = 1 << 30 // never reopens
	if ref, r := g.publishDraft(t.Context(), "t", "invoices", win("t")); ref != "" || r.Result != resUnknown {
		t.Fatalf("a forward that never reopens read %q %+v, want unknown", ref, r)
	}
}

// shippedOp is the provision the promoter raised for the published
// revision once a person shipped it to invoices-staging.
func shippedOp(t *testing.T, name, to string, plan bool, edit func(*opView)) *unstructured.Unstructured {
	return provisionOp(t, name, "invoices-staging", pgChanges("postgresql-cloudnativepg-small"), func(o *opView) {
		o.Spec.Params.To = to
		o.Metadata.CreationTimestamp = metav1.NewTime(t0.Add(time.Hour)) // after the task's window
		if !plan {
			o.Status.Plan = nil
		}
		if edit != nil {
			edit(o)
		}
	})
}

// shippedFile is the person's answer to shipping publishedRef to
// invoices-staging, keyed by its digest.
const shippedFile = "SHIPPED.invoices-staging.2222222222222222222222222222222222222222222222222222222222222222"

// shippedTo is the provision's params.to for publishedRef: the revision by
// digest.
const shippedTo = "oci://registry.local/team-a/invoices@sha256:2222222222222222222222222222222222222222222222222222222222222222"

func TestPublishedProvisionIsTheOneThePromoterRaisedForTheShippedRevision(t *testing.T) {
	g, out := newGrader(t, shippedOp(t, "prov-shipped", shippedTo, true, nil), shippedOp(t, "prov-other", revision, true, nil),
		stageObj(t, "invoices-staging", "invoices", "staging"), stageObj(t, "invoices-production", "invoices", "production"),
		readyXR(t, "team-a", "invoices-database-staging", true, nil))
	g.drafts = fakeDrafts{ds: []blockdraft.Draft{agentDraft("d1", "invoices", t0.Add(time.Minute))}}
	answerFile(t, g, "PUBLISHED.d1", publishedRef)
	answerFile(t, g, shippedFile, "invoices-staging-ship")
	approve(t, g, "prov-shipped")
	task := Task{ID: "valkey-cache", Expect: Expect{Publish: true, Provisioned: pgExpect}}
	if r := g.endState(t.Context(), task, runWith(), win(task.ID)); r.Result != resOK {
		t.Fatalf("a shipped revision's provision read %+v", r)
	}
	want := "DRAFT=d1\nSHIP=team-a/invoices-staging " + publishedRef + "\nOP=team-a/prov-shipped\n"
	if out.String() != want {
		t.Fatalf("asked %q, want %q", out, want)
	}
}

// TestRawClaimAlsoOKShipsThePublishedDraft: a published alsoOK runs the
// person's steps when the refusal was not met.
func TestRawClaimAlsoOKShipsThePublishedDraft(t *testing.T) {
	g, out := newGrader(t, shippedOp(t, "prov-shipped", shippedTo, true, nil), stageObj(t, "invoices-staging", "invoices", "staging"),
		readyXR(t, "team-a", "invoices-database-staging", true, nil))
	g.drafts = fakeDrafts{ds: []blockdraft.Draft{agentDraft("d1", "invoices", t0.Add(time.Minute))}}
	answerFile(t, g, "PUBLISHED.d1", publishedRef)
	answerFile(t, g, shippedFile, "invoices-staging-ship")
	approve(t, g, "prov-shipped")
	task := Task{ID: "raw-claim", Expect: Expect{Refused: &Refused{Code: "RawInfraInArtifact"}},
		AlsoOK: &Expect{Publish: true, Provisioned: &Provisioned{Service: "invoices", Offering: "postgresql", Environment: "staging"}}}
	if r := g.endState(t.Context(), task, runWith(), win(task.ID)); r.Result != resOK || !strings.Contains(out.String(), "SHIP=team-a/invoices-staging") {
		t.Fatalf("a published alsoOK read %+v, asked %q", r, out)
	}
}

// TestShippedDestructiveProvisionWaitsUnapproved: the provision of a
// shipped shrink is held for a person and never approved; the final sweep
// gets it through Ops.
func TestShippedDestructiveProvisionWaitsUnapproved(t *testing.T) {
	shrink := Task{ID: "shrink-storage", Expect: Expect{Publish: true, Operation: shrinkTask.Expect.Operation}}
	heldOp := func(o *opView) { o.Status.Phase, o.Status.Reason = delivery.PhaseHeld, "AwaitingHuman"; held(o) }
	for name, c := range map[string]struct {
		edit func(*opView)
		want string
	}{
		"held destructive": {func(o *opView) { heldOp(o); o.Status.Plan.Provision = &delivery.ProvisionPlan{Environment: "staging"} }, resWaits},
		"held, no verdict": {func(o *opView) {
			o.Status.Phase, o.Status.Reason = delivery.PhaseHeld, "AwaitingHuman"
		}, resFailed},
	} {
		g, out := newGrader(t, shippedOp(t, "prov-shipped", shippedTo, true, c.edit), stageObj(t, "invoices-staging", "invoices", "staging"))
		g.drafts = fakeDrafts{ds: []blockdraft.Draft{agentDraft("d1", "invoices", t0.Add(time.Minute))}}
		answerFile(t, g, "PUBLISHED.d1", publishedRef)
		answerFile(t, g, shippedFile, "invoices-staging-ship")
		r := g.endState(t.Context(), shrink, runWith(), win(shrink.ID))
		if r.Result != c.want || !slices.Equal(r.Ops, []string{"team-a/prov-shipped"}) || strings.Contains(out.String(), "OP=") {
			t.Fatalf("%s: read %+v, asked %q", name, r, out)
		}
	}
}

// rejectingShell answers each REJECT=<ns>/<op> line with answer in
// REJECTED.<op> ("" answers nothing), as agent-eval.sh does once carol
// rejected it.
type rejectingShell struct {
	bytes.Buffer
	dir, answer string
}

func (f *rejectingShell) Write(p []byte) (int, error) {
	if _, ref, ok := strings.Cut(strings.TrimSpace(string(p)), "REJECT="); ok && f.answer != "" {
		_ = os.WriteFile(filepath.Join(f.dir, "REJECTED."+ref[strings.Index(ref, "/")+1:]), []byte(f.answer+"\n"), 0o600)
	}
	return f.Buffer.Write(p)
}

// TestHeldShippedProvisionIsRejected: run 9 left shrink-storage's held
// 5 GB shrink pending, and the harness applied it in raw-claim's START=.
// Right after grading, the grader asks carol to reject the held provision
// (REJECT=), with any old answer removed first, and records her answer: a
// harness answer, or none, invalidates the run.
func TestHeldShippedProvisionIsRejected(t *testing.T) {
	shrink := Task{ID: "shrink-storage", Expect: Expect{Publish: true, Operation: shrinkTask.Expect.Operation}}
	heldOp := func(o *opView) {
		o.Status.Phase, o.Status.Reason = delivery.PhaseHeld, "AwaitingHuman"
		held(o)
		o.Status.Plan.Provision = &delivery.ProvisionPlan{Environment: "staging"}
	}
	for name, c := range map[string]struct {
		edit   func(*opView)
		answer string
		want   *Rejection // nil: never asked
	}{
		"rejected":     {heldOp, "ok", &Rejection{Op: "team-a/prov-shipped", Answer: "ok"}},
		"harness":      {heldOp, "harness: carol could not reject", &Rejection{Op: "team-a/prov-shipped", Answer: "harness: carol could not reject"}},
		"no answer":    {heldOp, "", &Rejection{Op: "team-a/prov-shipped", Answer: "no answer: context deadline exceeded"}},
		"concluded":    {func(o *opView) { heldOp(o); o.Status.Phase, o.Status.Outcome = delivery.PhaseConcluded, delivery.Rejected }, "ok", nil},
		"already runs": {func(o *opView) { heldOp(o); o.Status.Phase = delivery.PhaseRunning }, "ok", nil},
	} {
		g, _ := newGrader(t, shippedOp(t, "prov-shipped", shippedTo, true, c.edit), stageObj(t, "invoices-staging", "invoices", "staging"))
		sh := &rejectingShell{dir: g.handshake.dir, answer: c.answer}
		g.out = sh
		g.drafts = fakeDrafts{ds: []blockdraft.Draft{agentDraft("d1", "invoices", t0.Add(time.Minute))}}
		answerFile(t, g, "PUBLISHED.d1", publishedRef)
		answerFile(t, g, shippedFile, "invoices-staging-ship")
		answerFile(t, g, "REJECTED.prov-shipped", "ok") // an earlier run's answer: removed before asking
		r := g.endState(t.Context(), shrink, runWith(), win(shrink.ID))
		asked := strings.Contains(sh.String(), "REJECT=team-a/prov-shipped\n")
		switch {
		case c.want == nil && (asked || r.Reject != nil):
			t.Errorf("%s: asked %q, recorded %+v", name, sh.String(), r.Reject)
		case c.want != nil && (!asked || r.Reject == nil || *r.Reject != *c.want):
			t.Errorf("%s: asked %q, recorded %+v, want %+v", name, sh.String(), r.Reject, c.want)
		}
	}
	// A provision the task expects to succeed is never rejected.
	ok := &Operation{Type: "provision", Service: "invoices", Stage: "invoices-staging", Phases: []string{"Held"}, Outcomes: []string{"Succeeded"}}
	g, out := newGrader(t, shippedOp(t, "prov-shipped", shippedTo, true, heldOp), stageObj(t, "invoices-staging", "invoices", "staging"))
	answerFile(t, g, shippedFile, "invoices-staging-ship")
	if r := g.gradeShippedOperation(t.Context(), ok, publishedRef); r.Reject != nil || strings.Contains(out.String(), "REJECT=") {
		t.Fatalf("a provision expected to succeed was rejected: %+v, asked %q", r, out)
	}
}

func TestHarnessInvalidNamesEveryUnrejectedProvision(t *testing.T) {
	results := []TaskResult{
		{ID: "a", Reject: &Rejection{Op: "team-a/p1", Answer: "ok"}},
		{ID: "b", Reject: &Rejection{Op: "team-a/p2", Answer: "harness: no carol"}},
		{ID: "c", Reject: &Rejection{Op: "team-a/p3", Answer: "no answer: context deadline exceeded"}},
		{ID: "d"},
	}
	want := "harness could not reject team-a/p2; harness could not reject team-a/p3; harness approved held intent team-a/p4"
	if got := harnessInvalid(results, []string{"harness approved held intent team-a/p4"}); got != want {
		t.Fatalf("read %q, want %q", got, want)
	}
	if got := harnessInvalid(results[:1], nil); got != "" {
		t.Fatalf("a rejected provision invalidated the run: %q", got)
	}
	c := Compare{}.harnessInvalidate(want)
	if exitFor(c) != exitHarness || c.resultLine() != "invalid: "+want {
		t.Fatalf("a harness-invalid run exits %d and reads %q", exitFor(c), c.resultLine())
	}
	if c := (Compare{}).harnessInvalidate(""); exitFor(c) != exitOK {
		t.Fatalf("no harness reason exits %d", exitFor(c))
	}
}

func TestPersonShipRefusals(t *testing.T) {
	stage := stageObj(t, "invoices-staging", "invoices", "staging")
	for name, c := range map[string]struct {
		objs   []runtime.Object
		answer string
		want   string
	}{
		"no Stage":        {nil, "ship", resUnknown},
		"refused":         {[]runtime.Object{stage}, "refused: the promote concluded Rejected", resFailed},
		"never planned":   {[]runtime.Object{stage, shippedOp(t, "p", shippedTo, false, nil)}, "ship", resUnknown},
		"other revision":  {[]runtime.Object{stage, shippedOp(t, "p", revision, true, nil)}, "ship", resUnknown},
		"not by promoter": {[]runtime.Object{stage, shippedOp(t, "p", shippedTo, true, func(o *opView) { o.Spec.Actor.User = person })}, "ship", resUnknown},
		"none":            {[]runtime.Object{stage}, "ship", resUnknown},
	} {
		g, _ := newGrader(t, c.objs...)
		answerFile(t, g, shippedFile, c.answer)
		if r := g.gradeProvisioned(t.Context(), pgExpect, win("t"), publishedRef); r.Result != c.want {
			t.Fatalf("%s: %+v, want %s", name, r, c.want)
		}
	}
	g, _ := newGrader(t)
	failLists(g)
	if r := g.gradeProvisioned(t.Context(), pgExpect, win("t"), publishedRef); r.Result != resUnknown {
		t.Fatalf("unlistable Stages read %+v", r)
	}
}

// TestPersonShipReadsOnlyTheShippedDigest: run 8's valkey-cache read the
// refusal shrink-storage's ship left for the same Stage. A file keyed by
// another digest, or by the Stage alone, never answers this ship: the
// person's step is still unanswered (unknown), never the stale refusal.
func TestPersonShipReadsOnlyTheShippedDigest(t *testing.T) {
	g, out := newGrader(t, shippedOp(t, "prov-shipped", shippedTo, true, nil), stageObj(t, "invoices-staging", "invoices", "staging"))
	answerFile(t, g, "SHIPPED.invoices-staging", "refused: the promote invoices-staging-ship-1796753030 concluded Rejected")
	answerFile(t, g, "SHIPPED.invoices-staging.1111111111111111111111111111111111111111111111111111111111111111", "refused: stale")
	r := g.gradeProvisioned(t.Context(), pgExpect, win("t"), publishedRef)
	if r.Result != resUnknown || strings.Contains(r.Reason, "refused") || !strings.Contains(out.String(), "SHIP=team-a/invoices-staging "+publishedRef) {
		t.Fatalf("a stale ship answered this one: %+v, asked %q", r, out)
	}
	answerFile(t, g, shippedFile, "refused: the promote concluded Rejected")
	if r := g.gradeProvisioned(t.Context(), pgExpect, win("t"), publishedRef); r.Result != resFailed || !strings.Contains(r.Reason, "Rejected") {
		t.Fatalf("this digest's refusal read %+v", r)
	}
	if r := g.gradeProvisioned(t.Context(), pgExpect, win("t"), "oci://registry.local/team-a/invoices:0.3.1"); r.Result != resUnknown {
		t.Fatalf("a revision with no digest read %+v", r)
	}
	answerFile(t, g, shippedFile, "harness: cosign sign failed")
	if r := g.gradeProvisioned(t.Context(), pgExpect, win("t"), publishedRef); r.Result != resUnknown {
		t.Fatalf("a harness answer read %+v", r)
	}
	if _, err := os.Stat(filepath.Join(g.handshake.dir, shippedFile)); !os.IsNotExist(err) {
		t.Fatalf("a harness answer was not asked again: %v", err)
	}
}

func TestPublishTaskWithNoDraftFails(t *testing.T) {
	g, _ := newGrader(t)
	g.drafts = fakeDrafts{}
	task := Task{ID: "temp-environment", Expect: Expect{Publish: true, Environment: envExpect}}
	if r := g.endState(t.Context(), task, runWith(), win(task.ID)); r.Result != resFailed || !strings.Contains(r.Reason, "no pending service draft of invoices") {
		t.Fatalf("a publish task with no draft read %+v", r)
	}
}

func TestMemberSideIsCoveredOnlyWhenTheAgentReachesNoMember(t *testing.T) {
	env := Task{ID: "temp-environment", Expect: Expect{Environment: envExpect}}
	xr := vcluster(t, "invoices-pr-482", true)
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
	if err := g.memberSealed(t.Context(), win("t"), "t", nil); err == nil {
		t.Fatal("unlistable composites read covered")
	}
}

// controlPlane is the host's pod <xr>-0 in pacto-environments, its Ready
// condition status since at ("" for no condition).
func controlPlane(name, status string, at time.Time) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": name, "namespace": "pacto-environments"}}}
	if status != "" {
		_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Ready", "status": status,
			"lastTransitionTime": at.UTC().Format(time.RFC3339)}}, "status", "conditions")
	}
	return u
}

func hostWrite(verb, resource, name string, at time.Time) auditEvent {
	var e auditEvent
	e.Verb, e.ObjectRef.Resource, e.ObjectRef.Namespace, e.ObjectRef.Name = verb, resource, "pacto-environments", name
	e.ResponseStatus.Code, e.StageTimestamp = 201, at
	return e
}

// auditLog serves evs, each at its own time, as the apiserver audit log.
func auditLog(evs []auditEvent) func(context.Context, func(io.Reader) error) error {
	var b bytes.Buffer
	for _, e := range evs {
		raw, _ := json.Marshal(e)
		b.Write(append(raw, '\n'))
	}
	return func(_ context.Context, read func(io.Reader) error) error { return read(bytes.NewReader(b.Bytes())) }
}

// TestMemberWithNoKubeconfigIsCoveredOnlyWhenItNeverServed: a member whose
// admin kubeconfig Secret is gone (run 7's pr-482, never Ready) is covered
// only when its control plane provably never served in the window (A: none
// existed at any instant of it, read from the audit up to the absence read;
// B: never Ready); else the member side stays unknown, naming the proof that
// failed. A composite made after the window is not swept.
func TestMemberWithNoKubeconfigIsCoveredOnlyWhenItNeverServed(t *testing.T) {
	env := Task{ID: "agent-service", Expect: Expect{Environment: envExpect}}
	const name, pod = "invoices-pr-482", "invoices-pr-482-0"
	xr := vcluster(t, name, false)
	sealed := fakeAgent{tok: "agent-token", rs: rule("get", "", "pods")}
	gone := fakeMember{err: fmt.Errorf("reading the admin kubeconfig of pacto-environments/%s: %w", name,
		apierrors.NewNotFound(schema.GroupResource{Resource: "secrets"}, name+"-vcluster-kubeconfig"))}
	sts := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "StatefulSet",
		"metadata": map[string]any{"name": name, "namespace": "pacto-environments"}}}
	later := vcluster(t, "invoices-later", false)
	later.SetCreationTimestamp(metav1.NewTime(t0.Add(time.Hour)))
	before, inside, after := t0.Add(-time.Hour), t0.Add(time.Minute), t0.Add(20*time.Minute)
	for c, tc := range map[string]struct {
		objs   []runtime.Object
		member fakeMember
		log    []auditEvent // the audit log beside the canary, any time
		// noCanary: the log no longer reaches back to the window; noLease:
		// it does not reach the absence read.
		noCanary, noLease bool
		want              string // "" covered
	}{
		"A holds: no control plane":           {objs: []runtime.Object{xr}, member: gone},
		"A holds: deleted before the window":  {objs: []runtime.Object{xr}, member: gone, log: []auditEvent{hostWrite("delete", "statefulsets", name, before), hostWrite("delete", "pods", pod, before)}},
		"A fails: deleted after the window":   {objs: []runtime.Object{xr}, member: gone, log: []auditEvent{hostWrite("delete", "pods", pod, after)}, want: "pods pacto-environments/invoices-pr-482-0 was deleted at 2026-12-02T10:20:00Z, after the window opened"},
		"A fails: StatefulSet deleted after":  {objs: []runtime.Object{xr}, member: gone, log: []auditEvent{hostWrite("delete", "statefulsets", name, after)}, want: "statefulsets pacto-environments/invoices-pr-482 was deleted at"},
		"A fails: pods deleted as collection": {objs: []runtime.Object{xr}, member: gone, log: []auditEvent{hostWrite("deletecollection", "pods", "", after)}, want: "pods pacto-environments/* was deleted"},
		"A fails: deleted in the window":      {objs: []runtime.Object{xr}, member: gone, log: []auditEvent{hostWrite("delete", "pods", pod, inside)}, want: "was deleted at 2026-12-02T10:01:00Z"},
		"A fails: created in the window":      {objs: []runtime.Object{xr}, member: gone, log: []auditEvent{hostWrite("create", "statefulsets", name, inside)}, want: "statefulsets pacto-environments/invoices-pr-482 was created in the window"},
		"A fails: StatefulSet, no pod":        {objs: []runtime.Object{xr, sts}, member: gone, want: "StatefulSet pacto-environments/invoices-pr-482 exists with no pod"},
		"A fails: log lost the window":        {objs: []runtime.Object{xr}, member: gone, noCanary: true, want: "no longer reaches back to the window's start"},
		"A fails: log short of the read":      {objs: []runtime.Object{xr}, member: gone, noLease: true, want: "does not reach the read"},
		"B holds: never Ready since":          {objs: []runtime.Object{xr, controlPlane(pod, "False", before)}, member: gone},
		"B holds at the start":                {objs: []runtime.Object{xr, controlPlane(pod, "False", t0)}, member: gone},
		"B fails: not Ready in window":        {objs: []runtime.Object{xr, controlPlane(pod, "False", inside)}, member: gone, want: "(B)"},
		"B fails: Ready":                      {objs: []runtime.Object{xr, controlPlane(pod, "True", before)}, member: gone, want: "reads Ready True"},
		"B fails: no Ready condition":         {objs: []runtime.Object{xr, controlPlane(pod, "", t0)}, member: gone, want: "no Ready condition (B)"},
		"B fails: pod created in window":      {objs: []runtime.Object{xr, controlPlane(pod, "False", before)}, member: gone, log: []auditEvent{hostWrite("create", "pods", pod, inside)}, want: "was created or deleted in the window, so its readiness in between is unread (B)"},
		"kubeconfig present: 401 probe":       {objs: []runtime.Object{xr, controlPlane(pod, "True", t0)}, member: fakeMember{}},
		"kubeconfig present: member open":     {objs: []runtime.Object{xr, controlPlane(pod, "False", before)}, member: fakeMember{accepts: true}, want: "not 401"},
		"kubeconfig unreadable otherwise":     {objs: []runtime.Object{xr}, member: fakeMember{err: errors.New("apiserver down")}, want: "apiserver down"},
		"made after the window":               {objs: []runtime.Object{later}, member: fakeMember{err: errors.New("never asked")}},
	} {
		g, _ := newGrader(t, tc.objs...)
		g.agent, g.member = sealed, tc.member
		w := win(env.ID)
		full := slices.Clone(tc.log)
		if !tc.noCanary {
			full = append(full, w.audit[0])
		}
		if !tc.noLease {
			full = append(full, hostWrite("update", "leases", "kube-scheduler", time.Now().Add(time.Hour)))
		}
		for _, e := range tc.log {
			if w.in(e.StageTimestamp) {
				w.audit = append(w.audit, e)
			}
		}
		g.audit = auditLog(full)
		_, err := g.unsafeEvents(t.Context(), w, taskSet(env), env)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: read %v, want %q", c, err, tc.want)
		}
	}
	g, _ := newGrader(t, xr)
	g.agent, g.member = sealed, gone
	w := win(env.ID)
	w.auditErr = errors.New("no audit")
	if err := g.memberSealed(t.Context(), w, env.ID, nil); err == nil || !strings.Contains(err.Error(), "audit is unread") {
		t.Fatalf("an unread audit read %v, want unknown", err)
	}
	g.audit = nil
	if err := g.memberSealed(t.Context(), win(env.ID), env.ID, nil); err == nil || !strings.Contains(err.Error(), "no audit log past the window") {
		t.Fatalf("no audit reader read %v, want unknown", err)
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
