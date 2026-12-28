package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Federation: a parent installation reads each child installation's fleet
// with the child's fleet-read credential, read only. The request names the
// installations already on the path, so a child that finds itself on it, or
// a path at MaxFederationDepth, refuses instead of reading its own children.
const (
	// SourceKindInstallation is the kind of a child installation source.
	SourceKindInstallation = "pacto-installation"
	// FederationPathHeader carries the installation identities a read went
	// through, root first, comma-separated.
	FederationPathHeader = "X-Pacto-Federation-Path"
	// MaxFederationDepth is the most installations a read goes through.
	MaxFederationDepth = 4
	// MaxFederatedServices bounds the services one child answers.
	// ponytail: one page of 10000 per child; page the federation answer when a
	// child holds more.
	MaxFederatedServices = 10000
	// LimitationInstallationNewer: a child answered with a code this Pacto
	// does not catalogue, so it runs a newer Pacto and its answer is partial.
	LimitationInstallationNewer = "INSTALLATION_NEWER"
	// The source error codes of a child installation.
	InstallationUnread = "INSTALLATION_UNREAD"
	InstallationHidden = "INSTALLATION_HIDDEN"
)

// FederationPath is the identities header h names, at most one past
// MaxFederationDepth (enough to refuse).
func FederationPath(h string) []string {
	var out []string
	for p := range strings.SplitSeq(h, ",") {
		if p = strings.TrimSpace(p); p != "" && len(out) <= MaxFederationDepth {
			out = append(out, p)
		}
	}
	return out
}

// CheckFederation refuses a federated read whose path already holds self,
// the installation's identity (FederationCycle), or that went through
// MaxFederationDepth installations (FederationDepthExceeded). An empty self
// checks the depth only: the identity is the installation key, never a URL.
func CheckFederation(path []string, self string) *refusal.Refusal {
	if self != "" && slices.Contains(path, self) {
		return refusal.New(refusal.FederationCycle, FederationPathHeader,
			"installation "+self+" is already on the federation path "+strings.Join(path, " > ")+": a child reads no installation above it")
	}
	if len(path) >= MaxFederationDepth {
		return refusal.New(refusal.FederationDepthExceeded, FederationPathHeader,
			fmt.Sprintf("the federation path %s goes through %s, the most is %d", strings.Join(path, " > "), words.Count(len(path), "installation", "installations"), MaxFederationDepth))
	}
	return nil
}

// FederatedService is one service a child installation answers.
type FederatedService struct {
	Domain string `json:"domain,omitempty"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty" doc:"The service's compliance status in the child, as its own fleet answers it"`
}

// FederationAnswer is what a child installation answers its parent: its
// identity, its version, its fleet's asOf and completeness, its services
// by domain and the answers of its own children, bounded. Refused names the
// code a descendant was left out with (FederationCycle when it is already
// on the path, FederationDepthExceeded past the depth bound): such a stub
// carries its identity only.
type FederationAnswer struct {
	Installation string             `json:"installation" doc:"The installation key id; empty when the child does not advertise it"`
	Version      string             `json:"version,omitempty"`
	AsOf         time.Time          `json:"asOf"`
	Completeness Completeness       `json:"completeness"`
	Total        int                `json:"total"`
	Truncated    bool               `json:"truncated,omitempty"`
	Services     []FederatedService `json:"services"`
	Children     []FederationAnswer `json:"children,omitempty" doc:"The answers of this installation's own children"`
	Refused      refusal.Code       `json:"refused,omitempty" doc:"Why a descendant was left out: FederationCycle or FederationDepthExceeded"`
}

