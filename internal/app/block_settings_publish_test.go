package app

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// settingsEnv is an in-memory registry, a service that opens it
// anonymously and the signing a person (a Sigstore login) or an agent (a
// key) publishes settings with.
type settingsEnv struct {
	registry, repo string
	svc            *Service
	person, agent  BlockCaller
	root           string
}

func newSettingsEnv(t *testing.T) *settingsEnv {
	t.Helper()
	noAmbient(t)
	srv := probedServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	e := &settingsEnv{registry: host + "/acme", repo: host + "/acme/" + oci.SettingsRepository, svc: &Service{sys: sysDeps{refusalRepo: anonRepo}}}
	o := sigstoreRoot(t)
	root, _ := os.ReadFile(o.TrustedRoot)
	e.root = string(root)
	tok := personToken("ana@acme.com")
	e.person = BlockCaller{Declare: DeclareRequest{Signing: o, Login: func(context.Context) (string, error) { return tok, nil }}}
	dir := t.TempDir()
	keyFiles(t, dir)
	e.agent = BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: filepath.Join(dir, "cosign.key")}}}
	return e
}

// publish plans values (or a rollback to digest) as bc and publishes the
// plan with a.
func (e *settingsEnv) publish(t *testing.T, bc BlockCaller, a block.Approval, c block.Change) (block.Plan, block.Ref, error) {
	t.Helper()
	ctx := WithBlockCaller(t.Context(), bc)
	c.Kind, c.Registry = block.KindSettings, e.registry
	k := e.svc.BlockKernel()
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		return p, block.Ref{}, err
	}
	r, err := k.Publish(ctx, p, a)
	return p, r, err
}

func settingsValues(v map[string]any) block.Change { return block.Change{Edit: &block.Edit{Values: v}} }

// declarationAt reads the signed declaration ref names, unverified.
func (e *settingsEnv) declarationAt(t *testing.T, ref string) ([]byte, delivery.SettingsDeclaration) {
	t.Helper()
	r, _ := anonRepo(e.repo)
	bundle, _, err := ocireferrer.Fetch(t.Context(), r, ref, delivery.SettingsArtifactType, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	d, err := delivery.OpenDeclaration(bundle, "", func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return bundle, d
}

// signedByAna checks the declaration tag names is a person's, signed
// keyless as ana@acme.com, and carries the sensitive key.
func (e *settingsEnv) signedByAna(t *testing.T, tag string) {
	t.Helper()
	bundle, d := e.declarationAt(t, tag)
	if who, _, err := signing.VerifyPerson(bundle, personIssuer, e.root); err != nil || who.Subject != "ana@acme.com" {
		t.Fatalf("signed by %+v: %v", who, err)
	}
	var got map[string]any
	if err := yaml.Unmarshal([]byte(d.Values), &got); err != nil || got["declare"] == nil || d.Agent {
		t.Fatalf("%+v %v", d, err)
	}
}

var sensitive = map[string]any{"declare": map[string]any{"defaultApprovers": map[string]any{"bootstrap": []any{map[string]any{"issuer": "https://idp", "subject": "^ana$"}}}}}

// TestSettingsPublishSignsDeclaration: a person's change to a sensitive key
// is signed by that person as settings-1; an agent's change to another key
// is diffed against it and signed by its key as settings-2.
func TestSettingsPublishSignsDeclaration(t *testing.T) {
	e := newSettingsEnv(t)
	p, r, err := e.publish(t, e.person, block.Approval{}, settingsValues(sensitive))
	if err != nil || r.Version != "settings-1" || r.Digest == "" || r.Repo != e.repo {
		t.Fatalf("%+v %v", r, err)
	}
	e.signedByAna(t, "settings-1")

	next := map[string]any{"declare": sensitive["declare"], "replicaCount": 2}
	p, r, err = e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "ana"}, settingsValues(next))
	if err != nil || r.Version != "settings-2" {
		t.Fatalf("%+v %v", r, err)
	}
	if dp := p.Detail.(DocumentPlan); len(dp.Changed) != 1 || dp.Changed[0] != "replicaCount" || dp.Base == "" || len(dp.NeedsPerson) != 0 {
		t.Fatalf("%+v", dp)
	}
	if _, d := e.declarationAt(t, "settings-2"); !d.Agent || d.OnBehalfOf != "ana" {
		t.Fatalf("%+v", d)
	}
}

