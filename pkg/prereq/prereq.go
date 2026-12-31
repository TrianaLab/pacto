// Package prereq is the one prerequisite rule (cold test 14 B3, R15-fields):
// what a service's blocks need that Pacto does not make, as findings a
// person reads. The plan of a service change (pkg/block) and the dashboard's
// read of a published revision both answer it, so the builder's Review, the
// approve dialog, the decision page, the service page, the CLI and MCP list
// the same findings in the same words. A finding stays open until the
// blocks no longer need it: Pacto cannot observe DNS or a workload's
// mounts, so it never clears one on its own. The rule reads the values a
// block carries, never its kind: a host with an issuer is a certificate, a
// gateway value is a route through a shared gateway.
package prereq

import (
	"cmp"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Gateway is what is read of a gateway service a route goes through: its
// owner team, the environments its Stages deliver it to and the ones a
// target reports it running in, the hosts its certificates cover and its
// base domain per environment. A nil field was not read, so nothing is said
// from it.
type Gateway struct {
	Owner     string
	Delivered []string
	Running   []string
	Certs     []string
	Domains   map[string]string
}

// Input is who the findings are for: the service and its owner team ("" when
// unread), the environments the revision runs or will run in, whether it
// already runs there (Delivered: the words say what fails now, never
// "before you deliver"), and what is read of each gateway its routes name
// (absent: not read, so nothing is said about it).
type Input struct {
	Service      string
	Owner        string
	Environments []string
	Delivered    bool
	Gateways     map[string]*Gateway
}

// Use is a fix Pacto makes itself: set Host on the block Block.
type Use struct {
	Block string `json:"block"`
	Host  string `json:"host"`
}

// Finding is one prerequisite in a person's words. ID tells two findings of
// one block apart (code:block:env:host); Team owns the next step and
// TeamKind is the page that reaches it ("team" for a team, "service" for
// the owner of a service Pacto read no team of); Who names that owner,
// Action is the button that asks, and Request the text it copies; Short is
// the finding in a few words, Solved how it reads once a change resolves
// it.
type Finding struct {
	ID       string       `json:"id"`
	Code     refusal.Code `json:"code" enum:"HostNeedsDnsRecord,GatewayNotRunning,WorkloadNeedsTls,GatewayCertMissing"`
	Block    string       `json:"block"`
	Envs     []string     `json:"envs,omitempty" doc:"The environments it holds in; absent for every one"`
	Host     string       `json:"host,omitempty"`
	Text     string       `json:"text"`
	Fix      string       `json:"fix"`
	Solved   string       `json:"solved"`
	Short    string       `json:"short"`
	Team     string       `json:"team"`
	TeamKind string       `json:"teamKind" enum:"team,service"`
	Who      string       `json:"who"`
	Action   string       `json:"action"`
	Request  string       `json:"request"`
	Use      *Use         `json:"use,omitempty"`
}

// dnsTeam is the team that owns the installation's DNS.
// ponytail: always "platform"; read the certificate offering's owner when
// an installation names another.
const dnsTeam = "platform"

// block is one configuration as the rule reads it: its string values, the
// configuration whose values name it (On, "" none), its offering and its
// host in each environment.
type block struct {
	name, on, offering string
	values             map[string]string
	hosts              map[string]string
}

func (b *block) route() bool {
	if b == nil {
		return false
	}
	_, gw := b.values["gateway"]
	_, vis := b.values["visibility"]
	return gw || vis
}

// GatewayServes reports whether a gateway serves the host configuration
// name of ct names (r16-builder B1): a route's own, or a certificate's
// (certHost) attached to a route. A certificate on a block the app connects
// to, or on none, names the host the app reaches, which no gateway serves,
// so the host rule (delivery.HostsHeld) never counts it.
func GatewayServes(ct *contract.Contract, name string) bool {
	by := map[string]*block{}
	for _, b := range blocksOf(ct, nil, nil) {
		by[b.name] = b
	}
	b := by[name]
	if b == nil || b.route() || b.values["host"] == "" || b.values["issuer"] == "" {
		return true
	}
	return by[b.on].route()
}

// ValuesIn is how a contract's configuration name reads in env: its values
// with env's file over them (contract.ClaimsOf), its own values when the
// files do not read or env is "".
func ValuesIn(ct *contract.Contract, fsys fs.FS) func(name, env string) map[string]any {
	var claims []contract.Claim
	if fsys != nil {
		claims, _ = contract.ClaimsOf(ct, fsys)
	}
	return func(name, env string) map[string]any {
		base := map[string]any{}
		if i := slices.IndexFunc(ct.Configurations, func(c contract.Configuration) bool { return c.Name == name }); i >= 0 {
			base = ct.Configurations[i].Values
		}
		i := slices.IndexFunc(claims, func(c contract.Claim) bool { return c.Configuration == name })
		if env == "" || i < 0 {
			return base
		}
		var given any
		if v, ok := claims[i].Environments[env]; ok {
			given = v
		}
		out, _ := validation.EffectiveValues(base, given).(map[string]any)
		return out
	}
}

// blocksOf is every configuration of ct that names a ref.
func blocksOf(ct *contract.Contract, fsys fs.FS, envs []string) []*block {
	in := ValuesIn(ct, fsys)
	var out []*block
	for _, c := range ct.Configurations {
		if c.Ref == "" {
			continue
		}
		b := &block{name: c.Name, offering: OfferingOfRef(c.Ref), values: map[string]string{}, hosts: map[string]string{}}
		for k, v := range c.Values {
			if s, ok := v.(string); ok {
				b.values[k] = s
			}
		}
		for _, e := range envs {
			if h, _ := in(c.Name, e)["host"].(string); h != "" {
				b.hosts[e] = h
			}
		}
		for _, o := range ct.Configurations {
			if o.Name != c.Name && slices.Contains(ValueStrings(o.Values), c.Name) {
				b.on = o.Name
				break
			}
		}
		out = append(out, b)
	}
	return out
}

// OfferingOfRef is the offering a configuration ref names: the last path
// segment of its repository.
func OfferingOfRef(ref string) string {
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	return repo[strings.LastIndex(repo, "/")+1:]
}

// ValueStrings are the string values of values, depth first in key order.
func ValueStrings(values any) []string {
	switch v := values.(type) {
	case string:
		return []string{v}
	case map[string]any:
		var out []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			out = append(out, ValueStrings(v[k])...)
		}
		return out
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, ValueStrings(e)...)
		}
		return out
	}
	return nil
}

