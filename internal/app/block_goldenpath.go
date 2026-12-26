package app

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// goldenPathPlanner plans the golden-path kind: a service created from the
// golden path its start pins (start golden-path), and a golden path
// accepted from a template a catalog holds (start inferred, the template's
// <namespace>/<name>, read by the caller), both through the declare engine;
// a service moved to a newer revision of the golden path it came from
// (start upgrade-origin), in the caller's working tree; and a golden path
// another installation published, imported by digest as a template
// (start import). With no start, the next version of a published golden
// path sets its summary or owner (Edit).
type goldenPathPlanner struct{ s *Service }

// Plan plans the created service c names. A golden path whose signature
// no template key verified is refused BlockSignatureUnverified: nothing is
// stored, and the refusal says where a person registers the key.
func (pl goldenPathPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if editsContract(c) {
		return planLifecycle(ctx, pl.s, c) // a golden path is a published contract: its next version drops a dependency or sets its summary or owner
	}
	if c.Start.Name() == "import" {
		return importPlanner{pl.s, block.KindGoldenPath}.Plan(ctx, c)
	}
	if c.Start.Name() == "upgrade-origin" {
		u, err := pl.upgrade(ctx, c)
		if err != nil {
			return block.Plan{}, err
		}
		return u.plan(), nil
	}
	req, err := goldenPathRequest(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	rule, err := originRule(ctx, c, req.Service)
	if err != nil {
		return block.Plan{}, err
	}
	p, err := planDeclared(ctx, pl.s, req)
	if r, ok := refusal.As(err); ok && r.Code == refusal.BlockSignatureUnverified {
		r.Message += "; " + whoSigns
		r = r.WithCLI(templateKeyNext)
		p.NeedsPerson, p.Refusals = []refusal.Code{r.Code}, []refusal.Refusal{*r}
	}
	if dp := seen(ctx).DeclarePlan; err == nil && dp != nil && dp.Create != nil {
		holdSensitive(&p, dp.Create.Sensitive)
	}
	if err == nil && rule != nil {
		p.IntentDigest = withRuleIntent(ctx, p.IntentDigest, *rule)
	}
	return p, err
}

// holdSensitive lists each sensitive file a created service gets apart and
// holds the plan for a person (TemplateFileSensitive): an agent's publish
// stays a draft a person reviews.
func holdSensitive(p *block.Plan, files []string) {
	for _, f := range files {
		p.Notes = append(p.Notes, block.Note{Code: refusal.TemplateFileSensitive, Path: f,
			Message: "a sensitive file (CI, code owners, a Dockerfile or a secret reference): a person reviews it before the service is published"})
	}
	if len(files) > 0 {
		p.NeedsPerson = append(p.NeedsPerson, refusal.TemplateFileSensitive)
	}
}

// withRuleIntent binds the declare engine's intent to the origin rule and
// the map it is written over.
func withRuleIntent(ctx context.Context, intent string, rule block.MapAssignment) string {
	return filesDigest(map[string][]byte{"intent": []byte(intent), "ladder": []byte(rule.Ladder), "base": []byte(BlockCallerOf(ctx).MapBase)})
}

// Publish writes the created service as the declare engine does. A golden
// path accepted with a ladder first publishes the platform map with its
// origin rule, signed as the caller (only a person changes the map), so a
// refused map write leaves nothing written. An upgrade is planned again and
// written into the caller's working tree, never pushed: the person or agent
// proposes it from there.
func (pl goldenPathPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if editsOnlyContractFields(p.Change) {
		return publishContractEdit(ctx, pl.s, p, a)
	}
	if editsContract(p.Change) {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "edit", block.LifecycleFromFolder)
	}
	if p.Change.Start.Name() == "import" {
		return importPlanner{pl.s, block.KindGoldenPath}.Publish(ctx, p, a)
	}
	if p.Change.Start.Name() == "upgrade-origin" {
		u, err := pl.upgrade(ctx, p.Change)
		switch {
		case err != nil:
			return block.Ref{}, err
		case u.plan().IntentDigest != p.IntentDigest:
			return block.Ref{}, refusal.New(refusal.PlanStale, "plan", "the working tree or the golden path moved since the plan you passed: plan the upgrade again")
		}
		return block.ParseRef(u.to), u.write()
	}
	req, _ := goldenPathRequest(ctx, p.Change) // Plan refused what it cannot build
	rule, _ := originRule(ctx, p.Change, req.Service)
	if rule != nil {
		fresh, err := planDeclared(ctx, pl.s, req)
		switch {
		case err != nil:
			return block.Ref{}, err
		case withRuleIntent(ctx, fresh.IntentDigest, *rule) != p.IntentDigest:
			return block.Ref{}, refusal.New(refusal.PlanStale, "plan", "the golden path or the platform map moved since the plan: plan the change again and review the new plan")
		}
		p.IntentDigest = fresh.IntentDigest // what the declare engine checks
		bc := BlockCallerOf(ctx)
		m := withOriginRule(*bc.Map, *rule)
		changed := block.ChangedKeys(bc.Map.Values(), m.Values())
		d := DocumentPlan{Changed: changed, NeedsPerson: changed, Base: bc.MapBase}
		if _, err := pl.s.publishDeclaration(ctx, ladderStore(p.Change.Registry), m.Values(), d, a); err != nil {
			return block.Ref{}, err
		}
	}
	return declareBlock(ctx, pl.s, req, p, a)
}