// TestSettingsPublishRefusals: an agent's sensitive change, an unsigned
// declaration, a stale plan, a plan with no values and a refused plan
// publish nothing.
func TestSettingsPublishRefusals(t *testing.T) {
	e := newSettingsEnv(t)
	next := map[string]any{"declare": sensitive["declare"], "replicaCount": 2}
	if _, _, err := e.publish(t, e.person, block.Approval{}, settingsValues(next)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}, settingsValues(map[string]any{"replicaCount": 2})); codeOf(err) != refusal.SettingNeedsPerson {
		t.Fatalf("an agent removed a sensitive key: %v", err)
	}
	if _, _, err := e.publish(t, BlockCaller{}, block.Approval{Agent: true, OnBehalfOf: "dana"}, settingsValues(map[string]any{"declare": sensitive["declare"], "replicaCount": 3})); codeOf(err) != refusal.SignerUnavailable {
		t.Fatalf("an unsigned declaration: %v", err)
	}
	ctx := WithBlockCaller(t.Context(), e.agent)
	stale, _ := e.svc.BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindSettings, Registry: e.registry, Edit: &block.Edit{Values: next}})
	stale.IntentDigest = "sha256:other"
	if _, err := e.svc.BlockKernel().Publish(ctx, stale, block.Approval{Agent: true, OnBehalfOf: "dana"}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("a stale plan: %v", err)
	}
	if _, err := (settingsPlanner{documentPlanner{block.KindSettings}, e.svc}).Publish(ctx, block.Plan{Change: block.Change{Kind: block.KindSettings, Registry: e.registry}}, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a plan with no values: %v", err)
	}
	refused := block.Plan{Change: block.Change{Kind: block.KindSettings, Registry: e.registry, Edit: &block.Edit{Values: map[string]any{"replicaCuont": 1}}}}
	if _, err := (settingsPlanner{documentPlanner{block.KindSettings}, e.svc}).Publish(ctx, refused, block.Approval{}); codeOf(err) != refusal.ParameterNotDeclared {
		t.Fatalf("a refused plan: %v", err)
	}
}

// TestSettingsPublishNeedsARegistry: with no registry nothing is read or
// published, and a rollback needs one.
func TestSettingsPublishNeedsARegistry(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := WithBlockCaller(t.Context(), e.agent)
	pl := settingsPlanner{documentPlanner{block.KindSettings}, e.svc}
	c := block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{"replicaCount": 2}}}
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	if _, err := pl.Publish(ctx, p, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("published with no registry: %v", err)
	}
	p.IntentDigest = "sha256:other"
	if _, err := pl.Publish(ctx, p, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("a plan the planner sees moved: %v", err)
	}
	if _, err := pl.Plan(ctx, block.Change{Kind: block.KindSettings, Start: &block.Start{Revision: &block.Ref{Digest: "sha256:a"}}}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a rollback with no registry: %v", err)
	}
	if _, err := e.svc.settingsHistory(ctx, block.ListQuery{Kind: block.KindSettings}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a history with no registry: %v", err)
	}
}

// TestSettingsRollbackByDigest: a revision start plans the values of an
// earlier declaration again, and its publish is the next settings-<n>
// naming the digest it rolls back; the history lists every digest, newest
// first, a page at a time.
func TestSettingsRollbackByDigest(t *testing.T) {
	e := newSettingsEnv(t)
	first := map[string]any{"declare": sensitive["declare"], "replicaCount": 1}
	_, one, err := e.publish(t, e.person, block.Approval{}, settingsValues(first))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}, settingsValues(map[string]any{"declare": sensitive["declare"], "replicaCount": 3})); err != nil {
		t.Fatal(err)
	}
	p, three, err := e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}, block.Change{Start: &block.Start{Revision: &block.Ref{Digest: one.Digest}}})
	if err != nil || three.Version != "settings-3" {
		t.Fatalf("%+v %v", three, err)
	}
	if dp := p.Detail.(DocumentPlan); dp.RollbackOf != one.Digest || len(dp.Changed) != 1 {
		t.Fatalf("%+v", dp)
	}
	_, d := e.declarationAt(t, "settings-3")
	_, was := e.declarationAt(t, "settings-1")
	if d.RollbackOf != one.Digest || d.Values != was.Values {
		t.Fatalf("rolled back to %+v, want the values of %+v", d, was)
	}

	checkHistory(t, e, one, three)
	if _, _, err = e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}, block.Change{Start: &block.Start{Revision: &block.Ref{Digest: "sha256:" + strings.Repeat("0", 64)}}}); codeOf(err) != refusal.NotFound {
		t.Fatalf("a rollback to no declaration: %v", err)
	}
	if _, _, err = e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}, block.Change{Start: &block.Start{Revision: &block.Ref{Digest: one.Digest}}, Edit: &block.Edit{}}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a rollback with values: %v", err)
	}
}