// GatewayOf reads a gateway service's contract ct (its files fsys): its
// owner team, the hosts its certificates cover (a configuration whose
// values set both a host and an issuer) and its base domain in each of envs
// (the part under "*." of a wildcard host one of its configurations serves
// there, "" where none does). Where it is delivered and runs is the
// caller's read.
func GatewayOf(ct *contract.Contract, fsys fs.FS, envs []string) *Gateway {
	g := &Gateway{Owner: ct.Service.Owner.Team, Certs: []string{}, Domains: map[string]string{}}
	in := ValuesIn(ct, fsys)
	for _, c := range ct.Configurations {
		if host, ok := certHost(c.Values); ok {
			g.Certs = append(g.Certs, host)
		}
	}
	for _, e := range envs {
		g.Domains[e] = ""
		for _, c := range ct.Configurations {
			if d := wildcard(in(c.Name, e)); d != "" {
				g.Domains[e] = d
				break
			}
		}
	}
	return g
}

// certHost is the host a configuration's values make a certificate for: a
// block whose values set both a host and an issuer is a certificate.
func certHost(values map[string]any) (string, bool) {
	host, _ := values["host"].(string)
	issuer, _ := values["issuer"].(string)
	return host, host != "" && issuer != ""
}

// CertificatesOf is every configuration of ct that is a certificate (its
// values set both a host and an issuer), by name (R15-fields): the service
// page and the delivery's wait read it, never the rule.
func CertificatesOf(ct *contract.Contract) []string {
	out := []string{}
	for _, c := range ct.Configurations {
		if _, ok := certHost(c.Values); ok {
			out = append(out, c.Name)
		}
	}
	return out
}

