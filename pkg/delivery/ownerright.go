package delivery

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/refusal"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxOwnerPolicyRules bounds the signer rules of one owner policy, default
// approvers and team rules together.
const MaxOwnerPolicyRules = 200

// SignerRule matches one signer by its OIDC issuer, compared exactly, and its
// subject, matched by a pinned pattern.
type SignerRule struct {
	Name    string `json:"name,omitempty" doc:"A name that refusals and the who-may-set list print"`
	Issuer  string `json:"issuer" doc:"The OIDC issuer, compared exactly"`
	Subject string `json:"subject" doc:"A pattern anchored with ^ and $ that the signer subject must match"`
}

// OwnerPolicy is who may set a service owner beside the owner's own members:
// the default approvers, the signers that count as members of a team and the
// issuers whose email subjects count as people.
type OwnerPolicy struct {
	DefaultApprovers []SignerRule            `json:"defaultApprovers,omitempty" doc:"Signers who may set any service owner"`
	Teams            map[string][]SignerRule `json:"teams,omitempty" doc:"Per team, the signers who count as its members"`
	EmailIssuers     []string                `json:"emailIssuers,omitempty" doc:"Issuers whose email subjects match an owner's DRI or email contacts"`
	TeamRepositories map[string][]string     `json:"teamRepositories,omitempty" doc:"Per team, the registry repository patterns (path.Match over host/path) it owns: a person signer entry with no repositories covers an offering only at a repository its person's own team owns"`
	// TeamSourceRepositories scope CI publishing as TeamRepositories scope
	// a person: a CI publish of an offering is accepted only at a
	// registry repository whose owner team is the one team listing the
	// certificate's source repository here, by its exact URL and its
	// immutable id, signed at the one protected ref the entry names.
	TeamSourceRepositories map[string][]fleet.SourceRepository `json:"teamSourceRepositories,omitempty" doc:"Per team, the source code repositories it owns, each an object {repository, id, ref}: the exact URL (https://github.com/acme/payments-api), the repository's immutable id, which a repository renamed away and recreated under the name never carries, and the one protected ref its CI publishes from (refs/heads/main or refs/tags/<tag>): a CI publish of an offering is accepted only at a registry repository whose owner team (teamRepositories) is the one team listing the certificate's source repository, and only from a certificate signed at that exact ref. A pattern is refused, and so is a repository two teams list"`
	// SourceOwnerID is the immutable id of the organization the source
	// repositories belong to: a CI certificate's source repository owner
	// id must equal it.
	SourceOwnerID  string `json:"sourceOwnerId,omitempty" doc:"The immutable id of the organization (GitHub's repository_owner_id) every teamSourceRepositories entry belongs to; a CI publish of an offering is accepted only from a certificate whose source repository owner id equals it. Required when teamSourceRepositories is set"`
	AllowAnyIssuer bool   `json:"allowAnyIssuer,omitempty" doc:"Accept a person's declaration of an offering or a service's cluster facts from every issuer of the signer policy when it names no interactiveIssuers. False refuses them all until interactiveIssuers names the issuers whose tokens only an interactive login gets"`
}

// Check refuses a rule with no issuer or a subject pattern that is not pinned,
// an empty email issuer, more than MaxOwnerPolicyRules rules, team
// repositories that are malformed or claimed by two teams, and team source
// repositories that are no exact repository URL, that name no immutable id,
// that two teams claim or that name no sourceOwnerId.
func (p OwnerPolicy) Check() error {
	if err := checkTeamRepositories(p.TeamRepositories); err != nil {
		return err
	}
	if err := checkTeamSourceRepositories(p.TeamSourceRepositories, p.SourceOwnerID); err != nil {
		return err
	}
	n := len(p.DefaultApprovers)
	if err := checkSignerRules("default approver", p.DefaultApprovers); err != nil {
		return err
	}
	teams := make([]string, 0, len(p.Teams))
	for team := range p.Teams {
		teams = append(teams, team)
	}
	slices.Sort(teams)
	for _, team := range teams {
		n += len(p.Teams[team])
		if err := checkSignerRules("team "+team, p.Teams[team]); err != nil {
			return err
		}
	}
	if n > MaxOwnerPolicyRules {
		return fmt.Errorf("%s, over the %d rule bound", words.Count(n, "rule", "rules"), MaxOwnerPolicyRules)
	}
	if slices.Contains(p.EmailIssuers, "") {
		return errors.New("emailIssuers holds an empty issuer")
	}
	return nil
}

