package fleet

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestRepositoryKey: one comparable form of a repository URL: no scheme, no
// .git suffix, no trailing slash and a lowercase host; the path keeps its
// case.
func TestRepositoryKey(t *testing.T) {
	for in, want := range map[string]string{
		"https://GitHub.com/Acme/payments.git/": "github.com/Acme/payments",
		"https://GitHub.com/Acme/x.git/":        "github.com/Acme/x",
		"http://github.com/acme/payments":       "github.com/acme/payments",
		"github.com":                            "github.com",
		"GITHUB.COM":                            "github.com",
	} {
		if got := RepositoryKey(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// ciRepoSvc is one revision of a repository test fleet: its service, version,
// owner team and namespace (none for no target), its signature and the
// repository its pacto.inferred.yaml names.
type ciRepoSvc struct {
	name, version, team, ns string
	prov                    *BundleProvenance
	repo                    *contract.InferredSourceRepository
}

// ciRepoFleet builds a Kubernetes fleet of svcs.
func ciRepoFleet(t *testing.T, svcs ...ciRepoSvc) *Query {
	t.Helper()
	col := &Collection{}
	for _, s := range svcs {
		v := cmp.Or(s.version, "1.0.0")
		fsys := fstest.MapFS{}
		if s.repo != nil {
			rec, err := contract.ParseInferredRecord(recordOf(nil))
			if err != nil {
				t.Fatal(err)
			}
			rec.Declaration = &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: ana, Repository: s.repo}
			fsys["deploy/app.yaml"] = &fstest.MapFile{Data: []byte(recordManifest)}
			fsys[contract.InferredRecordFile] = &fstest.MapFile{Data: rec.Marshal()}
		}
		c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: s.name, Version: v, Owner: contract.Owner{Team: cmp.Or(s.team, "billing")}}}
		digest := "sha256:" + s.name + "-" + v
		col.Revisions = append(col.Revisions, RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fsys}, Digest: digest, Provenance: s.prov})
		if s.ns != "" {
			col.Targets = append(col.Targets, RawTarget{Scope: s.ns, Kind: SourceKindKubernetes, Name: s.name, Service: s.name, Digest: digest, Compliance: StatusCompliant})
		}
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("k8s", SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

const (
	ghIssuer   = "https://token.actions.githubusercontent.com"
	v2Signer   = "https://github.com/" + PactoActionsWorkflow + "@0123abcd"
	acmeX      = "https://github.com/Acme/x"
	acmeXKey   = "github.com/Acme/x"
	invoiceURL = "https://github.com/acme/invoices"
)

// ciRepoSigned is a verified CI signature of repo by signer.
func ciRepoSigned(repo, signer string) *BundleProvenance {
	return &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Source: "rule", Signer: signer, Issuer: ghIssuer, SignerRepository: repo, SignerWorkflow: repo + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRef: "refs/heads/main"},
		Signers: []VerifiedSigner{{Subject: signer, Issuer: ghIssuer, Class: "ci"}}}
}

func ownWorkflow(repo string) string { return repo + "/.github/workflows/release.yml@refs/heads/main" }

func unsignedProv() *BundleProvenance {
	return &BundleProvenance{Signature: BundleSignature{Status: SignatureUnsigned}}
}

func personSigned() *BundleProvenance {
	return &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Source: "pin", Signer: "ana@acme.com", Issuer: "https://idp"},
		Signers: []VerifiedSigner{{Subject: "ana@acme.com", Issuer: "https://idp", Class: "human"}}}
}

func named(url, rung string) *contract.InferredSourceRepository {
	return &contract.InferredSourceRepository{URL: url, Rung: rung, Folder: ".", FolderRung: contract.FolderRungDefault}
}

