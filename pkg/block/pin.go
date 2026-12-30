package block

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// ProfilePlatform is the installation profile under which an offering
// reference that names no digest is refused rather than warned about.
const ProfilePlatform = "platform"

// Profiles are the write levels the chart accepts, in order; an
// installation names one, and namespace beside it when its scope is
// namespace.
var Profiles = []string{"observe", "govern", ProfilePlatform}

// renamedProfiles are the old profile names and their new spelling.
var renamedProfiles = map[string]string{"idp": "profile idp is now platform: use platform", "default": "profile default is now govern: use govern",
	"hardened": "profile hardened is now scope namespace: use namespace beside a level"}

// ProfileError is why profile, one or more installation profiles comma
// separated, names none of Profiles: "" when every name is one (or it is
// empty, none read).
func ProfileError(profile string) string {
	if profile == "" {
		return ""
	}
	for _, p := range strings.Split(profile, ",") {
		if why := renamedProfiles[p]; why != "" {
			return why
		}
		if !slices.Contains(Profiles, p) && p != "namespace" {
			return "no installation profile " + p + ": use " + strings.Join(Profiles, ", ") + ", and namespace beside it for scope namespace"
		}
	}
	return ""
}

// UnpinnedOfferings is OfferingRefNotPinned for each configuration of c
// whose registry reference resolved (refs) to an offering and names no
// digest, and for each dependency whose registry reference names that
// offering's repository with no digest. refused says f's profile is
// ProfilePlatform, which refuses them; under any other profile, or none
// read, they warn.
func UnpinnedOfferings(c *contract.Contract, refs validation.ConfigRefs, f Facts) (found []refusal.Refusal, refused bool) {
	offerings := map[string]string{} // repository -> offering
	for i, cfg := range c.Configurations {
		r := refs[cfg.Name]
		repo, digest, ok := registryRef(cfg.Ref)
		if !ok || r.Offering == nil || r.Offering.Service.Offering == "" {
			continue
		}
		slug := r.Offering.Service.Offering
		offerings[repo] = slug
		if digest == "" {
			found = append(found, *refusal.New(refusal.OfferingRefNotPinned, fmt.Sprintf("configurations[%d].ref", i),
				"configuration "+cfg.Name+" names offering "+slug+" by "+cfg.Ref+", which pins no digest"))
		}
	}
	for i, d := range c.Dependencies {
		repo, digest, ok := registryRef(d.Ref)
		if slug := offerings[repo]; ok && slug != "" && digest == "" {
			found = append(found, *refusal.New(refusal.OfferingRefNotPinned, fmt.Sprintf("dependencies[%d].ref", i),
				"dependency "+d.Name+" names offering "+slug+" by "+d.Ref+", which pins no digest"))
		}
	}
	return found, slices.Contains(strings.Split(f.Profile, ","), ProfilePlatform)
}

// UnpinnedEditRefs is BlockRefNotPinned for each registry reference c's
// edit writes into a block with no digest, at its edit path: one rule for
// every kind whose own planner does not judge it (unified audit U50). A
// service's references, and a golden-path start's, keep their profile rule (UnpinnedOfferings), and an
// offering's interface and adapters the binding's check.
func UnpinnedEditRefs(c Change) []refusal.Refusal {
	if c.Edit == nil || c.WritesService() {
		return nil
	}
	var out []refusal.Refusal
	for _, key := range slices.Sorted(maps.Keys(c.Edit.Set)) {
		if c.Kind == KindOffering && (strings.HasPrefix(key, "adapter") || key == "implements") {
			continue // the binding's own check judges the interface and the adapters it binds (OfferingRefNotPinned)
		}
		if c.Kind == KindAdapter && key == "implements" && (c.Start == nil || c.Start.Revision != nil) {
			continue // its planner pins a version of the interface it implements, and editedRefs resolves what it wrote (RC95)
		}
		for _, ref := range registryRefs(c.Edit.Set[key]) {
			if _, digest, _ := registryRef(ref); digest == "" {
				cli, mcp := UnpinnedNext(ParseRef(ref))
				out = append(out, *refusal.New(refusal.BlockRefNotPinned, "edit."+key, "The reference "+ref+" names no sha256 digest, so what it names may change: "+
					"pin it with the ref pacto_block_list answers (oci://<repository>:<version>@sha256:<digest>)").WithCLI(cli).WithMCP(mcp))
			}
		}
	}
	return out
}

