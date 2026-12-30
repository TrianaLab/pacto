package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// joinReadsAtOnce bounds the members whose records are read at once.
const joinReadsAtOnce = 8

// MemberPlanOptions are how a hub plans a promote over its members.
type MemberPlanOptions struct {
	// Repository is the <registry>/pacto-targets repository the members
	// publish to; Hub is the hub cluster's UID.
	Repository, Hub string
	// Delivery reads the hub's approver signers and the PublisherConfig
	// whose delivery policy the signed placement policy sits beside.
	Delivery *Delivery
	// Authorize reviews, in the hub, who may approve members (ClusterJoins).
	Authorize authn.Review
	// Restrict, when set, says whether the reader may get stages in
	// namespace on member cluster; nil is the unrestricted reader.
	Restrict func(cluster, namespace string) bool
	// Reviewable says whether a live channel reviews for member uid: a
	// restricted reader never sees a member without one; nil is none.
	Reviewable func(uid string) bool
	// Provisioned is JoinOptions.Provisioned: what an automatic join of a
	// produced cluster is judged with.
	Provisioned ProvisionedReader
}

func (o MemberPlanOptions) joins() JoinOptions {
	return JoinOptions{Repository: o.Repository, Hub: o.Hub, Authorize: o.Authorize, Delivery: o.Delivery, Provisioned: o.Provisioned}
}

// memberRead is what one member's request stream says about a promote: the
// requests for it that verified (newest last), the newest one's furthest
// outcome, and what was not read.
type memberRead struct {
	requests    []delivery.VerifiedRequest
	outcome     *delivery.RequestOutcome
	unread      string
	unverified  int
	badOutcomes int
	requestsCut bool
	outcomesCut bool
}

// MemberPlan plans req, a member request, over the approved members of the
// hub opts names: where the promote goes (delivery.MemberPlacement), and per
// placed member what happened to the newest request a person signed for it.
// A request counts only when it verifies under the hub's approver signers as
// a person's record naming its requester, and names the member whose stream
// it is on; an outcome only when the member's approved key signed it for
// that request. What cannot be read or does not verify is counted in Notes;
// what could change the answer makes it partial. With no req.To the newest
// request for the service and environment is read, whatever its digest. A
// request the members could not take is refused (CheckMemberRequest), and
// so is req.Members naming a uid that is no approved member (NotAMember);
// the plan then covers only req.Members.
func (s *Service) MemberPlan(ctx context.Context, req delivery.Request, opts MemberPlanOptions) (delivery.MemberPlan, error) {
	if err := delivery.CheckMemberRequest(req, opts.Repository); err != nil {
		return delivery.MemberPlan{}, err
	}
	list := s.ClusterJoins(ctx, opts.joins())
	for _, uid := range req.Members {
		i := slices.IndexFunc(list.Clusters, func(c delivery.ClusterJoinState) bool { return c.UID == uid })
		switch {
		case i >= 0 && list.Clusters[i].State != delivery.JoinApproved:
			return delivery.MemberPlan{}, delivery.HubRefusal(refusal.NotAMember, list.Clusters[i].Name+" ("+uid+") is "+string(list.Clusters[i].State), req, opts.Repository)
		case i < 0 && list.Completeness == fleet.CompletenessComplete:
			return delivery.MemberPlan{}, delivery.HubRefusal(refusal.NotAMember, "no approved member "+uid+" publishes to "+list.Repository, req, opts.Repository)
		}
	}
	return s.memberPlan(ctx, req, opts, list), nil
}

