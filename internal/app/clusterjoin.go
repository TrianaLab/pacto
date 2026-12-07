package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/dynamic"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/internal/boundedmap"
	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/digest"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// JoinOptions are how a hub reads the clusters that ask to join it.
type JoinOptions struct {
	// Repository is the <registry>/pacto-targets repository the members
	// publish to; Hub is the hub cluster's UID.
	Repository, Hub string
	// Authorize reviews, in the hub, whether the user an approval names
	// may approve clusterjoins named the member's UID. Required.
	Authorize authn.Review
	// Delivery reads the hub's approver signers (delivery.identities.signers).
	Delivery *Delivery
	// Include is a full cluster UID read whatever the bounds, even when no
	// tag lists it: the cluster a person decides on.
	Include string
	// Resolve, when set, gives the options each read uses, so a long-running
	// reader follows the hub's detection: an error is a partial list that
	// says why, and no repository an empty one (the hub sets no registry).
	Resolve func(context.Context) (JoinOptions, error)
	// Candidates, when set, reads the clusters the hub's GitOps and cluster
	// managers know (the operator's clusters.json), matched to the members
	// by UID at the end of each read.
	Candidates func(context.Context) (detect.Clusters, error)
	// Member says the cluster these options reach is a member of a hub, as
	// its operator's detection advertises: its plans read no joins and count
	// one unread cluster, as its promoter does (delivery.MemberOnlyUnread).
	Member bool
	// Provisioned reads the hub recorder's key a join the recorder signed
	// for a produced cluster is judged with
	// (deliveryrecord.JoinRead.Provisioned); nil counts no such join.
	Provisioned ProvisionedReader
}

// ProvisionedReader reads the trust the hub recorder's key verifies an
// automatic join with, or why it could not.
type ProvisionedReader = func(ctx context.Context) (*delivery.TrustConfig, string)

const (
	// joinVerdictTTL is how long an approve review is remembered.
	joinVerdictTTL = time.Minute
	// maxJoinVerdicts bounds the reviews remembered.
	maxJoinVerdicts = 256
	// clusterJoinsID names the source that says the joins were read partly.
	clusterJoinsID = deliveryrecord.JoinsSourceID
)

// noSigners is why no join record counts in a hub without approver signers.
const noSigners = "this hub accepts no signed approvals: set delivery.identities.signers on the hub's operator"

// ClusterJoins lists every cluster that publishes to opts.Repository and
// where it stands with this hub. A record counts only when its keyless
// signature verifies under a configured approver signer, its certificate
// maps to the user it names, and the hub lets that user approve the
// cluster now. Anything that cannot be read leaves its cluster pending and
// the list partial; nothing unknown is ever approved.
func (s *Service) ClusterJoins(ctx context.Context, opts JoinOptions) delivery.ClusterJoinList {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(s.sys.snapshotTimeout, delivery.TargetSnapshotReadTimeout))
	defer cancel()
	now := s.env().now()
	if opts.Resolve != nil {
		r, err := opts.Resolve(ctx)
		switch {
		case err != nil:
			l := unresolvedJoins(now, err)
			l.CandidatesCompleteness = fleet.CompletenessPartial
			l.Limitations = append(l.Limitations, fleet.Limitation{Code: fleet.LimitationSourceUnavailable, Source: delivery.CandidatesID,
				Message: "the candidate clusters were not read: " + err.Error()})
			return l
		case r.Repository == "" && r.Candidates != nil:
			// No member can join, yet the candidates the operator wrote show.
			return withCandidates(ctx, unresolvedJoins(now, nil), r.Candidates, now)
		case r.Repository == "":
			return unresolvedJoins(now, nil)
		}
		opts = r
	}
	p, why, unread := readPolicy(ctx, opts.Delivery)
	r := &snapshotReader{cache: &s.snapshots, now: now}
	list, _ := deliveryrecord.ReadJoins(ctx, deliveryrecord.JoinRead{Repository: opts.Repository, Hub: opts.Hub, Include: opts.Include,
		Policy: p, PolicyWhy: why, PolicyUnread: unread, Records: &s.joinRecords,
		Authorize: func(ctx context.Context, user, uid string) (bool, error) {
			return s.authorizeRecord(ctx, opts.Authorize, user, uid, now)
		},
		Fetch: func(ctx context.Context, repo *remote.Repository, reference string) ([]byte, string, error) {
			return r.fetch(ctx, repo, opts.Repository, reference)
		},
		Forbidden: apierrors.IsForbidden, VerifyPerson: signing.VerifyPersonRecord, OpenKey: signing.OpenKey, Open: openTargets,
		Provisioned: opts.Provisioned, Now: now})
	if opts.Candidates == nil {
		return list
	}
	return withCandidates(ctx, list, opts.Candidates, now)
}