var hostKey = regexp.MustCompile(`(?i)host(name)?$`)

// wildcard is the base of the first wildcard host v sets at a field named
// host or hostname, at any depth in key order; "" for none.
func wildcard(v any) string {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if s, ok := x[k].(string); ok && hostKey.MatchString(k) && strings.HasPrefix(s, "*.") {
				return s[2:]
			}
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if d := wildcard(x[k]); d != "" {
				return d
			}
		}
	case []any:
		for _, e := range x {
			if d := wildcard(e); d != "" {
				return d
			}
		}
	}
	return ""
}

// Covers reports whether a certificate for cert covers host: the same name,
// or one label under its wildcard.
func Covers(cert, host string) bool {
	c, h := strings.ToLower(cert), strings.ToLower(host)
	if c == h {
		return true
	}
	rest, ok := strings.CutSuffix(h, c[min(1, len(c)):])
	return strings.HasPrefix(c, "*.") && ok && rest != "" && !strings.Contains(rest, ".")
}

// Of is every prerequisite ct's blocks (its files fsys) need for in.
func Of(ct *contract.Contract, fsys fs.FS, in Input) []Finding {
	blocks := blocksOf(ct, fsys, in.Environments)
	by := map[string]*block{}
	for _, b := range blocks {
		by[b.name] = b
	}
	var out []Finding
	for _, b := range blocks {
		out = append(out, in.certificate(b, by[b.on])...)
		out = append(out, in.route(b)...)
	}
	for i := range out {
		f := &out[i]
		f.ID = strings.Join([]string{string(f.Code), f.Block, strings.Join(f.Envs, ","), f.Host}, ":")
		f.Who = "team " + contract.TeamName(f.Team)
		if f.TeamKind == "service" {
			f.Who = "the owner of " + f.Team
		}
	}
	return out
}

// certificate is what a certificate block b, on target t (nil: none),
// needs: the workload change of a block the app connects to, and a DNS
// record for a host the cluster does not resolve.
func (in Input) certificate(b, t *block) []Finding {
	host, issuer := b.values["host"], b.values["issuer"]
	if host == "" || issuer == "" {
		return nil
	}
	var out []Finding
	// a gateway serves its certificate, so only a block the app connects to as a client takes the workload change
	if t != nil && !t.route() && (familyOf(t.offering) != "" || portOf(t.offering) != "") {
		out = append(out, in.workloadTLSFinding(b, t, host))
	}
	// a route's host is its gateway's DNS
	if validation.InClusterHost(host) || t.route() {
		return out
	}
	return append(out, in.certificateDNSFinding(b, host, issuer))
}

// workloadTLSFinding is the workload change a certificate block b on the
// client target t, valid for host, needs: the app mounts its CA and reads
// the TLS variables.
func (in Input) workloadTLSFinding(b, t *block, host string) Finding {
	x := TLSOf(b.name, host, t.name, t.offering)
	vs := x.Variables
	own, kind := in.Owner, "team"
	if own == "" {
		own, kind = in.Service, "service"
	}
	pairs := make([]string, len(vs))
	for i, v := range vs {
		pairs[i] = v.Name + "=" + v.Value
	}
	words := x.changeWords(in.Service)
	return Finding{Code: refusal.WorkloadNeedsTls, Block: b.name, Short: "the workload change for " + b.name + " is not seen yet",
		Solved: in.Service + " no longer connects to " + t.name + " over " + b.name, Team: own, TeamKind: kind, Action: "Copy the workload change",
		Request: "Change " + words + ": " + strings.Join(pairs, ", ") + ". The snippet for each environment is under What the app receives on " + in.Service + " uses " + t.name + ".",
		Text:    "Pacto does not edit your workload: until " + words + ", " + in.Service + " connects to " + t.name + " without checking its certificate. Pacto cannot see the mount yet, so this stays open after you deliver.",
		Fix:     "Copy the snippet under What the app receives on " + in.Service + " uses " + t.name + ", one for each environment, into the workload of " + in.Service + "."}
}