// repoList lists the repositories of q under f.
func repoList(t *testing.T, q *Query, f EntityFilter) *EntityList {
	t.Helper()
	f.Kinds = []EntityKind{KindRepository}
	l, err := q.Entities(f)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// oneRepo is the only repository of q.
func oneRepo(t *testing.T, q *Query) EntityRef {
	t.Helper()
	l := repoList(t, q, EntityFilter{})
	if len(l.Entities) != 1 {
		t.Fatalf("repositories = %+v", l.Entities)
	}
	return l.Entities[0]
}

func TestRepositoryFromAttestedPublish(t *testing.T) {
	r := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)}))
	f := r.RepositoryFacts
	if r.Key != acmeXKey || r.Label != "x" || r.Secondary != "github.com/Acme" || f.Provenance != ProvenanceAttested || f.ServicesTotal != 1 || f.Services[0] != "invoices" {
		t.Fatalf("repository = %+v %+v", r, f)
	}
	if !slices.Equal(f.Owners, []string{"team:billing"}) || f.Gap {
		t.Errorf("owners %v gap %v", f.Owners, f.Gap)
	}
}

func TestRepositoryFromInferredRecord(t *testing.T) {
	r := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungImageLabel)}))
	f := r.RepositoryFacts
	if r.Key != "github.com/acme/invoices" || f.Provenance != ProvenanceInferred || !slices.Equal(f.Rungs, []string{contract.RepositoryRungImageLabel}) {
		t.Fatalf("repository = %+v %+v", r, f)
	}
	if f.Caller != CallerNone || !f.Gap {
		t.Errorf("an unsigned service naming its repository: caller %s gap %v", f.Caller, f.Gap)
	}
}

func TestRepositoryAttestedWinsOverInferred(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "refunds", ns: "shop", prov: unsignedProv(), repo: named(acmeX, contract.RepositoryRungGiven)})
	f := oneRepo(t, q).RepositoryFacts
	if f.Provenance != ProvenanceAttested || f.ServicesTotal != 2 || f.Caller != CallerOld || f.Gap {
		t.Fatalf("facts = %+v", f)
	}
}

func TestRepositoryInferredOnlyIsMutedNotAttested(t *testing.T) {
	f := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", repo: named(invoiceURL, contract.RepositoryRungMap)})).RepositoryFacts
	if f.Provenance != ProvenanceInferred {
		t.Fatalf("an inferred repository reads %s", f.Provenance)
	}
}

func TestInferredRepositoryHasNoCaller(t *testing.T) {
	for _, prov := range []*BundleProvenance{nil, unsignedProv(), personSigned()} {
		f := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: prov, repo: named(invoiceURL, contract.RepositoryRungGitOps)})).RepositoryFacts
		if f.Caller == CallerWorkflow || f.Caller == CallerOld {
			t.Errorf("an inferred repository reads connected: %+v", f)
		}
	}
}

func TestPactoActionsCallerIsOld(t *testing.T) {
	for _, signer := range []string{
		"https://github.com/" + PactoActionsWorkflow + "@0123abcdef0123abcdef0123abcdef0123abcdef",
		"https://github.com/" + PactoActionsWorkflow + "@refs/tags/v2.0.0",
		"https://github.com/trianalab/PACTO-ACTIONS/.github/workflows/release.yml@refs/heads/main",
	} {
		f := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, signer)})).RepositoryFacts
		if f.Caller != CallerOld || !strings.Contains(f.CallerReason, CallerOldNextStep) {
			t.Errorf("%s: caller %s: %s", signer, f.Caller, f.CallerReason)
		}
	}
}

func TestOwnWorkflowCallerIsWorkflow(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", version: "1.0.0", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "invoices", version: "1.1.0", prov: ciRepoSigned(acmeX, ownWorkflow(acmeX))})
	if f := oneRepo(t, q).RepositoryFacts; f.Caller != CallerWorkflow || !strings.Contains(f.CallerReason, "repository itself") {
		t.Fatalf("the newest publish decides: %s %s", f.Caller, f.CallerReason)
	}
	other := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, ownWorkflow("https://github.com/acme/other"))})
	if f := oneRepo(t, other).RepositoryFacts; f.Caller != CallerUnknown {
		t.Errorf("another repository's workflow reads %s", f.Caller)
	}
}