// checkTeamRepositories refuses an empty or malformed repository pattern,
// one not written host/path in contract.CanonicalOCIRepository's one form
// (contract.NonCanonicalRepository: the form owner matches), and a
// repository two teams claim: the same pattern, or one pattern that
// matches the other as written. Patterns that only overlap past that (for
// example */api and payments/*) are not caught here; the signer policy then
// finds two owners and covers nothing there.
func checkTeamRepositories(repos map[string][]string) error {
	teams := slices.Sorted(maps.Keys(repos))
	for i, a := range teams {
		for _, pa := range repos[a] {
			if _, err := path.Match(pa, ""); pa == "" || err != nil {
				return fmt.Errorf("teamRepositories of team %s: %q is no repository pattern", a, pa)
			}
			if why := contract.NonCanonicalRepository(pa); why != "" {
				// A claim that can never match leaves its repository to an
				// overlapping team: refused, never silent.
				return fmt.Errorf("teamRepositories of team %s: %s, so it would match no repository a reader reads", a, why)
			}
			for _, b := range teams[i+1:] {
				for _, pb := range repos[b] {
					mab, _ := path.Match(pa, pb)
					mba, _ := path.Match(pb, pa)
					if !contract.SameTeam(a, b) && (mab || mba) {
						return fmt.Errorf("teamRepositories: a repository is claimed by both team %s (%q) and team %s (%q)", a, pa, b, pb)
					}
				}
			}
		}
	}
	return nil
}

// checkTeamSourceRepositories refuses a source repository that is no
// exact URL (a scheme, a host and a path, with no pattern character: a
// pattern admits every repository a member creates under a matching name),
// one that names no immutable id (a name freed by a rename or a delete is
// anyone's in the organization), one that names no ref or a ref protectedRef
// refuses (every branch and pull request would publish as the team),
// one two teams claim (compared without case, as the forge compares
// names; one team's two spellings are one team) and, with any entry, an
// empty ownerID.
func checkTeamSourceRepositories(repos map[string][]fleet.SourceRepository, ownerID string) error {
	claimed := map[string]string{}
	for _, team := range slices.Sorted(maps.Keys(repos)) {
		for _, e := range repos[team] {
			u, err := url.Parse(e.Repository)
			if err != nil || u.Scheme == "" || u.Host == "" || strings.Trim(u.Path, "/") == "" || strings.ContainsAny(e.Repository, "*?[]#\\") {
				return fmt.Errorf("teamSourceRepositories of team %s: %q is no exact repository URL (https://github.com/<org>/<repository>): a pattern admits every repository a member creates under a matching name", team, e.Repository)
			}
			if e.ID == "" {
				return fmt.Errorf("teamSourceRepositories of team %s: %q names no id: write {repository: <url>, id: <id>} with the repository's immutable id (gh api repos/<org>/<repository> --jq .id), since any member of the organization who recreates a renamed or deleted repository under its name would publish as the team", team, e.Repository)
			}
			if e.Ref == "" {
				return fmt.Errorf("teamSourceRepositories of team %s: %q names no ref: write {repository: <url>, id: <id>, ref: refs/heads/<branch>} with the protected ref its CI publishes from, since every branch and pull request of the repository would otherwise publish as the team", team, e.Repository)
			}
			if !protectedRef(e.Ref) {
				return fmt.Errorf("teamSourceRepositories of team %s: %q names ref %q, no exact protected ref (refs/heads/<branch> or refs/tags/<tag>, no pattern character): a pattern or a pull request ref admits a change no reviewer merged", team, e.Repository, e.Ref)
			}
			if strings.Contains(e.Workflow, "://") != strings.Contains(e.Workflow, "@") || strings.ContainsAny(e.Workflow, "*?[]") || slices.Contains(e.Triggers, "") {
				return fmt.Errorf("teamSourceRepositories of team %s: %q names workflow %q or triggers %q, not a path of the repository (.github/workflows/release.yml), a reusable workflow's whole identity with its ref (https://github.com/<org>/<repository>/.github/workflows/<file>@<sha>) or events", team, e.Repository, e.Workflow, e.Triggers)
			}
			key := strings.ToLower(e.Repository)
			if other, ok := claimed[key]; ok && !contract.SameTeam(other, team) {
				return fmt.Errorf("teamSourceRepositories: %q is claimed by both team %s and team %s", e.Repository, other, team)
			}
			claimed[key] = team
		}
	}
	if len(claimed) > 0 && ownerID == "" {
		return errors.New("teamSourceRepositories is set and sourceOwnerId is empty: name the immutable id of the organization its repositories belong to")
	}
	return nil
}