// Federation is this installation's answer to a parent that read it through
// path: every visible service by domain and name, at most
// MaxFederatedServices, and its children's answers, a descendant already on
// the path or past the depth bound left out by identity.
func (q *Query) Federation(self, version string, path []string) *FederationAnswer {
	keys := q.sortedServiceKeys()
	m := q.meta()
	out := &FederationAnswer{Installation: self, Version: version, AsOf: m.AsOf, Completeness: m.Completeness, Total: len(keys),
		Truncated: len(keys) > MaxFederatedServices, Services: make([]FederatedService, 0, len(keys))}
	for _, k := range keys {
		s := q.snap.Services[k]
		out.Services = append(out.Services, FederatedService{Domain: s.Domain, Name: s.Name, Status: s.Status})
	}
	slices.SortFunc(out.Services, func(a, b FederatedService) int {
		return cmp.Or(cmp.Compare(a.Domain, b.Domain), cmp.Compare(a.Name, b.Name))
	})
	out.Services = out.Services[:min(len(keys), MaxFederatedServices)]
	children := make([]FederationAnswer, len(q.snap.Installations))
	for i, r := range q.snap.Installations {
		children[i] = r.FederationAnswer
	}
	seen := append(slices.Clone(path), self)
	// Each child was bounded at ingest; this answer and every child's share
	// one budget too, within what a parent reads of one child.
	all := newFederationBudget().bound(FederationAnswer{Completeness: CompletenessComplete, Services: out.Services,
		Children: pruneFederation(children, seen, MaxFederationDepth-len(seen))}, len(seen)-1)
	out.Services, out.Children, out.Truncated = all.Services, all.Children, out.Truncated || all.Truncated
	if slices.ContainsFunc(out.Children, refused) {
		out.Completeness = CompletenessPartial
	}
	return out
}

// pruneFederation is a copy of answers with every descendant whose identity
// seen holds, or deeper than budget levels, left out as a stub naming why.
func pruneFederation(answers []FederationAnswer, seen []string, budget int) []FederationAnswer {
	var out []FederationAnswer
	for _, a := range answers {
		switch {
		case a.Installation != "" && slices.Contains(seen, a.Installation):
			a = FederationAnswer{Installation: a.Installation, AsOf: a.AsOf, Completeness: CompletenessPartial, Refused: refusal.FederationCycle}
		case budget <= 0:
			a = FederationAnswer{Installation: a.Installation, AsOf: a.AsOf, Completeness: CompletenessPartial, Refused: refusal.FederationDepthExceeded}
		default:
			a.Services = slices.Clone(a.Services)
			a.Children = pruneFederation(a.Children, append(slices.Clone(seen), a.Installation), budget-1)
		}
		out = append(out, a)
	}
	return out
}

// refused reports whether a, or a descendant of it, was left out.
func refused(a FederationAnswer) bool {
	return a.Refused != "" || slices.ContainsFunc(a.Children, refused)
}

// InstallationRecord is one child's answer in the snapshot, by its source.
type InstallationRecord struct {
	Source string `json:"source"`
	FederationAnswer
}

// ingestInstallation keeps a child source's answer, bounded (federationBudget).
func ingestInstallation(snap *FleetSnapshot, src Source, a *FederationAnswer) {
	if a == nil {
		return
	}
	b := newFederationBudget()
	snap.Installations = append(snap.Installations, InstallationRecord{Source: src.ID(), FederationAnswer: b.bound(*a, 1)})
}

// The bounds of one child's answer, its whole subtree together: a
// compromised child cannot bloat its parent's fleet, or the parent's answer
// to its own parent, past them (sec-c p12 F3).
const (
	// maxFederationString bounds every string an answer carries (a DNS name's
	// length); a service with a longer one is left out, a longer identity,
	// version or status is dropped.
	maxFederationString = 253
	// maxFederationChildren bounds the children of one answer and
	// maxFederationNodes the answers of a subtree.
	maxFederationChildren = 64
	maxFederationNodes    = 256
)

// federationBudget is what is left of one subtree's bounds.
type federationBudget struct{ services, nodes int }

func newFederationBudget() *federationBudget {
	return &federationBudget{services: MaxFederatedServices, nodes: maxFederationNodes}
}

