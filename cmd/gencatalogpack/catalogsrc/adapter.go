package catalogsrc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// entryAtRepo is the entry of the tree published at repo under any base:
// the one whose pack path ends repo after /catalog/.
func (s *Source) entryAtRepo(repo string) (Entry, bool) {
	for _, e := range s.Entries {
		if strings.HasSuffix(repo, "/catalog/"+e.PackPath()) {
			return e, true
		}
	}
	return Entry{}, false
}

// renderAdapter is check 9 of the adapter block b: the render leg. A leg
// that fails is a refusal (the check fails) naming every fixture that
// broke; a renderer that could not run leaves the check not run.
func (s *Source) renderAdapter(ctx context.Context, b block.Block, run RenderRunner) error {
	c, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if err != nil {
		return err
	}
	rep, err := s.renderLeg(ctx, adapterkit.Bundle{Ref: b.Ref.String(), Contract: c, Files: b.Files}, run)
	if err != nil || rep.Result != adapterkit.ResultFailed {
		return err
	}
	msgs := make([]string, len(rep.Refusals))
	for i, r := range rep.Refusals {
		msgs[i] = "[" + string(r.Code) + "] " + r.Message
	}
	return refusal.New(rep.Refusals[0].Code, rep.Refusals[0].Path, strings.Join(msgs, "; "))
}

// renderLeg runs the render leg of the kit over adapter against the tree's
// interface it implements, with the fixture seed its canonical digest
// gives, rendering through run with the functions its package depends on.
func (s *Source) renderLeg(ctx context.Context, adapter adapterkit.Bundle, run RenderRunner) (adapterkit.RenderReport, error) {
	ie, ok := s.interfaceOf(adapter.Contract)
	if !ok {
		return adapterkit.RenderReport{}, errors.New("the tree holds no interface the adapter implements")
	}
	ib, err := s.Bundle(ctx, ie)
	if err != nil {
		return adapterkit.RenderReport{}, err
	}
	doc, err := producer.ParseBinding(adapter.Files[adapterkit.AdapterFile])
	if err != nil {
		return adapterkit.RenderReport{}, err
	}
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(doc.Producer))
	pkg, ok := s.entryAtRepo(repo)
	if !ok || pkg.Kind != catalogpack.KindPackage {
		return adapterkit.RenderReport{}, fmt.Errorf("the adapter's producer %q is no package of the tree", doc.Producer)
	}
	iface := adapterkit.Bundle{Contract: ib.Contract, Files: adapterkit.FilesOf(ib.FS)}
	seed := adapterkit.SeedOf(adapterkit.CanonicalDigest(adapter.Files))
	return adapterkit.Render(ctx, iface, adapter, seed, s.kitRunner(run, pkg))
}

// kitRunner renders one composite through one Composition with the
// crossplane CLI (run), with the functions the package pkg depends on and
// the required resources the kit passes.
func (s *Source) kitRunner(run RenderRunner, pkg Entry) adapterkit.RenderRunner {
	return func(ctx context.Context, xr, comp, required []byte) ([]byte, error) {
		var meta struct {
			Spec struct {
				DependsOn []dependency `yaml:"dependsOn"`
			}
		}
		if err := readYAML(filepath.Join(s.dir(pkg), packageMeta), &meta); err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp("", "gencatalogpack-kit-")
		if err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		files := []string{filepath.Join(dir, "xr.yaml"), filepath.Join(dir, "composition.yaml"), filepath.Join(dir, "functions.yaml")}
		for i, data := range [][]byte{xr, comp, functionObjects(meta.Spec.DependsOn)} {
			if err := os.WriteFile(files[i], data, 0o600); err != nil {
				return nil, err
			}
		}
		args := []string{"render", files[0], files[1], files[2]}
		if len(required) > 0 {
			req := filepath.Join(dir, "required.yaml")
			if err := os.WriteFile(req, required, 0o600); err != nil {
				return nil, err
			}
			args = append(args, "-e", req)
		}
		return run(ctx, args...)
	}
}

// Proofs are the conformance proofs (adapterkit.Proof) of the built pack's
// adapters, by entry name: the static leg over the adapter and the
// interface as built, the render leg through run (a renderer that could
// not run leaves the render result empty, a leg that did not run). An
// adapter the static leg refuses, or whose render leg fails, has no proof
// and fails the call.
func (b *Built) Proofs(ctx context.Context, s *Source, run RenderRunner) (map[string]adapterkit.Proof, error) {
	out := map[string]adapterkit.Proof{}
	var errs []error
	for _, e := range b.Pack.Entries {
		if e.Kind != catalogpack.KindAdapter {
			continue
		}
		p, err := b.proof(ctx, s, e, run)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Name, err))
			continue
		}
		out[e.Name] = p
	}
	return out, errors.Join(errs...)
}

// proof is the conformance proof of the built adapter entry e.
func (b *Built) proof(ctx context.Context, s *Source, e catalogpack.Entry, run RenderRunner) (adapterkit.Proof, error) {
	ab := b.Bundles[e.Path()]
	adapter := adapterkit.Bundle{Ref: e.Ref, Contract: ab.Contract, Files: adapterkit.FilesOf(ab.FS)}
	ref := ab.Contract.Service.Implements.Ref
	ib, err := builtStore{b}.Pull(ctx, ref)
	if err != nil {
		return adapterkit.Proof{}, err
	}
	repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	rep := adapterkit.Static(adapterkit.Bundle{Ref: repo + "@" + digest, Contract: ib.Contract, Files: adapterkit.FilesOf(ib.FS)}, adapter)
	if len(rep.Refusals) > 0 {
		r := rep.Refusals[0]
		return adapterkit.Proof{}, fmt.Errorf("the static leg refuses it: [%s] %s %s", r.Code, r.Path, r.Message)
	}
	leg, err := s.renderLeg(ctx, adapter, run)
	switch {
	case errors.Is(err, adapterkit.ErrRendererUnavailable):
	case err != nil:
		return adapterkit.Proof{}, err
	case leg.Result == adapterkit.ResultFailed:
		r := leg.Refusals[0]
		return adapterkit.Proof{}, fmt.Errorf("the render leg fails: [%s] %s", r.Code, r.Message)
	}
	return adapterkit.Proof{Interface: rep.Interface, Core: rep.Core, Adapter: rep.Adapter, Kit: adapterkit.KitVersion, Seed: leg.Seed,
		Serves: rep.Serves, Narrows: rep.Narrows, Guarantees: rep.Guarantees, Render: leg.Result, Platform: leg.Platform}, nil
}

// Published compares every entry of the built pack with what head reads
// published at its version (the digest, "" when absent): absent and
// identical pass; a conflict is listed. Each line says what was found;
// an error is a registry head could not read.
func (b *Built) Published(ctx context.Context, head func(ctx context.Context, ref string) (string, error)) (lines, conflicts []string, err error) {
	for _, e := range b.Pack.Entries {
		at := e.Repo() + ":" + e.Version
		d, err := head(ctx, at)
		switch {
		case err != nil:
			return lines, conflicts, fmt.Errorf("reading %s: %w", at, err)
		case d == "":
			lines = append(lines, "absent    "+at)
		case d == e.Digest():
			lines = append(lines, "identical "+at)
		default:
			lines = append(lines, fmt.Sprintf("conflict  %s: published %s, built %s", at, d, e.Digest()))
			conflicts = append(conflicts, at)
		}
	}
	return lines, conflicts, nil
}
