package producer

import (
	"fmt"
	"maps"
	"reflect"
	"slices"

	"gopkg.in/yaml.v3"
)

// Patch is the YAML mapping document raw, whose decoded value is before,
// changed only where after differs from before, so every comment and the
// layout of what did not change stay byte for byte: a mapping recurses, a
// list that only gained entries at its end or only lost entries keeps the
// nodes of the entries it kept, anything else is replaced whole, and a key
// only before has is dropped. A key only after has is added before the
// first key that comes later in order (order lists top-level keys), else
// at the end. An after equal to before is raw itself.
func Patch(raw []byte, before, after map[string]any, order []string) ([]byte, error) {
	if reflect.DeepEqual(before, after) {
		return raw, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	if err := patchMapping(doc.Content[0], before, after, order); err != nil {
		return nil, err
	}
	return encodeYAML(&doc)
}

// patchMapping changes the mapping node m, decoded as before, into after.
func patchMapping(m *yaml.Node, before, after map[string]any, order []string) error {
	if m.Kind != yaml.MappingNode {
		return fmt.Errorf("a %v node is no mapping", m.Kind)
	}
	for _, k := range slices.Sorted(maps.Keys(before)) {
		if _, ok := after[k]; !ok {
			if _, err := setYAMLKey(m, k, true, nil); err != nil {
				return err
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(after)) {
		old, had := before[k]
		v := after[k]
		if had && reflect.DeepEqual(old, v) {
			continue
		}
		at := keyIndex(m, k)
		if at < 0 {
			if err := addKey(m, k, v, order); err != nil {
				return err
			}
			continue
		}
		if err := patchValue(m.Content[at+1], old, v, func(n *yaml.Node) { m.Content[at+1] = n }); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	return nil
}

// patchValue changes the node n, decoded as old, into v; replace swaps n
// for a new node.
func patchValue(n *yaml.Node, old, v any, replace func(*yaml.Node)) error {
	om, ok1 := old.(map[string]any)
	vm, ok2 := v.(map[string]any)
	if ok1 && ok2 && n.Kind == yaml.MappingNode {
		return patchMapping(n, om, vm, nil)
	}
	ol, ok1 := old.([]any)
	vl, ok2 := v.([]any)
	if ok1 && ok2 && n.Kind == yaml.SequenceNode && len(n.Content) == len(ol) {
		if kept := subsequence(ol, vl); kept != nil {
			var left []*yaml.Node
			for i, c := range n.Content {
				if kept[i] {
					left = append(left, c)
				}
			}
			n.Content = left
			return nil
		}
		if len(vl) > len(ol) && reflect.DeepEqual(ol, vl[:len(ol)]) {
			for _, x := range vl[len(ol):] {
				c, err := valueNode(x)
				if err != nil {
					return err
				}
				n.Content = append(n.Content, c)
			}
			return nil
		}
	}
	c, err := valueNode(v)
	if err != nil {
		return err
	}
	replace(c)
	return nil
}

// subsequence is, for each entry of before, whether after keeps it, when
// after is before with entries removed and nothing else; nil otherwise.
func subsequence(before, after []any) []bool {
	if len(after) >= len(before) {
		return nil
	}
	kept := make([]bool, len(before))
	j := 0
	for i := range before {
		if j < len(after) && reflect.DeepEqual(before[i], after[j]) {
			kept[i] = true
			j++
		}
	}
	if j != len(after) {
		return nil
	}
	return kept
}

// addKey sets k to v in m, a new key placed by order.
func addKey(m *yaml.Node, k string, v any, order []string) error {
	if _, err := setYAMLKey(m, k, true, v); err != nil || v == nil {
		return err
	}
	at := keyIndex(m, k)
	rank := slices.Index(order, k)
	if rank < 0 || at != len(m.Content)-2 {
		return nil
	}
	for j := 0; j < at; j += 2 {
		if r := slices.Index(order, m.Content[j].Value); r > rank {
			pair := slices.Clone(m.Content[at:])
			m.Content = slices.Insert(slices.Delete(m.Content, at, at+2), j, pair...)
			return nil
		}
	}
	return nil
}

// keyIndex is the index of key k in the mapping m, -1 when absent.
func keyIndex(m *yaml.Node, k string) int {
	for j := 0; j+1 < len(m.Content); j += 2 {
		if m.Content[j].Value == k {
			return j
		}
	}
	return -1
}

// valueNode is v as a YAML node.
func valueNode(v any) (*yaml.Node, error) {
	n := &yaml.Node{}
	return n, n.Encode(v)
}
