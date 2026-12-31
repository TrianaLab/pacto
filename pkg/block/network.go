package block

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// AnnotationFrom names, on every object a plan renders, the canvas node or
// edge the object comes from, so a reader can filter a render by what was
// drawn. Its value is one of the ids below:
//
//	<kind>/<name>                       a block node: service/checkout, placement/staging
//	<service>/<configuration>           a configuration node: checkout/db
//	<consumer>-><provider>/<interface>  a dependency edge: checkout->ledger/api
//	<consumer>-><provider>              a dependency edge naming no interface
//	*-><provider>/<interface>           the provider's half of every edge to that interface
//	route:<service>/<configuration>     a route edge: route:checkout/public
//	environment/<name>                  an environment: the installer of a temporary one
//	settings/<key>                      an installation setting: settings/delivery.publishers.trustedRoot
const AnnotationFrom = "pacto.trianalab.io/from"

// LabelToPrefix prefixes the pod label a consumer's pods carry to reach a
// provider's interface: to.pacto.trianalab.io/<provider>-<interface>
// (ToLabel).
const LabelToPrefix = "to.pacto.trianalab.io/"

// NodeID is the id of the block node kind/name.
func NodeID(kind Kind, name string) string { return string(kind) + "/" + name }

// ConfigID is the id of the configuration node of service.
func ConfigID(service, configuration string) string { return service + "/" + configuration }

// EdgeID is the id of the edge from consumer to provider's interface
// iface; an empty iface is the edge to the provider as a whole, and the
// consumer "*" the provider's half of every edge to iface.
func EdgeID(consumer, provider, iface string) string {
	if iface == "" {
		return consumer + "->" + provider
	}
	return consumer + "->" + provider + "/" + iface
}

// RouteID is the id of the route edge configuration of service draws.
func RouteID(service, configuration string) string { return "route:" + service + "/" + configuration }

// annotateFrom sets AnnotationFrom to id on each object of objs that
// carries none.
func annotateFrom(objs []Object, id string) {
	for _, o := range objs {
		meta, _ := o["metadata"].(map[string]any)
		if meta == nil {
			meta = map[string]any{}
			o["metadata"] = meta
		}
		annotations, _ := meta["annotations"].(map[string]any)
		if annotations == nil {
			annotations = map[string]any{}
			meta["annotations"] = annotations
		}
		if annotations[AnnotationFrom] == nil {
			annotations[AnnotationFrom] = id
		}
	}
}