// MemberPlans are the member plans, with no target digest, of service in
// each environment the hub lists (envs, in their order) or an approved
// member takes requests for (delivery.MemberEnvironments, OrderUnknown),
// read over one list of the members: those that place it on a member, hide
// one from a restricted reader or were read in part. When the members could
// not be read and no plan says so, one partial plan does.
func (s *Service) MemberPlans(ctx context.Context, service string, envs []string, opts MemberPlanOptions) []delivery.MemberPlan {
	list := s.ClusterJoins(ctx, opts.joins())
	out := []delivery.MemberPlan{}
	for _, env := range delivery.MemberEnvironments(envs, list.Clusters) {
		p := s.memberPlan(ctx, delivery.Request{Service: service, Environment: env}, opts, list)
		p.OrderUnknown = !slices.ContainsFunc(envs, func(e string) bool { return delivery.SameEnvironment(e, env) })
		if len(p.Placement.Placed) > 0 || p.Hidden > 0 || p.Completeness != fleet.CompletenessComplete {
			out = append(out, p)
		}
	}
	if len(out) == 0 && list.Completeness != fleet.CompletenessComplete {
		p := UnreadMemberPlan(service, s.env().now(), "")
		for _, l := range list.Limitations {
			p.Notes = append(p.Notes, l.Message)
		}
		out = append(out, p)
	}
	return out
}

// UnreadMemberPlan is the plan of service over members that could not be
// read at now: partial, placing nothing, with why as its note when set.
func UnreadMemberPlan(service string, now time.Time, why string) delivery.MemberPlan {
	p := delivery.MemberPlan{Service: delivery.ServiceRef{Name: service}, Members: []delivery.MemberState{},
		Placement:    delivery.MemberPlacementPlan{Placed: []delivery.PlacedMember{}, Source: delivery.PlacementUnconfirmed},
		Completeness: fleet.CompletenessPartial, AsOf: now.UTC().Format(time.RFC3339)}
	if why != "" {
		p.Notes = []string{why}
	}
	return p
}

// memberPlan is MemberPlan over list, the hub's members.
func (s *Service) memberPlan(ctx context.Context, req delivery.Request, opts MemberPlanOptions, list delivery.ClusterJoinList) delivery.MemberPlan {
	now := s.env().now()
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(s.sys.snapshotTimeout, delivery.TargetSnapshotReadTimeout))
	defer cancel()
	svc := delivery.ServiceRef{Name: req.Service}
	plan := delivery.MemberPlan{Service: svc, Environment: req.Environment, Digest: req.To, Members: []delivery.MemberState{},
		Completeness: fleet.CompletenessComplete, AsOf: now.UTC().Format(time.RFC3339)}
	mp := &memberPlanning{s: s, req: req, opts: opts, now: now, plan: &plan, list: list, trust: delivery.JoinTrust(list.Clusters)}
	for _, l := range list.Limitations {
		mp.note(l.Message, list.Completeness != fleet.CompletenessComplete)
	}
	policy, digest, err := opts.Delivery.placementPolicy(ctx)
	if err != nil {
		mp.note("the placement policy could not be verified, so no placement rule was read: "+refusal.Cause(ctx, err), true)
	}
	// The placement is known only when the members and the policy read;
	// otherwise nothing is offered to confirm.
	known := err == nil && list.Completeness == fleet.CompletenessComplete
	states := list.Clusters
	if len(req.Members) > 0 {
		states = slices.DeleteFunc(slices.Clone(states), func(c delivery.ClusterJoinState) bool { return !slices.Contains(req.Members, c.UID) })
	}
	reads := mp.read(ctx, delivery.MemberPlacement(policy, states, svc, req.Environment, nil))
	var verified []delivery.VerifiedRequest
	for _, r := range reads {
		verified = append(verified, r.requests...)
	}
	plan.Placement = delivery.MemberPlacement(policy, states, svc, req.Environment, verified)
	if plan.Placement.Source == delivery.PlacementFromPolicy {
		plan.Placement.Policy = digest
	}
	everyAsked := !slices.ContainsFunc(req.Members, func(uid string) bool {
		return !slices.ContainsFunc(plan.Placement.Placed, func(m delivery.PlacedMember) bool { return m.UID == uid })
	})
	mp.readiness(ctx)
	mp.states(reads)
	if known && everyAsked && len(plan.Placement.Placed) > 0 {
		plan.Next = delivery.ConfirmCommand(req, opts.Repository)
	}
	return plan
}

