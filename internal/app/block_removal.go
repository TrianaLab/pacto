package app

import (
	"cmp"
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// removalRecordType is the artifact type of the record a delete or a retire
// writes for the Audit log.
const removalRecordType = "application/vnd.pacto.removal.v1+json"

// removalRecord is the body of a removal record: plain data.
type removalRecord struct {
	Action  string `json:"action"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Actor   string `json:"actor,omitempty"`
	At      string `json:"at"`
}

// removalRecorder is a kind's planner that, once it published a delete or a
// retire (no draft), writes the removal's record through ociindex.Record:
// every surface's publish of every kind goes through it (blockPlanners), so
// the Audit log says what was removed, by whom, and keeps it in the team the
// object belonged to once the fleet forgets it.
type removalRecorder struct {
	block.Planner
	s *Service
}

// Publish publishes p through the kind's planner, then records its removal.
func (r removalRecorder) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	ref, err := r.Planner.Publish(ctx, p, a)
	c := p.Change
	if err != nil || a.Agent || c.Action != block.ActionDelete && c.Action != block.ActionRetire {
		return ref, err
	}
	sn := seen(ctx)
	if sn.Declared != nil && sn.Declared.Draft {
		return ref, nil
	}
	if err := r.s.recordRemoval(ctx, c, ref, cmp.Or(signerOf(sn), a.OnBehalfOf)); err != nil {
		return ref, refusal.New(refusal.RegistryUnreadable, ref.Repo, "The block "+c.Name+" was removed, but recording the removal failed: "+err.Error()+"; the Audit log does not show it")
	}
	return ref, nil
}

// signerOf is who signed the publish sn saw, or "".
func signerOf(sn *BlockSeen) string {
	switch {
	case sn.Declared != nil:
		return sn.Declared.Plan.Signer.Subject
	case sn.DeclarePlan != nil:
		return sn.DeclarePlan.Signer.Subject
	}
	return ""
}

// recordRemoval writes the record of c's removal, published at ref, by
// actor: a referrer of the version ref names, else a version of ref's
// repository of its own, with the owner the caller's fleet serves for c's
// object (ociindex.Record). A removal that wrote nowhere records nothing.
func (s *Service) recordRemoval(ctx context.Context, c block.Change, ref block.Ref, actor string) error {
	if ref.Repo == "" {
		return nil
	}
	caller := BlockCallerOf(ctx)
	served := caller.Declare.Fleet.ServedOwners()
	left := false
	if c.Kind == block.KindService && caller.Declare.Fleet != nil {
		for _, sv := range caller.Declare.Fleet.Services {
			left = left || sv.Name == c.Name && len(sv.Revisions) > 1
		}
	}
	action := block.RemovalAction(c, left)
	now := s.env().now().UTC()
	body, _ := json.Marshal(removalRecord{Action: action, Kind: string(c.Kind), Name: c.Name, Version: c.Version, Actor: actor, At: now.Format(time.RFC3339)}) // plain data
	owners := func(o string) string {
		if k := served[o]; k != "" || c.Kind != block.KindService || ref.Digest == "" {
			return k
		}
		// a caller with no fleet (the CLI): the owner the contract it published declares
		if b, err := s.resolveOCIBundle(ctx, ref.Repo+"@"+ref.Digest); err == nil && b.Contract != nil {
			return b.Contract.Service.Owner.KeyString()
		}
		return ""
	}
	ann := ociindex.Record(owners, map[string]string{ociindex.AnnAction: action, ociindex.AnnActor: actor,
		ociindex.AnnObject: c.Name, ociindex.AnnCreated: now.Format(time.RFC3339)})
	reg := s.store(caller.Declare)
	if ref.Digest != "" {
		_, err := publish.AttachRecord(ctx, reg, ref.Repo, ref.Digest, removalRecordType, body, ann)
		return err
	}
	d, err := reg.Write(ctx, ref.Repo, publish.Blob(removalRecordType, body, ann))
	if err == nil {
		err = reg.Tag(ctx, ref.Repo, d, action+"-"+c.Name+"-"+strconv.FormatInt(now.Unix(), 10))
	}
	return err
}
