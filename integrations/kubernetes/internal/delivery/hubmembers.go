/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"oras.land/oras-go/v2/registry/remote"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/tick"
)

// peerListTTL is how long the promoter reuses a join list and the members
// it read: one list per period.
// ponytail: one list per 30 s; watch the anchor tags if promotes need fresher.
const peerListTTL = 30 * time.Second

// PeerOptions say how the promoter reads the clusters that joined its
// cluster, the hub.
type PeerOptions struct {
	// Repository is the <registry>/pacto-targets repository members publish
	// to. Empty reads none: the promoter projects onto its own Pactos.
	Repository string
	// ClusterID is this cluster's UID, the hub every counted record names.
	ClusterID string
	// Member says this cluster is a member of a hub (--member): it reads no
	// joins and counts other clusters as unread.
	Member bool
	// Policy holds the approver signers join records verify under.
	Policy delivery.ClassPolicy
	// PinSigner is this cluster's recorder key (the chart's pin-signer.yaml),
	// the key an automatic join of a produced cluster verifies under
	// (delivery.AutomaticJoinTrust). Empty counts no automatic join.
	PinSigner []byte
	// RequirePostQuantum is the record trust's rule (--record-trust-config):
	// an automatic join verified under PinSigner keeps it, so a classical
	// recorder key counts no join where the rule lists record.
	RequirePostQuantum []string
	// Client asks the SubjectAccessReviews.
	Client client.Client
	// Registry reaches the repository.
	Registry ocireferrer.Options
	Now      func() time.Time
}

// PeerMembers is what a promote planned in environment reads beyond the
// promoter's own Pactos (Cluster.Members), computed as every hub surface
// computes it: deliveryrecord.ReadJoins and delivery.MembersOf.
func PeerMembers(o PeerOptions) func(ctx context.Context, environment string, known map[string]bool) delivery.Members {
	return (&peerReader{o: o}).members
}

// peerReader reads the join list and the members of this hub, through one
// review function and one result cache.
type peerReader struct {
	o       PeerOptions
	records deliveryrecord.Reader

	mu    sync.Mutex
	list  delivery.ClusterJoinList
	repo  *remote.Repository
	until time.Time
	byEnv map[string]delivery.Members
	// vmu guards verdicts: ReadJoins reviews clusters at once.
	vmu      sync.Mutex
	verdicts map[string]peerVerdict
}

