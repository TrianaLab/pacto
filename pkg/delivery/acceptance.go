package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/predicate"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The acceptance record: a person accepts proposed dependency fields of a
// service, or a break a provider announced, with one signed statement
// attached to the accepting service's published bundle.
const (
	PredicateAcceptance    = predicate.Acceptance
	AcceptanceArtifactType = "application/vnd.pacto.acceptance.v1+json"
	// AcceptanceDraftArtifactType is an acceptance a person has not signed
	// yet: an agent, CI or a key wrote it on someone's behalf.
	AcceptanceDraftArtifactType = "application/vnd.pacto.acceptance-draft.v1+json"
	// PredicateAcceptanceDraft is a signed acceptance draft: its signer asks,
	// it decides nothing.
	PredicateAcceptanceDraft = "delivery.pacto.trianalab.io/acceptance-draft/v1"
	// AcceptanceTagPrefix starts every write-once acceptance tag:
	// pacto-accept-<subject hex>-<12 hex of the manifest digest>.
	AcceptanceTagPrefix = "pacto-accept-"
	// AcceptanceDraftTagPrefix starts every acceptance draft tag,
	// pacto-accept-draft-<n>: never an acceptance tag, whose next part is hex.
	AcceptanceDraftTagPrefix = "pacto-accept-draft-"
	AcceptKindRanges         = "ranges"
	AcceptKindBreak          = "break"
	// AcceptKindVulnerability is a person's exception for one vulnerability
	// in the accepting version, until a date: what pacto.vulnerabilities
	// reads as a cover.
	AcceptKindVulnerability = "vulnerability"
	// MaxAcceptances is the most acceptance records a reader opens per
	// subject; MaxAcceptanceBytes the largest record layer it fetches.
	MaxAcceptances     = 50
	MaxAcceptanceBytes = 64 << 10
)

// AcceptanceRecord is delivery.pacto.trianalab.io/acceptance/v1.
type AcceptanceRecord struct {
	// Service is the accepting service's fleet key; Version the version
	// of the bundle the record is attached to.
	Service string `json:"service"`
	Version string `json:"version"`
	// Kind is ranges, break or vulnerability.
	Kind          string                 `json:"kind"`
	Ranges        []AcceptedRange        `json:"ranges,omitempty"`
	Break         *AcceptedBreak         `json:"break,omitempty"`
	Vulnerability *AcceptedVulnerability `json:"vulnerability,omitempty"`
	// Intent is AcceptanceIntent of the record and its subject.
	Intent string `json:"intent,omitempty"`
}

// AcceptedRange is one accepted field: its key, the accepted value, what
// Pacto proposed and where the proposal came from.
type AcceptedRange struct {
	Field    string `json:"field"`
	Value    string `json:"value"`
	Proposed string `json:"proposed,omitempty"`
	Source   string `json:"source,omitempty"`
}

// AcceptedBreak names the accepted break: the provider (fleet key), the
// version that breaks, the digest of its breaks[] entry naming the consumer
// (BreakAnnouncement) and, when that version is published, its bundle.
type AcceptedBreak struct {
	Provider     string `json:"provider"`
	Version      string `json:"version"`
	Announcement string `json:"announcement"`
	Bundle       string `json:"bundle,omitempty"`
}

// MaxExceptionDays is how far ahead of its signing a vulnerability
// exception's until date may be: an exception is a dated decision, never a
// standing waiver. A plan refuses a later date, and an exception signed
// with one covers nothing.
const MaxExceptionDays = 30

// AcceptedVulnerability is one accepted vulnerability: its id (a CVE or the
// scanner's own id), the last day it is accepted (YYYY-MM-DD, UTC) and why.
// A withdrawal names no until: it ends the exception for the id. The newest
// signed record per service, version and id wins (NewestExceptions), so a
// record with a new until supersedes an older one and a withdrawal ends it.
type AcceptedVulnerability struct {
	ID        string `json:"id"`
	Until     string `json:"until,omitempty"`
	Reason    string `json:"reason"`
	Withdrawn bool   `json:"withdrawn,omitempty"`
}

// Expires is when v stops covering: the start of the day after Until, UTC.
// An unreadable Until is the zero time, so it covers nothing.
func (v AcceptedVulnerability) Expires() time.Time {
	at, err := time.Parse(time.DateOnly, v.Until)
	if err != nil {
		return time.Time{}
	}
	return at.AddDate(0, 0, 1)
}

