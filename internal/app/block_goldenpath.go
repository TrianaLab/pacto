package app

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// goldenPathPlanner plans the golden-path kind: a service created from the
// golden path its start pins, through the create path of the declare
// engine.
type goldenPathPlanner struct{ s *Service }

// Plan plans the created service c names.
func (pl goldenPathPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	req, err := goldenPathRequest(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	return planDeclared(ctx, pl.s, req)
}

// Publish writes the created service as the declare engine does.
func (pl goldenPathPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	req, _ := goldenPathRequest(ctx, p.Change) // Plan refused what it cannot build
	return declareBlock(ctx, pl.s, req, p, a)
}

// goldenPathRequest is the caller's create request for c: the service
// named c's name, created from the pinned golden path with c's owner and
// the values c's edit sets per offering (values: offering -> values;
// environments: environment -> offering -> values).
func goldenPathRequest(ctx context.Context, c block.Change) (DeclareRequest, error) {
	if c.Start.Name() != "golden-path" {
		return DeclareRequest{}, block.NoStart(c)
	}
	req := blockCaller(ctx).Declare
	var from CreateFrom
	if req.Create != nil {
		from = *req.Create
	}
	picks, err := offeringPicks(c.Edit)
	if err != nil {
		return DeclareRequest{}, err
	}
	from.Path, from.Owner, from.Offerings = contract.OCIScheme+c.Start.GoldenPath.String(), cmp.Or(c.Owner, from.Owner), picks
	req.Service, req.Create = c.Name, &from
	req.Registry, req.OnBehalfOf = cmp.Or(c.Registry, req.Registry), cmp.Or(c.OnBehalfOf, req.OnBehalfOf)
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
