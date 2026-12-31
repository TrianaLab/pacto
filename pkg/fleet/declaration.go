package fleet

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// DeclarationSignerPolicy is the reader's installation signer policy
// (delivery.identities.signers, the identity policy the chart mounts): the
// issuers whose people may declare a service, each with the anchored regular
// expression a person's whole subject must match and the registry
// repositories it covers, and the deprecated humanGroups allowlist. Teams
// is who belongs to each owner team, read from the installation's owner
// policy (cluster-held, never from a bundle), and TeamRepositories the
// registry repository patterns (path.Match over host/path) each team owns,
// from the same policy: an entry that names no repositories covers only the
// offerings at a repository its person's own team owns. Unread says why the
// policy could not be read, TeamsUnread why the teams could not; then no
// declaration's cluster facts are shown. It is the one signer policy type
// end to end: approvals (delivery.ApproverIdentity) and declarations read
// the same fields.
type DeclarationSignerPolicy struct {
	Signers     []PersonSigner
	HumanGroups []string
	// InteractiveIssuers, when set, are the only issuers whose people may
	// declare (delivery.identities.interactiveIssuers): issuers that issue
	// tokens only to an interactive login, never to a cached device or
	// application-default credential. A keyless certificate cannot tell a
	// login from an ambient token of the same person, so this is the one
	// way a reader refuses a declaration signed with an ambient token.
	// Empty, every issuer of Signers counts.
	InteractiveIssuers []string
	// AllowAnyIssuer, read from the owner policy (declare.allowAnyIssuer),
	// lets every issuer of Signers declare an offering when
	// InteractiveIssuers is empty. False, the default, refuses every
	// person's declaration of an offering until interactiveIssuers names
	// the issuers whose tokens only an interactive login gets: fail closed.
	AllowAnyIssuer   bool
	Teams            map[string][]TeamMember
	TeamRepositories map[string][]string
	// TeamSourceRepositories, from the same owner policy, are the source
	// code repositories each team owns, each an exact URL, the repository's
	// immutable id and the one protected ref it publishes from: a CI publish of an
	// offering is accepted only at a registry repository whose owner team
	// is the one team that owns the certificate's source repository
	// ([DeclarationSignerPolicy.CIPublishes]).
	TeamSourceRepositories map[string][]SourceRepository
	// SourceOwnerID, from the same owner policy (declare.sourceOwnerId),
	// is the immutable id of the organization every team's source
	// repositories belong to: a CI certificate's source repository owner id
	// must equal it, so an organization renamed or recreated under a freed
	// name never publishes as this one.
	SourceOwnerID string
	TeamsUnread   string
	Unread        string
}

// SourceRepository is one source code repository a team owns: its exact
// URL, as a CI certificate attests it (SourceRepositoryURI), its
// immutable id (SourceRepositoryIdentifier), which a repository renamed
// away and recreated under the same name by someone else never carries, and
// the one protected ref (a full ref such as refs/heads/main) a CI publish
// of it must be signed from. Workflow is the workflow that must sign: a
// path in the repository (.github/workflows/release.yml), or a reusable
// workflow's whole identity (https://github.com/o/r/.github/workflows/x.yml@<sha>,
// pin it by commit SHA); none accepts only a workflow of the repository
// itself at Ref. Triggers are the events that may run it (push when none):
// a pull_request_target, issue_comment or workflow_run run carries the
// protected ref while it may run code nobody merged. It reads from an
// object or, so the owner policy's check can say what is missing, a JSON
// string (the URL alone): an entry with no id or no ref accepts no CI
// publish.
type SourceRepository struct {
	Repository string   `json:"repository"`
	ID         string   `json:"id,omitempty"`
	Ref        string   `json:"ref,omitempty"`
	Workflow   string   `json:"workflow,omitempty"`
	Triggers   []string `json:"triggers,omitempty"`
}