// memberPlanning is one MemberPlan call on its way to its answer.
type memberPlanning struct {
	s     *Service
	req   delivery.Request
	opts  MemberPlanOptions
	now   time.Time
	plan  *delivery.MemberPlan
	list  delivery.ClusterJoinList
	trust *delivery.TrustConfig
	// held are the readiness verdicts that hold placed members produced for
	// an environment that is not ready, by uid.
	held map[string]delivery.Verdict
}

// readiness judges the environment of each placed member an environment
// offering produced, and keeps the verdicts that hold it.
func (mp *memberPlanning) readiness(ctx context.Context) {
	for _, m := range mp.plan.Placement.Placed {
		i := slices.IndexFunc(mp.list.Clusters, func(c delivery.ClusterJoinState) bool { return c.UID == m.UID })
		if i < 0 || mp.list.Clusters[i].Provision == nil {
			continue
		}
		if v := mp.s.environmentReadiness(ctx, mp.list.Clusters[i], mp.now); v.Result != delivery.Pass {
			if mp.held == nil {
				mp.held = map[string]delivery.Verdict{}
			}
			mp.held[m.UID] = v
		}
	}
}

// environmentReadiness is delivery.EnvironmentReadiness of member st, the
// offering its provision names pulled from the registry (never a local
// path).
func (s *Service) environmentReadiness(ctx context.Context, st delivery.ClusterJoinState, now time.Time) delivery.Verdict {
	var c *contract.Contract
	why := "its provision names no offering"
	if st.Provision != nil && st.Provision.Offering != "" {
		b, err := s.resolveOCIBundle(ctx, contract.TrimOCIScheme(st.Provision.Offering))
		switch {
		case err != nil:
			why = refusal.Cause(ctx, err)
		case b.Contract == nil:
			why = "its bundle holds no contract"
		default:
			c = b.Contract
		}
	}
	return delivery.EnvironmentReadiness(st, c, why, now)
}

// heldReason is why v holds a member: its code and message.
func heldReason(v delivery.Verdict) string { return v.Citation["code"] + ": " + v.Message }

// note adds a note, and makes the plan partial when uncertain.
func (mp *memberPlanning) note(n string, uncertain bool) {
	mp.plan.Notes = append(mp.plan.Notes, n)
	if uncertain {
		mp.plan.Completeness = fleet.CompletenessPartial
	}
}

// placementPolicy is the hub's signed placement policy and its digest, read
// beside the delivery policy its published PublisherConfig names, through
// the ambient registry credentials; none when no delivery namespace is given
// or no delivery policy is configured.
func (d *Delivery) placementPolicy(ctx context.Context) (*delivery.PlacementPolicy, string, error) {
	if d.PolicyNamespace == "" {
		return nil, "", nil
	}
	cfg, err := d.publisherConfig(ctx)
	if err != nil || cfg.Policy == "" {
		return nil, "", err
	}
	return verifiedPlacement(ctx, publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.EnvInsecureRegistries()...), cfg)
}

// read reads the request streams of the placed members, joinReadsAtOnce at
// once, by uid.
func (mp *memberPlanning) read(ctx context.Context, placed delivery.MemberPlacementPlan) map[string]memberRead {
	out := map[string]memberRead{}
	if len(placed.Placed) == 0 {
		return out
	}
	policy, err := mp.opts.Delivery.classPolicy(ctx)
	if err != nil {
		mp.note("the hub's approver signers could not be read, so no request was read: "+refusal.Cause(ctx, err), true)
		return out
	}
	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(joinReadsAtOnce)
	for _, m := range placed.Placed {
		g.Go(func() error {
			repo, _ := openTargets(mp.list.Repository) // ClusterJoins opened it; its own client: a tag listing sets the page size
			r := mp.readMember(gctx, repo, policy, m.UID)
			mu.Lock()
			out[m.UID] = r
			mu.Unlock()
			return nil
		})
	}
	_ = g.Wait() // readMember notes its failures
	return out
}