// withCandidates is l with the candidates read matched to its members: a
// failed read leaves the candidates partial and says why, never an empty
// list of them.
func withCandidates(ctx context.Context, l delivery.ClusterJoinList, read func(context.Context) (detect.Clusters, error), now time.Time) delivery.ClusterJoinList {
	c, err := read(ctx)
	if err != nil {
		l.CandidatesCompleteness = fleet.CompletenessPartial
		l.Limitations = append(l.Limitations, fleet.Limitation{Code: fleet.LimitationSourceUnavailable, Source: delivery.CandidatesID,
			Message: "the candidate clusters were not read: " + err.Error()})
		return l
	}
	return delivery.MatchCandidates(l, c, now)
}

// unresolvedJoins is the list of a hub whose join options could not be
// resolved (err), partial and saying why, or that sets no registry: empty,
// since no cluster can join it.
func unresolvedJoins(now time.Time, err error) delivery.ClusterJoinList {
	l := delivery.ClusterJoinList{AsOf: now.UTC().Format(time.RFC3339), Completeness: fleet.CompletenessComplete, Clusters: []delivery.ClusterJoinState{}}
	if err != nil {
		l.Completeness = fleet.CompletenessPartial
		l.Limitations = []fleet.Limitation{{Code: fleet.LimitationSourceUnavailable, Source: clusterJoinsID, Message: "the member clusters were not read: " + err.Error()}}
	}
	return l
}

// readPolicy reads the hub's approver signers, why no record counts ("" when
// some may) and whether they could not be read.
func readPolicy(ctx context.Context, d *Delivery) (delivery.ClassPolicy, string, bool) {
	p, err := d.classPolicy(ctx)
	switch {
	case err != nil:
		return p, "the hub's approver signers could not be read, so no approval counts: " + err.Error(), true
	case len(p.Signers) == 0:
		return p, noSigners, false
	}
	return p, "", false
}

