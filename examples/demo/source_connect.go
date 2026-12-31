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
// (the name, the type's closed schema, a token read from a Secret, a host
// the installation allows, a name or an applier scope another instance
// holds), against the demo's settings and the tab's other instances, as an
// installation plans against its own. It signs nothing.
type demoSourcePlanner struct{ reg block.Resolver }

// Plan is the source document c describes, or every check it fails, with
// its answer to the change's scopes.
func (pl demoSourcePlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	var values map[string]any
	if c.Edit != nil {
		values = c.Edit.Values
	}
	facts := block.Facts{Read: true, Trust: &block.Trust{Sources: block.SourceSettings{AllowedHosts: demoSourceHosts()}}}
	src, others := block.Source{Name: c.Name, Doc: values, New: c.Action == block.ActionCreate}, pl.instances(ctx)
	refused, person := block.CheckSource(src, others, facts)
	p := block.Plan{Name: c.Name, NeedsPerson: person}
	if c.Scopes != nil {
		p.Detail = block.SourceDetail{Scopes: block.ScopesOf(src, others, *c.Scopes)}
	}
	if len(refused) > 0 {
		p.Refusals = refused
		return p, &refused[0]
	}
	body, _ := json.Marshal(values) // plain data
	p.Declarations, p.IntentDigest = body, digestOf(c.Name+"\n"+string(body))
	return p, nil
}

// instances are the source instances the tab lists (GET
// /api/block/list?kind=source), each read from its declaration.
func (pl demoSourcePlanner) instances(ctx context.Context) []block.Source {
	page, _ := pl.reg.List(ctx, block.ListQuery{Kind: block.KindSource, Limit: block.MaxSources}) // the tab's own list never fails
	out := []block.Source{}
	for _, b := range page.Blocks {
		var doc map[string]any
		_ = json.Unmarshal(b.Files["source.json"], &doc) // written by demoSourceBlocks
		out = append(out, block.Source{Name: b.Name, Doc: doc})
	}
	return out
}

// demoSourceInstances are the data sources the demo installation published:
// its registry and the Argo CD that applies the payments namespace of the
// hub, which a second applier there overlaps.
var demoSourceInstances = []block.Source{
	{Name: "registry-acme", Doc: map[string]any{"type": "registry", "ref": "ghcr.io/acme"}},
	{Name: "argocd-payments", Doc: map[string]any{"type": "argocd", "url": "https://argocd.acme.example", "cluster": demoHubName, "namespace": "payments"}},
}

// demoSourceBlocks are demoSourceInstances as GET /api/block/list?kind=source
// answers them.
func demoSourceBlocks() []block.Block {
	if smallWorld {
		return nil // the small team connected no data source
	}
	out := make([]block.Block, len(demoSourceInstances))
	for i, s := range demoSourceInstances {
		doc, _ := json.Marshal(s.Doc) // plain data
		tag := s.Name + ".1"
		out[i] = block.Block{Kind: block.KindSource, Name: s.Name, Version: tag, Ref: block.Ref{Repo: s.Name, Version: tag, Digest: makerDigest("source " + tag)},
			Files: map[string][]byte{"source.json": doc}, Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
	}
	return out
}

// Publish writes nothing: the tab signs nothing.
func (demoSourcePlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, demoSourceNoPublish)
}
