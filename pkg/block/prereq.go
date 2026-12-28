package block

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// prerequisites adds to service plan p what its blocks need that Pacto does
// not make (the one rule, pkg/prereq), over gw, the gateways its routes name
// as the plan read them: each finding in Prerequisites, with every field a
// person reads, and as a note with its code at the block it is about, so
// every surface's verdict reads it. A GatewayNotRunning of a route
// RouteServesNoEnvironment already says answers nowhere is said once, by
// that note. Then the notes on the blocks the change adds or changes
// (reviewNotes).
func (k *Kernel) prerequisites(ctx context.Context, p *Plan, gw gatewayRead) {
	if p.Kind != KindService || removes(p.Change) {
		return
	}
	c, fsys := declaredContract(*p), planFS(*p)
	svc := serviceName(*p, c)
	of := func(c *contract.Contract, fsys fstest.MapFS, gw gatewayRead) []prereq.Finding {
		var out []prereq.Finding
		for _, f := range prereq.Of(c, fsys, prereq.Input{Service: svc, Owner: c.Service.Owner.Team, Environments: gw.envs, Gateways: gw.read}) {
			if f.Code != refusal.GatewayNotRunning || !gw.apart[f.Block] {
				out = append(out, f)
			}
		}
		return out
	}
	for _, f := range of(c, fsys, gw) {
		p.Prerequisites = append(p.Prerequisites, f)
		p.Notes = append(p.Notes, Note{Code: f.Code, Path: "configurations." + f.Block, Message: f.Text, Next: f.Fix})
	}
	// R17-08 (RC64): what the change resolves is the plan's own answer: the published head's findings, by the same rule
	// over the same environments (the gateways its own routes name, read the same way), that the planned revision no longer
	// has. A finding the plan still has is never resolved by it
	if hc, hfs := k.headBundle(ctx, *p); hc != nil {
		hp := Plan{Kind: p.Kind, Name: p.Name, Change: p.Change}
		if f := hfs[contractFile]; f != nil {
			hp.Declarations = f.Data
		}
		for _, f := range of(hc, hfs, k.gateways(ctx, hp)) {
			if !slices.ContainsFunc(p.Prerequisites, func(x prereq.Finding) bool { return x.ID == f.ID }) {
				p.Resolves = append(p.Resolves, f)
			}
		}
	}
	p.Notes = append(p.Notes, k.reviewNotes(ctx, *p, c, fsys, svc, gw.envs)...)
}

// serviceName is the service p plans: its contract's name, else the plan's.
func serviceName(p Plan, c *contract.Contract) string {
	if c.Service.Name != "" {
		return c.Service.Name
	}
	return p.Name
}

// planFS is the files service plan p carries, its declarations as
// pacto.yaml over them.
func planFS(p Plan) fstest.MapFS {
	out := filesFS(p.Content)
	maps.Copy(out, filesFS(p.Files))
	if len(p.Declarations) > 0 {
		out[contractFile] = &fstest.MapFile{Data: p.Declarations}
	}
	return out
}

// reviewNotes are the notes on each block c (service svc, running in envs)
// adds against the published head, or changes for a version: a version
// outside the range svc accepts for it (VersionOutOfRange), a data block
// whose connection Secret the workload must read (ConnectionSecretUnread)
// and a data block that keeps no backup where svc runs (NoBackup, the
// fleet's one rule, prereq.KeepsNoBackup).
func (k *Kernel) reviewNotes(ctx context.Context, p Plan, c *contract.Contract, fsys fstest.MapFS, svc string, envs []string) []Note {
	head := k.headContract(ctx, p)
	refs, _ := validation.ResolveConfigRefs(ctx, c, fsys, validation.ConfigRefOptions{Resolver: kernelBundles{k}})
	var out []Note
	for _, cfg := range c.Configurations {
		r, ok := refs[cfg.Name]
		o := claimedOf(r)
		if !ok || r.Err != nil || o == nil {
			continue
		}
		was, published := configurationOf(head, cfg.Name)
		doc, _ := validation.OfferingSchema(r)
		if !published || !reflect.DeepEqual(was.Values, cfg.Values) || was.Ref != cfg.Ref {
			if n := versionOutOfRange(c, cfg, o, doc, svc); n != nil {
				out = append(out, *n)
			}
		}
		if !published {
			out = append(out, newDataBlockNotes(c, cfg, refs, doc, svc, envs)...)
		}
	}
	return out
}

