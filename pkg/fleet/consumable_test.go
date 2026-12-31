package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

const csmDomain = "ghcr.io/acme"

// csmRev is name at version, a workload provider of offering published at
// csmDomain, with prov as its signature check.
func csmRev(name, version, offering string, prov *BundleProvenance) RawRevision {
	c := svc24(name, version, offering)
	c.Workload = contract.WorkloadService
	r := ociRev(csmDomain, c, nil)
	r.Provenance, r.ResolvedRef = prov, "oci://"+csmDomain+"/"+name+"@"+r.Digest // read where team t owns the repository
	return r
}

// acmeOwner is the immutable owner id acme's CI certificates attest and the
// test policies name (sourceOwnerId).
const acmeOwner = "1001"

// csmProv is a signature check of status by source, signed by the CI
// workflow of the provider.
func csmProv(status, source string) *BundleProvenance {
	return &BundleProvenance{Signature: BundleSignature{Status: status, Source: source, SignerRepository: "github.com/acme/pg", SignerWorkflow: "github.com/acme/pg/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "301", SignerRepositoryOwnerID: acmeOwner, SignerRef: "refs/heads/main",
		Signer: "https://github.com/acme/pg/.github/workflows/publish.yml@refs/heads/main", Issuer: "https://token.actions.githubusercontent.com"}, Source: "oci"}
}

// csmRule is a check a CI publisher rule accepted, for the source
// repository the certificate attests.
func csmRule() *BundleProvenance {
	p := csmProv(SignatureVerified, "rule")
	p.Signature.SignerRepository = "github.com/acme/pg"
	return p
}

// csmFleet builds an OCI source of revs with the signer policy given,
// anaPolicy (team t owns csmDomain and the acme source repositories) for
// nil.
func csmFleet(t *testing.T, policy *DeclarationSignerPolicy, revs ...RawRevision) *Query {
	t.Helper()
	if policy == nil {
		policy = anaPolicy()
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, DeclarationSigners: policy},
		NewMemorySource("oci", "oci", &Collection{Revisions: revs}))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

// consumableList is q's consumable offering list.
func consumableList(t *testing.T, q *Query) *EntityList {
	t.Helper()
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// csmLimitations is l's limitations of code.
func csmLimitations(l *EntityList, code string) []Limitation {
	return slices.DeleteFunc(slices.Clone(l.Meta.Limitations), func(x Limitation) bool { return x.Code != code })
}

// wantExcluded asserts l lists nothing, one limitation of code names
// offering and its message holds want, and the completeness.
func wantExcluded(t *testing.T, l *EntityList, code, offering, want string, completeness Completeness) {
	t.Helper()
	lims := csmLimitations(l, code)
	if len(l.Entities) != 0 || len(lims) != 1 || !strings.Contains(lims[0].Message, offering) || !strings.Contains(lims[0].Message, want) {
		t.Errorf("entities %+v, %s limitations %+v, want %q", l.Entities, code, lims, want)
	}
	if l.Meta.Completeness != completeness {
		t.Errorf("completeness = %s, want %s", l.Meta.Completeness, completeness)
	}
}

// wantProvider asserts l lists one offering with one provider accepted as
// how by publisher.
func wantProvider(t *testing.T, l *EntityList, how, publisher string) ConsumableProvider {
	t.Helper()
	if len(l.Entities) != 1 || l.Entities[0].Consumable == nil || len(l.Entities[0].Consumable.Providers) != 1 {
		t.Fatalf("entities = %+v", l.Entities)
	}
	p := l.Entities[0].Consumable.Providers[0]
	if p.Acceptance != how || p.Publisher != publisher {
		t.Errorf("provider = %+v, want %s by %s", p, how, publisher)
	}
	return p
}

// csmDeclRev is a declaration of postgresql by asker, provenance prov.
func csmDeclRev(t *testing.T, asker contract.InferredSigner, prov *BundleProvenance) RawRevision {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "pg", Version: "17.0.0", Offering: "postgresql", Owner: contract.Owner{Team: "t"}},
		Workload: contract.WorkloadService}
	fsys := fstest.MapFS{"deploy/app.yaml": {Data: []byte(recordManifest)}, contract.InferredRecordFile: {Data: declaredRecord(t, contract.DeclarationDeclared, asker)}}
	r := ociRev(csmDomain, c, fsys)
	r.Provenance, r.ResolvedRef = prov, "oci://"+csmDomain+"/pg@"+r.Digest // read where team t owns the repository
	return r
}

