package fleet

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// The states of one box of a preview (see [PreviewBox.State]).
const (
	BoxReady        = "ready"
	BoxProvisioning = "provisioning"
	BoxFailed       = "failed"
	BoxUnknown      = "unknown"
)

// The kinds of a preview's box.
const (
	BoxService  = "service"
	BoxOffering = "offering"
)

// PreviewBox is one box of a preview as it runs in its environment: a
// service the preview runs, or an offering one of them consumes through a
// configuration.
type PreviewBox struct {
	Service       string `json:"service" doc:"The service the preview runs"`
	Configuration string `json:"configuration,omitempty" doc:"For an offering: the service's configuration that consumes it"`
	Kind          string `json:"kind" enum:"service,offering"`
	Version       string `json:"version,omitempty" doc:"For a service: the version the preview runs"`
	State         string `json:"state" enum:"ready,provisioning,failed,unknown" doc:"Observed: ready, provisioning or failed as the fleet reads it; unknown when it cannot tell"`
	Why           string `json:"why,omitempty" doc:"Why the box is not ready, in words"`
	URL           string `json:"url,omitempty" doc:"For a route: the address its declared host serves"`
	Namespace     string `json:"namespace,omitempty" doc:"For a service: the namespace a target that runs it reports, where its status and logs are read; empty while none does"`
}

// PreviewConnection is one connection between two boxes of a preview: a
// service and an offering it consumes, or a service and a service it
// depends on.
type PreviewConnection struct {
	From string `json:"from" doc:"The box the connection starts at: a service"`
	To   string `json:"to" doc:"The box it reaches: a service, or <service>/<configuration> for an offering"`
	OK   *bool  `json:"ok" nullable:"true" doc:"true when the fleet saw the connection work, false when it saw it fail, null when it cannot tell"`
	Why  string `json:"why,omitempty"`
}

// PreviewState is a preview's environment as it runs: who asked for it,
// when it ends, whether it is ready and the state of each box and each
// connection. Nothing in it is invented: a state the fleet cannot read is
// unknown.
type PreviewState struct {
	Environment string              `json:"environment" doc:"The preview's environment, preview-<id>"`
	Owner       string              `json:"owner" doc:"Who asked for the preview: the first signer of the revision that declares it, else its publisher label"`
	Team        string              `json:"team,omitempty" doc:"The team that owns the service that declares it (no team- prefix): the one team whose members update, extend or discard it; empty when the contract names no owner team"`
	From        string              `json:"from,omitempty" doc:"The environment the previewed services otherwise run in; empty when none is known"`
	Expires     string              `json:"expires,omitempty" doc:"When the promoter retires the environment, RFC 3339"`
	TTLLeft     int                 `json:"ttlLeft" doc:"Seconds until expires, 0 once it passed or when it is unknown"`
	Ready       bool                `json:"ready" doc:"The environment is ready for deliveries and every box is ready"`
	State       string              `json:"state" enum:"ready,failed,starting" doc:"The preview as one word: failed when a box failed, ready when it is ready, else starting"`
	Boxes       []PreviewBox        `json:"boxes" nullable:"false"`
	Connections []PreviewConnection `json:"connections" nullable:"false"`
	Refs        []string            `json:"refs" nullable:"false" doc:"The preview revisions that declare the environment, by reference pinned to their digest: what an extend or a discard names"`
	Unread      string              `json:"unread,omitempty" doc:"Why part of the answer is unknown: some sources are partial, stale or unavailable"`
}

// PreviewNotStartedCLI and PreviewNotStartedMCP are the next step of a
// preview environment the fleet does not hold (cold test r15 M20).
const (
	PreviewNotStartedCLI = "pacto block preview --plan plan-1.json starts it from the plans the preview answer carries"
	PreviewNotStartedMCP = "pacto_block_publish with preview answers the acceptCommand that starts it"
)

// IsPreviewEnvironment says env is a preview's temporary environment
// (preview-<id>). Audit r3 W07 (RC17): a preview is its own record, read
// through PreviewState with its own address, Secrets and end; it never
// registers as a Stage, a ladder step or a deployment of the service.
func IsPreviewEnvironment(env string) bool {
	return strings.HasPrefix(env, block.PreviewEnvironmentPrefix)
}

// withoutPreviewTargets is targets without those running in a preview's
// environment: a service's deployments list where it runs for real, so a
// preview never reads as an environment that runs a version nobody
// delivered.
func withoutPreviewTargets(targets []*TargetRecord) []*TargetRecord {
	return slices.DeleteFunc(slices.Clone(targets), func(t *TargetRecord) bool { return IsPreviewEnvironment(t.Environment) })
}