// certificateDNSFinding is the DNS record a certificate block b, valid for
// host outside the cluster, needs, and the in-cluster name Pacto offers in
// its place when issuer accepts it.
func (in Input) certificateDNSFinding(b *block, host, issuer string) Finding {
	to, what := in.Service, "service"
	if b.on != "" {
		to, what = b.on, "block"
	}
	// the fix Pacto makes itself, offered only when the one host rule accepts it (cold test 15 B1), and never once
	// delivered: a certificate's host is set once, so a running one keeps its name
	var use *Use
	if !in.Delivered && validation.HostAllowedFor(to, issuer, nil) {
		use = &Use{Block: b.name, Host: to}
	}
	fails := "deliver once it exists"
	if in.Delivered {
		fails = "TLS fails until it exists"
	}
	fix := "Request the DNS record from " + dnsTeam + ": " + fails + "."
	if use != nil {
		fix = "Request the DNS record from " + dnsTeam + " (" + fails + "), or use " + to + ", the name the app already reaches it by inside the cluster: it needs no DNS record."
	}
	where := ""
	if len(in.Environments) > 0 {
		where = " in " + AndList(in.Environments)
	}
	return Finding{Code: refusal.HostNeedsDnsRecord, Block: b.name, Host: host, Short: "no DNS record for " + host + " yet",
		Solved: b.name + " no longer needs a DNS record for " + host, Team: dnsTeam, TeamKind: "team", Action: "Request the DNS record from " + dnsTeam,
		Request: "Please add a DNS record for " + host + " that points at " + to + ", the " + what + " of " + in.Service + where + ": its certificate " + b.name + " is valid for that name, and Pacto creates no DNS record.",
		Text:    b.name + " is valid for " + host + ", and Pacto creates no DNS record for it: until " + dnsTeam + " points " + host + " at " + to + ", the app cannot reach " + to + " by that name and TLS fails.",
		Fix:     fix, Use: use}
}

// route is what an address through a shared gateway needs in each
// environment the change reaches, with that environment's own host: a
// certificate of the gateway that covers it, a DNS record when it is not
// under the gateway's base domain there, and the gateway running there.
func (in Input) route(b *block) []Finding {
	gw := b.values["gateway"]
	g := in.Gateways[gw]
	if gw == "" || g == nil {
		return nil
	}
	r := routeGateway{name: gw, g: g, owner: cmp.Or(g.Owner, gw), kind: "team", ask: "Ask team " + contract.TeamName(g.Owner)}
	if g.Owner == "" {
		r.kind, r.ask = "service", "Ask the owner of "+gw
	}
	byHost := in.hostsOf(b)
	out := in.gatewayCertFindings(b, r, byHost)
	out = append(out, in.gatewayDNSFindings(b, r, byHost)...)
	if f, ok := in.gatewayRunningFinding(b, r, byHost); ok {
		out = append(out, f)
	}
	return out
}

// routeGateway is the shared gateway a route goes through and who to ask
// for what it lacks.
type routeGateway struct {
	name             string
	g                *Gateway
	owner, kind, ask string
}

// hostEnvs is one host of a route and the environments it answers in.
type hostEnvs struct {
	host string
	envs []string
}

