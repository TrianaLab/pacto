package app

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestScratchInterfaceWritesTheXRDFromItsCore: a brand-new interface takes
// its core, category, family and outputs; the XRD it writes declares each
// core field in its spec and each output in its status, so the core check
// passes. An output that echoes no core field, or a core field with no
// tier, is refused InterfaceInvalid.
func TestScratchInterfaceWritesTheXRDFromItsCore(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	plan := func(set map[string]any) (block.Plan, error) {
		return k.PlanChange(t.Context(), block.Change{Kind: block.KindInterface, Name: "object-store", Owner: "platform",
			Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: set}})
	}
	// conditions and creates are required: a contract without them publishes invalid.
	ready, creates := []any{"Ready"}, []any{map[string]any{"group": "example.org"}}
	set := map[string]any{"interface.category": "cache", "interface.family": "keyValue", "interface.conditions": ready, "interface.creates": creates,
		"core.properties.sizeGiB": map[string]any{"type": "integer", "default": 1, "x-pacto-tier": "tunable"},
		"interface.outputs":       map[string]any{"status": []any{map[string]any{"path": "endpoint", "required": true}, map[string]any{"path": "size", "echoes": "sizeGiB", "required": false}}}}
	p, err := plan(set)
	if err != nil {
		t.Fatalf("%v %+v", err, p.Refusals)
	}
	var xrd struct {
		Spec struct {
			Names    struct{ Kind string }
			Versions []struct {
				Schema struct {
					OpenAPIV3Schema map[string]any `yaml:"openAPIV3Schema"`
				}
			}
		}
	}
	if err := yaml.Unmarshal(p.Files[scratchXRD], &xrd); err != nil || xrd.Spec.Names.Kind != "ObjectStore" {
		t.Fatalf("%s %v", p.Files[scratchXRD], err)
	}
	root := xrd.Spec.Versions[0].Schema.OpenAPIV3Schema
	spec := root["properties"].(map[string]any)["spec"].(map[string]any)["properties"].(map[string]any)
	status := root["properties"].(map[string]any)["status"].(map[string]any)["properties"].(map[string]any)
	if spec["sizeGiB"] == nil || status["endpoint"] == nil || status["size"].(map[string]any)["type"] != "integer" {
		t.Fatalf("the XRD disagrees with the core: %s", p.Files[scratchXRD])
	}
	echoes := map[string]any{"interface.category": "cache", "interface.family": "keyValue", "interface.conditions": ready, "interface.creates": creates,
		"interface.outputs": map[string]any{"status": []any{map[string]any{"path": "size", "echoes": "missing", "required": false}}}}
	if _, err := plan(echoes); codeOf(err) != refusal.InterfaceInvalid {
		t.Fatalf("an output echoing no core field: %v", err)
	}
	untiered := map[string]any{"interface.category": "cache", "interface.family": "keyValue", "interface.conditions": ready, "interface.creates": creates,
		"interface.outputs": map[string]any{"status": []any{map[string]any{"path": "endpoint", "required": true}}}, "core.properties.sizeGiB": map[string]any{"type": "integer", "default": 1}}
	if _, err := plan(untiered); codeOf(err) != refusal.InterfaceInvalid {
		t.Fatalf("a core field with no tier: %v", err)
	}
	if _, err := k.PlanChange(t.Context(), block.Change{Kind: block.KindInterface, Name: "Bad Name", Start: &block.Start{Scratch: &block.Scratch{}}}); codeOf(err) == "" {
		t.Fatal("a name no contract carries")
	}
}

// TestScratchAdapterSetsItsMapping: a brand-new adapter takes the interface
// it implements and its mapping (target, producer, classes, outputs) in
// producers.yaml.
func TestScratchAdapterSetsItsMapping(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	p, err := k.PlanChange(t.Context(), block.Change{Kind: block.KindAdapter, Name: "object-store-minio", Owner: "platform",
		Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: map[string]any{
			"implements": "oci://reg.io/acme/object-store:1.0.0@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "producer": "oci://reg.io/acme/crossplane/object-store-minio:1.0.0@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"target":          map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "ObjectStore"},
			"classes.default": "object-store-minio", "outputs.keyMap.accessKey": "access-key"}}})
	// the interface it implements is resolved at plan time, as block test
	// resolves it (unified audit RC95): reg.io answers nothing here
	if r, ok := refusal.As(err); !ok || r.Code != refusal.RegistryUnreadable || !strings.Contains(r.Path, "reg.io/acme/object-store") {
		t.Fatalf("%v %+v", err, p.Refusals)
	}
	prod, decl := string(p.Files[block.ProducersFile]), string(p.Files[DefaultContractPath])
	if !strings.Contains(prod, "kind: ObjectStore") || !strings.Contains(prod, "accessKey: access-key") || !strings.Contains(decl, "ref: oci://reg.io/acme/object-store:1.0.0") {
		t.Fatalf("%s\n%s", prod, decl)
	}
	// a reference written with no digest is refused at its edit path (unified audit U50)
	_, err = k.PlanChange(t.Context(), block.Change{Kind: block.KindAdapter, Name: "object-store-minio", Owner: "platform",
		Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: map[string]any{"implements": "oci://reg.io/acme/object-store:1.0.0"}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.BlockRefNotPinned || r.Path != "edit.implements" {
		t.Fatalf("%v", err)
	}
}