// signs is why sig's workflow and trigger are not the ones r names, ""
// when they are: the workflow is r.Workflow (a path of r's repository at
// r.Ref, or a reusable workflow's whole identity), else any workflow of r's
// repository at r.Ref, never one of another repository at a ref anyone
// moves; the trigger is one of r.Triggers, push when none.
func (r SourceRepository) signs(sig BundleSignature) string {
	w, prefix, suffix := sig.SignerWorkflow, r.Repository+"/", "@"+r.Ref
	ok := len(w) > len(prefix)+len(suffix) && strings.EqualFold(w[:len(prefix)], prefix) && strings.HasSuffix(w, suffix) && !strings.Contains(w[len(prefix):len(w)-len(suffix)], "@")
	switch {
	case strings.Contains(r.Workflow, "://"):
		ok = w == r.Workflow
	case r.Workflow != "":
		ok = ok && w[len(prefix):len(w)-len(suffix)] == strings.TrimPrefix(r.Workflow, "/")
	}
	if !ok {
		want := "a workflow of " + r.Repository + " at " + r.Ref
		if r.Workflow != "" {
			want = strconv.Quote(r.Workflow)
		}
		return "its CI signer's certificate was signed by workflow " + strconv.Quote(w) + ", not " + want + " the entry names: another workflow of the repository, or a shared one at a ref anyone moves, publishes as no team"
	}
	triggers := r.Triggers
	if len(triggers) == 0 {
		triggers = []string{"push"}
	}
	if !slices.Contains(triggers, sig.SignerTrigger) {
		return "its CI signer's certificate was run by event " + strconv.Quote(sig.SignerTrigger) + ", none of the " + strings.Join(triggers, ", ") + " the entry allows (triggers): a run another event starts may build code nobody merged"
	}
	return ""
}

// UnmarshalJSON reads a SourceRepository from its URL alone or an object.
func (r *SourceRepository) UnmarshalJSON(b []byte) error {
	var url string
	if err := json.Unmarshal(b, &url); err == nil {
		*r = SourceRepository{Repository: url}
		return nil
	}
	type plain SourceRepository
	var p plain
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return err
	}
	*r = SourceRepository(p)
	return nil
}

// TeamMember matches one member of an owner team by the OIDC issuer,
// compared exactly, and the anchored subject pattern of the owner policy's
// team rule (delivery.SignerRule).
type TeamMember struct {
	Issuer  string
	Subject string
}

// DeclarationScope is what an offering revision is judged for: Repository
// the registry repository (host/path) its signature was verified at, read
// by the reader and never taken from the bundle's claims about itself, and
// Service the service name the bundle gives itself, which must be
// Repository's last segment ([OfferingAcceptance]): a repository holds the
// service its name says, so a bundle never names itself into another's
// scope. Its owner team is the team whose owner policy repositories claim
// Repository ([DeclarationSignerPolicy.Covers]), never the bundle's
// owner.team.
type DeclarationScope struct {
	Repository string
	Service    string
}

// misnamed is why the bundle s judges names a service its repository does
// not hold, "" when Repository's last segment is Service or no repository
// was read (a revision no registry source read, which no signature check
// accepts either).
func (s DeclarationScope) misnamed() string {
	if s.Repository == "" || path.Base(s.Repository) == s.Service {
		return ""
	}
	return "it is read at " + s.Repository + " but names itself " + s.Service + ": a repository holds the service its name says, so a bundle never names itself into another's scope"
}

// PersonSigner is one issuer whose keyless certificates may sign an
// approval or a declaration, and how a client signs with it.
type PersonSigner struct {
	// Issuer is the OIDC issuer URL the certificate names.
	Issuer string `json:"issuer"`
	// ClientID is the OIDC client a person's client logs in with.
	ClientID string `json:"clientID,omitempty"`
	// UsernamePrefix is put before the certificate's email to name the
	// Kubernetes user the approval is checked as.
	UsernamePrefix string `json:"usernamePrefix,omitempty"`
	// Subjects is the regular expression an approver's whole email must
	// match (it is anchored at both ends); required, since an issuer vouches
	// for addresses that are no approver.
	Subjects string `json:"subjects"`
	// Repositories are the registry repository patterns (path.Match over
	// host/path, for example registry.acme.io/payments/*) whose offering
	// revisions this signer's people may declare: the repository the
	// signature was verified at, which no bundle can claim. Empty covers
	// only the offerings at a repository the owner policy gives to a team
	// the person belongs to ([DeclarationSignerPolicy.Covers]).
	Repositories []string `json:"repositories,omitempty"`
	// FulcioURL and TimestampURL are where a client gets its certificate
	// and its signed timestamp.
	FulcioURL    string `json:"fulcioURL,omitempty"`
	TimestampURL string `json:"timestampURL,omitempty"`
	// TrustedRoot is the Sigstore trusted_root.json the certificate chains to.
	TrustedRoot string `json:"trustedRoot,omitempty"`
}

