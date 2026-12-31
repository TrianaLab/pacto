package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ConsumableOffering is what an offering row of a consumable list carries:
// the providers a caller may consume, newest judged revision first. A false
// boolean is left off the wire, as every row keeps within its budget.
type ConsumableOffering struct {
	Providers          []ConsumableProvider `json:"providers" doc:"The providers of this offering a caller may consume, at most 10, by service key"`
	ProvidersTotal     int                  `json:"providersTotal" doc:"How many providers of this offering a caller may consume"`
	ProvidersTruncated bool                 `json:"providersTruncated,omitempty" doc:"More providers may be consumed than providers lists"`
}

// ConsumableProvider is one provider a caller may consume, judged at its
// newest revision: who accepted it and how to reference it. Service and
// Revision stay in Go for the CLI and the create path but are left off the
// wire, to keep the list within its budget: pacto_fleet_entity names both.
type ConsumableProvider struct {
	Service    EntityRef `json:"-"`
	Revision   EntityRef `json:"-"`
	Version    string    `json:"version"`
	Digest     string    `json:"digest" doc:"The bundle digest acceptance covers; run pacto lock to pin it"`
	Acceptance string    `json:"acceptance" enum:"declaration,publisher" doc:"How the revision is accepted: a person's verified declaration the installation signer policy allows, or a verified signer an installation publisher rule, pin, policy or the release signer covers"`
	Publisher  string    `json:"publisher" doc:"Who accepted it: the declaring person or the verified signer"`
	Lifecycle  string    `json:"lifecycle" enum:"supported,deprecated"`
	// Snippet is the provider's consume snippet (see [ConsumableSnippet]).
	Snippet *ConsumableSnippet `json:"snippet"`
	// Classes is the enum of the class property of a required configuration,
	// in schema order; empty when no schema declares one.
	Classes             []string              `json:"classes" doc:"The classes the offering provisions: the enum of the class property of a required configuration, at most 50"`
	ClassesTotal        int                   `json:"classesTotal" doc:"How many classes the class property allows"`
	ClassesTruncated    bool                  `json:"classesTruncated,omitempty" doc:"The class property allows more classes than classes lists"`
	Parameters          []OfferingParameter   `json:"parameters" doc:"The fields of the required configurations' closed schemas, at most 50, by configuration then path"`
	ParametersTotal     int                   `json:"parametersTotal"`
	ParametersTruncated bool                  `json:"parametersTruncated,omitempty"`
	SchemaPaths         []string              `json:"schemaPaths" doc:"The schema files the parameters come from, in the bundle that declares each"`
	Guarantees          []ConsumableGuarantee `json:"guarantees" doc:"The interfaces of the revision that declare guarantees; empty when it declares none"`
}

// ConsumableSnippet is a provider's [ConsumeSnippet] as a consumable row
// carries it: Entries stays in Go for the create path but is left off the
// wire, where YAML already renders it, to keep the list within its budget.
// pacto_fleet_entity carries the full snippet.
type ConsumableSnippet struct {
	Ref           string             `json:"ref"`
	Compatibility string             `json:"compatibility,omitempty"`
	Dependency    bool               `json:"dependency,omitempty"`
	Configuration bool               `json:"configuration,omitempty"`
	Policy        bool               `json:"policy,omitempty"`
	Entries       ConsumeEntries     `json:"-"`
	YAML          string             `json:"yaml"`
	ExposeUI      *ConsumeUIExposure `json:"exposeUI,omitempty"`
}

// OfferingParameter is one field a consumer sets in a required configuration
// of a consumable provider. A sensitive field carries no default and no enum.
type OfferingParameter struct {
	Configuration    string            `json:"configuration" doc:"The provider's configuration the field belongs to"`
	Path             string            `json:"path" doc:"The field's path in dot notation"`
	Type             string            `json:"type,omitempty"`
	Tier             string            `json:"tier" enum:"contract,tunable" doc:"contract: set once, the same in every environment; tunable: may change per environment within the bounds"`
	Required         bool              `json:"required,omitempty"`
	Enum             []any             `json:"enum,omitempty" doc:"The allowed values, at most 50"`
	EnumTotal        int               `json:"enumTotal,omitempty" doc:"How many values the schema allows"`
	Minimum          *float64          `json:"minimum,omitempty"`
	Maximum          *float64          `json:"maximum,omitempty"`
	ExclusiveMinimum *float64          `json:"exclusiveMinimum,omitempty"`
	ExclusiveMaximum *float64          `json:"exclusiveMaximum,omitempty"`
	MinLength        *int              `json:"minLength,omitempty"`
	MaxLength        *int              `json:"maxLength,omitempty"`
	Pattern          string            `json:"pattern,omitempty"`
	Default          any               `json:"default,omitempty"`
	Sensitive        bool              `json:"sensitive,omitempty" doc:"The field is writeOnly, holds a writeOnly field or sits under a writeOnly object"`
	Description      string            `json:"description,omitempty" doc:"The field's description in its schema"`
	Example          any               `json:"example,omitempty" doc:"The first of the field's schema examples"`
	Format           string            `json:"format,omitempty" doc:"The field's schema format, such as duration or hostname"`
	Dependency       string            `json:"dependency,omitempty" doc:"The offering another configuration of the same service must provide: the field's value is that configuration's name"`
	Labels           map[string]string `json:"labels,omitempty" doc:"The words a person reads for each allowed value (x-pacto-labels)"`
	Service          string            `json:"service,omitempty" doc:"The name another service must serve: the field's value names that service, such as a collector's backend naming a stack that serves otlp"`
	// AllowedList, Allowed and AllowedUnknown are set only on a field closed
	// against an installation list (x-pacto-allowed).
	AllowedList    string                   `json:"allowedList,omitempty" enum:"domains,issuers,identity-providers,models,storage-locations" doc:"The installation list the field's value must be in"`
	Allowed        []AllowedPerInstallation `json:"allowed,omitempty" doc:"The values each installation in your view allows, one entry per installation and never an intersection, at most 8"`
	AllowedUnknown bool                     `json:"allowedUnknown,omitempty" doc:"Some installation's list is not read here: its row is missing or hidden from you, or it advertises none. A value outside allowed may still be refused there"`
}

