package app

import (
	"context"
	"path"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// planLifecycle drafts the next version of the service c names from the
// newest version its repository holds (LifecycleDraft).
func planLifecycle(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	g, repo := blockRegistry{s}, path.Join(c.Registry, c.Name)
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
	return block.LifecycleDraft(b.Files[DefaultContractPath], c, time.Now())
}
