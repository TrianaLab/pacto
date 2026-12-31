package app

import (
	"context"
	"fmt"
	"maps"
	"path"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// compose points d at the composed offering raw names (D3): its contract
// carries service.parts in place of implements, each part pinned to a
// digest (a bare offering name to the newest version the registry
// publishes), judged by block.ComposeRefusal, and it binds no adapter.
func (pl bindingPlanner) compose(ctx context.Context, c block.Change, d *bindingDraft, raw any) error {
	parts, err := block.DecodeParts(raw)
	if err != nil {
		return err
	}
	if oc := d.oldContract; oc != nil {
		if old, err := contract.Parse(strings.NewReader(string(oc))); err == nil && old.Service.Implements != nil {
			return refusal.New(refusal.ArgumentInvalid, block.PartsPath, "The offering "+d.repo+" implements "+old.Service.Implements.Ref+
				": a composed offering is an offering of its own, so name it differently")
		}
	}
	registry := path.Dir(d.repo)
	for i := range parts {
		at := fmt.Sprintf("%s[%d].ref", block.PartsPath, i)
		ref, err := pl.s.offeringRef(ctx, registry, at, parts[i].Ref)
		if err != nil {
			return err
		}
		r := block.ParseRef(contract.TrimOCIScheme(ref))
		if r.Digest == "" {
			return refusal.New(refusal.OfferingRefNotPinned, at, "The part reference "+parts[i].Ref+" names no digest: pin the offering, or name it by its bare name")
		}
		parts[i].Ref = contract.OCIScheme + r.Repo + "@" + r.Digest
	}
	if err := block.ComposeRefusal(d.repo, parts, pl.s.partReader(ctx)); err != nil {
		return err
	}
	if d.files[DefaultContractPath] == nil {
		if c.Owner == "" {
			return block.OwnerRequiredFirst(c.Name, "offered")
		}
		d.files[DefaultContractPath] = fmt.Appendf(nil, "pactoVersion: %q\nservice:\n  name: %s\n  version: 1.0.0\n  owner: {team: %s}\n  offering: %s\n",
			contract.Current(), c.Name, c.Owner, c.Name)
	}
	out, err := producer.SetYAML(d.files[DefaultContractPath], []string{"service", "parts"}, parts)
	if err != nil {
		return refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	d.files[DefaultContractPath] = out
	return nil
}

// partReader reads a pinned part reference through the kernel's registry:
// its contract and closed parameter schema, nil when it does not read.
func (s *Service) partReader(ctx context.Context) block.PartReader {
	return func(ref string) (*contract.Contract, schemax.Doc) {
		r := block.ParseRef(contract.TrimOCIScheme(ref))
		b, err := blockRegistry{s}.Resolve(ctx, block.Ref{Repo: r.Repo, Digest: r.Digest})
		if err != nil {
			return nil, nil
		}
		c, rerr := block.ContractOf(b)
		if rerr != nil {
			return nil, nil
		}
		return c, b.Params
	}
}

// claimParts is set with each composed offering its add_configuration_refs
// adds claimed part by part (block.ClaimRefs, D3).
func (s *Service) claimParts(ctx context.Context, set map[string]any) (map[string]any, error) {
	refs, _ := set["add_configuration_refs"].([]any)
	out, expanded, err := block.ClaimRefs(refs, s.partReader(ctx))
	if err != nil || !expanded {
		return set, err
	}
	set = maps.Clone(set)
	set["add_configuration_refs"] = out
	return set, nil
}
