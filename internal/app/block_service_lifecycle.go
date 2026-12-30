package app

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// mixedLifecycleEdit refuses c, an edit of a published service revision
// that sets a path only the contract's next version sets
// (block.LifecyclePath, drafted by planLifecycle) beside pacto_edit's paths
// (block.ServiceEditPaths): the two engines each draft a next version, so a
// change takes the paths of one. It names the first such path, in order,
// and the edit paths it is set apart from; a revision start beside only
// such paths is refused too. nil when c sets none.
func mixedLifecycleEdit(c block.Change) *refusal.Refusal {
	var life, edit []string
	for _, key := range slices.Sorted(maps.Keys(c.Edit.Set)) {
		if block.LifecyclePath(key) {
			life = append(life, key)
		} else {
			edit = append(edit, key)
		}
	}
	switch n := len(edit); {
	case len(life) == 0:
		return nil
	case n == 0: // only a revision start keeps a lifecycle change from planLifecycle, which drafts from the newest version
		return refusal.New(refusal.ArgumentInvalid, "edit."+life[0], "The field "+life[0]+" is set by the contract's next version alone, from the newest version: drop the revision start.")
	case n == 1:
		return mixedRefusal(life[0], edit[0])
	}
	return mixedRefusal(life[0], strings.Join(edit[:len(edit)-1], ", ")+" and "+edit[len(edit)-1])
}

// mixedRefusal is mixedLifecycleEdit's refusal of key, set apart from the
// edit paths apart names.
func mixedRefusal(key, apart string) *refusal.Refusal {
	return refusal.New(refusal.ArgumentInvalid, "edit."+key, "The field "+key+" is set by the contract's next version alone, apart from "+apart+": set it in a change of its own.")
}

// planLifecycle drafts the next version of the service, offering or golden
// path c names from the newest version its repository holds (LifecycleDraft).
func planLifecycle(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	g, repo := blockRegistry{s}, cmp.Or(s.blockRepo(ctx, c, ""), path.Join(c.Registry, c.Name))
	head, err := g.Head(ctx, repo)
	if err != nil {
		return block.Plan{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error())
	}
	if head == "" {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", repo+" holds no published version of "+c.Name+" to change")
	}
	b, err := g.Resolve(ctx, block.Ref{Repo: repo, Digest: head})
	if err != nil {
		return block.Plan{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+"@"+head+": "+err.Error())
	}
	// The base keeps no declaration (baseFiles); a person's edit of an
	// offering starts from the newest version the installation accepts and
	// declares the new one as theirs (editBase).
	files := baseFiles(&contract.Bundle{FS: mapFS(b.Files)})
	var declarer *signerChoice
	var base editBase
	if oc, perr := contract.Parse(bytes.NewReader(files[DefaultContractPath])); perr == nil && oc.Service.Offering != "" {
		declarer = plannedDeclarer(ctx)
	}
	if declarer != nil {
		if base, err = s.editBase(ctx, s.store(BlockCallerOf(ctx).Declare), repo, true, false); err != nil {
			return block.Plan{}, err
		}
		if files = base.files; base.how == "" {
			declarer = nil // no version is accepted: the edit declares nothing
		}
	}
	p, err := block.LifecycleDraft(files[DefaultContractPath], c, time.Now())
	if err != nil {
		return p, err
	}
	// every kind keeps every other file of its bundle (a service's interface
	// specs, an offering's producers, schemas and templates): only its
	// contract changes, and the draft is checked whole (unified audit R4-38:
	// a service's deprecation was refused for the interface spec it dropped)
	maps.Copy(files, p.Files)
	if declarer != nil {
		vouched, _ := vouches(files[producer.OfferingFile], files[producer.OfferingFile], base, func(string) bool { return false })
		if err := s.declareBinding(files, *declarer, vouched); err != nil {
			return block.Plan{}, err
		}
	}
	p.Files, p.IntentDigest = files, filesDigest(files)
	return p, nil
}

// editsContract says c is an Edit of a published offering or golden path
// with no start: a path its kind lists set (EditPaths).
func editsContract(c block.Change) bool {
	return c.Start == nil && c.Action == "" && c.Edit != nil && len(c.Edit.Set) > 0
}

// publishContractEdit publishes p, an edit of only the fields every
// published contract's next version takes (block.ContractEditPaths: its
// summary and owner) on an offering or a golden path, as that next version,
// planned again (planLifecycle) and bound to p's intent digest: it needs no
// folder, so it is never refused as a lifecycle change (unified audit
// R12-34).
func publishContractEdit(ctx context.Context, s *Service, p block.Plan, a block.Approval) (block.Ref, error) {
	d, err := planLifecycle(ctx, s, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	c, err := contract.Parse(bytes.NewReader(d.Files[DefaultContractPath]))
	if err != nil {
		return block.Ref{}, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	repo := cmp.Or(s.blockRepo(ctx, p.Change, ""), path.Join(p.Change.Registry, p.Change.Name))
	return publishDraft(ctx, s, p, a, repo, c.Service.Version, d.Files, "the "+string(p.Change.Kind)+"'s edit")
}
