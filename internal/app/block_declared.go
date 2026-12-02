package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// declStore is where one installation document's signed declarations
// live: repo under the registry ("" without one), one <prefix><n> tag
// each, declaring kind ("" for the settings, which every reader of
// another kind refuses, and the other way round).
type declStore struct{ repo, prefix, kind string }

// ladderStore holds the platform map: ladder-<n> of <registry>/pacto-ladder.
func ladderStore(registry string) declStore {
	return declStore{repo: installationRepo(registry, oci.LadderRepository), prefix: "ladder-", kind: string(block.KindLadder)}
}

// gateStore holds the gate name: <name>-<n> of <registry>/pacto-gates, so
// one tag list names every gate.
func gateStore(registry, name string) declStore {
	return declStore{repo: installationRepo(registry, oci.GatesRepository), prefix: name + "-", kind: string(block.KindPolicy)}
}

// installationRepo is the installation repository name under registry, ""
// without one.
func installationRepo(registry, name string) string {
	if registry == "" {
		return ""
	}
	return oci.InstallationRepository(registry, name)
}

// what names the document st declares in a message.
func (st declStore) what() string { return cmp.Or(st.kind, string(block.KindSettings)) }

// republish plans pl's change again with plan: what it refuses now, or
// PlanStale when its intent moved since the plan a person reviewed.
func republish(ctx context.Context, plan func(context.Context, block.Change) (block.Plan, error), pl block.Plan) (block.Plan, error) {
	fresh, err := plan(ctx, pl.Change)
	switch {
	case err != nil:
		return fresh, err
	case len(fresh.Refusals) > 0:
		return fresh, &fresh.Refusals[0]
	case fresh.IntentDigest != pl.IntentDigest:
		return fresh, refusal.New(refusal.PlanStale, "plan", "the "+string(pl.Change.Kind)+" or the newest declaration moved since the plan: plan the change again and review the new plan")
	}
	return fresh, nil
}

// publishDeclaration signs values as the caller and pushes them as the
// next declaration of st, over d.Base: a key d says needs a person is
// SettingNeedsPerson unless a person signs, and an unsigned declaration is
// never written.
func (s *Service) publishDeclaration(ctx context.Context, st declStore, values map[string]any, d DocumentPlan, a block.Approval) (block.Ref, error) {
	if st.repo == "" {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "registry", "the "+st.what()+" declaration is published under the registry: pass --registry")
	}
	bc := BlockCallerOf(ctx)
	o := bc.Declare.Signing
	o.Login, o.Draft = bc.Declare.Login, bc.Declare.Draft || a.Agent
	c, err := s.declareSigner(ctx, o, a.Agent)
	switch {
	case err != nil:
		return block.Ref{}, err
	case c.Source == signerNone:
		return block.Ref{}, refusal.New(refusal.SignerUnavailable, "--sign-key", "a "+st.what()+" declaration is signed, and "+c.Why+": log in, or pass --sign-key for keys no person must decide")
	case len(d.NeedsPerson) > 0 && (a.Agent || c.Class != delivery.ClassHuman):
		return block.Ref{}, refusal.New(refusal.SettingNeedsPerson, d.NeedsPerson[0], "only a person changes "+strings.Join(d.NeedsPerson, ", ")+": hand the plan to a person, who publishes it")
	}
	doc, _ := yaml.Marshal(values) // decoded values always marshal
	tag, dgst, err := s.writeDeclaration(ctx, c.Signer, st, d.Base, delivery.SettingsDeclaration{Values: string(doc), Agent: a.Agent,
		OnBehalfOf: a.OnBehalfOf, RollbackOf: d.RollbackOf})
	if err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: st.repo, Version: tag, Digest: dgst}, nil
}

// writeDeclaration signs d with signer and pushes it to st under the next
// free <prefix><n> tag, returning the tag and the manifest digest. A newest
// declaration that is no longer base, or a number another publish took
// meanwhile, is VersionConflict: the plan it diffed against moved.
func (s *Service) writeDeclaration(ctx context.Context, signer delivery.Signer, st declStore, base string, d delivery.SettingsDeclaration) (string, string, error) {
	d.Kind = st.kind
	bundle, err := delivery.SignSettings(ctx, signer, d)
	if err != nil {
		return "", "", fmt.Errorf("signing the %s declaration: %w", st.what(), err)
	}
	r, err := s.writeRepo(nil, st.repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, st.prefix)
	}
	if err != nil {
		return "", "", fmt.Errorf("listing the %s declarations in %s: %w", st.what(), st.repo, err)
	}
	newest, n := delivery.NewestTag(tags, st.prefix)
	now := ""
	if newest != "" {
		desc, err := r.Resolve(ctx, newest)
		if err != nil {
			return "", "", fmt.Errorf("reading %s:%s: %w", st.repo, newest, err)
		}
		now = desc.Digest.String()
	}
	if now != base {
		return "", "", refusal.New(refusal.VersionConflict, st.repo, "the newest "+st.what()+" declaration in "+st.repo+" is no longer the one the plan read: plan the change again")
	}
	tag := st.prefix + strconv.Itoa(n+1)
	art := ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, bundle, nil, nil)
	err = ocireferrer.PushWriteOnce(ctx, r, art, tag)
	if errors.Is(err, ocireferrer.ErrTagTaken) {
		return "", "", refusal.New(refusal.VersionConflict, st.repo, "another publish took "+tag+" in "+st.repo+": plan the change again")
	}
	return tag, art.ManifestDesc.Digest.String(), err
}

// InstalledMap is the newest platform map published under registry and
// its digest: nil and "" when none was, RegistryUnreadable when it could
// not be read (never read as "no map").
func (s *Service) InstalledMap(ctx context.Context, registry string) (*block.PlatformMap, string, error) {
	st := ladderStore(registry)
	values, dgst, err := s.readDeclaration(ctx, st, "")
	if err != nil {
		return nil, "", refusal.New(refusal.RegistryUnreadable, st.repo, "reading the platform map in "+st.repo+": "+err.Error())
	}
	if values == nil {
		return nil, "", nil
	}
	m, err := block.ParsePlatformMap(values)
	if err != nil {
		return nil, "", refusal.New(refusal.RegistryUnreadable, st.repo, st.repo+"@"+dgst+" carries no readable platform map: "+err.Error())
	}
	return &m, dgst, nil
}

// InstalledGates is the type of each gate published under registry, by
// name, from its newest declaration; RegistryUnreadable when one could not
// be read.
// ponytail: one fetch per gate; a gate index if gates reach the hundreds.
func (s *Service) InstalledGates(ctx context.Context, registry string) (map[string]string, error) {
	repo := installationRepo(registry, oci.GatesRepository)
	out := map[string]string{}
	if repo == "" {
		return out, nil
	}
	r, err := s.writeRepo(nil, repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, "")
	}
	if err != nil {
		return nil, refusal.New(refusal.RegistryUnreadable, repo, "listing the gates in "+repo+": "+err.Error())
	}
	for _, t := range tags {
		name := t[:max(strings.LastIndex(t, "-"), 0)]
		if _, seen := out[name]; seen || name == "" {
			continue
		}
		if tag, _ := delivery.NewestTag([]string{t}, name+"-"); tag == "" {
			continue // a tag no gate declaration carries
		}
		values, _, err := s.readDeclaration(ctx, gateStore(registry, name), "")
		if err != nil {
			return nil, refusal.New(refusal.RegistryUnreadable, repo, "reading the gate "+name+" in "+repo+": "+err.Error())
		}
		out[name], _ = values["type"].(string)
	}
	return out, nil
}