// labelName is a Kubernetes label name (the part after the prefix).
var labelName = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?$`)

// notName is what a Kubernetes name never holds.
var notName = regexp.MustCompile(`[^a-z0-9-]+`)

// ToLabel is the pod label key a consumer's pods carry to reach provider's
// interface iface (provider as a whole when iface is empty). A name past
// 63 characters, or one a label cannot hold, keeps its first 54 and adds an
// 8-hex hash of the whole.
func ToLabel(provider, iface string) string {
	name := strings.Trim(provider+"-"+iface, "-")
	if !labelName.MatchString(name) {
		name = strings.Trim(notName.ReplaceAllString(strings.ToLower(name), "-"), "-")
		name = strings.Trim(name[:min(len(name), 54)]+"-"+hex8(provider+"/"+iface), "-")
	}
	return LabelToPrefix + name
}

// hex8 is the first 8 hex digits of the sha256 of s.
func hex8(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:4])
}

// objectName is parts joined as a Kubernetes object name: lower case,
// dashes for what a name cannot hold, past 63 characters its first 54 and
// an 8-hex hash.
func objectName(parts ...string) string {
	whole := strings.Join(parts, "-")
	name := strings.Trim(notName.ReplaceAllString(strings.ToLower(whole), "-"), "-")
	if len(name) > 63 {
		name = strings.TrimRight(name[:54], "-") + "-" + hex8(whole)
	}
	return name
}

// NetworkInput is what the NetworkPolicies of one service in one
// environment are rendered from: its contract, the contract of each
// provider it depends on and the endpoint of the adapter that serves each
// of its data configurations there, by name (ReadNetwork), the slots of
// each configuration's offering schema, by configuration name, the
// configurations whose offering schema closes a property with
// x-pacto-interface (routes, by name), where each use of each data
// configuration sends (Sends, by configuration name), and whether the
// cluster's CNI enforces FQDN egress policies.
type NetworkInput struct {
	Service     *contract.Contract
	Environment string
	Providers   map[string]*contract.Contract
	Endpoints   map[string]producer.Endpoint
	Uses        map[string][]schemax.Slot
	Routes      map[string]bool
	Sends       map[string][]Send
	FQDN        bool
	// Namespaces are the namespaces Pacto placed services in, in the
	// environment: every peer a policy names is a pod of one of them, never
	// of any namespace, so a pod outside them that sets a Pacto label
	// reaches nothing. None names the policy's own namespace alone.
	Namespaces []string
}

// Send is where a use sends: the pods of Service on Port. A used service
// that serves through a route (serves[].route) is reached through that
// route's gateway, read from data: the shared gateway's proxy and the port
// it serves on, the same path from any environment.
type Send struct {
	Service string
	Port    int
}

// providerName is the service name of the provider d names: its
// contract's when in read it, else the dependency's name.
func (in NetworkInput) providerName(d contract.Dependency) string {
	if p := in.Providers[d.Name]; p != nil && p.Service.Name != "" {
		return p.Service.Name
	}
	return d.Name
}

// dnsEgress is the egress rule every pod of a default-deny namespace keeps:
// kube-dns, on UDP and TCP 53.
func dnsEgress() map[string]any {
	return map[string]any{
		"to": []any{map[string]any{
			"namespaceSelector": map[string]any{"matchLabels": map[string]any{"kubernetes.io/metadata.name": "kube-system"}},
			"podSelector":       map[string]any{"matchLabels": map[string]any{"k8s-app": "kube-dns"}},
		}},
		"ports": []any{port(53, "UDP"), port(53, "TCP")},
	}
}

func port(n int, protocol string) map[string]any {
	return map[string]any{"port": int64(n), "protocol": cmp.Or(protocol, "TCP")} // int64, as unstructured objects hold numbers
}

// podsOf is the peer of the pods labelled labels in the namespaces Pacto
// placed services in (NetworkInput.Namespaces), or in the policy's own
// namespace when it names none.
func (n *network) podsOf(labels map[string]string) map[string]any {
	peer := map[string]any{"podSelector": map[string]any{"matchLabels": anyMap(labels)}}
	if ns := slices.Compact(slices.Sorted(slices.Values(n.in.Namespaces))); len(ns) > 0 {
		peer["namespaceSelector"] = map[string]any{"matchExpressions": []any{map[string]any{
			"key": "kubernetes.io/metadata.name", "operator": "In", "values": anyList(ns)}}}
	}
	return peer
}

// anyList is l as an unstructured list.
func anyList(l []string) []any {
	out := make([]any, len(l))
	for i, v := range l {
		out[i] = v
	}
	return out
}

// network collects one service's policies, refusals and notes.
type network struct {
	in      NetworkInput
	objs    []Object
	refused []refusal.Refusal
	notes   []Note
}

// Network is the NetworkPolicies of in's service in in's environment, each
// the service's own half of one edge, with the refusals of an edge it
// cannot render and a note for egress it cannot narrow (EgressUnenforceable,
// a warning). Each selects the service's pods (LabelService) and carries
// AnnotationFrom:
//   - <service>-dns: egress to kube-dns, always;
//   - <service>-to-<provider>[-<interface>]: egress to the provider's pods
//     on the port of each interface a dependency requires (every interface
//     with a port when it names none; NoPortForPolicy when none has one;
//     every port when the provider was not read); an external
//     dependency's egress goes to its cidrs (NoEgressTarget without them,
//     unless the CNI enforces FQDN policies);
//   - <service>-from-<interface>: ingress on the interface's port for pods
//     carrying ToLabel(service, interface) or ToLabel(service, "");
//   - <service>-route-<configuration>: ingress on the routed interface's
//     port from the gateway's pods (any pod for a route with its own
//     Gateway); a route is a configuration whose offering schema closes a
//     property with x-pacto-interface;
//   - <service>-to-<configuration>: egress to the endpoint of the adapter
//     serving a data configuration (NoPortForPolicy with no port);
//   - <service>-uses-<configuration>: egress to where each use of a data
//     configuration sends (Send), on that port alone.
//
// The namespace is the applier's to set.
func Network(in NetworkInput) ([]Object, []refusal.Refusal, []Note) {
	n := &network{in: in}
	c, svc := in.Service, in.Service.Service.Name
	n.policy(NodeID(KindService, svc), nil, []any{dnsEgress()}, svc, "dns")
	for _, d := range c.Dependencies {
		n.dependency(d)
	}
	for _, i := range c.Interfaces {
		if i.Port > 0 {
			peers := []any{n.podsOf(map[string]string{ToLabel(svc, i.Name): "true"}), n.podsOf(map[string]string{ToLabel(svc, ""): "true"})}
			n.policy(EdgeID("*", svc, i.Name), []any{map[string]any{"from": peers, "ports": []any{port(i.Port, "")}}}, nil, svc, "from", i.Name)
		}
	}
	for _, cfg := range c.Configurations {
		if in.Routes[cfg.Name] {
			n.route(cfg)
			continue
		}
		if e, ok := in.Endpoints[cfg.Name]; ok {
			n.data(cfg, e)
		}
		n.use(cfg)
	}
	return n.objs, n.refused, n.notes
}

// policy adds the NetworkPolicy named by parts, from the node or edge id,
// with its ingress and egress rules (nil for none).
func (n *network) policy(from string, ingress, egress []any, parts ...string) {
	svc := n.in.Service.Service
	spec := map[string]any{"podSelector": map[string]any{"matchLabels": map[string]any{LabelService: svc.Name}}}
	var types []any
	if ingress != nil {
		spec["ingress"], types = ingress, append(types, "Ingress")
	}
	if egress != nil {
		spec["egress"], types = egress, append(types, "Egress")
	}
	spec["policyTypes"] = types
	labels := map[string]any{LabelManagedBy: ManagedBy, LabelBlock: svc.Name, LabelBlockVersion: svc.Version, LabelService: svc.Name, LabelEnvironment: n.in.Environment}
	n.objs = append(n.objs, Object{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "spec": spec,
		"metadata": map[string]any{"name": objectName(parts...), "labels": labels,
			"annotations": map[string]any{AnnotationFrom: from, AnnotationDeletionPolicy: "Delete"}}})
}

// requiredInterfaces is the provider interfaces d requires, or "" for the
// provider as a whole when it names none.
func requiredInterfaces(d contract.Dependency) []string {
	var out []string
	for _, q := range d.Requires {
		if !slices.Contains(out, q.Interface) {
			out = append(out, q.Interface)
		}
	}
	if out == nil {
		return []string{""}
	}
	return out
}

// dependency adds the egress of d: to the provider's pods on the port of
// each interface it requires, or to an external dependency's cidrs.
func (n *network) dependency(d contract.Dependency) {
	svc := n.in.Service.Service.Name
	if d.External {
		n.external(d)
		return
	}
	name, provider := n.in.providerName(d), n.in.Providers[d.Name]
	for _, i := range requiredInterfaces(d) {
		rule := map[string]any{"to": []any{n.podsOf(map[string]string{LabelService: name})}}
		if provider != nil {
			ports := interfacePorts(provider, i)
			if ports == nil {
				n.refused = append(n.refused, *refusal.New(refusal.NoPortForPolicy, "dependencies."+d.Name, "The interface "+cmp.Or(i, "of any name")+" of "+name+
					" declares no port, so no NetworkPolicy lets "+svc+" reach it in "+n.in.Environment+": give it a port in "+name+"'s interfaces[]"))
				continue
			}
			rule["ports"] = ports
		}
		n.policy(EdgeID(svc, name, i), nil, []any{rule}, svc, "to", name, i)
	}
}

// interfacePorts are the ports of provider's interface iface (of every
// interface with one when iface is empty), each once; nil for none.
func interfacePorts(provider *contract.Contract, iface string) []any {
	var out []any
	for _, i := range provider.Interfaces {
		if p := port(i.Port, ""); i.Port > 0 && (iface == "" || i.Name == iface) && !slices.ContainsFunc(out, func(o any) bool { return same(o, p) }) {
			out = append(out, p)
		}
	}
	return out
}

// external adds the egress to an external dependency's cidrs. With none it
// is NoEgressTarget, unless the CNI enforces FQDN policies: then the
// egress is that policy's to write (EgressUnenforceable).
func (n *network) external(d contract.Dependency) {
	svc := n.in.Service.Service.Name
	at := "dependencies." + d.Name
	switch {
	case len(d.CIDRs) > 0:
		var to []any
		for _, cidr := range d.CIDRs {
			to = append(to, map[string]any{"ipBlock": map[string]any{"cidr": cidr}})
		}
		n.policy(EdgeID(svc, d.Name, ""), nil, []any{map[string]any{"to": to}}, svc, "to", d.Name)
	case n.in.FQDN:
		n.notes = append(n.notes, Note{Code: refusal.EgressUnenforceable, Path: at, Message: "the egress of " + svc + " to " + d.Name +
			" in " + n.in.Environment + " is the CNI's FQDN policy to allow: Pacto renders none for it", Next: "write the CNI's FQDN policy, or list the dependency's cidrs"})
	default:
		n.refused = append(n.refused, *refusal.New(refusal.NoEgressTarget, at, "the external dependency "+d.Name+" names no cidrs and the cluster reports no CNI "+
			"that enforces FQDN policies, so "+n.in.Environment+" denies every call "+svc+" makes to it: list its address ranges in dependencies[].cidrs"))
	}
}

// use adds the egress of data configuration cfg to where each of its uses
// sends (an otel-collector's backend: the shared gateway's proxy on the
// port it serves), in any namespace.
func (n *network) use(cfg contract.Configuration) {
	svc := n.in.Service.Service.Name
	var egress []any
	for _, s := range n.in.Sends[cfg.Name] {
		egress = append(egress, map[string]any{"to": []any{n.podsOf(map[string]string{LabelService: s.Service})}, "ports": []any{port(s.Port, "")}})
	}
	if egress != nil {
		n.policy(ConfigID(svc, cfg.Name), nil, egress, svc, "uses", cfg.Name)
	}
}

// route adds the ingress of route cfg: from the pods of the service its
// first use names, the gateway it routes through (any pod for a route with
// its own Gateway) on the port of the
// interface it names, else its port value; NoPortForPolicy with neither.
func (n *network) route(cfg contract.Configuration) {
	c, svc := n.in.Service, n.in.Service.Service.Name
	name, _ := cfg.Values["interface"].(string)
	p := 0
	if i := slices.IndexFunc(c.Interfaces, func(i contract.Interface) bool { return i.Name == name }); i >= 0 {
		p = c.Interfaces[i].Port
	}
	if v, ok := cfg.Values["port"].(float64); ok && p == 0 {
		p = int(v)
	}
	if v, ok := cfg.Values["port"].(int); ok && p == 0 {
		p = v
	}
	if p == 0 {
		n.refused = append(n.refused, *refusal.New(refusal.NoPortForPolicy, "configurations."+cfg.Name+".values.interface", "route "+cfg.Name+
			" names no interface with a port, so no NetworkPolicy can let its gateway reach "+svc+" in "+n.in.Environment+": name an interface with a port"))
		return
	}
	peer := map[string]any{"namespaceSelector": map[string]any{}}
	if gw := usedServices(cfg, n.in.Uses[cfg.Name]); len(gw) > 0 {
		peer = n.podsOf(map[string]string{LabelService: gw[0]})
	}
	n.policy(RouteID(svc, cfg.Name), []any{map[string]any{"from": []any{peer}, "ports": []any{port(p, "")}}}, nil, svc, "route", cfg.Name)
}

// data adds the egress of data configuration cfg to e, the endpoint of the
// adapter that serves it: its pods or address range on its port. With no
// port it is NoPortForPolicy; with no pods or range the port is allowed to
// any destination (EgressUnenforceable).
func (n *network) data(cfg contract.Configuration, e producer.Endpoint) {
	svc := n.in.Service.Service.Name
	if e.Port == 0 {
		n.refused = append(n.refused, *refusal.New(refusal.NoPortForPolicy, "configurations."+cfg.Name, "the adapter that serves "+cfg.Name+" in "+n.in.Environment+
			" names no port in outputs.endpoint and its interface no network port, so no NetworkPolicy can let "+svc+" reach it"))
		return
	}
	rule := map[string]any{"ports": []any{port(e.Port, e.Protocol)}}
	switch {
	case len(e.Selector) > 0:
		rule["to"] = []any{map[string]any{"podSelector": map[string]any{"matchLabels": anyMap(e.Selector)}}} // the adapter's pods of the claim's own namespace
	case e.CIDR != "":
		rule["to"] = []any{map[string]any{"ipBlock": map[string]any{"cidr": e.CIDR}}}
	default:
		n.notes = append(n.notes, Note{Code: refusal.EgressUnenforceable, Path: "configurations." + cfg.Name, Message: "the adapter that serves " + cfg.Name +
			" names no pods or address range, so the egress of " + svc + fmt.Sprintf(" on port %d goes to any destination in ", e.Port) + n.in.Environment,
			Next: "give the adapter's outputs.endpoint a selector or a cidr"})
	}
	n.policy(ConfigID(svc, cfg.Name), nil, []any{rule}, svc, "to", cfg.Name)
}

// ReadFile reads file of the bundle ref names; nil data for a file the
// bundle does not hold.
type ReadFile func(ref, file string) ([]byte, error)

// ReadService reads the contract of the service a use names, published
// beside the one whose network is read.
type ReadService func(name string) (*contract.Contract, error)

// ReadNetwork is the input of c's NetworkPolicies in env: the contract of
// each provider a dependency names by ref, the slots of each
// configuration's offering schema and whether it is a route, and for each
// configuration that is no route, the endpoint of the adapter that serves
// it there (the offering's adapter for env and the configuration's class),
// its port and protocol the interface's network when the adapter names no
// port. A configuration whose offering binds no adapter, or whose adapter
// names no endpoint, makes no egress; each use of a configuration that is
// no route sends where sendsTo reads, the used service read by service.
// What could not be read is a note: its egress is not rendered. A reference with no digest is never read
// (BlockRefNotPinned), so a plan and the promoter, which reads tags, render
// the same policies from the same contract.
func ReadNetwork(c *contract.Contract, env string, read ReadFile, service ReadService) (NetworkInput, []Note) {
	read = pinnedOnly(read)
	in := NetworkInput{Service: c, Environment: env, Providers: map[string]*contract.Contract{}, Endpoints: map[string]producer.Endpoint{}, Uses: map[string][]schemax.Slot{},
		Routes: map[string]bool{}, Sends: map[string][]Send{}}
	var notes []Note
	for _, d := range c.Dependencies {
		if d.External || d.Ref == "" {
			continue
		}
		p, err := contractAt(read, d.Ref)
		if err != nil {
			notes = append(notes, Note{Code: refusal.EgressUnenforceable, Path: "dependencies." + d.Name, Message: "the provider " + d.Name + " was not read (" + err.Error() +
				"), so the egress of " + c.Service.Name + " to its pods in " + env + " goes on every port", Next: "pin the dependency by digest and plan again"})
			continue
		}
		in.Providers[d.Name] = p
	}
	for _, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		slots, isRoute := offeringSlots(cfg, read)
		if slots != nil {
			in.Uses[cfg.Name] = slots
		}
		if isRoute {
			in.Routes[cfg.Name] = true
			continue
		}
		for _, s := range slots {
			v, set := s.Value(cfg.Values).(string)
			if !set || s.Kind != schemax.SlotUse {
				continue
			}
			send, err := sendsTo(v, s.Serves, read, service, maxRouteHops)
			if err != nil {
				notes = append(notes, Note{Code: refusal.EgressUnenforceable, Path: "configurations." + cfg.Name + ".values." + s.Path, Message: "where " + v + " receives " + s.Serves +
					" in " + env + " was not read (" + err.Error() + "), so no egress to it is rendered", Next: "publish " + v + " with its configurations pinned by digest and plan again"})
				continue
			}
			in.Sends[cfg.Name] = append(in.Sends[cfg.Name], send)
		}
		e, err := endpointOf(cfg, env, read)
		if err != nil {
			notes = append(notes, Note{Code: refusal.EgressUnenforceable, Path: "configurations." + cfg.Name, Message: "the endpoint of " + cfg.Name + " in " + env +
				" was not read (" + err.Error() + "), so no egress to it is rendered", Next: "pin the offering and its adapters by digest and plan again"})
			continue
		}
		if e != nil {
			in.Endpoints[cfg.Name] = *e
		}
	}
	return in, notes
}

// offeringSlots are the slots of the schema of the offering configuration
// cfg takes values for and whether that schema is a route's (a root
// property closed with x-pacto-interface), nil when it cannot be read: such
// a configuration reads as no route, and its endpoint read reports what
// failed.
func offeringSlots(cfg contract.Configuration, read ReadFile) ([]schemax.Slot, bool) {
	offering, err := contractAt(read, cfg.Ref)
	if err != nil {
		return nil, false
	}
	sel, code, _ := validation.SelectConfiguration(cfg, offering)
	if code != "" || sel.Schema == "" {
		return nil, false
	}
	data, err := read(cfg.Ref, path.Clean(sel.Schema))
	if err != nil {
		return nil, false
	}
	doc, _ := schemax.Parse(data, sel.Schema)
	return schemax.Slots(doc), len(schemax.InterfaceSiblings(doc)) > 0
}

// maxRouteHops bounds the routes sendsTo follows, so a route whose use
// leads back to itself ends.
const maxRouteHops = 4

// sendsTo is where the use value v of a slot naming serves sends: the pods
// of the service it names, on the port its configuration that serves
// serves on; when that configuration serves through a route
// (serves[].route names one of its sibling configurations), where that
// route's first use sends instead: the gateway it is attached to and the
// port that gateway serves on. One path for every environment, with no
// in-cluster shortcut to the used service's pods.
func sendsTo(v, serves string, read ReadFile, service ReadService, hops int) (Send, error) {
	u, err := ParseUseValue(v)
	if err != nil {
		return Send{}, err
	}
	c, err := service(u.Service)
	if err != nil {
		return Send{}, err
	}
	for _, cfg := range c.Configurations {
		s, ok := servedAt(read, cfg.Ref, serves)
		switch {
		case !ok || u.Configuration != "" && cfg.Name != u.Configuration:
			continue
		case s.Route == "":
			return Send{Service: u.Service, Port: s.Port}, nil
		case hops == 0:
			return Send{}, fmt.Errorf("%s routes %s through more than %s", u.Service, serves, words.Count(maxRouteHops, "route", "routes"))
		}
		name, _ := valueAt(cfg.Values, strings.Split(s.Route, "."))
		i := slices.IndexFunc(c.Configurations, func(r contract.Configuration) bool { return r.Name == name })
		if i < 0 {
			return Send{}, fmt.Errorf("%s/%s names no configuration of %s at %s", u.Service, cfg.Name, u.Service, s.Route)
		}
		route := c.Configurations[i]
		slots, _ := offeringSlots(route, read)
		for _, rs := range slots {
			if rv, set := rs.Value(route.Values).(string); set && rs.Kind == schemax.SlotUse {
				return sendsTo(rv, rs.Serves, read, service, hops-1)
			}
		}
		return Send{}, fmt.Errorf("the route %s of %s uses no service to send through", route.Name, u.Service)
	}
	return Send{}, fmt.Errorf("%s holds no configuration that serves %s", u.String(), serves)
}

// servedAt is the serves entry named serves of the canonical interface ref
// resolves to: the interface itself, or the one the offering it names
// implements; false for none or a ref that does not read.
func servedAt(read ReadFile, ref, serves string) (contract.InterfaceServe, bool) {
	for range 2 {
		c, err := contractAt(read, ref)
		switch {
		case err != nil:
			return contract.InterfaceServe{}, false
		case c.Interface != nil:
			i := slices.IndexFunc(c.Interface.Serves, func(s contract.InterfaceServe) bool { return s.Name == serves })
			if i < 0 {
				return contract.InterfaceServe{}, false
			}
			return c.Interface.Serves[i], true
		case c.Service.Implements == nil:
			return contract.InterfaceServe{}, false
		}
		ref = c.Service.Implements.Ref
	}
	return contract.InterfaceServe{}, false
}

// pinnedOnly is read refusing a reference that names no digest.
func pinnedOnly(read ReadFile) ReadFile {
	return func(ref, file string) ([]byte, error) {
		if ParseRef(ref).Digest == "" {
			return nil, refusal.New(refusal.BlockRefNotPinned, ref, "The reference "+ref+" names no digest, so what it resolves to may change")
		}
		return read(ref, file)
	}
}

// endpointOf is the endpoint of the adapter that serves cfg in env, nil
// when its offering binds no adapter or the adapter names none.
func endpointOf(cfg contract.Configuration, env string, read ReadFile) (*producer.Endpoint, error) {
	offering, err := bindingAt(read, cfg.Ref)
	if err != nil || !offering.Implementing() {
		return nil, err
	}
	class, _ := cfg.Values[schemax.ClassProperty].(string)
	ref, _ := offering.AdapterFor(env, class)
	adapter, err := bindingAt(read, ref)
	if err != nil || adapter.Outputs.Endpoint == nil {
		return nil, err
	}
	e := *adapter.Outputs.Endpoint
	if e.Port == 0 {
		net, err := interfaceNetwork(read, ref)
		if err != nil {
			return nil, err
		}
		e.Port, e.Protocol = net.Port, cmp.Or(e.Protocol, net.Protocol)
	}
	return &e, nil
}

// bindingAt is the producers file of the bundle ref names.
func bindingAt(read ReadFile, ref string) (producer.Binding, error) {
	data, err := read(ref, ProducersFile)
	if err != nil {
		return producer.Binding{}, err
	}
	return producer.ParseBinding(data)
}

// interfaceNetwork is the network of the canonical interface the adapter
// ref names implements; zero when it names none.
func interfaceNetwork(read ReadFile, ref string) (contract.InterfaceNetwork, error) {
	adapter, err := contractAt(read, ref)
	if err != nil || adapter.Service.Implements == nil {
		return contract.InterfaceNetwork{}, err
	}
	iface, err := contractAt(read, adapter.Service.Implements.Ref)
	if err != nil || iface.Interface == nil || iface.Interface.Network == nil {
		return contract.InterfaceNetwork{}, err
	}
	return *iface.Interface.Network, nil
}

// contractAt is the contract of the bundle ref names.
func contractAt(read ReadFile, ref string) (*contract.Contract, error) {
	data, err := read(ref, "pacto.yaml")
	if err != nil {
		return nil, err
	}
	return contract.Parse(bytes.NewReader(data))
}

// PodLabels are the labels the pods of in's service carry where its
// environment denies by default: its service label, the one its gateway
// and providers select, and ToLabel of each interface it requires of each
// provider it depends on.
func PodLabels(in NetworkInput) map[string]string {
	out := map[string]string{LabelService: in.Service.Service.Name}
	for _, d := range in.Service.Dependencies {
		if d.External {
			continue
		}
		for _, i := range requiredInterfaces(d) {
			out[ToLabel(in.providerName(d), i)] = "true"
		}
	}
	return out
}

// podKinds are the workload kinds whose pod template PodLabelPatches
// labels, with their API group version.
// ponytail: a Job's pod template cannot change once it runs, so a Job a
// release already ran keeps its labels until the chart replaces it.
var podKinds = [][2]string{{"apps/v1", "Deployment"}, {"apps/v1", "StatefulSet"}, {"apps/v1", "DaemonSet"}, {"batch/v1", "Job"}, {"batch/v1", "CronJob"}}

// PodLabelPatches are the kustomize patches that add labels to the pod
// template of every workload a chart or manifests render, a CronJob's
// under its job template: a Flux HelmRelease's
// postRenderers[].kustomize.patches and a Kustomization's patches take
// them as they are.
func PodLabelPatches(labels map[string]string) []any {
	var out []any
	for _, k := range podKinds {
		spec := map[string]any{"template": map[string]any{"metadata": map[string]any{"labels": anyMap(labels)}}}
		if k[1] == "CronJob" {
			spec = map[string]any{"jobTemplate": map[string]any{"spec": spec}}
		}
		patch, _ := json.Marshal(map[string]any{"apiVersion": k[0], "kind": k[1], "metadata": map[string]any{"name": "pacto-pod-labels"}, "spec": spec}) // plain data
		out = append(out, map[string]any{"target": map[string]any{"kind": k[1]}, "patch": string(patch)})
	}
	return out
}

// Flow is one call the installation observed from one service to another,
// on Port (0 when unknown), in Environment ("" when unknown); Declared says
// a contract declares it.
type Flow struct {
	From, To    string
	Port        int
	Environment string
	Declared    bool
}

// flowsIn are the flows that may have run in environment: those observed
// there and those whose environment is unknown.
func flowsIn(flows []Flow, environment string) []Flow {
	var out []Flow
	for _, f := range flows {
		if f.Environment == "" || f.Environment == environment {
			out = append(out, f)
		}
	}
	return out
}

// String is f as a would-be-denied finding reads it: checkout to
// ledger:9090.
func (f Flow) String() string {
	if f.Port > 0 {
		return fmt.Sprintf("%s to %s:%d", f.From, f.To, f.Port)
	}
	return f.From + " to " + f.To
}

// WouldDeny is the would-be-denied preview at at: each of flows denied
// says is WouldDenyObservedFlow; with no observation read, the preview is
// a note that the list is partial.
func WouldDeny(flows []Flow, read bool, at string, denied func(Flow) bool) ([]refusal.Refusal, []Note) {
	if !read {
		return nil, []Note{{Code: refusal.WouldDenyObservedFlow, Path: at, Message: "no calls were observed here, so the list of calls default deny would deny is partial",
			Next: "read the fleet with a runtime source, then plan again"}}
	}
	var out []refusal.Refusal
	for _, f := range flows {
		if f.From != f.To && denied(f) {
			out = append(out, *refusal.New(refusal.WouldDenyObservedFlow, at, "would be denied: "+f.String()+
				": no contract declares this call: declare the dependency in "+f.From+"'s contract"))
		}
	}
	return out, nil
}

// deniedBy is what the NetworkPolicies of c deny of the flows observed:
// a call c makes to a service it declares no dependency on, and a call to
// c no contract declares.
func deniedBy(c *contract.Contract) func(Flow) bool {
	svc := c.Service.Name
	deps := map[string]bool{}
	for _, d := range c.Dependencies {
		deps[d.Name] = true
	}
	return func(f Flow) bool { return f.From == svc && !deps[f.To] || f.To == svc && !f.Declared }
}

// planNetwork adds to p what default deny renders and refuses: for a
// service, the NetworkPolicies of each environment it declares whose
// placement denies by default, what they cannot render and the observed
// calls they would deny;
// for a ladder, the observed calls default deny would deny in each
// environment it turns it on in. With no platform map read nothing denies
// by default.
func (k *Kernel) planNetwork(ctx context.Context, p *Plan) {
	f := k.facts(ctx)
	switch {
	case f.Map == nil:
	case p.Kind == KindService:
		k.serviceNetwork(ctx, p, f)
	case p.Kind == KindLadder:
		ladderDeny(p, f)
	}
}

// serviceNetwork is planNetwork for the service p plans.
func (k *Kernel) serviceNetwork(ctx context.Context, p *Plan, f Facts) {
	c := declaredContract(*p)
	c.Service.Name = cmp.Or(c.Service.Name, p.Name)
	read := func(ref, file string) ([]byte, error) {
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(ref)))
		if r != nil {
			return nil, r
		}
		return b.Files[file], nil
	}
	service := k.readService(ctx, serviceRegistry(*p))
	for _, e := range c.Environments {
		if !f.Map.Denies(e.Name) {
			continue
		}
		in, notes := ReadNetwork(c, e.Name, read, service)
		in.FQDN = f.FQDNEgress
		objs, refused, more := Network(in)
		denied, partial := WouldDeny(flowsIn(f.Flows, e.Name), f.FlowsRead, "environments."+e.Name, deniedBy(c))
		p.Render = append(p.Render, objs...)
		p.Refusals = slices.Concat(p.Refusals, refused, denied)
		p.Notes = slices.Concat(p.Notes, notes, more, partial)
	}
}

// readService reads a service of registry at the head of its
// repository, as a use resolves it.
func (k *Kernel) readService(ctx context.Context, registry string) ReadService {
	return func(name string) (*contract.Contract, error) {
		repo := repoOf(KindService, registry, name)
		head, err := k.o.Registry.Head(ctx, repo)
		switch {
		case err != nil:
			return nil, err
		case head == "":
			return nil, fmt.Errorf("%s holds no published revision", repo)
		}
		b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head})
		if r != nil {
			return nil, r
		}
		return contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	}
}

// ladderDeny is planNetwork for the ladder p plans: in each environment
// whose limits turn defaultDeny on, every observed call no contract
// declares would be denied: each call observed there, or where it ran is
// unknown.
func ladderDeny(p *Plan, f Facts) {
	var values map[string]any
	_ = yaml.Unmarshal(p.Declarations, &values) // the document plan marshalled them
	next, _ := ParsePlatformMap(values)
	for _, e := range next.Environments {
		if next.Denies(e.Name) && !f.Map.Denies(e.Name) {
			denied, partial := WouldDeny(flowsIn(f.Flows, e.Name), f.FlowsRead, "environments."+e.Name+".limits.defaultDeny", func(fl Flow) bool { return !fl.Declared })
			p.Refusals, p.Notes = append(p.Refusals, denied...), append(p.Notes, partial...)
		}
	}
}
