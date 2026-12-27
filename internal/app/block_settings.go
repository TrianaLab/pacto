package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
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
	// Diff is each changed key's value before and after, and whether the
	// change weakens a gate (block.FieldChangesOf, unified audit R7-34): a
	// reviewing person sees high -> critical, never a bare path.
	Diff []block.FieldChange `json:"diff,omitempty"`
	// Base is the digest of the newest settings declaration the change is
	// diffed against, "" when none was published; RollbackOf the digest of
	// the declaration a rollback publishes again; OwnedBy the GitOps tool
	// that applies Pacto's own release, which reads the published values
	// from OCI through the operator (OCIOps): the declaration still wins.
	Base       string `json:"base,omitempty"`
	RollbackOf string `json:"rollbackOf,omitempty"`
	// Adds and Removes are, for the platform map, every gate and offering
	// reference the change adds or removes (unified audit W26).
	Adds    []block.MapReference `json:"adds,omitempty"`
	Removes []block.MapReference `json:"removes,omitempty"`
	OwnedBy string               `json:"ownedBy,omitempty"`
	// GitOpsPath is, with OwnedBy, how that tool reads the chart keys the
	// operator writes from the published declaration.
	GitOpsPath string `json:"gitOpsPath,omitempty"`
	// Level is what a change of profile does, nil when it keeps the level.
	Level *LevelChange `json:"level,omitempty"`
	// WouldHold is, for a gate, how many changes it would hold now; nil
	// when no ladder step references it.
	WouldHold *WouldHold `json:"wouldHold,omitempty"`
	// Drift is, for settings, each key the newest declaration sets
	// differently from what the release runs with, and its source.
	Drift *LiveDrift `json:"drift,omitempty"`
	// Objects is, for a placement, what the target cluster runs against the
	// objects it carries.
	Objects *ObjectsDrift `json:"objects,omitempty"`
	// AdoptedFrom is, for settings planned from what runs, the source of
	// the live values the draft adopts. Those values are inferred, so
	// every key they change needs a person.
	AdoptedFrom string `json:"adoptedFrom,omitempty"`
}

// WouldHold is what a gate would hold now: the open operations on the
// Stages of each environment a ladder step that references it leads into.
// Unknown says why Pacto could not count them; Changes is then nil, never
// zero.
type WouldHold struct {
	Changes *int `json:"changes,omitempty"`
	// Past30Days is how many promotes created on those Stages in the last
	// 30 days, of those the cluster still lists, it would have held.
	Past30Days *int     `json:"past30Days,omitempty"`
	Steps      []string `json:"steps"`
	Unknown    string   `json:"unknown,omitempty"`
}

// documentSchemaNext is the next step of a whole-document plan whose
// values do not fit its document: read the fields the kind's document
// takes (each branch's, for a gate), then plan again.
// The CLI step is one command that runs as written (unified audit R14-30,
// RC18); the plan that follows it is the refusal's words.
func documentSchemaNext(kind block.Kind) (cli, mcp string) {
	return "pacto block get " + string(kind) + " --detail schema",
		`pacto_block_get {"ref":"` + string(kind) + `","detail":"schema"}`
}

// documentAgain is what a whole-document plan refused for its values says
// follows reading the kind's fields: the same plan with the whole document
// as --values-json (values over MCP), the one flag that takes it inline.
func documentAgain(kind block.Kind) string {
	return ": read the fields its document takes (a gate's, per type), then plan again with the whole document, pacto block plan " + string(kind) +
		" --values-json '<the document as JSON>' (pacto_block_plan values)"
}

// Plan checks the document c's values carry and names who decides it. No
// installed document is read, so every key counts as changed and a
// sensitive key always needs a person; settingsPlanner diffs against the
// newest signed declaration.
func (p documentPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	return p.plan(ctx, c, nil)
}