func TestConsumableDeclarationAccepted(t *testing.T) {
	p := wantProvider(t, consumableList(t, csmFleet(t, anaPolicy(), csmDeclRev(t, ana, anaSigned()))), AcceptanceDeclaration, anaSubject)
	if p.Version != "17.0.0" || p.Digest != testDigest(csmDomain, "pg", "17.0.0") || p.Lifecycle != LifecycleSupported || p.Snippet == nil ||
		p.Service.Key != string(NewServiceKeyDomain(csmDomain, "pg")) || p.Revision.Kind != KindRevision {
		t.Errorf("provider = %+v", p)
	}
}

func TestConsumablePublisherRuleAccepted(t *testing.T) {
	// A pin is a Stage's, never an offering's (app-applies-pins-operator-does-not).
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureVerified, "pin"))))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "never an offering", CompletenessComplete)
	for _, source := range []string{"rule", "policy", "release"} {
		t.Run(source, func(t *testing.T) {
			l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureVerified, source))))
			wantProvider(t, l, AcceptancePublisher, csmRule().Signature.Signer)
			if l.Meta.Completeness != CompletenessComplete || len(csmLimitations(l, LimitationOfferingNotAccepted)) != 0 {
				t.Errorf("meta = %+v", l.Meta)
			}
		})
	}
}

func TestConsumableOperatorSignatureNeverAccepts(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnverified, SignatureSourceOperator))))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "operator", CompletenessComplete)
	// every offering left out: the list names the listing that shows the catalog (cold test r16 C23)
	if lims := csmLimitations(l, LimitationNoneConsumable); len(lims) != 1 || lims[0].Message != NoneConsumable {
		t.Errorf("no listing named: %+v", l.Meta.Limitations)
	}
}

func TestConsumableInferredRuleIsUnknownAndPartial(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnknown, "inferred"))))
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", "no installation publisher rule was read", CompletenessPartial)
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", fixPublisherRule, CompletenessPartial)
}

func TestConsumableUnverifiedSignatureNotAccepted(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnverified, "rule"))))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "its signature is unverified", CompletenessComplete)
	// A verified signer no rule, pin, policy or release covers.
	l = consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureVerified, "none"))))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "covers its signer", CompletenessComplete)
}

// TestConsumableUntrustedKeyNotAccepted: a copy signed with a publisher's
// key the installation does not hold names the key yet is known not
// accepted, never unknown: no acceptance source covers a key.
func TestConsumableUntrustedKeyNotAccepted(t *testing.T) {
	prov := csmProv(SignatureUnknown, "none")
	prov.Signature.Signer, prov.Signature.Issuer = strings.Repeat("ab", 32), ""
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", prov)))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "claims a signature by the public key abababababab, which is not verified", CompletenessComplete)
	// The hint is the bundle's own claim: a rule, pin or policy source beside
	// it, as a forged answer would carry, accepts nothing.
	for _, src := range publisherSources {
		prov.Signature.Source = src
		l = consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", prov)))
		wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "which is not verified", CompletenessComplete)
	}
}

func TestConsumableUnsignedNotAccepted(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnsigned, "none"))))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "not accepted: 1 provider of an offering you may see (postgresql: its signature is unsigned)", CompletenessComplete)
}

func TestConsumableDeclarationRefusedNotAccepted(t *testing.T) {
	pol := &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `[^@]+@example\.com`}}, InteractiveIssuers: []string{anaIssuer}}
	// The dropped cluster facts make the snapshot partial; the list keeps it.
	q := csmFleet(t, pol, csmDeclRev(t, ana, anaSigned()))
	wantExcluded(t, consumableList(t, q), LimitationOfferingNotAccepted, "postgresql", "matches none of the subjects", q.snap.Completeness)
}

