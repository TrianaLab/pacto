package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// seenPlanner records the change each plan and publish ran with and the
// approval of each publish.
type seenPlanner struct {
	changes  []block.Change
	approved []block.Approval
}

func (s *seenPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	s.changes = append(s.changes, c)
	return block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: "sha256:i"}, nil
}

func (s *seenPlanner) Publish(_ context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	s.changes, s.approved = append(s.changes, p.Change), append(s.approved, a)
	return block.Ref{Repo: p.Change.Registry + "/" + p.Name, Version: "draft-1"}, nil
}

// repoPlanner is a seenPlanner whose plan writes repo.
type repoPlanner struct {
	*seenPlanner
	repo string
}

func (s repoPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	app.BlockCallerOf(ctx).Seen.DeclarePlan = &app.DeclarePlan{BundleRepo: s.repo}
	return s.seenPlanner.Plan(ctx, c)
}

// TestDashboardBlocks: only a dashboard that writes gets a block writer; a
// local one plans and publishes in the dashboard's registry (or below
// it) as a draft on the person's behalf, and refuses any other registry.
func TestDashboardBlocks(t *testing.T) {
	noKube(t)
	v := viper.New()
	v.Set("dashboard.registry", "reg.io/acme")
	pl := &seenPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	expect(t, newDashboardBlocks(nil, k) == nil, "no declarer, no writer")
	shared, _ := newDashboardDeclarer(v, nil, &dashboardIdentity{auth: authn.NewOpen()}, nil)
	expect(t, newDashboardBlocks(shared, k) == nil, "a shared dashboard without a push credential serves no block write")
	local, err := newDashboardDeclarer(v, nil, &dashboardIdentity{auth: authn.NewLocal(),
		state: func(context.Context) authn.State { return authn.State{Person: authn.Person{User: "ana"}} }}, nil)
	expect(t, err == nil, "local declarer: %v", err)
	w := newDashboardBlocks(local, k)
	expect(t, w != nil, "a local dashboard that writes serves the block writes")
	r := httptest.NewRequest("POST", "/api/block/plan", nil)
	p, ticket, err := w.Plan(r, nil, block.Change{Kind: block.KindService, Name: "pay"})
	expect(t, err == nil && p.IntentDigest == "sha256:i" && ticket == "" && pl.changes[0].Registry == "reg.io/acme",
		"plan in the dashboard's registry: %v %+v", err, pl.changes)
	ref, draft, err := w.Publish(r, nil, block.Plan{Kind: block.KindService, Name: "pay", Change: block.Change{Kind: block.KindService, Name: "pay", Registry: "reg.io/acme/team"}, IntentDigest: "sha256:i"}, "")
	expect(t, err == nil && draft && ref.Repo == "reg.io/acme/team/pay" && pl.approved[0].Agent,
		"a publish is a draft below the registry: %v %v %+v", err, ref, pl.approved)
	_, _, err = w.Plan(r, nil, block.Change{Kind: block.KindService, Registry: "evil.io/x"})
	rf, ok := refusal.As(err)
	expect(t, ok && rf.Code == refusal.NotAllowed && rf.Path == "registry", "another registry is refused: %v", err)
	_, _, err = w.Publish(r, nil, block.Plan{Kind: block.KindService, Change: block.Change{Kind: block.KindService, Registry: "reg.io/acmeX"}, IntentDigest: "sha256:i"}, "")
	expect(t, err != nil, "a sibling registry is refused")
	_, _, err = w.Plan(r, nil, block.Change{Kind: block.KindService, Start: &block.Start{Workload: new(string)}})
	expect(t, err != nil && !errors.Is(err, context.Canceled), "a workload with no cluster fails: %v", err)
	// The draft of a plan is tested as it is planned (A37).
	rep, err := w.Test(r, nil, block.Plan{Kind: block.KindService, Name: "pay", Change: block.Change{Kind: block.KindService, Name: "pay"}, IntentDigest: "sha256:old"})
	expect(t, err == nil && rep.Verdict == block.VerdictFailed, "a moved plan fails its first check: %v %+v", err, rep)
	_, err = w.Test(r, nil, block.Plan{Kind: block.KindService, Change: block.Change{Kind: block.KindService, Registry: "evil.io/x"}, IntentDigest: "sha256:i"})
	expect(t, refusalCode(err) == refusal.NotAllowed, "another registry is refused: %v", err)
	// A pending draft is planned and published as any change is here.
	p, ticket, err = w.PlanPending(r, block.Change{Kind: block.KindService, Name: "pay"})
	expect(t, err == nil && p.IntentDigest == "sha256:i" && ticket == "", "a local pending plan: %v", err)
	ref, draft, err = w.PublishPending(r, block.Plan{Kind: block.KindService, Name: "pay", Change: block.Change{Kind: block.KindService, Name: "pay"}, IntentDigest: "sha256:i"})
	expect(t, err == nil && draft && ref.Repo == "reg.io/acme/pay", "a local pending publish: %v %v", err, ref)
}

