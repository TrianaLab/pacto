package app

import (
	"context"
	"slices"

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
	e := c.Edit
	if c.Start != nil || e == nil || e.Values == nil || e.Block != nil || e.Environments != nil || e.Accept != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "values", "a "+string(p.kind)+" plan takes its whole document as values, nothing else")
	}
	i := slices.IndexFunc(block.Kinds(), func(s block.KindSpec) bool { return s.Kind == p.kind })
	doc := block.Kinds()[i].Document
	changed := block.ChangedKeys(nil, e.Values)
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