// AcceptanceStatement is an in-toto Statement v1 carrying an acceptance.
// Its subject is the accepting service's bundle.
type AcceptanceStatement = PredicateStatement[AcceptanceRecord]

// NewAcceptanceStatement builds the statement accepting r on subject
// (<repository>@sha256:<hex>).
func NewAcceptanceStatement(subject string, r AcceptanceRecord) AcceptanceStatement {
	repo, dgst, _ := strings.Cut(subject, "@")
	algo, hex, _ := strings.Cut(dgst, ":")
	return AcceptanceStatement{Type: StatementType, Subject: []Subject{{Name: repo, Digest: map[string]string{algo: hex}}},
		PredicateType: PredicateAcceptance, Predicate: r}
}

// SignAcceptance signs st and returns the bundle and its id, as SignRecord does.
func SignAcceptance(ctx context.Context, s Signer, st AcceptanceStatement) (bundle []byte, id string, err error) {
	return signStatement(ctx, s, st)
}

// AcceptanceTag is the write-once tag of the acceptance manifest attached to
// subject, where the registry serves no Referrers API: the prefix, the
// subject's hex and 12 hex of the manifest digest (OCI tags stop at 128
// characters).
func AcceptanceTag(subject, manifest digest.Digest) string {
	return AcceptanceTagPrefix + subject.Encoded() + "-" + manifest.Encoded()[:12]
}

// AcceptanceDraft is an acceptance nobody who may decide has signed: the
// record it would sign, the subject, who it is on behalf of and who asked (the signer of
// the draft, empty when it is unsigned). The intent digest binds the record
// to Subject, so the person accepting it signs exactly this. A person accepts it with
// pacto block publish --from-draft.
type AcceptanceDraft struct {
	Record AcceptanceRecord `json:"record"`
	// Subject is the bundle the record accepts for (<repository>@sha256:<hex>).
	Subject    string                  `json:"subject"`
	OnBehalfOf string                  `json:"onBehalfOf,omitempty"`
	Asker      contract.InferredSigner `json:"asker"`
}

// SignAcceptanceDraft signs d as an in-toto statement whose subject is the
// bundle d accepts for, and returns the bundle and its id.
func SignAcceptanceDraft(ctx context.Context, s Signer, d AcceptanceDraft) (bundle []byte, id string, err error) {
	st := NewAcceptanceStatement(d.Subject, AcceptanceRecord{})
	return signStatement(ctx, s, struct {
		Type          string          `json:"_type"`
		Subject       []Subject       `json:"subject"`
		PredicateType string          `json:"predicateType"`
		Predicate     AcceptanceDraft `json:"predicate"`
	}{st.Type, st.Subject, PredicateAcceptanceDraft, d})
}

// DecodeAcceptanceDraft strictly decodes an acceptance draft layer of
// mediaType: the draft itself (AcceptanceDraftArtifactType) or a signed
// acceptance-draft statement (BundleMediaType), whose signature it does not
// verify. An unknown key, trailing data or a draft without its record's
// service or its subject is an error.
func DecodeAcceptanceDraft(mediaType string, payload []byte) (AcceptanceDraft, error) {
	var st struct {
		Type          string          `json:"_type"`
		Subject       []Subject       `json:"subject"`
		PredicateType string          `json:"predicateType"`
		Predicate     AcceptanceDraft `json:"predicate"`
	}
	var err error
	switch mediaType {
	case AcceptanceDraftArtifactType:
		err = strictjson.Unmarshal(payload, &st.Predicate)
	case BundleMediaType:
		_, err = openStatement(payload, PredicateAcceptanceDraft, &st)
	default:
		err = fmt.Errorf("layer media type %q", mediaType)
	}
	d := st.Predicate
	if err == nil && (d.Record.Service == "" || d.Subject == "") {
		err = errors.New("the draft names no service or no subject")
	}
	if err != nil {
		return AcceptanceDraft{}, fmt.Errorf("acceptance draft: %w", err)
	}
	return d, nil
}

