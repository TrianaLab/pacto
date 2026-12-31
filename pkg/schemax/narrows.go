package schemax

import (
	"fmt"
	"maps"
	"slices"
)

// Narrows names, sorted, every path of overlay that would widen the
// publisher's parameter space or mislead a reader about it; none means
// the overlay only narrows. Checked against allOf[publisher, overlay], an
// overlay can only refuse more values, so these rules keep its text
// honest: a property, patternProperties entry or additionalProperties the
// publisher node lacks, a field marked tunable where the publisher's tier
// (TierAt) is contract (untiered reads contract), a required list that
// drops one of the publisher's, and a default that the publisher node or
// the overlay node refuses (accepts is validation.ValueAccepted; schemax
// compiles nothing). An overlay past the size bounds returns the breach
// alone (CheckBounds), before any walk. Paths start at "schema" as
// OpenPaths spells them.
// ponytail: an overlay's allOf, anyOf and oneOf members are not compared
// with the publisher: they only narrow; walk them if one ever misleads.
func Narrows(publisher, overlay any, accepts func(node map[string]any, v any) bool) []string {
	if breach := CheckBounds(overlay); breach != nil {
		return breach
	}
	n := narrowing{root: publisher, accepts: accepts}
	pub, _ := publisher.(map[string]any)
	ov, _ := overlay.(map[string]any)
	n.node(pub, ov, nil, "schema")
	slices.Sort(n.out)
	return n.out
}

// narrowing is one Narrows walk: the publisher's root (for TierAt), the
// value judge and the paths found.
type narrowing struct {
	root    any
	accepts func(node map[string]any, v any) bool
	out     []string
}

// node compares the overlay node ov with the publisher node pub at path;
// fields are the property names from the root, as TierAt follows them.
func (n *narrowing) node(pub, ov map[string]any, fields []string, path string) {
	if ov[TierKeyword] == TierTunable {
		if tier, _ := TierAt(n.root, fields); tier == TierContract {
			n.out = append(n.out, path+"."+TierKeyword)
		}
	}
	if req, set := ov["required"].([]any); set {
		pubReq, _ := pub["required"].([]any)
		for _, r := range pubReq {
			if !slices.Contains(req, r) {
				n.out = append(n.out, path+".required."+fmt.Sprint(r))
			}
		}
	}
	if d, has := ov["default"]; has && (!n.accepts(pub, d) || !n.accepts(ov, d)) {
		n.out = append(n.out, path+".default")
	}
	n.named(pub, ov, "properties", fields, path)
	n.named(pub, ov, "patternProperties", fields, path)
	n.additional(pub, ov, fields, path)
	if items, ok := ov["items"].(map[string]any); ok {
		pubItems, _ := pub["items"].(map[string]any)
		n.node(pubItems, items, fields, path+".items")
	}
}

// named compares each subschema the overlay names under key (properties
// or patternProperties) with the publisher's of that name, and names each
// one the publisher lacks.
func (n *narrowing) named(pub, ov map[string]any, key string, fields []string, path string) {
	subs, _ := ov[key].(map[string]any)
	pubSubs, _ := pub[key].(map[string]any)
	for name, sub := range subs {
		pubSub, ok := pubSubs[name].(map[string]any)
		if !ok {
			n.out = append(n.out, path+"."+key+"."+name)
			continue
		}
		ovSub, _ := sub.(map[string]any)
		next := fields
		if key == "properties" {
			next = append(slices.Clone(fields), name)
		}
		n.node(pubSub, ovSub, next, path+"."+key+"."+name)
	}
}

// additional compares the overlay's additionalProperties with the
// publisher's: false always narrows, a schema narrows a publisher schema
// (compared in turn), and anything else widens a publisher that closes
// its node.
func (n *narrowing) additional(pub, ov map[string]any, fields []string, path string) {
	add, set := ov["additionalProperties"]
	if !set || add == false {
		return
	}
	pubAdd, pubSet := pub["additionalProperties"]
	if pubSchema, ok := pubAdd.(map[string]any); ok {
		if ovSchema, ok := add.(map[string]any); ok {
			n.node(pubSchema, ovSchema, fields, path+".additionalProperties")
			return
		}
	}
	if pubSet && pubAdd != true {
		n.out = append(n.out, path+".additionalProperties")
	}
}

// Overlaid is the publisher's parameters pub narrowed by the overlay ov:
// each keyword the overlay sets replaces the publisher's at the same node,
// properties and items are narrowed in turn, and required lists join.
// Judged after pub itself, every keyword of both is applied: allOf. A
// property only the overlay names is left out (Narrows refuses it). An
// import overlay and an offering's overlay (D2) narrow through it alike.
func Overlaid(pub, ov map[string]any) map[string]any {
	out := maps.Clone(pub)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range ov {
		pubSub, _ := pub[k].(map[string]any)
		ovSub, _ := v.(map[string]any)
		switch {
		case k == "properties" && pubSub != nil:
			props := maps.Clone(pubSub)
			for name, sub := range ovSub {
				p, ok := pubSub[name].(map[string]any)
				o, _ := sub.(map[string]any)
				if ok {
					props[name] = Overlaid(p, o)
				}
			}
			out[k] = props
		case k == "items" && pubSub != nil && ovSub != nil:
			out[k] = Overlaid(pubSub, ovSub)
		case k == "required":
			req, _ := pub[k].([]any)
			add, _ := v.([]any)
			for _, r := range add {
				if !slices.Contains(req, r) {
					req = append(slices.Clone(req), r)
				}
			}
			if req != nil {
				out[k] = req
			}
		default:
			out[k] = v
		}
	}
	return out
}
