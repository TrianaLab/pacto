package delivery

import (
	"context"
	"slices"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/types"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// gatePlatformMap names the Unknown gate a promote holds on when the
// platform map, or the ladder it gives the service, cannot be read.
const gatePlatformMap = "pacto.platform-map"

// declaredGates are the gate blocks the ladder step into stage lists, on
// the ladder the platform map gives the service c describes, each read
// from its newest declaration in <registry>/pacto-gates verified under the
// approver signers like the map itself; nil with no map or a step listing
// none. What cannot be read stays an Unknown gate, never a missing one.
func (r *EnvironmentReconciler) declaredGates(ctx context.Context, stage *dv1.Stage, c *contract.Contract) []delivery.DeclaredGate {
	if r == nil {
		return nil
	}
	pm, unread := r.platformReader().readPlatform(ctx)
	switch {
	case unread != "":
		return []delivery.DeclaredGate{{Name: gatePlatformMap, Unread: unread}}
	case pm == nil:
		return nil
	case c == nil:
		return []delivery.DeclaredGate{{Name: gatePlatformMap, Unread: "the contract cannot be read, so the ladder it follows is unknown"}}
	}
	l, _ := pm.LadderOf(block.LadderSubjectOf(c.Service))
	i := slices.Index(l.Path, stage.Spec.Environment)
	if i <= 0 {
		return nil
	}
	var out []delivery.DeclaredGate
	for _, name := range l.Gates[l.Path[i-1]+">"+l.Path[i]] {
		out = append(out, r.gateBlock(ctx, name))
	}
	return out
}

// gateBlock reads the gate block name, verified under the approver
// signers: published by a person, with a type.
func (r *EnvironmentReconciler) gateBlock(ctx context.Context, name string) delivery.DeclaredGate {
	g := delivery.DeclaredGate{Name: name}
	if r.Gate == nil {
		g.Unread = "the gate block " + name + " is not read: no registry is configured"
		return g
	}
	bundle, ref, err := r.Gate(ctx, name)
	g.Ref = ref
	var d delivery.SettingsDeclaration
	if err == nil && ref != "" {
		d, err = settings.Verified(bundle, string(block.KindPolicy), r.Policy)
	}
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &g.Values)
	}
	switch {
	case err != nil:
		g.Unread = "the gate block " + name + " does not verify: " + err.Error()
	case ref == "" || len(g.Values) == 0:
		g.Unread = "the ladder step lists the gate block " + name + ", and none is published"
	case d.Agent:
		g.Unread = "the gate block " + ref + " was published by an agent, and only a person changes it"
	default:
		if why := r.kept.older(ctx, r.loadTags, "gate/"+name, d.Tag); why != "" {
			g.Unread = "the gate block " + ref + " is not used: " + why
		}
	}
	g.Unread = r.kept.gate(name, ref, g.Unread)
	return g
}

// declaredGates are the gate blocks a promote into stage plans, with a
// runtime gate judged by pacto.runtime on the Stage the version comes from.
func (r *OperationReconciler) declaredGates(ctx context.Context, stage *dv1.Stage, to delivery.Revision) []delivery.DeclaredGate {
	var c *contract.Contract
	if to.Bundle != nil {
		c = to.Bundle.Contract
	}
	gates := r.Environments.declaredGates(ctx, stage, c)
	for i, g := range gates {
		if t, _ := g.Values["type"].(string); t == "runtime" && g.Unread == "" {
			gates[i].Judged = r.upstreamRuntime(ctx, stage, to.Digest)
		}
	}
	return gates
}

// upstreamRuntime is pacto.runtime on the Stage in this cluster stage
// takes its candidates from, nil when there is none or it cannot be read.
func (r *OperationReconciler) upstreamRuntime(ctx context.Context, stage *dv1.Stage, digest string) *delivery.Verdict {
	up := stage.Spec.Candidates.UpstreamStage
	if up == nil {
		return nil
	}
	upstream := &dv1.Stage{}
	ns := up.Namespace
	if ns == "" {
		ns = stage.Namespace
	}
	if err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: up.Name}, upstream); err != nil {
		return nil
	}
	check, msg := r.Cluster.contractCheck(ctx, upstream, digest)
	if msg != "" {
		return nil
	}
	v := delivery.RuntimeVerdict(check)
	return &v
}
