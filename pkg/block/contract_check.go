package block

import (
	"bytes"
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// contractRefusals holds the contract a plan of a kind a contract describes
// would publish to the validation the fleet runs on every published
// revision, so the review refuses what the fleet would mark invalid: one
// refusal per error, at its contract path, with the validator's own code
// and message. A service plan that carries its whole bundle (Files) runs the
// fleet's full run (validation.ValidateDocumentStagesWith, fleet
// setStages), its configuration refs resolved through the kernel's
// registry, so a value an environment may not set is refused here, not
// found invalid after delivery (cold test 11 B2); a plan with the
// declarations alone runs the structural layer. Declarations that are no
// contract document (an acceptance record) are another engine's to check.
func (k *Kernel) contractRefusals(ctx context.Context, spec KindSpec, p Plan) []refusal.Refusal {
	if !bytes.Equal(spec.Document, validation.SchemaBytes()) {
		return nil
	}
	c, doc, err := contract.ParseDocument(p.Declarations)
	if err != nil || len(p.Declarations) == 0 {
		return nil
	}
	var res validation.ValidationResult
	// ponytail: only a service plan carries its whole bundle; another kind's planner drafts only the files it changes
	if len(p.Files) == 0 || p.Kind != KindService {
		res = validation.ValidateStructuralRaw(p.Declarations)
	} else {
		files := filesFS(p.Files)
		files[contractFile] = &fstest.MapFile{Data: p.Declarations}
		res = validation.Merged(validation.ValidateDocumentStagesWith(ctx, c, doc, files, validation.ConfigRefOptions{Resolver: kernelBundles{k}}))
	}
	out := make([]refusal.Refusal, 0, len(res.Errors))
	for _, e := range res.Errors {
		at := cmp.Or(e.Path, contractFile)
		code := refusal.ContractInvalid
		if known, ok := refusal.Parse(e.Code); ok {
			code = known
		}
		r := refusal.New(code, at, validation.Sentence(validation.InvalidAt(p.Name, at, e.Message)+"; fix "+at+" and plan again"))
		r.Field = e.Field
		out = append(out, *r)
	}
	return out
}

// configurationAt is a contract path into one configuration, by index
// (configurations[<index>], the contract's own paths) or by name
// (configurations.<name>, the paths the use, network and prerequisite checks
// write), and the key inside its values when it names one.
var configurationAt = regexp.MustCompile(`^configurations(?:\[(\d+)\]|\.([^.\[]+))(?:\.values\.(.+))?`)

// nameConfigurations sets, on each refusal of p whose path is inside one of
// the contract's configurations, that configuration's name and the key
// inside its values (R15-fields): a page opens the block and field from
// these fields, never from the message.
func nameConfigurations(p *Plan) {
	c, _, err := contract.ParseDocument(p.Declarations)
	if err != nil || c == nil {
		return
	}
	for i, r := range p.Refusals {
		m := configurationAt.FindStringSubmatch(r.Path)
		if m == nil {
			continue
		}
		n := slices.IndexFunc(c.Configurations, func(x contract.Configuration) bool { return x.Name == m[2] })
		if m[1] != "" {
			n, _ = strconv.Atoi(m[1])
		}
		if n >= 0 && n < len(c.Configurations) {
			p.Refusals[i].Configuration, p.Refusals[i].Field = c.Configurations[n].Name, cmp.Or(r.Field, m[3])
		}
	}
}

// kernelBundles resolves a configuration ref through the kernel's
// registry, as the fleet resolves it from the revisions it holds.
type kernelBundles struct{ k *Kernel }

func (r kernelBundles) ResolveBundle(ctx context.Context, ref string) (*contract.Bundle, error) {
	b, re := r.k.resolve(ctx, ParseRef(ref))
	if re != nil {
		return nil, re
	}
	c, err := contract.Parse(bytes.NewReader(b.Files[contractFile]))
	if err != nil {
		return nil, err
	}
	return &contract.Bundle{Contract: c, FS: filesFS(b.Files)}, nil
}