// newDataBlockNotes are the notes on cfg, a block of c new against the
// published head (refs: c's resolved configuration refs, doc: its offering
// schema): its connection Secret the workload must read
// (ConnectionSecretUnread) and no backup where svc runs in envs (NoBackup).
func newDataBlockNotes(c *contract.Contract, cfg contract.Configuration, refs validation.ConfigRefs, doc map[string]any, svc string, envs []string) []Note {
	r := refs[cfg.Name]
	o := claimedOf(r)
	at := "configurations." + cfg.Name
	var out []Note
	family, named := familyOf(r, o), namedFamilies(c, cfg, refs)
	onBlock := slices.ContainsFunc(c.Configurations, func(o contract.Configuration) bool {
		return o.Name != cfg.Name && slices.Contains(prereq.ValueStrings(o.Values), cfg.Name)
	})
	if o.State != nil && o.State.Type == contract.StateStateful && family != prereq.BackupFamily && !onBlock {
		out = append(out, Note{Code: refusal.ConnectionSecretUnread, Path: at,
			Message: prereq.Possessive(svc) + " workload must read " + prereq.Possessive(cfg.Name) + " connection Secret. Until a version of " + svc + " that reads it runs, Pacto flags \"Workload does not read its connection Secret\" on " + svc + ".",
			Next:    "Make " + svc + " read the keys of " + prereq.Possessive(cfg.Name) + " Secret, or map them to the names it reads."})
	}
	if len(envs) > 0 && prereq.KeepsNoBackup(doc, family, named) {
		out = append(out, Note{Code: refusal.NoBackup, Path: at,
			Message: cfg.Name + " keeps no backup in " + prereq.AndList(envs) + ": if its data is lost there, nothing can bring it back. Add a backup before it runs there.",
			Next:    "attach a backup to " + cfg.Name + ", or set a backup bucket for point-in-time restore"})
	}
	return out
}

// headContract is the contract published at the head of p's repository,
// nil for a new block or one that does not read.
func (k *Kernel) headContract(ctx context.Context, p Plan) *contract.Contract {
	c, _ := k.headBundle(ctx, p)
	return c
}

// headBundle is the contract and files of the published head of the block
// p plans; nil when there is none or it does not read.
func (k *Kernel) headBundle(ctx context.Context, p Plan) (*contract.Contract, fstest.MapFS) {
	head, r := k.head(ctx, p.Change)
	if r != nil || head == "" {
		return nil, nil
	}
	b, r := k.resolve(ctx, Ref{Repo: k.repoOf(ctx, p.Change), Digest: head})
	if r != nil {
		return nil, nil
	}
	c, err := contract.Parse(bytes.NewReader(b.Files[contractFile]))
	if err != nil {
		return nil, nil
	}
	return c, filesFS(b.Files)
}

// configurationOf is c's configuration name; false when c (nil: none) has
// none.
func configurationOf(c *contract.Contract, name string) (contract.Configuration, bool) {
	if c == nil {
		return contract.Configuration{}, false
	}
	i := slices.IndexFunc(c.Configurations, func(x contract.Configuration) bool { return x.Name == name })
	if i < 0 {
		return contract.Configuration{}, false
	}
	return c.Configurations[i], true
}

// claimedOf is what r, a resolved configuration ref, claims: its offering,
// else the contract it names (an interface); nil when neither read.
func claimedOf(r validation.ResolvedConfigRef) *contract.Contract {
	if r.Offering != nil {
		return r.Offering
	}
	return r.Provider
}

// familyOf is the interface family of o, what r claims, or of the
// interface it implements; "" when Pacto cannot tell.
func familyOf(r validation.ResolvedConfigRef, o *contract.Contract) string {
	switch {
	case r.Interface != nil && r.Interface.Contract.Interface != nil:
		return r.Interface.Contract.Interface.Family
	case o.Interface != nil:
		return o.Interface.Family
	}
	return ""
}

// namedFamilies are the families of the other configurations of c the
// values of cfg name.
func namedFamilies(c *contract.Contract, cfg contract.Configuration, refs validation.ConfigRefs) []string {
	var out []string
	for _, name := range prereq.ValueStrings(cfg.Values) {
		if r, ok := refs[name]; ok && name != cfg.Name && r.Err == nil && claimedOf(r) != nil {
			out = append(out, familyOf(r, claimedOf(r)))
		}
	}
	return out
}

