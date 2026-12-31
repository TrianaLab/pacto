package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Declarer plans and carries out declaring an inferred service for the
// person behind a request: the host reads the cluster as them, signs with
// their fresh login or saves a draft, and writes only into the service's
// bundle repository. The route has already resolved the workload in the
// viewer's snapshot and refused callers with no identity.
type Declarer interface {
	// Plan is what declaring w would publish, or accepting in.FromDraft.
	Plan(r *http.Request, w DeclareWorkload, in DeclareInput) (*DeclareAnswer, error)
	// Accept signs the planned declaration or saves it as a draft.
	Accept(r *http.Request, w DeclareWorkload, in DeclareAcceptInput) (*DeclareAcceptAnswer, error)
	// CanWrite reports whether the host can write at all: a local host, or
	// a shared one with a push credential of its own.
	CanWrite() bool
	// AcceptOffer is what the person behind r can do here with the accept
	// plan whose intent digest is intent: sign, save a draft, or neither.
	AcceptOffer(r *http.Request, intent string) AcceptExecuteOffer
	// AcceptRanges signs the accept plan the person reviewed, saves it as an
	// acceptance draft or accepts a draft, with the same signer, review and
	// write rules as a declaration.
	AcceptRanges(r *http.Request, t AcceptTarget, in AcceptExecuteInput) (*AcceptExecuteAnswer, error)
	// MayDeclareTemplate reports whether the caller of ctx may accept a
	// golden path a catalog holds here: on a shared host, update pactos in
	// the installation namespace.
	MayDeclareTemplate(ctx context.Context) bool
}

// DeclareWorkload is the inferred service a declaration is for, as the
// viewer's snapshot names it. An external system a claim is for has Key
// external:<identity>, Name the identity and no cluster fields; a golden
// path a catalog holds has Key template:<namespace>/<name>, Name the
// template's name and Template set.
type DeclareWorkload struct {
	Key       string
	Name      string
	Cluster   string
	Namespace string
	Kind      string
	// Repositories and RepositoryUnknown are the workload as the viewer's
	// restricted snapshot shows it: the plan names its repository from them
	// alone, and from no list RepositoryUnknown says is incomplete.
	Repositories      []fleet.InferredRepository
	RepositoryUnknown string
	// View is the viewer's restricted fleet, set for an external system, an
	// inferred offering and a golden path: a plan names nothing it hides.
	View *fleet.Query
	// Offering, From and Source are set for an inferred offering a producer
	// contributed (Key its contributed service): the offering it offers, the
	// verified record it is accepted from (<repository>@sha256:<hex>) and the
	// cluster object its bundle cites, nil when it cites none or SourceUnread
	// says why it was not read. Cluster is the cluster whose installation
	// advertised it, empty for a producer the trust config grants.
	Offering     string
	From         string
	Source       *fleet.SourceObject
	SourceUnread string
	// Template is set when the subject is an inferred golden path; the
	// workload fields are then empty.
	Template *fleet.InferredTemplate
	// Owner and Domain are what a source outside every contract (a catalog)
	// reports for the inferred service: the plan proposes them, and each
	// stays out of pacto.yaml unless the person accepts it.
	Owner, Domain *fleet.InferredFact
}

// DraftRef names one draft by its tag and the digest the person was shown.
type DraftRef struct {
	Tag    string `json:"tag" pattern:"^draft-[0-9]+$" maxLength:"32" doc:"The draft tag, draft-<n>"`
	Digest string `json:"digest" pattern:"^sha256:[a-f0-9]{64}$" doc:"The digest of the draft the plan showed"`
}