// members are the members a promote in environment reads: none without a
// repository, one unread cluster on a member, else MembersOf the join list,
// each approved member read under its approved key.
func (p *peerReader) members(ctx context.Context, environment string, known map[string]bool) delivery.Members {
	switch {
	case p.o.Member:
		return delivery.MemberOnlyUnread()
	case p.o.Repository == "":
		return delivery.Members{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	list, repo := p.joinsLocked(ctx)
	key := environment + "\x00" + strings.Join(slices.Sorted(maps.Keys(known)), "\x00")
	if m, ok := p.byEnv[key]; ok {
		return m
	}
	trust := delivery.JoinTrust(list.Clusters)
	read := func(uid string) (delivery.TargetSnapshot, error) {
		b, _, err := p.fetch(ctx, repo, delivery.TargetSnapshotTagPrefix+uid)
		if err != nil {
			return delivery.TargetSnapshot{}, err
		}
		return deliveryrecord.OpenMember(b, trust, signing.OpenKey, uid)
	}
	m := delivery.MembersOf(ctx, list, read, environment, known, p.o.Now(), &fleet.Cluster{ID: p.o.ClusterID})
	p.byEnv[key] = m
	return m
}

// joinsLocked is joins with p.mu held, and the repository it listed.
func (p *peerReader) joinsLocked(ctx context.Context) (delivery.ClusterJoinList, *remote.Repository) {
	now := p.o.Now()
	if now.Before(p.until) {
		return p.list, p.repo
	}
	ctx, cancel := context.WithTimeout(ctx, delivery.TargetSnapshotReadTimeout)
	defer cancel()
	why := ""
	if len(p.o.Policy.Signers) == 0 {
		why = "this hub accepts no signed approvals: set delivery.identities.signers on the hub's operator"
	}
	p.list, p.repo = deliveryrecord.ReadJoins(ctx, deliveryrecord.JoinRead{Repository: p.o.Repository, Hub: p.o.ClusterID,
		Policy: p.o.Policy, PolicyWhy: why, Records: &p.records, Authorize: p.review, Fetch: p.fetch,
		Forbidden: apierrors.IsForbidden, VerifyPerson: signing.VerifyPersonRecord, OpenKey: signing.OpenKey,
		Open:        func(path string) (*remote.Repository, error) { return ocireferrer.Open(path, p.o.Registry) },
		Provisioned: p.provisioned, Now: now})
	p.until, p.byEnv = now.Add(peerListTTL), map[string]delivery.Members{}
	return p.list, p.repo
}

// provisioned is the trust an automatic join of this hub verifies under:
// its own recorder key, scoped to its environment streams, under the record
// trust's requirePostQuantum rule.
func (p *peerReader) provisioned(context.Context) (*delivery.TrustConfig, string) {
	trust, why := delivery.AutomaticJoinTrust(p.o.PinSigner, p.o.ClusterID)
	if trust != nil {
		trust.RequirePostQuantum = p.o.RequirePostQuantum
	}
	return trust, why
}

// fetch reads the snapshot bundle at reference and the ref it resolved to.
func (p *peerReader) fetch(ctx context.Context, repo *remote.Repository, reference string) ([]byte, string, error) {
	b, desc, err := deliveryrecord.FetchTargetSnapshot(ctx, repo, reference)
	if err != nil {
		return nil, "", err
	}
	return b, p.o.Repository + "@" + desc.Digest.String(), nil
}

// review asks the apiserver whether user, with no groups (a certificate
// names none), may approve clusterjoins named uid. A review the authorizers
// could not evaluate is an error, never a refusal or a grant. An answer is
// remembered for a minute; an error never is.
func (p *peerReader) review(ctx context.Context, user, uid string) (bool, error) {
	key, now := user+"\x00"+uid, p.o.Now()
	p.vmu.Lock()
	v, ok := p.verdicts[key]
	p.vmu.Unlock()
	if ok && now.Before(v.until) {
		return v.allowed, nil
	}
	res := clusterJoinResource
	res.Name = uid
	allowed, err := reviewUser(ctx, p.o.Client, user, res)
	if err != nil {
		return false, err
	}
	p.vmu.Lock()
	defer p.vmu.Unlock()
	// ponytail: cleared whole when full; an LRU if a hub ever reviews more.
	if p.verdicts == nil || len(p.verdicts) >= maxPeerCache {
		p.verdicts = map[string]peerVerdict{}
	}
	p.verdicts[key] = peerVerdict{allowed: allowed, until: now.Add(peerVerdictTTL)}
	return allowed, nil
}

// MemberHandoff keeps, on a hub, the recorder keys of the members it
// approved, each scoped to its own hand-off stream of the hub
// (delivery.MemberHandoffKeys), in the recorder's ConfigMap Namespace/Name
// (PublishMemberHandoff), read again every peerListTTL: the operator copies
// them to the provider adapter, which verifies a member's control-plane
// changes with them and nothing else. Start makes it a manager.Runnable.
type MemberHandoff struct {
	// Peers say how the joins are read, as PeerMembers reads them.
	Peers PeerOptions
	// Client reads and updates the ConfigMap, live.
	Client          client.Client
	Namespace, Name string
	// RequirePostQuantum is the record trust's rule (--record-trust-config),
	// written with the keys.
	RequirePostQuantum []string
	// Placement reads the verified placement policy
	// (Publishers.VerifiedPlacement), written with the keys so the adapter
	// creates a member's hand-off only where it places it; nil writes none.
	Placement func(context.Context) (*delivery.PlacementPolicy, string)

	reader peerReader
}

// Start publishes every peerListTTL until ctx ends; a failed publish is
// logged and retried on the next one.
func (m *MemberHandoff) Start(ctx context.Context) error {
	publish := func(ctx context.Context) {
		if err := m.publish(ctx); err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "publishing the members' hand-off keys failed; retrying", "configmap", m.Namespace+"/"+m.Name)
		}
	}
	publish(ctx)
	tick.Every(ctx, peerListTTL, nil, nil, publish)
	return nil
}

// publish writes the verified placement policy and the approved members'
// keys; neither failure holds back the other.
func (m *MemberHandoff) publish(ctx context.Context) error {
	return errors.Join(m.publishPlacement(ctx), m.publishKeys(ctx))
}

// publishPlacement writes the verified placement policy, or removes it when
// none is configured or none sits at its tag. A policy that cannot be read
// or verified leaves the published one as it is.
func (m *MemberHandoff) publishPlacement(ctx context.Context) error {
	var pol *delivery.PlacementPolicy
	if m.Placement != nil {
		var why string
		if pol, why = m.Placement(ctx); why != "" {
			return errors.New("the published hand-off placement stays as it is: " + why)
		}
	}
	return PublishMemberPlacement(ctx, m.Client, m.Namespace, m.Name, pol)
}

// publishKeys reads the joins once and writes the approved members' keys.
// A list read in part leaves the published keys as they are: an unread
// member is never taken for a removed one.
// ponytail: one unread member holds every other change too; merge per
// member if hubs with many members see that.
func (m *MemberHandoff) publishKeys(ctx context.Context) error {
	m.reader.o = m.Peers
	m.reader.mu.Lock()
	list, _ := m.reader.joinsLocked(ctx)
	m.reader.mu.Unlock()
	if list.Completeness != fleet.CompletenessComplete {
		return errors.New("the joins were read in part, so the published hand-off keys stay as they are")
	}
	return PublishMemberHandoff(ctx, m.Client, m.Namespace, m.Name, delivery.MemberHandoffKeys(m.Peers.ClusterID, list.Clusters), m.RequirePostQuantum)
}