// checkHistory: the history of e lists three declarations newest first, a
// page at a time, and refuses a cursor past it.
func checkHistory(t *testing.T, e *settingsEnv, one, three block.Ref) {
	t.Helper()
	k, ctx := e.svc.BlockKernel(), WithBlockCaller(t.Context(), e.agent)
	page, err := k.List(ctx, block.ListQuery{Kind: block.KindSettings, Registry: e.registry, Limit: 2})
	if err != nil || len(page.Blocks) != 2 || page.Blocks[0].Ref.Digest != three.Digest || page.Blocks[1].Version != "settings-2" || page.Next != "1" {
		t.Fatalf("%+v %v", page, err)
	}
	if page, err = k.List(ctx, block.ListQuery{Kind: block.KindSettings, Registry: e.registry, Cursor: page.Next}); err != nil || len(page.Blocks) != 1 || page.Blocks[0].Ref.Digest != one.Digest {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err = k.List(ctx, block.ListQuery{Kind: block.KindSettings, Registry: e.registry, Cursor: "9"}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a cursor past the history: %v", err)
	}
}

// TestSettingsHistoryOfNothing: a registry with no settings repository has
// an empty history and a plan diffs against nothing; a tag that is no
// declaration makes the page partial and the plan unreadable.
func TestSettingsHistoryOfNothing(t *testing.T) {
	e := newSettingsEnv(t)
	k, ctx := e.svc.BlockKernel(), WithBlockCaller(t.Context(), e.agent)
	if page, err := k.List(ctx, block.ListQuery{Kind: block.KindSettings, Registry: e.registry}); err != nil || len(page.Blocks) != 0 {
		t.Fatalf("%+v %v", page, err)
	}
	r, _ := anonRepo(e.repo)
	junk := ocireferrer.Build("application/x-other", "application/x-other", []byte("x"), nil, nil)
	if err := ocireferrer.PushWriteOnce(t.Context(), r, junk, "settings-2"); err != nil {
		t.Fatal(err)
	}
	if page, err := k.List(ctx, block.ListQuery{Kind: block.KindSettings, Registry: e.registry}); err != nil || len(page.Blocks) != 0 || page.Partial == "" {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := k.PlanChange(ctx, block.Change{Kind: block.KindSettings, Registry: e.registry, Edit: &block.Edit{Values: map[string]any{"replicaCount": 2}}}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("a plan over an unreadable declaration: %v", err)
	}
	signed := ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, []byte("{}"), nil, nil)
	if err := ocireferrer.PushWriteOnce(t.Context(), r, signed, "settings-3"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.readDeclaration(t.Context(), declStore{repo: e.repo, prefix: delivery.SettingsTagPrefix}, ""); err == nil {
		t.Fatal("a bundle that is no statement read")
	}
	// A declaration signed for settings-1 and re-tagged settings-4 is a
	// replay, read neither as the newest nor by its tag (sec-c p12 F1).
	b, err := delivery.SignSettings(t.Context(), signing.Keyed(newKeypair(t), ""), delivery.SettingsDeclaration{Values: "a: 1\n", Tag: "settings-1"})
	if err == nil {
		err = ocireferrer.PushWriteOnce(t.Context(), r, ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, b, nil, nil), "settings-4")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"", "settings-4"} {
		if _, _, err := e.svc.readDeclaration(t.Context(), declStore{repo: e.repo, prefix: delivery.SettingsTagPrefix}, ref); !errors.Is(err, delivery.ErrDeclarationRetagged) {
			t.Fatalf("%q: %v", ref, err)
		}
	}
}

// TestSettingsRegistryUnreachable: a registry that cannot be opened or
// listed refuses the plan, the history and the publish.
func TestSettingsRegistryUnreachable(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := WithBlockCaller(t.Context(), e.agent)
	// The tag is signed with the values, so signing follows the listing.
	if _, _, err := e.svc.writeDeclaration(ctx, nil, declStore{repo: e.repo, prefix: delivery.SettingsTagPrefix}, "", delivery.SettingsDeclaration{Values: strings.Repeat("x", delivery.MaxSettingsBytes+1)}); err == nil || !strings.Contains(err.Error(), "signing") {
		t.Fatalf("an unsignable declaration: %v", err)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	if _, err := e.svc.BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindSettings, Registry: e.registry, Edit: &block.Edit{Values: map[string]any{"replicaCount": 2}}}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("plan: %v", err)
	}
	if _, err := e.svc.settingsHistory(ctx, block.ListQuery{Kind: block.KindSettings, Registry: e.registry}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("history: %v", err)
	}
	kp := newKeypair(t)
	if _, _, err := e.svc.writeDeclaration(ctx, signing.Keyed(kp, ""), declStore{repo: e.repo, prefix: delivery.SettingsTagPrefix}, "", delivery.SettingsDeclaration{Values: "a: 1\n"}); err == nil || !strings.Contains(err.Error(), "listing") {
		t.Fatalf("an unreachable registry: %v", err)
	}
}