// ConsumableGuarantee is what one interface of a consumable provider
// promises, and the text a consumer's dependencies[].requires names.
type ConsumableGuarantee struct {
	Interface  string              `json:"interface"`
	Guarantees contract.Guarantees `json:"guarantees"`
	Text       string              `json:"text"`
}

// Why a provider of an offering is left out of a consumable list, in the
// order [Query.consumableProvider] checks them: the first reason wins.
const (
	ConsumableExcludedObservedOnly      = "observed-only"
	ConsumableExcludedSunset            = "sunset"
	ConsumableExcludedNotPublished      = "not-published"
	ConsumableExcludedNothingToConsume  = "nothing-to-consume"
	ConsumableExcludedNotAccepted       = "not-accepted"
	ConsumableExcludedAcceptanceUnknown = "acceptance-unknown"
	ConsumableExcludedSchemaUnreadable  = "schema-unreadable"
	ConsumableExcludedSchemaOpen        = "schema-open"
	ConsumableExcludedSchemaComposed    = "schema-composed"
	// An environment offering none of whose targets is available or a
	// risk: missing ProviderConfigs, static keys refused, or none known.
	ConsumableExcludedProviderConfigMissing    = "provider-config-missing"
	ConsumableExcludedStaticCredentialsRefused = "static-credentials-refused"
	ConsumableExcludedTargetsUnknown           = "targets-unknown"
)

// Bounds of a consumable list.
const (
	MaxConsumableProviders  = 10 // ConsumableOffering.Providers
	MaxConsumableParameters = 50 // ConsumableProvider.Parameters
	MaxParameterEnum        = 50 // OfferingParameter.Enum
)

// Acceptance values (see [ConsumableProvider.Acceptance]).
const (
	AcceptanceDeclaration = "declaration"
	AcceptancePublisher   = "publisher"
)

// publisherSources are the signature sources whose verified signer makes a
// publisher of an offering: an installation rule, the signed policy and the
// Pacto release signer. An inferred rule never verifies, and the operator
// signs only inferred contracts. A person's pin is a Stage's, for the
// services it delivers, never an offering's: the promoter reads no pins for
// an offering, so no reader accepts one through a pin either.
var publisherSources = []string{"rule", "policy", "release"}

// exclusion is why a provider is left out of a consumable list and, for
// some reasons, more words and the fix of an acceptance-unknown cause.
type exclusion struct{ reason, why, fix string }

// Fixes of the acceptance-unknown causes.
const (
	fixSignatureSource = "read the offerings from a registry source that checks signatures"
	fixSignatureAgain  = "read the offerings again once the registry source can check the signature"
	fixPublisherRule   = "add an installation publisher rule for this repository"
	fixValidRevision   = "publish a valid revision"
	fixWholeView       = "ask with a view that may read every revision of the provider"
	fixOwnerPolicy     = "ask where the installation's owner policy is read, or scope the signer entry by repositories"
	fixTeamOwnership   = "ask where the installation's owner policy, which maps each team to its registry and source repositories, is read"
)

