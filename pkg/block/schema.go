package block

import (
	"context"
	"path"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// maxSchemas is the most schemas one kernel keeps.
const maxSchemas = 64

// schemaKey is one schema read: the kind and the target whose exact
// version it was read at.
type schemaKey struct {
	kind   Kind
	target Target
}

// schemaEntry is one schema read and the version its source answered.
type schemaEntry struct {
	doc     []byte
	version string
}

// schemaOf is spec's schema at the version t names, read once per kind and
// target and kept for the kernel's life. A read that fails is never kept,
// so the next asks again.
// ponytail: map plus FIFO eviction at maxSchemas; an LRU when profiles show churn.
func (k *Kernel) schemaOf(ctx context.Context, spec KindSpec, t Target) ([]byte, string, error) {
	key := schemaKey{spec.Kind, t}
	k.mu.Lock()
	e, ok := k.schemas[key]
	k.mu.Unlock()
	if ok {
		return e.doc, e.version, nil
	}
	doc, version, err := spec.Schema(ctx, k, t)
	if err != nil {
		return nil, "", err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.schemas == nil {
		k.schemas = map[schemaKey]schemaEntry{}
	}
	if _, ok := k.schemas[key]; !ok {
		if len(k.order) == maxSchemas {
			delete(k.schemas, k.order[0])
			k.order = k.order[1:]
		}
		k.order = append(k.order, key)
	}
	k.schemas[key] = schemaEntry{doc, version}
	return doc, version, nil
}

// schemaRead reads spec's schema for the block c names: a schema that
// cannot be read refuses the change, as nothing it sets could be judged
// (27i). A schema the cluster serves is ClusterUnreachable, any other
// RegistryUnreadable.
func (k *Kernel) schemaRead(ctx context.Context, spec KindSpec, c Change) []refusal.Refusal {
	if spec.Schema == nil {
		return nil
	}
	_, _, err := k.schemaOf(ctx, spec, Target{Ref: Ref{Repo: path.Join(c.Registry, c.Name), Version: c.Version}})
	if err == nil {
		return nil
	}
	code := refusal.RegistryUnreadable
	if spec.SchemaSource == SchemaProducerCRD || spec.SchemaSource == SchemaClusterOpenAPI {
		code = refusal.ClusterUnreachable
	}
	return []refusal.Refusal{*refusal.New(code, "schema", "reading the "+string(spec.SchemaSource)+" schema of a "+string(c.Kind)+
		" block: "+err.Error()+"; nothing the change sets can be judged")}
}
