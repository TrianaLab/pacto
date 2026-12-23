package block

import "encoding/json"

// passthroughMark (x-pacto-passthrough) marks a node of the settings document another
// validator owns (an upstream chart, Kubernetes): the document declares
// only some of its keys, and the rest go through Helm values.
const passthroughMark = "x-pacto-passthrough"

// SettingsOnly is values (a release's values) without the keys under a
// passthrough node of the settings document that the document does not
// declare: those stay with Helm, never in a settings declaration. Every
// other key is kept, so a plan still refuses one the document does not
// know. values is not changed.
func SettingsOnly(values map[string]any) map[string]any {
	var doc map[string]any
	_ = json.Unmarshal(settingsDocument, &doc) // the embedded document parses (TestSettingsSchemaIsClosed)
	return pruneHelmOnly(doc, values)
}

func pruneHelmOnly(node, values map[string]any) map[string]any {
	props, _ := node["properties"].(map[string]any)
	_, passthrough := node[passthroughMark]
	out := make(map[string]any, len(values))
	for k, v := range values {
		child, declared := props[k].(map[string]any)
		switch sub, isMap := v.(map[string]any); {
		case passthrough && !declared:
			continue
		case declared && isMap:
			out[k] = pruneHelmOnly(child, sub)
		default:
			out[k] = v
		}
	}
	return out
}
