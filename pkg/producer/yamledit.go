package producer

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// EditBinding is producers with every binding path of set (an offering
// edit path, block.OfferingEditPaths) set, in path order; a null value
// drops the key. implements is the contract's path, so it is skipped.
func EditBinding(producers []byte, set map[string]any) ([]byte, error) {
	var err error
	for _, key := range slices.Sorted(maps.Keys(set)) {
		if key == "implements" {
			continue
		}
		if producers, err = SetYAML(producers, strings.Split(key, "."), set[key]); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return producers, nil
}

// SetYAML is the YAML document raw with the dotted path segs set to v, its
// comments and layout kept; a nil v drops the key, a missing mapping on the
// way is added.
func SetYAML(raw []byte, segs []string, v any) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	m := doc.Content[0]
	for i, seg := range segs {
		if m.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s is no mapping", strings.Join(segs[:i], "."))
		}
		next, err := setYAMLKey(m, seg, i == len(segs)-1, v)
		if err != nil {
			return nil, err
		}
		if next == nil {
			break
		}
		m = next
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// setYAMLKey sets seg of the mapping m: the last segment to v (nil drops it),
// else returns the mapping under seg, added when missing and v is set; nil
// when there is nowhere further to go.
func setYAMLKey(m *yaml.Node, seg string, last bool, v any) (*yaml.Node, error) {
	at := -1
	for j := 0; j+1 < len(m.Content); j += 2 {
		if m.Content[j].Value == seg {
			at = j
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: seg}
	switch {
	case last && v == nil:
		if at >= 0 {
			m.Content = slices.Delete(m.Content, at, at+2)
		}
		return nil, nil
	case last:
		val := &yaml.Node{}
		if err := val.Encode(v); err != nil {
			return nil, err
		}
		if at >= 0 {
			m.Content[at+1] = val
		} else {
			m.Content = append(m.Content, key, val)
		}
		return nil, nil
	case at >= 0:
		return m.Content[at+1], nil
	case v == nil:
		return nil, nil
	}
	child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, key, child)
	return child, nil
}