func TestCallerUnknownForGitLab(t *testing.T) {
	gl := ciRepoSigned("https://gitlab.com/acme/x", "https://gitlab.com/acme/x//.gitlab-ci.yml@refs/heads/main")
	f := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: gl})).RepositoryFacts
	if f.Caller != CallerUnknown || f.Gap {
		t.Fatalf("a GitLab certificate reads %s (gap %v)", f.Caller, f.Gap)
	}
}

func TestCallerNoneWithoutAttestedPublish(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", version: "1.0.0", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungGiven)},
		ciRepoSvc{name: "invoices", version: "1.1.0", prov: personSigned()})
	if f := oneRepo(t, q).RepositoryFacts; f.Caller != CallerNone || !f.Gap || f.CallerReason == "" {
		t.Fatalf("a checked absence: %+v", f)
	}
}

func TestCallerUnknownWithoutSignatureCheck(t *testing.T) {
	for name, prov := range map[string]*BundleProvenance{
		"no check":   nil,
		"unverified": {Signature: BundleSignature{Status: SignatureUnverified}},
		"unknown":    {Signature: BundleSignature{Status: SignatureUnknown}},
	} {
		q := ciRepoFleet(t,
			ciRepoSvc{name: "invoices", version: "1.0.0", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungGiven)},
			ciRepoSvc{name: "invoices", version: "1.1.0", prov: prov})
		if f := oneRepo(t, q).RepositoryFacts; f.Caller != CallerUnknown || f.Gap {
			t.Errorf("%s: caller %s gap %v", name, f.Caller, f.Gap)
		}
	}
}

func TestRepositoryCaseVariantsMerge(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "refunds", ns: "shop", prov: unsignedProv(), repo: named("https://github.com/acme/x", contract.RepositoryRungImageLabel)})
	r := oneRepo(t, q)
	if r.Key != acmeXKey || r.RepositoryFacts.Caller != CallerOld || r.RepositoryFacts.Gap || r.RepositoryFacts.ServicesTotal != 2 {
		t.Fatalf("case variants = %+v %+v", r, r.RepositoryFacts)
	}
	if l := repoList(t, q, EntityFilter{Repository: "https://github.com/ACME/X.git"}); l.Total != 1 {
		t.Errorf("the filter folds case on github.com: %d", l.Total)
	}
	other := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned("https://git.acme.internal/Acme/x", "https://git.acme.internal/ci")},
		ciRepoSvc{name: "refunds", ns: "shop", prov: unsignedProv(), repo: named("https://git.acme.internal/acme/x", contract.RepositoryRungImageLabel)})
	if l := repoList(t, other, EntityFilter{}); l.Total != 2 {
		t.Errorf("an unknown host keeps path case: %d", l.Total)
	}
}

func TestRepositoriesPartialWhenServicesHaveNoRepository(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "reports", ns: "shop", prov: unsignedProv()},
		ciRepoSvc{name: "ledger", ns: "shop"})
	l := repoList(t, q, EntityFilter{})
	if l.Meta.Completeness != CompletenessPartial || !hasLimitation(l.Meta.Limitations, LimitationRepositoryUnknownForServices) || len(q.ServicesWithoutRepository()) != 2 {
		t.Fatalf("meta %+v tally %+v", l.Meta, l.Aggregate.Repositories)
	}
	d, err := q.EntityDetail(KindRepository, acmeXKey)
	if err != nil || d.Meta.Completeness != CompletenessPartial {
		t.Fatalf("detail %+v %v", d, err)
	}
	all := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)})
	if l := repoList(t, all, EntityFilter{}); hasLimitation(l.Meta.Limitations, LimitationRepositoryUnknownForServices) {
		t.Error("every service has a repository, yet the answer says otherwise")
	}
}