func TestConsumableDeclarationUnmatchedNotAccepted(t *testing.T) {
	prov := anaSigned()
	prov.Signers[0].Subject = "bob@acme.com"
	q := csmFleet(t, anaPolicy(), csmDeclRev(t, ana, prov))
	wantExcluded(t, consumableList(t, q), LimitationOfferingNotAccepted, "postgresql", "no signature this reader verified names its declarer as a person", q.snap.Completeness)
}

func TestConsumableUncheckedIsUnknownAndPartial(t *testing.T) {
	statusUnknown := anaSigned()
	statusUnknown.Signature.Status = SignatureUnknown
	// Each cause carries its own fix: the signature-source advice only when
	// no source checked signatures.
	for name, c := range map[string]struct {
		rev RawRevision
		fix string
	}{
		"declaration, no provenance":  {csmDeclRev(t, ana, nil), fixSignatureSource},
		"declaration, status unknown": {csmDeclRev(t, ana, statusUnknown), fixSignatureAgain},
		"plain, no provenance":        {csmRev("pg", "17.0.0", "postgresql", nil), fixSignatureSource},
		"plain, status unknown":       {csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnknown, "rule")), fixSignatureAgain},
	} {
		t.Run(name, func(t *testing.T) {
			l := consumableList(t, csmFleet(t, anaPolicy(), c.rev))
			wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", "unknown; "+c.fix, CompletenessPartial)
		})
	}
}

func TestConsumableNoSignerPolicyIsUnknownAndPartial(t *testing.T) {
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmDeclRev(t, ana, anaSigned())}}))
	if err != nil {
		t.Fatal(err)
	}
	l := consumableList(t, NewQuery(snap))
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", noSignerPolicy, CompletenessPartial)
	// The fix is the signer policy's, never the signature-source advice.
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", "installation signer rule", CompletenessPartial)
}

func TestConsumableUnreadSignerPolicyIsUnknownAndPartial(t *testing.T) {
	l := consumableList(t, csmFleet(t, &DeclarationSignerPolicy{Unread: "forbidden"}, csmDeclRev(t, ana, anaSigned())))
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", "could not be read (forbidden)", CompletenessPartial)
}

// csmUnreadable is pg at version, a revision that does not validate.
func csmUnreadable(t *testing.T, version string) RawRevision {
	t.Helper()
	y := strings.NewReplacer("name: bad-svc", "name: pg\n  offering: postgresql", "version: 1.0.0", "version: "+version).Replace(invalidYAML)
	c := mustParse(t, y)
	return RawRevision{Bundle: &contract.Bundle{Contract: c, RawYAML: []byte(y), FS: fstest.MapFS{}}, Domain: csmDomain,
		RequestedRef: "oci://" + csmDomain + "/pg:" + version, Digest: testDigest(csmDomain, "pg", version), Provenance: csmRule()}
}

func TestConsumableNewestUnreadableIsUnknown(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "16.1.0", "postgresql", csmRule()), csmUnreadable(t, "17.0.0")))
	// A revision that failed validation is invalid, never "could not be read".
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", "newest revision is invalid), so a missing offering means unknown; "+fixValidRevision, CompletenessPartial)
	if ex := unreadableNewest(&ContractRevision{}); ex.why != "its newest revision could not be read" || ex.fix != fixValidRevision {
		t.Errorf("unread newest = %+v", ex)
	}
	// No readable revision at all: a target reports the offering.
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmUnreadable(t, "17.0.0")}}),
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{
			{Scope: "db", Kind: SourceKindKubernetes, Name: "pg-0", Service: "pg", Domain: csmDomain, Offering: "postgresql"}}}))
	if err != nil {
		t.Fatal(err)
	}
	l = consumableList(t, NewQuery(snap))
	if len(csmLimitations(l, LimitationOfferingNotAccepted)) != 0 {
		t.Errorf("an unreadable provider was a known exclusion: %+v", l.Meta.Limitations)
	}
	wantExcluded(t, l, LimitationOfferingAcceptanceUnknown, "postgresql", "newest revision is invalid", CompletenessPartial)
}

