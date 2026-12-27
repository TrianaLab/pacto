package fleet

import (
	"cmp"
	"strings"
)

// attentionDimension is the drill dimension of an attention category: two findings of one dimension of one service are
// one Fix (checks:<service>:<dimension>). The one table: pkg/facts serves it as States attention.dimension and keys
// todo.fix by FixKey.
var attentionDimension = map[string]string{
	"non-compliant": "runtime", "invalid": "contract", "health": "health", "out-of-range": "deps", "undeclared": "deps",
	"unresolved": "deps", "readiness": "readiness", "knowledge": "knowledge", "stale": "evidence", "unknown": "evidence",
	"unowned": "owner", "cluster": "cluster", "lifecycle": "lifecycle", "golden-path": "template", "provisioning": "provisioning",
	"cross-environment": "environments", "vulnerability": "security",
}

// AttentionDimensions is every category the dimension table names, to its dimension.
func AttentionDimensions() map[string]string {
	out := make(map[string]string, len(attentionDimension))
	for k, v := range attentionDimension {
		out[k] = v
	}
	return out
}

// fixKeyEscaper escapes an entity key inside a Fix key: "%" first then ":", the key grammar's one separator, so the key
// reads back whole (findings.ts parseDrill decodes it). A Fix key is no route: whoever puts it in a URL escapes it there.
var fixKeyEscaper = strings.NewReplacer("%", "%25", ":", "%3A")

// fixKey is the key of the Fix an attention item is part of, the one key todo.fix serves its rows by and the dashboard
// lists and opens a Fix by (RC02): an entity that is no service by its kind and escaped key (ent:<kind>:<key>, the key's "%" and ":" escaped), a
// service's out-of-range dependencies by the service (range:<service>), any other finding by its service and dimension
// (checks:<service>:<dimension>). A service is named by its name.
func (q *Query) fixKey(it AttentionItem) string {
	svc := cmp.Or(it.Service, it.Entity.ParentService)
	name := svc
	if sv := q.snap.Services[ServiceKey(svc)]; sv != nil {
		name = sv.Name
	}
	switch {
	case AboutEntity(it):
		return "ent:" + string(it.Entity.Kind) + ":" + fixKeyEscaper.Replace(it.Entity.Key)
	case it.Category == categoryOutOfRange:
		return "range:" + name
	}
	return "checks:" + name + ":" + cmp.Or(attentionDimension[it.Category], it.Category)
}

// AboutEntity reports whether an attention item is about an entity that is no service (an external system, a source, a
// cluster): its Fix is keyed, and its owner read, by that entity, never by a service.
func AboutEntity(it AttentionItem) bool {
	k := it.Entity.Kind
	return it.Service == "" && k != "" && k != KindService && k != KindTarget && k != KindRevision
}