// OpenAcceptance verifies an acceptance bundle with verify and returns its
// statement and id. A bundle that is not one signed
// delivery.pacto.trianalab.io/acceptance/v1 statement is an error.
func OpenAcceptance(bundle []byte, verify func(bundle []byte) error) (AcceptanceStatement, string, error) {
	return openVerified(bundle, PredicateAcceptance, bundleVerifier[AcceptanceRecord](bundle, verify))
}

// AcceptanceIntent is the intent digest of accepting r on subject
// (<repository>@sha256:<hex>): the sha256 of r's canonical JSON without
// its Intent, then the subject. A plan and the record it signs agree on it.
func AcceptanceIntent(r AcceptanceRecord, subject string) string {
	r.Intent = ""
	b, _ := json.Marshal(r) // plain data; marshalling cannot fail
	return sha256Hex(append(append(b, '\n'), subject...))
}

// BreakAnnouncement is the digest of a provider's breaks[] entry: the
// sha256 of its canonical JSON with the consumers sorted, so their order
// does not matter and any other change does.
func BreakAnnouncement(b contract.Break) string {
	b.Consumers = slices.Sorted(slices.Values(b.Consumers))
	raw, _ := json.Marshal(b) // plain data; marshalling cannot fail
	return sha256Hex(raw)
}

// JudgedAcceptance is one verified acceptance record and how it was judged:
// its id, where it is (<repository>@sha256:<hex>), who signed it, when, and
// its state (an impact.Accept* constant) with why.
type JudgedAcceptance struct {
	Record   AcceptanceRecord
	ID       string
	Ref      string
	Signer   string
	Issuer   string
	State    string
	Reason   string
	SignedAt time.Time
}

// AcceptanceOwner is who may accept for a service: its owner claim
// (declared, else attested) and the verified owner policy read, nil when
// none was.
type AcceptanceOwner struct {
	Claim  OwnerClaim
	Policy *OwnerPolicy
}

// DeclaredAcceptanceOwner is owner, declared, judged with no owner policy.
func DeclaredAcceptanceOwner(owner contract.Owner) AcceptanceOwner {
	return AcceptanceOwner{Claim: OwnerClaim{Owner: owner, Provenance: ownerDeclared}}
}

// JudgeAcceptance says whether a verified acceptance counts: only when a
// person signed it (ReadsAsDecision of the signer's class under rules),
// that person holds the accepting service's owner right and, for a break,
// the announcement has not expired at asOf. Under a verified owner policy
// the owner right is DecideOwnerRight's, so a member of an attested owner
// or a default approver counts; with none it is the declared owner's DRI or
// an email contact, case-insensitively, as before owner policies. expires
// is the break's YYYY-MM-DD expiry, "" when none is recorded: unknown never
// counts. A vulnerability exception also counts only while its until date
// is at most MaxExceptionDays after signedAt, the day it was signed (a zero
// signedAt is unknown and never counts).
func JudgeAcceptance(st AcceptanceStatement, signer PublisherIdentity, rules []SignerClassRule, owner AcceptanceOwner, expires string, signedAt, asOf time.Time) (state, reason string) {
	class, by := ClassifySigner(signer, rules)
	if !ReadsAsDecision(class) {
		return impact.AcceptProposal, fmt.Sprintf("signed by %s, a %s signer (%s): a proposal until a person accepts it", signer.Subject, class, by)
	}
	signer.Class = class
	if !HoldsOwnerRight(st.Predicate.Service, signer, owner, asOf) {
		_, name := fleet.ParseServiceKey(fleet.ServiceKey(st.Predicate.Service))
		route, declared := OwnerRoute(name, owner.Claim.Owner)
		if declared {
			route = "waiting for " + route
		}
		return impact.AcceptRouted, route
	}
	switch v := st.Predicate.Vulnerability; st.Predicate.Kind {
	case AcceptKindBreak:
		if why := impact.ExpiredBreak(expires, asOf); why != "" {
			return impact.AcceptExpired, why
		}
	case AcceptKindVulnerability:
		if v == nil {
			return impact.AcceptExpired, "the exception names no vulnerability"
		}
		if v.Withdrawn {
			break // a withdrawal ends the exception; it has no until to expire
		}
		if !asOf.Before(v.Expires()) {
			return impact.AcceptExpired, "the exception expired on " + v.Until
		}
		if pastExceptionCap(*v, signedAt) {
			return impact.AcceptExpired, fmt.Sprintf("the exception ends on %s, more than %s after it was signed: a standing waiver, never an exception", v.Until, words.Count(MaxExceptionDays, "day", "days"))
		}
	}
	return impact.AcceptCounted, ""
}