// openTargets opens the pacto-targets repository path with the ambient
// registry credentials.
func openTargets(path string) (*remote.Repository, error) {
	return ocireferrer.Open(path, ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
}

// joinVerdictCache remembers approve reviews by user and member.
type joinVerdictCache = boundedmap.Map[string, joinVerdict]

type joinVerdict struct {
	allowed bool
	until   time.Time
}

// authorizeRecord asks review whether user, with no groups (a certificate
// names none), may approve clusterjoins named uid in the hub. An answer is
// remembered for a minute; an error never is.
func (s *Service) authorizeRecord(ctx context.Context, review authn.Review, user, uid string, now time.Time) (bool, error) {
	key := user + "\x00" + uid
	if v, ok := s.joinVerdicts.Get(key); ok && now.Before(v.until) {
		return v.allowed, nil
	}
	res := authn.ClusterJoinResource
	res.Name = uid
	allowed, err := review(ctx, authn.Person{User: user}, "", res)
	if err != nil {
		return false, err
	}
	s.joinVerdicts.Put(key, joinVerdict{allowed: allowed, until: now.Add(joinVerdictTTL)}, maxJoinVerdicts)
	return allowed, nil
}

// clusterJoinSources are the sources of the members this hub approved, read
// through r, the build's one snapshot reader, each verified only under its
// approved key scoped to its UID. A member r already read is skipped. A list
// read partly adds one partial source that says what was not read. Once a
// person approved or removed a member, pending clusters add one count for
// gates ([delivery.UnreadClusters]), never a source state.
func (s *Service) clusterJoinSources(ctx context.Context, r *snapshotReader, opts JoinOptions) []fleet.Source {
	list := s.ClusterJoins(ctx, membersOnly(opts))
	var out []fleet.Source
	if list.Completeness != fleet.CompletenessComplete { // its limitations name no cluster
		id := r.claim(clusterJoinsID)
		out = append(out, fleet.NewMemorySource(id, fleet.SourceKindTargetSnapshot, &fleet.Collection{
			State: &fleet.SourceState{Status: fleet.SourcePartial}, Limitations: withSource(id, list.Limitations)}))
	}
	if unread := delivery.UnreadClusters(list); unread != nil { // a count for gates, never a source state
		out = append(out, unread)
	}
	m := *r // shares used, read and names: one reader per build
	m.trust = delivery.JoinTrust(list.Clusters)
	var repo *remote.Repository
	for _, st := range list.Clusters {
		if st.State != delivery.JoinApproved || r.read[st.UID] {
			continue
		}
		if repo == nil {
			repo, _ = openTargets(list.Repository) // it listed
		}
		r.names[st.UID] = &fleet.Cluster{ID: st.UID, Name: st.Name, NameSource: st.NameSource, ProducedBy: producedBy(st.Provision)}
		out = append(out, m.snapshot(ctx, repo, list.Repository, delivery.TargetSnapshotTagPrefix+st.UID)...)
	}
	return out
}

// producedBy is the environment p names, as the fleet shows it; nil for none.
func producedBy(p *delivery.JoinProvision) *fleet.EnvironmentRef {
	if p == nil {
		return nil
	}
	return &fleet.EnvironmentRef{Name: p.Environment, Offering: p.Offering, Revision: p.OfferingDigest}
}

// HubProvisioned reads what an automatic join is judged with from the
// hub's publisher trust config, read through d: the hub recorder's key (its
// pin signer), scoped to the hub's environment streams
// (delivery.AutomaticJoinTrust). It needs no detection, so a CI run reads it
// with the hub's ConfigMap alone; a config that cannot be read says why.
// The recorder key keeps the requirePostQuantum rule of the delivery trust
// config ($PACTO_DELIVERY_TRUST), so a classical hub record is refused where
// the reader requires ML-DSA.
func HubProvisioned(d *Delivery, hub string) ProvisionedReader {
	return func(ctx context.Context) (*delivery.TrustConfig, string) {
		local, err := DeliveryTrust("")
		if err != nil {
			return nil, "the delivery trust config could not be read: " + err.Error()
		}
		cfg, err := d.publisherConfig(ctx)
		if err != nil {
			return nil, "the hub's publisher trust config could not be read: " + err.Error()
		}
		trust, why := delivery.AutomaticJoinTrust([]byte(cfg.PinSigner), hub)
		if trust != nil && local != nil {
			trust.RequirePostQuantum = local.RequirePostQuantum
		}
		return trust, why
	}
}

// membersOnly is opts reading no candidates, however it resolves: the fleet
// reads members only, so no candidate reaches a source, a gate or a count.
func membersOnly(opts JoinOptions) JoinOptions {
	opts.Candidates = nil
	if resolve := opts.Resolve; resolve != nil {
		opts.Resolve = func(ctx context.Context) (JoinOptions, error) {
			r, err := resolve(ctx)
			r.Candidates = nil
			return r, err
		}
	}
	return opts
}

// WriteClusterJoin signs rec, a person's decision on a member, with signer
// and pushes it on the member's join stream in repo, its pacto-targets
// repository, through the ambient registry credentials. It first reads the
// member's snapshot again and refuses an approval when its join block now
// names another key than the one the person checked (rec.KeyID), so a
// swapped tag gets nothing signed. A removal needs no snapshot: it revokes
// the approved key even when the member stopped publishing. It returns where
// the record is and the form it took.
func (s *Service) WriteClusterJoin(ctx context.Context, rec delivery.ClusterJoin, signer delivery.Signer, repo string) (string, capabilities.ReferrersMode, error) {
	if err := rec.Check(); err != nil {
		return "", "", err
	}
	ctx, cancel := delivery.WithRegistryTimeout(ctx)
	defer cancel()
	r, err := openTargets(repo)
	if err != nil {
		return "", "", err
	}
	if rec.Decision == delivery.JoinApprove {
		if err := checkApprovable(ctx, r, rec); err != nil {
			return "", "", err
		}
	}
	signed, err := delivery.SignClusterJoin(ctx, signer, delivery.NewClusterJoinStatement(rec))
	if err != nil {
		return "", "", err
	}
	return deliveryrecord.PushClusterJoin(ctx, r, signed)
}

// checkApprovable reads the snapshot rec approves again and refuses unless
// its own key, the one rec names, signed it.
func checkApprovable(ctx context.Context, r *remote.Repository, rec delivery.ClusterJoin) error {
	bundle, _, err := deliveryrecord.FetchTargetSnapshot(ctx, r, delivery.TargetSnapshotTagPrefix+rec.Cluster)
	if err != nil {
		return fmt.Errorf("reading the snapshot of %s again: %w", rec.Cluster, err)
	}
	st, _, err := delivery.OpenTargetSnapshot(bundle, nil, signing.OpenKey)
	switch {
	case err != nil:
		return fmt.Errorf("the snapshot of %s: %w", rec.Cluster, err)
	case st.Predicate.Cluster != rec.Cluster:
		return fmt.Errorf("the snapshot tagged for %s names cluster %s", rec.Cluster, st.Predicate.Cluster)
	case st.Predicate.Join == nil:
		return fmt.Errorf("ClusterKeyMismatch: the snapshot of %s now carries no join block; you checked %s", rec.Cluster, shortKey(rec.KeyID))
	case st.Predicate.Join.KeyID != rec.KeyID:
		return fmt.Errorf("ClusterKeyMismatch: the snapshot of %s is now signed by %s; you checked %s", rec.Cluster, shortKey(st.Predicate.Join.KeyID), shortKey(rec.KeyID))
	case !deliveryrecord.SelfSigned(bundle, rec.Cluster, *st.Predicate.Join, signing.OpenKey):
		return fmt.Errorf("the snapshot of %s is not signed by the key it names, so it cannot be approved", rec.Cluster)
	}
	return nil
}

// shortKey is a key id as messages show it: sha256: and its first 12 hex.
func shortKey(id string) string { return digest.Short(digest.Prefix + id) }

// ClassPolicy is the hub's published identity policy, its approver signers
// (delivery.identities.signers) among it, read as a join read reads it.
func (d *Delivery) ClassPolicy(ctx context.Context) (delivery.ClassPolicy, error) {
	return d.classPolicy(ctx)
}

// AdvertisedTargets is the pacto-targets repository the operator's detection
// at ref advertises (installation.targets): k8s:<namespace>/<name> of its
// ConfigMap, read with dyn, or a file. It is "" when an available detection
// names no registry. A detection that is stale, unreadable or not the
// operator's is an error, and so is any advertisement while PACTO_REGISTRY_*
// credentials are set: they answer any host, and a detection a ConfigMap
// writer can forge must not choose where they are sent.
func AdvertisedTargets(ctx context.Context, dyn dynamic.Interface, ref string, now func() time.Time) (string, error) {
	return advertised(ctx, dyn, ref, now, func(i *detect.Installation) string { return i.Targets })
}

// AdvertisedRegistry is the installation registry the operator's detection
// at ref advertises (installation.registry), read as AdvertisedTargets
// reads it.
func AdvertisedRegistry(ctx context.Context, dyn dynamic.Interface, ref string, now func() time.Time) (string, error) {
	return advertised(ctx, dyn, ref, now, func(i *detect.Installation) string { return i.Registry })
}

// advertised is what pick reads of the installation the detection at ref
// advertises, under AdvertisedTargets' rules.
func advertised(ctx context.Context, dyn dynamic.Interface, ref string, now func() time.Time, pick func(*detect.Installation) string) (string, error) {
	res, why := readDetection(ctx, dyn, ref, now)
	switch {
	case why != "":
		return "", fmt.Errorf("the detection %s names no registry: %s", ref, why)
	case res.Installation == nil || pick(res.Installation) == "":
		return "", nil
	}
	at := pick(res.Installation)
	if env := oci.EnvCredentialOptions(); env.Token != "" || (env.Username != "" && env.Password != "") {
		return "", fmt.Errorf("the detection %s advertises %s, not contacted: PACTO_REGISTRY_* credentials answer any host; pass --registry %s",
			ref, at, at)
	}
	return at, nil
}

// AdvertisedMember reports whether the operator's detection at ref
// advertises that its cluster is a member of a hub, read as
// AdvertisedTargets reads it; false when the detection cannot be read.
func AdvertisedMember(ctx context.Context, dyn dynamic.Interface, ref string, now func() time.Time) bool {
	res, why := readDetection(ctx, dyn, ref, now)
	return why == "" && res.Installation != nil && res.Installation.Member
}

// AdvertisedChartVersion is the chart version the operator's detection at
// ref advertises (installation.chartVersion), read as AdvertisedTargets
// reads it; "" when it names none.
func AdvertisedChartVersion(ctx context.Context, dyn dynamic.Interface, ref string, now func() time.Time) (string, error) {
	res, why := readDetection(ctx, dyn, ref, now)
	switch {
	case why != "":
		return "", fmt.Errorf("the detection %s names no chart version: %s", ref, why)
	case res.Installation == nil:
		return "", nil
	}
	return res.Installation.ChartVersion, nil
}

// readDetection reads the operator's detection at ref (k8s:<namespace>/<name>
// with dyn, or a file); why says why it is not available.
func readDetection(ctx context.Context, dyn dynamic.Interface, ref string, now func() time.Time) (detect.Result, string) {
	src := fleetsrc.NewDetectionFileSource("detection", ref, now)
	if rest, ok := strings.CutPrefix(ref, "k8s:"); ok {
		ns, name, _ := strings.Cut(rest, "/")
		src = fleetsrc.NewDetectionK8sSource("detection", dyn, ns, name, now)
	}
	res, st := src.Read(ctx)
	if st.Status == fleet.SourceAvailable {
		return res, ""
	}
	if st.Error != nil {
		return res, st.Error.Message
	}
	return res, string(st.Status)
}

// PlanMembers reads, for each promote, the members of the hub joins
// resolves to, as the fleet reads them: the join list and each approved
// member's snapshot through the shared snapshot cache, verified only under
// its approved key scoped to its UID. The hub's own Pactos sit in the hub's
// cluster. nil joins gives nil: no members.
func (s *Service) PlanMembers(joins *JoinOptions) func(ctx context.Context, environment string, known map[string]bool) delivery.Members {
	if joins == nil {
		return nil
	}
	return func(ctx context.Context, environment string, known map[string]bool) delivery.Members {
		if joins.Resolve != nil {
			if r, err := joins.Resolve(ctx); err == nil && r.Member {
				return delivery.MemberOnlyUnread() // as the member's promoter plans
			}
		}
		list := s.ClusterJoins(ctx, membersOnly(*joins))
		trust := delivery.JoinTrust(list.Clusters)
		r := &snapshotReader{cache: &s.snapshots, now: s.env().now()}
		repo, _ := openTargets(list.Repository) // read only for an approved member: the list was read
		read := func(uid string) (delivery.TargetSnapshot, error) {
			return r.member(ctx, repo, list.Repository, trust, uid)
		}
		var home *fleet.Cluster
		if list.Hub.UID != "" {
			home = &fleet.Cluster{ID: list.Hub.UID, Name: list.Hub.Name}
		}
		return delivery.MembersOf(ctx, list, read, environment, known, r.now, home)
	}
}

// errMemberPeers is why a client plan on a member cluster reads its peers'
// Stages unknown.
var errMemberPeers = errors.New("this cluster is a member of a hub: its promoter reads the Stages of the hub's other members, so plan the waves on the hub")

// PlanPeerStages reads, for pacto.waves, the Stages of a service in an
// environment that the approved members of the hub joins resolves to
// record, through the promoter's own reader (deliveryrecord.PeerStages), so
// a client plans the same wave the hub's promoter does. A join list read
// only partly is an error, so a member it did not see never reads absent.
// nil joins gives nil: no peers.
// ponytail: on a member cluster the promoter verifies the hub's member list
// under its own approvers (Peers in the operator); a client cannot review
// those, so it reads the peers unknown and the waves hold for a person.
func (s *Service) PlanPeerStages(joins *JoinOptions) func(ctx context.Context, svc delivery.ServiceRef, environment string) ([]delivery.StageObject, error) {
	if joins == nil {
		return nil
	}
	return func(ctx context.Context, svc delivery.ServiceRef, environment string) ([]delivery.StageObject, error) {
		if joins.Resolve != nil {
			if r, err := joins.Resolve(ctx); err == nil && r.Member {
				return nil, errMemberPeers
			}
		}
		list := s.ClusterJoins(ctx, membersOnly(*joins))
		if list.Completeness != fleet.CompletenessComplete {
			why := make([]string, 0, len(list.Limitations))
			for _, l := range list.Limitations {
				why = append(why, l.Message)
			}
			return nil, errors.New("the members were read only partly: " + strings.Join(why, "; "))
		}
		var approved []delivery.ClusterJoinState
		for _, m := range list.Clusters {
			if m.State == delivery.JoinApproved {
				approved = append(approved, m)
			}
		}
		return deliveryrecord.PeerStages(ctx, approved, list.Hub.UID, svc, environment, openTargets, signing.OpenKey)
	}
}

// member reads the snapshot of member uid from repo (at path), verified
// under trust, the approved keys, each covering only its own member's
// stream. ClusterJoins read it a moment before; a tag that moved since is
// an error, so the member's consumers read unknown.
func (r *snapshotReader) member(ctx context.Context, repo *remote.Repository, path string, trust *delivery.TrustConfig, uid string) (delivery.TargetSnapshot, error) {
	b, _, err := r.fetch(ctx, repo, path, delivery.TargetSnapshotTagPrefix+uid)
	if err != nil {
		return delivery.TargetSnapshot{}, err
	}
	return deliveryrecord.OpenMember(b, trust, signing.OpenKey, uid)
}
