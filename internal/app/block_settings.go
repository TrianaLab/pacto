package app

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// documentPlanner plans a kind of the installation's own (settings, gate,
// agent access, the platform map) whose change is one closed document:
// block.Check over the document, the keys it changes, and
// SettingNeedsPerson when a key its schema marks sensitive-person is among
// them.
type documentPlanner struct{ kind block.Kind }

// DocumentPlan is what a document plan says beyond its declarations: the
// keys the document changes and those only a person changes.
type DocumentPlan struct {
	Changed     []string `json:"changed"`
	NeedsPerson []string `json:"needsPerson,omitempty"`
}

// Plan checks the document c's values carry and names who decides it.
// ponytail: no installed document is read yet (the signed declaration
// lands in 511-S9 P13b), so every key counts as changed and a sensitive key
// always needs a person; diff against the newest declaration then.
func (p documentPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	return p.plan(ctx, c, nil)
}

// plan is Plan with the keys c changes diffed against was, the installed
// document (nil when none was read).
func (p documentPlanner) plan(ctx context.Context, c block.Change, was map[string]any) (block.Plan, error) {
	e := c.Edit
	if c.Start != nil || e == nil || e.Values == nil || e.Block != nil || e.Environments != nil || e.Accept != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "values", "a "+string(p.kind)+" plan takes its whole document as values, nothing else")
	}
	i := slices.IndexFunc(block.Kinds(), func(s block.KindSpec) bool { return s.Kind == p.kind })
	doc := block.Kinds()[i].Document
	changed := block.ChangedKeys(was, e.Values)
	who := block.NeedsPerson(block.SensitiveKeys(doc), changed)
	decl, _ := yaml.Marshal(e.Values) // decoded values always marshal
	out := block.Plan{Declarations: decl, IntentDigest: filesDigest(map[string][]byte{string(p.kind) + ".yaml": decl}),
		Refusals: block.CheckDocument(ctx, doc, e.Values), Detail: DocumentPlan{Changed: changed, NeedsPerson: who}}
	if len(who) > 0 {
		out.NeedsPerson = []refusal.Code{refusal.SettingNeedsPerson}
	}
	return out, nil
}

// Publish refuses until the signed declaration lands (511-S9 P13b).
func (p documentPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "plan", "a "+string(p.kind)+" document is planned and checked here; this Pacto does not publish it yet")
}

// ladderPlanner plans the platform map: the document plan diffed against
// the installed map the caller read, and OfferingInUse at
// environments.<env>.offerings.<offering> for each offering an environment
// stops listing while a service there still uses it (uses reads who uses
// an offering; an unreadable answer is never "not in use").
type ladderPlanner struct {
	documentPlanner
	uses func(context.Context, block.Kind, block.Ref) ([]block.Use, error)
}

// Plan is the document plan of c, with the offerings it removes checked.
func (p ladderPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	installed := BlockCallerOf(ctx).Map
	if installed == nil {
		return p.documentPlanner.Plan(ctx, c)
	}
	out, err := p.plan(ctx, c, installed.Values())
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	next, _ := block.ParsePlatformMap(c.Edit.Values) // CheckDocument accepted its shape
	for _, r := range block.RemovedOfferings(*installed, next) {
		if why := p.offeringUsed(ctx, c.Registry, r); why != "" {
			out.Refusals = append(out.Refusals, *refusal.New(refusal.OfferingInUse, "environments."+r.Environment+".offerings."+r.Offering, why))
		}
	}
	return out, nil
}

// offeringUsed is why r's offering is still used in r's environment, ""
// when nothing there uses it. A use that names no environment may be
// there, so it counts.
func (p ladderPlanner) offeringUsed(ctx context.Context, registry string, r block.RemovedOffering) string {
	uses, err := p.uses(ctx, block.KindOffering, block.Ref{Repo: path.Join(registry, r.Offering)})
	if err != nil {
		return "what uses " + r.Offering + " in " + r.Environment + " could not be read (" + err.Error() + "), so it stays listed"
	}
	var names []string
	hidden := 0
	for _, u := range uses {
		switch {
		case u.Environment != "" && u.Environment != r.Environment:
		case u.Hidden:
			hidden++
		default:
			names = append(names, u.Service)
		}
	}
	if hidden > 0 {
		names = append(names, strconv.Itoa(hidden)+" you cannot see")
	}
	if len(names) == 0 {
		return ""
	}
	return r.Offering + " is used in " + r.Environment + " by " + strings.Join(names, ", ") + ": move them first"
}