// PreviewState reads preview environment env at now: a NotFoundError when
// env is no preview environment or nothing declares it or runs there.
func (q *Query) PreviewState(env string, now time.Time) (*PreviewState, error) {
	if !IsPreviewEnvironment(env) {
		return nil, &NotFoundError{Kind: string(KindEnvironment), ID: env}
	}
	d, _, err := q.environmentData(env)
	if nf := (*NotFoundError)(nil); errors.As(err, &nf) {
		// a drafted preview has no environment yet (cold test r15 M20)
		nf.Why = "nothing runs there now: it has ended or was discarded, or an agent drafted it and it starts once a person publishes its drafts signed as them by running the acceptCommand its answer carries"
		nf.CLI, nf.MCP = PreviewNotStartedCLI, PreviewNotStartedMCP
		return nil, nf
	} // environmentData answers no other error
	meta := q.environmentMeta(d)
	// the environment is judged on its own evidence: a partial source
	// elsewhere in the fleet says so in unread, never holds a preview back
	judgeEnvironment(d, CompletenessComplete)
	x := q.environmentIndex()
	decls := x.decls[env]
	slices.SortFunc(decls, func(a, b envDeclaration) int { return cmp.Compare(a.rev.ServiceKey, b.rev.ServiceKey) })
	st := &PreviewState{Environment: env, Boxes: []PreviewBox{}, Connections: []PreviewConnection{}, Refs: []string{}}
	for _, dc := range decls {
		q.previewDeclaration(st, dc, x.targets[env], d.Provisioning)
	}
	st.Connections = append(st.Connections, q.previewCalls(env, decls)...)
	st.TTLLeft = previewTTL(st.Expires, now)
	st.Ready = d.Ready == EnvironmentReady && !slices.ContainsFunc(st.Boxes, func(b PreviewBox) bool { return b.State != BoxReady })
	st.State = previewWord(st)
	if meta.Completeness != CompletenessComplete {
		st.Unread = "some sources are partial, stale or unavailable, so a state Pacto cannot read reads unknown"
	}
	return st, nil
}

// previewWord is st as one word: failed when one of its boxes failed, ready
// when it is ready, else starting.
func previewWord(st *PreviewState) string {
	switch {
	case slices.ContainsFunc(st.Boxes, func(b PreviewBox) bool { return b.State == BoxFailed }):
		return BoxFailed
	case st.Ready:
		return BoxReady
	}
	return "starting"
}

// previewDeclaration adds the service dc declares the preview in to st,
// with each offering it consumes and the connection to it.
func (q *Query) previewDeclaration(st *PreviewState, dc envDeclaration, targets []*TargetRecord, env *ProvisioningStatus) {
	name := dc.rev.Service
	st.Owner = cmp.Or(st.Owner, requester(dc.rev))
	st.Team = cmp.Or(st.Team, serviceTeam(dc.rev))
	if r := previewRef(dc.rev); r != "" {
		st.Refs = append(st.Refs, r)
	}
	if dc.env.Expires != "" && (st.Expires == "" || dc.env.Expires < st.Expires) {
		st.Expires = dc.env.Expires
	}
	st.From = cmp.Or(st.From, q.previewFrom(dc))
	st.Boxes = append(st.Boxes, serviceBox(dc.rev, targets, env))
	for _, cfg := range dc.rev.Contract.Configurations {
		if cfg.Ref == "" {
			continue
		}
		p := q.configurationProvisioning(dc, cfg.Name)
		st.Boxes = append(st.Boxes, offeringBox(name, dc.env.Name, cfg, p))
		st.Connections = append(st.Connections, wiredConnection(name, cfg.Name, p))
	}
}

// previewRef is the reference an extend or a discard names revision rev
// by: its repository, tagged with its version and pinned to its digest
// (the kernel reads the preview from the tag and checks the digest), empty
// when Pacto read no reference.
func previewRef(rev *ContractRevision) string {
	ref := cmp.Or(rev.ResolvedRef, rev.RequestedRef)
	if ref == "" {
		return ""
	}
	if i := strings.Index(ref, "@"); i >= 0 {
		ref = ref[:i]
	}
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	if rev.Version != "" {
		ref += ":" + rev.Version
	}
	if rev.Digest != "" {
		ref += "@" + rev.Digest
	}
	return ref
}

// requester is who asked for revision rev: the first signer its signature
// verified, else its publisher label.
// serviceTeam is the team that owns the service rev declares, in its one
// form (contract.TeamName): the one team whose members update, extend or discard the
// temporary environments it declares; empty when the contract names none.
func serviceTeam(rev *ContractRevision) string {
	if rev.Contract == nil {
		return ""
	}
	return contract.TeamName(rev.Contract.Service.Owner.Team)
}

