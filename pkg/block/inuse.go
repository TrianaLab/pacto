package block

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// maxPlaces is the most places an in-use refusal names.
const maxPlaces = 10

// removes says c deletes or retires its block.
func removes(c Change) bool { return c.Action == ActionDelete || c.Action == ActionRetire }

// keeps says c retires a block of a kind whose users keep running, so what
// uses it is never read.
func keeps(spec KindSpec, c Change) bool { return c.Action == ActionRetire && spec.RetireKeeps }

// inUse refuses deleting or retiring the block c names with the kind's
// in-use code when anything uses it, when the kind cannot tell yet and
// when the uses could not be read: unknown is never "not in use".
func (k *Kernel) inUse(ctx context.Context, spec KindSpec, c Change) *refusal.Refusal {
	if keeps(spec, c) {
		return nil
	}
	r := removedRef(c)
	code := cmp.Or(spec.InUseCode, refusal.ArgumentInvalid)
	if spec.InUse == nil {
		return refusal.New(code, r.String(), "Pacto cannot check yet what uses a block of kind "+string(spec.Kind)+", so "+r.String()+" is not deleted or retired")
	}
	uses, err := spec.InUse(ctx, k, r)
	switch {
	case err != nil:
		return unreadUses(code, r, err)
	case len(uses) > 0 && c.Kind == KindCatalog:
		return refusal.New(code, r.String(), places(uses)+" come from "+r.String()+" and are in use; re-sign them as your own first")
	case routesStillUse(uses, path.Base(r.Repo)) != "":
		return refusal.New(code, r.String(), routesStillUse(uses, path.Base(r.Repo))+" ("+places(uses)+"): move them to another gateway or remove them first")
	case len(uses) > 0:
		return refusal.New(code, r.String(), r.String()+" is in use by "+places(uses)+": move or retire them first")
	}
	return nil
}

// PartialUses is the error of an in-use rule that read the uses in part:
// the uses it read and why the rest was not. Removing the block is still
// refused (unknown is never "not in use"); a consumers read lists Uses with
// completeness partial and Reason.
type PartialUses struct {
	Uses   []Use
	Reason string
}

func (e *PartialUses) Error() string {
	return "the uses were read in part (completeness partial: " + e.Reason + ")"
}

// unreadUses refuses removing r when what uses it could not be read, naming
// the uses a partial read did read.
func unreadUses(code refusal.Code, r Ref, err error) *refusal.Refusal {
	var pu *PartialUses
	if errors.As(err, &pu) && len(pu.Uses) > 0 {
		return refusal.New(code, r.String(), r.String()+" is in use by "+places(pu.Uses)+", and the rest of what uses it could not be read ("+pu.Reason+"): move or retire them first")
	}
	return refusal.New(code, r.String(), "what uses "+r.String()+" could not be read, so it is not deleted or retired").WithCause(err)
}

// removedRef is the block a removal names.
func removedRef(c Change) Ref {
	return Ref{Repo: repoOf(c.Kind, c.Registry, c.Name), Version: c.Version}
}

