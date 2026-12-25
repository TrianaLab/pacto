package block

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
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
// when the uses could not be read: unknown is never "not in use". It
// returns the uses it refuses for, each as the plan's impact names it.
func (k *Kernel) inUse(ctx context.Context, spec KindSpec, c Change) (*refusal.Refusal, []Affected) {
	if keeps(spec, c) {
		return nil, nil
	}
	r := removedRef(c)
	code := cmp.Or(spec.InUseCode, refusal.ArgumentInvalid)
	if spec.InUse == nil {
		return refusal.New(code, r.String(), "Pacto cannot check what uses a "+string(spec.Kind)+" block yet, so "+r.String()+" is not deleted or retired"), nil
	}
	uses, err := spec.InUse(ctx, k, r)
	switch {
	case err != nil && len(uses) == 0:
		return unreadUses(code, r, err), nil
	case len(uses) == 0:
		return nil, nil
	}
	why := "uses " + r.String()
	msg := r.String() + " is in use by " + places(uses) + ": move or retire them first"
	if c.Kind == KindCatalog {
		why = "comes from " + r.String()
		msg = places(uses) + " come from " + r.String() + " and are in use; re-sign them as your own first"
	} else if routes := routesStillUse(uses, path.Base(r.Repo)); routes != "" {
		msg = routes + " (" + places(uses) + "): move them to another gateway or remove them first"
	}
	if c.Kind == KindService && c.Action == ActionRetire {
		// the consumers whose range accepts no other running version (fleet.BlockUses), counted as the plan lists them
		why = "accepts only " + c.Version
		verb := " still accept only "
		if len(uses) == 1 {
			verb = " still accepts only "
		}
		msg = countOf(len(uses), "consumer") + verb + c.Version + ": " + places(uses) + "; publish a newer version they accept first"
	}
	if routes := routesStillUse(uses, path.Base(r.Repo)); routes != "" && c.Kind != KindCatalog {
		msg = routes + " (" + places(uses) + "): move them to another gateway or remove them first"
	}
	if err != nil {
		// what it sees uses r, and what it could not read may too: refused either way
		msg = strings.TrimSuffix(msg, ": move or retire them first") + "; and what uses it elsewhere could not be read (" + err.Error() + ")"
	}
	impact := make([]Affected, 0, len(uses))
	for _, u := range uses {
		impact = append(impact, Affected{Service: places([]Use{u}), Why: why})
	}
	return refusal.New(code, r.String(), msg), impact
}

// countOf is "1 consumer" or "n consumers".
func countOf(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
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
	return refusal.New(unreadCode(err, code), r.String(), "what uses "+r.String()+" could not be read, so it is not deleted or retired").WithCause(err)
}

// unreadCode is the code of a read that failed with err: the refusal err
// carries (a cluster that does not answer is ClusterUnreachable), never a
// finding about what was not read; fallback when err names none (cold
// test r11 M13).
func unreadCode(err error, fallback refusal.Code) refusal.Code {
	if r, ok := refusal.Of(err); ok {
		return r.Code
	}
	return fallback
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

// neverInUse is the in-use rule of a grant: it is revoked or replaced, and
// nothing depends on it, so revoking one is never refused for its uses.
func neverInUse(context.Context, *Kernel, Ref) ([]Use, error) { return nil, nil }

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
// for a plan to compare and swap at publish. A whole-document kind lives in
// its installation repository, never at <registry>/<name>, so its planner
// binds the declaration it read instead (a delete of a grant names an
// identity, no repository).
func (k *Kernel) head(ctx context.Context, c Change) (string, *refusal.Refusal) {
	if c.Registry == "" || c.Name == "" || k.o.Registry == nil || slices.Contains(WholeDocumentKinds, c.Kind) {
		return "", nil
	}
	repo := repoOf(c.Kind, c.Registry, c.Name)
	head, err := k.o.Registry.Head(ctx, repo)
	if err != nil {
		return "", refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error()+"; whether the block moved since the plan is unknown")
	}
	return head, nil
}

