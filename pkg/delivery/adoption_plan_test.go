package delivery

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

var adoptNow = time.Date(2026, 11, 24, 10, 7, 12, 0, time.UTC)

const bundleDigest = "sha256:9f2c000000000000000000000000000000000000000000000000000000000000"

var deployYAML = "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: api\nspec:\n  replicas: 2\n"

// argoInput is the UX of the plan's Goal: Application payments in namespace payments on
// a Git source, its signed bundle applying the same Deployment.
func argoInput(t *testing.T) AdoptionInput {
	t.Helper()
	bundle := InspectArtifact(ArgoCDContentMediaType, tgz(t, map[string]string{"deploy.yaml": deployYAML}), ManifestTarget{Namespace: "payments"}, BuiltinScope)
	live := ManifestObject{Kind: "Deployment", Namespace: "payments", Name: "api"}
	return AdoptionInput{
		Object: DeclaredObject{Kind: KindApplication, Namespace: "payments", Name: "payments"}, Step: AdoptionOCI,
		Obj: map[string]any{"metadata": map[string]any{"annotations": map[string]any{AnnotationGate: "impact"}},
			"spec": map[string]any{"project": "payments", "source": map[string]any{"repoURL": "https://git.acme.internal/payments.git", "targetRevision": "main", "path": "deploy/"}}},
		Service: "payments", StageNamespace: "payments", ProjectSourceRepos: []string{"https://git.acme.internal/*", "oci://ghcr.io/acme/*"}, ProjectRead: true,
		Candidate: &AdoptionCandidate{URL: "ghcr.io/acme/payments-deploy", Digest: bundleDigest, Version: "1.4.0", Publisher: "acme-ci", Signed: true},
		Live:      []ManifestObject{live},
		LiveDocs: func(ManifestObject) (map[string]any, bool) {
			return map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "api", "namespace": "payments", "uid": "u"},
				"spec": map[string]any{"replicas": int64(2), "strategy": map[string]any{"type": "RollingUpdate"}}, "status": map[string]any{}}, true
		},
		Bundle: &bundle, DeliveryOn: true, Environment: "staging", Now: adoptNow,
	}
}

func planCodes(p AdoptionPlan) []refusal.Code {
	var out []refusal.Code
	for _, r := range p.Refusals {
		out = append(out, r.Code)
	}
	return out
}

func TestPlanAdoptionArgoGitToOCI(t *testing.T) {
	p := PlanAdoption(argoInput(t))
	want := AdoptionPlan{
		Declaration: "add pacto.trianalab.io/delivery: oci to Application payments in namespace payments",
		Patch:       p.Patch,
		Object:      DeclaredObject{Kind: KindApplication, Namespace: "payments", Name: "payments"}, Step: AdoptionOCI,
		Stage: "payments-staging",
		Source: &SourceSwitch{From: SourceRef{Kind: "git", URL: "https://git.acme.internal/payments.git", Revision: "main", Path: "deploy/"},
			To: SourceRef{Kind: "oci", URL: "oci://ghcr.io/acme/payments-deploy", Revision: bundleDigest, Path: "."}},
		Publisher: "acme-ci",
		Objects:   &ObjectsDiff{Unchanged: 1, Completeness: "complete"},
		Project:   "allowed",
		Impact:    "clear",
		Approval:  "1 person (production follows in its own Stage)",
		Applier:   "Argo CD (unchanged)",
		Revert:    "publish a revert (pacto block plan adoption/payments --step revert); Pacto plans the return to the git source",
		AsOf:      "2026-11-24T10:07:12Z", Completeness: "complete",
	}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("got  %+v\nwant %+v", p, want)
	}
	if p.Objects.Line() != "0 added, 0 removed, 0 changed, 0 unknown (complete)" || !strings.Contains(p.Patch, "pacto.trianalab.io/delivery: oci") {
		t.Fatal(p.Objects.Line(), p.Patch)
	}
}