// checkSignerRules refuses a rule in rules with no issuer or an unpinned
// subject; where names the list in the error.
func checkSignerRules(where string, rules []SignerRule) error {
	for i, r := range rules {
		switch {
		case r.Issuer == "":
			return fmt.Errorf("%s rule %d: issuer is empty", where, i)
		case !PinnedPattern(r.Subject):
			return fmt.Errorf("%s rule %d: subject %q is not a pinned pattern (^...$ matching one identity)", where, i, r.Subject)
		}
	}
	return nil
}

// ReadOwnerPolicy reads the owner policy at path, decoded strictly and checked.
// On any failure it returns nil and the reason: a policy that cannot be read is
// no policy, never an empty one. The file is a mounted ConfigMap, which
// Kubernetes bounds at 1 MiB.
func ReadOwnerPolicy(path string) (*OwnerPolicy, string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err.Error()
	}
	var p OwnerPolicy
	if err := strictjson.Unmarshal(b, &p); err != nil {
		return nil, "the owner policy " + path + ": " + err.Error()
	}
	if err := p.Check(); err != nil {
		return nil, "the owner policy " + path + ": " + err.Error()
	}
	return &p, ""
}

// The owner right refusal codes: stable, published in pacto_block_plan's
// refusal enum and on every owner-right verdict.
const (
	// OwnerSignerNotPerson: an agent, CI or workload identity never sets an
	// owner, whoever it acts for.
	OwnerSignerNotPerson = refusal.OwnerSignerNotPerson
	// OwnerSignerNotAllowed: the person is no member of the current owner
	// and no default approver.
	OwnerSignerNotAllowed = refusal.OwnerSignerNotAllowed
	// OwnerPolicyUnverified: no verified owner policy was read, so who may
	// set the owner is unknown.
	OwnerPolicyUnverified = refusal.OwnerPolicyUnverified
	// OwnerSignerUnverified: the bundle's signer, or in the fleet the owner
	// before it, could not be verified.
	OwnerSignerUnverified = refusal.OwnerSignerUnverified
)

// OwnerRightCodes are the owner right refusal codes, in enum order.
var OwnerRightCodes = []refusal.Code{OwnerSignerNotPerson, OwnerSignerNotAllowed, OwnerPolicyUnverified, OwnerSignerUnverified}

// DefaultEmailIssuers are the issuers whose email subjects name a person's
// login when the policy lists none.
var DefaultEmailIssuers = []string{"https://accounts.google.com", "https://github.com/login/oauth", "https://login.microsoftonline.com"}

// maxMayAccept bounds who a verdict names as able to set the owner.
const maxMayAccept = 10

// OwnerClaim is a service owner and where it comes from: its provenance
// (declared, attested, declared-via-target or inferred) and, for an attested
// owner, the citation it was read at.
type OwnerClaim struct {
	Owner      contract.Owner
	Provenance string
	Source     string
}

// OwnerRight is the verdict on one owner-setting signer: the access answer
// (source registry-policy), the refusal code, what granted it and who may set
// the owner.
type OwnerRight struct {
	WorkloadAccess
	Code      refusal.Code `json:"code,omitempty" enum:"OWNER_SIGNER_NOT_PERSON,OWNER_SIGNER_NOT_ALLOWED,OWNER_POLICY_UNVERIFIED,OWNER_SIGNER_UNVERIFIED" doc:"Why the signer may not set the owner; empty when allowed"`
	Grant     string       `json:"grant,omitempty" doc:"What allowed it: unchanged, declared-owner, attested-owner or default-approver:<rule name>"`
	MayAccept []string     `json:"mayAccept,omitempty" doc:"Who may set the owner: the owner's members, its DRI and the default approver rules, at most 10"`
	Message   string       `json:"message" doc:"The verdict as one sentence"`
}

