package deliveryrecord

import (
	"cmp"
	"context"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
)

// The index annotations an outside-plan record adds to the shared ones, so
// the Audit log says where a change was made.
const (
	AnnEnvironment = ociindex.AnnEnvironment
	AnnCluster     = ociindex.AnnCluster
)

// OutsidePlanAnnotations are the registry index's annotations of the
// outside-plan record p: its action (delivery.OutsidePlan.Action), who
// wrote, what and when, and where. Unsigned conveniences: the signed
// statement stays the truth. A value p does not carry is left out.
func OutsidePlanAnnotations(p delivery.OutsidePlan) map[string]string {
	// its object is a cluster object, which no team of the fleet owns
	return ociindex.Record(ociindex.NoOwner, map[string]string{ociindex.AnnAction: p.Action(), ociindex.AnnActor: p.Actor(), ociindex.AnnObject: p.Object(),
		AnnAt: p.At, AnnEnvironment: p.Environment, AnnCluster: cmp.Or(p.ClusterName, p.Cluster)})
}

// PushOutsidePlan writes bundle, the signed record p
// (delivery.SignOutsidePlan), on its cluster's outside-plan stream in repo,
// the pacto-targets repository, in mode, and returns where it is. The
// stream must be anchored (EnsureAnchor).
func PushOutsidePlan(ctx context.Context, repo *remote.Repository, mode capabilities.ReferrersMode, bundle []byte, p delivery.OutsidePlan) (string, error) {
	return Push(ctx, repo, delivery.OutsidePlanStream(p.Cluster), mode, delivery.PredicateOutsidePlan, bundle, OutsidePlanAnnotations(p))
}