func TestConsumableEmptyCompleteStaysComplete(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("web", "1.0.0", "", csmRule())))
	if len(l.Entities) != 0 || l.Meta.Completeness != CompletenessComplete || len(l.Meta.Limitations) != 0 {
		t.Errorf("list = %+v", l)
	}
}

func TestConsumableExcludesInferredService(t *testing.T) {
	q := csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmRule()))
	s := q.snap.Services[NewServiceKeyDomain(csmDomain, "pg")]
	s.Declaration = DeclarationInferred
	l := consumableList(t, q)
	if len(l.Entities) != 0 || len(l.Meta.Limitations) != 0 {
		t.Errorf("an inferred provider reached the rule: %+v", l)
	}
}

func TestConsumableExcludesObservedOnlyOffering(t *testing.T) {
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmRev("pg", "17.0.0", "", csmRule())}}),
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{
			{Scope: "db", Kind: SourceKindKubernetes, Name: "pg-0", Service: "pg", Domain: csmDomain, Offering: "postgresql"}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := NewQuery(snap)
	if s := q.snap.Services[NewServiceKeyDomain(csmDomain, "pg")]; s.OfferingProvenance != ProvenanceObserved {
		t.Fatalf("service = %+v", s)
	}
	wantExcluded(t, consumableList(t, q), LimitationOfferingNotAccepted, "postgresql", "only targets report the offering", CompletenessComplete)
	// A provider with no revision at all is known observed-only, never unknown.
	snap, err = Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{
			{Scope: "db", Kind: SourceKindKubernetes, Name: "pg-0", Service: "pg", Domain: csmDomain, Offering: "postgresql"}}}))
	if err != nil {
		t.Fatal(err)
	}
	l := consumableList(t, NewQuery(snap))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "only targets report the offering", snap.Completeness)
	if len(csmLimitations(l, LimitationOfferingAcceptanceUnknown)) != 0 {
		t.Errorf("a provider with no revision read unknown: %+v", l.Meta.Limitations)
	}
}

func TestConsumableSunsetExcludedDeprecatedListed(t *testing.T) {
	sunset := csmRev("pg", "17.0.0", "postgresql", csmRule())
	sunset.Bundle.Contract.Service.Lifecycle = &contract.InterfaceLifecycle{Deprecated: "2020-01-01", Sunset: "2021-01-01"}
	wantExcluded(t, consumableList(t, csmFleet(t, nil, sunset)), LimitationOfferingNotAccepted, "postgresql", "past the sunset date", CompletenessComplete)
	deprecated := csmRev("pg", "17.0.0", "postgresql", csmRule())
	deprecated.Bundle.Contract.Service.Lifecycle = &contract.InterfaceLifecycle{Deprecated: "2020-01-01"}
	if p := wantProvider(t, consumableList(t, csmFleet(t, nil, deprecated)), AcceptancePublisher, csmRule().Signature.Signer); p.Lifecycle != LifecycleDeprecated {
		t.Errorf("lifecycle = %s", p.Lifecycle)
	}
}

func TestConsumableNotPublishedExcluded(t *testing.T) {
	c := svc24("pg", "17.0.0", "postgresql")
	c.Workload = contract.WorkloadService
	local := RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:local", Provenance: csmRule()}
	q := buildDomainSnap(t, "local", &Collection{Revisions: []RawRevision{local}})
	wantExcluded(t, consumableList(t, q), LimitationOfferingNotAccepted, "postgresql", "no registry repository", CompletenessComplete)
}