// acceptance is the one acceptance rule of an offering revision: how it is
// accepted and by whom, or, with reason not-accepted or acceptance-unknown,
// why it is not. p is its signature check (its verified signers with their
// classes), rec the bundle's own inferred record and policy the
// installation's signer policy, read only from cluster-held trust, and
// scope what the revision is judged for (where its signature was verified,
// its owner team and the service name the bundle gives itself).
//
// A bundle whose service name is not the last segment of the repository it
// was read at is never accepted (scope.misnamed), whatever signed it, nor
// one read at a repository spelled other than in
// contract.CanonicalOCIRepository's one form. A
// revision whose record carries a declaration is judged by the declaration
// rule ([DeclarationAccepted]): a person whose verified signature names the
// declaration's asker and whose entry covers scope
// ([DeclarationSignerPolicy.Covers]). When that person is not accepted,
// only a CI publisher rule anchored on the certificate's source repository
// accepts it (signerAcceptance): a declaration an edit inherited never
// refuses a CI publish, and no other publisher source stands in for the
// declarer's scope. A revision with no declaration is accepted when its
// verified signer is (publisher rule, pin, policy or release signer). A
// draft is never a version. Unknown is never positive: a revision no source
// checked is acceptance-unknown, never accepted. The consumable list, the
// provisioning and environment gates and a person's binding base all judge
// with it ([OfferingAcceptance]).
// An accepted revision raises marks (version at scope.Repository): every
// reader that judges one accepted keeps its repository's floor.
func acceptance(marks *AcceptedMarks, version string, p *BundleProvenance, rec *contract.InferredRecord, policy *DeclarationSignerPolicy, scope DeclarationScope) (how, publisher string, ex exclusion) {
	how, publisher, ex = judgeAcceptance(p, rec, policy, scope)
	why := scope.spelled()
	if why == "" {
		why = scope.misnamed()
	}
	if why != "" {
		return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: why}
	}
	marks.accepted(how, scope.Repository, version)
	return how, publisher, ex
}

// spelled is why scope is read at another spelling of its repository, ""
// when it is the one form: every scope is matched in one form, so a
// spelling a pattern does not name (a host's case, a port written with
// leading zeros) never picks another owner team
// (R7-oci-alias-port-leading-zero).
func (s DeclarationScope) spelled() string {
	if c := contract.CanonicalOCIRepository(s.Repository); c != s.Repository {
		return "it is read at " + s.Repository + ", another spelling of " + c + ", and a revision is judged only at the one form of the repository it was read at"
	}
	return ""
}

// judgeAcceptance is [acceptance] before the name rule.
func judgeAcceptance(p *BundleProvenance, rec *contract.InferredRecord, policy *DeclarationSignerPolicy, scope DeclarationScope) (how, publisher string, ex exclusion) {
	if rec == nil || rec.Declaration == nil {
		return signerAcceptance(p, policy, scope)
	}
	how, publisher, ex = declarationAcceptance(p, rec, policy, scope)
	if ex.reason == "" || rec.Declaration.State != contract.DeclarationDeclared || !ciPublisher(p) {
		return how, publisher, ex
	}
	return signerAcceptance(p, policy, scope)
}

// ciPublisher reports whether p's verified signer is a CI identity a
// publisher source accepted, its certificate attesting the source
// repository (BundleSignature.SignerRepository): the one publisher path
// that accepts a declared revision whose declarer is not accepted, and
// then only within its team's scope (signerAcceptance).
func ciPublisher(p *BundleProvenance) bool {
	return p != nil && p.Signature.Status == SignatureVerified && p.Signature.SignerRepository != "" &&
		slices.Contains(publisherSources, p.Signature.Source)
}

// signerAcceptance is [acceptance] of a revision by its verified signer:
// a publisher source's CI signer, and only for a registry repository its
// own team owns, whose source repositories hold the certificate's
// ([DeclarationSignerPolicy.CIPublishes]).
func signerAcceptance(p *BundleProvenance, policy *DeclarationSignerPolicy, scope DeclarationScope) (how, publisher string, ex exclusion) {
	switch {
	case p == nil:
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, noSignatureCheck, fixSignatureSource}
	case p.Signature.Status == SignatureUnknown && p.Signature.Source == "inferred":
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, "no installation publisher rule was read", fixPublisherRule}
	case p.Signature.Status == SignatureUnknown && isKeyHint(p.Signature.Signer):
		// A key signature no keyless signer verified: publisher rules, pins,
		// policies and the release signer name keyless identities only, so
		// nothing this installation trusts can ever cover the key. Known, not
		// accepted, until the organization re-signs in its own CI.
		return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: "it claims a signature by the public key " + p.Signature.Signer[:12] + ", which is not verified, and only a keyless signer a publisher rule, pin, policy or release signer covers is accepted"}
	case p.Signature.Status == SignatureUnknown:
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, "its signature could not be checked", fixSignatureAgain}
	case p.Signature.Status == SignatureVerified && slices.Contains(publisherSources, p.Signature.Source):
		switch why, unknown := policy.CIPublishes(p.Signature, scope.Repository); {
		case unknown:
			return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, why, fixTeamOwnership}
		case why != "":
			return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: why}
		}
		return AcceptancePublisher, p.Signature.Signer, exclusion{}
	case p.Signature.Source == SignatureSourceOperator:
		return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: "only this installation's operator signed it"}
	case p.Signature.Status == SignatureVerified && p.Signature.Source == "pin":
		return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: "only a Stage's pin covers its signer, and a pin covers the services a Stage delivers, never an offering: a publisher rule or the signed policy accepts a CI publish of an offering"}
	case p.Signature.Status == SignatureVerified:
		return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: "no publisher rule, pin, policy or release signer covers its signer"}
	}
	return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: "its signature is " + p.Signature.Status}
}

