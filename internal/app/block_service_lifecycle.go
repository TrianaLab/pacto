package app

import (
	"cmp"
	"context"
	"maps"
	"path"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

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
	p, err := block.LifecycleDraft(b.Files[DefaultContractPath], c, time.Now())
	if err != nil {
		return p, err
	}
	// every kind keeps every other file of its bundle (a service's interface
	// specs, an offering's producers, schemas and templates): only its
	// contract changes, and the draft is checked whole (unified audit R4-38:
	// a service's deprecation was refused for the interface spec it dropped)
	files := maps.Clone(b.Files)
	maps.Copy(files, p.Files)
	p.Files, p.IntentDigest = files, filesDigest(files)
	return p, nil
}

// editsContract says c is an Edit of a published offering or golden path
// with no start: a path its kind lists set (EditPaths).
func editsContract(c block.Change) bool {
	return c.Start == nil && c.Action == "" && c.Edit != nil && len(c.Edit.Set) > 0
}