// DecideOwnerRight decides whether signer may change service's owner from
// current to proposed (removing it included). In order: an unchanged owner
// needs no right; a signer who is no person never has it; a member of a
// current declared or attested owner has it, and so does a default approver.
// With no verified policy (nil, policyFrom says why) anyone else is
// unverified, never allowed; otherwise refused.
func DecideOwnerRight(service string, signer PublisherIdentity, current, proposed OwnerClaim, policy *OwnerPolicy, policyFrom string, now time.Time) OwnerRight {
	r := OwnerRight{WorkloadAccess: WorkloadAccess{Resource: "services", Name: service, Source: AccessByRegistryPolicy, At: now.UTC().Format(time.RFC3339)},
		MayAccept: mayAccept(current, policy)}
	memberSource := current.Provenance == ownerDeclared || current.Provenance == ownerAttested
	switch {
	case proposed.Owner.Equal(current.Owner):
		r.Allowed, r.Grant = true, "unchanged"
	case !ReadsAsDecision(signer.Class):
		r.Code = OwnerSignerNotPerson
	case memberSource && isMember(signer, current.Owner, policy):
		r.Allowed, r.Grant = true, current.Provenance+"-owner"
	case policy != nil && approverRule(signer, policy) != "":
		r.Allowed, r.Grant = true, "default-approver:"+approverRule(signer, policy)
	case policy == nil:
		r.Code, r.Unverified = OwnerPolicyUnverified, "no verified owner policy: "+policyFrom
	default:
		r.Code = OwnerSignerNotAllowed
	}
	r.Message = ownerRightMessage(r, signer, current, policy, policyFrom)
	return r
}

// DecideFirstOwner decides whether signer may name proposed as the owner of
// service, a service no version declares yet (a created one): DecideOwnerRight
// has no current owner to take members from, so here the members of the
// proposed owner have the right, and so does a default approver. A signer who
// is no person never has it; with no verified policy (nil, policyFrom says
// why) anyone else is unverified, never allowed; otherwise refused.
func DecideFirstOwner(service string, signer PublisherIdentity, proposed OwnerClaim, policy *OwnerPolicy, policyFrom string, now time.Time) OwnerRight {
	team := OwnerClaim{Owner: proposed.Owner, Provenance: ownerDeclared}
	// Team membership is read from the verified owner policy alone, so
	// without one no team member can be named as able to create.
	listed := team
	if policy == nil {
		listed.Owner.Team = ""
	}
	r := OwnerRight{WorkloadAccess: WorkloadAccess{Resource: "services", Name: service, Source: AccessByRegistryPolicy, At: now.UTC().Format(time.RFC3339)},
		MayAccept: mayAccept(listed, policy)}
	switch {
	case !ReadsAsDecision(signer.Class):
		r.Code = OwnerSignerNotPerson
	case isMember(signer, proposed.Owner, policy):
		r.Allowed, r.Grant = true, "first-owner"
	case policy != nil && approverRule(signer, policy) != "":
		r.Allowed, r.Grant = true, "default-approver:"+approverRule(signer, policy)
	case policy == nil:
		r.Code, r.Unverified = OwnerPolicyUnverified, "no verified owner policy: "+policyFrom
	default:
		r.Code = OwnerSignerNotAllowed
	}
	r.Message = ownerRightMessage(r, signer, team, policy, policyFrom)
	if r.Code == OwnerSignerNotAllowed {
		r.Message = "a new service names an owner its creator belongs to: " + whoMay(team, policy) + " may create one owned by " + ownerLabel(proposed.Owner)
	}
	return r
}