func TestRepositoryServicesAndOwnersBounded(t *testing.T) {
	var svcs []ciRepoSvc
	for i := range 7 {
		svcs = append(svcs, ciRepoSvc{name: fmt.Sprintf("svc-%d", i), team: fmt.Sprintf("team-%d", i), ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)})
	}
	r := oneRepo(t, ciRepoFleet(t, svcs...))
	if f := r.RepositoryFacts; len(f.Services) != maxRepositoryPreview || f.ServicesTotal != 7 || len(f.Owners) != maxRepositoryPreview || r.Services != 7 {
		t.Fatalf("facts = %+v", f)
	}
}

// filterFleet: x (v2, billing), invoices (inferred gap, payments) and gl
// (GitLab, billing).
func filterFleet(t *testing.T) *Query {
	return ciRepoFleet(t,
		ciRepoSvc{name: "web", team: "billing", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "invoices", team: "payments", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungImageLabel)},
		ciRepoSvc{name: "gl", team: "billing", ns: "shop", prov: ciRepoSigned("https://gitlab.com/acme/gl", "https://gitlab.com/acme/gl//.gitlab-ci.yml@refs/heads/main")})
}

func TestRepositoryFilters(t *testing.T) {
	q := filterFleet(t)
	keys := func(l *EntityList) []string {
		var out []string
		for _, r := range l.Entities {
			out = append(out, r.Key)
		}
		return out
	}
	for name, c := range map[string]struct {
		f    EntityFilter
		want []string
	}{
		"repository": {EntityFilter{Repository: invoiceURL}, []string{"github.com/acme/invoices"}},
		"caller":     {EntityFilter{Caller: CallerUnknown}, []string{"gitlab.com/acme/gl"}},
		"plan":       {EntityFilter{Plan: PlanUnknown}, []string{acmeXKey, "github.com/acme/invoices", "gitlab.com/acme/gl"}},
		"plan clear": {EntityFilter{Plan: PlanClear}, nil},
		"noCI":       {EntityFilter{NoCI: true}, []string{"github.com/acme/invoices"}},
		"owner key":  {EntityFilter{OwnerKey: "team:billing"}, []string{acmeXKey, "gitlab.com/acme/gl"}},
		"owner":      {EntityFilter{Owner: "pay"}, []string{"github.com/acme/invoices"}},
		"text":       {EntityFilter{Text: "gitlab"}, []string{"gitlab.com/acme/gl"}},
		"attested":   {EntityFilter{Declaration: DeclarationDeclared}, []string{acmeXKey, "gitlab.com/acme/gl"}},
		"inferred":   {EntityFilter{Declaration: DeclarationInferred}, []string{"github.com/acme/invoices"}},
	} {
		if got := keys(repoList(t, q, c.f)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	svc, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindService, KindRevision}, Repository: acmeXKey})
	if err != nil || svc.Total != 2 || svc.Entities[1].Key != "web" || svc.Entities[0].ParentService != "web" {
		t.Fatalf("services and revisions of a repository = %+v %v", svc.Entities, err)
	}
	for _, bad := range []EntityFilter{
		{Kinds: []EntityKind{KindRepository}, Caller: "v3"},
		{Kinds: []EntityKind{KindRepository}, Plan: "green"},
		{Kinds: []EntityKind{KindService}, Caller: CallerOld},
		{Kinds: []EntityKind{KindService}, NoCI: true},
		{Kinds: []EntityKind{KindOwner}, Repository: acmeXKey},
		{Kinds: []EntityKind{KindRepository}, Repository: "x\x00"},
	} {
		if _, err := q.Entities(bad); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestRepositoryAggregate(t *testing.T) {
	agg := repoList(t, filterFleet(t), EntityFilter{}).Aggregate.Repositories
	want := RepositoryTally{ByCaller: CallerTally{Old: 1, None: 1, Unknown: 1}, ByPlan: PlanTally{Unknown: 3}, Attested: 2, Inferred: 1}
	if agg == nil || *agg != want {
		t.Fatalf("tally = %+v", agg)
	}
	if l, _ := filterFleet(t).Entities(EntityFilter{}); l.Aggregate.Repositories != nil {
		t.Error("a listing without repositories tallies them")
	}
}

func TestRepositoryKindNotInDefaultListing(t *testing.T) {
	q := filterFleet(t)
	for _, f := range []EntityFilter{{}, {Kinds: ListKinds("", EntityFilter{})}} {
		l, err := q.Entities(f)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(l.Entities, func(r EntityRef) bool { return r.Kind == KindRepository }) {
			t.Fatalf("the default listing holds repositories: %+v", f)
		}
	}
	if got := ListKinds("", EntityFilter{NoCI: true}); !slices.Equal(got, []EntityKind{KindRepository}) {
		t.Errorf("ListKinds(noCI) = %v", got)
	}
}

// shopViewer is what a caller who may read only shop and the cluster scope sees.
func shopViewer(q *Query) *Query {
	return q.Restrict(anyCluster(func(ns string) bool { return ns == "shop" || ns == "" }), anyClusterKind(func(string, string) bool { return true }))
}

func TestRepositoryHiddenServicesCounted(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "web", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "vault", ns: "secret", prov: ciRepoSigned(acmeX, v2Signer)})
	r := oneRepo(t, shopViewer(q))
	b, _ := json.Marshal(r)
	if f := r.RepositoryFacts; f.ServicesTotal != 1 || f.HiddenServices != 1 || strings.Contains(string(b), "vault") {
		t.Fatalf("restricted row = %s", b)
	}
	if f := oneRepo(t, q).RepositoryFacts; f.HiddenServices != 0 || f.ServicesTotal != 2 {
		t.Errorf("unrestricted = %+v", f)
	}
}

