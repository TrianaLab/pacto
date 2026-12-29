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
	Certificates []string         `json:"certificates" nullable:"false" doc:"The configurations that are certificates (their values set both a host and an issuer), by name (R15-fields)"`
	Routes       []prereq.Route   `json:"routes" nullable:"false" doc:"Each route through a shared gateway: its address in each environment, whether it answers there and its one combined status (R15-fields)"`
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
	found := append([]prereq.Finding{}, prereq.Of(rev.Contract, rev.BundleFS(), in)...)
	return &PrerequisitesView{Service: s.Name, Revision: rev.Digest, Environments: append([]string{}, envs...),
		Findings: found, Certificates: prereq.CertificatesOf(rev.Contract), Routes: prereq.RoutesOf(rev.Contract, rev.BundleFS(), in, found)}, nil
}

// TargetEnvironments is where a target reports the service named service
// running, sorted, the read Prerequisites takes a gateway's Running from;
// nil when the view holds no such service.
func (q *Query) TargetEnvironments(service string) []string {
	s, err := q.resolveService(service)
	if err != nil {
		return nil
	}
	return append([]string{}, q.targetEnvironments(s)...)
}

// GatewayFitView is what is read of a shared gateway (pkg/prereq GatewayOf:
// Read, Certs and Domains) and, for a service, whether the gateway is
// offered to it: Why says why not, "" when it is (pkg/prereq SharedFit);
// Addresses and Address are where the service would answer through it
// (pkg/prereq AddressesOf).
type GatewayFitView struct {
	Gateway   string            `json:"gateway"`
	Read      bool              `json:"read" doc:"Pacto read the gateway's newest revision, so certs and domains say what it has; false: both are unknown, never none"`
	Certs     []string          `json:"certs,omitempty" doc:"With read: the hosts its certificates cover (a configuration that sets both a host and an issuer)"`
	Domains   map[string]string `json:"domains,omitempty" doc:"With read: its base domain in each environment asked, the part under *. of a wildcard host it serves there; empty where it serves none (R15-fields)"`
	Why       string            `json:"why"`
	Addresses []prereq.Address  `json:"addresses" nullable:"false" doc:"Where the service would answer through the gateway in each environment, by the host rule under its base domain there; empty hosts while its base domains are unread (R15-fields)"`
	Address   string            `json:"address,omitempty" doc:"The service's address through the gateway when its host is set once in the contract: under the first environment's base domain"`
}

// GatewayFit answers what is read of the shared gateway in envs and, with a
// service, whether it is offered to the service named service that runs in envs, the gateway read from its newest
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
	v := &GatewayFitView{Gateway: gateway, Addresses: []prereq.Address{}}
	if g != nil {
		v.Read, v.Certs, v.Domains = true, g.Certs, g.Domains
	}
	if service != "" {
		v.Why = prereq.SharedFit(service, envs, g)
		v.Addresses, v.Address = prereq.AddressesOf(service, envs, v.Domains)
	}
	return v
}