// TestSettingsPublishSignerAndWriteFailures: a signing key that cannot be
// read and a registry that refuses the write publish nothing.
func TestSettingsPublishSignerAndWriteFailures(t *testing.T) {
	e := newSettingsEnv(t)
	bad := e.agent
	bad.Declare.Signing.Key += ".missing"
	if _, _, err := e.publish(t, bad, block.Approval{Agent: true, OnBehalfOf: "dana"}, settingsValues(map[string]any{"replicaCount": 2})); err == nil || !strings.Contains(err.Error(), "the signing key") {
		t.Fatalf("a missing key: %v", err)
	}
	opened := 0
	e.svc.sys.refusalRepo = func(p string) (*remote.Repository, error) {
		if opened++; opened > 2 { // the plan and its replan read, the write fails
			return nil, errors.New("no push credentials")
		}
		return anonRepo(p)
	}
	if _, _, err := e.publish(t, e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}, settingsValues(map[string]any{"replicaCount": 2})); err == nil || !strings.Contains(err.Error(), "no push credentials") {
		t.Fatalf("a refused write: %v", err)
	}
}

// tagsAnswer serves an in-memory registry whose tag listings all answer
// status and body.
func tagsAnswer(t *testing.T, status int, body string) string {
	t.Helper()
	reg := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	srv := probedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/tags/list") {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
			return
		}
		reg.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://") + "/acme/" + oci.SettingsRepository
}

// TestSettingsTagsOfAMissingRepository: a repository the registry does not
// hold has no declaration; any other listing failure is unreadable.
func TestSettingsTagsOfAMissingRepository(t *testing.T) {
	svc := &Service{sys: sysDeps{refusalRepo: anonRepo}}
	missing := tagsAnswer(t, http.StatusNotFound, `{"errors":[{"code":"NAME_UNKNOWN","message":"no repo"}]}`)
	if v, d, err := svc.readDeclaration(t.Context(), declStore{repo: missing, prefix: delivery.SettingsTagPrefix}, ""); v != nil || d != "" || err != nil {
		t.Fatalf("%v %s %v", v, d, err)
	}
	broken := tagsAnswer(t, http.StatusInternalServerError, `{"errors":[{"code":"UNKNOWN","message":"down"}]}`)
	if _, _, err := svc.readDeclaration(t.Context(), declStore{repo: broken, prefix: delivery.SettingsTagPrefix}, ""); err == nil {
		t.Fatal("a failed listing read as no declaration")
	}
}