// upgrade plans the upgrade-origin change c names, in the working tree the
// caller's --dir names, with the template keys of its trust config.
func (pl goldenPathPlanner) upgrade(ctx context.Context, c block.Change) (*originUpgrade, error) {
	req := BlockCallerOf(ctx).Declare
	var trust *delivery.TrustConfig
	if req.Create != nil {
		trust = req.Create.Trust
	}
	return pl.s.planUpgradeOrigin(ctx, req.Dir, c.Name, *c.Start.UpgradeOrigin, trust)
}

// originRule is the assignment a golden path accepted from a template
// (start inferred) writes when its values name the ladder (values.ladder)
// services created from it follow: origin <name>, that ladder. nil when
// none is named; ArgumentInvalid with no platform map read, NotFound for a
// ladder the map lacks.
func originRule(ctx context.Context, c block.Change, name string) (*block.MapAssignment, error) {
	if c.Start.Name() != "inferred" || c.Edit == nil {
		return nil, nil
	}
	ladder, _ := c.Edit.Values["ladder"].(string)
	m := BlockCallerOf(ctx).Map
	switch {
	case ladder == "":
		return nil, nil
	case m == nil:
		return nil, refusal.New(refusal.ArgumentInvalid, "values.ladder", "a golden path names a ladder of the platform map, and none was read: publish the map first, or "+refusal.NameRegistry)
	case !slices.ContainsFunc(m.Ladders, func(l block.MapLadder) bool { return l.Name == ladder }):
		return nil, refusal.New(refusal.NotFound, "values.ladder", "the platform map has no ladder "+ladder)
	}
	return &block.MapAssignment{Ladder: ladder, Origin: name}, nil
}

// withOriginRule is m with rule as the one origin rule of its golden path,
// first among the assignments.
func withOriginRule(m block.PlatformMap, rule block.MapAssignment) block.PlatformMap {
	rest := slices.DeleteFunc(slices.Clone(m.Assignments), func(a block.MapAssignment) bool { return a.Origin == rule.Origin })
	m.Assignments = append([]block.MapAssignment{rule}, rest...)
	return m
}

// goldenPathRequest is the caller's create request for c: the service
// named c's name, created from the pinned golden path with c's owner and
// the values c's edit sets per offering (values: offering -> values;
// environments: environment -> offering -> values).
func goldenPathRequest(ctx context.Context, c block.Change) (DeclareRequest, error) {
	req := withPreview(BlockCallerOf(ctx).Declare, c)
	req.Registry, req.OnBehalfOf = cmp.Or(c.Registry, req.Registry), cmp.Or(c.OnBehalfOf, req.OnBehalfOf)
	switch c.Start.Name() {
	case "inferred":
		_, name, _ := strings.Cut(c.Start.Inferred.Repo, "/")
		req.TemplateSubject, req.Service = fleet.TemplateSubjectPrefix+c.Start.Inferred.Repo, cmp.Or(c.Name, name)
		return req, nil
	case "golden-path":
	default:
		return DeclareRequest{}, block.NoStart(c)
	}
	var from CreateFrom
	if req.Create != nil {
		from = *req.Create
	}
	picks, err := offeringPicks(c.Edit)
	if err != nil {
		return DeclareRequest{}, err
	}
	from.Path, from.Owner, from.Offerings, from.SignedOnly = contract.OCIScheme+c.Start.GoldenPath.String(), cmp.Or(c.Owner, from.Owner), picks, true
	from.Skeleton, from.Variables, from.Without = c.Start.Skeleton, c.Start.Variables, c.Start.Without
	req.Service, req.Create = c.Name, &from
	return req, nil
}

// offeringPicks are the values e sets per offering, sorted by offering; a
// value that is no object is ArgumentInvalid at its path.
func offeringPicks(e *block.Edit) ([]OfferingPick, error) {
	if e == nil {
		return nil, nil
	}
	byName := map[string]*OfferingPick{}
	pick := func(path, name string, v any) (map[string]any, *OfferingPick, error) {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, path, "the values of offering "+name+" are an object of its parameters")
		}
		if byName[name] == nil {
			byName[name] = &OfferingPick{Offering: name}
		}
		return m, byName[name], nil
	}
	for name, v := range e.Values {
		m, p, err := pick("values."+name, name, v)
		if err != nil {
			return nil, err
		}
		p.Values = m
	}
	for env, offerings := range e.Environments {
		for name, v := range offerings {
			m, p, err := pick("environments."+env+"."+name, name, v)
			if err != nil {
				return nil, err
			}
			if p.Environments == nil {
				p.Environments = map[string]map[string]any{}
			}
			p.Environments[env] = m
		}
	}
	out := make([]OfferingPick, 0, len(byName))
	for _, p := range byName {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b OfferingPick) int { return strings.Compare(a.Offering, b.Offering) })
	return out, nil
}