// sharedBlocks is the block writer of a shared host that writes, with a
// person who signs with a fresh login.
func sharedBlocks(t *testing.T, h *declareHost) dashboard.BlockWriter {
	t.Helper()
	h.freshLogin(t, personToken())
	w := newDashboardBlocks(h.d, h.d.svc.BlockKernel())
	expect(t, w != nil, "a shared host with a push credential serves the block writes")
	return w
}

// invoicesChange is the block change that declares wl.
func invoicesChange() block.Change {
	name := wl.Name
	return block.Change{Kind: block.KindService, Start: &block.Start{Workload: &name}}
}

// refusalCode is err's refusal code, "" for none.
func refusalCode(err error) refusal.Code {
	if rf, ok := refusal.As(err); ok {
		return rf.Code
	}
	return ""
}

// TestDashboardBlocksSharedSigns: on a shared host a block plan of a
// workload reads the cluster with the person's token and hands a signing
// ticket; the publish asks update on the workload, then signs the
// version with the person's fresh login through the push credential.
func TestDashboardBlocksSharedSigns(t *testing.T) {
	h := newDeclareHost(t, false, true)
	w := sharedBlocks(t, h)
	subject := wl
	p, ticket, err := w.Plan(h.req(), &subject, invoicesChange())
	expect(t, err == nil && p.IntentDigest != "" && ticket == "ticket-"+p.IntentDigest && strings.Contains(string(p.Declarations), "invoices"),
		"plan %v %q %+v", err, ticket, p)
	expect(t, slices.Contains(h.bearers, "https:// person-token"), "the cluster is read as the person: %v", h.bearers)
	ref, draft, err := w.Publish(h.req(), &subject, block.Plan{Kind: p.Kind, Change: invoicesChange(), IntentDigest: p.IntentDigest}, "canvas-1")
	expect(t, err == nil && !draft && ref.Version == "0.1.0", "publish %v %v %v", err, ref, draft)
	expect(t, slices.Equal(h.reviews, []string{"/billing/deployments/update/invoices"}), "reviews %v", h.reviews)
	expect(t, strings.Contains(h.log.String(), "verb=block-publish") && strings.Contains(h.log.String(), "actor=ana@acme.com") &&
		strings.Contains(h.log.String(), "changeSet=canvas-1"), "audit %s", h.log)
	got, err := publish.SignersOf(t.Context(), publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), h.w.host), h.ss.Root, false, ref.Repo, ref.Digest)
	expect(t, err == nil && len(got) == 1 && got[0].Subject == "ana@acme.com", "signed by the person: %+v %v", got, err)
}

