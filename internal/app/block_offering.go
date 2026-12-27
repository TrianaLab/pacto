package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/wrapgen"
)

// wrapSchemaFile is the parameter schema a wrapped draft writes.
const wrapSchemaFile = "configuration/provisioning.schema.json"

// offeringPlanner plans the offering kind: an inferred offering accepted
// through the declare engine (start inferred), a workload that already
// runs wrapped as a draft offering (start wrap), a signed catalog copied
// into the registry (start catalog) and a block another installation
// published, imported by digest (start import). With no start, the next
// version of a published offering sets its summary or owner (Edit), and a
// set path changes the binding of an offering (bindingPlanner).
type offeringPlanner struct{ s *Service }

// Plan plans c through the engine its start names. Edit paths
// (block.OfferingEditPaths) bind a published offering, with no start;
// beside a start they are ArgumentInvalid, never dropped: the start's
// draft publishes first (a wrapped draft composes its own objects, so no
// adapter binds it).
func (pl offeringPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if editsOnlyContractFields(c) || c.Start == nil && c.Action == block.ActionRetire { // an offering is a service contract: an edit or a retire is its next version
		return planLifecycle(ctx, pl.s, c)
	}
	if c.Edit != nil && len(c.Edit.Set) > 0 && c.Start != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "edit", "edit binds a published offering to its adapters: "+
			"publish the "+c.Start.Name()+" draft first, then bind it with edit and no start")
	}
	switch c.Start.Name() {
	case "inferred":
		p, err := planDeclared(ctx, pl.s, offeringRequest(ctx, c))
		files := map[string][]byte{block.ProducersFile: observedProducer(cmp.Or(c.Name, p.Name), c.Start.Inferred.String())}
		maps.Copy(files, p.Files) // a declare plan holds no producers file of its own
		p.Files = files
		return p, err
	case "wrap":
		p, err := planWrap(c)
		if err == nil {
			err = firstOfferingOwner(ctx, pl.s, c, p.Name)
		}
		return p, err
	case "catalog":
		return catalogPlanner(pl).Plan(ctx, c)
	case "import":
		return importPlanner{pl.s, block.KindOffering}.Plan(ctx, c)
	case "":
		if c.Edit != nil && len(c.Edit.Set) > 0 {
			return bindingPlanner(pl).Plan(ctx, c)
		}
	}
	return block.Plan{}, block.NoStart(c)
}

// Publish writes an accepted offering as the declare engine does, and a
// wrapped draft, planned again, as every new block publishes.
func (pl offeringPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if editsOnlyContractFields(p.Change) {
		return publishContractEdit(ctx, pl.s, p, a)
	}
	if p.Change.Start == nil && p.Change.Action == block.ActionRetire {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "action", block.LifecycleFromFolder)
	}
	switch p.Change.Start.Name() {
	case "inferred":
		return declareBlock(ctx, pl.s, offeringRequest(ctx, p.Change), p, a)
	case "wrap":
		d, err := planWrap(p.Change)
		if err != nil {
			return block.Ref{}, err
		}
		return publishNew(ctx, pl.s, p, d, a, "the wrapped draft")
	case "catalog":
		return catalogPlanner(pl).Publish(ctx, p, a)
	case "import":
		return importPlanner{pl.s, block.KindOffering}.Publish(ctx, p, a)
	case "":
		if p.Change.Edit != nil && len(p.Change.Edit.Set) > 0 {
			return bindingPlanner(pl).Publish(ctx, p, a)
		}
	}
	return block.Ref{}, block.NoStart(p.Change)
}

// editsOnlyContractFields says c sets only the paths every published
// contract's next version takes (its summary and owner); any other set path
// changes the offering's binding.
func editsOnlyContractFields(c block.Change) bool {
	if !editsContract(c) {
		return false
	}
	for p := range c.Edit.Set {
		if !slices.Contains(block.ContractEditPaths, p) {
			return false
		}
	}
	return true
}

// ownerRequiredFirst is the refusal of the first version of the offering
// name that names no owner team, at the change's owner field, offered or
// accepted (how) for the first time: the demo answers the same.
func ownerRequiredFirst(name, how string) *refusal.Refusal {
	return refusal.New(refusal.OwnerRequired, "owner", "name the team that owns "+name+": it is "+how+" for the first time")
}