// DeclareInput asks for a declaration plan.
type DeclareInput struct {
	ServiceKey string    `json:"serviceKey" minLength:"1" doc:"The inferred service to declare, or external:<identity> to claim an external system, or template:<namespace>/<name> for a golden path a catalog holds"`
	Accept     []string  `json:"accept,omitempty" maxItems:"64" doc:"The dependencies whose proposed range the declaration accepts, and service.owner or service.domain to accept the field a source proposes"`
	FromDraft  *DraftRef `json:"fromDraft,omitempty" doc:"Plan accepting this draft instead: its own texts, what nothing backs and an intent digest that covers the draft digest"`
	// Supersedes is a draft the declaration replaces: its accept saves a new
	// draft, whatever the person may sign.
	Supersedes *DraftRef `json:"supersedes,omitempty" doc:"A draft this declaration replaces: accepting it saves a new draft a person who may sign accepts, and the plan's after says so"`
	// IntentDigest names the plan a signing login was started for.
	IntentDigest string `json:"intentDigest,omitempty" doc:"The intent a signing login was started for: back from that login, the accepted ranges are the ones it was started with, whatever accept says"`
	ClaimInput
	OfferingAcceptance *OfferingInput `json:"offeringAcceptance,omitempty" doc:"Set to accept the inferred offering serviceKey names as a declared offering; the server takes the record it is accepted from from your view of the fleet"`
}

// OfferingInput is how a person accepts an inferred offering: the version
// they publish, the owner of a first acceptance and the registry path.
type OfferingInput struct {
	Name     string `json:"name,omitempty" maxLength:"63" pattern:"^[a-z0-9]([a-z0-9-]*[a-z0-9])?$" doc:"The offering accepted; defaults to the one the inferred offering offers"`
	Version  string `json:"version,omitempty" maxLength:"64" doc:"The release version (MAJOR.MINOR.PATCH) the declared offering is published at"`
	Owner    string `json:"owner,omitempty" maxLength:"253" pattern:"^[a-zA-Z0-9._/-]+$" doc:"The team that owns the offering; needed on its first acceptance"`
	Registry string `json:"registry,omitempty" maxLength:"512" doc:"The registry path the offering is published under: the dashboard's registry (the default) or a path below it"`
	// AcceptedAs adapter accepts the source as an adapter of the canonical
	// interface Implements pins (D17).
	AcceptedAs string `json:"acceptedAs,omitempty" enum:"offering,adapter" doc:"offering (the default) declares the offering; adapter drafts the source as an adapter of the canonical interface implements pins, which creates no declared offering"`
	Implements string `json:"implements,omitempty" maxLength:"1024" doc:"With acceptedAs adapter, the canonical interface the adapter implements, pinned by digest (<repository>@sha256:<hex>)"`
}

// ClaimInput names the owner and service name of a claim: set only when
// serviceKey is external:<identity>.
type ClaimInput struct {
	Owner string `json:"owner,omitempty" maxLength:"253" pattern:"^[a-zA-Z0-9._/-]+$" doc:"The team that owns the external system; set only when serviceKey is external:<identity>"`
	Name  string `json:"name,omitempty" maxLength:"63" pattern:"^[a-z0-9]([a-z0-9-]*[a-z0-9])?$" doc:"The claimed contract's service name; defaults to the contract that already stands for the system in your view (its claimer, its vendor's contract or one its catalog alias names), whose version series the claim continues, else the identity's last segment"`
	// Offering has no pattern: an invalid slug is the OfferingInvalid
	// refusal the CLI and MCP give, never a bare 422.
	Offering string `json:"offering,omitempty" maxLength:"253" doc:"The platform offering the external system is meant to join, written as display-only metadata on the claimed contract and never as service.offering; joining an offering another team provides writes a draft for that team. Invalid slugs are refused with OfferingInvalid"`
}

// DeclareAcceptInput carries out a plan the person reviewed.
type DeclareAcceptInput struct {
	ServiceKey   string    `json:"serviceKey" minLength:"1" doc:"The inferred service to declare, or external:<identity> to claim an external system, or template:<namespace>/<name> for a golden path a catalog holds"`
	Accept       []string  `json:"accept,omitempty" maxItems:"64" doc:"The dependencies whose proposed range the declaration accepts, and service.owner or service.domain to accept the field a source proposes"`
	IntentDigest string    `json:"intentDigest" minLength:"1" doc:"The intent digest of the plan the person reviewed: a plan that moved since is refused with PlanStale"`
	Mode         string    `json:"mode" enum:"sign,draft,withdraw" doc:"sign: publish the declared version signed by the person's fresh login; draft: save a draft-<n> a person accepts later; withdraw: close the draft fromDraft names, the workload stays inferred"`
	FromDraft    *DraftRef `json:"fromDraft,omitempty" doc:"Accept this draft: its tag must still name the digest the plan showed"`
	ClaimInput
	OfferingAcceptance *OfferingInput `json:"offeringAcceptance,omitempty" doc:"The offering acceptance the plan was made for"`
}