// Base is the published block plan p was planned on, its repository at
// p.BaseDigest: what a review of p diffs against. A plan that read no head
// (a new block, or a change named under no registry) has none, NotPublished.
func (k *Kernel) Base(ctx context.Context, p Plan) (Block, error) {
	if p.BaseDigest == "" {
		return Block{}, refusal.New(refusal.NotPublished, "base", "the plan of "+string(p.Kind)+" "+p.Name+" read no published revision, so there is nothing to compare it with")
	}
	b, r := k.resolve(ctx, Ref{Repo: repoOf(p.Change.Kind, p.Change.Registry, p.Change.Name), Digest: p.BaseDigest})
	if r != nil {
		return Block{}, r
	}
	return b, nil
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
// the digest each gateway a service plan's routes name was pinned at. A
// uses answer that cannot be read is the in-use refusal; a gateway that
// cannot be read, its refusal.
func (k *Kernel) factsOf(ctx context.Context, spec KindSpec, p Plan) (string, *refusal.Refusal) {
	c := p.Change
	var read struct {
		Uses     *[]Use            `json:"uses,omitempty"`
		Facts    *Facts            `json:"facts,omitempty"`
		Gateways map[string]string `json:"gateways,omitempty"`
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
	// a gateway the change cannot use refused the plan before it is sealed
	// (PlanChange); only the gateways it pins are facts
	if gw := k.gateways(ctx, p); len(gw.pins) > 0 {
		read.Gateways = gw.pins
	}
	if read.Uses == nil && read.Facts == nil && read.Gateways == nil {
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

// swap is the compare half of publishing p: fresh, the change planned
// again, must have read the head and the facts p was planned from, else
// PlanStale. It answers p with the planner's own intent digest, which the
// planner checks. A plan that does not carry the planner's intent (read
// back from its digest or a file) is compared by its digest alone, and
// one whose fresh plan folded nothing in goes to its planner as it is.
func swap(p, fresh Plan) (Plan, error) {
	carried := p.plannerIntent != ""
	switch {
	case !carried && fresh.BaseDigest == "" && fresh.FactsDigest == "":
		return p, nil // nothing was folded in: the planner checks its own digest
	case carried && p.BaseDigest != fresh.BaseDigest:
		return p, stale(fmt.Sprintf("the head of %s moved from %s to %s since the plan", repoOf(p.Change.Kind, p.Change.Registry, p.Change.Name),
			cmp.Or(p.BaseDigest, "none"), cmp.Or(fresh.BaseDigest, "none")))
	case carried && p.FactsDigest != fresh.FactsDigest:
		return p, stale("the facts the plan was decided from (what uses the block, the installation facts) moved since the plan")
	}
	// A carried plan is judged by its own planner intent, which its planner
	// checks against what it writes; any other by the fresh plan's.
	raw := cmp.Or(fresh.plannerIntent, fresh.IntentDigest)
	if carried {
		raw = p.plannerIntent
	}
	if folded(raw, fresh.BaseDigest, fresh.FactsDigest) != p.IntentDigest {
		return p, stale("the block, its head or the facts it was decided from moved since the plan you passed")
	}
	p.IntentDigest, p.BaseDigest, p.FactsDigest = raw, fresh.BaseDigest, fresh.FactsDigest
	return p, nil
}

// ReviewedIntent is the intent digest a person reviewed for p, a plan
// Publish hands its planner (whose IntentDigest is the planner's own): what
// a draft of p carries so a person publishes the same plan.
func ReviewedIntent(p Plan) string {
	return folded(p.IntentDigest, p.BaseDigest, p.FactsDigest)
}

// stale is PlanStale: why the plan moved, and to plan again.
func stale(why string) *refusal.Refusal {
	return refusal.New(refusal.PlanStale, "plan", why+": plan the change again and review the new plan")
}

// Places names uses as an in-use refusal does, for a planner that refuses
// a removal inside a document (a ladder the platform map drops).
func Places(uses []Use) string { return places(uses) }