// OfferingAcceptance is [acceptance] for a caller outside the fleet: how an
// offering revision is accepted and by whom (see
// [ConsumableProvider.Acceptance]); otherwise reason is not-accepted or
// acceptance-unknown, why says why and fix, for some unknown causes, what
// makes it known. prov is the revision's signature check, rec its bundle's
// inferred record (nil for none) and policy the installation's signer
// policy from cluster-held trust (nil when none was read), scope what the
// revision is judged for, read by the caller and never from the bundle's
// claims about where it lives. The provisioning gate judges the revision a
// consumer pinned with the rule the consumable list uses.
// An accepted revision raises marks with version, its service.version
// (nil marks keeps nothing).
func OfferingAcceptance(marks *AcceptedMarks, version string, prov *BundleProvenance, rec *contract.InferredRecord, policy *DeclarationSignerPolicy, scope DeclarationScope) (how, publisher, reason, why, fix string) {
	how, publisher, ex := acceptance(marks, version, prov, rec, policy, scope)
	return how, publisher, ex.reason, ex.why, ex.fix
}

// ServiceAcceptance is how a revision that is no offering (a service, an
// adapter, an interface, a golden path) is accepted, as [OfferingAcceptance]
// answers: by its verified signer alone, a publisher source's CI signer
// within its team's scope ([DeclarationSignerPolicy.CIPublishes]), the rule
// an offering with no declaration is judged by. A pin covers the services a
// Stage delivers, never a version another edit builds on; a person a
// publisher rule names, an unread owner policy, an unknown owner and a
// repository no team owns accept nothing. An accepted revision raises
// marks with version.
func ServiceAcceptance(marks *AcceptedMarks, version string, prov *BundleProvenance, policy *DeclarationSignerPolicy, scope DeclarationScope) (how, publisher, reason, why, fix string) {
	how, publisher, ex := signerAcceptance(prov, policy, scope)
	if w := scope.spelled(); w != "" {
		return "", "", ConsumableExcludedNotAccepted, w, ""
	}
	marks.accepted(how, scope.Repository, version)
	return how, publisher, ex.reason, ex.why, ex.fix
}

// RevisionAcceptance is the acceptance of rev, a revision of s, under the
// installation signer policy s was built with, by its kind's rule:
// [OfferingAcceptance] for an offering (or a revision whose contract was not
// read), [ServiceAcceptance] for any other kind. It raises the marks s was
// built with (BuildOptions.AcceptedMarks).
func (s *FleetSnapshot) RevisionAcceptance(rev *ContractRevision) (how, publisher, reason, why, fix string) {
	scope := RevisionScope(rev)
	if rev.Contract != nil && rev.Contract.Service.Offering == "" {
		return ServiceAcceptance(s.marks, rev.Version, rev.Provenance, s.DeclarationSignersFor(scope.Repository), scope)
	}
	return OfferingAcceptance(s.marks, rev.Version, rev.Provenance, rev.Record, s.DeclarationSignersFor(scope.Repository), scope)
}

// DeclarationSignersFor is the installation signer policy an offering
// revision read at the registry repository repo is judged with: the one
// read for repo (BuildOptions.DeclarationSignersFor), else the one s was
// built with (BuildOptions.DeclarationSigners), nil when none was given.
// A repository no revision of s was read at is read for nobody: unknown
// is never positive, so it gets a policy whose teams are unread.
func (s *FleetSnapshot) DeclarationSignersFor(repo string) *DeclarationSignerPolicy {
	if s.signersByRepo == nil {
		return s.declarationSigners
	}
	if p, ok := s.signersByRepo[contract.CanonicalOCIRepository(repo)]; ok {
		return p
	}
	if s.declarationSigners == nil {
		return nil
	}
	p := *s.declarationSigners
	p.Teams, p.TeamRepositories, p.TeamSourceRepositories, p.AllowAnyIssuer = nil, nil, nil, false
	p.TeamsUnread = "no revision of this fleet was read at " + repo
	return &p
}

// RevisionScope is what rev is judged for as an offering revision: the
// repository it was resolved and checked at, whose owner the owner policy
// names (never rev's own owner.team), and the service name it gives itself.
func RevisionScope(rev *ContractRevision) DeclarationScope {
	return DeclarationScope{Repository: contract.OCIRepository(rev.ResolvedRef), Service: rev.Service}
}

// noSignatureCheck is why a revision no source checked signatures of is
// unknown, the text [declarationRejected] gives.
const noSignatureCheck = "this source checks no signatures (a --local fleet or the Kubernetes source)"

