package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// A request (#600 M16 phase 10) is the change Offerings' Request makes to a
// service's contract: pacto_edit's arguments for a published revision
// (block.ServiceEditPaths), the ones the dashboard's request sets. The
// app plans them with pacto_edit's engine; the tab drafts the same
// contract here, since that engine does not run in the browser.
var requestKeys = []string{"add_dependencies", "remove_configuration_refs", "add_configuration_refs", "add_environments", "set_environment_values", "attach",
	"owner", "domain", "add_interfaces", "remove_interfaces", "template"}

// isRequest says c is a request: it sets only requestKeys, and adds or
// removes a configuration (the builder's Detach) or adds a dependency.
func isRequest(c block.Change) bool {
	if c.Start != nil || c.Edit == nil || len(c.Edit.Set) == 0 {
		return false
	}
	for k := range c.Edit.Set {
		if !slices.Contains(requestKeys, k) {
			return false
		}
	}
	return c.Edit.Set["add_configuration_refs"] != nil || c.Edit.Set["remove_configuration_refs"] != nil || c.Edit.Set["add_dependencies"] != nil || c.Edit.Set["attach"] != nil || ownFields(c)
}

// ownFields says c sets a service's own fields, as the builder's details
// panel does (cold test 5 C12): its owner, domain or interfaces.
func ownFields(c block.Change) bool {
	return slices.ContainsFunc([]string{"owner", "domain", "add_interfaces", "remove_interfaces", "template"}, func(k string) bool { return c.Edit.Set[k] != nil })
}

// requestArgs are the request's arguments, decoded as pacto_edit decodes
// them (internal/mcp's DependencyInput, ConfigurationRefInput,
// EnvironmentInput and EnvironmentValuesInput).
type requestArgs struct {
	AddDependencies         []requestDependency `json:"add_dependencies"`
	RemoveConfigurationRefs []string            `json:"remove_configuration_refs"`
	AddConfigurationRefs    []struct {
		Name          string         `json:"name,omitempty" yaml:"name,omitempty"`
		Ref           string         `json:"ref" yaml:"ref"`
		Configuration string         `json:"configuration,omitempty" yaml:"configuration,omitempty"`
		Required      bool           `json:"required,omitempty" yaml:"required,omitempty"`
		Values        map[string]any `json:"values,omitempty" yaml:"values,omitempty"`
		PartOf        string         `json:"partOf,omitempty" yaml:"partOf,omitempty"`
	} `json:"add_configuration_refs"`
	AddEnvironments []struct {
		Name string `json:"name" yaml:"name"`
		File string `json:"file,omitempty" yaml:"file,omitempty"`
	} `json:"add_environments"`
	SetEnvironmentValues []struct {
		Environment   string         `json:"environment"`
		Configuration string         `json:"configuration"`
		Values        map[string]any `json:"values"`
	} `json:"set_environment_values"`
	// Attach puts each attachable configuration on its target configuration
	// (empty: the service itself), as the kernel's attach edit does.
	Attach []struct {
		Attachable string `json:"attachable"`
		Target     string `json:"target"`
	} `json:"attach"`
	// Owner, Domain, the interfaces and the template are the service's own
	// fields: a template (pacto_edit's {plugins, clear}) makes the service a
	// golden path new services start from, as a combined block offered to
	// teams is.
	Template *struct {
		Plugins []map[string]any `json:"plugins,omitempty"`
		Clear   bool             `json:"clear,omitempty"`
	} `json:"template"`
	Owner            *string  `json:"owner"`
	Domain           *string  `json:"domain"`
	RemoveInterfaces []string `json:"remove_interfaces"`
	AddInterfaces    []struct {
		Name string `json:"name" yaml:"name"`
		Type string `json:"type" yaml:"type"`
		Ref  string `json:"-" yaml:"ref"`
		Port int    `json:"port,omitempty" yaml:"port,omitempty"`
	} `json:"add_interfaces"`
}

// requestDependency is one dependency a request adds.
type requestDependency struct {
	Name          string `json:"name" yaml:"name"`
	Ref           string `json:"ref,omitempty" yaml:"ref,omitempty"`
	Required      bool   `json:"required,omitempty" yaml:"required,omitempty"`
	Compatibility string `json:"compatibility,omitempty" yaml:"compatibility,omitempty"`
}

