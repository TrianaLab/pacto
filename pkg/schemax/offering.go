package schemax

import (
	"regexp"
	"slices"
	"strconv"

	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TierKeyword marks how far a consumer may change a field of an offering's
// configuration schema per environment. Its value is TierTunable or
// TierContract; JSON Schema validation ignores it.
const TierKeyword = "x-pacto-tier"

// HiddenKeyword, set true by an offering's overlay (D2) on a field, keeps
// the field from the teams that claim the offering: it takes its default,
// and a value set for it is refused (ParameterHidden). JSON Schema
// validation ignores it.
const HiddenKeyword = "x-pacto-hidden"

// The tiers of an offering's configuration field.
const (
	TierContract = "contract" // set once for every environment
	TierTunable  = "tunable"  // may change per environment, within the schema's bounds
)

// ClassProperty is the configuration property whose enum lists the classes
// (Composition names) an offering provisions.
const ClassProperty = "class"

// BackendProperty is the route property a part route's rendered values
// gain: the claim of the head whose serves[].route names the route, the
// name it serves and that name's port. A route offering that a serves
// entry may name declares it.
const BackendProperty = "backend"

// Tier is node's own tier: TierTunable only when node declares exactly
// "tunable", TierContract otherwise (absent or unknown values close).
func Tier(node map[string]any) string {
	if node[TierKeyword] == TierTunable {
		return TierTunable
	}
	return TierContract
}

// TierAt is the tier of the field at path in the configuration schema doc,
// following properties.<segment> from the root. The nearest node on the way
// that declares TierKeyword decides, the field itself included; declared is
// false when none does, and the tier is TierContract then. A segment the
// schema does not name in properties (an array item or an
// additionalProperties value) is part of the deepest node reached. A node
// that uses $ref, oneOf, anyOf or allOf is TierContract and undeclared: the
// tier sits behind a reference Pacto does not follow. An allOf whose members
// only hold rules (if, then, else) is no such reference: it is how a schema
// carries more than one coded rule (RefusalKeyword) on a node.
//
// ponytail: no $ref resolution, so a ref'd tunable field reads contract (the
// safe direction); follow local refs if an offering needs them.
func TierAt(doc any, path []string) (tier string, declared bool) {
	tier = TierContract
	node, _ := doc.(map[string]any)
	for i := 0; node != nil; i++ {
		for _, k := range []string{"$ref", "oneOf", "anyOf", "allOf"} {
			if v, ok := node[k]; ok && (k != "allOf" || !onlyRules(v)) {
				return TierContract, false
			}
		}
		if _, ok := node[TierKeyword]; ok {
			tier, declared = Tier(node), true
		}
		if i == len(path) {
			break
		}
		props, _ := node["properties"].(map[string]any)
		node, _ = props[path[i]].(map[string]any)
	}
	return tier, declared
}

// NodeAt is the node of the schema doc at path, following
// properties.<segment> at each step, or items for a list index the
// properties do not name; nil when the schema does not name it.
func NodeAt(doc any, path []string) map[string]any {
	node, _ := doc.(map[string]any)
	for _, seg := range path {
		props, _ := node["properties"].(map[string]any)
		next, named := props[seg].(map[string]any)
		if _, err := strconv.ParseUint(seg, 10, 0); !named && err == nil {
			next, _ = node["items"].(map[string]any)
		}
		node = next
	}
	return node
}

// onlyRules is an allOf whose members hold nothing but if, then and else
// (and their description): conditions on values, never a field's tier.
func onlyRules(allOf any) bool {
	members, _ := allOf.([]any)
	for _, m := range members {
		node, ok := m.(map[string]any)
		if !ok {
			return false
		}
		for k := range node {
			if !slices.Contains([]string{"if", "then", "else", "description", "$comment"}, k) {
				return false
			}
		}
	}
	return len(members) > 0
}

// AllowedKeyword closes a string field of an offering's configuration
// schema against a list of the installation its environment targets: the
// value must be in the list it names, one of AllowedListNames. JSON Schema
// validation ignores it.
const AllowedKeyword = "x-pacto-allowed"

// The installation lists AllowedKeyword names. A host is allowed when it is
// an allowed domain or under one; issuers, identity providers and models
// match exactly. Models is the model classes an environment's installation
// allows, so a model can be allowed in some environments only, and storage
// locations the backup storage locations it offers.
const (
	AllowedDomains           = "domains"
	AllowedIssuers           = "issuers"
	AllowedIdentityProviders = "identity-providers"
	AllowedModels            = "models"
	AllowedStorageLocations  = "storage-locations"
)

// AllowedListNames are the installation lists, append-only.
var AllowedListNames = []string{AllowedDomains, AllowedIssuers, AllowedIdentityProviders, AllowedModels, AllowedStorageLocations}

// DependencyKeyword names the offering (a slug) another configuration of
// the same consumer must provide: the field's value is that
// configuration's name. JSON Schema validation ignores it.
const DependencyKeyword = "x-pacto-dependency"

// ServiceKeyword, on any property of an offering's schema, names what
// another service must serve (an interface's serves[].name): the value is
// that service's name, a reference across services the block kernel
// resolves and pins by digest in the plan. Slots reads it as a use. JSON
// Schema validation ignores it.
const ServiceKeyword = "x-pacto-service"

// InterfaceKeyword, on a string property, names the sibling numeric
// property the port of the consumer's interface the value names fills:
// the value is one of the consumer's interfaces[] with a port. JSON Schema
// validation ignores it.
const InterfaceKeyword = "x-pacto-interface"

// GRPCRouteOffering is the route offering that sends only to a grpc
// interface; every other route offering (http-route) sends to any
// interface but a grpc one.
const GRPCRouteOffering = "grpc-route"

// RouteFits says a route of offering may send to an interface of
// interfaceType: a gRPC route to a grpc interface, an HTTP route to any
// other.
func RouteFits(offering, interfaceType string) bool {
	return (offering == GRPCRouteOffering) == (interfaceType == "grpc")
}

// BelowKeyword, on a numeric property, names a sibling property its value
// must stay below, each read with its default when unset. JSON Schema
// validation ignores it.
const BelowKeyword = "x-pacto-below"

// RefusalKeyword, on a then subschema, names the refusal code a value that
// fails that subschema gets instead of the generic one; the node's
// description is the next step. Its value is a code of the parameters
// family. JSON Schema validation ignores it.
const RefusalKeyword = "x-pacto-refusal"

// Allowed is the installation list node closes its value against, when it
// names one of AllowedListNames.
func Allowed(node map[string]any) (list string, ok bool) {
	list, _ = node[AllowedKeyword].(string)
	return list, slices.Contains(AllowedListNames, list)
}

// Dependency is the offering slug node's value must name a configuration
// of, when it names a DNS label.
func Dependency(node map[string]any) (offering string, ok bool) {
	offering, _ = node[DependencyKeyword].(string)
	return offering, k8sname.Label(offering)
}

// Service is the name the service node's value names must serve, when
// node declares one as a string.
func Service(node map[string]any) (serves string, ok bool) {
	serves, _ = node[ServiceKeyword].(string)
	return serves, serves != ""
}

// Interface is the sibling property the port of the interface node's value
// names fills, when it names one by a property name.
func Interface(node map[string]any) (sibling string, ok bool) {
	sibling, _ = node[InterfaceKeyword].(string)
	return sibling, propertyName.MatchString(sibling)
}

// InterfaceSiblings are the siblings the root properties of doc closed
// with x-pacto-interface set the port of: a route's schema names one.
func InterfaceSiblings(doc any) []string {
	root, _ := doc.(map[string]any)
	if d, ok := doc.(Doc); ok {
		root = d
	}
	props, _ := root["properties"].(map[string]any)
	var out []string
	for _, node := range props {
		n, _ := node.(map[string]any)
		if sibling, ok := Interface(n); ok {
			out = append(out, sibling)
		}
	}
	return out
}

// Below is the sibling property node's value must stay below, when it names
// one by a property name.
func Below(node map[string]any) (sibling string, ok bool) {
	sibling, _ = node[BelowKeyword].(string)
	return sibling, propertyName.MatchString(sibling)
}

// propertyName is a parameter name a keyword may name.
var propertyName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,62}$`)

// ValidPropertyName reports whether name is a parameter name: a letter, then
// letters or digits, at most 63 characters.
func ValidPropertyName(name string) bool { return propertyName.MatchString(name) }

// Refusal is the code and next step a value failing node gets, when node
// names a code of the parameters family.
func Refusal(node map[string]any) (code refusal.Code, next string, ok bool) {
	s, _ := node[RefusalKeyword].(string)
	code, _ = refusal.Parse(s)
	if !slices.Contains(refusal.CodesOf(refusal.FamilyParameters), code) {
		return "", "", false
	}
	next, _ = node["description"].(string)
	return code, next, true
}

// RestoreKeyword, at the root of an offering's configuration schema, lists
// the restores its producer offers: RestoreSnapshot, a named backup,
// RestorePointInTime, a moment within a continuous log, and
// RestoreNamespace, into another namespace than the backup came from. An
// offering without it keeps no backup a restore operation can bring back.
// JSON Schema validation ignores it.
const RestoreKeyword = "x-pacto-restore"

// The restore sources RestoreKeyword lists.
const (
	RestoreSnapshot    = "snapshot"
	RestorePointInTime = "pointInTime"
	RestoreNamespace   = "namespace"
)

// Restores is the restores doc, an offering's configuration schema,
// lists under RestoreKeyword.
func Restores(doc any) []string {
	m, _ := doc.(map[string]any)
	list, _ := m[RestoreKeyword].([]any)
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok && (s == RestoreSnapshot || s == RestorePointInTime || s == RestoreNamespace) {
			out = append(out, s)
		}
	}
	return out
}

// OwnerKeyword, on a property of an adapter's extensions schema
// (pactoVersion 2.6), says who sets the field: OwnerConsumer (the default)
// in the consumer's values.extensions.<adapter>, or OwnerPlatform only in
// the offering's binding. It is separate from TierKeyword, whose meaning
// stays. JSON Schema validation ignores it.
const OwnerKeyword = "x-pacto-owner"

// The owners OwnerKeyword names.
const (
	OwnerConsumer = "consumer"
	OwnerPlatform = "platform"
)

// Owner is who sets the field node describes: OwnerConsumer when node
// declares no owner. ok is false for a value that is neither owner.
func Owner(node map[string]any) (owner string, ok bool) {
	v, set := node[OwnerKeyword]
	if !set {
		return OwnerConsumer, true
	}
	owner, _ = v.(string)
	return owner, owner == OwnerConsumer || owner == OwnerPlatform
}

// ExtensionsProperty is the one property an interface core reserves: an
// object keyed by adapter key, whose content the core never describes.
// Each adapter's extensions schema validates its own key.
const ExtensionsProperty = "extensions"

// ReservedExtensions reports whether node, a property of a schema root, is
// the reserved extensions property: an object and nothing more than its
// description. OpenPaths reads it closed at the root.
func ReservedExtensions(node any) bool {
	m, _ := node.(map[string]any)
	for k := range m {
		if k != "type" && k != "description" {
			return false
		}
	}
	return m["type"] == "object"
}

// UsesKeyword reports whether doc, a JSON Schema, carries keyword on any
// node, under any key.
func UsesKeyword(doc any, keyword string) bool {
	switch v := doc.(type) {
	case map[string]any:
		for k, sub := range v {
			if k == keyword || UsesKeyword(sub, keyword) {
				return true
			}
		}
	case []any:
		for _, sub := range v {
			if UsesKeyword(sub, keyword) {
				return true
			}
		}
	}
	return false
}

// SecretNode reports whether node marks a secret: writeOnly or of format
// password. Its path never appears in a mismatch, a status or a finding.
func SecretNode(node map[string]any) bool {
	return node["writeOnly"] == true || node["format"] == "password"
}

// SensitivePaths is the dotted path of every property of doc that is
// a SecretNode, following properties from the root and stopping at the first
// sensitive node of each branch, sorted.
func SensitivePaths(doc map[string]any) []string {
	var out []string
	var walk func(node map[string]any, prefix string)
	walk = func(node map[string]any, prefix string) {
		props, _ := node["properties"].(map[string]any)
		for k, v := range props {
			sub, _ := v.(map[string]any)
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			if SecretNode(sub) {
				out = append(out, path)
				continue
			}
			walk(sub, path)
		}
	}
	walk(doc, "")
	slices.Sort(out)
	return out
}