// declarationAcceptance is [acceptance] of a declared revision: a draft is
// never a version, whatever its signature; no or an unknown signature
// check, or an absent or unread signer policy, is unknown; a declarer
// [DeclarationAccepted] refuses is not accepted.
func declarationAcceptance(p *BundleProvenance, rec *contract.InferredRecord, policy *DeclarationSignerPolicy, scope DeclarationScope) (how, publisher string, ex exclusion) {
	switch {
	case rec.Declaration.State != contract.DeclarationDeclared:
		return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: "a declaration draft is not a version"}
	case p == nil:
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, noSignatureCheck, fixSignatureSource}
	case p.Signature.Status == SignatureUnknown:
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, "its signatures could not be checked", fixSignatureAgain}
	}
	signer, lim, ok := DeclarationAccepted(p, rec, policy, &scope)
	switch {
	case ok:
		return AcceptanceDeclaration, signer.Subject, exclusion{}
	case lim.Code == LimitationDeclarationSignerNotAllowed && (policy == nil || policy.Unread != ""):
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, lim.Message, fixSignerRule}
	case lim.Code == LimitationDeclarationSignerNotAllowed && policy.unknownFor(rec.Declaration.Asker, scope):
		return "", "", exclusion{ConsumableExcludedAcceptanceUnknown, lim.Message, fixOwnerPolicy}
	}
	return "", "", exclusion{reason: ConsumableExcludedNotAccepted, why: lim.Message}
}

// consumableProvider judges s, a visible, declared provider of an offering,
// at its newest revision, and returns it filled when a caller may consume
// it, else the reason it is left out and, for some reasons, why.
//
// ponytail: the newest revision speaks; an older accepted version is not
// offered, since a snippet for it carries a caret range the unjudged newest
// satisfies. Judge each version and offer the newest accepted one if the
// provisioning gate needs it.
func (q *Query) consumableProvider(s *ServiceRecord) (ConsumableProvider, exclusion) {
	// A registry revision whose name its repository does not hold is no
	// revision of s: it never shadows one that is, though it is judged (and
	// refused) when s has no other.
	wrong := func(r *ContractRevision) bool { return RevisionScope(r).misnamed() != "" }
	var newest *ContractRevision
	for _, r := range q.revisionsOf(s) {
		if newest == nil || wrong(newest) && !wrong(r) || wrong(newest) == wrong(r) && LessRevisionChrono(newest, r) {
			newest = r
		}
	}
	// A provider with no revision at all is known: no contract declares the
	// offering, only targets report it.
	if newest == nil && s.OfferingProvenance != ProvenanceDeclared {
		return ConsumableProvider{}, exclusion{reason: ConsumableExcludedObservedOnly}
	}
	// A restricted view that dropped some revisions may have dropped the
	// newest: the newest this view holds is never the one judged.
	if q.snap.revisionsHidden[s.Key] {
		return ConsumableProvider{}, exclusion{ConsumableExcludedAcceptanceUnknown, "some of its revisions are outside your view", fixWholeView}
	}
	if ex := unreadableNewest(newest); ex.reason != "" {
		return ConsumableProvider{}, ex
	}
	if s.OfferingProvenance != ProvenanceDeclared {
		return ConsumableProvider{}, exclusion{reason: ConsumableExcludedObservedOnly}
	}
	lifecycle := revisionLifecycle(newest, q.snap.GeneratedAt)
	if lifecycle == LifecycleSunset {
		return ConsumableProvider{}, exclusion{reason: ConsumableExcludedSunset}
	}
	if consumeRepo(q.snap, s, newest) == "" {
		return ConsumableProvider{}, exclusion{reason: ConsumableExcludedNotPublished}
	}
	sn := consumeSnippet(q.snap, s, newest)
	if sn == nil {
		return ConsumableProvider{}, exclusion{reason: ConsumableExcludedNothingToConsume}
	}
	scope := RevisionScope(newest)
	how, publisher, ex := acceptance(q.snap.marks, newest.Version, newest.Provenance, newest.Record, q.snap.DeclarationSignersFor(scope.Repository), scope)
	if ex.reason != "" {
		return ConsumableProvider{}, ex
	}
	p := ConsumableProvider{
		Service: serviceEntityRef(s), Revision: revisionEntityRef(newest), Version: newest.Version, Digest: newest.Digest,
		Acceptance: how, Publisher: publisher, Lifecycle: lifecycle, Snippet: new(ConsumableSnippet(*sn)), Guarantees: guaranteesOf(newest.Contract),
	}
	if ex := cmp.Or(q.parameterSpace(&p, newest), q.targetsExclusion(newest)); ex.reason != "" {
		return ConsumableProvider{}, ex
	}
	return p, exclusion{}
}

// fixTargetsUnknown is the fix of an environment offering none of whose
// targets Pacto could judge.
const fixTargetsUnknown = "let the operator read the ProviderConfigs its targets map to (platform.environments.providerConfigResources)"

// targetsExclusion excludes rev, when it produces a cluster, if none of its
// targets is available or a risk: unknown when some target is unknown, else
// refused for static keys when some target is, else missing. Targets that
// need no ProviderConfig exclude nothing.
func (q *Query) targetsExclusion(rev *ContractRevision) exclusion {
	if !envoffering.Produces(rev.Contract) {
		return exclusion{}
	}
	t := q.revisionTargets(rev)
	if t == nil || slices.ContainsFunc(t.Items, func(e EnvironmentTarget) bool { return e.State == TargetAvailable || e.State == TargetRisk }) {
		return exclusion{}
	}
	names := make([]string, len(t.Items))
	refused := false
	for i, e := range t.Items {
		names[i] = e.Name
		refused = refused || e.Code == string(refusal.StaticCredentialsRefused)
	}
	why := "no target is available: " + someNamesOf(names, ", ")
	switch {
	case t.Completeness == CompletenessPartial:
		return exclusion{ConsumableExcludedTargetsUnknown, why, fixTargetsUnknown}
	case refused:
		return exclusion{reason: ConsumableExcludedStaticCredentialsRefused, why: why}
	}
	return exclusion{reason: ConsumableExcludedProviderConfigMissing, why: why}
}