// versionOutOfRange is the note of configuration cfg of c (service svc),
// whose offering o takes a version (a property named version in its schema
// doc), when the version it uses (its value, else the schema's default) is
// outside the range a dependency of c on it (by the configuration's name or
// the offering's) accepts; nil when either cannot be read. Its next step
// names the highest version the offering offers inside the range: the
// version a new block of it takes.
func versionOutOfRange(c *contract.Contract, cfg contract.Configuration, o *contract.Contract, doc map[string]any, svc string) *Note {
	offering := cmp.Or(o.Service.Offering, o.Service.Name)
	i := slices.IndexFunc(c.Dependencies, func(d contract.Dependency) bool {
		return d.Compatibility != "" && (d.Name == cfg.Name || d.Name == offering || d.Name == prereq.OfferingOfRef(cfg.Ref))
	})
	path, node := versionField(doc, nil)
	if i < 0 || node == nil {
		return nil
	}
	rng := c.Dependencies[i].Compatibility
	chosen := stringAt(cfg.Values, path)
	if chosen == "" {
		chosen = text(node["default"])
	}
	in, ok := inRange(chosen, rng)
	if !ok || in {
		return nil
	}
	best := highestInRange(node, rng)
	next := "Accept " + chosen + " for " + offering + " in the contract of " + svc + "."
	if best != "" {
		next = "Select " + cfg.Name + " and pick " + best + "."
	}
	return &Note{Code: refusal.VersionOutOfRange, Path: "configurations." + cfg.Name + ".values." + strings.Join(path, "."),
		Message: cfg.Name + " uses version " + chosen + ", which " + svc + " does not accept: it accepts " + offering + " " + rng + ".", Next: next}
}

// highestInRange is the highest version of the schema node's enum inside
// rng, "" for none.
func highestInRange(node map[string]any, rng string) string {
	best := ""
	enum, _ := node["enum"].([]any)
	for _, v := range enum {
		if s := text(v); s != "" {
			if in, ok := inRange(s, rng); ok && in && (best == "" || semver.Compare(s, best) > 0) {
				best = s
			}
		}
	}
	return best
}

// inRange reports whether version v is inside rng; ok is false when either
// cannot be read, which judges nothing.
func inRange(v, rng string) (in, ok bool) {
	sv, err := semver.Parse(strings.TrimSpace(v), semver.Lenient)
	if err != nil {
		return false, false
	}
	cs, err := semver.NewConstraint(rng)
	if err != nil {
		return false, false
	}
	return cs.Check(sv), true
}

// versionField is the path and schema node of the first property named
// version (any case) under doc's properties, depth first in key order; nil
// when there is none.
func versionField(doc map[string]any, at []string) ([]string, map[string]any) {
	props, _ := doc["properties"].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[k].(map[string]any)
		if strings.EqualFold(k, "version") && node != nil {
			return append(slices.Clone(at), k), node
		}
	}
	for _, k := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[k].(map[string]any)
		if p, n := versionField(node, append(slices.Clone(at), k)); n != nil {
			return p, n
		}
	}
	return nil, nil
}

// stringAt is the value at path in values as a string, "" for none.
func stringAt(values map[string]any, path []string) string {
	var v any = values
	for _, k := range path {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return text(v)
}

// text is a scalar value as a string, "" for none.
func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// Destroyed is one data store a removal deletes: the configuration that
// claims it and the stateful offering it claims.
type Destroyed struct {
	Configuration string `json:"configuration"`
	Offering      string `json:"offering"`
}

// destroys are the data stores removing the service p plans deletes (R17-08,
// RC64): each configuration of its published head whose offering keeps
// state, in contract order; none when the head does not read.
func (k *Kernel) destroys(ctx context.Context, p Plan) []Destroyed {
	c, fsys := k.headBundle(ctx, p)
	if c == nil {
		return nil
	}
	return k.destroysOf(ctx, c, fsys)
}

// destroysOf are the data stores contract c (with its files fsys) claims from stateful offerings, in contract order.
func (k *Kernel) destroysOf(ctx context.Context, c *contract.Contract, fsys fstest.MapFS) []Destroyed {
	refs, _ := validation.ResolveConfigRefs(ctx, c, fsys, validation.ConfigRefOptions{Resolver: kernelBundles{k}})
	var out []Destroyed
	for _, cfg := range c.Configurations {
		r, ok := refs[cfg.Name]
		if o := claimedOf(r); ok && r.Err == nil && o != nil && o.State != nil && o.State.Type == contract.StateStateful {
			out = append(out, Destroyed{Configuration: cfg.Name, Offering: o.Service.Name})
		}
	}
	return out
}