// JudgeOwnerSigners decides the owner change a bundle makes from each of its
// verified signers through DecideOwnerRight: the first allowed verdict wins,
// else the most decisive refusal (a person outside the rule over a signer who
// is no person over an unknown policy). With no verified signer the change is
// unverified, OWNER_SIGNER_UNVERIFIED, and why says what was read.
func JudgeOwnerSigners(service string, signers []PublisherIdentity, why string, current, proposed OwnerClaim, policy *OwnerPolicy, policyFrom string, now time.Time) OwnerRight {
	var best *OwnerRight
	for _, s := range signers {
		v := DecideOwnerRight(service, s, current, proposed, policy, policyFrom, now)
		if v.Allowed {
			return v
		}
		if best == nil || decisive(v.Code) > decisive(best.Code) {
			best = &v
		}
	}
	if best != nil {
		return *best
	}
	why = cmp.Or(why, "no signature of it verified")
	return OwnerRight{WorkloadAccess: WorkloadAccess{Resource: "services", Name: service, Source: AccessByRegistryPolicy,
		Unverified: why, At: now.UTC().Format(time.RFC3339)}, Code: OwnerSignerUnverified, MayAccept: mayAccept(current, policy),
		Message: "the owner this version of " + service + " sets is unverified: " + why}
}

// decisive ranks the refusal codes, the most decisive highest.
func decisive(code refusal.Code) int {
	return len(OwnerRightCodes) - slices.Index([]refusal.Code{OwnerSignerNotAllowed, OwnerSignerNotPerson, OwnerPolicyUnverified, OwnerSignerUnverified}, code)
}

// The owner provenances a member of the owner is read from (516-S1's
// constants in pkg/fleet).
const (
	ownerDeclared = "declared"
	ownerAttested = "attested"
)

// isMember reports whether signer belongs to owner: a team rule of the
// policy, or a person's email login equal to the DRI or an email contact.
func isMember(signer PublisherIdentity, owner contract.Owner, policy *OwnerPolicy) bool {
	if owner.Team != "" && slices.ContainsFunc(policy.RulesOf(owner.Team), func(r SignerRule) bool { return r.Matches(signer) }) {
		return true
	}
	if !emailIssuerAllowed(signer.Issuer, policy) || !strings.Contains(signer.Subject, "@") {
		return false
	}
	if strings.EqualFold(signer.Subject, owner.DRI) {
		return true
	}
	return slices.ContainsFunc(owner.Contacts, func(c contract.OwnerContact) bool {
		return c.Type == "email" && strings.EqualFold(c.Value, signer.Subject)
	})
}

// RulesOf are the signer rules that count as members of team, under every spelling the policy names it by (RC38: a team
// is compared in contract.TeamName's one form, so the rules of commerce-team are commerce's); none for a nil policy.
func (p *OwnerPolicy) RulesOf(team string) []SignerRule {
	var out []SignerRule
	if p == nil {
		return out
	}
	for _, t := range slices.Sorted(maps.Keys(p.Teams)) {
		if contract.SameTeam(t, team) {
			out = append(out, p.Teams[t]...)
		}
	}
	return out
}

// TeamsOf are the teams whose signer rules signer matches, sorted; none for
// a nil policy.
func (p *OwnerPolicy) TeamsOf(signer PublisherIdentity) []string {
	var out []string
	if p == nil {
		return out
	}
	for team, rules := range p.Teams {
		if slices.ContainsFunc(rules, func(r SignerRule) bool { return r.Matches(signer) }) {
			out = append(out, team)
		}
	}
	slices.Sort(out)
	return out
}

// emailIssuerAllowed reports whether issuer's email subjects name people:
// the policy's email issuers, else DefaultEmailIssuers.
func emailIssuerAllowed(issuer string, policy *OwnerPolicy) bool {
	issuers := DefaultEmailIssuers
	if policy != nil && len(policy.EmailIssuers) > 0 {
		issuers = policy.EmailIssuers
	}
	return slices.Contains(issuers, issuer)
}

// approverRule is the name (else the subject) of the first default approver
// rule signer matches, "" for none.
func approverRule(signer PublisherIdentity, policy *OwnerPolicy) string {
	for _, r := range policy.DefaultApprovers {
		if r.Matches(signer) {
			return cmp.Or(r.Name, r.Subject)
		}
	}
	return ""
}

// Matches reports whether signer has r's issuer and a subject r pins.
func (r SignerRule) Matches(signer PublisherIdentity) bool {
	return r.Issuer == signer.Issuer && anchoredMatch(r.Subject, signer.Subject)
}