// OfferingSchema is the parsed schema of configuration, a required
// configuration of the revision revisionKey, read from the bundle the
// snapshot keeps (a ref'd one from the revision its edge resolves to): the
// whole closed parameter space a value is checked against, which
// Parameters bounds and masks. It answers only for the revision a caller may
// consume, the newest of a consumable provider in this query's view; any
// other revision, hidden or absent, is the same NotFoundError.
func (q *Query) OfferingSchema(revisionKey, configuration string) (map[string]any, error) {
	missing := &NotFoundError{Kind: "consumable offering schema", ID: revisionKey + "#" + configuration}
	rev := q.snap.Revisions[RevisionKey(revisionKey)]
	if rev == nil || rev.Contract == nil {
		return nil, missing
	}
	s := q.snap.Services[rev.ServiceKey]
	if s == nil {
		return nil, missing
	}
	if p, ex := q.consumableProvider(s); ex.reason != "" || p.Revision.Key != revisionKey {
		return nil, missing
	}
	i := slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == configuration && c.Required })
	if i < 0 {
		return nil, missing
	}
	from, path := rev, rev.Contract.Configurations[i].Schema
	if rev.Contract.Configurations[i].Ref != "" {
		from, path = refSchemaFile(q.snap, rev, configuration)
	}
	// ponytail: consumableProvider read and parsed this schema just now.
	doc, _ := schemaDoc(from, path)
	return doc, nil
}

// unreadableNewest is the acceptance-unknown exclusion of a newest revision
// that is missing, could not be read or failed validation.
func unreadableNewest(newest *ContractRevision) exclusion {
	switch {
	case newest == nil || newest.Contract == nil:
		return exclusion{ConsumableExcludedAcceptanceUnknown, "its newest revision could not be read", fixValidRevision}
	case !readableRevision(newest):
		return exclusion{ConsumableExcludedAcceptanceUnknown, "its newest revision is invalid", fixValidRevision}
	}
	return exclusion{}
}

// parameterSpace fills p's classes, parameters and schema paths from the
// schemas of rev's required configurations (a ref'd one read from the
// revision its edge resolves to), or says why it cannot: schema-unreadable
// when one cannot be read or parsed, else schema-open naming up to three
// open paths of the first open one, or schema-composed naming the paths
// Parameters cannot list.
func (q *Query) parameterSpace(p *ConsumableProvider, rev *ContractRevision) exclusion {
	type schema struct {
		cfg, path string
		doc       map[string]any
	}
	var schemas []schema
	for _, cfg := range rev.Contract.Configurations {
		if !cfg.Required {
			continue
		}
		from, path := rev, cfg.Schema
		if cfg.Ref != "" {
			from, path = refSchemaFile(q.snap, rev, cfg.Name)
		}
		doc, why := schemaDoc(from, path)
		if why != "" {
			return exclusion{reason: ConsumableExcludedSchemaUnreadable, why: cfg.Name + ": " + why}
		}
		schemas = append(schemas, schema{cfg.Name, path, doc})
	}
	p.Classes, p.SchemaPaths = []string{}, []string{}
	var params []OfferingParameter
	for _, sc := range schemas {
		if open := schemax.OpenPaths(sc.doc); len(open) > 0 {
			return exclusion{reason: ConsumableExcludedSchemaOpen, why: sc.cfg + ": " + someNamesOf(open, ", ")}
		}
		// A closed space Parameters cannot list is never offered as a
		// shorter one.
		if composed := schemax.Composed(sc.doc); len(composed) > 0 {
			return exclusion{reason: ConsumableExcludedSchemaComposed, why: sc.cfg + ": " + someNamesOf(rootNamed(composed), ", ")}
		}
		p.SchemaPaths = append(p.SchemaPaths, sc.path)
		for _, sp := range schemax.Parameters(sc.doc) {
			if sp.Deprecated {
				continue // kept for what sets it, offered to nobody new (cold test r2 C10)
			}
			params = append(params, offeringParameter(sc.cfg, sp))
			if sp.Path == schemax.ClassProperty && p.ClassesTotal == 0 {
				p.Classes, p.ClassesTotal, p.ClassesTruncated = classesOf(sp.Enum)
			}
		}
	}
	p.Parameters, p.ParametersTotal, p.ParametersTruncated = boundSlice(params, MaxConsumableParameters)
	return exclusion{}
}