// Exception is j as pacto.vulnerabilities reads it: a vulnerability record
// a person who owns the service signed, unexpired when it was judged. Any
// other record, a draft or a routed one, is no exception.
func (j JudgedAcceptance) Exception() (vuln.Exception, bool) {
	v := j.Record.Vulnerability
	if j.Record.Kind != AcceptKindVulnerability || v == nil || v.Withdrawn || j.State != impact.AcceptCounted {
		return vuln.Exception{}, false
	}
	return vuln.Exception{ID: v.ID, Until: v.Expires(), Signer: j.Signer, Reason: v.Reason}, true
}

// JudgedException is one exception record a person who owns the service
// signed, as NewestExceptions reduces them: the exception it would be (an
// expired or over-the-cap one with a zero Until, so it covers nothing), when
// it was signed and whether it withdraws the exception.
type JudgedException struct {
	vuln.Exception
	SignedAt  time.Time
	Withdrawn bool
}

// NewestExceptions is the exception each id's newest record leaves, in the
// order the ids first appear: a newer record supersedes an older one, even
// once it has expired, and a withdrawal leaves none. A tie in SignedAt goes
// to the later record.
func NewestExceptions(js []JudgedException) []vuln.Exception {
	newest := map[string]int{}
	var order []string
	for i, j := range js {
		k, seen := newest[j.ID]
		if !seen {
			order = append(order, j.ID)
		}
		if !seen || !j.SignedAt.Before(js[k].SignedAt) {
			newest[j.ID] = i
		}
	}
	var out []vuln.Exception
	for _, id := range order {
		if j := js[newest[id]]; !j.Withdrawn && !j.Until.IsZero() {
			out = append(out, j.Exception)
		}
	}
	return out
}

// JudgeException opens bundle, an acceptance record attached to subject
// (sha256:<hex>), with verify and judges it as a pacto.vulnerabilities
// exception of service (a service key) at version: one only for a
// vulnerability record that belongs to that subject, service and version,
// signed by a person owner lets accept, unexpired at asOf and ending at
// most MaxExceptionDays after the day it was signed. Any other record, or
// one that does not verify, covers nothing. A client and the
// promoter judge every exception through it. ok is also true for an expired
// record (a zero Until) and a withdrawal the owner signed: each supersedes
// an older record of the same id in NewestExceptions.
func JudgeException(bundle []byte, verify func([]byte) (PublisherIdentity, time.Time, error), subject, service, version string, rules []SignerClassRule, owner AcceptanceOwner, asOf time.Time) (JudgedException, bool) {
	var signer PublisherIdentity
	var signedAt time.Time
	st, _, err := OpenAcceptance(bundle, func(b []byte) (err error) {
		signer, signedAt, err = verify(b)
		return err
	})
	if err != nil || ForeignAcceptance(st, service, version, subject) != "" {
		return JudgedException{}, false
	}
	state, _ := JudgeAcceptance(st, signer, rules, owner, "", signedAt, asOf)
	return JudgedAcceptance{Record: st.Predicate, Signer: signer.Subject, State: state, SignedAt: signedAt}.Judged()
}

// Judged is j as NewestExceptions reads it: a vulnerability record the
// owner signed, counted or expired (an expired one, or a withdrawal, with a
// zero Until). A proposal, a routed record or any other kind is none.
func (j JudgedAcceptance) Judged() (JudgedException, bool) {
	v := j.Record.Vulnerability
	if j.Record.Kind != AcceptKindVulnerability || v == nil || (j.State != impact.AcceptCounted && j.State != impact.AcceptExpired) {
		return JudgedException{}, false
	}
	x := JudgedException{Exception: vuln.Exception{ID: v.ID, Signer: j.Signer, Reason: v.Reason}, SignedAt: j.SignedAt, Withdrawn: v.Withdrawn}
	if j.State == impact.AcceptCounted && !v.Withdrawn {
		x.Until = v.Expires()
	}
	return x, true
}