// DeclareText is one file of a declaration, at most MaxDeclareText bytes.
type DeclareText struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated,omitempty" doc:"The file is longer than 64 KiB and only its start is shown"`
}

// MaxDeclareText bounds each file a declaration plan shows.
const MaxDeclareText = 64 << 10

// NewDeclareText is data as a shown text, cut at MaxDeclareText.
func NewDeclareText(data []byte) DeclareText {
	if len(data) > MaxDeclareText {
		return DeclareText{Text: string(data[:MaxDeclareText]), Truncated: true}
	}
	return DeclareText{Text: string(data)}
}

// DeclareRange is one dependency of a declaration.
type DeclareRange struct {
	Dependency    string `json:"dependency"`
	Compatibility string `json:"compatibility" doc:"The declared range; unknown unless a person accepts the proposal"`
	Proposed      string `json:"proposed,omitempty" doc:"The range the cluster read proposes"`
	Observed      string `json:"observed,omitempty" doc:"The versions observed"`
	Accepted      bool   `json:"accepted,omitempty"`
}

// DeclareField is one service field a declaration may accept.
type DeclareField struct {
	Field    string `json:"field" enum:"service.owner,service.domain"`
	Value    string `json:"value" doc:"The proposed value: an owner key (team:<name> or dri:<name>) or a domain"`
	Source   string `json:"source" doc:"Where it was read: the workload's team label or the catalog record"`
	Accepted bool   `json:"accepted,omitempty"`
}

// DeclareSigner is who signs a declaration.
type DeclareSigner struct {
	Subject string `json:"subject,omitempty"`
	Issuer  string `json:"issuer,omitempty"`
	Class   string `json:"class"`
	Source  string `json:"source" doc:"key, ambient, login or none"`
	Why     string `json:"why,omitempty"`
}

// DeclareBaseline is the published version a declaration starts from.
type DeclareBaseline struct {
	Version string `json:"version"`
	Bundle  string `json:"bundle"`
	Signer  string `json:"signer,omitempty"`
}

// DeclarePlan is what a declaration would publish, signed by whom, as
// pacto block plan plans it.
type DeclarePlan struct {
	Service           string                             `json:"service"`
	Version           string                             `json:"version"`
	BundleRepo        string                             `json:"bundleRepo"`
	State             string                             `json:"state" doc:"declared for a person's login, else draft"`
	InferredFrom      string                             `json:"inferredFrom"`
	Cluster           string                             `json:"cluster,omitempty"`
	Baseline          *DeclareBaseline                   `json:"baseline,omitempty"`
	Deploy            string                             `json:"deploy" doc:"The baseline deploy artifact the version reuses, or none"`
	Ranges            []DeclareRange                     `json:"ranges"`
	Fields            []DeclareField                     `json:"fields,omitempty" doc:"The service fields a source proposes (service.owner, service.domain); each stays out of pacto.yaml unless accept names it"`
	Owner             string                             `json:"owner,omitempty"`
	MayAccept         []string                           `json:"mayAccept,omitempty" doc:"Who may set the owner this plan changes"`
	Signer            DeclareSigner                      `json:"signer"`
	PolicyNote        string                             `json:"policyNote,omitempty"`
	Coverage          []contract.InferredCoverage        `json:"coverage,omitempty"`
	Hidden            *contract.InferredHidden           `json:"hidden,omitempty" doc:"The called Services and callers the person's own credentials could not read: left out of the ranges"`
	ClusterAsOf       string                             `json:"clusterAsOf,omitempty" doc:"When the cluster read the plan comes from was taken"`
	Skipped           []DeclareSkipped                   `json:"skipped,omitempty" doc:"The published versions never taken as the baseline, and why"`
	IntentDigest      string                             `json:"intentDigest"`
	Unchanged         string                             `json:"unchanged,omitempty" doc:"The baseline version when nothing changed since it: nothing is written"`
	Notes             []string                           `json:"notes,omitempty"`
	Unbacked          []string                           `json:"unbacked,omitempty" doc:"Declared changes of an accepted draft that neither the baseline, the cluster read nor an accepted range backs"`
	UnbackedUnchecked string                             `json:"unbackedUnchecked,omitempty" doc:"Why what backs the draft's changes could not be checked"`
	Contract          DeclareText                        `json:"contract" doc:"pacto.yaml as it would be published"`
	Record            DeclareText                        `json:"record" doc:"pacto.inferred.yaml as it would be published"`
	Repository        *contract.InferredSourceRepository `json:"repository,omitempty" doc:"Where the service's source lives and how Pacto found it; absent when no source named it"`
	RepositoryTried   []DeclareRungNote                  `json:"repositoryTried,omitempty" doc:"Why each source Pacto tried for the repository gave nothing"`
}

