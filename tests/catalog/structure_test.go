package catalog

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// shapeRoots are the trees whose interfaces, adapters and offerings keep
// the one shared shape: the starter catalog (docs included) and the
// catalog builder's fixture tree.
var shapeRoots = map[string]bool{tree: true, "../../cmd/gencatalogpack/catalogsrc/testdata/tree": false}

// TestOneShapeForEveryInterfaceAdapterAndOffering (MQ8): every interface,
// adapter and implementing offering of each tree has exactly the shared
// shape, with no special case for any one of them. An interface: one
// required provisioning core, closed, reserving extensions, a category and
// a family, its XRD at crossplane/xrd.yaml keeping spec.extensions as
// preserve-unknown, core-only fixtures under conformance/. An adapter: one
// extensions configuration, closed, a producers file that names its
// package, target, classes and creates and binds nothing, a package at
// crossplane/ whose Compositions are named <interface>-<adapter>[-<class>].
// An implementing offering: one required provisioning core, a byte copy
// of its interface's, and a producers file that only binds adapters. In
// the starter catalog every interface has docs/overview.md, every adapter
// docs/setup/generic.md and agent-prompt.md, every offering implements
// an interface (none keeps a package of its own) and every golden path
// claims each configuration on a canonical interface's core (MQ1). No
// interface or adapter lists in creates a kind no adapter may create: a
// core Secret reaches a consumer only through outputs.keys (the
// connection Secret), never through creates, nor does a kind that grants
// access.
func TestOneShapeForEveryInterfaceAdapterAndOffering(t *testing.T) {
	for root, strict := range shapeRoots {
		bundles := map[string]*contract.Contract{}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && d.Name() == "pacto.yaml" {
				bundles[filepath.Dir(p)] = bundleDir(t, filepath.Dir(p))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for dir, c := range bundles {
			rel, _ := filepath.Rel(root, dir)
			switch {
			case strings.Contains(dir, "/golden-paths/"):
				if strict {
					claimShape(t, rel, c)
				}
			case c.Interface != nil:
				interfaceShape(t, rel, dir, c, strict)
			case c.Service.Implements != nil && c.Service.Implements.Adapter != "":
				adapterShape(t, rel, dir, c, strict)
			case c.Service.Implements != nil:
				offeringShape(t, root, rel, dir, c)
			case strict && c.Service.Offering != "":
				t.Errorf("%s: an offering that implements no interface", rel)
			}
		}
	}
}

// claimShape: every configuration the golden path c claims references a
// canonical interface and its provisioning core, never an offering.
func claimShape(t *testing.T, rel string, c *contract.Contract) {
	t.Helper()
	for _, cfg := range c.Configurations {
		if _, ok := block.InterfaceOf(cfg.Ref); !ok || cfg.ProviderConfiguration != "provisioning" {
			t.Errorf("%s: configuration %s claims %s %s, not a canonical interface's provisioning core", rel, cfg.Name, cfg.Ref, cfg.ProviderConfiguration)
		}
	}
}

// oneConfiguration reports whether c has exactly one configuration, name,
// with the schema configuration/<name>.schema.json, required as required.
func oneConfiguration(c *contract.Contract, name string, required bool) bool {
	return len(c.Configurations) == 1 && c.Configurations[0].Name == name &&
		c.Configurations[0].Schema == "configuration/"+name+".schema.json" && c.Configurations[0].Required == required
}

func interfaceShape(t *testing.T, rel, dir string, c *contract.Contract, strict bool) {
	t.Helper()
	core := readJSON(t, filepath.Join(dir, "configuration", "provisioning.schema.json"))
	props, _ := core["properties"].(map[string]any)
	xrd := yamlDoc(t, filepath.Join(dir, "crossplane", "xrd.yaml"))
	fixtures, _ := filepath.Glob(filepath.Join(dir, "conformance", "*.yaml"))
	switch {
	case !oneConfiguration(c, contract.CoreConfiguration, true):
		t.Errorf("%s: configurations %+v, want one required provisioning core", rel, c.Configurations)
	case core["additionalProperties"] != false || !schemax.ReservedExtensions(props[schemax.ExtensionsProperty]):
		t.Errorf("%s: the core is open or reserves no extensions", rel)
	case c.Interface.Category == "" || c.Interface.Family == "" || c.Interface.XRD != "crossplane/xrd.yaml":
		t.Errorf("%s: interface %+v", rel, c.Interface)
	case !preservesExtensions(xrd):
		t.Errorf("%s: the XRD keeps no spec.extensions as preserve-unknown", rel)
	case len(fixtures) == 0:
		t.Errorf("%s: no core-only fixture under conformance/", rel)
	case c.Service.Offering != "":
		t.Errorf("%s: an interface carries service.offering", rel)
	case strict && !exists(filepath.Join(dir, "docs", "overview.md")):
		t.Errorf("%s: no docs/overview.md", rel)
	}
	var creates []producer.GVK
	for _, r := range c.Interface.Creates {
		creates = append(creates, producer.GVK{Group: r.Group, Kind: r.Kind})
	}
	deniedCreates(t, rel+": interface.creates", creates)
}

// deniedCreates fails for each kind of creates no adapter may create
// (producer.Denied): a Secret comes only through outputs.keys.
func deniedCreates(t *testing.T, rel string, creates []producer.GVK) {
	t.Helper()
	for i, g := range creates {
		if why := producer.Denied(g).String(); why != "" {
			t.Errorf("%s[%d] lists %s: %s", rel, i, producer.KindName(g), why)
		}
	}
}

// preservesExtensions reports whether every version of xrd keeps
// spec.extensions as preserve-unknown fields.
func preservesExtensions(xrd map[string]any) bool {
	versions, _ := xrd["spec"].(map[string]any)["versions"].([]any)
	for _, v := range versions {
		spec := mapAt(v, "schema", "openAPIV3Schema", "properties", "spec", "properties", "extensions")
		if spec["x-kubernetes-preserve-unknown-fields"] != true {
			return false
		}
	}
	return len(versions) > 0
}

// mapAt is the object at keys under v, nil when there is none.
func mapAt(v any, keys ...string) map[string]any {
	m, _ := v.(map[string]any)
	for _, k := range keys {
		m, _ = m[k].(map[string]any)
	}
	return m
}

func adapterShape(t *testing.T, rel, dir string, c *contract.Contract, strict bool) {
	t.Helper()
	ext := readJSON(t, filepath.Join(dir, "configuration", "extensions.schema.json"))
	raw, _ := os.ReadFile(filepath.Join(dir, producer.OfferingFile))
	b, err := producer.ParseBinding(raw)
	slug := path.Base(strings.SplitN(contract.TrimOCIScheme(c.Service.Implements.Ref), ":", 2)[0])
	prefix := slug + "-" + catalogpack.Kebab(c.Service.Implements.Adapter)
	switch {
	case !oneConfiguration(c, contract.ExtensionsConfiguration, false):
		t.Errorf("%s: configurations %+v, want one optional extensions configuration", rel, c.Configurations)
	case ext["additionalProperties"] != false:
		t.Errorf("%s: the extensions schema is open", rel)
	case err != nil || b.Producer == "" || b.Target == nil || len(b.Classes) == 0 || len(b.Creates) == 0 || b.Implementing():
		t.Errorf("%s: producers.yaml %+v (%v), want producer, target, classes and creates and no binding", rel, b, err)
	case c.Service.Offering != "":
		t.Errorf("%s: an adapter carries service.offering", rel)
	case !exists(filepath.Join(dir, "crossplane", "crossplane.yaml")):
		t.Errorf("%s: no package at crossplane/", rel)
	case strict && (!exists(filepath.Join(dir, "docs", "setup", "generic.md")) || !exists(filepath.Join(dir, "docs", "setup", "agent-prompt.md"))):
		t.Errorf("%s: no docs/setup/generic.md and agent-prompt.md", rel)
	}
	deniedCreates(t, rel+": creates", b.Creates)
	for class, comp := range b.Classes {
		if comp != prefix && comp != prefix+"-"+class {
			t.Errorf("%s: class %s picks %s, not %s[-%s]", rel, class, comp, prefix, class)
		}
	}
}

func offeringShape(t *testing.T, root, rel, dir string, c *contract.Contract) {
	t.Helper()
	slug := path.Base(strings.SplitN(contract.TrimOCIScheme(c.Service.Implements.Ref), ":", 2)[0])
	core, _ := os.ReadFile(filepath.Join(dir, "configuration", "provisioning.schema.json"))
	canonical, _ := os.ReadFile(filepath.Join(root, "interfaces", slug, "configuration", "provisioning.schema.json"))
	raw, _ := os.ReadFile(filepath.Join(dir, producer.OfferingFile))
	b, err := producer.ParseBinding(raw)
	switch {
	case c.Service.Offering == "":
		t.Errorf("%s: implements an interface with neither service.offering nor an adapter key", rel)
	case !oneConfiguration(c, contract.CoreConfiguration, true):
		t.Errorf("%s: configurations %+v, want one required provisioning core", rel, c.Configurations)
	case len(core) == 0 || !bytes.Equal(core, canonical):
		t.Errorf("%s: its core is no byte copy of interfaces/%s's", rel, slug)
	case err != nil || !b.Implementing() || b.Producer != "" || b.Target != nil || len(b.Classes) > 0 || len(b.Fields) > 0 || len(b.Creates) > 0 || len(b.Outputs.Keys) > 0:
		t.Errorf("%s: producers.yaml %+v (%v), want adapter bindings only", rel, b, err)
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