// plan is Plan with the keys c changes diffed against was, the installed
// document (nil when none was read).
func (p documentPlanner) plan(ctx context.Context, c block.Change, was map[string]any) (block.Plan, error) {
	e := c.Edit
	cli, mcp := documentSchemaNext(p.kind)
	if c.Start != nil && e != nil && e.Values != nil {
		// R10-30: a start is what a whole-document plan never takes; the one
		// corrected call is the caller's own without it, values kept
		again := c
		again.Start = nil
		call := block.CallOf(again, nil)
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start", block.A(p.kind)+" plan takes its whole document as values and no start: drop start").Corrects(call.CLI, call.MCP)
	}
	if c.Start != nil || e == nil || e.Values == nil || e.Block != nil || e.Environments != nil || e.Accept != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "values", block.A(p.kind)+" plan takes its whole document as values, nothing else"+documentAgain(p.kind)).Corrects(cli, mcp)
	}
	doc := block.DocumentOf(p.kind)
	changed := block.ChangedKeys(was, e.Values)
	who := block.Covered(block.SensitiveKeys(doc), changed)
	decl, _ := yaml.Marshal(e.Values) // decoded values always marshal
	refused := block.CheckDocument(ctx, doc, e.Values)
	for i := range refused {
		if r := &refused[i]; r.Code == refusal.ParameterNotDeclared || r.Code == refusal.ParameterRequired || r.Code == refusal.ArgumentInvalid {
			_ = r.WithCLI(cli).WithMCP(mcp) // the document's fields are read from its schema (unified audit R9-33)
		}
	}
	out := block.Plan{Declarations: decl, IntentDigest: filesDigest(map[string][]byte{string(p.kind) + ".yaml": decl}),
		Refusals: refused, Detail: DocumentPlan{Changed: changed, NeedsPerson: who, Diff: block.FieldChangesOf(was, e.Values)}}
	if len(who) > 0 {
		out.NeedsPerson = []refusal.Code{refusal.SettingNeedsPerson}
	}
	return out, nil
}

// ladderPlanner plans the platform map: the document plan diffed against
// the installed map the caller read, the map's own checks (block
// PlatformMap.Check), one gate of each type per step (GateAlreadyOnStep,
// by the gate types the caller read), and, against the installed map,
// OfferingInUse at environments.<env>.offerings.<offering> for each
// offering an environment stops listing while a service there still uses
// it and EnvironmentInUse for an environment the map drops while something
// there still does (uses reads who uses an offering; an unreadable answer
// is never "not in use"). An environment a canvas change adds
// (block.OriginCanvas) denies by default (limits.defaultDeny); one that
// runs keeps its value.
type ladderPlanner struct {
	documentPlanner
	uses func(context.Context, block.Kind, block.Ref) ([]block.Use, error)
	s    *Service
}

// denyNew is e with defaultDeny on in each environment its values add to
// installed; values that are no platform map stay as they are, for the
// document check to refuse.
func denyNew(e block.Edit, installed block.PlatformMap) *block.Edit {
	if next, err := block.ParsePlatformMap(e.Values); err == nil && e.Values != nil {
		e.Values = next.DenyNew(installed).Values()
	}
	return &e
}

// Plan is the document plan of c, with the map checked and the offerings
// and environments it removes checked against what uses them. An edit that
// sets paths (LadderEditPaths) and no values plans the installed map (none
// when none was read) with those paths set.
func (p ladderPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	bc := BlockCallerOf(ctx)
	var was map[string]any
	installed := block.PlatformMap{}
	if bc.Map != nil {
		was, installed = bc.Map.Values(), *bc.Map
	}
	if e := c.Edit; e != nil && e.Values == nil && len(e.Set) > 0 {
		next, r := installed.WithSet(e.Set)
		if r != nil {
			return block.Plan{}, r
		}
		edit := *e
		edit.Values, edit.Set = next.Values(), nil
		c.Edit = &edit
	}
	if c.Origin == block.OriginCanvas && c.Edit != nil {
		c.Edit = denyNew(*c.Edit, installed)
	}
	out, err := p.plan(ctx, c, was)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	next, _ := block.ParsePlatformMap(c.Edit.Values) // CheckDocument accepted its shape
	d := out.Detail.(DocumentPlan)
	d.Base = bc.MapBase
	d.Adds, d.Removes = block.ReferenceChanges(installed, next)
	out.Detail = d
	out.IntentDigest = filesDigest(map[string][]byte{"ladder.yaml": out.Declarations, "base": []byte(d.Base)})
	out.Refusals = append(next.Check(), stepGates(next, bc.Gates)...)
	registry := cmp.Or(c.Registry, bc.Declare.Registry)
	out.Refusals = append(out.Refusals, p.unresolvedReferences(ctx, registry, d.Adds, bc.Gates)...)
	if bc.Map == nil {
		return out, nil
	}
	for _, r := range block.RemovedOfferings(*bc.Map, next) {
		if why := p.offeringUsed(ctx, c.Registry, r); why != "" {
			out.Refusals = append(out.Refusals, *refusal.New(refusal.OfferingInUse, "environments."+r.Environment+".offerings."+r.Offering, why))
		}
	}
	p.environmentsUsed(ctx, c.Registry, *bc.Map, next, &out)
	p.laddersUsed(ctx, c.Registry, *bc.Map, next, &out)
	return out, nil
}