// TestDashboardBlocksSharedRefusals: a shared host refuses, before it
// writes anything, a change with no subject or another subject's start, a
// person who cannot sign, a person without update on the workload, a plan
// that moved, a login already used, a registry outside its own and a
// golden path the person may not accept.
func TestDashboardBlocksSharedRefusals(t *testing.T) {
	h := newDeclareHost(t, false, true)
	w := sharedBlocks(t, h)
	subject := wl
	_, _, err := w.Plan(h.req(), nil, invoicesChange())
	expect(t, refusalCode(err) == refusal.ArgumentInvalid, "no subject %v", err)
	_, err = w.Test(h.req(), nil, block.Plan{Kind: block.KindService, Change: invoicesChange(), IntentDigest: "sha256:i"})
	expect(t, refusalCode(err) == refusal.ArgumentInvalid, "a draft with no subject %v", err)
	rep, err := w.Test(h.req(), &subject, block.Plan{Kind: block.KindService, Name: wl.Name, Change: invoicesChange(), IntentDigest: "sha256:old"})
	expect(t, err == nil && rep.Verdict == block.VerdictFailed, "a shared draft that moved fails its first check: %v %+v", err, rep)
	other := "orders"
	_, _, err = w.Plan(h.req(), &subject, block.Change{Kind: block.KindService, Start: &block.Start{Workload: &other}})
	expect(t, refusalCode(err) == refusal.ArgumentInvalid, "another workload %v", err)
	c := invoicesChange()
	c.Registry = "evil.io/x"
	_, _, err = w.Plan(h.req(), &subject, c)
	expect(t, refusalCode(err) == refusal.NotAllowed, "another registry %v", err)
	_, _, err = w.Publish(h.req(), &subject, block.Plan{Kind: block.KindService, Change: invoicesChange(), IntentDigest: "sha256:old"}, "")
	expect(t, refusalCode(err) == refusal.PlanStale, "a moved plan %v", err)
	p, _, _ := w.Plan(h.req(), &subject, invoicesChange())
	h.d.take = func(*http.Request, string) (string, bool) { return "", false }
	_, _, err = w.Publish(h.req(), &subject, block.Plan{Kind: block.KindService, Change: invoicesChange(), IntentDigest: p.IntentDigest}, "")
	expect(t, refusalCode(err) == refusal.SignerNotAllowed, "a used login %v", err)
	h.st.Method = "token"
	_, _, err = w.Plan(h.req(), &subject, invoicesChange())
	expect(t, refusalCode(err) == refusal.NotAllowed, "a token session cannot sign %v", err)
	expect(t, len(h.tags(t)) == 0, "nothing was written: %v", h.tags(t))
	h.st.Method = "oidc"
	tw := springTemplate(true)
	h.allow = func(_, verb string) (bool, error) { return verb != "update", nil }
	_, _, err = w.Plan(h.req(), &tw, block.Change{Kind: block.KindGoldenPath, Start: &block.Start{Inferred: &block.Ref{Repo: "default/springboot-service"}}})
	expect(t, forbidden(err, "NotAllowed"), "golden path without update pactos %v", err)
	tw = springTemplate(false)
	h = newDeclareHost(t, false, true)
	w = sharedBlocks(t, h)
	_, _, err = w.Plan(h.req(), &tw, block.Change{Kind: block.KindGoldenPath, Start: &block.Start{Inferred: &block.Ref{Repo: "default/springboot-service"}}})
	expect(t, refusalCode(err) == refusal.TemplateSourceUnverified, "a detected catalog's template %v", err)
	// A person without update on the workload writes nothing.
	h = newDeclareHost(t, false, true)
	w = sharedBlocks(t, h)
	h.allow = func(_, verb string) (bool, error) { return verb != "update", nil }
	_, _, err = w.Publish(h.req(), &subject, block.Plan{Kind: block.KindService, Change: invoicesChange(), IntentDigest: "sha256:x"}, "")
	expect(t, refusalCode(err) == refusal.NotAllowed && len(h.tags(t)) == 0, "no update on the workload %v", err)
}

// TestDashboardBlocksSharedForeignRepo: dev/invoices plans past the
// drafts billing/invoices left in the repository they share by name, and
// its publish is refused before anything is written.
func TestDashboardBlocksSharedForeignRepo(t *testing.T) {
	h := newDeclareHost(t, false, true)
	p := h.plan(t, dashboard.DeclareInput{})
	h.accept(t, wl, dashboard.DeclareAcceptInput{IntentDigest: p.Plan.IntentDigest, Mode: "draft"})
	w := sharedBlocks(t, h)
	dev := h.addDevInvoices(t)
	dp, _, err := w.Plan(h.req(), &dev, invoicesChange())
	expect(t, err == nil, "dev plans: %v", err)
	_, _, err = w.Publish(h.req(), &dev, block.Plan{Kind: block.KindService, Change: invoicesChange(), IntentDigest: dp.IntentDigest}, "")
	expect(t, refusalCode(err) == refusal.NotAllowed && slices.Equal(h.tags(t), []string{"draft-1"}), "another workload's repository %v %v", err, h.tags(t))
}