// TestContributedOfferingNotAccepted: a signed contribution declaring
// an offering is an inferred service, never consumable, and a consumer's
// dependency on it stays unmet.
func TestContributedOfferingNotAccepted(t *testing.T) {
	rev := ctbRev("pg", ctbYAML("pg"), ctbRepo, "acme-idp", ctbRecord(), fixedNow().Add(-time.Hour))
	rev.Bundle.Contract.Service.Offering, rev.Bundle.Contract.Workload = "postgresql", contract.WorkloadService
	rev.Provenance = csmRule()
	consumer := svc24("app", "1.0.0", "")
	consumer.Dependencies = []contract.Dependency{{Name: "pg", Ref: "oci://" + ctbRepo + "/pg", Required: true, Compatibility: "^0.1.0"}}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, FreshnessWindow: 24 * time.Hour},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{ociRev(ctbRoot, consumer, nil)}}),
		NewMemorySource("evidence", SourceKindEvidenceHTTP, &Collection{Revisions: []RawRevision{rev}}))
	if err != nil {
		t.Fatal(err)
	}
	key := NewServiceKeyDomain(ctbRoot+"/pacto-inferred/acme-idp", "pg")
	if s := snap.Services[key]; s == nil || !s.Inferred() {
		t.Fatalf("contribution = %+v", s)
	}
	for _, r := range snap.Relationships {
		if r.ToService == key && r.Provenance == ProvenanceDeclared {
			t.Errorf("a declared dependency resolved to a contribution: %+v", r)
		}
	}
	if l := consumableList(t, NewQuery(snap)); len(l.Entities) != 0 {
		t.Errorf("a contributed offering is consumable: %+v", l.Entities)
	}
}

func TestConsumableNewestRevisionSpeaks(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "16.1.0", "postgresql", csmRule()), csmRev("pg", "17.0.0", "postgresql", nil)))
	if len(l.Entities) != 0 {
		t.Errorf("an older accepted version spoke for the newest: %+v", l.Entities)
	}
	l = consumableList(t, csmFleet(t, nil, csmRev("pg", "16.1.0", "postgresql", csmRule()), csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnsigned, "none"))))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "not accepted", CompletenessComplete)
}

func TestConsumableTwoProvidersOneRow(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil,
		csmRev("pg", "17.0.0", "postgresql", csmRule()), csmRev("pg-ha", "2.0.0", "postgresql", csmProv(SignatureUnsigned, "none")),
		csmRev("redis", "7.0.0", "redis", csmProv(SignatureUnsigned, "none"))))
	if len(l.Entities) != 1 || l.Entities[0].Key != "postgresql" || l.Entities[0].Consumable.ProvidersTotal != 1 || l.Entities[0].Consumable.ProvidersTruncated {
		t.Fatalf("entities = %+v", l.Entities)
	}
	lims := csmLimitations(l, LimitationOfferingNotAccepted)
	if len(lims) != 1 || !strings.HasPrefix(lims[0].Message, "Not consumable, not accepted: 2 providers of offerings you may see (postgresql: its signature is unsigned; redis: ") {
		t.Errorf("limitations = %+v", lims)
	}
}

func TestConsumableRestrictedViewHidesProviders(t *testing.T) {
	digest := testDigest(csmDomain, "pg", "17.0.0")
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, DeclarationSigners: anaPolicy()},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmRev("pg", "17.0.0", "postgresql", csmRule())}}),
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{
			{Scope: "secret", Kind: SourceKindKubernetes, Name: "pg-0", Service: "pg", Domain: csmDomain, Digest: digest, Compliance: StatusCompliant}}}))
	if err != nil {
		t.Fatal(err)
	}
	if l := consumableList(t, NewQuery(snap)); len(l.Entities) != 1 {
		t.Fatalf("unrestricted = %+v", l.Entities)
	}
	l := consumableList(t, NewQuery(snap).Restrict(anyCluster(func(ns string) bool { return ns != "secret" }), anyClusterKind(nil)))
	blob, _ := json.Marshal(l)
	if len(l.Entities) != 0 || strings.Contains(string(blob), `"pg`) || len(csmLimitations(l, LimitationOfferingNotAccepted))+len(csmLimitations(l, LimitationOfferingAcceptanceUnknown)) != 0 {
		t.Errorf("the hidden provider leaks: %s", blob)
	}
}