// registryRefs are the oci:// strings v holds: itself, or the values of a
// mapping's ref keys at any depth and the items of a list.
func registryRefs(v any) []string {
	switch x := v.(type) {
	case string:
		if strings.HasPrefix(x, contract.OCIScheme) {
			return []string{x}
		}
	case map[string]any:
		var out []string
		for _, k := range slices.Sorted(maps.Keys(x)) {
			out = append(out, registryRefs(x[k])...)
		}
		return out
	case []any:
		var out []string
		for _, item := range x {
			out = append(out, registryRefs(item)...)
		}
		return out
	}
	return nil
}

// registryRef is ref's repository and digest when it is a registry
// reference.
func registryRef(ref string) (repo, digest string, ok bool) {
	if !strings.HasPrefix(ref, contract.OCIScheme) {
		return "", "", false
	}
	repo, _, digest = contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	return repo, digest, true
}

// editedRefs resolves, through Resolve (the resolver suite check 8 runs on
// the same draft), every block the draft of p requires by a reference p's
// edit sets: a plan never passes a reference its test refuses (unified
// audit RC95: implements=bogus planned clean and only test refused it). A
// service, and a golden-path start that writes one, keeps its profile rule (UnpinnedOfferings). A refusal about the interface an adapter implements
// names, as its next step, the same plan pinned to the newest published
// revision of the interface it implements now.
func (k *Kernel) editedRefs(ctx context.Context, p Plan) []refusal.Refusal {
	c := p.Change
	if c.Edit == nil || writesService(p) {
		return nil
	}
	refs, iface := editedRequires(p)
	if len(refs) == 0 {
		return nil
	}
	_, out := k.Resolve(ctx, refs)
	if iface == "" || len(out) == 0 {
		return out
	}
	pinned := k.implementedNow(ctx, c)
	for i := range out {
		if out[i].Path == iface && pinned != "" {
			call := CallOf(c, map[string]any{"implements": pinned})
			out[i].WithMessage(refusal.Clause(out[i].Message) + "; the newest revision of the interface " + c.Name + " implements is " + pinned)
			out[i].Path = "edit.implements"
			_ = out[i].Corrects(call.CLI, call.MCP) // sets it in place
		}
	}
	return out
}

// editedRequires is every reference the draft of p requires that p's edit
// sets, an offering's unpinned adapter aside (its binding check refuses it),
// and the interface among them ("" for none).
func editedRequires(p Plan) ([]Ref, string) {
	c := p.Change
	set := map[string]bool{}
	for _, v := range c.Edit.Set {
		for _, s := range stringLeaves(v) {
			set[s] = true
		}
	}
	var refs []Ref
	iface := ""
	for _, q := range draftOf(p).Requires {
		if q.Ref == "" || !set[q.Ref] {
			continue
		}
		if c.Kind == KindOffering && q.Kind == string(KindAdapter) && ParseRef(q.Ref).Digest == "" {
			continue // the binding's own check refuses it, OfferingRefNotPinned: one refusal per reference
		}
		refs = append(refs, ParseRef(q.Ref))
		if q.Kind == string(KindInterface) {
			iface = ParseRef(q.Ref).String()
		}
	}
	return refs, iface
}

// implementedNow is the newest published revision, pinned
// (oci://repo:version@digest), of the interface the published head of
// adapter c implements; "" when any of it does not read.
func (k *Kernel) implementedNow(ctx context.Context, c Change) string {
	head, r := k.head(ctx, c)
	if r != nil || head == "" {
		return ""
	}
	base, r := k.resolve(ctx, Ref{Repo: k.repoOf(ctx, c), Digest: head})
	if r != nil {
		return ""
	}
	for _, q := range base.Requires {
		if q.Kind == string(KindInterface) && q.Ref != "" {
			return k.NewestPinned(ctx, ParseRef(q.Ref).Repo)
		}
	}
	return ""
}

// NewestPinned is the head of repo as a pinned registry reference
// (oci://repo:version@digest), "" when it does not read.
func (k *Kernel) NewestPinned(ctx context.Context, repo string) string {
	repo = contract.TrimOCIScheme(repo)
	if k.o.Registry == nil {
		return ""
	}
	head, err := k.o.Registry.Head(ctx, repo)
	if err != nil || head == "" {
		return ""
	}
	b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head})
	if r != nil {
		return ""
	}
	return contract.OCIScheme + Ref{Repo: repo, Version: b.Version, Digest: head}.String()
}

// stringLeaves are the strings v holds at any depth.
func stringLeaves(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case map[string]any:
		var out []string
		for _, k := range slices.Sorted(maps.Keys(x)) {
			out = append(out, stringLeaves(x[k])...)
		}
		return out
	case []any:
		var out []string
		for _, item := range x {
			out = append(out, stringLeaves(item)...)
		}
		return out
	}
	return nil
}