// DeclareRungNote is why one source of the repository gave nothing.
type DeclareRungNote struct {
	Rung   string `json:"rung" doc:"signed-provenance, gitops, image-label, repository-map or given"`
	Reason string `json:"reason"`
}

// DeclareSkipped is a published version the plan did not take as its
// baseline.
type DeclareSkipped struct {
	Tag    string `json:"tag"`
	Signer string `json:"signer,omitempty"`
	Why    string `json:"why"`
}

// DeclareDraft is one draft-<n> of the service's bundle repository.
type DeclareDraft struct {
	Tag        string                  `json:"tag"`
	Digest     string                  `json:"digest,omitempty"`
	State      string                  `json:"state" doc:"draft, or unreadable with the reason"`
	Asker      contract.InferredSigner `json:"asker" doc:"Who wrote it; an unsigned draft names nobody and its on-behalf-of person is asserted"`
	OnBehalfOf string                  `json:"onBehalfOf,omitempty"`
	Requested  []string                `json:"requested,omitempty" doc:"The ranges it requests, as <dependency> <range>"`
	Signed     bool                    `json:"signed"`
	Reason     string                  `json:"reason,omitempty"`
}

// DeclareSigning says whether this person can sign here.
type DeclareSigning struct {
	Mode     string `json:"mode" enum:"fresh-login,none" doc:"fresh-login: the person signs with a fresh login at the identity provider; none: the person saves a draft or runs the command"`
	Identity string `json:"identity,omitempty" doc:"Who the fresh login signs as"`
	Reason   string `json:"reason,omitempty" doc:"Why the person cannot sign here"`
}

// DeclareWrite says whether this host can write a draft or a version.
type DeclareWrite struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// DeclareRefusal is a declaration that was refused: the catalog refusal
// (its code, the input it is about, why, the closest valid value and the
// next step) and Command, the next step under its released key.
type DeclareRefusal struct {
	refusal.Refusal
	Command string `json:"command,omitempty" doc:"Kept for compatibility; read cli"`
}

// Refused is r as a declaration refusal.
func Refused(r *refusal.Refusal) *DeclareRefusal {
	return &DeclareRefusal{Refusal: *r, Command: r.CLI}
}

// DeclareAnswer is a declaration plan with the drafts waiting and what this
// person can do with it here.
type DeclareAnswer struct {
	Plan        *DeclarePlan    `json:"plan,omitempty" doc:"Absent when the plan was refused before it was built"`
	Drafts      []DeclareDraft  `json:"drafts,omitempty" doc:"The service's drafts, newest first, at most 20"`
	DraftsTotal int             `json:"draftsTotal,omitempty"`
	Signing     DeclareSigning  `json:"signing"`
	Write       DeclareWrite    `json:"write"`
	NoDraft     string          `json:"noDraft,omitempty" doc:"Why this host saves no draft of this plan: a shared dashboard claims an external system only with the person's own signature"`
	Command     string          `json:"command,omitempty" doc:"The exact pacto block command a person runs in a terminal"`
	PRCLI       string          `json:"prCli,omitempty" doc:"The pacto block command that opens the repository pull request with the person's own Git token; the dashboard never opens it"`
	SignTicket  string          `json:"signTicket,omitempty" doc:"Starts the signing login once: /auth/sign?ticket=<signTicket>&return=<page>; present only with signing mode fresh-login"`
	SignedIn    bool            `json:"signedIn,omitempty" doc:"Back from a signing login: the login for the intentDigest asked about is still live, unused and unexpired"`
	Refusal     *DeclareRefusal `json:"refusal,omitempty"`
	After       *PlanAfter      `json:"after,omitempty" doc:"What follows the declaration once it is sent: the review of the team it goes to as a draft, a draft a person who may sign accepts, the delivery of the service's version, or nothing more"`
}