// TestConsumableRevisionsHiddenIsUnknown: a view that dropped some of a
// provider's revisions may have dropped its newest, so the provider reads
// acceptance-unknown, never consumable at the newest the view kept. Today
// only a golden path loses revisions to a view, and a golden path provides
// no offering, so the test marks the drop by hand.
func TestConsumableRevisionsHiddenIsUnknown(t *testing.T) {
	q := csmFleet(t, nil, csmRev("pg", "16.1.0", "postgresql", csmRule()))
	if l := consumableList(t, q); len(l.Entities) != 1 {
		t.Fatalf("unrestricted = %+v", l.Entities)
	}
	q.snap.revisionsHidden = map[ServiceKey]bool{NewServiceKeyDomain(csmDomain, "pg"): true}
	wantExcluded(t, consumableList(t, q), LimitationOfferingAcceptanceUnknown, "postgresql", "outside your view), so a missing offering means unknown; "+fixWholeView, CompletenessPartial)
}

// TestConsumableUnknownGroupedByFix: two causes of acceptance-unknown are
// two limitations, each with its own fix.
func TestConsumableUnknownGroupedByFix(t *testing.T) {
	l := consumableList(t, csmFleet(t, nil, csmRev("pg", "17.0.0", "postgresql", csmProv(SignatureUnknown, "inferred")), csmRev("redis", "7.0.0", "redis", nil)))
	lims := csmLimitations(l, LimitationOfferingAcceptanceUnknown)
	if len(lims) != 2 || !strings.HasSuffix(lims[0].Message, fixPublisherRule) || !strings.Contains(lims[0].Message, "postgresql") ||
		!strings.HasSuffix(lims[1].Message, fixSignatureSource) || !strings.Contains(lims[1].Message, "redis") {
		t.Errorf("limitations = %+v", lims)
	}
}

// TestConsumableNothingToConsumeIsNotUnpublished: a published provider
// whose newest revision declares nothing a consumer references is not told
// to publish.
func TestConsumableNothingToConsumeIsNotUnpublished(t *testing.T) {
	rev := csmRev("pg", "17.0.0", "postgresql", csmRule())
	rev.Bundle.Contract.Workload = ""
	l := consumableList(t, csmFleet(t, nil, rev))
	wantExcluded(t, l, LimitationOfferingNotAccepted, "postgresql", "declares nothing a consumer references", CompletenessComplete)
	if strings.Contains(l.Meta.Limitations[0].Message, "registry") {
		t.Errorf("told to publish a published provider: %+v", l.Meta.Limitations)
	}
}

func TestConsumableProvidersBounded(t *testing.T) {
	var revs []RawRevision
	for i := range 12 {
		revs = append(revs, csmRev(fmt.Sprintf("pg-%02d", i), "17.0.0", "postgresql", csmRule()))
	}
	c := consumableList(t, csmFleet(t, nil, revs...)).Entities[0].Consumable
	if len(c.Providers) != MaxConsumableProviders || c.ProvidersTotal != 12 || !c.ProvidersTruncated || !strings.HasSuffix(c.Providers[0].Service.Key, "pg-00") {
		t.Errorf("consumable = %d providers, total %d, truncated %v", len(c.Providers), c.ProvidersTotal, c.ProvidersTruncated)
	}
	// A limitation names at most three offerings.
	if got := someNames([]string{"e", "d", "c", "b", "a"}); got != "a; b; c; 2 more" {
		t.Errorf("names = %q", got)
	}
	// An offering with several providers left out is named once.
	if got := someNames([]string{"b", "a", "b"}); got != "a; b" {
		t.Errorf("names = %q", got)
	}
	if got := providersOfOfferings(1); got != "1 provider of an offering you may see" {
		t.Errorf("one = %q", got)
	}
}

