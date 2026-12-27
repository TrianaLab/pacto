package main

import (
	"context"
	"encoding/json"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoSourceHosts is the demo installation's sources.allowedHosts, read
// from its newest settings declaration: a data source the tab plans must be
// read from a host under acme.example.
func demoSourceHosts() []string {
	var out []string
	hosts, _ := anypath.Get(demoSettingsNow(), "sources", "allowedHosts").([]any)
	for _, h := range hosts {
		s, _ := h.(string)
		out = append(out, s)
	}
	return out
}

// demoSourceNoPublish says why the tab publishes no data source.
const demoSourceNoPublish = "the demo connects a data source only with a person's signature, and nobody signs in the demo"

// demoSourcePlanner plans, for the block kernel, a data source instance the
// Connect flow describes: the checks pacto block plan source/<name> runs
// (the type's closed schema, a token read from a Secret, a host the
// installation allows, applier overlaps), against the demo's settings and
// no other instance. It signs nothing.
type demoSourcePlanner struct{}

// Plan is the source document c describes, or every check it fails.
func (demoSourcePlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	var values map[string]any
	if c.Edit != nil {
		values = c.Edit.Values
	}
	facts := block.Facts{Read: true, Trust: &block.Trust{Sources: block.SourceSettings{AllowedHosts: demoSourceHosts()}}}
	refused, person := block.CheckSource(block.Source{Name: c.Name, Doc: values, New: c.Action == block.ActionCreate}, []block.Source{}, facts)
	p := block.Plan{Name: c.Name, NeedsPerson: person}
	if len(refused) > 0 {
		p.Refusals = refused
		return p, &refused[0]
	}
	body, _ := json.Marshal(values) // plain data
	p.Declarations, p.IntentDigest = body, digestOf(c.Name+"\n"+string(body))
	return p, nil
}

// Publish writes nothing: the tab signs nothing.
func (demoSourcePlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, demoSourceNoPublish)
}