func TestRepositoryAllHiddenIsGoneAndCounted(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "web", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "vault", ns: "secret", prov: ciRepoSigned("https://github.com/acme/vault", v2Signer)})
	r := shopViewer(q)
	l := repoList(t, r, EntityFilter{})
	if l.Total != 1 || l.Hidden != 1 || l.Entities[0].Key != acmeXKey {
		t.Fatalf("list = %+v", l)
	}
	if _, err := r.EntityDetail(KindRepository, "github.com/acme/vault"); err == nil {
		t.Error("a hidden repository has a detail")
	}
	// Restricting twice keeps the count.
	if l := repoList(t, r.Restrict(anyCluster(func(string) bool { return false }), anyClusterKind(nil)), EntityFilter{}); l.Hidden != 2 || l.Total != 0 {
		t.Errorf("after two restrictions: total %d hidden %d", l.Total, l.Hidden)
	}
}

func TestRepositoryGitOpsRungHiddenWhenGitOpsUnreadable(t *testing.T) {
	q := declFleet(t, repoOpts(t))
	if l := repoList(t, q, EntityFilter{}); l.Total != 1 || l.Entities[0].Key != "github.com/acme/newsletter" {
		t.Fatalf("unrestricted = %+v", l.Entities)
	}
	noArgo := q.Restrict(anyCluster(func(string) bool { return true }), anyClusterKind(func(ns, _ string) bool { return ns != "argocd" }))
	l := repoList(t, noArgo, EntityFilter{})
	if b, _ := json.Marshal(l); l.Total != 0 || strings.Contains(string(b), "acme/newsletter") || l.Hidden != 1 {
		t.Fatalf("a viewer who may not list the GitOps objects sees the repository: %s", b)
	}
}