func TestConsumableRefusesOtherKind(t *testing.T) {
	for name, f := range map[string]EntityFilter{
		"no kinds":          {Consumable: true},
		"service":           {Kinds: []EntityKind{KindService}, Consumable: true},
		"offering, service": {Kinds: []EntityKind{KindOffering, KindService}, Consumable: true},
		"inferred":          {Kinds: []EntityKind{KindOffering}, Declaration: DeclarationInferred, Consumable: true},
	} {
		t.Run(name, func(t *testing.T) {
			var iq *InvalidQueryError
			if _, err := csmFleet(t, nil).Entities(f); !errors.As(err, &iq) || iq.Field != "consumable" {
				t.Errorf("err = %v", err)
			}
			// The reason names no CLI flag: MCP and HTTP callers read it too.
			if iq != nil && strings.Contains(iq.Reason, "--") {
				t.Errorf("reason names a flag: %q", iq.Reason)
			}
		})
	}
}

// entitiesGolden is offeringDetailFleet's offering list before
// EntityFilter.Consumable existed, plus the publisher mark (signature and
// publishers) every offering row carries since, and its provider's summary
// (cold test 2, M1).
const entitiesGolden = `{"meta":{"schemaVersion":"pacto.dev/fleet-product/v1","snapshotId":"sha256:830054d974ef9f27bd402b4bee737e064c873975a59a1a488fb848f8d34a716b","asOf":"2026-07-29T12:00:00Z","completeness":"complete","sources":[{"id":"src","kind":"oci","status":"available","lastSuccessfulSync":"2026-07-29T12:00:00Z","observedAt":"2026-07-29T12:00:00Z","revisionCount":5,"targetCount":1}],"sourceCounts":{"total":1,"available":1,"partial":0,"stale":0,"unavailable":0,"availableByKind":[{"kind":"oci","count":1}]},"externalCatalogs":[{"origin":"default","repository":"ghcr.io/trianalab/pacto/external-catalog","digest":"sha256:385565ae13db14c9acb82c882c5bdb85d6c48b79f621749c657a9284bf828b36","copy":"embedded","signature":"unknown","reason":"the embedded copy has not been checked against the registry"}]},"total":1,"count":1,"limit":100,"offset":0,"truncated":false,"entities":[{"kind":"offering","key":"shared-config","label":"shared-config","offering":"shared-config","summary":"Shared application configuration","offeringProvenance":"declared","owner":"platform","targets":1,"services":2,"signature":"unknown","lifecycle":"supported","hiddenProviders":0,"availability":"unknown","availabilityProvenance":"unknown","consumers":2,"hiddenConsumers":0,"publishers":["not checked"]}],"hidden":0,"aggregate":{"matched":1,"revisions":0,"targets":0,"owners":0,"sources":0,"domains":0,"serviceCompliance":{"compliant":0,"nonCompliant":0,"unknown":0,"warning":0,"invalid":0,"reference":0,"notEvaluated":0,"other":0,"staleCompliant":0},"targetCompliance":{"compliant":0,"nonCompliant":0,"unknown":0,"warning":0,"invalid":0,"reference":0,"notEvaluated":0,"other":0,"staleCompliant":0},"targetHealth":{"available":0,"degraded":0,"unavailable":0,"unknown":0,"notObserved":0},"ownership":{"consistent":0,"conflicting":0,"unowned":0,"unknown":0},"readiness":{"passing":0,"belowThreshold":0,"expired":0,"notDeclared":0},"knowledge":{"services":0,"described":0,"withGaps":0,"unknown":0,"gaps":{"noSummary":0,"noDomain":0,"noInterfaceDocs":0,"noReadiness":0,"notDeployed":0,"unverifiedCapability":0},"contractCompleteness":{"judged":0,"unknown":0,"fullyDescribed":0,"mostMissing":[]}},"offeringCount":1,"offeringPhases":{"requested":0,"provisioning":0,"ready":0,"failed":0,"deleting":0,"unknown":2,"readyUnsigned":0},"offeringPhaseConsumers":{"requested":0,"provisioning":0,"ready":0,"failed":0,"deleting":0,"unknown":2,"readyUnsigned":0},"origins":{"beyond":{"services":0,"nonCompliant":0},"unresolved":{"services":0,"nonCompliant":0},"none":{"services":0,"nonCompliant":0},"hidden":0}}}`

