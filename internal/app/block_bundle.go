package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// BundleWrite is pacto push's or pacto publish's write of a service's own
// bundle from its folder, which the service planner plans and publishes
// like every other service change: exactly one is set.
type BundleWrite struct {
	Push    *PushOptions
	Publish *PublishOptions
}

// PushBlock is pacto push through the block kernel: the service planner
// plans the push of the folder's bundle, then publishes that plan.
func (s *Service) PushBlock(ctx context.Context, opts PushOptions) (*PushResult, error) {
	sn := &BlockSeen{}
	err := s.writeBundle(ctx, BundleWrite{Push: &opts}, sn)
	return sn.Pushed, err
}

// PublishBlock is pacto publish through the block kernel: the service
// planner plans the publish of the folder's contract (with opts.Plan, the
// publish plan is all it does), then publishes that plan.
func (s *Service) PublishBlock(ctx context.Context, opts PublishOptions) (*publish.Result, error) {
	sn := &BlockSeen{}
	err := s.writeBundle(ctx, BundleWrite{Publish: &opts}, sn)
	return sn.Published, err
}

// writeBundle plans w as a service change and, unless it only plans,
// publishes the plan, as a person: the engine's result lands in sn.
func (s *Service) writeBundle(ctx context.Context, w BundleWrite, sn *BlockSeen) error {
	caller := BlockCallerOf(ctx)
	caller.Bundle, caller.Seen = &w, sn
	ctx = WithBlockCaller(ctx, caller)
	k := s.BlockKernel()
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindService, Registry: bundleRegistry(w)})
	if err != nil || w.Publish != nil && w.Publish.Plan {
		return err
	}
	_, err = k.Publish(ctx, p, block.Approval{})
	return err
}

// bundleRegistry is the registry path w writes the service under, where
// the services its uses name live: the push reference's domain, else the
// publish registry; "" leaves it to the change.
func bundleRegistry(w BundleWrite) string {
	if w.Push != nil {
		return contract.OCIDomain(w.Push.Ref)
	}
	return strings.TrimSuffix(contract.TrimOCIScheme(w.Publish.Registry), "/")
}

// planBundle plans w: its intent names the folder's contract and every
// option the write takes. A publish plan (opts.Plan) runs the publish
// engine's own plan, which writes nothing.
func planBundle(ctx context.Context, s *Service, w BundleWrite) (block.Plan, error) {
	intent, name := s.bundleIntent(w)
	if o := w.Publish; o != nil && o.Plan {
		res, err := s.Publish(ctx, *o)
		seen(ctx).Published = res
		if err != nil {
			return block.Plan{}, err
		}
	}
	return block.Plan{Name: name, IntentDigest: intent, Content: bundleContent(w)}, nil
}

// bundleContent is every file w packs, read for the kernel's secret scan:
// the bundle a CI run read, else the folder as .pactoignore leaves it. A
// folder that cannot be read is the engine's error to give.
func bundleContent(w BundleWrite) map[string][]byte {
	dir := ""
	switch {
	case w.Push != nil:
		dir = defaultPath(w.Push.Path)
	case w.Publish.Bundle != nil && w.Publish.Bundle.FS != nil:
		files, _ := block.FilesOf(w.Publish.Bundle.FS)
		return files
	default:
		dir = defaultPath(w.Publish.Path)
	}
	b, err := readLocalBundle(dir)
	if err != nil {
		return nil
	}
	files, _ := block.FilesOf(b.FS)
	return files
}

// publishBundle writes the plan p reviewed through the push or publish
// engine, refused with PlanStale when the folder or the options moved
// since the plan.
func publishBundle(ctx context.Context, s *Service, w BundleWrite, p block.Plan) (block.Ref, error) {
	if intent, _ := s.bundleIntent(w); intent != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "plan", "the contract folder or the options changed since the plan: plan the write again")
	}
	if w.Push != nil {
		res, err := s.Push(ctx, *w.Push)
		seen(ctx).Pushed = res
		if err != nil {
			return block.Ref{}, err
		}
		return block.ParseRef(contract.TrimOCIScheme(res.Ref) + "@" + res.Digest), nil
	}
	res, err := s.Publish(ctx, *w.Publish)
	seen(ctx).Published = res
	if err != nil {
		return block.Ref{}, err
	}
	return block.ParseRef(res.Deploy), nil
}

// bundleIntent is the digest of what w writes and the service the folder
// names: the folder's pacto.yaml (or the bundle a CI run read), its source
// revision for a publish and the options. ponytail: a push folder's other
// files are read again by the engine, not bound here; bind the bundle
// digest when plan and publish stop running in one process.
func (s *Service) bundleIntent(w BundleWrite) (intent, name string) {
	var dir, opts string
	var raw []byte
	switch {
	case w.Push != nil:
		o := w.Push
		dir, opts = defaultPath(o.Path), fmt.Sprintf("push %q force=%t index=%q key=%q %#v", o.Ref, o.Force, o.Index, o.SignKeyPath, o.Overrides)
	default:
		o := w.Publish
		dir = defaultPath(o.Path)
		opts = fmt.Sprintf("publish revision=%q image=%q registry=%q key=%q tlog=%t index=%q %#v", s.localInputs(dir, o.Revision).Commit,
			o.Image, o.Registry, o.SignKey, !o.NoTransparencyLog, o.Index, o.Overrides)
		if o.Bundle != nil {
			raw = o.Bundle.RawYAML
		}
	}
	if raw == nil {
		raw, _ = os.ReadFile(filepath.Join(dir, DefaultContractPath)) // ponytail: an unreadable folder is the engine's error to give
	}
	if c, err := contract.Parse(bytes.NewReader(raw)); err == nil {
		name = c.Service.Name
	}
	return filesDigest(map[string][]byte{DefaultContractPath: raw, "options": []byte(opts)}), name
}