// rootNamed is paths with the root's empty path named.
func rootNamed(paths []string) []string {
	out := slices.Clone(paths)
	for i, p := range out {
		if p == "" {
			out[i] = "(root)"
		}
	}
	return out
}

// classesOf is the class property's enum as text, bounded like any enum.
func classesOf(enum []any) ([]string, int, bool) {
	shown, total, truncated := boundSlice(enum, MaxParameterEnum)
	classes := make([]string, len(shown))
	for i, c := range shown {
		classes[i] = fmt.Sprint(c)
	}
	return classes, total, truncated
}

// schemaDoc is the parsed schema at path in from's bundle, or why it cannot
// be read; from is nil when a configuration reference does not resolve.
func schemaDoc(from *ContractRevision, path string) (map[string]any, string) {
	if from == nil {
		return nil, "its configuration reference does not resolve"
	}
	data, why := readBundleFile(from, path, maxSchemaBytes)
	if why != "" {
		return nil, why
	}
	doc, err := schemax.Parse(data, path)
	if err != nil {
		return nil, "the schema file could not be parsed: " + err.Error()
	}
	return doc, ""
}

// offeringParameter is sp, a field of configuration cfg, with its enum
// bounded.
func offeringParameter(cfg string, sp schemax.Parameter) OfferingParameter {
	enum, total, _ := boundSlice(sp.Enum, MaxParameterEnum)
	return OfferingParameter{
		Configuration: cfg, Path: sp.Path, Type: sp.Type, Tier: sp.Tier, Required: sp.Required,
		Enum: enum, EnumTotal: total, Minimum: sp.Minimum, Maximum: sp.Maximum,
		ExclusiveMinimum: sp.ExclusiveMinimum, ExclusiveMaximum: sp.ExclusiveMaximum,
		MinLength: sp.MinLength, MaxLength: sp.MaxLength, Pattern: sp.Pattern, Default: sp.Default, Sensitive: sp.Sensitive, AllowedList: sp.Allowed,
		Description: sp.Description, Example: sp.Example, Format: sp.Format, Dependency: sp.Dependency, Labels: sp.Labels, Service: sp.Service,
	}
}

// guaranteesOf is what each interface of c that declares guarantees
// promises, in declaration order; empty when none does.
func guaranteesOf(c *contract.Contract) []ConsumableGuarantee {
	out := []ConsumableGuarantee{}
	for _, i := range c.Interfaces {
		if i.Guarantees != nil {
			out = append(out, ConsumableGuarantee{Interface: i.Name, Guarantees: *i.Guarantees, Text: i.Guarantees.Text(false)})
		}
	}
	return out
}

// consumableRows keeps the offering rows with a provider a caller may
// consume, each carrying its providers, and returns the limitations that
// count every provider left out by reason. Hidden providers never reach it:
// the restricted view removed them, and the row counts them. Each kept
// provider's parameters carry the allowed values of il.
func (q *Query) consumableRows(rows []EntityRef, facts map[string]*offeringFacts, il installationLists) ([]EntityRef, []Limitation) {
	kept := rows[:0:0]
	byReason, unknownByFix := map[string][]string{}, map[string][]string{}
	for _, r := range rows {
		var providers []ConsumableProvider
		for _, s := range facts[r.Key].providers {
			p, ex := q.consumableProvider(s)
			switch {
			case ex.reason == ConsumableExcludedAcceptanceUnknown || ex.reason == ConsumableExcludedTargetsUnknown:
				unknownByFix[ex.fix] = append(unknownByFix[ex.fix], exclusionEntry(r.Key, ex.why))
				continue
			case ex.reason != "":
				byReason[ex.reason] = append(byReason[ex.reason], exclusionEntry(r.Key, ex.why))
				continue
			}
			il.fill(p.Parameters)
			providers = append(providers, p)
		}
		if len(providers) == 0 {
			continue
		}
		slices.SortFunc(providers, func(a, b ConsumableProvider) int { return strings.Compare(a.Service.Key, b.Service.Key) })
		shown, total, truncated := boundSlice(providers, MaxConsumableProviders)
		r.Consumable = &ConsumableOffering{Providers: shown, ProvidersTotal: total, ProvidersTruncated: truncated}
		kept = append(kept, r)
	}
	return kept, consumableLimitations(byReason, unknownByFix)
}

// exclusionEntry is how a limitation names an offering whose provider is
// left out, with why when there is more to say than the reason.
func exclusionEntry(offering, why string) string {
	if why == "" {
		return offering
	}
	return offering + ": " + why
}