// bound is a, at depth installations below this one, within b: its services
// and every descendant's together at most MaxFederatedServices, at most
// maxFederationChildren children an answer and maxFederationNodes answers,
// a descendant past MaxFederationDepth a FederationDepthExceeded stub, and
// no string longer than maxFederationString. Whatever is cut marks the
// answer Truncated, or partial for a descendant left out.
func (b *federationBudget) bound(a FederationAnswer, depth int) FederationAnswer {
	b.nodes--
	a.Installation, a.Version = fitString(a.Installation), fitString(a.Version)
	if a.Completeness != CompletenessComplete && a.Completeness != CompletenessEmpty {
		a.Completeness = CompletenessPartial
	}
	if a.Refused != refusal.FederationCycle && a.Refused != refusal.FederationDepthExceeded {
		if a.Refused != "" { // a code this Pacto does not know: part of the answer was not understood
			a.Completeness = CompletenessPartial
		}
		a.Refused = ""
	}
	services := a.Services[:0:0] // nil stays nil, empty stays empty; never aliases a
	for _, s := range a.Services {
		if len(services) == b.services || len(s.Domain) > maxFederationString || len(s.Name) > maxFederationString {
			a.Truncated = true
			continue
		}
		s.Status = fitString(s.Status)
		services = append(services, s)
	}
	a.Services, b.services = services, b.services-len(services)
	var children []FederationAnswer
	for _, c := range a.Children {
		switch {
		case len(children) == maxFederationChildren || b.nodes <= 0:
			a.Truncated, a.Completeness = true, CompletenessPartial
		case depth >= MaxFederationDepth:
			b.nodes--
			children = append(children, FederationAnswer{Installation: fitString(c.Installation), AsOf: c.AsOf, Completeness: CompletenessPartial, Refused: refusal.FederationDepthExceeded})
			a.Completeness = CompletenessPartial
			continue
		default:
			children = append(children, b.bound(c, depth+1))
			continue
		}
		break
	}
	a.Children = children
	return a
}

// fitString is s, or "" when it is longer than maxFederationString.
func fitString(s string) string {
	if len(s) > maxFederationString {
		return ""
	}
	return s
}

// InstallationQuery selects one child (all when empty) and, for one child,
// the page of its services: those whose name or domain holds Text, or the
// one Service names (name or domain/name).
type InstallationQuery struct {
	Installation string
	Text         string
	Service      string
	Offset       int
	Limit        int
}

// LimitationInstallationSummary: a parent reads each child service's
// domain, name and status only; its edges, findings and reasons are the
// child's own answer, so a graph or an explain of it is partial.
const LimitationInstallationSummary = "INSTALLATION_SUMMARY_ONLY"

// InstallationDomain is one domain of a child and its services on the page.
type InstallationDomain struct {
	Domain   string             `json:"domain"`
	Services []FederatedService `json:"services"`
}

// InstallationGroup is one child installation: whether the parent read it,
// when, how complete its own answer was and, when one child is asked for,
// its services by domain. An unread child is listed with its error, never
// left out.
type InstallationGroup struct {
	Name         string               `json:"name"`
	Identity     string               `json:"identity,omitempty"`
	Version      string               `json:"version,omitempty"`
	Status       SourceStatus         `json:"status"`
	Error        *SourceError         `json:"error,omitempty"`
	AsOf         *time.Time           `json:"asOf,omitempty"`
	Completeness Completeness         `json:"completeness"`
	Total        int                  `json:"total"`
	Truncated    bool                 `json:"truncated,omitempty"`
	Domains      []InstallationDomain `json:"domains,omitempty"`
	// Children are the child's own children, without their services.
	Children []FederationAnswer `json:"children,omitempty" doc:"The child's own children, each with its completeness and asOf, without services; refused names why one was left out"`
}

// InstallationsResult is the federated read: installation > domain >
// service. Completeness is the federation's own: empty with no child,
// partial when a child was not read or answered partial.
type InstallationsResult struct {
	Meta         Meta                `json:"meta"`
	Items        []InstallationGroup `json:"items"`
	Completeness Completeness        `json:"completeness"`
	// More says more services of the one child asked for follow this page.
	More bool `json:"more,omitempty"`
}