// hostsOf is each host a route block b answers at, in the input's
// environments, with the environments that host is set for; a wildcard or
// empty host is left out.
func (in Input) hostsOf(b *block) []hostEnvs {
	var byHost []hostEnvs
	each := in.Environments
	if len(each) == 0 {
		each = []string{""}
	}
	for _, e := range each {
		h := cmp.Or(b.hosts[e], b.values["host"])
		if h == "" || strings.Contains(h, "*") {
			continue
		}
		i := slices.IndexFunc(byHost, func(x hostEnvs) bool { return x.host == h })
		if i < 0 {
			byHost, i = append(byHost, hostEnvs{host: h}), len(byHost)
		}
		if e != "" {
			byHost[i].envs = append(byHost[i].envs, e)
		}
	}
	return byHost
}

// inEnvs is " in a and b", or "" for no environment.
func inEnvs(es []string) string {
	if len(es) == 0 {
		return ""
	}
	return " in " + AndList(es)
}

// gatewayCertFindings is a finding for each host no certificate of the
// gateway covers.
func (in Input) gatewayCertFindings(b *block, r routeGateway, byHost []hostEnvs) []Finding {
	gw, g := r.name, r.g
	var out []Finding
	for _, x := range byHost {
		if g.Certs == nil || slices.ContainsFunc(g.Certs, func(c string) bool { return Covers(c, x.host) }) {
			continue
		}
		cover := "which has no certificate"
		its := gw + " has no certificate"
		if len(g.Certs) > 0 {
			cover, its = "whose certificates cover only "+AndList(g.Certs), "its certificates cover only "+AndList(g.Certs)
		}
		out = append(out, Finding{Code: refusal.GatewayCertMissing, Block: b.name, Host: x.host, Envs: x.envs,
			Short: "no certificate of " + gw + " covers " + x.host, Solved: gw + " has a certificate for " + x.host, Team: r.owner, TeamKind: r.kind, Action: r.ask,
			Request: "Please add a certificate for " + x.host + " to " + gw + ": " + Possessive(in.Service) + " address https://" + x.host + "/" + inEnvs(x.envs) + " goes through " + gw + ", " + cover + ".",
			Text:    "https://" + x.host + "/ goes through " + gw + ", and " + its + ": TLS fails for " + x.host + inEnvs(x.envs) + " until one covers it.",
			Fix:     r.ask + " for a certificate that covers " + x.host + "."})
	}
	return out
}

// offDomain is the environments of x whose gateway base domain does not
// cover x's host, and those base domains.
func offDomain(domains map[string]string, x hostEnvs) (off, bases []string) {
	h := strings.ToLower(x.host)
	for _, e := range x.envs {
		d := strings.ToLower(domains[e])
		if d != "" && h != d && !strings.HasSuffix(h, "."+d) {
			off = append(off, e)
			if !slices.Contains(bases, domains[e]) {
				bases = append(bases, domains[e])
			}
		}
	}
	return off, bases
}

// gatewayDNSFindings is a finding for each host that is not under the
// gateway's base domain in some environment.
func (in Input) gatewayDNSFindings(b *block, r routeGateway, byHost []hostEnvs) []Finding {
	gw := r.name
	if r.g.Domains == nil {
		return nil
	}
	var out []Finding
	for _, x := range byHost {
		off, bases := offDomain(r.g.Domains, x)
		if len(off) == 0 {
			continue
		}
		out = append(out, Finding{Code: refusal.HostNeedsDnsRecord, Block: b.name, Host: x.host, Envs: off,
			Short: "no DNS record for " + x.host + " yet", Solved: b.name + " no longer needs a DNS record for " + x.host, Team: dnsTeam, TeamKind: "team", Action: "Request the DNS record from " + dnsTeam,
			Request: "Please add a DNS record for " + x.host + " that points at " + gw + " in " + AndList(off) + ": " + Possessive(in.Service) + " address goes through " + gw + ", and " + x.host + " is not under its base domain there, so no record of the gateway covers it.",
			Text:    "https://" + x.host + "/ is not under " + Possessive(gw) + " base domain in " + AndList(off) + ", and Pacto creates no DNS record: the address does not answer there until " + dnsTeam + " points " + x.host + " at " + gw + ".",
			Fix:     "Request the DNS record from " + dnsTeam + ", or use an address under " + AndList(bases) + "."})
	}
	return out
}