// TestSettingsWriteRefusesATakenNumber: a number another publish took
// since the listing is VersionConflict, and nothing moves the tag.
func TestSettingsWriteRefusesATakenNumber(t *testing.T) {
	// The registry hides every tag from its listing, as one another publish raced.
	repo := tagsAnswer(t, http.StatusOK, `{"tags":[]}`)
	r, _ := anonRepo(repo)
	taken := ocireferrer.Build("application/x-other", "application/x-other", []byte("x"), nil, nil)
	if err := ocireferrer.PushWriteOnce(t.Context(), r, taken, "settings-1"); err != nil {
		t.Fatal(err)
	}
	svc := &Service{sys: sysDeps{refusalRepo: anonRepo}}
	if _, _, err := svc.writeDeclaration(t.Context(), signing.Keyed(newKeypair(t), ""), declStore{repo: repo, prefix: delivery.SettingsTagPrefix}, "", delivery.SettingsDeclaration{Values: "a: 1\n"}); codeOf(err) != refusal.VersionConflict {
		t.Fatalf("write: %v", err)
	}
}

// TestSettingsGitOpsOwnedStillPublishes: when Argo CD or Flux applies
// Pacto's release, the settings are still published signed to OCI (OCIOps:
// Git holds no setting) and the plan names how the tool reads them, a Helm
// release Argo CD took over (Helm's annotations kept) included; a plain Helm
// release names none.
func TestSettingsGitOpsOwnedStillPublishes(t *testing.T) {
	e := newSettingsEnv(t)
	rel := &workloadmanager.Object{Group: "apps", Kind: "Deployment", Namespace: "pacto", Name: "pacto-operator",
		Annotations: map[string]string{"argocd.argoproj.io/tracking-id": "pacto:apps/Deployment:pacto/pacto-operator", "meta.helm.sh/release-name": "pacto", "meta.helm.sh/release-namespace": "pacto"}}
	bc := e.person
	bc.Release = rel
	p, r, err := e.publish(t, bc, block.Approval{}, settingsValues(map[string]any{"replicaCount": 2}))
	if err != nil || r.Version != delivery.SettingsTagPrefix+"1" {
		t.Fatalf("publish: %+v %v", r, err)
	}
	dp := p.Detail.(DocumentPlan)
	if !strings.HasPrefix(dp.OwnedBy, "Argo CD") || !strings.Contains(dp.GitOpsPath, "{repoURL: oci://"+e.registry+"/pacto-settings-values, targetRevision: values, ref: values}") ||
		strings.Contains(string(p.Declarations), "argocd") {
		t.Fatalf("%s %+v", p.Declarations, dp)
	}
	if i := slices.IndexFunc(block.Kinds(), func(s block.KindSpec) bool { return s.Kind == block.KindSettings }); block.Kinds()[i].AuditPredicate != delivery.PredicateSettings {
		t.Fatal("the settings row names another predicate than the declaration it publishes")
	}
	if page, _ := e.svc.BlockKernel().List(t.Context(), block.ListQuery{Kind: block.KindSettings, Registry: e.registry}); len(page.Blocks) != 1 {
		t.Fatalf("a GitOps-owned release published nothing: %+v", page.Blocks)
	}
	bc.Release = &workloadmanager.Object{Annotations: map[string]string{"meta.helm.sh/release-name": "pacto", "meta.helm.sh/release-namespace": "pacto"}}
	if p, err = e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), bc), block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{"replicaCount": 2}}}); err != nil || p.Detail.(DocumentPlan).GitOpsPath != "" {
		t.Fatalf("a plain Helm release: %+v %v", p.Detail, err)
	}
}

// TestPactoReleaseReadsTheOperatorDeployment: the release is the
// Deployment the detection's ConfigMap is named after.
func TestPactoReleaseReadsTheOperatorDeployment(t *testing.T) {
	dep := &unstructured.Unstructured{}
	dep.SetAPIVersion("apps/v1")
	dep.SetKind("Deployment")
	dep.SetNamespace("pacto")
	dep.SetName("pacto-operator")
	dep.SetAnnotations(map[string]string{"argocd.argoproj.io/tracking-id": "pacto:apps/Deployment:pacto/pacto-operator"})
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), dep)
	o, err := PactoRelease(t.Context(), dyn, "k8s:pacto/pacto-operator-detected")
	if err != nil || o.Name != "pacto-operator" || workloadmanager.Detect(*o).Name != workloadmanager.ArgoCD {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := PactoRelease(t.Context(), dyn, "k8s:pacto/other-detected"); err == nil {
		t.Fatal("a missing Deployment read")
	}
	if _, err := PactoRelease(t.Context(), dyn, "detected.yaml"); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a file detection: %v", err)
	}
}