// requestDraft is the next version of the service whose files are files
// with request c applied: its dependency and configurations added (a
// configuration of the same name replaced, which is how a request changes
// the settings of an offering the service already uses), the environments
// it names added and each environment's values written to the file its
// entry names. The minor version is raised past every version taken already, and a 2.x pactoVersion below
// 2.4 to 2.4, where configuration values arrived.
func requestDraft(files map[string][]byte, c block.Change, pairs []fleet.AttachPair, taken []string) (block.Plan, error) {
	bad := func(why refusal.Text) (block.Plan, error) {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "edit", why.String())
	}
	raw, _ := json.Marshal(c.Edit.Set) // decoded JSON values always encode
	var a requestArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return bad(refusal.Sentence("the request's arguments do not read as pacto_edit's: " + err.Error()))
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(files[contractFile], &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return bad(refusal.Sentence("the published contract of " + c.Name + " does not parse"))
	}
	root := doc.Content[0]
	if err := raiseVersion(root, c.Name, taken); err != nil {
		return block.Plan{}, err
	}
	if why := applyEntries(root, c.Name, a); why.String() != "" {
		return bad(why)
	}
	if err := applyAttach(seqOf(root, "configurations"), a, pairs); err != nil {
		return block.Plan{}, err
	}
	out, why := environmentValues(root, files, c.Name, a)
	if why.String() != "" {
		return bad(why)
	}
	floor := applyOwn(root, a, out)
	for _, cf := range a.AddConfigurationRefs {
		if cf.PartOf != "" {
			floor = max(floor, 6) // a part of a composed offering's claim (D3)
		}
	}
	if pv := contract.MapValue(root, "pactoVersion"); pv != nil {
		if v, err := semver.NewVersion(pv.Value); err == nil && v.Major() == 2 && v.Minor() < floor {
			pv.Value = "2." + strconv.FormatUint(floor, 10)
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(&doc) // a node decoded above always encodes
	out[contractFile] = buf.Bytes()
	return block.Plan{Name: c.Name, Declarations: out[contractFile], Files: out, IntentDigest: filesDigest(out)}, nil
}

// applyEntries adds a's dependencies, configurations and environments to
// the contract root of service name, or says why it cannot.
func applyEntries(root *yaml.Node, name string, a requestArgs) refusal.Text {
	for _, d := range a.AddDependencies {
		if named(seqOf(root, "dependencies"), d.Name) != nil {
			return refusal.Sentence("the service " + name + " already declares a dependency named " + d.Name + ": change its settings instead")
		}
		appendNode(seqOf(root, "dependencies"), d)
	}
	cfgs := seqOf(root, "configurations")
	for _, n := range a.RemoveConfigurationRefs {
		cfgs.Content = slices.DeleteFunc(cfgs.Content, func(x *yaml.Node) bool { return valueOf(x, "name") == n })
	}
	for _, cf := range a.AddConfigurationRefs {
		if named(cfgs, cf.Name) != nil {
			return refusal.Sentence("the service " + name + " already declares a configuration named " + cf.Name)
		}
		appendNode(cfgs, cf)
	}
	for _, e := range a.AddEnvironments {
		if named(seqOf(root, "environments"), e.Name) == nil {
			appendNode(seqOf(root, "environments"), e)
		}
	}
	return refusal.Text{}
}

// applyOwn sets a's owner, domain and interfaces on the contract root, as
// pacto_edit sets them: the owner team, the business domain, each removed
// interface dropped and each added one written with a blank spec in out.
// It answers the minor pactoVersion the contract then needs (a port, 2.5).
func applyOwn(root *yaml.Node, a requestArgs, out map[string][]byte) uint64 {
	floor := uint64(4)
	svc := contract.MapValue(root, "service")
	if a.Owner != nil && svc != nil {
		setKey(svc, "owner", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{scalar("team"), scalar(*a.Owner)}})
	}
	if a.Domain != nil && svc != nil {
		setKey(svc, "domain", scalar(*a.Domain))
	}
	if a.Template != nil && svc != nil {
		applyTemplate(svc, a.Template.Plugins, a.Template.Clear)
	}
	ifs := seqOf(root, "interfaces")
	for _, n := range a.RemoveInterfaces {
		ifs.Content = slices.DeleteFunc(ifs.Content, func(x *yaml.Node) bool { return valueOf(x, "name") == n })
	}
	for _, i := range a.AddInterfaces {
		i.Ref = "interfaces/" + i.Name + ".yaml"
		appendNode(ifs, i)
		out[i.Ref] = []byte("# the spec of " + i.Name + ", written once the service describes it\n")
		if i.Port > 0 {
			floor = 5
		}
	}
	return floor
}

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }

// setKey sets key to v in mapping m, adding it when absent.
func setKey(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, scalar(key), v)
}

// applyAttach sets each attachable configuration's name at the input its
// target configuration takes, by the view's attach pairs (the kernel's one
// rule, block.Attach, folded by fleet.Query.Attachments): a pair the view
// does not hold is AttachmentNotAccepted, naming what the attachable does
// attach to, as the kernel refuses it.
func applyAttach(cfgs *yaml.Node, a requestArgs, pairs []fleet.AttachPair) error {
	offering := func(n *yaml.Node) string {
		repo, _, _ := strings.Cut(strings.TrimPrefix(valueOf(n, "ref"), "oci://"), "@")
		repo, _, _ = strings.Cut(path.Base(repo), ":")
		return repo
	}
	for i, at := range a.Attach {
		an, tn := named(cfgs, at.Attachable), named(cfgs, at.Target)
		where := "edit.attach[" + strconv.Itoa(i) + "]"
		if an == nil || (at.Target != "" && tn == nil) {
			return refusal.New(refusal.ArgumentInvalid, where, "attach names configurations of the service: "+at.Attachable+" and "+cmp.Or(at.Target, "the service itself"))
		}
		target := "service"
		if tn != nil {
			target = offering(tn)
		}
		k := slices.IndexFunc(pairs, func(p fleet.AttachPair) bool { return p.Attachable == offering(an) && p.Target == target })
		if k < 0 {
			var to []string
			for _, p := range pairs {
				if p.Attachable == offering(an) {
					to = append(to, p.Target)
				}
			}
			return refusal.New(refusal.AttachmentNotAccepted, where, "The offering "+offering(an)+" does not attach to "+target).WithCLI("attach it to one of: " + strings.Join(to, ", "))
		}
		if tn != nil {
			setValue(mapOf(tn, "values"), strings.Split(pairs[k].Input, "."), at.Attachable)
		}
	}
	return nil
}

// mapOf is the mapping under key in m, added empty when absent.
func mapOf(m *yaml.Node, key string) *yaml.Node {
	if v := contract.MapValue(m, key); v != nil && v.Kind == yaml.MappingNode {
		return v
	}
	v := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
	return v
}

// setValue sets the scalar v at the dotted path segs below mapping m.
func setValue(m *yaml.Node, segs []string, v string) {
	for _, s := range segs[:len(segs)-1] {
		m = mapOf(m, s)
	}
	last := segs[len(segs)-1]
	if n := contract.MapValue(m, last); n != nil {
		*n = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
		return
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: last}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
}

// environmentValues is files with each environment's values a sets written
// to the file its entry in root names, or why one cannot be.
func environmentValues(root *yaml.Node, files map[string][]byte, name string, a requestArgs) (map[string][]byte, refusal.Text) {
	out := maps.Clone(files)
	// a configuration the change removes leaves every environment's values
	// file too: values for a configuration the contract no longer declares
	// make it invalid
	for _, e := range seqOf(root, "environments").Content {
		file := valueOf(e, "file")
		vals := map[string]any{}
		if file == "" || yaml.Unmarshal(out[file], &vals) != nil || vals == nil {
			continue
		}
		n := len(vals)
		for _, c := range a.RemoveConfigurationRefs {
			delete(vals, c)
		}
		if len(vals) != n {
			out[file], _ = yaml.Marshal(vals) // decoded values always encode
		}
	}
	for _, v := range a.SetEnvironmentValues {
		file := valueOf(named(seqOf(root, "environments"), v.Environment), "file")
		if file == "" {
			return nil, refusal.Sentence("the service " + name + " declares no environment " + v.Environment + " with a values file")
		}
		vals := map[string]any{}
		_ = yaml.Unmarshal(out[file], &vals) // a file that does not parse is written over
		if vals == nil {
			vals = map[string]any{}
		}
		vals[v.Configuration] = v.Values
		out[file], _ = yaml.Marshal(vals) // decoded values always encode
	}
	return out, refusal.Text{}
}