// missingRuns is the input's environments the gateway does not run in, and
// those of them it is delivered to; ok is false when nothing about where it
// runs was read.
func (in Input) missingRuns(g *Gateway) (miss, placed []string, ok bool) {
	runs := g.Running
	if runs == nil {
		runs = g.Delivered
	}
	if runs == nil {
		return nil, nil, false
	}
	for _, e := range in.Environments {
		if slices.Contains(runs, e) {
			continue
		}
		miss = append(miss, e)
		if g.Running != nil && slices.Contains(g.Delivered, e) {
			placed = append(placed, e)
		}
	}
	return miss, placed, true
}

// gatewayRunningFinding is the finding that the gateway does not run yet in
// some environment the change reaches.
func (in Input) gatewayRunningFinding(b *block, r routeGateway, byHost []hostEnvs) (Finding, bool) {
	gw := r.name
	miss, placed, ok := in.missingRuns(r.g)
	if !ok || len(miss) == 0 {
		return Finding{}, false
	}
	not, verb := gw+" does not run in "+AndList(miss)+" yet", "deliver"
	if len(placed) == len(miss) {
		not, verb = gw+" is delivered to "+AndList(miss)+", but no target reports it running there yet", "start"
	}
	// the addresses that wait, each environment's own (said once when they are the same)
	var at []string
	for _, x := range byHost {
		if len(x.envs) == 0 || slices.ContainsFunc(x.envs, func(e string) bool { return slices.Contains(miss, e) }) {
			at = append(at, "https://"+x.host+"/")
		}
	}
	addr := Possessive(in.Service) + " address"
	if len(at) > 0 {
		addr += " " + AndList(at)
	}
	return Finding{Code: refusal.GatewayNotRunning, Block: b.name, Envs: miss,
		Short: gw + " not running" + inEnvs(miss) + " yet", Solved: addr + " no longer waits for " + gw + " in " + AndList(miss), Team: r.owner, TeamKind: r.kind, Action: r.ask,
		Request: "Please " + verb + " " + gw + " in " + AndList(miss) + ": " + addr + " answers there only once " + gw + " runs there.",
		Text:    addr + " answers in " + AndList(miss) + " only once " + gw + " runs there: " + not + ".",
		Fix:     r.ask + " to " + verb + " " + gw + " in " + AndList(miss) + "."}, true
}

// Route is where a route block of the service, through the shared gateway
// Gateway, answers (cold test 16 C1 and 17 B2, R15-fields): its address in
// each environment of the input and whether it answers there, and its one
// combined status. The service page draws it, so no surface works out from
// the findings itself whether an address answers.
type Route struct {
	Block     string         `json:"block"`
	Gateway   string         `json:"gateway"`
	Said      string         `json:"said,omitempty" doc:"Its one combined status over every environment: route configured, what it waits on, address does not answer; empty when nothing stays open on it"`
	Addresses []RouteAddress `json:"addresses" nullable:"false"`
}

// RouteAddress is a route's address in Env and whether it answers there.
type RouteAddress struct {
	Env     string   `json:"env"`
	Host    string   `json:"host,omitempty" doc:"The host its values set in that environment, else the one set once; empty for a wildcard or none"`
	Answers bool     `json:"answers" doc:"Nothing stays open on it there: its gateway runs there, a certificate of the gateway covers it and it needs no DNS record"`
	WaitsOn []string `json:"waitsOn,omitempty" doc:"The ids of the findings it waits on there"`
	Said    string   `json:"said,omitempty" doc:"What it waits on there, in a few words each: does not answer yet: ..."`
}