// readMember reads the requests on member uid's stream that ask for the
// planned promote, and the outcomes of the newest one.
func (mp *memberPlanning) readMember(ctx context.Context, repo *remote.Repository, policy delivery.ClassPolicy, uid string) memberRead {
	var r memberRead
	var err error
	r.requests, r.unverified, r.requestsCut, err = mp.verifiedRequests(ctx, repo, policy, uid, func(q delivery.OperationRequest) bool {
		return q.Service.Name == mp.req.Service && delivery.SameEnvironment(q.Environment, mp.req.Environment) && (mp.req.To == "" || q.Digest == mp.req.To)
	})
	if err != nil {
		r.unread = refusal.Cause(ctx, err)
		return r
	}
	if len(r.requests) == 0 {
		return r
	}
	r.outcome, r.badOutcomes, r.outcomesCut, err = mp.outcomeOf(ctx, repo, uid, r.requests[len(r.requests)-1].Manifest)
	if err != nil {
		r.unread = refusal.Cause(ctx, err)
	}
	return r
}

// maxRequestPages is how many bounds of a member's requests a hub read
// takes before it says the stream was cut.
// ponytail: up to 10 x MaxOperationRequests requests verified per member per
// read; keep the verified ones across reads if a hub reads too often.
var maxRequestPages = 10

// verifiedRequests are the requests on member uid's stream that verify
// (verifyRequest) and match says to keep, oldest first, and how many did not
// verify. The hub rejects none: what does not verify under its signers now
// may once they change, so every read counts it again. It reads the stream
// a bound at a time, skipping what it read, up to maxRequestPages bounds.
func (mp *memberPlanning) verifiedRequests(ctx context.Context, repo *remote.Repository, policy delivery.ClassPolicy, uid string,
	match func(delivery.OperationRequest) bool) (reqs []delivery.VerifiedRequest, unverified int, cut bool, err error) {
	skip := map[string]bool{}
	cut = true
	for page := 0; cut && page < maxRequestPages; page++ {
		var fetched []deliveryrecord.Fetched
		if fetched, cut, err = mp.s.joinRecords.ListOperationRequestsSkipping(ctx, repo, uid, skip); err != nil {
			return nil, 0, false, err
		}
		for _, f := range fetched {
			skip[f.Manifest] = true
			v, ok := verifyRequest(policy, uid, f)
			switch {
			case !ok:
				unverified++
			case match(v.Request):
				reqs = append(reqs, v)
			}
		}
	}
	slices.SortFunc(reqs, func(a, b delivery.VerifiedRequest) int { return a.SignedAt.Compare(b.SignedAt) })
	return reqs, unverified, cut, nil
}

// outcomeOf is the furthest outcome of request on member uid's stream that
// the member's approved key signed for it (nil for none yet), with how
// many did not verify and whether the read was cut.
func (mp *memberPlanning) outcomeOf(ctx context.Context, repo *remote.Repository, uid, request string) (*delivery.RequestOutcome, int, bool, error) {
	outcomes, cut, err := mp.s.joinRecords.ListRequestOutcomes(ctx, repo, uid, request)
	if err != nil {
		return nil, 0, false, err
	}
	var furthest *delivery.RequestOutcome
	bad := 0
	for _, f := range outcomes {
		st, err := delivery.OpenRequestOutcome(f.Bundle, mp.trust, uid, signing.OpenKey)
		if err != nil || st.Predicate.Request != request {
			bad++
			continue
		}
		if o, n := st.Predicate, outcomeStage[st.Predicate.State]; n > 0 && (furthest == nil || n > outcomeStage[furthest.State]) {
			furthest = &o
		}
	}
	return furthest, bad, cut, nil
}