func TestEntitiesWithoutConsumableUnchanged(t *testing.T) {
	for _, f := range []EntityFilter{{Kinds: []EntityKind{KindOffering}}, {Kinds: []EntityKind{KindOffering}, Consumable: false}} {
		l, err := offeringDetailFleet(t).Entities(f)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := json.Marshal(l); string(b) != entitiesGolden {
			t.Errorf("offering list changed:\n%s", b)
		}
	}
}

// TestOfferingAcceptanceMatchesList: the export judges a revision as the
// consumable list does, for an accepted, a refused and an unknown one.
func TestOfferingAcceptanceMatchesList(t *testing.T) {
	how, publisher, reason, _, _ := OfferingAcceptance(nil, "", csmRule(), nil, anaPolicy(), DeclarationScope{Repository: csmDomain + "/pg", Service: "pg"})
	if how != AcceptancePublisher || publisher != csmRule().Signature.Signer || reason != "" {
		t.Errorf("accepted = %q %q %q", how, publisher, reason)
	}
	if _, _, reason, why, _ := OfferingAcceptance(nil, "", csmProv(SignatureUnverified, SignatureSourceOperator), nil, nil, DeclarationScope{}); reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "operator") {
		t.Errorf("operator-signed = %q %q", reason, why)
	}
	if _, _, reason, why, fix := OfferingAcceptance(nil, "", nil, nil, nil, DeclarationScope{}); reason != ConsumableExcludedAcceptanceUnknown || why != noSignatureCheck || fix != fixSignatureSource {
		t.Errorf("unchecked = %q %q %q", reason, why, fix)
	}
}

// TestOfferingAcceptanceJudgesTheDeclaration: a caller outside the fleet
// that passes the bundle's record and the installation signer policy gets
// the list's declaration verdict, and RevisionAcceptance judges a
// snapshot's revision under the policy it was built with.
func TestOfferingAcceptanceJudgesTheDeclaration(t *testing.T) {
	rec, err := contract.ParseInferredRecord(declaredRecord(t, contract.DeclarationDeclared, ana))
	if err != nil {
		t.Fatal(err)
	}
	if how, who, reason, _, _ := OfferingAcceptance(nil, "", anaSigned(), rec, anaPolicy(), teamT); how != AcceptanceDeclaration || who != anaSubject || reason != "" {
		t.Errorf("accepted = %q %q %q", how, who, reason)
	}
	if _, _, reason, why, fix := OfferingAcceptance(nil, "", anaSigned(), rec, nil, teamT); reason != ConsumableExcludedAcceptanceUnknown || why != noSignerPolicy || fix != fixSignerRule {
		t.Errorf("no policy = %q %q %q", reason, why, fix)
	}
	// A publisher rule's verified signer never stands in for the declarer:
	// a CI-signed bundle that claims ana's declaration is the publisher's.
	if how, who, _, _, _ := OfferingAcceptance(nil, "", csmRule(), rec, anaPolicy(), teamT); how != AcceptancePublisher || who == anaSubject {
		t.Errorf("CI-signed declaration = %q %q", how, who)
	}
	q := csmFleet(t, anaPolicy(), csmDeclRev(t, ana, anaSigned()))
	for _, rev := range q.snap.Revisions {
		if how, who, _, _, _ := q.snap.RevisionAcceptance(rev); how != AcceptanceDeclaration || who != anaSubject {
			t.Errorf("revision = %q %q", how, who)
		}
	}
}

// TestOfferingParameterCarriesTheServedName: a use's field says which name
// the service its value names must serve, so a form offers those services.
func TestOfferingParameterCarriesTheServedName(t *testing.T) {
	if p := offeringParameter("provisioning", schemax.Parameter{Path: "backend", Service: "otlp"}); p.Service != "otlp" || p.Path != "backend" {
		t.Fatalf("%+v", p)
	}
}