// RoutesOf is each route block of ct (its files fsys) through a shared
// gateway, answered over found, the findings Of gives for in.
func RoutesOf(ct *contract.Contract, fsys fs.FS, in Input, found []Finding) []Route {
	out := []Route{}
	for _, b := range blocksOf(ct, fsys, in.Environments) {
		gw := b.values["gateway"]
		if gw == "" {
			continue
		}
		r := Route{Block: b.name, Gateway: gw, Addresses: []RouteAddress{}}
		if w := waitsOn(found, b.name, ""); len(w) > 0 {
			r.Said = "route configured, " + shortsOf(w) + ", address does not answer"
		}
		for _, e := range in.Environments {
			a := RouteAddress{Env: e, Host: cmp.Or(b.hosts[e], b.values["host"])}
			if strings.Contains(a.Host, "*") {
				a.Host = ""
			}
			w := waitsOn(found, b.name, e)
			a.Answers = len(w) == 0
			for _, f := range w {
				a.WaitsOn = append(a.WaitsOn, f.ID)
			}
			if len(w) > 0 {
				a.Said = "does not answer yet: " + shortsOf(w)
			}
			r.Addresses = append(r.Addresses, a)
		}
		out = append(out, r)
	}
	return out
}

// waitsOn is each finding of found on block that holds in env ("" every
// environment).
func waitsOn(found []Finding, block, env string) []Finding {
	var out []Finding
	for _, f := range found {
		if f.Block == block && (env == "" || len(f.Envs) == 0 || slices.Contains(f.Envs, env)) {
			out = append(out, f)
		}
	}
	return out
}

// shortsOf is each finding's few words, once each, comma-separated.
func shortsOf(xs []Finding) string {
	var out []string
	for _, f := range xs {
		if !slices.Contains(out, f.Short) {
			out = append(out, f.Short)
		}
	}
	return strings.Join(out, ", ")
}

// TLS is the one TLS record (cold test 12 C2 and 16 C1, R15-fields): what
// a certificate Cert valid for Host, on a block the app connects to, changes
// in the app's workload. The workload mounts the certificate Secret's ca.crt
// at Mount (/etc/tls/<cert>/ca.crt); the connection gains <Prefix>SSLROOTCERT
// and, where the client takes a URI, <Prefix>TLS_URI. The WorkloadNeedsTls
// finding names these variables and GET /api/block/connection serves the
// record, so What the app receives and the finding never disagree.
type TLS struct {
	Cert      string   `json:"cert" doc:"The certificate block"`
	Host      string   `json:"host" doc:"The host the certificate is valid for"`
	Mount     string   `json:"mount" doc:"Where the workload mounts the certificate Secret's ca.crt"`
	Prefix    string   `json:"prefix" doc:"The prefix of the variables the connection gains: the block the app connects to, in upper snake case, with a trailing underscore"`
	Variables []EnvVar `json:"variables" nullable:"false" doc:"The variables the connection gains: the CA file always, a URI that checks the server where the client takes one"`
}

// EnvVar is one environment variable of the app's workload.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

var notAlnum = regexp.MustCompile(`[^A-Za-z0-9]+`)

// TLSOf is the TLS record of the certificate cert valid for host on the
// block target, a claim of offering, the app connects to.
func TLSOf(cert, host, target, offering string) TLS {
	x := TLS{Cert: cert, Host: host, Mount: "/etc/tls/" + cert + "/ca.crt", Prefix: strings.ToUpper(strings.Trim(notAlnum.ReplaceAllString(target, "_"), "_")) + "_"}
	at := host
	if p := portOf(offering); p != "" {
		at += ":" + p
	}
	x.Variables = []EnvVar{{x.Prefix + "SSLROOTCERT", x.Mount}}
	switch familyOf(offering) {
	case "relational":
		x.Variables = append(x.Variables, EnvVar{x.Prefix + "TLS_URI", offering + "://app@" + at + "/" + dbOf(target) + "?sslmode=verify-full&sslrootcert=" + x.Mount})
	case "keyValue":
		x.Variables = append(x.Variables, EnvVar{x.Prefix + "TLS_URI", "rediss://" + at})
	}
	return x
}