// Person is why s does not vouch for san as a person, "" when it does: the
// one test of who a keyless certificate names as a person, which approvals
// (delivery.ApproverIdentity) and declarations ([DeclarationSignerPolicy.Allows])
// both ask. A URI subject (a CI workflow), a machine domain, a subject
// outside s.Subjects or one that names a system user is no person, and
// neither is anyone when the installation sets humanGroups: a certificate
// names no group.
func (s PersonSigner) Person(san string, humanGroups []string) string {
	re, err := regexp.Compile("^(?:" + s.Subjects + ")$")
	lower := strings.ToLower(san)
	switch {
	case s.Subjects == "" || err != nil:
		return "the installation signer policy's subjects for " + s.Issuer + " vouch for nobody"
	case san == "" || strings.Contains(san, "://") || strings.HasSuffix(lower, "gserviceaccount.com") || strings.Contains(lower, ".svc.id.goog"):
		return "the signer " + san + " names a workload, not a person"
	case !re.MatchString(san):
		return "the signer matches none of the subjects the installation signer policy allows for " + s.Issuer
	case strings.HasPrefix(s.UsernamePrefix+san, "system:"):
		return "the signer " + san + " names a system user, not a person"
	case len(humanGroups) > 0:
		return "the installation counts only members of humanGroups as people, and a certificate names no group"
	}
	return ""
}

// ServesService reports whether a publisher rule's service patterns
// (path.Match) cover name; empty covers every service. Publisher rules
// alone use it: a person signer is scoped by [DeclarationSignerPolicy.Covers].
func ServesService(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return len(patterns) == 0
}

// noSignerPolicy is why a build given no signer policy shows no
// declaration's cluster facts.
const noSignerPolicy = "no installation signer policy was given to this reader"

// Allows is why s is no person p vouches for, "" when it is: any entry of
// s's issuer whose person rule ([PersonSigner.Person]) takes s. It judges a
// declaration of a service's cluster facts; an offering revision is judged
// by [DeclarationSignerPolicy.Covers]. An unread or absent policy allows
// nobody: unknown is never positive.
func (p *DeclarationSignerPolicy) Allows(s contract.InferredSigner) string {
	return p.judge(s, nil)
}

// Covers is why s may not declare an offering revision of scope under p, ""
// when it may: any entry of s's issuer whose person rule takes s and that
// covers scope. An entry naming repositories covers a revision verified at
// a repository one of them matches; an entry naming none covers only a
// revision at a repository whose owner team (the one team whose
// p.TeamRepositories claim it) s belongs to under p.Teams. A repository no
// team claims, or more than one, covers nothing; unread teams are unknown.
func (p *DeclarationSignerPolicy) Covers(s contract.InferredSigner, scope DeclarationScope) string {
	return p.judge(s, &scope)
}

// judge is Allows (scope nil) or Covers: why no entry takes s, the reason
// of the first entry of s's issuer when none does.
func (p *DeclarationSignerPolicy) judge(s contract.InferredSigner, scope *DeclarationScope) string {
	why, _ := p.judgeUnknown(s, scope)
	return why
}

// judgeUnknown is judge, and whether only an unread owner policy keeps it
// from being known: an entry of s's issuer takes s as a person and needs
// the teams to cover scope, or would cover it but whether allowAnyIssuer
// is set was not read. Unknown is never positive, nor is it a refusal.
func (p *DeclarationSignerPolicy) judgeUnknown(s contract.InferredSigner, scope *DeclarationScope) (string, bool) {
	switch {
	case p == nil:
		return noSignerPolicy, false
	case p.Unread != "":
		return "the installation signer policy could not be read (" + p.Unread + ")", false
	}
	if len(p.InteractiveIssuers) > 0 && !slices.Contains(p.InteractiveIssuers, s.Issuer) {
		return notInteractive(s.Issuer), false
	}
	why := "the installation signer policy lists no issuer " + s.Issuer
	first, unknown := true, ""
	for _, e := range p.Signers {
		if e.Issuer != s.Issuer {
			continue
		}
		w := e.Person(s.Subject, p.HumanGroups)
		if w == "" && scope != nil {
			w = p.covers(e, s, *scope)
			if w != "" && len(e.Repositories) == 0 && p.Teams == nil {
				unknown = cmp.Or(unknown, w)
			}
		}
		if w == "" {
			// A person's declaration, of an offering or of a service's
			// cluster facts, needs an issuer the installation counts as
			// interactive, or allowAnyIssuer: an ambient token never counts
			// as the person by default.
			switch {
			case len(p.InteractiveIssuers) > 0 || p.AllowAnyIssuer:
				return "", false
			case p.Teams == nil:
				return "whether the installation accepts a declaration from any issuer is unknown: it names no interactiveIssuers and its owner policy, which may set allowAnyIssuer, was not read (" + cmp.Or(p.TeamsUnread, "none was given to this reader") + ")", true
			}
			return noInteractiveIssuers, false
		}
		if first {
			why, first = w, false
		}
	}
	if unknown != "" {
		return unknown, true
	}
	return why, false
}