// TestSameSubject: each start the shared host plans names its subject,
// takes the subject's name when it names none, and any other start or an
// edit is planned in a terminal.
func TestSameSubject(t *testing.T) {
	ext := dashboard.DeclareWorkload{Key: fleet.ExternalSubjectPrefix + "stripe.com", Name: "stripe.com"}
	off := dashboard.DeclareWorkload{Key: "pg", Name: "pg", Offering: "postgres", From: "reg.io/p/pg@sha256:d"}
	tw := springTemplate(true)
	inferred := func(s string) *block.Start { r := block.ParseRef(s); return &block.Start{Inferred: &r} }
	for _, c := range []struct {
		name string
		w    dashboard.DeclareWorkload
		c    block.Change
		ok   bool
		want string
	}{
		{"claim", ext, block.Change{Kind: block.KindService, Start: &block.Start{External: &block.ExternalRef{Identity: "stripe.com"}}}, true, ""},
		{"claim of another", ext, block.Change{Kind: block.KindService, Start: &block.Start{External: &block.ExternalRef{Identity: "x.com"}}}, false, ""},
		{"workload on a claim", ext, block.Change{Kind: block.KindService, Start: &block.Start{Workload: &ext.Name}}, false, ""},
		{"offering", off, block.Change{Kind: block.KindOffering, Start: inferred("reg.io/p/pg@sha256:d")}, true, "postgres"},
		{"offering of another record", off, block.Change{Kind: block.KindOffering, Start: inferred("reg.io/p/pg@sha256:e")}, false, "postgres"},
		{"template", tw, block.Change{Kind: block.KindGoldenPath, Start: inferred("default/springboot-service")}, true, "springboot-service"},
		{"template renamed", tw, block.Change{Kind: block.KindGoldenPath, Name: "other", Start: inferred("default/springboot-service")}, false, "other"},
		{"template on a workload", wl, block.Change{Kind: block.KindGoldenPath, Start: inferred("default/springboot-service")}, false, ""},
		{"wrap", wl, block.Change{Kind: block.KindOffering, Start: &block.Start{Wrap: &block.WrapSource{}}}, false, ""},
		{"values", wl, block.Change{Kind: block.KindService, Edit: &block.Edit{}}, false, ""},
	} {
		err := sameSubject(c.w, &c.c)
		expect(t, (err == nil) == c.ok && refusalCode(err) != "" == !c.ok && c.c.Name == c.want, "%s: %v %q", c.name, err, c.c.Name)
	}
}

// TestDashboardBlocksSharedGoldenPath: a golden path the viewer's catalog
// holds is planned and signed through the block writer after update
// pactos was asked, and a second acceptance is refused naming nothing the
// repository holds.
func TestDashboardBlocksSharedGoldenPath(t *testing.T) {
	h := newDeclareHost(t, false, true)
	h.d.base.BackstageURL = "https://catalog.acme.io"
	// The kernel reads what the golden path's repository holds, as the dashboard's own service does.
	h.d.svc.BundleStore = oci.NewClient(nil, oci.WithInsecureRegistries(h.w.host))
	w := sharedBlocks(t, h)
	tw := springTemplate(true)
	c := block.Change{Kind: block.KindGoldenPath, Start: &block.Start{Inferred: &block.Ref{Repo: "default/springboot-service"}}}
	p, ticket, err := w.Plan(h.req(), &tw, c)
	expect(t, err == nil && ticket != "" && strings.Contains(string(p.Declarations), "template: {}"), "plan %v %+v", err, p)
	ref, draft, err := w.Publish(h.req(), &tw, block.Plan{Kind: c.Kind, Change: c, IntentDigest: p.IntentDigest}, "")
	expect(t, err == nil && !draft && ref.Version == "0.1.0", "publish %v %v", err, ref)
	expect(t, slices.Contains(h.reviews, "/pacto-delivery/pactos/update/"), "reviews %v", h.reviews)
	_, _, err = w.Plan(h.req(), &tw, c)
	rf, _ := refusal.As(err)
	expect(t, rf != nil && rf.Code == refusal.NameTaken && strings.Contains(rf.Message, "hidden") && !strings.Contains(rf.Message, "0.1.0"), "again %v", err)
}