func requester(rev *ContractRevision) string {
	if p := rev.Provenance; p != nil && len(p.Signers) > 0 && p.Signers[0].Subject != "" {
		return p.Signers[0].Subject
	}
	return PublisherLabel(revisionSignature(rev))
}

// previewFrom is the environment the service of dc otherwise runs in: the
// first persistent environment its revision declares, else the first other
// environment a target of it runs in, empty for none.
// ponytail: first by declaration order, then by name; a preview of
// services from several environments names one.
func (q *Query) previewFrom(dc envDeclaration) string {
	for _, e := range dc.rev.Contract.Environments {
		if e.Lifetime != contract.EnvironmentTemporary {
			return e.Name
		}
	}
	var envs []string
	for _, t := range q.snap.Targets {
		if t.ServiceKey == dc.rev.ServiceKey && t.Environment != "" && t.Environment != dc.env.Name {
			envs = append(envs, t.Environment)
		}
	}
	if len(envs) == 0 {
		return ""
	}
	return slices.Min(envs)
}

// serviceBox is the box of the service rev, from the targets that run it in
// the environment, or from the environment's provisioning while none does.
func serviceBox(rev *ContractRevision, targets []*TargetRecord, env *ProvisioningStatus) PreviewBox {
	b := PreviewBox{Service: rev.Service, Kind: BoxService, Version: rev.Version, State: BoxUnknown, Why: "no target reports the service in the environment yet"}
	var mine []*TargetRecord
	for _, t := range targets {
		if t.ServiceKey == rev.ServiceKey {
			mine = append(mine, t)
		}
	}
	if len(mine) == 0 {
		if s, why := phaseBox(envPhase(env), "the environment is "+strings.ToLower(envPhase(env))); s == BoxFailed || s == BoxProvisioning {
			b.State, b.Why = s, why
		}
		return b
	}
	b.State, b.Why = BoxReady, ""
	for _, t := range mine {
		b.Namespace = cmp.Or(b.Namespace, t.Scope)
		s, why := targetBox(t, rev.Digest)
		if boxRank[s] > boxRank[b.State] {
			b.State, b.Why = s, why
		}
	}
	return b
}

// envPhase is the phase env reports, Unknown when there is none.
func envPhase(env *ProvisioningStatus) string {
	if env == nil {
		return StatusUnknown
	}
	return env.Phase
}

// boxRank orders box states, worst highest.
var boxRank = map[string]int{BoxReady: 0, BoxProvisioning: 1, BoxUnknown: 2, BoxFailed: 3}

// targetBox is the state of a box one target t speaks for, digest the
// revision the preview runs.
func targetBox(t *TargetRecord, digest string) (string, string) {
	switch {
	case t.Quarantined || t.Stale:
		return BoxUnknown, "the target's evidence is stale or its identity conflicts"
	case t.Compliance == StatusNonCompliant || t.Compliance == StatusInvalid:
		return BoxFailed, "the target does not conform to its contract"
	case t.Compliance != StatusCompliant && t.Compliance != StatusWarning:
		return BoxUnknown, "no source evaluated the target against its contract"
	case t.Digest != digest:
		return BoxProvisioning, "an earlier revision still runs there"
	}
	return BoxReady, ""
}

// phaseBox is the box state of a provider's phase, why the reason when it
// is not ready.
func phaseBox(phase, why string) (string, string) {
	switch evidence.ProvisionPhase(phase) {
	case evidence.PhaseReady:
		return BoxReady, ""
	case evidence.PhaseFailed:
		return BoxFailed, why
	case evidence.PhaseRequested, evidence.PhaseProvisioning:
		return BoxProvisioning, why
	}
	return BoxUnknown, why
}

// configurationProvisioning is the status of the provider's reports of
// configuration name of dc's service in dc's environment.
func (q *Query) configurationProvisioning(dc envDeclaration, name string) ProvisioningStatus {
	byDigest := map[string]*ContractRevision{}
	for _, r := range q.revisionsAndTriesOf(q.snap.Services[dc.rev.ServiceKey]) {
		byDigest[r.Digest] = r
	}
	var recs []*ProvisioningRecord
	for i := range q.snap.Provisioning {
		r := &q.snap.Provisioning[i]
		if r.ServiceKey == dc.rev.ServiceKey && r.Kind == "configuration" && r.Name == name && r.Environment == dc.env.Name && byDigest[r.Digest] != nil {
			recs = append(recs, r)
		}
	}
	if len(recs) == 0 {
		return ProvisioningStatus{Environment: dc.env.Name, Phase: StatusUnknown, Provenance: ProvenanceObserved, Reason: "no provisioner reported this configuration in the environment"}
	}
	return q.provisioningStatus(dc.env.Name, recs, byDigest, nil)
}