// unknownFor reports whether only an unread owner policy keeps s's
// declaration of an offering of scope from being judged (judgeUnknown).
func (p *DeclarationSignerPolicy) unknownFor(s contract.InferredSigner, scope DeclarationScope) bool {
	_, unknown := p.judgeUnknown(s, &scope)
	return unknown
}

// notInteractive is why a declaration signed through issuer, which
// interactiveIssuers leaves out, is refused.
func notInteractive(issuer string) string {
	return "the installation accepts declarations only from issuers that issue interactive-only tokens (interactiveIssuers), and " + issuer + " is none of them"
}

// noInteractiveIssuers is why a person's declaration, of an offering or of
// a service's cluster facts, is refused on an installation that names no
// interactiveIssuers and does not set allowAnyIssuer: an ambient token never
// counts as a person by default.
const noInteractiveIssuers = "the installation names no interactiveIssuers (delivery.identities.interactiveIssuers) and does not set declare.allowAnyIssuer, so no person's declaration is accepted: an ambient token of the person would count as their login"

// covers is why entry e, which takes s as a person, does not cover scope.
func (p *DeclarationSignerPolicy) covers(e PersonSigner, s contract.InferredSigner, scope DeclarationScope) string {
	if len(e.Repositories) > 0 {
		for _, pat := range e.Repositories {
			if repositoryMatch(pat, scope.Repository) && scope.Repository != "" {
				return ""
			}
		}
		return "the installation signer policy's signers of " + s.Issuer + " cover no repository " + strconv.Quote(scope.Repository)
	}
	team, why := p.owner(scope.Repository)
	switch {
	case why != "":
		return why + ", so a signer entry with no repositories covers nothing there"
	case !p.member(s, team):
		return "the signer is no member of team " + team + ", which owns repository " + strconv.Quote(scope.Repository) + " under the installation's owner policy, and a signer entry with no repositories covers only its person's own teams"
	}
	return ""
}

// repositoryMatch reports whether the repository pattern pat matches
// repository, both with their host in contract.CanonicalOCIRepository's one
// form: Registry.acme.io/x and registry.acme.io:443/x are registry.acme.io/x,
// so no alias of a repository escapes a pattern that names its host.
func repositoryMatch(pat, repository string) bool {
	ok, _ := path.Match(contract.CanonicalOCIRepository(pat), contract.CanonicalOCIRepository(repository))
	return ok
}

// owner is the one team whose p.TeamRepositories claim repository, in
// contract.TeamName's one form (one team's two spellings are one owner),
// or why there is none: the owner policy was not read, or no team or more
// than one claims it.
func (p *DeclarationSignerPolicy) owner(repository string) (string, string) {
	if p.Teams == nil {
		return "", "which team owns repository " + strconv.Quote(repository) + " is unknown: the installation's owner policy was not read (" + cmp.Or(p.TeamsUnread, "none was given to this reader") + ")"
	}
	var owners []string
	for t, pats := range p.TeamRepositories {
		if slices.ContainsFunc(pats, func(pat string) bool { return repositoryMatch(pat, repository) }) {
			owners = append(owners, contract.TeamName(t))
		}
	}
	slices.Sort(owners)
	owners = slices.Compact(owners)
	if len(owners) != 1 || repository == "" {
		return "", "no team of the installation's owner policy claims repository " + strconv.Quote(repository) + " alone in its teamRepositories"
	}
	return owners[0], ""
}