// laddersUsed appends LadderInUse for each ladder of was that next drops
// while a service still follows it (blockUses over the installed map); an
// unreadable answer is never "not in use".
func (p ladderPlanner) laddersUsed(ctx context.Context, registry string, was, next block.PlatformMap, out *block.Plan) {
	for _, l := range was.Ladders {
		if slices.ContainsFunc(next.Ladders, func(n block.MapLadder) bool { return n.Name == l.Name }) {
			continue
		}
		at := "ladders." + l.Name
		uses, err := p.uses(ctx, block.KindLadder, block.Ref{Repo: path.Join(registry, l.Name)})
		switch {
		case err != nil:
			out.Refusals = append(out.Refusals, *refusal.New(refusal.LadderInUse, at, "who follows ladder "+l.Name+" could not be read ("+refusal.Cause(ctx, err)+"), so it stays"))
		case len(uses) > 0:
			out.Refusals = append(out.Refusals, *refusal.New(refusal.LadderInUse, at, "ladder "+l.Name+" is followed by "+block.Places(uses)+": assign them another ladder first"))
		}
	}
}

// Publish signs the platform map as the caller (a person: every key of the
// map is one only a person changes) and pushes it as the next ladder-<n>
// of <registry>/pacto-ladder, over the map the plan read.
func (p ladderPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	// The planned map, a set applied: never Edit.Values, which a set-only
	// change leaves nil.
	var values map[string]any
	_ = yaml.Unmarshal(fresh.Declarations, &values) // the plan marshalled it
	return p.s.publishDeclaration(ctx, ladderStore(pl.Change.Registry), values, fresh.Detail.(DocumentPlan), a)
}

// unresolvedReferences refuses each block reference a change adds to the
// platform map that the registry publishes none of (unified audit W26,
// RC55): every kind PlatformMap.References yields resolves here, gates and
// offerings (an interface's serving offering included) alike, so the map
// never names a block before it exists, whatever order a person or an
// agent drafts them in, and a reference kind this does not know is refused
// rather than passed.
// ponytail: with no registry named there is nowhere to look, so no
// offering is refused; gates nil (not read) checks no gate.
func (p ladderPlanner) unresolvedReferences(ctx context.Context, registry string, adds []block.MapReference, gates map[string]string) []refusal.Refusal {
	var out []refusal.Refusal
	type why struct {
		code refusal.Code
		msg  string
	}
	seen := map[string]why{}
	for _, a := range adds {
		switch a.Kind {
		case block.KindPolicy:
			if _, ok := gates[a.Name]; gates == nil || ok {
				continue
			}
			known := slices.Sorted(maps.Keys(gates))
			out = append(out, *refusal.New(refusal.NotFound, a.At, "no gate "+a.Name+" is published under "+registry+", so the step would name a gate that holds nothing: publish the gate first, or name one of "+cmp.Or(strings.Join(known, ", "), "none yet")).
				WithCLI("pacto block list --kind policy --registry " + registry).WithMCP(`pacto_block_list {"kind":"policy","registry":"` + registry + `"}`))
		case block.KindOffering:
			if registry == "" {
				continue
			}
			at := a.At
			if strings.HasSuffix(at, ".offerings") {
				at += "." + a.Name
			}
			w, ok := seen[a.Name]
			if !ok {
				repo := path.Join(registry, a.Name)
				switch head, err := (blockRegistry{p.s}).Head(ctx, repo); {
				case err != nil:
					w = why{refusal.RegistryUnreadable, "whether " + a.Name + " is published could not be read (" + refusal.Cause(ctx, err) + "), so it is not made available"}
				case head == "":
					w = why{refusal.NotPublished, repo + " holds no published version of " + a.Name + ": publish the offering first, then make it available"}
				}
				seen[a.Name] = w
			}
			if w.code != "" {
				// Built from the caller's own call (unified audit W24): what the
				// registry publishes of that name, never a command of another kind.
				q, _ := json.Marshal(map[string]string{"kind": "offering", "q": a.Name, "registry": registry})
				out = append(out, *refusal.New(w.code, at, w.msg).WithCLI("pacto block list --kind offering --q " + a.Name + " --registry " + registry).
					WithMCP("pacto_block_list " + string(q)))
			}
		default:
			out = append(out, *refusal.New(refusal.ArgumentInvalid, a.At, "Pacto cannot resolve a "+string(a.Kind)+" named on the platform map, so it is not referenced"))
		}
	}
	return out
}