// consumableExclusions says, per reason a provider is left out, why in
// words and what a person does about it, in the order the limitations list
// them.
var consumableExclusions = []struct{ reason, why, fix, code string }{
	{ConsumableExcludedObservedOnly, "only targets report the offering", "the provider declares service.offering in its contract and publishes it", ""},
	{ConsumableExcludedSunset, "past the sunset date", "consume its replacement", ""},
	{ConsumableExcludedNotPublished, "no registry repository to reference", "publish the provider to a registry", ""},
	{ConsumableExcludedNothingToConsume, "its newest revision declares nothing a consumer references (no workload, interface, required configuration or policy)",
		"declare a workload, an interface, a required configuration or a policy", ""},
	{ConsumableExcludedNotAccepted, "not accepted", "a person declares the offering with a verified signature the installation signer policy allows, or an installation publisher rule covers its signer; " +
		"pacto block list --kind offering (pacto_block_list {\"kind\":\"offering\"}) lists the catalog whatever its acceptance, and a provision of one not accepted is refused " + string(refusal.OfferingNotAccepted), ""},
	{ConsumableExcludedSchemaOpen, "an open parameter schema", "a person closes it and accepts again", ""},
	{ConsumableExcludedSchemaComposed, "a parameter schema composed with allOf, anyOf or oneOf",
		"list its fields under properties, and each oneOf or anyOf choice as a const or an enum", ""},
	{ConsumableExcludedProviderConfigMissing, "its targets map to ProviderConfigs the installation does not have",
		"ask a platform admin to create them with federated identity", string(refusal.ProviderConfigMissing)},
	{ConsumableExcludedStaticCredentialsRefused, "its targets map to ProviderConfigs that are missing or hold static keys profile platform refuses",
		"switch them to federated identity, or list them in platform.environments.allowStaticCredentials", string(refusal.StaticCredentialsRefused)},
}

// NoneConsumable is what every surface says of a consumable list that holds
// nothing, with the listing that does show the catalog (cold test r16 C23).
const NoneConsumable = "No offering is consumable in this view: pacto block list --kind offering (" + NoneConsumableNextMCP +
	") lists every offering the catalog holds, whatever its acceptance, and a block plan checks the one you pick"

// NoneConsumableNextMCP is the call an agent makes after an empty
// consumable list.
const NoneConsumableNextMCP = `pacto_block_list {"kind":"offering"}`

// maxConsumableNames bounds the offerings a consumable limitation names.
const maxConsumableNames = 3

// consumableLimitations is one OfferingNotAccepted limitation per reason
// a known exclusion has and one OFFERING_ACCEPTANCE_UNKNOWN per fix of the
// providers Pacto could not judge, each counting the providers and naming
// up to three offerings.
func consumableLimitations(byReason, unknownByFix map[string][]string) []Limitation {
	var lims []Limitation
	for _, e := range consumableExclusions {
		if names := byReason[e.reason]; len(names) > 0 {
			lims = append(lims, Limitation{Code: cmp.Or(e.code, LimitationOfferingNotAccepted),
				Message: fmt.Sprintf("Not consumable, %s: %s (%s); %s", e.why, providersOfOfferings(len(names)), someNames(names), e.fix)})
		}
	}
	for _, fix := range slices.Sorted(maps.Keys(unknownByFix)) {
		names := unknownByFix[fix]
		lims = append(lims, Limitation{Code: LimitationOfferingAcceptanceUnknown,
			Message: fmt.Sprintf("Acceptance unknown: %s (%s), so a missing offering means unknown; %s", providersOfOfferings(len(names)), someNames(names), fix)})
	}
	if names := byReason[ConsumableExcludedSchemaUnreadable]; len(names) > 0 {
		lims = append(lims, Limitation{Code: LimitationOfferingAcceptanceUnknown,
			Message: fmt.Sprintf("Parameter schema unreadable: %s (%s), so a missing offering means unknown; publish the provider again with its schema files",
				providersOfOfferings(len(names)), someNames(names))})
	}
	return lims
}

// providersOfOfferings counts n providers of offerings a caller may see.
func providersOfOfferings(n int) string {
	if n == 1 {
		return "1 provider of an offering you may see"
	}
	return fmt.Sprintf("%s of offerings you may see", words.Count(n, "provider", "providers"))
}

// someNames is up to maxConsumableNames of the distinct names, sorted, and
// how many more; an offering with several providers left out for the same
// reason is named once.
func someNames(names []string) string {
	return someNamesOf(slices.Compact(slices.Sorted(slices.Values(names))), "; ")
}

// someNamesOf is up to maxConsumableNames of names, in order, joined by sep,
// and how many more.
func someNamesOf(names []string, sep string) string {
	shown, total, _ := boundSlice(names, maxConsumableNames)
	s := strings.Join(shown, sep)
	if total > len(shown) {
		s += fmt.Sprintf("%s%d more", sep, total-len(shown))
	}
	return s
}

// validateConsumable refuses a consumable filter that asks for anything but
// declared offerings: it keeps offering rows only, so any other kind set,
// the empty one included, would answer rows it never judged.
func validateConsumable(f EntityFilter) error {
	switch {
	case !f.Consumable:
		return nil
	case len(f.Kinds) != 1 || f.Kinds[0] != KindOffering:
		return &InvalidQueryError{Field: "consumable", Value: "true", Reason: "consumable keeps offerings; ask kind offering"}
	case f.Declaration == DeclarationInferred:
		return &InvalidQueryError{Field: "consumable", Value: "true", Reason: "consumable lists accepted offerings and declaration inferred lists inferred ones; ask for one"}
	}
	return nil
}