// CIPublishes is why the CI signer sig names (its certificate's source
// repository, that repository's id and its owner's id) may not publish an
// offering at the registry repository repository under p, "" when it
// may; unknown when only an unread owner policy keeps it from being known.
// The one owner team of repository (teamRepositories) must be the one team
// whose teamSourceRepositories name the source repository, by its exact
// URL: two teams naming it own it for neither. An entry that names the
// repository's id needs the certificate's to equal it, the certificate's
// ref must equal the one protected ref the entry names (a feature branch or
// a pull request of the repository publishes as no team), its workflow and
// the event that ran it must be ones the entry names ([SourceRepository]:
// a pull_request_target run carries the protected ref), and the certificate's
// owner id must equal the installation's SourceOwnerID, so a repository
// renamed away, or an organization recreated under a freed name, never
// publishes as the one the policy names. A signer that attests no source
// repository (a person a publisher rule names) never publishes an
// offering: a person's offering is accepted through their declaration. A
// repository no team owns accepts no CI publish.
func (p *DeclarationSignerPolicy) CIPublishes(sig BundleSignature, repository string) (why string, unknown bool) {
	source := sig.SignerRepository
	if source == "" {
		return "a publisher rule accepts an offering only from a CI identity whose certificate attests its source repository, and its signer attests none: a person's offering is accepted through their own declaration", false
	}
	if p == nil {
		return "which team owns repository " + strconv.Quote(repository) + " is unknown: " + noSignerPolicy, true
	}
	team, why := p.owner(repository)
	switch {
	case why != "" && p.Teams == nil:
		return why, true
	case why != "":
		return why + ", so no CI publish is accepted there", false
	}
	owners, entry := p.sourceOwners(source, team)
	switch {
	case len(owners) == 0:
		return "its CI signer's source repository " + strconv.Quote(source) + " is none of team " + team + "'s source repositories (teamSourceRepositories, exact URLs), and team " + team + " owns repository " + strconv.Quote(repository), false
	case len(owners) > 1:
		return "its CI signer's source repository " + strconv.Quote(source) + " is claimed by teams " + strings.Join(owners, " and ") + " in teamSourceRepositories, so it publishes for neither", false
	case !contract.SameTeam(owners[0], team):
		return "its CI signer's source repository " + strconv.Quote(source) + " belongs to team " + owners[0] + ", and team " + team + " owns repository " + strconv.Quote(repository), false
	case entry.ID == "":
		return "team " + team + "'s teamSourceRepositories entry " + strconv.Quote(source) + " names no immutable id, so a repository of that name recreated by any member of the organization would publish as the team: add its id", false
	case entry.ID != sig.SignerRepositoryID:
		return "its CI signer's source repository " + strconv.Quote(source) + " has id " + strconv.Quote(sig.SignerRepositoryID) + ", not the " + strconv.Quote(entry.ID) + " teamSourceRepositories names: a repository of that name was renamed away and recreated", false
	case entry.Ref == "":
		return "team " + team + "'s teamSourceRepositories entry " + strconv.Quote(source) + " names no ref, so every branch and pull request of the repository would publish as the team: add its protected ref (refs/heads/main)", false
	case sig.SignerRef != entry.Ref:
		return "its CI signer's certificate attests ref " + strconv.Quote(sig.SignerRef) + ", not the " + strconv.Quote(entry.Ref) + " team " + team + "'s teamSourceRepositories entry " + strconv.Quote(source) + " names: a branch or pull request of the repository publishes as no team", false
	case entry.signs(sig) != "":
		return entry.signs(sig) + " (team " + team + "'s teamSourceRepositories entry " + strconv.Quote(source) + ")", false
	case p.SourceOwnerID == "":
		return "the owner policy names no sourceOwnerId, the id of the organization its source repositories belong to, so no CI publish is accepted: set declare.sourceOwnerId", false
	case sig.SignerRepositoryOwnerID != p.SourceOwnerID:
		return "its CI signer's source repository " + strconv.Quote(source) + " belongs to the owner with id " + strconv.Quote(sig.SignerRepositoryOwnerID) + ", not the " + strconv.Quote(p.SourceOwnerID) + " sourceOwnerId names", false
	}
	return "", false
}

// sourceOwners are the teams, in contract.TeamName's one form and sorted,
// whose teamSourceRepositories name source by its exact URL (compared
// without case, as the forge compares names), with team's entry for it.
func (p *DeclarationSignerPolicy) sourceOwners(source, team string) ([]string, SourceRepository) {
	var owners []string
	var entry SourceRepository
	for t, entries := range p.TeamSourceRepositories {
		for _, e := range entries {
			if strings.EqualFold(e.Repository, source) {
				owners = append(owners, contract.TeamName(t))
				if contract.SameTeam(t, team) {
					entry = e
				}
			}
		}
	}
	slices.Sort(owners)
	return slices.Compact(owners), entry
}

// member reports whether s matches a rule of team under p.Teams, compared
// in contract.SameTeam's one form. A rule's subject matches the whole
// subject (^(?:rule)$), as a signer entry's does: ^a|b$ is a or b.
func (p *DeclarationSignerPolicy) member(s contract.InferredSigner, team string) bool {
	for t, rules := range p.Teams {
		if !contract.SameTeam(t, team) {
			continue
		}
		for _, r := range rules {
			re, err := regexp.Compile("^(?:" + r.Subject + ")$")
			if err == nil && r.Issuer == s.Issuer && re.MatchString(s.Subject) {
				return true
			}
		}
	}
	return false
}