// offeringBox is the box of configuration cfg of service in preview
// environment env, from p; a route (a declared host) carries the address
// it serves there, the preview's own (PreviewRouteURL).
func offeringBox(service, env string, cfg contract.Configuration, p ProvisioningStatus) PreviewBox {
	b := PreviewBox{Service: service, Configuration: cfg.Name, Kind: BoxOffering}
	b.State, b.Why = phaseBox(p.Phase, cmp.Or(p.Reason, "the provider reports "+p.Phase))
	if p.Stale {
		b.State, b.Why = BoxUnknown, "the provider's newest report is stale"
	}
	b.URL = PreviewRouteURL(env, cfg.Values)
	return b
}

// PreviewRouteURL is the address a route serves in temporary environment
// env (audit r3 W07, RC17): its own, the route's host under env's name, so
// it never answers on the host another environment serves; RouteURL when
// env is empty.
func PreviewRouteURL(env string, values map[string]any) string {
	host, _ := values["host"].(string)
	if env == "" || host == "" {
		return RouteURL(values)
	}
	own := maps.Clone(values)
	own["host"] = env + "." + host
	return RouteURL(own)
}

// RouteURL is the address a route's configuration values serve: https
// with a certificate, else http, at its host and path (/ when it sets
// none); empty when they declare no host or are no route. A route names a
// gateway or a visibility, as the builder tells one (data/prereq.ts
// isRoute): a certificate also declares a host, and its host is no
// address of the app (unified audit U19: Open app opened the database
// certificate's host).
func RouteURL(values map[string]any) string {
	host, _ := values["host"].(string)
	_, gw := values["gateway"]
	_, vis := values["visibility"]
	if host == "" || !gw && !vis {
		return ""
	}
	scheme, path := "http://", "/"
	// a gateway serves its routes over TLS (its certificates cover their
	// hosts, data/prereq.ts), as the builder's Review says
	if values["tls"] != nil || gw {
		scheme = "https://"
	}
	if s, ok := values["path"].(string); ok {
		path = s
	}
	return scheme + host + path
}

// wiredConnection is the connection from service to its configuration cfg:
// whether its workload reads the Secret the provider wrote.
func wiredConnection(service, cfg string, p ProvisioningStatus) PreviewConnection {
	c := PreviewConnection{From: service, To: service + "/" + cfg}
	switch p.Wired {
	case wiredYes:
		c.OK = new(true)
	case wiredNo:
		c.OK, c.Why = new(false), "no workload of "+service+" reads the Secret "+p.Secret
	default:
		c.Why = "the fleet cannot tell whether the workload reads the connection keys"
	}
	return c
}

// previewCalls is a connection per declared dependency between two services
// the preview runs: ok once a call between them was observed in env.
func (q *Query) previewCalls(env string, decls []envDeclaration) []PreviewConnection {
	in := map[ServiceKey]string{}
	for _, dc := range decls {
		in[dc.rev.ServiceKey] = dc.rev.Service
	}
	var out []PreviewConnection
	for _, rel := range q.snap.Relationships {
		if rel.Type != RelationshipDependency || rel.Provenance != ProvenanceDeclared || in[rel.FromService] == "" || in[rel.ToService] == "" {
			continue
		}
		c := PreviewConnection{From: in[rel.FromService], To: in[rel.ToService], Why: "no call between them was observed in the environment yet"}
		if q.observedIn(rel.FromService, rel.ToService, env) {
			c.OK, c.Why = new(true), ""
		}
		out = append(out, c)
	}
	return out
}

// observedIn reports whether an observed call from one service to another
// ran in env.
func (q *Query) observedIn(from, to ServiceKey, env string) bool {
	return slices.ContainsFunc(q.snap.Relationships, func(r Relationship) bool {
		return r.Provenance == ProvenanceObserved && r.FromService == from && r.ToService == to && slices.Contains(q.snap.CallEnvironments(r), env)
	})
}

// previewTTL is the seconds from now to expires, 0 once it passed or when
// it does not parse.
func previewTTL(expires string, now time.Time) int {
	t, err := time.Parse(time.RFC3339, expires)
	if err != nil {
		return 0
	}
	return max(0, int(t.Sub(now).Seconds()))
}
