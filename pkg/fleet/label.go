package fleet

import (
	"regexp"
	"strings"
)

// rawID matches a raw identifier no label shows: a cluster uid and a long
// content digest.
var rawID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f-]*|sha256:[0-9a-f]{12,}`)

// DisplayLabel is the label a person reads for ref: its own label, else one
// derived from its key (a target's namespace and name, a service's name, a
// revision's service), with every cluster uid cut to its first 8 characters
// and every long digest to its first 7. The key stays in ref for tooltips and
// copy controls.
func DisplayLabel(ref EntityRef) string {
	label := ref.Label
	if label == "" {
		label = keyLabel(ref)
	}
	return rawID.ReplaceAllStringFunc(label, func(id string) string {
		if digest, ok := strings.CutPrefix(id, "sha256:"); ok {
			return "sha256:" + digest[:7]
		}
		return id[:8]
	})
}

// keyLabel derives a label from ref's key.
func keyLabel(ref EntityRef) string {
	switch ref.Kind {
	case KindTarget:
		if _, scope, _, name, ok := ParseTargetKey(TargetKey(ref.Key)); ok {
			return strings.TrimPrefix(scope+" / "+name, " / ")
		}
	case KindService:
		_, name := ParseServiceKey(ServiceKey(ref.Key))
		return name
	case KindRevision:
		svc, _, _ := strings.Cut(ref.Key, "@")
		_, name := ParseServiceKey(ServiceKey(svc))
		return name
	}
	return ref.Key
}