// firstOfferingOwner refuses c, a change that drafts the offering name
// whose contract names c's owner alone (a wrapped draft), when it names
// none and the registry holds no version of name: a first version names
// the team that owns it (ownerRequiredFirst). A plan that cannot tell
// whether it is the first (no registry is named, or the registry does not
// read) does not invent the refusal: its publish names the registry and
// reads it, refusing NoRegistry or RegistryUnreadable there, and the kernel
// plans the change again before any publish, so a first version is never
// written without its owner. A catalog or an import copies a publisher's
// signed bytes, its owner theirs, so neither starts here; an inferred
// offering's first acceptance is the declare engine's (OwnerRequired).
func firstOfferingOwner(ctx context.Context, s *Service, c block.Change, name string) error {
	repo := subjectRepo(block.Change{Name: name, Registry: c.Registry}, BlockCallerOf(ctx).Declare.Registry)
	if c.Owner != "" || repo == "" {
		return nil
	}
	if head, err := (blockRegistry{s}).Head(ctx, repo); err != nil || head != "" {
		return nil
	}
	return ownerRequiredFirst(name, "offered")
}

// observedProducer is the producers file of an offering accepted from an
// inferred contribution: the installation the detection observed, which
// Pacto never installs.
func observedProducer(name, detection string) []byte {
	return fmt.Appendf(nil, "observed:\n  name: %q\n  detection: %q\n", name, detection)
}

// offeringRequest is the caller's declare request accepting the offering c
// names from the contribution its inferred start pins, at c's version and
// owner.
func offeringRequest(ctx context.Context, c block.Change) DeclareRequest {
	req := BlockCallerOf(ctx).Declare
	req.Service, req.From = fleet.OfferingSubjectPrefix+c.Name, contract.OCIScheme+c.Start.Inferred.String()
	req.Registry, req.Version, req.Owner = cmp.Or(c.Registry, req.Registry), cmp.Or(c.Version, req.Version), cmp.Or(c.Owner, req.Owner)
	req.OnBehalfOf = cmp.Or(c.OnBehalfOf, req.OnBehalfOf)
	return req
}

// planWrap drafts an offering from the running workload c's wrap start
// names: wrapgen closes the chosen values into tiered parameters with
// today's values as defaults and every sensitive value as a Secret
// reference, and the kernel holds the drafted parameters to T1 to T4. The intent
// digest names every file of the draft.
func planWrap(c block.Change) (block.Plan, error) {
	w := c.Start.Wrap
	choices := make([]wrapgen.Choice, len(w.Choices))
	for i, x := range w.Choices {
		choices[i] = wrapgen.Choice{Path: x.Path, Tier: x.Tier, Minimum: x.Minimum, Maximum: x.Maximum, Enum: x.Enum, Sensitive: x.Sensitive}
	}
	d, findings := wrapgen.Generate(wrapgen.Source{Kind: w.Kind, Name: w.Name, Namespace: w.Namespace, Chart: w.Chart, ChartVersion: w.ChartVersion,
		Repository: w.Repository, Values: w.Values, Objects: w.Objects, Owner: c.Owner}, choices)
	p := block.Plan{Name: cmp.Or(c.Name, w.Name)}
	for _, f := range findings {
		p.Refusals = append(p.Refusals, *refusal.Recorded(string(f.Code), refusal.FamilyParameters, f.Path, f.Message))
	}
	if d.Files == nil {
		return p, &p.Refusals[0] // wrapgen drafts nothing only when it refused
	}
	p.Declarations, p.Files, p.Params, p.IntentDigest = d.Files[DefaultContractPath], d.Files, schemaDoc(d.Files[wrapSchemaFile]), filesDigest(d.Files)
	if len(p.Refusals) > 0 {
		return p, &p.Refusals[0]
	}
	return p, nil
}

// filesDigest is the intent digest of a draft's files: every name and its
// bytes, in name order.
func filesDigest(files map[string][]byte) string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		h.Write([]byte(name + "\x00"))
		h.Write(files[name])
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}