// environmentsUsed appends EnvironmentInUse for each environment of was
// that next drops while an offering it listed is still used there.
func (p ladderPlanner) environmentsUsed(ctx context.Context, registry string, was, next block.PlatformMap, out *block.Plan) {
	for _, e := range was.Environments {
		if slices.ContainsFunc(next.Environments, func(n block.MapEnvironment) bool { return n.Name == e.Name }) {
			continue
		}
		var why []string
		for _, o := range e.Offerings {
			if w := p.offeringUsed(ctx, registry, block.RemovedOffering{Environment: e.Name, Offering: o}); w != "" {
				why = append(why, w)
			}
		}
		if len(why) > 0 {
			out.Refusals = append(out.Refusals, *refusal.New(refusal.EnvironmentInUse, "environments."+e.Name, strings.Join(why, "; ")))
		}
	}
}

// policyPlanner plans a gate: the document plan, and GateAlreadyOnStep for
// each segment of the installed map that lists the gate beside another of
// the type it now has (by the gate types the caller read).
type policyPlanner struct {
	documentPlanner
	s *Service
}

// Plan is the document plan of c, with the steps the gate sits on checked.
// A delete or retire, which the kernel only lets through when no ladder
// step references the gate, plans the empty declaration that removes it.
func (p policyPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Start.Name() == "import" {
		return p.importGate(ctx, c)
	}
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return removalPlan(c), nil
	}
	out, err := p.documentPlanner.Plan(ctx, c)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	out.Refusals, out.Notes = p.references(ctx, c)
	bc := BlockCallerOf(ctx)
	if len(out.Refusals) > 0 || bc.Map == nil {
		return out, nil
	}
	types := map[string]string{}
	maps.Copy(types, bc.Gates)
	types[c.Name], _ = c.Edit.Values["type"].(string) // CheckDocument accepted its shape: every gate has a type
	out.Refusals = stepGates(*bc.Map, types)
	if uses := bc.Map.GateUses(c.Name); len(uses) > 0 {
		d := out.Detail.(DocumentPlan)
		d.WouldHold = wouldHoldNow(ctx, bc.Delivery, uses)
		out.Detail = d
	}
	return out, nil
}

// removalPlan is the plan of a document kind's delete or retire: the empty
// declaration that removes block c, which its Publish writes.
func removalPlan(c block.Change) block.Plan {
	return block.Plan{IntentDigest: filesDigest(map[string][]byte{"removed": []byte(c.Name)}), Detail: DocumentPlan{Changed: []string{}}}
}

// references is NotFound for what gate c names that the newest settings
// declaration under c's registry does not hold: an external gate's
// provider and a progressive gate's budgetSource (delivery.gates.providers)
// and an approval gate's team:<name>
// approvers (declare.teams, when Settings lists teams). With no registry,
// no settings published or none readable, they stay unjudged, said as a
// note. A person or a role an approval names is never judged here.
func (p policyPlanner) references(ctx context.Context, c block.Change) ([]refusal.Refusal, []block.Note) {
	v := c.Edit.Values
	provider, _ := v["provider"].(string)
	budgetSource, _ := v["budgetSource"].(string)
	var teams []string
	approvers, _ := v["approvers"].([]any) // decoded values: CheckDocument accepted a list of strings
	for _, a := range approvers {
		if k, err := contract.ParseOwnerKey(a.(string)); err == nil && k.Kind == contract.OwnerKindTeam {
			teams = append(teams, k.Value)
		}
	}
	if provider == "" && budgetSource == "" && len(teams) == 0 {
		return nil, nil
	}
	var settings map[string]any
	var err error
	if c.Registry != "" {
		settings, _, err = p.s.readDeclaration(ctx, settingsStore(c.Registry), "")
	}
	if settings == nil {
		why := "no settings declaration is published under the registry"
		if err != nil {
			why = "the settings declaration cannot be read: " + refusal.Cause(ctx, err)
		}
		return nil, []block.Note{{Code: refusal.NotFound, Path: "provider", Message: why + ", so the provider and team approvers this gate names are not judged"}}
	}
	var out []refusal.Refusal
	providers := settingNames(settings, "delivery", "gates", "providers")
	for path, name := range map[string]string{"provider": provider, "budgetSource": budgetSource} {
		if name != "" && !slices.Contains(providers, name) {
			out = append(out, *refusal.New(refusal.NotFound, path, "the provider "+name+" is not one of delivery.gates.providers in Settings: add it there first (a person does), or name one that is"))
		}
	}
	declared, _ := anypath.Get(settings, "declare", "teams").(map[string]any)
	for _, t := range teams {
		// one form on both sides (RC38): team:payments-team names the payments team Settings declares as payments
		if len(declared) > 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(declared)), func(d string) bool { return contract.TeamName(d) == contract.TeamName(t) }) {
			out = append(out, *refusal.New(refusal.NotFound, "approvers", "the team "+t+" is not one of declare.teams in Settings: name a team it lists"))
		}
	}
	return out, nil
}