func dbOf(target string) string { return strings.ReplaceAll(target, "-", "_") }

// Example is an example value of the connection key key a claim target of
// offering gives the workload (cold test 4 C4 and 16 M5, R15-fields): what
// What the app receives shows beside each variable, so the app's author
// knows what arrives; "" for a key it does not know, never a made-up value.
func Example(key, offering, target string) string {
	port, db := portOf(offering), dbOf(target)
	switch k := strings.ToLower(key); {
	case k == "host" || k == "hostname" || k == "address":
		return target
	case k == "port":
		return port
	case k == "dbname" || k == "database" || k == "db":
		return db
	case k == "user" || k == "username":
		return "app"
	case secretKey(k):
		return "<generated, hidden>"
	case k == "uri" || k == "url" || k == "dsn":
		return exampleURI(offering, target, port, db)
	}
	return ""
}

// secretKey is whether the lower-cased connection key k holds a secret.
func secretKey(k string) bool {
	return strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "token")
}

// exampleURI is an example connection URI to target of offering, with its
// port and, for a relational offering, its database db.
func exampleURI(offering, target, port, db string) string {
	at := target
	if port != "" {
		at += ":" + port
	}
	if familyOf(offering) == "relational" {
		at += "/" + db
	}
	return offering + "://app:<password>@" + at
}

// ponytail: by the offering's name; the interface family and an example
// port in the catalog when every offering declares them.
var ports = []struct {
	re   *regexp.Regexp
	port string
}{
	{regexp.MustCompile(`postgres`), "5432"}, {regexp.MustCompile(`mysql|maria`), "3306"}, {regexp.MustCompile(`redis|valkey|cache`), "6379"},
	{regexp.MustCompile(`kafka`), "9092"}, {regexp.MustCompile(`nats`), "4222"}, {regexp.MustCompile(`rabbit|amqp`), "5672"},
}

func portOf(offering string) string {
	for _, p := range ports {
		if p.re.MatchString(offering) {
			return p.port
		}
	}
	return ""
}

var relational, keyValue = regexp.MustCompile(`postgres|mysql|maria`), regexp.MustCompile(`redis|valkey|cache`)

func familyOf(offering string) string {
	switch {
	case relational.MatchString(offering):
		return "relational"
	case keyValue.MatchString(offering):
		return "keyValue"
	}
	return ""
}

func (x TLS) changeWords(app string) string {
	names := make([]string, len(x.Variables))
	for i, v := range x.Variables {
		names[i] = v.Name
	}
	return "the workload of " + app + " mounts ca.crt from the Secret of " + x.Cert + " at " + x.Mount + " and reads " + AndList(names)
}

// AndList is xs as "a, b and c".
func AndList(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// Possessive is s's, s' when s ends in s.
func Possessive(s string) string {
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(s)), "s") {
		return s + "'"
	}
	return s + "'s"
}

// The families KeepsNoBackup reads: a backup keeps one, and a bucket is
// what a database records its changes in for a point-in-time restore.
const (
	BackupFamily = "backup"
	ObjectFamily = "object"
)

// KeepsNoBackup is the one rule for a data box that keeps no backup (cold
// test 14 C5, 15): its offering schema sch declares what it restores, it is
// no backup itself (family, its offering's interface family), and none of
// the other configurations its values name (their families, named) is a
// backup or a bucket it records its changes in. The fleet's Backups answer
// and NoBackup item and the plan of a service change read it.
func KeepsNoBackup(sch map[string]any, family string, named []string) bool {
	return len(schemax.Restores(sch)) > 0 && family != BackupFamily && !slices.Contains(named, BackupFamily) && !slices.Contains(named, ObjectFamily)
}