// places names uses: at most maxPlaces visible ones, then how many more,
// then how many the caller cannot see.
func places(uses []Use) string {
	var names []string
	hidden := 0
	for _, u := range uses {
		switch {
		case u.Hidden:
			hidden++
		case u.Place != "":
			names = append(names, u.Place)
		case u.Environment != "":
			names = append(names, u.Service+" in "+u.Environment)
		default:
			names = append(names, u.Service)
		}
	}
	if more := len(names) - maxPlaces; more > 0 {
		names = append(names[:maxPlaces], fmt.Sprintf("%d more", more))
	}
	switch {
	case hidden == 1:
		names = append(names, "1 place you cannot see")
	case hidden > 1:
		names = append(names, fmt.Sprintf("%d places you cannot see", hidden))
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// gateUses is the in-use rule of a gate: each ladder step of the platform
// map the caller read that references it. No map read is an error, since
// unknown is never "not in use".
func gateUses(ctx context.Context, k *Kernel, r Ref) ([]Use, error) {
	m := k.facts(ctx).Map
	if m == nil {
		return nil, errors.New("the platform map was not read")
	}
	return m.GateUses(path.Base(r.Repo)), nil
}

// usesOf is the in-use rule of a kind whose uses the kernel's Uses port
// reads; with no port nothing can tell, which is never "not in use".
func usesOf(kind Kind) func(context.Context, *Kernel, Ref) ([]Use, error) {
	return func(ctx context.Context, k *Kernel, r Ref) ([]Use, error) {
		if k.o.Uses == nil {
			return nil, errors.New("no reader of what uses a block is configured")
		}
		return k.o.Uses(ctx, kind, r)
	}
}

// head is the digest of the repository of the block c names at its
// registry ("" for a new block, or when c names no registry and name), read
// for a plan to compare and swap at publish.
func (k *Kernel) head(ctx context.Context, c Change) (string, *refusal.Refusal) {
	if c.Registry == "" || c.Name == "" || k.o.Registry == nil {
		return "", nil
	}
	repo := repoOf(c.Kind, c.Registry, c.Name)
	head, err := k.o.Registry.Head(ctx, repo)
	if err != nil {
		return "", refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error()+"; whether the block moved since the plan is unknown")
	}
	return head, nil
}

// folded is the kernel's intent digest: the planner's own, bound to the
// head the plan read and the digest of the facts it was decided from; the
// planner's alone when it read neither (a new block that checked no facts).
func folded(intent, base, facts string) string {
	if intent == "" || base == "" && facts == "" {
		return intent
	}
	if facts == "" {
		return digestOf([]byte(intent + "\n" + base + "\n"))
	}
	return digestOf([]byte(intent + "\n" + base + "\n" + facts + "\n"))
}

// factsOf is the digest of the facts change c is decided from, "" when it
// reads none: what uses the block a removal names, and the installation
// facts the values of an edit that fills a block are checked against, and
// the digest each service a service plan's uses name was pinned at, by use
// value (kept under the gateways key, so the digest of a plan whose uses
// all name gateways stays the same). A uses answer that cannot be read is
// the in-use refusal; a used service that cannot be read, its refusal.
func (k *Kernel) factsOf(ctx context.Context, spec KindSpec, p Plan) (string, *refusal.Refusal) {
	c := p.Change
	var read struct {
		Uses     *[]Use            `json:"uses,omitempty"`
		Facts    *Facts            `json:"facts,omitempty"`
		Pins  map[string]string `json:"gateways,omitempty"`
	}
	if removes(c) && !keeps(spec, c) && spec.InUse != nil {
		uses, err := spec.InUse(ctx, k, removedRef(c))
		if err != nil {
			return "", unreadUses(cmp.Or(spec.InUseCode, refusal.ArgumentInvalid), removedRef(c), err)
		}
		read.Uses = &uses
	}
	if c.Edit != nil && c.Edit.Block != nil {
		f := k.facts(ctx)
		read.Facts = &f
	}
	used := k.uses(ctx, p)
	if len(used.refusals) > 0 {
		return "", &used.refusals[0]
	}
	if len(used.pins) > 0 {
		read.Pins = used.pins
	}
	if read.Uses == nil && read.Facts == nil && read.Pins == nil {
		return "", nil
	}
	data, _ := json.Marshal(read) // plain values; marshalling cannot fail
	return digestOf(data), nil
}

func digestOf(data []byte) string {
	return digest.Of(data)
}

// seal binds p to the head and the facts its change read: BaseDigest,
// FactsDigest and the folded intent digest.
func (k *Kernel) seal(ctx context.Context, spec KindSpec, p *Plan) error {
	base, r := k.head(ctx, p.Change)
	if r == nil {
		p.FactsDigest, r = k.factsOf(ctx, spec, *p)
	}
	if r != nil {
		p.Refusals = append(p.Refusals, *r)
		return r
	}
	p.BaseDigest, p.plannerIntent = base, p.IntentDigest
	p.IntentDigest = folded(p.IntentDigest, base, p.FactsDigest)
	return nil
}

// swap is the compare half of publishing p: the head and the facts read
// again must be the ones p was planned from, else PlanStale. It answers the
// plan with the planner's own intent digest, which the planner checks. A
// plan that does not carry the planner's intent (read back from its digest
// or a file) is planned again to learn it, unless nothing was folded in.
func (k *Kernel) swap(ctx context.Context, pl Planner, spec KindSpec, p Plan) (Plan, error) {
	base, r := k.head(ctx, p.Change)
	if r != nil {
		return p, r
	}
	facts, r := k.factsOf(ctx, spec, p)
	if r != nil {
		return p, r
	}
	raw := p.plannerIntent
	if raw == "" && base == "" && facts == "" {
		return p, nil
	}
	if raw == "" {
		fresh, err := pl.Plan(ctx, p.Change)
		if err != nil {
			return p, err
		}
		raw = fresh.IntentDigest
	}
	carried := p.plannerIntent != ""
	switch {
	case carried && p.BaseDigest != base:
		return p, stale(fmt.Sprintf("the head of %s moved from %s to %s since the plan", repoOf(p.Change.Kind, p.Change.Registry, p.Change.Name),
			cmp.Or(p.BaseDigest, "none"), cmp.Or(base, "none")))
	case carried && p.FactsDigest != facts:
		return p, stale("the facts the plan was decided from (what uses the block, the installation facts) moved since the plan")
	case folded(raw, base, facts) != p.IntentDigest:
		return p, stale("the block, its head or the facts it was decided from moved since the plan you passed")
	}
	p.IntentDigest = raw
	return p, nil
}

// stale is PlanStale: why the plan moved, and to plan again.
func stale(why string) *refusal.Refusal {
	return refusal.New(refusal.PlanStale, "plan", why+": plan the change again and review the new plan")
}

// Places names uses as an in-use refusal does, for a planner that refuses
// a removal inside a document (a ladder the platform map drops).
func Places(uses []Use) string { return places(uses) }