// settingNames is the name of each entry of the list at path in m.
func settingNames(m map[string]any, path ...string) []string {
	var out []string
	list, _ := anypath.Get(m, path...).([]any)
	for _, e := range list {
		if e, ok := e.(map[string]any); ok {
			name, _ := e["name"].(string)
			out = append(out, name)
		}
	}
	return out
}

// wouldHoldNow counts the operations not yet concluded on the Stages of
// each environment a step in uses leads into ("<from>><to>"), as the caller
// can list them. A client or a list that fails leaves the count unknown.
func wouldHoldNow(ctx context.Context, d *Delivery, uses []block.Use) *WouldHold {
	h := &WouldHold{}
	envs := map[string]bool{}
	for _, u := range uses {
		h.Steps = append(h.Steps, u.Place)
		_, seg, _ := strings.Cut(u.Place, ".gates.")
		_, to, _ := strings.Cut(seg, ">")
		envs[to] = true
	}
	if d == nil {
		h.Unknown = "this surface reads no cluster, so Pacto cannot count the open changes"
		return h
	}
	stages, err := d.readableStages(ctx)
	if err != nil {
		h.Unknown = "the Stages cannot be listed: " + refusal.Cause(ctx, err)
		return h
	}
	all := func(delivery.OperationObject) bool { return true }
	ops, err := d.operationsWhere(ctx, "", fields.Everything(), all)
	if apierrors.IsForbidden(err) {
		// Only the operations of a Stage the caller reads count, so the
		// namespaces of those Stages are every one to read.
		ops, err = nil, nil
		nss := map[string]bool{}
		for _, st := range stages {
			nss[st.Metadata.Namespace] = true
		}
		for _, ns := range slices.Sorted(maps.Keys(nss)) {
			o, oerr := d.operationsWhere(ctx, ns, fields.Everything(), all)
			ops, err = append(ops, o...), cmp.Or(err, oerr)
		}
	}
	if err != nil {
		h.Unknown = "the operations cannot be listed: " + refusal.Cause(ctx, err)
		return h
	}
	n, past := countHeld(stages, ops, envs), countSince(stages, ops, envs, time.Now().Add(-30*24*time.Hour))
	h.Changes, h.Past30Days = &n, &past
	return h
}

// countSince is how many operations that move a pointer on a Stage of one
// of envs were created at or after since, whatever their phase.
func countSince(stages []delivery.StageObject, ops []delivery.OperationObject, envs map[string]bool, since time.Time) int {
	in := stagesIn(stages, envs)
	n := 0
	for _, o := range ops {
		created, err := time.Parse(time.RFC3339, o.Metadata.CreationTimestamp)
		if err == nil && !created.Before(since) && o.Spec.Facet == delivery.FacetPointer && in[o.Metadata.Namespace+"/"+o.Spec.Stage] {
			n++
		}
	}
	return n
}

// stagesIn is the namespace/name of each Stage of one of envs.
func stagesIn(stages []delivery.StageObject, envs map[string]bool) map[string]bool {
	in := map[string]bool{}
	for _, st := range stages {
		if envs[st.Spec.Environment] {
			in[st.Metadata.Namespace+"/"+st.Metadata.Name] = true
		}
	}
	return in
}

// countHeld is how many open operations that move a pointer run on a
// Stage of one of envs.
func countHeld(stages []delivery.StageObject, ops []delivery.OperationObject, envs map[string]bool) int {
	in := stagesIn(stages, envs)
	n := 0
	for _, o := range ops {
		if o.Status.Phase != delivery.PhaseConcluded && o.Spec.Facet == delivery.FacetPointer && in[o.Metadata.Namespace+"/"+o.Spec.Stage] {
			n++
		}
	}
	return n
}