// DeclareAcceptAnswer is what accepting a plan wrote, or why nothing was.
type DeclareAcceptAnswer struct {
	Published string          `json:"published,omitempty" doc:"The bundle written, as <repository>@sha256:<hex>"`
	Tag       string          `json:"tag,omitempty" doc:"The version or draft-<n> tag written"`
	Draft     bool            `json:"draft,omitempty"`
	Signed    bool            `json:"signed,omitempty"`
	Command   string          `json:"command,omitempty" doc:"The command a person accepts a draft with"`
	Refusal   *DeclareRefusal `json:"refusal,omitempty"`
	Plan      *DeclareAnswer  `json:"plan,omitempty" doc:"The fresh plan of a PlanStale refusal"`
}

// registerDeclareOperations registers the plan route with a declarer, and
// the accept route only when it can also write.
func (s *Server) registerDeclareOperations(api huma.API) {
	d := s.opts.Declare
	if d == nil {
		return
	}
	registerPlanAccept(api, s.declareWorkload,
		huma.Operation{
			OperationID: "fleet-declare",
			Method:      http.MethodPost,
			Path:        "/api/fleet/declare",
			Summary:     "Plan declaring an inferred service",
			Description: "Plans what pacto block publish would publish for an inferred service, read with the person's own cluster " +
				"credentials: pacto.yaml, pacto.inferred.yaml, the version, the proposed ranges, the drafts waiting and whether " +
				"the person can sign here. It writes nothing. Signed-in and local viewers only.",
			Tags: []string{"Fleet"},
		}, func(in *DeclareInput) string { return in.ServiceKey }, s.withDeclareAfter(planOrRefusal(d.Plan)),
		d.CanWrite(), huma.Operation{
			OperationID: "fleet-declare-accept",
			Method:      http.MethodPost,
			Path:        "/api/fleet/declare/accept",
			Summary:     "Sign a declaration or save it as a draft",
			Description: "Carries out a declaration plan the person reviewed, by its intent digest: publishes the declared version " +
				"signed by the person's fresh login, saves a draft-<n> a person accepts later, or accepts a draft. It needs update " +
				"on the workload and writes only into the service's bundle repository.",
			Tags: []string{"Fleet"},
		}, func(in *DeclareAcceptInput) string { return in.ServiceKey }, d.Accept)
}

// planOrRefusal is plan with the guarantee every declare answer keeps
// (R15-fields): it carries a plan or the refusal that says why it has none,
// so no surface words a missing plan itself.
func planOrRefusal(plan func(*http.Request, DeclareWorkload, DeclareInput) (*DeclareAnswer, error)) func(*http.Request, DeclareWorkload, DeclareInput) (*DeclareAnswer, error) {
	return func(r *http.Request, w DeclareWorkload, in DeclareInput) (*DeclareAnswer, error) {
		a, err := plan(r, w, in)
		if err == nil && a.Plan == nil && a.Refusal == nil {
			a.Refusal = Refused(refusal.New(refusal.Unplannable, RequestPath, "Pacto built no declaration plan for "+in.ServiceKey+" and named no reason: plan it again"))
		}
		return a, err
	}
}

// declares reports whether the caller can be identified for a declaration:
// a local viewer or a signed-in person.
func (s *Server) declares(ctx context.Context) bool {
	a := s.opts.Auth
	return a != nil && (a.Local || s.authState(ctx).SignedIn)
}

