package fleet

import "github.com/trianalab/pacto/v5/pkg/prereq"

// PrerequisitesQuery names a published revision of a service (Revision, a
// digest; "" for its newest) and where it runs or will run (Environments;
// none for every environment a target reports it in). Delivered says it
// already runs there, so the words say what fails now. Stages reads the
// environments a gateway's Stages deliver it to; nil reads none.
type PrerequisitesQuery struct {
	Service      string
	Revision     string
	Environments []string
	Delivered    bool
	Stages       func(service string) []string
}

// PrerequisitesView is what a published revision's blocks need that Pacto
// does not make, by the one rule the plan of a service change answers too
// (pkg/prereq), in the environments it was judged in.
type PrerequisitesView struct {
	Service      string           `json:"service"`
	Revision     string           `json:"revision"`
	Environments []string         `json:"environments"`
	Findings     []prereq.Finding `json:"findings"`
}

// Prerequisites answers pq: the revision's prerequisites, each gateway a
// route names read from its newest revision in the view, with where its
// targets run it and where its Stages deliver it. A gateway the view does
// not hold is not read, so nothing is said about it.
func (q *Query) Prerequisites(pq PrerequisitesQuery) (*PrerequisitesView, error) {
	s, err := q.resolveService(pq.Service)
	if err != nil {
		return nil, err
	}
	// a revision whose contract parsed is read, valid or not: its blocks need what they need either way
	rev := NewestRevision(q.snap, s, func(r *ContractRevision) bool {
		return r.Contract != nil && (pq.Revision == "" || r.Digest == pq.Revision)
	})
	if rev == nil {
		return nil, &NotFoundError{Kind: "revision", ID: pq.Service + "@" + pq.Revision}
	}
	envs := pq.Environments
	if len(envs) == 0 {
		envs = q.targetEnvironments(s)
	}
	gws := map[string]*prereq.Gateway{}
	for _, c := range rev.Contract.Configurations {
		name, _ := c.Values["gateway"].(string)
		if name == "" {
			continue
		}
		gs, err := q.resolveService(name)
		gr := NewestRevision(q.snap, gs, func(r *ContractRevision) bool { return r.Contract != nil })
		if err != nil || gr == nil {
			continue
		}
		g := prereq.GatewayOf(gr.Contract, gr.BundleFS(), envs)
		g.Running = append([]string{}, q.targetEnvironments(gs)...)
		if pq.Stages != nil {
			g.Delivered = pq.Stages(gs.Name)
		}
		gws[name] = g
	}
	in := prereq.Input{Service: s.Name, Owner: rev.Contract.Service.Owner.Team, Environments: envs, Delivered: pq.Delivered, Gateways: gws}
	return &PrerequisitesView{Service: s.Name, Revision: rev.Digest, Environments: append([]string{}, envs...),
		Findings: append([]prereq.Finding{}, prereq.Of(rev.Contract, rev.BundleFS(), in)...)}, nil
}

// GatewayFitView is whether the shared gateway is offered to a service: Why
// says why not, "" when it is (pkg/prereq SharedFit).
type GatewayFitView struct {
	Gateway string `json:"gateway"`
	Why     string `json:"why"`
}

// GatewayFit answers whether the shared gateway is offered to the service
// named service that runs in envs, the gateway read from its newest
// revision in the view with where its Stages deliver it (stages; nil reads
// none). A gateway the view does not hold is unread: not offered yet.
func (q *Query) GatewayFit(service, gateway string, envs []string, stages func(string) []string) *GatewayFitView {
	var g *prereq.Gateway
	if gs, err := q.resolveService(gateway); err == nil {
		if gr := NewestRevision(q.snap, gs, func(r *ContractRevision) bool { return r.Contract != nil }); gr != nil {
			g = prereq.GatewayOf(gr.Contract, gr.BundleFS(), envs)
			if stages != nil {
				g.Delivered = stages(gs.Name)
			}
		}
	}
	return &GatewayFitView{Gateway: gateway, Why: prereq.SharedFit(service, envs, g)}
}