// Publish signs the gate as the caller (a person) and pushes it as the
// next <name>-<n> of <registry>/pacto-gates.
// ponytail: the base is the newest gate at publish time, so of two people
// publishing one gate at once the last wins; read it at plan if gates are
// edited concurrently.
func (p policyPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	st := gateStore(pl.Change.Registry, pl.Change.Name)
	switch {
	case pl.Change.Name == "":
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "name", "a gate is published by its name, which a ladder step references: pass one")
	case st.repo != "":
		d := fresh.Detail.(DocumentPlan)
		if _, d.Base, err = p.s.readDeclaration(ctx, st, ""); err != nil {
			return block.Ref{}, refusal.New(refusal.RegistryUnreadable, st.repo, "reading the gate "+pl.Change.Name+" in "+st.repo+": "+err.Error())
		}
		fresh.Detail = d
	}
	var values map[string]any // a removal publishes the empty declaration
	switch {
	case pl.Change.Start.Name() == "import":
		_ = yaml.Unmarshal(fresh.Declarations, &values) // the imported values the fresh plan read, as it marshalled them
	case pl.Change.Edit != nil:
		values = pl.Change.Edit.Values
	}
	return p.s.publishDeclaration(ctx, st, values, fresh.Detail.(DocumentPlan), a)
}

// stepGates is GateAlreadyOnStep for each ladder segment of m that holds
// two gates of one type, by types (gate name to its type, as the caller
// read the gate blocks); a gate whose type was not read counts for none.
func stepGates(m block.PlatformMap, types map[string]string) []refusal.Refusal {
	var out []refusal.Refusal
	for _, l := range m.Ladders {
		for _, seg := range slices.Sorted(maps.Keys(l.Gates)) {
			gates := make([]delivery.StepGate, 0, len(l.Gates[seg]))
			for _, g := range l.Gates[seg] {
				gates = append(gates, delivery.StepGate{Name: g, Type: types[g]})
			}
			if r := delivery.GateOncePerStep("ladders."+l.Name+".gates."+seg, gates); r != nil {
				out = append(out, *r)
			}
		}
	}
	return out
}