// acceptDeclaration is the one place that decides whether the facts of a
// revision's inferred record count. A record with no declaration counts as
// read. A draft is not a version: the revision is not ingested (false). A
// declared record's declarer is accepted only when DeclarationAccepted
// accepts it; otherwise its cluster facts, coverage and hidden counts are
// dropped, its folder fields stay and a limitation says why. It records on
// rev whether the signature matched and, when the declarer is not accepted,
// why.
func acceptDeclaration(rev *ContractRevision, rec *contract.InferredRecord, signers *DeclarationSignerPolicy) (*contract.InferredRecord, []Limitation, bool) {
	var asker *contract.InferredSigner
	if rec != nil && rec.Declaration != nil {
		asker = &rec.Declaration.Asker
	}
	boundSigners(rev.Provenance, asker)
	if asker == nil {
		return rec, nil, true
	}
	_, lim, ok := DeclarationAccepted(rev.Provenance, rec, signers, nil)
	if lim.Code == LimitationDeclarationDraftIgnored {
		return nil, []Limitation{{Code: lim.Code, Source: rev.Source,
			Message: "revision " + rev.Service + " is a declaration draft, not a version, so it is left out until a person accepts it"}}, false
	}
	rev.declarationChecked = lim.Code != LimitationDeclarationSignerUnverified
	rev.declarationRefused = lim.Message
	rev.declarationPolicyUnknown = lim.Code == LimitationDeclarationSignerNotAllowed && (signers == nil || signers.Unread != "")
	if ok || !hasClusterFacts(rec) {
		return rec, nil, true
	}
	kept, _ := withoutClusterFacts(rec)
	return kept, []Limitation{{Code: lim.Code, Source: rev.Source,
		Message: "revision " + rev.Service + " carries cluster facts that are not shown: " + lim.Message}}, true
}

// DeclarationAccepted is the one declaration predicate: whether the
// declarer of rec (which must carry a declaration) is accepted: a person
// whose signature prov verified and classified human (the reader's own
// classification, never the record's claim: an ambient or CI-classified
// signer never counts) whom policy vouches for, and, for an offering
// revision (scope set), whose entry covers scope ([DeclarationSignerPolicy.Covers]);
// a declaration of a service's cluster facts (scope nil) needs the person
// alone ([DeclarationSignerPolicy.Allows]).
// When it is not, the limitation's code and message say why: a draft is
// never a version (LimitationDeclarationDraftIgnored), no verified
// signature names the asker as a person (LimitationDeclarationSignerUnverified),
// or policy does not allow the asker (LimitationDeclarationSignerNotAllowed).
// Its Source is left to the caller.
func DeclarationAccepted(prov *BundleProvenance, rec *contract.InferredRecord, policy *DeclarationSignerPolicy, scope *DeclarationScope) (VerifiedSigner, Limitation, bool) {
	d := rec.Declaration
	switch {
	case d.State != contract.DeclarationDeclared:
		return VerifiedSigner{}, Limitation{Code: LimitationDeclarationDraftIgnored, Message: "a declaration draft is not a version"}, false
	case !signedBy(prov, d.Asker):
		return VerifiedSigner{}, Limitation{Code: LimitationDeclarationSignerUnverified, Message: "no signature this reader verified names its declarer as a person"}, false
	}
	why := policy.judge(d.Asker, scope)
	if why != "" {
		return VerifiedSigner{}, Limitation{Code: LimitationDeclarationSignerNotAllowed, Message: why}, false
	}
	return VerifiedSigner{Subject: d.Asker.Subject, Issuer: d.Asker.Issuer, Class: contract.SignerClassHuman}, Limitation{}, true
}

// boundSigners keeps at most MaxProvenanceSigners of p's signers, in order,
// always keeping the one that matches asker: extra signatures anyone with
// push access attaches never push the declarer out of the list it is
// matched against.
func boundSigners(p *BundleProvenance, asker *contract.InferredSigner) {
	if p == nil || len(p.Signers) <= MaxProvenanceSigners {
		return
	}
	if asker != nil {
		if i := slices.IndexFunc(p.Signers, func(s VerifiedSigner) bool { return matches(s, *asker) }); i >= MaxProvenanceSigners {
			p.Signers[MaxProvenanceSigners-1] = p.Signers[i]
		}
	}
	p.Signers = p.Signers[:MaxProvenanceSigners]
}

// signedBy reports whether p lists a verified signature by asker, a person.
func signedBy(p *BundleProvenance, asker contract.InferredSigner) bool {
	return p != nil && slices.ContainsFunc(p.Signers, func(s VerifiedSigner) bool { return matches(s, asker) })
}

// matches reports whether s is asker, signing as a person.
func matches(s VerifiedSigner, asker contract.InferredSigner) bool {
	return s.Subject == asker.Subject && s.Issuer == asker.Issuer && s.Class == contract.SignerClassHuman
}

// clusterFact reports whether a record field or source was read from a cluster.
func clusterFact(source string) bool { return strings.HasPrefix(source, "cluster:") }