func TestRepositoryPlanUnknownWithoutRuns(t *testing.T) {
	r := oneRepo(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)}))
	if r.Status != PlanUnknown || r.RepositoryFacts.Plan.State != PlanUnknown {
		t.Fatalf("plan = %+v", r.RepositoryFacts.Plan)
	}
	l := repoList(t, ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)}), EntityFilter{})
	if !hasLimitation(l.Meta.Limitations, LimitationRunRecordsNotConfigured) || l.Meta.Completeness != CompletenessComplete {
		t.Errorf("meta = %+v", l.Meta)
	}
}

func TestEntityDetailRepositoryNotFound(t *testing.T) {
	q := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)})
	for _, key := range []string{"", "github.com/acme/nope"} {
		var nf *NotFoundError
		if _, err := q.EntityDetail(KindRepository, key); !errors.As(err, &nf) {
			t.Errorf("%q: %v", key, err)
		}
	}
	d, err := q.EntityDetail(KindRepository, "https://github.com/acme/x.git")
	if err != nil || d.Entity.Key != acmeXKey || d.Entity.RepositoryFacts == nil {
		t.Fatalf("detail = %+v %v", d, err)
	}
}

func TestRepositoryAnswersImmutable(t *testing.T) {
	q := filterFleet(t)
	l1 := repoList(t, q, EntityFilter{})
	want := mustJSON(t, l1)
	for i := range l1.Entities {
		f := l1.Entities[i].RepositoryFacts
		f.Services[0], f.Owners[0], f.Caller = "hacked", "hacked", "hacked"
		if len(f.Rungs) > 0 {
			f.Rungs[0] = "hacked"
		}
	}
	if got := mustJSON(t, repoList(t, q, EntityFilter{})); got != want {
		t.Error("mutating a repository list changed a later answer")
	}
}

// TestRepositoryMixedKindsAndOrphans: a repository filter drops the kinds it
// does not apply to, the tally counts only repository rows and a revision
// with no service (or a service listing a revision the snapshot lacks)
// names no repository.
func TestRepositoryMixedKindsAndOrphans(t *testing.T) {
	q := filterFleet(t)
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindRepository, KindService, KindTarget}, Repository: acmeXKey})
	if err != nil || l.Total != 2 || l.Aggregate.Repositories.Attested != 1 || l.Aggregate.ServiceCompliance.Total() != 1 {
		t.Fatalf("mixed = %+v %v", l, err)
	}
	snap := &FleetSnapshot{
		Services:  map[ServiceKey]*ServiceRecord{"web": {Key: "web", Revisions: []RevisionKey{"web@gone", "web@1"}}},
		Revisions: map[RevisionKey]*ContractRevision{"orphan@1": {Key: "orphan@1", ServiceKey: "orphan", Provenance: ciRepoSigned(acmeX, v2Signer)}, "web@1": {Key: "web@1", ServiceKey: "web", Record: &contract.InferredRecord{Declaration: &contract.InferredDeclaration{Repository: named(invoiceURL, contract.RepositoryRungGiven)}}, Provenance: unsignedProv()}},
	}
	idx := buildRepositoryIndex(snap)
	if len(idx) != 1 || idx["github.com/acme/invoices"].caller != CallerNone {
		t.Fatalf("index = %+v", idx)
	}
}

// TestRepositoryAudience (R11-01): a team scope keeps only the repositories of
// its own services, so a team's "repositories with no CI" never counts the
// fleet's.
func TestRepositoryAudience(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", team: "billing", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "orders", team: "shop", ns: "shop", prov: ciRepoSigned("https://github.com/Acme/orders", v2Signer)})
	if n := len(repoList(t, q, EntityFilter{}).Entities); n != 2 {
		t.Fatalf("fleet repositories = %d, want 2", n)
	}
	l := repoList(t, q, EntityFilter{Audience: &Audience{OwnerKeys: []string{"team:billing"}}})
	if len(l.Entities) != 1 || l.Entities[0].Key != acmeXKey {
		t.Fatalf("billing repositories = %+v", l.Entities)
	}
}