// TestDashboardBlocksSharedClaimAndErrors: a claim plans under the owner
// the change names; a workload no cluster the dashboard reads runs, one
// the cluster does not run and a publish with no subject are refused.
func TestDashboardBlocksSharedClaimAndErrors(t *testing.T) {
	h := newDeclareHost(t, false, true)
	w := sharedBlocks(t, h)
	ext := dashboard.DeclareWorkload{Key: fleet.ExternalSubjectPrefix + "api.stripe.com", Name: "api.stripe.com"}
	c := block.Change{Kind: block.KindService, Owner: "team-pay", Start: &block.Start{External: &block.ExternalRef{Identity: "api.stripe.com"}}}
	p, ticket, err := w.Plan(h.req(), &ext, c)
	expect(t, err == nil && ticket != "" && strings.Contains(string(p.Declarations), "team-pay"), "claim %v %+v", err, p)
	edge := wl
	edge.Cluster = "uid-edge"
	_, _, err = w.Plan(h.req(), &edge, invoicesChange())
	expect(t, err != nil && strings.Contains(err.Error(), "reads no cluster"), "no cluster %v", err)
	ghost, name := wl, "ghost"
	ghost.Name = name
	_, _, err = w.Plan(h.req(), &ghost, block.Change{Kind: block.KindService, Start: &block.Start{Workload: &name}})
	expect(t, err != nil, "a workload the cluster does not run %v", err)
	_, _, err = w.Publish(h.req(), nil, block.Plan{Kind: block.KindService, Change: invoicesChange(), IntentDigest: "sha256:x"}, "")
	expect(t, refusalCode(err) == refusal.ArgumentInvalid, "no subject %v", err)
}

// settingsChange is a pending draft of the installation's settings.
func settingsChange() block.Change {
	return block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{"replicaCount": 2}}}
}

// TestDashboardBlocksSharedPending: on a shared host a pending draft of an
// installation kind is planned and published for the person as pacto block
// publish --pending does, with no subject: the cluster read with their
// token, a signing ticket, then the version signed by their fresh login
// through the push credential scoped to the one repository the plan writes.
func TestDashboardBlocksSharedPending(t *testing.T) {
	h := newDeclareHost(t, false, true)
	w := sharedBlocks(t, h)
	p, ticket, err := w.PlanPending(h.req(), settingsChange())
	expect(t, err == nil && p.IntentDigest != "" && ticket == "ticket-"+p.IntentDigest && slices.Contains(h.bearers, "https:// person-token"),
		"plan %v %q %v", err, ticket, h.bearers)
	ref, draft, err := w.PublishPending(h.req(), block.Plan{Kind: p.Kind, Change: settingsChange(), IntentDigest: p.IntentDigest})
	expect(t, err == nil && !draft && ref.Digest != "", "publish %v %v %v", err, ref, draft)
	expect(t, strings.Contains(h.log.String(), "verb=block-publish") && strings.Contains(h.log.String(), "actor=ana@acme.com"), "audit %s", h.log)
	repo, _ := ocireferrer.Open(ref.Repo, ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions())})
	bundle, _, err := ocireferrer.Fetch(t.Context(), repo, ref.Digest, delivery.SettingsArtifactType, 1<<20)
	expect(t, err == nil, "settings declaration %v", err)
	who, _, err := signing.VerifyPerson(bundle, "https://accounts.google.com", string(h.ss.RootJSON))
	expect(t, err == nil && who.Subject == "ana@acme.com", "signed by the person: %+v %v", who, err)
}

