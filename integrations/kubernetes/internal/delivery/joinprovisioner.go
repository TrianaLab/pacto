/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/tick"
)

// joinProvisionInterval is how often the JoinProvisioner looks.
const joinProvisionInterval = 30 * time.Second

// JoinProvisioner joins the cluster an environment offering produced as a
// member of this hub, with no person, and removes it once its environment
// is retired. It runs in the recorder, the only holder of the signing key:
// a join record it signs names provision:<operation> and the environment,
// and a hub counts it only while the adapter's signed report binds the
// member's key (delivery.ProducedClusterWhy). It defines no
// NeedLeaderElection, so the manager runs it on the elected recorder only
// and one recorder signs.
type JoinProvisioner struct {
	Client client.Reader
	// ClusterID is this hub's UID; Repository its pacto-targets repository.
	ClusterID, Repository string
	Registry              ocireferrer.Options
	Signer                delivery.Signer
	// Verify verifies the recorder's own records (RecorderTrust); Policy
	// holds the approver signers a person's join record verifies under.
	Verify delivery.Verifier
	Policy delivery.ClassPolicy
	// Provisioned reads the adapter's provisioning reports.
	Provisioned func(ctx context.Context) ([]fleet.RawProvisioning, string)
	Now         func() time.Time
	Log         logr.Logger
	records     deliveryrecord.Reader
}

// Start runs a pass every joinProvisionInterval until ctx ends.
func (j *JoinProvisioner) Start(ctx context.Context) error {
	pass := func(ctx context.Context) {
		if err := j.Pass(ctx); err != nil {
			j.Log.Error(err, "automatic joins not written; retrying on the next tick")
		}
	}
	pass(ctx)
	tick.Every(ctx, joinProvisionInterval, nil, nil, pass)
	return nil
}

// joined is a member the recorder joined for an environment: its uid, the
// key its approval names, and whether it removed it since.
type joined struct {
	uid, keyID, publicKey string
	removed               bool
}

// Pass looks at the newest concluded operation of each environment: a
// create or update whose newest report is Ready joins the cluster the
// report names, once no person or recorder record decides it, and says why
// it waits while no such report is there; a delete
// whose report is gone or Deleting removes each member the recorder joined
// for that environment.
func (j *JoinProvisioner) Pass(ctx context.Context) error {
	list := &dv1.OperationList{}
	if err := j.Client.List(ctx, list, client.HasLabels{delivery.EnvironmentOperationLabel}); err != nil {
		return err
	}
	last := newestConcluded(list.Items)
	if len(last) == 0 {
		return nil
	}
	reports, why := j.Provisioned(ctx)
	if why != "" {
		j.Log.Info("automatic joins wait: the provisioning reports were not read", "why", why)
		return nil
	}
	repo, err := ocireferrer.Open(j.Repository, j.Registry)
	if err != nil {
		return err
	}
	byEnv, decided, err := j.scan(ctx, repo)
	if err != nil {
		return err
	}
	for _, env := range slices.Sorted(maps.Keys(last)) {
		op := last[env]
		rep := delivery.NewestEnvironmentReport(reports, env)
		switch {
		case op.Status.Environment.Action == delivery.ProvisionDelete:
			if rep == nil || rep.Phase == string(evidence.PhaseDeleting) {
				err = cmp.Or(err, j.remove(ctx, repo, op, byEnv[env]))
			}
		case rep == nil || rep.Phase != string(evidence.PhaseReady) || rep.Cluster == nil:
			j.Log.Info("automatic join waits for a Ready report that names the produced cluster", "environment", env,
				"why", delivery.ProducedClusterWhy(reports, env, "", ""))
		case !decided[rep.Cluster.UID]:
			err = cmp.Or(err, j.join(ctx, repo, op, reports, rep.Cluster.UID))
		}
	}
	return err
}

// newestConcluded is the newest succeeded operation of each environment
// that handed off a declaration, by seq.
func newestConcluded(ops []dv1.Operation) map[string]dv1.Operation {
	out := map[string]dv1.Operation{}
	for _, o := range ops {
		env := o.Spec.Environment
		if env == "" || o.Status.Outcome != delivery.Succeeded || o.Status.Environment == nil {
			continue
		}
		if prev, ok := out[env]; !ok || o.Status.Seq > prev.Status.Seq {
			out[env] = o
		}
	}
	return out
}

