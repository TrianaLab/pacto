package app

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// declStore is where one installation document's signed declarations
// live: repo under the registry ("" without one), one <prefix><n> tag
// each, declaring kind ("" for the settings, which every reader of
// another kind refuses, and the other way round).
type declStore struct{ repo, prefix, kind string }

// ladderStore holds the platform map: ladder-<n> of <registry>/pacto-ladder.
func ladderStore(registry string) declStore {
	return declStore{repo: installationRepo(registry, oci.LadderRepository), prefix: delivery.LadderTagPrefix, kind: string(block.KindLadder)}
}

// gateStore holds the gate name: <name>-<n> of <registry>/pacto-gates, so
// one tag list names every gate.
func gateStore(registry, name string) declStore {
	return declStore{repo: installationRepo(registry, oci.GatesRepository), prefix: name + "-", kind: string(block.KindPolicy)}
}

// placementStore holds the placement name: <name>-<n> of
// <registry>/pacto-placements, so one tag list names every placement.
func placementStore(registry, name string) declStore {
	return declStore{repo: installationRepo(registry, oci.PlacementsRepository), prefix: name + "-", kind: string(block.KindPlacement)}
}

// stageStore holds the Stage name: <name>-<n> of <registry>/pacto-stages,
// so one tag list names every Stage the promoter applies.
func stageStore(registry, name string) declStore {
	return declStore{repo: installationRepo(registry, oci.StagesRepository), prefix: name + "-", kind: string(block.KindStage)}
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
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "registry", "the "+st.what()+" declaration is published under the registry: "+refusal.NameRegistry)
	}
	bc := BlockCallerOf(ctx)
	o := bc.Declare.Signing
	o.Login, o.Draft = bc.Declare.Login, bc.Declare.Draft || a.Agent
	c, err := s.declareSigner(ctx, o, a.Agent)
	switch {
	case err != nil:
		return block.Ref{}, err
	case c.Source == signerNone:
		return block.Ref{}, refusal.New(refusal.SignerUnavailable, "--sign-key", "a "+st.what()+" declaration is signed, and "+c.Why+": log in, or "+refusal.Arg("--sign-key <key>")+" for keys no person must decide")
	case len(d.NeedsPerson) > 0 && (a.Agent || c.Class != delivery.ClassHuman):
		return block.Ref{}, refusal.New(refusal.SettingNeedsPerson, d.NeedsPerson[0], "only a person changes "+block.FieldsSaid(d.NeedsPerson)+": hand the plan to a person, who publishes it")
	}
	doc, _ := yaml.Marshal(values) // decoded values always marshal
	tag, dgst, err := s.writeDeclaration(ctx, c.Signer, st, d.Base, delivery.SettingsDeclaration{Values: string(doc), Agent: a.Agent,
		OnBehalfOf: a.OnBehalfOf, RollbackOf: d.RollbackOf})
	if err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: st.repo, Version: tag, Digest: dgst}, nil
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
		return nil, "", refusal.New(refusal.RegistryUnreadable, st.repo, "The revision "+st.repo+"@"+dgst+" carries no readable platform map: "+err.Error())
	}
	return &m, dgst, nil
}

// InstalledGates is the type of each gate published under registry, by
// name, from its newest declaration; RegistryUnreadable when one could not
// be read.
func (s *Service) InstalledGates(ctx context.Context, registry string) (map[string]string, error) {
	decls, err := s.newestDeclarations(ctx, installationRepo(registry, oci.GatesRepository), "gate", func(name string) declStore { return gateStore(registry, name) })
	out := map[string]string{}
	for name, values := range decls {
		out[name], _ = values["type"].(string)
	}
	return out, err
}

// InstalledPlacements is each placement published under registry, by
// name, from its newest declaration; RegistryUnreadable when one could not
// be read or does not parse.
func (s *Service) InstalledPlacements(ctx context.Context, registry string) (map[string]block.Placement, error) {
	decls, err := s.newestDeclarations(ctx, installationRepo(registry, oci.PlacementsRepository), "placement", func(name string) declStore { return placementStore(registry, name) })
	if err != nil {
		return nil, err
	}
	out := map[string]block.Placement{}
	for name, values := range decls {
		if out[name], err = block.ParsePlacement(values); err != nil {
			return nil, refusal.New(refusal.RegistryUnreadable, name, "the placement "+name+" carries no readable placement: "+err.Error())
		}
	}
	return out, nil
}

// newestDeclarations is the values of the newest declaration of each name
// in repo (one <name>-<n> tag each; none without a repo), read from the
// store each name's store names; the empty declaration removed its name.
// RegistryUnreadable, naming what, when one could not be read.
// ponytail: one fetch per name; an index if they reach the hundreds.
func (s *Service) newestDeclarations(ctx context.Context, repo, what string, store func(string) declStore) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	if repo == "" {
		return out, nil
	}
	r, err := s.writeRepo(nil, repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, "")
	}
	if err != nil {
		return nil, refusal.New(refusal.RegistryUnreadable, repo, "listing the "+what+"s in "+repo+": "+err.Error())
	}
	seen := map[string]bool{}
	for _, t := range tags {
		name := t[:max(strings.LastIndex(t, "-"), 0)]
		if seen[name] || name == "" {
			continue
		}
		if tag, _ := delivery.NewestTag([]string{t}, name+"-"); tag == "" {
			continue // a tag no declaration of this kind carries
		}
		seen[name] = true
		values, _, err := s.readDeclaration(ctx, store(name), "")
		if err != nil {
			return nil, refusal.New(refusal.RegistryUnreadable, repo, "reading the "+what+" "+name+" in "+repo+": "+err.Error())
		}
		if len(values) > 0 {
			out[name] = values
		}
	}
	return out, nil
}

// SeedDeclaration writes values as the first declaration of the
// installation document of kind (ladder, policy, stage or placement) named
// name under registry, signed by signer: how cmd/seedregistry ships one
// block of every kind with no person to sign (unified audit V22). A
// planned publish goes through the kernel instead.
func (s *Service) SeedDeclaration(ctx context.Context, signer delivery.Signer, kind block.Kind, registry, name, values string) error {
	st, ok := map[block.Kind]declStore{block.KindLadder: ladderStore(registry), block.KindPolicy: gateStore(registry, name),
		block.KindStage: stageStore(registry, name), block.KindPlacement: placementStore(registry, name)}[kind]
	if !ok {
		return fmt.Errorf("no installation document of kind %s to seed", kind)
	}
	_, _, err := s.writeDeclaration(ctx, signer, st, "", delivery.SettingsDeclaration{Values: values})
	return err
}