// raiseVersion raises service.version's minor.
func raiseVersion(root *yaml.Node, name string, taken []string) error {
	ver := contract.MapValue(contract.MapValue(root, "service"), "version")
	v, err := semver.NewVersion(valueOr(ver))
	if err != nil {
		return refusal.New(refusal.ArgumentInvalid, "name", "the published contract of "+name+" declares no service.version Pacto can raise")
	}
	// the next minor no revision holds yet: one published and not delivered (taken) is never planned again
	next := v.IncMinor()
	for slices.Contains(taken, next.String()) {
		next = next.IncMinor()
	}
	ver.Value = next.String()
	return nil
}

func valueOr(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	return n.Value
}

// valueOf is the scalar under key in mapping m, "" when absent.
func valueOf(m *yaml.Node, key string) string { return valueOr(contract.MapValue(m, key)) }

// seqOf is the sequence under key in root, added empty when absent.
func seqOf(root *yaml.Node, key string) *yaml.Node {
	if s := contract.MapValue(root, key); s != nil {
		return s
	}
	s := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, s)
	return s
}

// named is the entry of seq whose name is name, nil when none is.
func named(seq *yaml.Node, name string) *yaml.Node {
	if seq == nil {
		return nil
	}
	for _, x := range seq.Content {
		if valueOf(x, "name") == name {
			return x
		}
	}
	return nil
}

// appendNode appends v, encoded as YAML, to seq.
func appendNode(seq *yaml.Node, v any) {
	var n yaml.Node
	_ = n.Encode(v) // plain structs always encode
	seq.Content = append(seq.Content, &n)
}

// requestRevision is a request plan p, published by who, as the fleet
// reads it from the tab's registry: the next revision of the service, so
// the service uses the offering at once and the offering counts it.
func requestRevision(p block.Plan, who string) (fleet.RawRevision, error) {
	fsys := fstest.MapFS{}
	for k, v := range p.Files {
		fsys[k] = &fstest.MapFile{Data: v}
	}
	ct, doc, err := contract.ParseDocument(p.Files[contractFile])
	if err != nil {
		return fleet.RawRevision{}, fmt.Errorf("the planned contract of %s does not parse: %w", p.Name, err)
	}
	h, err := lock.HashFS(fsys)
	if err != nil {
		return fleet.RawRevision{}, err
	}
	// the repository the plan's block lives at, as the kernel resolved it (block.Change.Repository through
	// demoRepository): every version of a service, a story one or an organization one, publishes where the one before
	// it did; a new one under the dashboard's registry
	repo := strings.TrimPrefix(demoRegistry, contract.OCIScheme) + p.Name
	if r := p.Change.Repository(); strings.Contains(r, "/") && path.Base(r) == p.Name {
		repo = r
	}
	return fleet.RawRevision{
		Bundle: &contract.Bundle{Contract: ct, RawYAML: p.Files[contractFile], FS: fsys}, Document: doc,
		RequestedRef: requestedRef(contract.OCIScheme+path.Dir(repo)+"/", p.Name, ct.Service.Version), ResolvedRef: contract.OCIScheme + repo + "@" + h, Digest: h,
		Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified},
			Signers: []fleet.VerifiedSigner{{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman}},
			Source:  "local", CheckedAt: demoNow()},
	}, nil
}

// refOf is the block reference a published revision answers: its
// repository without the oci:// scheme, which a step's reference adds once.
func refOf(r fleet.RawRevision) block.Ref {
	repo, _, _ := strings.Cut(r.ResolvedRef, "@")
	return block.Ref{Repo: strings.TrimPrefix(repo, "oci://"), Version: r.Bundle.Contract.Service.Version, Digest: r.Digest}
}

// applyTemplate sets the service's template to plugins, or drops it with
// clear, as pacto_edit's template argument does.
func applyTemplate(svc *yaml.Node, plugins []map[string]any, clear bool) {
	if clear {
		for i := 0; i+1 < len(svc.Content); i += 2 {
			if svc.Content[i].Value == "template" {
				svc.Content = slices.Delete(svc.Content, i, i+2)
				return
			}
		}
		return
	}
	t := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if len(plugins) > 0 {
		var n yaml.Node
		_ = n.Encode(plugins) // plain decoded JSON values always encode
		t.Content = append(t.Content, scalar("plugins"), &n)
	}
	setKey(svc, "template", t)
}