// scan reads the join records of every cluster that publishes to repo:
// the members the recorder joined, by environment, and the clusters a
// verified record of this hub (the recorder's or a person's) decides.
// ponytail: every member's join stream is listed each pass; keep what was
// read if a hub ever holds more members than a pass reads in time.
func (j *JoinProvisioner) scan(ctx context.Context, repo *remote.Repository) (map[string][]joined, map[string]bool, error) {
	tags, _, err := deliveryrecord.ListClusterTags(ctx, repo)
	if err != nil {
		return nil, nil, err
	}
	byEnv, decided := map[string][]joined{}, map[string]bool{}
	for _, t := range tags {
		uid := strings.TrimPrefix(t, delivery.TargetSnapshotTagPrefix)
		if uid == j.ClusterID {
			continue
		}
		fetched, _, _, err := j.records.ListClusterJoins(ctx, repo, uid)
		if err != nil {
			return nil, nil, err
		}
		own := map[string]*joined{}
		for _, f := range fetched {
			rec, mine, ok := j.open(f.Bundle)
			if !ok || rec.Hub != j.ClusterID || rec.Cluster != uid {
				continue
			}
			decided[uid] = true
			if !mine {
				continue
			}
			e := rec.Provision.Environment
			if own[e] == nil {
				own[e] = &joined{uid: uid}
			}
			if rec.Decision == delivery.JoinRemove {
				own[e].removed = true
			} else {
				own[e].keyID, own[e].publicKey = rec.KeyID, rec.PublicKey
			}
		}
		for e, m := range own {
			byEnv[e] = append(byEnv[e], *m)
		}
	}
	return byEnv, decided, nil
}

// open verifies bundle, a join record, as the recorder's own provision
// record or a person's: the record, whether the recorder signed it, and
// whether either verified.
func (j *JoinProvisioner) open(bundle []byte) (delivery.ClusterJoin, bool, bool) {
	if st, err := delivery.OpenClusterJoin(bundle, func([]byte) error { return nil }); err == nil && st.Predicate.Provision != nil {
		env := st.Predicate.Provision.Environment
		st, err = delivery.OpenClusterJoin(bundle, func(b []byte) error { return j.Verify(delivery.EnvironmentStream(j.ClusterID, env), 0, b) })
		return st.Predicate, true, err == nil
	}
	var rec delivery.ClusterJoin
	_, _, _, why := signing.VerifyPersonRecord(j.Policy, "join record", func(verify func([]byte) error) (string, error) {
		st, err := delivery.OpenClusterJoin(bundle, verify)
		rec = st.Predicate
		return rec.Approver, err
	})
	return rec, false, why == ""
}

// join approves cluster uid for op's environment once its snapshot is
// signed by its own key and that key is the one the newest report binds.
func (j *JoinProvisioner) join(ctx context.Context, repo *remote.Repository, op dv1.Operation, reports []fleet.RawProvisioning, uid string) error {
	b, _, err := deliveryrecord.FetchTargetSnapshot(ctx, repo, delivery.TargetSnapshotTagPrefix+uid)
	if err != nil {
		j.Log.Info("automatic join waits for the snapshot of the produced cluster", "environment", op.Spec.Environment, "cluster", uid, "why", err.Error())
		return nil
	}
	st, _, err := delivery.OpenTargetSnapshot(b, nil, signing.OpenKey)
	snap := st.Predicate
	switch {
	case err != nil || snap.Cluster != uid || snap.Join == nil || !deliveryrecord.SelfSigned(b, uid, *snap.Join, signing.OpenKey):
		j.Log.Info("automatic join refused: the snapshot is not signed by the key it names", "environment", op.Spec.Environment, "cluster", uid)
		return nil
	case delivery.ProducedClusterWhy(reports, op.Spec.Environment, uid, snap.Join.KeyID) != "":
		j.Log.Info("automatic join refused: the snapshot's key is not the one the report binds", "environment", op.Spec.Environment, "cluster", uid)
		return nil
	}
	return j.push(ctx, repo, op, delivery.ClusterJoin{Cluster: uid, KeyID: snap.Join.KeyID, PublicKey: snap.Join.PublicKey,
		Decision: delivery.JoinApprove, Name: op.Spec.Environment})
}

// remove removes each member in members the recorder joined and has not
// removed yet.
func (j *JoinProvisioner) remove(ctx context.Context, repo *remote.Repository, op dv1.Operation, members []joined) error {
	var err error
	for _, m := range members {
		if !m.removed && m.keyID != "" {
			err = cmp.Or(err, j.push(ctx, repo, op, delivery.ClusterJoin{Cluster: m.uid, KeyID: m.keyID, PublicKey: m.publicKey, Decision: delivery.JoinRemove}))
		}
	}
	return err
}

// push signs rec, completed with this hub, op's provision and now, and
// pushes it on the member's join stream.
func (j *JoinProvisioner) push(ctx context.Context, repo *remote.Repository, op dv1.Operation, rec delivery.ClusterJoin) error {
	name := op.Namespace + "/" + op.Name
	rec.Hub, rec.Approver, rec.At = j.ClusterID, delivery.ProvisionApprover+name, j.Now().UTC().Format(time.RFC3339)
	rec.Provision = &delivery.JoinProvision{Environment: op.Spec.Environment, Offering: op.Status.Environment.Offering,
		OfferingDigest: op.Status.Environment.OfferingDigest, Operation: name}
	if op.Status.Record != nil {
		rec.Provision.Record = op.Status.Record.Digest
	}
	signed, err := delivery.SignClusterJoin(ctx, j.Signer, delivery.NewClusterJoinStatement(rec))
	if err != nil {
		return err
	}
	if _, _, err := deliveryrecord.PushClusterJoin(ctx, repo, signed); err != nil {
		return err
	}
	j.Log.Info("automatic join written", "decision", rec.Decision, "environment", op.Spec.Environment, "cluster", rec.Cluster)
	return nil
}