// offeringUsed is why r's offering is still used in r's environment, ""
// when nothing there uses it. A use that names no environment may be
// there, so it counts.
func (p ladderPlanner) offeringUsed(ctx context.Context, registry string, r block.RemovedOffering) string {
	uses, err := p.uses(ctx, block.KindOffering, block.Ref{Repo: path.Join(registry, r.Offering)})
	if err != nil {
		return "what uses " + r.Offering + " in " + r.Environment + " could not be read (" + refusal.Cause(ctx, err) + "), so it stays listed"
	}
	var names []string
	hidden := 0
	for _, u := range uses {
		switch {
		case u.Environment != "" && u.Environment != r.Environment:
		case u.Hidden:
			hidden++
		case !slices.Contains(names, u.Service):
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

// settingsPlanner plans and publishes the installation's settings: the
// document plan diffed against the newest signed declaration in
// <registry>/pacto-settings, a revision:<digest> start that plans an
// earlier declaration's values again (a rollback), the path by which a
// GitOps tool that applies Pacto's own release reads the published values,
// and a publish that signs the
// declaration as the caller.
type settingsPlanner struct {
	documentPlanner
	s *Service
}

// settingsStore is where the settings declarations live.
func settingsStore(registry string) declStore {
	return declStore{repo: settingsRepo(registry), prefix: delivery.SettingsTagPrefix}
}

// settingsRepo is the settings repository under registry, "" without one.
func settingsRepo(registry string) string {
	if registry == "" {
		return ""
	}
	return oci.InstallationRepository(registry, oci.SettingsRepository)
}

// Plan is the document plan of the values c sets, or of the declaration
// its revision start pins, diffed against the newest declaration.
func (p settingsPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	repo := settingsRepo(c.Registry)
	values, rollbackOf, err := p.values(ctx, repo, c)
	if err != nil {
		return block.Plan{}, err
	}
	var was map[string]any
	base := ""
	if repo != "" {
		newest, digest, err := p.s.readDeclaration(ctx, settingsStore(c.Registry), "")
		if err != nil {
			return block.Plan{}, refusal.New(refusal.RegistryUnreadable, repo, "reading the newest settings declaration in "+repo+": "+err.Error()+"; what the change changes is unknown")
		}
		was, base = newest, digest
	}
	adopted := adoptsLive(c)
	if c.Start != nil || adopted {
		c = block.Change{Kind: c.Kind, Edit: &block.Edit{Values: values}}
	}
	out, err := p.plan(ctx, c, was)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	d := out.Detail.(DocumentPlan)
	d.Base, d.RollbackOf = base, rollbackOf
	if adopted { // inferred from what runs: never clears the settings gate, a person signs it
		d.AdoptedFrom = BlockCallerOf(ctx).Live.Source
		d.NeedsPerson = d.Changed
		if len(d.Changed) > 0 {
			out.NeedsPerson = append(out.NeedsPerson, refusal.SettingNeedsPerson)
		}
	}
	d.Drift = liveDrift(was, BlockCallerOf(ctx).Live)
	orphans, r := levelPlan(ctx, was, values, &d, &out)
	if r != nil {
		out.Refusals = append(out.Refusals, *r)
		return out, nil
	}
	if rel := BlockCallerOf(ctx).Release; rel != nil {
		if m, ok := workloadmanager.GitOps(*rel); ok {
			d.OwnedBy = m.Product + " " + m.OwnerKind + " " + path.Join(m.OwnerNamespace, m.OwnerName)
			d.GitOpsPath = delivery.SettingsGitOpsPath(m.Product, rel.Namespace, rel.Name, oci.InstallationRepository(cmp.Or(c.Registry, "<registry>"), oci.SettingsValuesRepository))
		}
	}
	out.Detail = d
	digested := map[string][]byte{"settings.yaml": out.Declarations, "base": []byte(base), "rollbackOf": []byte(rollbackOf)}
	if orphans != "" {
		digested["orphans"] = []byte(orphans)
	}
	out.IntentDigest = filesDigest(digested)
	return out, nil
}

// levelPlan sets d's level change from was to values (none when no
// declaration was read: the level it moves from is unknown) and refuses a
// lowering that has not handed over what Pacto manages. A lowering a
// person confirmed orphaning needs a person, and the orphans it answers
// bind the intent digest.
func levelPlan(ctx context.Context, was, values map[string]any, d *DocumentPlan, out *block.Plan) (string, *refusal.Refusal) {
	if was != nil {
		d.Level = levelChange(was, values)
	}
	if r := handOver(ctx, d.Level); r != nil {
		return "", r
	}
	if d.Level == nil || len(d.Level.Orphans) == 0 {
		return "", nil
	}
	out.NeedsPerson = append(out.NeedsPerson, refusal.DestructiveNeedsPerson)
	return strings.Join(d.Level.Orphans, "\n"), nil
}

// adoptsLive says c plans the settings from the values Pacto's release
// runs with: no values and no start. This is how Pacto declares its own
// installation on first use, and how a person declares what runs after
// drift.
// ponytail: the w8 kernel adds Start.AdoptLive; route it here on merge.
func adoptsLive(c block.Change) bool { return c.Start == nil && c.Edit == nil }

// values are the values c sets, or those of the declaration its revision
// start pins and that declaration's digest.
func (p settingsPlanner) values(ctx context.Context, repo string, c block.Change) (map[string]any, string, error) {
	switch {
	case c.Start == nil && c.Edit != nil:
		return c.Edit.Values, "", nil
	case adoptsLive(c):
		live := BlockCallerOf(ctx).Live
		if live == nil {
			return nil, "", refusal.New(refusal.ArgumentInvalid, "values", "a settings plan with no values adopts the values Pacto's release runs with, and none were read: "+refusal.Arg("--detected k8s:<namespace>/<operator>")+", or the whole document as values")
		}
		return live.Values, "", nil
	case c.Start.Revision == nil || c.Edit != nil:
		return nil, "", refusal.New(refusal.ArgumentInvalid, "values", "a settings plan takes its whole document as values, or a revision:<digest> start to roll back to")
	case repo == "":
		return nil, "", refusal.New(refusal.ArgumentInvalid, "registry", "a rollback reads the declaration from <registry>/pacto-settings: "+refusal.NameRegistry)
	}
	dgst := c.Start.Revision.Digest
	values, _, err := p.s.readDeclaration(ctx, declStore{repo: repo, prefix: delivery.SettingsTagPrefix}, dgst)
	if err == nil && values == nil {
		err = errors.New("no settings declaration has that digest")
	}
	if err != nil {
		return nil, "", refusal.New(refusal.NotFound, "start", "reading "+repo+"@"+dgst).WithCause(err)
	}
	return values, dgst, nil
}

// Publish signs the settings the plan names as the caller and pushes them
// as the next settings-<n>: planned again, so the plan publishes only while
// nothing moved. A release a GitOps tool applies is published the same
// way (the tool reads the values from OCI through the operator), a key that needs a person is
// SettingNeedsPerson unless a person signs, and an unsigned declaration is
// never written.
func (p settingsPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	d := fresh.Detail.(DocumentPlan)
	st := settingsStore(pl.Change.Registry)
	var values map[string]any
	_ = yaml.Unmarshal(fresh.Declarations, &values) // the values the fresh plan read, as it marshalled them
	return p.s.publishDeclaration(ctx, st, values, d, a)
}

// readDeclaration reads the values of the declaration ref names in st (a
// tag or digest; the newest <prefix><n> when ""), and its digest: nil
// values when the repository holds none.
// ponytail: read unverified; the plan's diff is advisory, and the operator
// verifies every declaration and refuses a sensitive change no person
// signed whatever the plan said.
func (s *Service) readDeclaration(ctx context.Context, st declStore, ref string) (map[string]any, string, error) {
	r, err := s.writeRepo(nil, st.repo)
	if err != nil {
		return nil, "", err
	}
	if ref == "" {
		tags, err := declarationTags(ctx, r, st.prefix)
		if err != nil {
			return nil, "", err
		}
		if ref, _ = delivery.NewestTag(tags, st.prefix); ref == "" {
			return nil, "", nil
		}
	}
	bundle, desc, err := ocireferrer.Fetch(ctx, r, ref, delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes)
	if errors.Is(err, errdef.ErrNotFound) || ocireferrer.RepositoryNotFound(err) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	d, err := delivery.OpenDeclaration(bundle, st.kind, func([]byte) error { return nil })
	if err == nil && !strings.HasPrefix(ref, "sha256:") {
		err = delivery.CheckDeclarationTag(bundle, ref)
	}
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	if err != nil {
		return nil, "", fmt.Errorf("%s@%s: %w", st.repo, desc.Digest, err)
	}
	return values, desc.Digest.String(), nil
}

// declarationTags are repo's tags that start with prefix: none in a
// repository the registry does not hold.
func declarationTags(ctx context.Context, r *remote.Repository, prefix string) ([]string, error) {
	tags, err := ocireferrer.Tags(ctx, r, prefix)
	if ocireferrer.RepositoryNotFound(err) {
		return nil, nil
	}
	return tags, err
}

// settingsHistory is one page of the settings declarations of q's
// registry, newest first: every published digest, which a rollback names.
func (s *Service) settingsHistory(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	repo := settingsRepo(q.Registry)
	if repo == "" {
		return block.ListPage{}, refusal.New(refusal.ArgumentInvalid, "registry", "the settings history is read from <registry>/pacto-settings: "+refusal.NameRegistry)
	}
	r, err := s.writeRepo(nil, repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, delivery.SettingsTagPrefix)
	}
	if err != nil {
		return block.ListPage{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error())
	}
	_, high := delivery.NewestSettingsTag(tags)
	from, err := strconv.Atoi(cmp.Or(q.Cursor, strconv.Itoa(high)))
	if err != nil || from < 0 || from > high {
		return block.ListPage{}, refusal.New(refusal.ArgumentInvalid, "cursor", fmt.Sprintf("cursor %q is no settings number of %s: pass the next a page answered", q.Cursor, repo))
	}
	var page block.ListPage
	for n := from; n > 0; n-- {
		if len(page.Blocks) == q.Limit {
			page.Next = strconv.Itoa(n)
			break
		}
		tag := delivery.SettingsTagPrefix + strconv.Itoa(n)
		if !slices.Contains(tags, tag) {
			continue
		}
		values, dgst, err := s.readDeclaration(ctx, settingsStore(q.Registry), tag)
		if err != nil {
			page.Partial = "reading " + repo + ":" + tag + ": " + refusal.Cause(ctx, err)
			continue
		}
		doc, _ := yaml.Marshal(values) // decoded values always marshal
		page.Blocks = append(page.Blocks, block.Block{Ref: block.Ref{Repo: repo, Version: tag, Digest: dgst}, Kind: block.KindSettings,
			Name: oci.SettingsRepository, Version: tag, Files: map[string][]byte{"settings.yaml": doc}})
	}
	return page, nil
}

// PactoRelease is the metadata of the operator Deployment of the detection
// detected names (k8s:<namespace>/<fullname>-detected), whose managers
// tell who applies Pacto's release.
func PactoRelease(ctx context.Context, dyn dynamic.Interface, detected string) (*workloadmanager.Object, error) {
	ns, name, ok := strings.Cut(strings.TrimPrefix(detected, "k8s:"), "/")
	if !ok || !strings.HasPrefix(detected, "k8s:") {
		return nil, refusal.New(refusal.ArgumentInvalid, "--detected", "who applies Pacto's release is read from a detection k8s:<namespace>/<name>, not "+detected)
	}
	u, err := dyn.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace(ns).
		Get(ctx, strings.TrimSuffix(name, "-detected"), metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("reading the operator Deployment of %s: %w", detected, err)
	}
	o := objectOf(u)
	return &o, nil
}