func TestPlanAdoptionFluxGitRepositoryToOCIRepository(t *testing.T) {
	in := argoInput(t)
	in.Object = DeclaredObject{Kind: KindKustomization, Namespace: "payments", Name: "payments"}
	in.Obj = map[string]any{"spec": map[string]any{"sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}, "path": "./deploy"}}
	in.Source = map[string]any{"spec": map[string]any{"url": "https://git.acme.internal/payments.git", "ref": map[string]any{"branch": "main"}}}
	p := PlanAdoption(in)
	if p.Applier != "Flux (unchanged)" || p.Source.From != (SourceRef{Kind: "git", URL: "https://git.acme.internal/payments.git", Revision: "main", Path: "./deploy"}) ||
		p.Source.To.Path != "./" || p.Project != "" || len(p.Refusals) != 0 || p.Completeness != "complete" {
		t.Fatalf("%+v", p)
	}
	// A HelmRelease names its chart; an unread GitRepository leaves the
	// source unknown.
	in.Object.Kind, in.Source = KindHelmRelease, nil
	in.Obj = map[string]any{"spec": map[string]any{"chart": map[string]any{"spec": map[string]any{"chart": "payments"}}}}
	if p := PlanAdoption(in); p.Source.From.Chart != "payments" || p.Source.From.URL != "" {
		t.Fatalf("%+v", p.Source)
	}
	if got := gitRevision(map[string]any{"spec": map[string]any{"ref": map[string]any{"tag": "v1"}}}); got != "v1" || gitRevision(nil) != "" {
		t.Fatal(got)
	}
}

func TestPlanAdoptionRefusesParentOwnedSource(t *testing.T) {
	in := argoInput(t)
	in.Parent = &workloadmanager.Manager{Name: workloadmanager.ArgoCD, Product: "Argo CD", OwnerKind: "Application", OwnerNamespace: "argocd", OwnerName: "root", Evidence: "tracking annotation"}
	p := PlanAdoption(in)
	if !slices.Equal(planCodes(p), []refusal.Code{refusal.SourceOwnedByParent}) || !strings.Contains(p.Refusals[0].CLI, "Application root in namespace argocd") {
		t.Fatalf("%+v", p.Refusals)
	}
	for _, want := range []string{"repoURL: oci://ghcr.io/acme/payments-deploy", "targetRevision: " + bundleDigest, ApplyRefLabel + ": payments-staging",
		"---", "name: root", "/spec/source/targetRevision", "RespectIgnoreDifferences=true"} {
		if !strings.Contains(p.Commit, want) {
			t.Errorf("parent patch lacks %q:\n%s", want, p.Commit)
		}
	}
	// A Flux parent gets the child's patch alone: the promoter moves the
	// pointer, not the Kustomization.
	in.Object, in.Obj = DeclaredObject{Kind: KindKustomization, Namespace: "payments", Name: "payments"}, map[string]any{}
	in.Parent = &workloadmanager.Manager{Name: workloadmanager.FluxKustomization, Product: "Flux", OwnerKind: "Kustomization", OwnerNamespace: "flux-system", OwnerName: "flux-system"}
	if p := PlanAdoption(in); strings.Contains(p.Commit, "---") || !strings.Contains(p.Commit, "kind: OCIRepository") {
		t.Fatal(p.Commit)
	}
	in.Object.Kind = KindHelmRelease
	if p := PlanAdoption(in); !strings.Contains(p.Commit, "chartRef") {
		t.Fatal(p.Commit)
	}
}

func TestPlanAdoptionRefusesControlPlaneNamespace(t *testing.T) {
	in := argoInput(t)
	in.Object.Namespace = "argocd"
	p := PlanAdoption(in)
	if !slices.Equal(planCodes(p), []refusal.Code{refusal.ApplierOutsideStageNamespace}) || p.Refusals[0].Closest != "payments" ||
		!strings.Contains(p.Commit, "namespace: payments") {
		t.Fatalf("%+v %s", p.Refusals, p.Commit)
	}
}

func TestPlanAdoptionKeepsAcceptedValueFiles(t *testing.T) {
	in := argoInput(t)
	in.Obj["spec"].(map[string]any)["source"].(map[string]any)["helm"] = map[string]any{"valueFiles": []any{"values-staging.yaml"}}
	in.Values = ValuesSelection{File: "values-staging.yaml", Form: FormHelmValues}
	if p := PlanAdoption(in); p.Values != "values-staging.yaml (kept)" || len(p.Refusals) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestPlanAdoptionRefusesUnmediatedSource(t *testing.T) {
	in := argoInput(t)
	in.Values = ValuesSelection{File: "values-prod.yaml", Form: FormHelmValues, Problem: "Application payments selects values-prod.yaml, and the Stage delivers environment staging"}
	if p := PlanAdoption(in); !slices.Equal(planCodes(p), []refusal.Code{refusal.SourceNotMediated}) {
		t.Fatalf("%+v", p.Refusals)
	}
	in = argoInput(t)
	in.Obj["spec"].(map[string]any)["source"].(map[string]any)["helm"] = map[string]any{"parameters": []any{}}
	in.Obj["spec"].(map[string]any)["sources"] = []any{}
	if p := PlanAdoption(in); !slices.Equal(planCodes(p), []refusal.Code{refusal.SourceNotMediated}) || p.Refusals[0].Path != "spec.sources" ||
		!strings.Contains(p.Refusals[0].Message, "spec.source.helm.parameters") {
		t.Fatalf("%+v", p.Refusals)
	}
}

func TestPlanAdoptionNeedsSignedBundle(t *testing.T) {
	in := argoInput(t)
	in.Candidate.Signed = false
	if p := PlanAdoption(in); !slices.Equal(planCodes(p), []refusal.Code{refusal.NoSignedBundle}) || !strings.Contains(p.Refusals[0].CLI, "with pacto ci --publish") {
		t.Fatalf("%+v", p.Refusals)
	}
	in.Candidate, in.Bundle = nil, nil
	p := PlanAdoption(in)
	if !slices.Equal(planCodes(p), []refusal.Code{refusal.NoSignedBundle}) || p.Impact != "unknown" || p.Completeness != "partial" || p.Objects.Completeness != "partial" {
		t.Fatalf("%+v", p)
	}
	// A reader that cannot verify publishers leaves the bundle unknown: no
	// refusal, a partial plan and an approver told who reads it.
	in.CandidateUnread = "the operator reads the signed bundle"
	p = PlanAdoption(in)
	if len(p.Refusals) != 0 || p.Impact != "unknown" || p.Completeness != "partial" || p.Publisher != "" || !strings.HasSuffix(p.Approval, "; the operator reads the signed bundle") {
		t.Fatalf("%+v", p)
	}
}

func TestPlanAdoptionReadOnlyProfile(t *testing.T) {
	in := argoInput(t)
	in.ReadOnly = true
	if p := PlanAdoption(in); !slices.Equal(planCodes(p), []refusal.Code{refusal.ReadOnlyProfile}) {
		t.Fatalf("%+v", p.Refusals)
	}
	in.ReadOnly, in.DeliveryOn = false, false
	if p := PlanAdoption(in); !slices.Equal(planCodes(p), []refusal.Code{refusal.DeliveryNotEnabled}) {
		t.Fatalf("%+v", p.Refusals)
	}
}

func TestPlanAdoptionRevertRestoresRecordedSource(t *testing.T) {
	in := argoInput(t)
	in.Step = AdoptionGate
	in.Obj = map[string]any{"metadata": map[string]any{"annotations": map[string]any{AnnotationDelivery: "oci", AnnotationGate: "impact"}},
		"spec": map[string]any{"source": map[string]any{"repoURL": "oci://ghcr.io/acme/payments-deploy", "targetRevision": bundleDigest, "path": "."}}}
	rec := SourceRef{Kind: "git", URL: "https://git.acme.internal/payments.git", Revision: "main", Path: "deploy/"}
	in.Recorded = &rec
	p := PlanAdoption(in)
	if p.Source.To != rec || p.Source.From.Kind != "oci" || p.Approval != "1 person" || p.Objects.AddedCount+p.Objects.RemovedCount != 0 ||
		p.Objects.Completeness != "partial" || !strings.HasPrefix(p.Declaration, "remove pacto.trianalab.io/delivery from") || len(p.Refusals) != 0 {
		t.Fatalf("%+v", p)
	}
	// With a parent, the way back is the inverse patch.
	in.Parent = &workloadmanager.Manager{Name: workloadmanager.ArgoCD, OwnerKind: "Application", OwnerNamespace: "argocd", OwnerName: "root"}
	if p := PlanAdoption(in); strings.Contains(p.Commit, "---") || !strings.Contains(p.Commit, "repoURL: https://git.acme.internal/payments.git") ||
		!strings.Contains(p.Commit, ApplyRefLabel+": null") {
		t.Fatal(p.Commit)
	}
	switched := map[string]any{"annotations": map[string]any{AnnotationDelivery: "oci"}}
	in.Object.Kind = KindKustomization
	in.Obj = map[string]any{"metadata": switched, "spec": map[string]any{"sourceRef": map[string]any{"kind": "OCIRepository"}}}
	if p := PlanAdoption(in); strings.Contains(p.Commit, "sourceRef") {
		t.Fatal(p.Commit)
	}
	// Nothing recorded: a person names the source.
	in.Parent, in.Recorded, in.Object.Kind = nil, nil, KindHelmRelease
	in.Obj = map[string]any{"metadata": switched, "spec": map[string]any{"chartRef": map[string]any{"kind": "OCIRepository"}}}
	if p := PlanAdoption(in); p.Completeness != "partial" || !strings.Contains(p.Approval, "Pacto recorded none") {
		t.Fatalf("%+v", p)
	}
}

func TestPlanAdoptionProductionNamesReadiness(t *testing.T) {
	in := argoInput(t)
	in.Production, in.Environment = true, "production"
	if p := PlanAdoption(in); !strings.Contains(p.Approval, "readiness at or above minScore") || p.Stage != "payments-production" {
		t.Fatalf("%+v", p)
	}
}

func TestPlanAdoptionRefusesCredentialedURL(t *testing.T) {
	for _, u := range []string{"https://token@git.acme.internal/p.git", "https://u:p@git.acme.internal/p.git", "https://git.acme.internal/p.git?token=x",
		"https://git.acme.internal/p.git#frag", "ssh://git:pw@host/p.git", "%zz@host?x"} {
		in := argoInput(t)
		in.Obj["spec"].(map[string]any)["source"].(map[string]any)["repoURL"] = u
		if p := PlanAdoption(in); !slices.Contains(planCodes(p), refusal.SourceURLHasCredentials) {
			t.Errorf("%s: %+v", u, p.Refusals)
		}
	}
	for _, u := range []string{"git@github.com:acme/p.git", "ssh://git@host/p.git", "https://git.acme.internal/p.git"} {
		if credentialed(u) {
			t.Errorf("%s read as credentialed", u)
		}
	}
}

func TestPlanAdoptionRefusesRepoOutsideProject(t *testing.T) {
	in := argoInput(t)
	in.ProjectSourceRepos = []string{"https://git.acme.internal/*"}
	if p := PlanAdoption(in); !slices.Equal(planCodes(p), []refusal.Code{refusal.SourceNotAllowedByProject}) {
		t.Fatalf("%+v", p.Refusals)
	}
	for repos, want := range map[string]bool{"*": true, "ghcr.io/acme/payments-deploy": true, "oci://ghcr.io/ac?e/*": true,
		"*,!oci://ghcr.io/acme/*": false, "": false} {
		if got := projectAllows(strings.Split(repos, ","), "oci://ghcr.io/acme/payments-deploy"); got != want {
			t.Errorf("%q: %v", repos, got)
		}
	}
}

func TestPlanAdoptionUnreadableProjectIsUnknown(t *testing.T) {
	in := argoInput(t)
	in.ProjectRead = false
	p := PlanAdoption(in)
	if p.Project != "unknown" || p.Completeness != "partial" || !strings.Contains(p.Approval, "checks that the AppProject allows oci://ghcr.io/acme/payments-deploy") {
		t.Fatalf("%+v", p)
	}
}

func TestPlanAdoptionGateSwitchesNothing(t *testing.T) {
	in := argoInput(t)
	in.Obj = map[string]any{}
	in.Step = AdoptionGate
	p := PlanAdoption(in)
	if p.Source != nil || p.Objects != nil || len(p.Refusals) != 0 || p.Declaration != "add pacto.trianalab.io/gate: impact to Application payments in namespace payments" ||
		p.Revert != "publish a revert; the gate stops" {
		t.Fatalf("%+v", p)
	}
	in.Step = AdoptionObserve
	in.Obj = map[string]any{"metadata": map[string]any{"annotations": map[string]any{AnnotationGate: "impact"}}}
	if p := PlanAdoption(in); p.Declaration != "remove pacto.trianalab.io/gate and pacto.trianalab.io/delivery from Application payments in namespace payments" ||
		p.Revert != "publish the gate step again" {
		t.Fatalf("%+v", p)
	}
	in.Step = AdoptionGate
	if p := PlanAdoption(in); p.Declaration != "unchanged on Application payments in namespace payments" {
		t.Fatal(p.Declaration)
	}
	// An object that already applies from OCI, which Pacto never switched,
	// takes the gate and its revert with delivery off: neither moves a source.
	in.DeliveryOn = false
	for kind, spec := range map[string]map[string]any{
		KindApplication:   {"source": map[string]any{"repoURL": "oci://ghcr.io/acme/payments-deploy"}},
		KindKustomization: {"sourceRef": map[string]any{"kind": "OCIRepository"}},
		KindHelmRelease:   {"chartRef": map[string]any{"kind": "OCIRepository"}},
	} {
		in.Object.Kind = kind
		for step, annotations := range map[AdoptionStep]map[string]any{AdoptionGate: {}, AdoptionObserve: {AnnotationGate: "impact"}} {
			in.Step, in.Obj = step, map[string]any{"metadata": map[string]any{"annotations": annotations}, "spec": spec}
			if p := PlanAdoption(in); p.Source != nil || len(p.Refusals) != 0 {
				t.Fatalf("%s %s: %+v", kind, step, p)
			}
		}
	}
	// The live inventory unread leaves the diff partial.
	in = argoInput(t)
	in.Live, in.LiveDocs = nil, nil
	if p := PlanAdoption(in); p.Objects.Completeness != "partial" || p.Completeness != "partial" {
		t.Fatalf("%+v", p.Objects)
	}
}

// TestPlanAdoptionReleaseOfASwitchedSourceReturns: once its declaration is
// gone, an object the operator switched to OCI (it recorded the source)
// still plans the return to that source; one that applied from OCI before
// Pacto, with nothing recorded, takes the gate and switches nothing.
func TestPlanAdoptionReleaseOfASwitchedSourceReturns(t *testing.T) {
	in := argoInput(t)
	in.Step = AdoptionObserve
	in.Obj = map[string]any{"spec": map[string]any{"source": map[string]any{"repoURL": "oci://ghcr.io/acme/payments-deploy", "targetRevision": bundleDigest, "path": "."}}}
	rec := SourceRef{Kind: "git", URL: "https://git.acme.internal/payments.git", Revision: "main", Path: "deploy/"}
	in.Recorded = &rec
	if p := PlanAdoption(in); p.Source == nil || p.Source.To != rec || p.Source.From.Kind != "oci" {
		t.Fatalf("a released switch plans no return: %+v", p.Source)
	}
	in.Recorded = nil
	if p := PlanAdoption(in); p.Source != nil {
		t.Fatalf("an object that applied from OCI before Pacto moves a source: %+v", p.Source)
	}
}

// Every declaration sentence names its object as NamedIn reads it, and no
// other object: a switch's reason is that sentence, and the CLI finds the
// switch of an object by it, so the words that write it and the words that
// read it can never drift apart.
func TestDeclarationSentenceIsNamedIn(t *testing.T) {
	steps := []AdoptionStep{AdoptionObserve, AdoptionGate, AdoptionOCI}
	for _, o := range []DeclaredObject{{Kind: KindApplication, Namespace: "payments", Name: "payments"}, {Kind: KindKustomization, Namespace: "flux-system", Name: "a"}} {
		other := o
		other.Name += "-other"
		for _, current := range steps {
			for _, step := range steps {
				s := declarationSentence(o, current, step)
				if !o.NamedIn(s) || other.NamedIn(s) {
					t.Errorf("%s -> %s: %q names %v: %t, %v: %t", current, step, s, o, o.NamedIn(s), other, other.NamedIn(s))
				}
			}
		}
	}
}