// declareIdentity refuses a caller who cannot be identified or whose
// session came from a sign-in link: a write names its actor.
func (s *Server) declareIdentity(ctx context.Context) error {
	switch {
	case !s.declares(ctx):
		return Refuse(http.StatusForbidden, refusal.IdentityRequired,
			"sign in to declare a service: Pacto reads the cluster and writes as you")
	case s.authState(ctx).FleetOnly:
		return Refuse(http.StatusForbidden, refusal.SignInLinkReadsFleet,
			"a sign-in link reads the fleet only: sign in with your identity provider or paste your own token to declare a service")
	}
	return nil
}

// declareWorkload is the inferred service key names in the viewer's
// snapshot, after the caller's identity is checked: a hidden service and a
// declared one answer as a missing one. A key external:<identity> names the
// external system a claim is for, a key template:<namespace>/<name> the
// inferred golden path the viewer's snapshot lists.
func (s *Server) declareWorkload(ctx context.Context, key string) (DeclareWorkload, error) {
	if err := s.declareIdentity(ctx); err != nil {
		return DeclareWorkload{}, err
	}
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return DeclareWorkload{}, err
	}
	if id, ok := fleet.ParseExternalSubject(key); ok {
		x := q.SnapshotForSerialization().Externals[id]
		if x == nil || x.Class == fleet.ClassOtherEgress {
			return DeclareWorkload{}, huma.Error404NotFound("no external system with this key")
		}
		return DeclareWorkload{Key: key, Name: string(id), View: q}, nil
	}
	if strings.HasPrefix(key, fleet.TemplateSubjectPrefix) {
		return inferredTemplate(q, key)
	}
	snap := q.SnapshotForSerialization()
	rec := snap.Services[fleet.ServiceKey(key)]
	if c := offeringContribution(rec); c != nil {
		w := DeclareWorkload{Key: key, Name: rec.Name, Cluster: c.Cluster, Offering: rec.Offering, From: c.Ref, View: q}
		w.Source, w.SourceUnread = fleet.ContributionSource(snap, rec)
		return w, nil
	}
	if rec == nil || !rec.Inferred() || rec.Workload == nil {
		return DeclareWorkload{}, huma.Error404NotFound("no inferred service with this serviceKey")
	}
	wl := rec.Workload
	return DeclareWorkload{Key: key, Name: wl.Name, Cluster: wl.Cluster, Namespace: wl.Namespace, Kind: wl.Kind,
		Repositories: wl.Repositories, RepositoryUnknown: wl.RepositoriesIncomplete(), Owner: rec.InferredOwner, Domain: rec.InferredBusinessDomain}, nil
}

// offeringContribution is the verified contribution of rec when rec is an
// inferred offering a producer contributed, else nil: content no key
// verified is never accepted from.
func offeringContribution(rec *fleet.ServiceRecord) *fleet.ServiceContribution {
	if rec == nil || rec.Offering == "" || rec.Contribution == nil || rec.Contribution.KeyID == "" {
		return nil
	}
	return rec.Contribution
}

// inferredTemplate is the inferred golden path key names in view q, past
// the list cap too. When q cannot tell (no catalog is read, or one could not
// be read whole) a missing template is a refusal saying so; only a complete
// read answers it as a missing service.
func inferredTemplate(q *fleet.Query, key string) (DeclareWorkload, error) {
	t, known := q.InferredTemplate(key)
	switch {
	case t != nil:
		return DeclareWorkload{Key: key, Name: t.Name, Template: t, View: q}, nil
	case q.InferredTemplates("") == nil:
		return DeclareWorkload{}, Refuse(http.StatusConflict, refusal.TemplateCatalogUnset, "this dashboard reads no catalog: set dashboard.backstage.url to accept "+key)
	case !known:
		return DeclareWorkload{}, Refuse(http.StatusServiceUnavailable, refusal.TemplateCatalogUnavailable,
			"the catalog could not be read whole, so Pacto cannot tell whether it holds "+key+": try again once it reads complete")
	}
	return DeclareWorkload{}, huma.Error404NotFound("no inferred service with this serviceKey")
}