// outcomeStage orders outcomes: the furthest one says where a request is.
var outcomeStage = map[delivery.RequestState]int{delivery.RequestRefused: 1, delivery.RequestRaised: 2, delivery.RequestConcluded: 3}

// verifyRequest opens f, a request on member uid's stream, under the hub's
// approver signers: it counts when a person signed it as the requester it
// names and it names uid.
func verifyRequest(policy delivery.ClassPolicy, uid string, f deliveryrecord.Fetched) (delivery.VerifiedRequest, bool) {
	var req delivery.OperationRequest
	_, at, class, why := signing.VerifyPersonRecord(policy, "member request", func(verify func([]byte) error) (string, error) {
		st, err := delivery.OpenOperationRequest(f.Bundle, verify)
		req = st.Predicate
		return req.Requester, err
	})
	return delivery.VerifiedRequest{Request: req, Manifest: f.Manifest, SignedAt: at}, why == "" && class == delivery.ClassHuman && req.Cluster == uid
}

// states fills the plan's member states from reads, hiding from a
// restricted reader the members no live channel reviews for.
func (mp *memberPlanning) states(reads map[string]memberRead) {
	p, restricted := mp.plan, mp.opts.Restrict != nil
	visible := func(uid string) bool { return mp.opts.Reviewable != nil && mp.opts.Reviewable(uid) }
	var placed []delivery.PlacedMember
	for _, m := range p.Placement.Placed {
		m.Reviewable = visible(m.UID)
		if restricted && !m.Reviewable {
			p.Hidden++
			continue
		}
		placed = append(placed, m)
		p.Members = append(p.Members, mp.memberState(m, reads[m.UID]))
	}
	p.Placement.Placed = append([]delivery.PlacedMember{}, placed...)
	p.Placement.Unplaced = slices.DeleteFunc(p.Placement.Unplaced, func(u delivery.UnplacedMember) bool {
		if restricted && !visible(u.UID) {
			p.Hidden++
			return true
		}
		return false
	})
	if p.Hidden > 0 {
		p.HiddenReason = "members no live channel reviews for are hidden from a reader whose access is restricted"
	}
}

// memberState is placed member m's state from what its stream said.
func (mp *memberPlanning) memberState(m delivery.PlacedMember, r memberRead) delivery.MemberState {
	st := delivery.MemberState{UID: m.UID, Name: m.Name, State: delivery.MemberNoRequest, Stale: m.Stale}
	if i := slices.IndexFunc(mp.list.Clusters, func(c delivery.ClusterJoinState) bool { return c.UID == m.UID }); i >= 0 {
		st.AsOf = mp.list.Clusters[i].SnapshotAsOf
	}
	if m.Stale {
		mp.note(m.Name+" is stale: its snapshot is from "+st.AsOf+", so what it did since is unknown", true)
	}
	mp.readNotes(m.Name, r)
	if v, ok := mp.held[m.UID]; ok {
		st.State, st.Reason = delivery.MemberHeld, heldReason(v)
		return st
	}
	if r.unread != "" {
		st.State, st.Reason = delivery.MemberUnknown, "its request stream could not be read: "+r.unread
		return st
	}
	if len(r.requests) == 0 {
		return st
	}
	newest := r.requests[len(r.requests)-1]
	st.Digest = newest.Request.Digest
	if r.outcome == nil {
		st.State, st.Reason = delivery.MemberWaiting, "requested "+newest.SignedAt.UTC().Format(time.RFC3339)+", no answer yet"
		if m.Stale {
			st.Reason = "stale: its request waits until it reads the registry"
		}
		if mp.now.Sub(newest.SignedAt) > delivery.TargetSnapshotFreshness {
			st.State, st.Reason = delivery.MemberUnknown, "requested "+newest.SignedAt.UTC().Format(time.RFC3339)+", no answer"
			mp.note(m.Name+" has not answered a request signed at "+newest.SignedAt.UTC().Format(time.RFC3339), true)
		}
		return st
	}
	mp.outcomeState(&st, *r.outcome)
	return st
}