// mayAccept is who may set an owner over current: its team's members and
// DRI, when current is declared or attested, then each default approver
// rule, deduplicated and bounded.
func mayAccept(current OwnerClaim, policy *OwnerPolicy) []string {
	var out []string
	if current.Provenance == ownerDeclared || current.Provenance == ownerAttested {
		if current.Owner.Team != "" {
			out = append(out, current.Owner.Team+" members")
		}
		if current.Owner.DRI != "" {
			out = append(out, current.Owner.DRI)
		}
	}
	if policy != nil {
		for _, r := range policy.DefaultApprovers {
			out = append(out, cmp.Or(r.Name, r.Subject))
		}
	}
	out = anypath.Unique(out)
	return out[:min(len(out), maxMayAccept)]
}

// ownerRightMessage is the verdict as one sentence, one builder per code.
func ownerRightMessage(r OwnerRight, signer PublisherIdentity, current OwnerClaim, policy *OwnerPolicy, policyFrom string) string {
	switch r.Code {
	case "":
		return "allowed to set service.owner of " + r.Name + " (" + r.Grant + ")"
	case OwnerSignerNotPerson:
		return notPersonMessage(signer, current, policy)
	case OwnerPolicyUnverified:
		return "who may set service.owner is unknown: no verified owner policy was read (" + policyFrom + "); " + whoMay(current, policy) + " may set it"
	}
	return notAllowedMessage(current, policy)
}

// notPersonMessage refuses a signer who is no person.
func notPersonMessage(signer PublisherIdentity, current OwnerClaim, policy *OwnerPolicy) string {
	who := cmp.Or(signer.Subject, "an unsigned run")
	return "only a person may set service.owner, and " + who + " signs as " + cmp.Or(string(signer.Class), "no person") + "; " +
		whoMay(current, policy) + " may set it"
}

// notAllowedMessage refuses a person outside the rule, in the approved UX
// form: service.owner is attested as team payments (<citation>); only
// payments members or default approvers (platform-admins) may set it.
func notAllowedMessage(current OwnerClaim, policy *OwnerPolicy) string {
	label := ownerLabel(current.Owner)
	switch current.Provenance {
	case ownerAttested:
		return "service.owner is attested as " + label + " (" + current.Source + "); " + whoMay(current, policy) + " may set it"
	case ownerDeclared:
		return "service.owner is declared as " + label + "; " + whoMay(current, policy) + " may set it"
	}
	return "service.owner has no declared or attested owner yet; " + whoMay(current, policy) + " may set the first one"
}

// ownerLabel is how a sentence names owner: team payments, DRI ana@acme.com.
func ownerLabel(o contract.Owner) string {
	if k, ok := o.Key(); ok {
		return strings.ToLower(k.KindLabel()) + " " + k.Value
	}
	return "its contacts"
}

// whoMay names who may set the owner over current: only payments members or
// default approvers (platform-admins). With no verified policy the default
// approvers are unknown, never absent, and the list is never "only".
func whoMay(current OwnerClaim, policy *OwnerPolicy) string {
	var parts []string
	if current.Provenance == ownerDeclared || current.Provenance == ownerAttested {
		switch {
		case current.Owner.Team != "":
			parts = append(parts, current.Owner.Team+" members")
		case current.Owner.DRI != "":
			parts = append(parts, current.Owner.DRI)
		}
	}
	var names []string
	if policy != nil {
		for _, r := range policy.DefaultApprovers {
			names = append(names, cmp.Or(r.Name, r.Subject))
		}
	}
	if names = anypath.Unique(names); len(names) > 0 {
		parts = append(parts, "default approvers ("+strings.Join(names[:min(len(names), maxMayAccept)], ", ")+")")
	}
	if policy == nil {
		return strings.Join(append(parts, "the default approvers (unknown until a verified owner policy is read)"), " or ")
	}
	if len(parts) == 0 {
		return "nobody (no default approvers are configured)"
	}
	return "only " + strings.Join(parts, " or ")
}

// protectedRef reports whether ref is one exact branch or tag ref
// (refs/heads/<branch> or refs/tags/<tag>) with no pattern character, the
// only refs a team source repository entry may name.
func protectedRef(ref string) bool {
	name, ok := strings.CutPrefix(ref, "refs/heads/")
	if !ok {
		name, ok = strings.CutPrefix(ref, "refs/tags/")
	}
	return ok && name != "" && !strings.ContainsAny(name, "*?[]")
}