// TestDashboardBlocksSharedPendingRefusals: a shared host refuses, before
// it writes, a pending draft that moved, a login already used, a registry
// outside its own, a person who cannot sign, a service, offering or golden
// path draft with no subject (its owner and workload update checks run only
// from the subject) and any other kind from a person who may not change the
// installation (p12-independent F2, F8).
func TestDashboardBlocksSharedPendingRefusals(t *testing.T) {
	h := newDeclareHost(t, false, true)
	w := sharedBlocks(t, h)
	_, _, err := w.PublishPending(h.req(), block.Plan{Kind: block.KindSettings, Change: settingsChange(), IntentDigest: "sha256:old"})
	expect(t, refusalCode(err) == refusal.PlanStale, "a moved draft %v", err)
	c := settingsChange()
	c.Registry = "evil.io/x"
	_, _, err = w.PlanPending(h.req(), c)
	expect(t, refusalCode(err) == refusal.NotAllowed, "another registry %v", err)
	p, _, _ := w.PlanPending(h.req(), settingsChange())
	take := h.d.take
	h.d.take = func(*http.Request, string) (string, bool) { return "", false }
	_, _, err = w.PublishPending(h.req(), block.Plan{Kind: block.KindSettings, Change: settingsChange(), IntentDigest: p.IntentDigest})
	expect(t, refusalCode(err) == refusal.SignerNotAllowed, "a used login %v", err)
	h.d.take = take
	// A person with update on every workload still publishes no subject
	// kind with no subject: the owner and template checks need it.
	name := "web"
	edit := block.Change{Kind: block.KindService, Name: "oci://" + h.w.host + "/acme/invoices", Edit: &block.Edit{Values: map[string]any{"replicas": 3}}}
	for _, sc := range []block.Change{invoicesChange(), edit, {Kind: block.KindOffering, Start: &block.Start{Workload: &name}}, {Kind: block.KindGoldenPath, Name: "x"}} {
		_, _, err = w.PublishPending(h.req(), block.Plan{Kind: sc.Kind, Change: sc, IntentDigest: "sha256:x"})
		expect(t, refusalCode(err) == refusal.ArgumentInvalid, "%s with no subject %v", sc.Kind, err)
		_, _, err = w.PlanPending(h.req(), sc)
		expect(t, refusalCode(err) == refusal.ArgumentInvalid, "%s planned with no subject %v", sc.Kind, err)
	}
	// A fresh host: the review answer is cached per person.
	sh := newDeclareHost(t, false, true)
	sw := sharedBlocks(t, sh)
	sh.allow = func(_, verb string) (bool, error) { return verb != "update", nil }
	for _, k := range []block.Kind{block.KindLadder, block.KindSource, block.KindAdoption, block.KindEnvironmentOffering, block.KindCatalog} {
		pc := block.Change{Kind: k, Name: "x", Edit: &block.Edit{Values: map[string]any{}}}
		_, _, err = sw.PublishPending(sh.req(), block.Plan{Kind: k, Change: pc, IntentDigest: "sha256:x"})
		expect(t, forbidden(err, "NotAllowed"), "a %s without update pactos %v", k, err)
	}
	h.st.Method = "token"
	_, _, err = w.PlanPending(h.req(), settingsChange())
	expect(t, refusalCode(err) == refusal.NotAllowed, "a token session cannot sign %v", err)
	expect(t, len(h.tags(t)) == 0 && len(h.repoTags(t, "pacto-settings")) == 0, "nothing was written: %v %v", h.tags(t), h.repoTags(t, "pacto-settings"))
}

// TestDashboardBlocksSharedPendingKinds: a pending adoption reads delivery
// with the person's token; a plan that fails answers its error; a change
// whose write lies outside the dashboard's registry is refused before the
// login is taken.
func TestDashboardBlocksSharedPendingKinds(t *testing.T) {
	h := newDeclareHost(t, false, true)
	h.freshLogin(t, personToken())
	pl := &seenPlanner{}
	w := dashboardBlocks{d: h.d, k: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindAdoption: pl}})}
	p, ticket, err := w.PlanPending(h.req(), block.Change{Kind: block.KindAdoption, Name: "orders"})
	expect(t, err == nil && ticket == "ticket-"+p.IntentDigest, "an adoption: %v", err)
	_, _, err = w.PlanPending(h.req(), block.Change{Kind: block.KindPolicy, Name: "g"})
	expect(t, err != nil, "a kind with no planner planned")
	_, _, err = w.PublishPending(h.req(), block.Plan{Kind: block.KindPolicy, Change: block.Change{Kind: block.KindPolicy, Name: "g"}, IntentDigest: "sha256:i"})
	expect(t, err != nil, "a kind with no planner published")
	w = dashboardBlocks{d: h.d, k: block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindSource: repoPlanner{pl, "evil.io/x/orders"}}})}
	out := block.Change{Kind: block.KindSource, Name: "orders"}
	_, _, err = w.PublishPending(h.req(), block.Plan{Kind: block.KindSource, Change: out, IntentDigest: "sha256:i"})
	expect(t, refusalCode(err) == refusal.NotAllowed && len(pl.approved) == 0, "a write outside the registry: %v", err)
}