// readNotes notes what member name's stream left unread.
func (mp *memberPlanning) readNotes(name string, r memberRead) {
	if r.unread != "" {
		mp.note("the request stream of "+name+" could not be read: "+r.unread, true)
	}
	if r.unverified > 0 {
		mp.note(fmt.Sprintf("%s on the stream of %s did not verify under the hub's approver signers and %s not read", words.Count(r.unverified, "request", "requests"), name, were(r.unverified)), true)
	}
	if r.badOutcomes > 0 {
		mp.note(fmt.Sprintf("%s from %s did not verify and %s not read", words.Count(r.badOutcomes, "outcome", "outcomes"), name, were(r.badOutcomes)), true)
	}
	if r.requestsCut || r.outcomesCut {
		mp.note("the stream of "+name+" holds more records than a read takes, so newer ones may be missing", true)
	}
}

// were is was or were, for n.
func were(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

// concludedStates are the member states an Operation's outcome reads as;
// any other outcome (expired, cancelled, superseded) reads concluded.
var concludedStates = map[delivery.Outcome]string{delivery.Succeeded: delivery.MemberApplied, delivery.Witnessed: delivery.MemberApplied,
	delivery.Rejected: delivery.MemberRefused, delivery.Failed: delivery.MemberFailed, delivery.Errored: delivery.MemberFailed}

// outcomeState sets st from o, the newest request's furthest outcome, as
// the reader may see it (restricted).
func (mp *memberPlanning) outcomeState(st *delivery.MemberState, o delivery.RequestOutcome) {
	shown := mp.restricted(st.UID, o)
	st.Reason, st.Next = shown.Reason, shown.Next
	switch o.State {
	case delivery.RequestRefused:
		st.State, st.Reason = delivery.MemberRefused, o.Code+": "+shown.Reason
	case delivery.RequestRaised:
		st.State = delivery.MemberRaised
		if o.Operation.IntentRecord != "" {
			st.State = delivery.MemberHeld
			if shown.Operation != nil {
				st.Next = "pacto delivery approve --intent " + o.Operation.IntentRecord + " --registry " + mp.opts.Repository + " --decision approve"
			}
		}
	default:
		st.State = cmp.Or(concludedStates[o.Outcome], delivery.MemberConcluded)
		st.Reason = strings.TrimSuffix(string(o.Outcome)+": "+cmp.Or(shown.Published, shown.Reason), ": ")
	}
	if shown.Operation != nil {
		st.Operation = shown.Operation.Namespace + "/" + shown.Operation.Name
	}
}

// WriteOperationRequests signs each of reqs with signer and pushes it on its
// member's request stream, one record per member, through the ambient
// registry credentials. It first reads the members again and refuses every
// request, signing none, when one names a member that is not approved now
// (a changed key reads pending: NotAMember) or that takes no requests
// (MemberTakesNoRequests). It returns where each record is and the form
// they took.
func (s *Service) WriteOperationRequests(ctx context.Context, reqs []delivery.OperationRequest, signer delivery.Signer, opts MemberPlanOptions) ([]string, capabilities.ReferrersMode, error) {
	list := s.ClusterJoins(ctx, opts.joins())
	for _, r := range reqs {
		asked := delivery.Request{Service: r.Service.Name, Environment: r.Environment, To: r.Digest}
		i := slices.IndexFunc(list.Clusters, func(c delivery.ClusterJoinState) bool { return c.UID == r.Cluster })
		switch {
		case r.Check() != nil:
			return nil, "", r.Check()
		case i < 0 || list.Clusters[i].State != delivery.JoinApproved:
			why := "no approved member " + r.Cluster + " publishes to " + list.Repository
			if i >= 0 {
				why = list.Clusters[i].Name + " (" + r.Cluster + ") is " + string(list.Clusters[i].State) + ": " + list.Clusters[i].Reason
			}
			return nil, "", delivery.HubRefusal(refusal.NotAMember, why, asked, opts.Repository)
		case list.Clusters[i].Requests == nil:
			return nil, "", delivery.HubRefusal(refusal.MemberTakesNoRequests, list.Clusters[i].Name+" does not take requests", asked, opts.Repository)
		case list.Clusters[i].Provision != nil:
			if v := s.environmentReadiness(ctx, list.Clusters[i], s.env().now()); v.Result != delivery.Pass {
				return nil, "", fmt.Errorf("%s is held: %s; nothing was signed: request again once environment %s is ready",
					list.Clusters[i].Name, heldReason(v), list.Clusters[i].Provision.Environment)
			}
		}
	}
	ctx, cancel := delivery.WithRegistryTimeout(ctx)
	defer cancel()
	repo, _ := openTargets(list.Repository) // ClusterJoins opened it
	var refs []string
	var mode capabilities.ReferrersMode
	for _, r := range reqs {
		signed, err := delivery.SignOperationRequest(ctx, signer, delivery.NewOperationRequestStatement(r))
		if err != nil {
			return refs, mode, err
		}
		ref, m, err := deliveryrecord.PushOperationRequest(ctx, repo, signed)
		if err != nil {
			return refs, mode, err
		}
		refs, mode = append(refs, ref), m
	}
	return refs, mode, nil
}

// MemberTrust is the trust config the Stage records of the hub's approved
// members verify with (delivery.MemberRecordTrust), and the members it was
// built from.
func (s *Service) MemberTrust(ctx context.Context, opts MemberPlanOptions) (*delivery.TrustConfig, []delivery.ClusterJoinState) {
	list := s.ClusterJoins(ctx, opts.joins())
	return delivery.MemberRecordTrust(list.Clusters), list.Clusters
}

// MemberRefusal is a request a member refused at intake, or whose promote
// its gates rejected: the member, the request and that outcome.
type MemberRefusal struct {
	Member  delivery.ClusterRef
	Request delivery.OperationRequest
	Outcome delivery.RequestOutcome
}

// MemberRefusals are the refusals of the hub's members, the members a
// restricted reader may not see (counted) and what could not be read.
type MemberRefusals struct {
	Refusals   []MemberRefusal
	Hidden     int
	Unreadable []string
}

// MemberRefusals reads, on the request stream of every approved member that
// takes requests, the requests that verify (as MemberPlan does) and each
// one's furthest outcome, keeping those the member refused or whose
// Operation concluded Rejected. A restricted reader does not see a member no
// live channel reviews for (counted in Hidden), nor the namespace and
// Operation of an outcome its review of that member does not let them read.
// ponytail: every request's outcomes are read on each call, joinReadsAtOnce
// members at once and MaxOperationRequests requests each; keep the answer a
// moment if a Publish view on a large hub reads them too often.
func (s *Service) MemberRefusals(ctx context.Context, opts MemberPlanOptions) MemberRefusals {
	list := s.ClusterJoins(ctx, opts.joins())
	var out MemberRefusals
	if list.Completeness != fleet.CompletenessComplete {
		for _, l := range list.Limitations {
			out.Unreadable = append(out.Unreadable, l.Message)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(s.sys.snapshotTimeout, delivery.TargetSnapshotReadTimeout))
	defer cancel()
	var members []delivery.ClusterJoinState
	for _, c := range list.Clusters {
		switch {
		case c.State != delivery.JoinApproved || c.Requests == nil:
		case opts.Restrict != nil && (opts.Reviewable == nil || !opts.Reviewable(c.UID)):
			out.Hidden++
		default:
			members = append(members, c)
		}
	}
	if len(members) == 0 {
		return out
	}
	policy, err := opts.Delivery.classPolicy(ctx)
	if err != nil {
		out.Unreadable = append(out.Unreadable, "the hub's approver signers could not be read, so no member request was read: "+refusal.Cause(ctx, err))
		return out
	}
	mp := &memberPlanning{s: s, opts: opts, list: list, trust: delivery.JoinTrust(list.Clusters)}
	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(joinReadsAtOnce)
	for _, c := range members {
		g.Go(func() error {
			repo, _ := openTargets(list.Repository) // ClusterJoins opened it; its own client: a tag listing sets the page size
			rows, unread := mp.refusalsOf(gctx, repo, policy, c)
			mu.Lock()
			defer mu.Unlock()
			out.Refusals = append(out.Refusals, rows...)
			if unread != "" {
				out.Unreadable = append(out.Unreadable, c.Name+": "+unread)
			}
			return nil
		})
	}
	_ = g.Wait() // refusalsOf returns its failures
	return out
}

// refusalsOf are member c's refusals and what of its stream was not read.
func (mp *memberPlanning) refusalsOf(ctx context.Context, repo *remote.Repository, policy delivery.ClassPolicy, c delivery.ClusterJoinState) ([]MemberRefusal, string) {
	reqs, unverified, cut, err := mp.verifiedRequests(ctx, repo, policy, c.UID, func(delivery.OperationRequest) bool { return true })
	if err != nil {
		return nil, "its request stream could not be read: " + refusal.Cause(ctx, err)
	}
	var rows []MemberRefusal
	var unread []string
	if unverified > 0 {
		unread = append(unread, fmt.Sprintf("%s did not verify under the hub's approver signers and %s not read", words.Count(unverified, "request", "requests"), were(unverified)))
	}
	for _, r := range reqs {
		o, bad, ocut, err := mp.outcomeOf(ctx, repo, c.UID, r.Manifest)
		switch {
		case err != nil:
			unread = append(unread, "the outcomes of a request could not be read: "+refusal.Cause(ctx, err))
			continue
		case bad > 0:
			unread = append(unread, fmt.Sprintf("%s did not verify and %s not read", words.Count(bad, "outcome", "outcomes"), were(bad)))
		}
		cut = cut || ocut
		if refused(o) {
			rows = append(rows, MemberRefusal{Member: delivery.ClusterRef{UID: c.UID, Name: c.Name}, Request: r.Request, Outcome: mp.restricted(c.UID, *o)})
		}
	}
	if cut {
		unread = append(unread, "its stream holds more records than a read takes, so newer ones may be missing")
	}
	return rows, strings.Join(unread, "; ")
}

// refused reports an outcome that refused its request: at intake, or as an
// Operation that concluded Rejected.
func refused(o *delivery.RequestOutcome) bool {
	return o != nil && (o.State == delivery.RequestRefused || o.State == delivery.RequestConcluded && o.Outcome == delivery.Rejected)
}

// restricted is o as a restricted reader sees it on member uid. When that
// member's review does not let them read the namespace o names (its
// Operation's, or the Stage's a refusal names), o loses the Operation, the
// namespace and the next command, and the namespace leaves the reasons. An
// AmbiguousStage refusal names several namespaces, so its reason is
// replaced.
// ponytail: an AmbiguousStage reason is hidden even when every namespace in
// it is readable; carry the namespaces in the outcome to review each.
func (mp *memberPlanning) restricted(uid string, o delivery.RequestOutcome) delivery.RequestOutcome {
	ns := o.Namespace
	if o.Operation != nil {
		ns = o.Operation.Namespace
	}
	switch {
	case mp.opts.Restrict == nil:
		return o
	case o.Code == string(refusal.AmbiguousStage):
		o.Reason = "more than one Stage of the service matches on this member"
		return o
	case ns == "" || mp.opts.Restrict(uid, ns):
		return o
	}
	o.Operation, o.Namespace, o.Next = nil, "", ""
	o.Reason = strings.ReplaceAll(o.Reason, ns, "a namespace you may not read")
	o.Published = strings.ReplaceAll(o.Published, ns, "a namespace you may not read")
	return o
}