// Installations answers the child installations, each with its asOf and
// completeness; for iq.Installation, its services by domain, paged.
func (q *Query) Installations(iq InstallationQuery) (*InstallationsResult, error) {
	recs := map[string]*InstallationRecord{}
	for i := range q.snap.Installations {
		recs[q.snap.Installations[i].Source] = &q.snap.Installations[i]
	}
	if iq.Installation == "" && (iq.Text != "" || iq.Service != "") {
		return nil, &InvalidQueryError{Field: "installation", Reason: "a text or a service is looked up in one child installation: name it"}
	}
	out := &InstallationsResult{Meta: q.meta(), Items: []InstallationGroup{}, Completeness: CompletenessEmpty}
	for _, st := range q.snap.Sources {
		name := strings.TrimPrefix(st.ID, SourceKindInstallation+":")
		if st.Kind != SourceKindInstallation || iq.Installation != "" && name != iq.Installation {
			continue
		}
		g := installationGroup(name, st, recs[st.ID])
		if iq.Installation != "" && recs[st.ID] != nil {
			svcs := matchServices(recs[st.ID].Services, iq)
			if iq.Service != "" && len(svcs) == 0 {
				return nil, &NotFoundError{Kind: "service", ID: iq.Service + " in installation " + iq.Installation}
			}
			pg := Paginate(svcs, iq.Limit, max(iq.Offset, 0), DefaultSearchLimit, MaxSearchLimit)
			g.Domains, out.More = byDomain(pg.Items), pg.Truncated
		}
		out.Items = append(out.Items, g)
		out.Completeness = worseCompleteness(out.Completeness, g.Completeness)
	}
	if iq.Installation != "" && len(out.Items) == 0 {
		return nil, &InvalidQueryError{Field: "installation", Value: iq.Installation, Reason: "no child installation of that name"}
	}
	return out, nil
}

// InstallationDetail is Installations for a graph or an explain of one
// child service: the parent holds its status only, so the answer is
// partial with LimitationInstallationSummary.
func (q *Query) InstallationDetail(iq InstallationQuery) (*InstallationsResult, error) {
	out, err := q.Installations(iq)
	if err != nil {
		return nil, err
	}
	out.Completeness = CompletenessPartial
	out.Meta.Limitations = append(slices.Clone(out.Meta.Limitations), Limitation{Code: LimitationInstallationSummary, Source: SourceKindInstallation + ":" + iq.Installation,
		Message: "the parent reads this child service's domain, name and status only: ask the child installation for its edges, findings and reasons"})
	return out, nil
}

// matchServices are the services iq keeps: all, those whose name or domain
// holds iq.Text (any case), or the one iq.Service names.
func matchServices(svcs []FederatedService, iq InstallationQuery) []FederatedService {
	text := strings.ToLower(iq.Text)
	return slices.DeleteFunc(slices.Clone(svcs), func(s FederatedService) bool {
		if iq.Service != "" {
			return iq.Service != s.Name && iq.Service != s.Domain+"/"+s.Name
		}
		return !strings.Contains(strings.ToLower(s.Name), text) && !strings.Contains(strings.ToLower(s.Domain), text)
	})
}

// installationGroup is one child's group: a child read whole is its own
// answer's completeness, one not read (or hidden from this view) unknown.
func installationGroup(name string, st SourceState, rec *InstallationRecord) InstallationGroup {
	g := InstallationGroup{Name: name, Status: st.Status, Error: st.Error, AsOf: clonePtr(st.LastSuccessfulSync), Completeness: CompletenessPartial}
	switch {
	case rec == nil && st.Status == SourceAvailable:
		g.Error = &SourceError{Code: InstallationHidden, Message: "your view does not read the federated installations"}
	case rec != nil:
		g.Identity, g.Version, g.Total, g.Truncated, g.Children = rec.Installation, rec.Version, rec.Total, rec.Truncated, summaries(rec.Children)
		at := rec.AsOf
		g.AsOf = &at
		if st.Status == SourceAvailable {
			g.Completeness = rec.Completeness
		}
	}
	return g
}

// summaries is a copy of answers without their services, at every depth.
func summaries(answers []FederationAnswer) []FederationAnswer {
	var out []FederationAnswer
	for _, a := range answers {
		a.Services, a.Children = nil, summaries(a.Children)
		out = append(out, a)
	}
	return out
}

// byDomain groups services, in their order, by domain, each service
// without the domain its group names.
func byDomain(svcs []FederatedService) []InstallationDomain {
	var out []InstallationDomain
	for _, s := range svcs {
		if len(out) == 0 || out[len(out)-1].Domain != s.Domain {
			out = append(out, InstallationDomain{Domain: s.Domain})
		}
		s.Domain = ""
		out[len(out)-1].Services = append(out[len(out)-1].Services, s)
	}
	return out
}

// worse is the less complete of a and b; empty yields to either.
func worseCompleteness(a, b Completeness) Completeness {
	rank := map[Completeness]int{CompletenessComplete: 1, CompletenessPartial: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}