// pastExceptionCap reports whether v ends more than MaxExceptionDays after
// the day signedAt falls on, UTC. A zero signedAt is always past it.
func pastExceptionCap(v AcceptedVulnerability, signedAt time.Time) bool {
	return signedAt.IsZero() || v.Expires().After(signedAt.UTC().Truncate(24*time.Hour).AddDate(0, 0, MaxExceptionDays+1))
}

// ForeignAcceptance says why a verified statement does not belong to
// subject (sha256:<hex>) of service (a service key) at version, "" when it
// does.
func ForeignAcceptance(st AcceptanceStatement, service, version, subject string) string {
	algo, hex, _ := strings.Cut(subject, ":")
	if len(st.Subject) != 1 || st.Subject[0].Digest[algo] != hex {
		return "its statement names another subject"
	}
	if st.Predicate.Service != service || st.Predicate.Version != version {
		return fmt.Sprintf("it accepts for %s %s, not %s %s", st.Predicate.Service, st.Predicate.Version, service, version)
	}
	return ""
}

// DeclaredOwner is c's owner unless rec, its bundle's record, says the
// owner was inferred: an inferred owner never accepts.
func DeclaredOwner(c *contract.Contract, rec *contract.InferredRecord) contract.Owner {
	if rec != nil && slices.ContainsFunc(rec.Fields, func(f contract.Inferred) bool { return strings.HasPrefix(f.Field, "service.owner") }) {
		return contract.Owner{}
	}
	return c.Service.Owner
}

// HoldsOwnerRight reports whether the person signer may accept for service:
// the one owner match acceptances and carried declaration ranges share.
// With no owner policy only a declared owner's DRI or email contact may
// (ownerMatches, the rule before owner policies: an attested owner never
// counts there). Under one, signer may when DecideOwnerRight would let them
// change the owner: one owner rule for declarations and acceptances.
func HoldsOwnerRight(service string, signer PublisherIdentity, owner AcceptanceOwner, asOf time.Time) bool {
	switch {
	case signer.Subject == "":
		return false
	case owner.Policy == nil:
		return owner.Claim.Provenance == ownerDeclared && ownerMatches(owner.Claim.Owner, signer.Subject)
	}
	change := OwnerClaim{Provenance: ownerDeclared}
	if owner.Claim.Owner.IsEmpty() {
		change.Owner = contract.Owner{DRI: signer.Subject} // no owner to remove: the signer names one
	}
	return DecideOwnerRight(service, signer, owner.Claim, change, owner.Policy, "", asOf).Allowed
}

// ownerMatches reports whether san is owner's DRI or one of its email
// contacts, case-insensitively. A team-only owner matches nobody: a
// certificate names a person, never a team.
func ownerMatches(owner contract.Owner, san string) bool {
	if san == "" {
		return false
	}
	if strings.EqualFold(owner.DRI, san) {
		return true
	}
	return slices.ContainsFunc(owner.Contacts, func(c contract.OwnerContact) bool {
		return c.Type == "email" && strings.EqualFold(c.Value, san)
	})
}

// OwnerRoute is who may accept for service: its declared owner's DRI and
// email contacts (declared), or how to get an owner when it declares none.
func OwnerRoute(service string, owner contract.Owner) (route string, declared bool) {
	var who []string
	if owner.DRI != "" {
		who = append(who, owner.DRI)
	}
	for _, c := range owner.Contacts {
		if c.Type == "email" {
			who = append(who, c.Value)
		}
	}
	if len(who) == 0 {
		return service + " declares no owner: declare service.owner with pacto block plan service/" + service + " --owner <team>, then pacto block publish, or ask a default approver (whoever may update its workload)", false
	}
	return "the owner of " + service + ": " + strings.Join(who, ", "), true
}

// ForImpact is j in the shape pkg/impact reads.
func (j JudgedAcceptance) ForImpact() impact.Acceptance {
	a := impact.Acceptance{State: j.State, By: j.Signer, Issuer: j.Issuer, Record: j.Ref, Reason: j.Reason, SignedAt: j.SignedAt}
	if b := j.Record.Break; b != nil {
		a.Break = &impact.BreakRef{Provider: b.Provider, Version: b.Version, Announcement: b.Announcement}
	}
	for _, r := range j.Record.Ranges {
		a.Fields = append(a.Fields, r.Field)
	}
	return a
}
