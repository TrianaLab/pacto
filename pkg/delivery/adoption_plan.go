package delivery

import (
	"cmp"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// AdoptionInput is everything PlanAdoption reads, which the operator or the
// CLI read before: the declared object and the step asked for, the object as
// read (Obj), the reconciler that applies it from Git (Parent, nil for none),
// the namespace its Stage lives in, the AppProject's sourceRepos (Argo CD;
// ProjectRead false when it could not be read), the values the applier
// selects, the signed bundle of the version it runs (nil for none), the live
// objects it applies now with their documents, the bundle's inspection, and
// the installation (read-only profile, delivery on, the Stage's environment
// and whether the ladder marks it production).
type AdoptionInput struct {
	Object DeclaredObject
	Step   AdoptionStep
	Obj    map[string]any
	// Source is the object a Flux applier's sourceRef names (its
	// GitRepository), nil when it was not read.
	Source             map[string]any
	Parent             *workloadmanager.Manager
	Service            string
	StageNamespace     string
	ProjectSourceRepos []string
	ProjectRead        bool
	Values             ValuesSelection
	Candidate          *AdoptionCandidate
	// CandidateUnread says why the signed bundle was not read (a reader
	// that cannot verify publishers): the target stays unknown and refuses
	// nothing, and the approver is told the operator reads it.
	CandidateUnread string
	Live            []ManifestObject
	LiveDocs        func(ManifestObject) (map[string]any, bool)
	// LiveUnread says why the live objects are not all read (an inventory
	// Pacto may not list).
	LiveUnread []string
	Bundle     *ManifestInspection
	// Recorded is the source the operator recorded when it switched the
	// object to OCI: what a revert returns to. Nil when none is recorded.
	Recorded             *SourceRef
	ReadOnly, DeliveryOn bool
	Environment          string
	Production           bool
	Now                  time.Time
}

// AdoptionCandidate is the deploy artifact of the published version the
// application runs: its repository, digest, version and publisher, and
// whether an accepted publisher signed it.
type AdoptionCandidate struct {
	URL, Digest, Version, Publisher string
	Signed                          bool
}

// AdoptionPlan is the plan of one adoption step: the declaration to commit
// (a sentence and its patch), the Stage that carries the switch, the source
// switch (with the publisher who signed its bundle), the objects diff, the AppProject check, impact, who approves, the
// applier, how to revert, the open adopt or release Operation that carries
// it (Operation, once the operator raised one), the YAML to commit instead when Pacto may not
// switch the object itself (Commit), and why it refuses.
type AdoptionPlan struct {
	Declaration  string             `json:"declaration"`
	Patch        string             `json:"patch"`
	Object       DeclaredObject     `json:"object"`
	Step         AdoptionStep       `json:"step"`
	Stage        string             `json:"stage,omitempty"`
	Operation    string             `json:"operation,omitempty"`
	Source       *SourceSwitch      `json:"source,omitempty"`
	Publisher    string             `json:"publisher,omitempty"`
	Values       string             `json:"values,omitempty"`
	Objects      *ObjectsDiff       `json:"objects,omitempty"`
	Project      string             `json:"project,omitempty"`
	Impact       string             `json:"impact,omitempty"`
	Approval     string             `json:"approval,omitempty"`
	Applier      string             `json:"applier"`
	Revert       string             `json:"revert"`
	Commit       string             `json:"commit,omitempty"`
	Refusals     []*refusal.Refusal `json:"refusals,omitempty"`
	AsOf         string             `json:"asOf"`
	Completeness string             `json:"completeness"`
}

// The words of an AdoptionPlan.
const (
	projectAllowed = "allowed"
	unknownWord    = "unknown"
	impactClear    = "clear"
)

// adoptionCheck is one refusal check of PlanAdoption, in its order.
type adoptionCheck func(in AdoptionInput, p *AdoptionPlan)

// adoptionChecks are the refusals of a source switch, in the order a person
// fixes them.
var adoptionChecks = []adoptionCheck{checkReadOnly, checkDeliveryOn, checkParent, checkStageNamespace,
	checkCredentials, checkMediated, checkSigned, checkProject}

// PlanAdoption turns what the operator or the CLI read into the plan of one
// adoption step. It is pure. The gate step switches nothing; the OCI step
// switches the source to the signed bundle of the version that runs, and a
// step back from OCI (delivery: oci) returns to the recorded source. Anything
// Pacto could not read leaves the plan partial and asks a person, never clears.
func PlanAdoption(in AdoptionInput) AdoptionPlan {
	current, _, _ := ParseDeclaration(in.Object, annotationsOf(in.Obj), false, false)
	p := AdoptionPlan{Object: in.Object, Step: in.Step, Patch: DeclarationPatch(in.Object, in.Step),
		Declaration: declarationSentence(in.Object, current, in.Step), Applier: applierName(in.Object.Kind) + " (unchanged)",
		AsOf: in.Now.UTC().Format(time.RFC3339), Completeness: string(fleet.CompletenessComplete)}
	switch {
	case in.Step == AdoptionOCI:
		planSwitch(in, &p)
		p.Revert = "publish a revert (pacto block plan adoption/" + in.Object.Name + " --step revert); Pacto plans the return to the " + p.Source.From.Kind + " source"
	case (current == AdoptionOCI || in.Recorded != nil) && isOCI(in.Object.Kind, in.Obj):
		// Only a source Pacto switched has a way back (declared oci, or a
		// source the operator recorded when it switched, as on a release):
		// an object that already applies from OCI takes the gate and its
		// revert like any other.
		planReturn(in, &p)
		p.Revert = "publish the oci step again; Pacto plans the switch to the signed bundle"
	default:
		p.Revert = "publish a revert; the gate stops"
		if in.Step == AdoptionObserve {
			p.Revert = "publish the gate step again"
		}
		return p
	}
	for _, check := range adoptionChecks {
		check(in, &p)
	}
	if p.Objects != nil && p.Objects.Completeness != string(fleet.CompletenessComplete) || p.Project == unknownWord || p.Source.To.URL == "" {
		p.Completeness = string(fleet.CompletenessPartial)
	}
	return p
}

// planSwitch plans the switch to the signed bundle: a Stage, the source
// switch, the objects the bundle applies against the live ones, and one
// person's approval.
func planSwitch(in AdoptionInput, p *AdoptionPlan) {
	p.Stage = in.Service + "-" + in.Environment
	sw := SourceSwitch{From: sourceOf(in)}
	if c := in.Candidate; c != nil {
		path := "."
		if in.Object.Kind != KindApplication {
			path = "./"
		}
		sw.To = SourceRef{Kind: "oci", URL: "oci://" + strings.TrimPrefix(c.URL, "oci://"), Revision: c.Digest, Path: path}
		p.Impact = impactClear
		if c.Signed {
			p.Publisher = c.Publisher
		}
	} else {
		p.Impact = unknownWord
	}
	p.Source = &sw
	if in.Object.Kind == KindApplication && in.Values.Form == FormHelmValues && in.Values.Problem == "" {
		p.Values = in.Values.File + " (kept)"
	}
	to := DiffSide{Unread: []string{"the signed bundle was not inspected"}}
	if in.Bundle != nil {
		to = in.Bundle.Side()
	}
	d := DiffObjects(liveSide(in), to, false)
	p.Objects = &d
	p.Approval = "1 person (production follows in its own Stage)"
	if in.Production {
		p.Approval = "1 person, and readiness at or above minScore (pacto.readiness): " + in.Environment + " is production"
	}
}

// planReturn plans the return to the recorded source: what applies after it
// is in Git, which Pacto never reads, so the objects diff is unknown.
func planReturn(in AdoptionInput, p *AdoptionPlan) {
	p.Stage = in.Service + "-" + in.Environment
	sw := SourceSwitch{From: sourceOf(in)}
	if in.Recorded != nil {
		sw.To = *in.Recorded
	}
	p.Source = &sw
	p.Impact = impactClear
	d := DiffObjects(liveSide(in), DiffSide{Unread: []string{"Pacto does not read the " + cmp.Or(sw.To.Kind, "recorded") + " source"}}, false)
	p.Objects = &d
	p.Approval = "1 person"
	if in.Recorded == nil {
		p.Approval = "1 person, who names the source to return to: Pacto recorded none"
	}
}

// liveSide is the objects the application applies now.
func liveSide(in AdoptionInput) DiffSide {
	s := DiffSide{Objects: in.Live, Doc: in.LiveDocs, Unread: in.LiveUnread}
	if in.Live == nil && len(s.Unread) == 0 {
		s.Unread = []string{"the live inventory was not read"}
	}
	return s
}

// sourceOf is the source the object applies from now.
func sourceOf(in AdoptionInput) SourceRef {
	switch in.Object.Kind {
	case KindApplication:
		u := anypath.String(in.Obj, "spec", "source", "repoURL")
		return SourceRef{Kind: sourceKind(u), URL: u, Revision: anypath.String(in.Obj, "spec", "source", "targetRevision"),
			Path: anypath.String(in.Obj, "spec", "source", "path"), Chart: anypath.String(in.Obj, "spec", "source", "chart")}
	case KindHelmRelease:
		u := anypath.String(in.Source, "spec", "url")
		return SourceRef{Kind: sourceKind(u), URL: u, Revision: gitRevision(in.Source), Chart: anypath.String(in.Obj, "spec", "chart", "spec", "chart")}
	}
	u := anypath.String(in.Source, "spec", "url")
	return SourceRef{Kind: sourceKind(u), URL: u, Revision: gitRevision(in.Source), Path: anypath.String(in.Obj, "spec", "path")}
}

// sourceKind is oci for an oci:// URL, else git.
// ponytail: a Helm repository reads git; SourceRef knows only git and oci.
func sourceKind(u string) string {
	if strings.HasPrefix(u, "oci://") {
		return "oci"
	}
	return "git"
}

// gitRevision is the ref a Flux GitRepository follows.
func gitRevision(src map[string]any) string {
	for _, k := range []string{"commit", "tag", "semver", "name", "branch"} {
		if v := anypath.String(src, "spec", "ref", k); v != "" {
			return v
		}
	}
	return ""
}

// isOCI says whether the object already applies from Pacto's OCI pointer:
// an Argo CD oci:// source, or a Flux sourceRef to an OCIRepository.
func isOCI(kind string, obj map[string]any) bool {
	switch kind {
	case KindApplication:
		return strings.HasPrefix(anypath.String(obj, "spec", "source", "repoURL"), "oci://")
	case KindHelmRelease:
		return anypath.String(obj, "spec", "chartRef", "kind") == "OCIRepository"
	}
	return anypath.String(obj, "spec", "sourceRef", "kind") == "OCIRepository"
}

// annotationsOf is the annotations of obj.
func annotationsOf(obj map[string]any) map[string]string {
	out := map[string]string{}
	m, _ := anypath.Get(obj, "metadata", "annotations").(map[string]any)
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// declarationSentence says what the declaration of step changes on o, from
// the step it declares now.
func declarationSentence(o DeclaredObject, current, step AdoptionStep) string {
	what := " " + o.Words()
	switch {
	case step == current:
		return "unchanged on" + what
	case step == AdoptionOCI:
		return "add " + AnnotationDelivery + ": " + DeliveryOCI + " to" + what
	case step == AdoptionGate && current == AdoptionOCI:
		return "remove " + AnnotationDelivery + " from" + what + ", keep " + AnnotationGate + ": " + DeclaredGateImpact
	case step == AdoptionGate:
		return "add " + AnnotationGate + ": " + DeclaredGateImpact + " to" + what
	}
	return "remove " + AnnotationGate + " and " + AnnotationDelivery + " from" + what
}

// applierName is the tool that keeps applying an object of kind.
func applierName(kind string) string {
	if kind == KindApplication {
		return "Argo CD"
	}
	return "Flux"
}

// refuse appends the refusal of code to p.
func refuse(p *AdoptionPlan, code refusal.Code, path, format string, args ...any) *refusal.Refusal {
	r := refusal.New(code, path, fmt.Sprintf(format, args...)).WithSubject(p.Object.Words()) // refusal: words (every caller passes a format that opens with words)
	p.Refusals = append(p.Refusals, r)
	return r
}

func checkReadOnly(in AdoptionInput, p *AdoptionPlan) {
	if in.ReadOnly {
		_ = refuse(p, refusal.ReadOnlyProfile, "profile", "profile observe writes nothing outside the Pacto namespace, so the operator does not switch the source")
	}
}

func checkDeliveryOn(in AdoptionInput, p *AdoptionPlan) {
	if !in.ReadOnly && !in.DeliveryOn {
		_ = refuse(p, refusal.DeliveryNotEnabled, "delivery.enabled", "delivery is off, so nothing moves the source to the signed bundle")
	}
}

// checkParent refuses an object a parent applies from Git and prints what to
// commit in the parent instead: Pacto never writes Git and never fights the
// parent.
func checkParent(in AdoptionInput, p *AdoptionPlan) {
	if in.Parent == nil {
		return
	}
	parent := workloadmanager.Describe(*in.Parent)
	p.Commit = parentPatch(in, p)
	_ = refuse(p, refusal.SourceOwnedByParent, "spec.source", "The parent %s applies this object from Git, so Pacto does not change its source: commit the patch the plan prints in the parent", parent).
		WithCLI("commit the patch in " + parent + ", then plan again")
}

// parentPatch is what a person commits in the parent: the object with its
// declaration, its source switched and its apply-ref label (removed on the
// way back), and, for an Argo CD parent, the parent ignoring the digest the
// promoter writes.
func parentPatch(in AdoptionInput, p *AdoptionPlan) string {
	to := p.Source.To
	var delivery, stage any // removed on the way back
	if p.Step == AdoptionOCI {
		delivery, stage = DeliveryOCI, p.Stage
	}
	meta := map[string]any{"annotations": map[string]any{AnnotationDelivery: delivery}, "labels": map[string]any{ApplyRefLabel: stage}}
	spec := map[string]any{"path": to.Path}
	switch {
	case in.Object.Kind == KindApplication:
		spec = map[string]any{"source": map[string]any{"repoURL": to.URL, "targetRevision": to.Revision, "path": to.Path}}
	case p.Step != AdoptionOCI:
		// ponytail: the way back names the Flux path only; the recorded
		// source holds no GitRepository name for sourceRef.
	case in.Object.Kind == KindHelmRelease:
		spec = map[string]any{"chartRef": map[string]any{"kind": "OCIRepository", "name": p.Stage}}
	default:
		spec["sourceRef"] = map[string]any{"kind": "OCIRepository", "name": p.Stage}
	}
	out := objectYAML(in.Object, meta, spec)
	if in.Parent.Name != workloadmanager.ArgoCD || in.Object.Kind != KindApplication || p.Step != AdoptionOCI {
		return out
	}
	parent := DeclaredObject{Kind: KindApplication, Namespace: in.Parent.OwnerNamespace, Name: in.Parent.OwnerName}
	return out + "---\n" + objectYAML(parent, nil, map[string]any{
		"ignoreDifferences": []any{map[string]any{"group": "argoproj.io", "kind": KindApplication, "name": in.Object.Name,
			"namespace": in.Object.Namespace, "jsonPointers": []any{"/spec/source/targetRevision"}}},
		"syncPolicy": map[string]any{"syncOptions": []any{"RespectIgnoreDifferences=true"}}})
}

// checkStageNamespace refuses an applier outside the namespace its Stage
// lives in (the tenancy rule) and prints it moved there.
func checkStageNamespace(in AdoptionInput, p *AdoptionPlan) {
	if in.StageNamespace == "" || in.Object.Namespace == in.StageNamespace {
		return
	}
	moved := in.Object
	moved.Namespace = in.StageNamespace
	if p.Commit == "" {
		p.Commit = objectYAML(moved, nil, nil)
	}
	_ = refuse(p, refusal.ApplierOutsideStageNamespace, "metadata.namespace",
		"The %s lives in %s, and its Stage lives in %s, where the workload runs: move it there (Applications in any namespace for Argo CD)",
		in.Object.Kind, in.Object.Namespace, in.StageNamespace).WithClosest(in.StageNamespace)
}

// scpLike is a Git SSH address, user@host:path, whose user is the SSH login.
var scpLike = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:`)

func checkCredentials(in AdoptionInput, p *AdoptionPlan) {
	for _, s := range []struct{ path, url string }{{"source.from.url", p.Source.From.URL}, {"source.to.url", p.Source.To.URL}} {
		if credentialed(s.url) {
			_ = refuse(p, refusal.SourceURLHasCredentials, s.path, "the source URL carries a user, a query or a fragment, and the plan is signed into records that cannot be retracted")
		}
	}
}

// credentialed says whether u may carry a credential: a user (or password)
// on an HTTP URL, a password anywhere, a query or a fragment. The login of a
// Git SSH address is no credential.
func credentialed(u string) bool {
	if u == "" || scpLike.MatchString(u) {
		return false
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return strings.ContainsAny(u, "@?#")
	}
	_, password := parsed.User.Password()
	return password || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil && parsed.Scheme != "ssh"
}

// argoOverrides are the paths under an Application's spec.source that change
// what runs beyond the bytes the source names; an accepted values file is
// carried across the switch.
var argoOverrides = [][]string{{"kustomize", "images"}, {"kustomize", "patches"}, {"kustomize", "components"},
	{"helm", "parameters"}, {"helm", "values"}, {"helm", "valuesObject"}, {"helm", "fileParameters"}}

func checkMediated(in AdoptionInput, p *AdoptionPlan) {
	if in.Values.Problem != "" {
		_ = refuse(p, refusal.SourceNotMediated, "spec.source", "%s", in.Values.Problem) // refusal: words (Problem is a sentence)
		return
	}
	if in.Object.Kind != KindApplication {
		return
	}
	set := present(in.Obj, []string{"spec", "sources"})
	for _, o := range argoOverrides {
		set = append(set, present(in.Obj, append([]string{"spec", "source"}, o...))...)
	}
	if len(set) > 0 {
		_ = refuse(p, refusal.SourceNotMediated, set[0], "Application %s sets %s, which the signed bundle does not carry", in.Object.Name, strings.Join(set, ", "))
	}
}

func checkSigned(in AdoptionInput, p *AdoptionPlan) {
	if p.Step != AdoptionOCI {
		return
	}
	if in.Candidate == nil && in.CandidateUnread != "" {
		p.Approval += "; " + in.CandidateUnread
		return
	}
	if c := in.Candidate; c == nil || !c.Signed {
		_ = refuse(p, refusal.NoSignedBundle, "publish.deploy", "no deploy artifact of the version %s runs is signed by an accepted publisher", in.Service).
			WithCLI("publish the version " + in.Service + " runs with pacto ci --publish")
	}
}

// checkProject refuses an Argo CD switch the AppProject would not allow; an
// unread AppProject leaves the project unknown for the approver to check.
func checkProject(in AdoptionInput, p *AdoptionPlan) {
	if in.Object.Kind != KindApplication || p.Step != AdoptionOCI || p.Source.To.URL == "" {
		return
	}
	switch {
	case !in.ProjectRead:
		p.Project = unknownWord
		p.Approval += "; the approver checks that the AppProject allows " + p.Source.To.URL + ": Pacto could not read it"
	case projectAllows(in.ProjectSourceRepos, p.Source.To.URL):
		p.Project = projectAllowed
	default:
		_ = refuse(p, refusal.SourceNotAllowedByProject, "spec.sourceRepos", "the AppProject of Application %s does not allow %s", in.Object.Name, p.Source.To.URL).
			WithCLI("add " + p.Source.To.URL + " to the AppProject's sourceRepos, in Git")
	}
}

// projectAllows reads sourceRepos as Argo CD does: globs, where a leading !
// denies, and any deny wins.
func projectAllows(repos []string, u string) bool {
	allowed := false
	for _, r := range repos {
		deny := strings.HasPrefix(r, "!")
		if !glob(strings.TrimPrefix(r, "!"), u) && !glob(strings.TrimPrefix(r, "!"), strings.TrimPrefix(u, "oci://")) {
			continue
		}
		if deny {
			return false
		}
		allowed = true
	}
	return allowed
}

// glob matches s against pattern, where * matches any run and ? one
// character.
func glob(pattern, s string) bool {
	re := "^" + strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(pattern)) + "$"
	ok, _ := regexp.MatchString(re, s)
	return ok
}