// hasClusterFacts reports whether rec carries anything read from a cluster.
func hasClusterFacts(rec *contract.InferredRecord) bool {
	return rec.Inputs.Cluster != nil || len(rec.Coverage) > 0 || rec.Hidden != nil ||
		slices.ContainsFunc(rec.Fields, func(f contract.Inferred) bool { return clusterFact(f.Source) })
}

// withoutClusterFacts is a copy of rec with no cluster-sourced field, cluster
// input, coverage or hidden count, and how many fields it dropped. rec is
// never changed: it may be shared by every view of the snapshot.
func withoutClusterFacts(rec *contract.InferredRecord) (*contract.InferredRecord, int) {
	c := *rec
	c.Fields = slices.DeleteFunc(slices.Clone(rec.Fields), func(f contract.Inferred) bool { return clusterFact(f.Source) })
	c.Inputs.Sources = slices.DeleteFunc(slices.Clone(rec.Inputs.Sources), func(s contract.InferredSourceFile) bool { return clusterFact(s.Path) })
	c.Inputs.Cluster, c.Coverage, c.Hidden = nil, nil, nil
	return &c, len(rec.Fields) - len(c.Fields)
}

// declarationScope is the namespace, workload kind and cluster of the
// inferred service rev's declaration came from, false when it has none. The
// cluster is the declaration's when s knows it, else "": a cluster id no
// source of s reported is a claim, so it never picks whose review applies.
func declarationScope(s *FleetSnapshot, rev *ContractRevision) (WorkloadScope, bool) {
	if rev.Record == nil || rev.Record.Declaration == nil {
		return WorkloadScope{}, false
	}
	d := rev.Record.Declaration
	_, ns, kind, _, ok := ParseK8sCaller(d.InferredFrom)
	cluster := ""
	if slices.ContainsFunc(s.Clusters, func(c ClusterRecord) bool { return c.ID == d.Cluster }) {
		cluster = d.Cluster
	}
	return WorkloadScope{ns, kind, cluster}, ok
}

// declarationSourceHidden reports whether hidden says no to the workload rev's
// declaration came from: its cluster facts are that workload's data, so they
// need namespace read and workload read of its kind. An inferredFrom Pacto
// cannot read hides them too: unknown is never positive. A claim of an
// external system read no workload: whether the viewer sees that system is
// restrictExternal's to decide. An offering accepted from an inferred one
// read none either: its source follows the contributed service.
func declarationSourceHidden(s *FleetSnapshot, rev *ContractRevision, hidden func(cluster, namespace, kind string) bool) bool {
	sc, ok := declarationScope(s, rev)
	if !ok {
		if rev.Record == nil || rev.Record.Declaration == nil {
			return false
		}
		return namesWorkload(rev.Record.Declaration.InferredFrom)
	}
	return hidden(sc.Cluster, sc.Namespace, sc.Kind)
}

// hideClusterDependencies is a clone of rev without the cluster-sourced
// dependencies[<name>] fields (the dependency and its compatibility) that
// resolve to a service in hiddenSvc, counted as hidden cluster fields; nil
// when it has none. The fleet's versions of a hidden service never reach a
// viewer through another service's cluster read.
func hideClusterDependencies(s *FleetSnapshot, rev *ContractRevision, hiddenSvc map[ServiceKey]bool) *ContractRevision {
	if rev.Record == nil || rev.Record.Declaration == nil || len(hiddenSvc) == 0 {
		return nil
	}
	hides := func(f contract.Inferred) bool {
		rest, ok := strings.CutPrefix(f.Field, "dependencies[")
		name, _, closed := strings.Cut(rest, "]")
		if !ok || !closed || !clusterFact(f.Source) {
			return false
		}
		to, resolved := resolveDepService(s, rev.Domain, contract.Dependency{Name: name})
		return resolved && hiddenSvc[to]
	}
	if !slices.ContainsFunc(rev.Record.Fields, hides) {
		return nil
	}
	c, rec := *rev, *rev.Record
	rec.Fields = slices.DeleteFunc(slices.Clone(rev.Record.Fields), hides)
	c.Record, c.hiddenClusterFields = &rec, len(rev.Record.Fields)-len(rec.Fields)
	return &c
}

// hideDeclarationSource is a clone of rev for a viewer who may not read the
// workload its declaration came from: no inferredFrom or source repository
// (read from that workload's image and GitOps objects), no cluster field,
// coverage or hidden count, only how many cluster fields were hidden. The
// snapshot's revision and record are never changed.
func hideDeclarationSource(rev *ContractRevision) *ContractRevision {
	c := *rev
	c.Record, c.hiddenClusterFields = withoutClusterFacts(rev.Record)
	d := *rev.Record.Declaration
	d.InferredFrom, d.Repository = "", nil
	c.Record.Declaration = &d
	c.declarationHidden = true
	return &c
}

// InferredCoverageRow is how completely one cluster source was read for a
// declared revision's inferred record.
type InferredCoverageRow struct {
	Source string `json:"source"`
	State  string `json:"state" enum:"complete,partial,failed"`
	Reason string `json:"reason,omitempty"`
}

// InferredHiddenCounts counts what a declared revision's cluster read left
// out: the services and callers the reader's permissions hid when the record
// was written, and the cluster fields this viewer may not see.
type InferredHiddenCounts struct {
	Services int `json:"services"`
	Callers  int `json:"callers"`
	Fields   int `json:"fields" doc:"Cluster fields left out because you may not read the workload the declaration came from or the service they name"`
}

// DeclarationView is who declared a revision from an inferred service and
// what they accepted. Signer is set only when the declarer is accepted: a
// signature this reader verified names the declarer as a person
// (SignatureChecked) and the reader's signer policy allows them (NotAccepted
// is empty). Otherwise ClaimedSubject is the subject the record claims, for
// a tooltip only, and NotAccepted says why its cluster facts are not shown.
type DeclarationView struct {
	State            string          `json:"state" enum:"declared,draft"`
	Signer           *VerifiedSigner `json:"signer,omitempty"`
	ClaimedSubject   string          `json:"claimedSubject,omitempty" doc:"The declarer the record claims; set only when the declarer is not accepted"`
	SignatureChecked bool            `json:"signatureChecked" doc:"A signature this reader verified names the declarer as a person"`
	NotAccepted      string          `json:"notAccepted,omitempty" doc:"Why this reader does not accept the declarer, so its cluster facts are not shown; empty when it is accepted"`
	InferredFrom     string          `json:"inferredFrom,omitempty" doc:"The inferred service the declaration came from, k8s:<namespace>/<kind>/<name>"`
	// InferredFromHidden says the viewer may not read the workload the
	// declaration came from, so InferredFrom and every cluster fact are left out.
	InferredFromHidden bool                               `json:"inferredFromHidden,omitempty" doc:"You may not read the workload the declaration came from, so its cluster facts are left out"`
	Cluster            string                             `json:"cluster,omitempty" doc:"The uid of the kube-system namespace of the cluster read"`
	Baseline           string                             `json:"baseline,omitempty" doc:"The published version the declaration started from"`
	Accepted           []string                           `json:"accepted,omitempty" doc:"The proposed ranges the declarer accepted, as <field> <range>"`
	Draft              string                             `json:"draft,omitempty" doc:"The draft tag the declaration accepted"`
	Repository         *contract.InferredSourceRepository `json:"repository,omitempty" doc:"Where the service's source lives and how it was found; left out when no source named it or you may not read the workload the declaration came from"`
}

// declarationDetail is the coverage, hidden counts and declaration view of
// rev's inferred record, each nil when it has none.
func declarationDetail(rev *ContractRevision) ([]InferredCoverageRow, *InferredHiddenCounts, *DeclarationView) {
	rec := rev.Record
	if rec == nil || rec.Declaration == nil {
		return nil, nil, nil
	}
	var cov []InferredCoverageRow
	for _, c := range rec.Coverage {
		cov = append(cov, InferredCoverageRow(c))
	}
	hidden := InferredHiddenCounts{Fields: rev.hiddenClusterFields}
	if rec.Hidden != nil {
		hidden.Services, hidden.Callers = rec.Hidden.Services, rec.Hidden.Callers
	}
	var hp *InferredHiddenCounts
	if hidden != (InferredHiddenCounts{}) {
		hp = &hidden
	}
	d := rec.Declaration
	v := &DeclarationView{State: d.State, SignatureChecked: rev.declarationChecked, InferredFrom: d.InferredFrom,
		InferredFromHidden: rev.declarationHidden, Cluster: d.Cluster, NotAccepted: rev.declarationRefused, Repository: d.Repository}
	if v.SignatureChecked && v.NotAccepted == "" {
		v.Signer = &VerifiedSigner{Subject: d.Asker.Subject, Issuer: d.Asker.Issuer, Class: d.Asker.Class}
	} else {
		v.ClaimedSubject = d.Asker.Subject
	}
	if d.Baseline != nil {
		v.Baseline = d.Baseline.Version
	}
	if d.Draft != nil {
		v.Draft = d.Draft.Tag
	}
	for _, a := range d.Accepted {
		v.Accepted = append(v.Accepted, a.Field+" "+a.Range)
	}
	return cov, hp, v
}
