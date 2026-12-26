package mcp

import (
	"bytes"
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// blockPreviewArgs is pacto_block_publish's preview: the environment
// offering, by name in the caller's view or by ref and compatibility, the
// values set on it and how long the preview lives.
type blockPreviewArgs struct {
	Offering      string         `json:"offering"`
	Compatibility string         `json:"compatibility"`
	Values        map[string]any `json:"values"`
	TTLMinutes    int            `json:"ttl_minutes"`
}

// offering is the environment offering a names: its ref as given (an
// oci:// reference), else the one named (vcluster when none) in the
// caller's view of the fleet, or, on a server with no view, in the fleet
// registry publishes, as pacto block preview reads it (cold test r11 C26).
func (a blockPreviewArgs) offering(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, c block.Change) (contract.EnvironmentOffering, error) {
	if strings.HasPrefix(a.Offering, contract.OCIScheme) {
		return contract.EnvironmentOffering{Ref: a.Offering, Compatibility: a.Compatibility, Values: a.Values}, nil
	}
	if registry := cmp.Or(c.Registry, b.Registry); b.view == nil && b.PreviewOffering != nil && registry != "" {
		ctx, err := b.withCaller(ctx, c, block.Approval{})
		if err != nil {
			return contract.EnvironmentOffering{}, err
		}
		o, err := b.PreviewOffering(ctx, registry, a.Offering)
		o.Values = a.Values
		return o, err
	}
	if b.view == nil {
		return contract.EnvironmentOffering{}, refusal.New(refusal.ArgumentInvalid, "preview.offering", "this server reads no fleet and names no registry, so it cannot find "+
			cmp.Or(a.Offering, "the default preview offering "+fleet.DefaultPreviewOffering)+" by name: plan against a registry, or pass preview.offering as an oci:// reference, such as oci://<registry>/"+
			cmp.Or(a.Offering, fleet.DefaultPreviewOffering)+"@sha256:<digest>, with preview.compatibility")
	}
	q, err := b.view(ctx, req)
	if err != nil {
		return contract.EnvironmentOffering{}, err
	}
	o, err := q.PreviewOffering(a.Offering)
	o.Values = a.Values
	return o, err
}

// blockPreview runs ps, the reviewed plans, in a preview (block.RunPreview)
// as drafts under approval: each derived change is planned for the caller
// and one that needs a person writes nothing.
func blockPreview(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, ps []block.Plan, a blockPublishArgs, approval block.Approval) (*mcpsdk.CallToolResult, any, error) {
	if err := block.CheckPreviewable(ps); err != nil {
		return nil, nil, err
	}
	o, err := a.Preview.offering(ctx, req, b, ps[0].Change)
	if err != nil {
		return nil, nil, err
	}
	url := ""
	var failed error
	pv, err := block.RunPreview(ps, o, time.Duration(a.Preview.TTLMinutes)*time.Minute, approval.ChangeSet, time.Now(),
		func(_ int, c block.Change) (block.Plan, error) {
			ctx, err := b.withCaller(ctx, c, block.Approval{})
			if err != nil {
				return block.Plan{}, err
			}
			p, err := b.Kernel.PlanChange(ctx, c)
			if err == nil && len(p.NeedsPerson) > 0 {
				err = refusal.New(p.NeedsPerson[0], "preview", "the preview of "+p.Name+" needs a person: "+prepareDecision(p, true, refusal.Next{}))
			}
			url = cmp.Or(url, appURL(p, block.PreviewEnvironment(c.Preview)))
			return p, err
		}, firstFailure(b.publishDraft(ctx, approval), &failed))
	if err != nil {
		return nil, nil, err
	}
	pv.Steps = block.Drafted(pv.Steps)
	pv = pv.AsAnswered()
	// what an agent writes is a draft: nothing provisions until a person
	// publishes it (cold test r14 C22), so the answer names no end and no
	// address, and the lifetime counts from the person's start (r15 M19)
	registry := cmp.Or(ps[0].Change.Registry, b.Registry)
	ans := map[string]any{"preview": pv, "environment": pv.Environment, "draft": true, "onBehalfOf": a.OnBehalfOf,
		"next": block.DraftedPreviewNote(pv) + ": they run acceptCommand"}
	flags := a.Preview.flags(approval.ChangeSet)
	// A step that failed (no signer an agent may use, a refusal) keeps no
	// pending draft: the refusal says nothing was written, and it is true
	// (unified audit R12-13).
	cmd := ""
	if failed == nil {
		cmd = b.keepPreviewPending(ctx, req, ans, ps, pv.Environment, flags, a.OnBehalfOf)
	}
	if cmd != "" {
		ans["acceptCommand"] = cmd // the person's preview reads the drafts from the store's registry
	} else {
		ans["acceptCommand"] = "save plans[i] of this answer as plan-<i+1>.json, then run " + a.Preview.command(planFlags(len(ps)), registry, approval.ChangeSet)
		ans["plans"] = planDocs(ps)
	}
	if url != "" && !pv.DraftedOnly() {
		ans["url"] = url
	}
	return setResult(ans, failed, a.digestArg, ps, func(files string) string {
		return a.Preview.command(files, cmp.Or(ps[0].Change.Registry, b.Registry), approval.ChangeSet)
	})
}

// keepPreviewPending keeps each reviewed plan of ps, previewed in
// environment env started with flags, as a pending draft on a server that
// keeps them, so pacto block drafts lists the preview and --withdraw
// removes it, as it does a publish draft (cold test r16 C22): ans then holds
// the drafts (pending), each naming the one command that starts the
// preview (blockdraft.AcceptCommand, cold test r17 M14), which it answers.
// A store that cannot keep one says so (pendingUnstored), keeps none and
// answers "".
func (b *BlockMode) keepPreviewPending(ctx context.Context, req *mcpsdk.CallToolRequest, ans map[string]any, ps []block.Plan, env, flags, onBehalfOf string) string {
	if b.Pending == nil || b.Drafts {
		return ""
	}
	ds := make([]blockdraft.Draft, 0, len(ps))
	for _, p := range ps {
		d, err := b.putPending(ctx, req, p, env, flags, onBehalfOf)
		if err != nil {
			ans["pendingUnstored"] = "the preview was not kept as pending drafts (" + err.Error() + "), so pacto block drafts does not list it"
			return ""
		}
		ds = append(ds, d)
	}
	cmd := blockdraft.AcceptCommand(b.Pending.Registry, ds...)
	kept := make([]map[string]any, len(ds))
	for i, d := range ds {
		kept[i] = map[string]any{"id": d.ID, "repository": b.Pending.Repository, "expiresAt": d.ExpiresAt, "preview": env, "start": cmd}
	}
	ans["pending"] = kept
	return cmd
}

// command is the pacto block preview a person runs for this preview over
// files, the --plan flags of the reviewed plans: the same offering, values
// and lifetime, the registry and the change set.
func (a blockPreviewArgs) command(files, registry, set string) string {
	cmd := "pacto block preview " + files
	if registry != "" {
		cmd += " --registry " + registry
	}
	return cmd + a.flags(set)
}

// flags are the preview's flags beyond its plans and registry, as
// blockdraft.PreviewFlags renders them for every surface.
func (a blockPreviewArgs) flags(set string) string {
	return blockdraft.PreviewFlags(a.Offering, a.Compatibility, a.Values, time.Duration(a.TTLMinutes)*time.Minute, set)
}

// planFlags are the --plan flags of n reviewed plans saved as plan-1.json
// and on.
func planFlags(n int) string {
	files := make([]string, n)
	for i := range files {
		files[i] = "--plan plan-" + strconv.Itoa(i+1) + ".json"
	}
	return strings.Join(files, " ")
}

// appURL is the address the first route of plan p's contract serves in
// preview environment env (its own, fleet.PreviewRouteURL), empty when it
// declares none.
func appURL(p block.Plan, env string) string {
	c, err := contract.Parse(bytes.NewReader(p.Declarations))
	if err != nil {
		return ""
	}
	for _, cfg := range c.Configurations {
		if u := fleet.PreviewRouteURL(env, cfg.Values); u != "" {
			return u
		}
	}
	return ""
}

// blockDiscardPreview ends the previews of a.DiscardPreview
// (block.DiscardPreview), or extends those of a.ExtendPreview
// (block.ExtendPreview), as drafts on behalf of a.OnBehalfOf.
func blockDiscardPreview(ctx context.Context, b *BlockMode, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
	if !refusal.PersonNamed(a.OnBehalfOf) {
		return refusalResult(onBehalfOfRequired(), nil), nil, nil
	}
	approval := block.Approval{Agent: true, OnBehalfOf: a.OnBehalfOf, ChangeSet: a.ChangeSet}
	if approval.ChangeSet == "" {
		approval.ChangeSet = block.NewChangeSet()
	}
	plan := func(c block.Change) (block.Plan, error) {
		ctx, err := b.withCaller(ctx, c, block.Approval{})
		if err != nil {
			return block.Plan{}, err
		}
		return b.Kernel.PlanChange(ctx, c)
	}
	ans := map[string]any{"changeSet": approval.ChangeSet, "draft": true, "onBehalfOf": a.OnBehalfOf}
	var err, failed error
	publish := firstFailure(b.publishDraft(ctx, approval), &failed)
	flag, refs, ttl, path := "--discard ", a.DiscardPreview, "", "discard_preview"
	if len(a.ExtendPreview) > 0 {
		var x block.Extended
		x, err = block.ExtendPreview(a.ExtendPreview, time.Duration(a.ExtendMinutes)*time.Minute, time.Now(), plan, publish)
		ans["steps"], ans["expires"] = block.Drafted(x.Steps), x.Expires
		flag, refs, ttl, path = "--extend ", a.ExtendPreview, " --ttl "+strconv.Itoa(a.ExtendMinutes)+"m", "extend_preview"
	} else {
		var steps []block.PublishStep
		steps, err = block.DiscardPreview(a.DiscardPreview, plan, publish)
		ans["steps"] = block.Drafted(steps)
	}
	if err != nil {
		return nil, nil, err
	}
	if n := noteFrom(ctx); n != nil {
		n.changeSet = approval.ChangeSet
	}
	return setResult(ans, failed, path, nil, func(string) string {
		return "pacto block preview " + flag + strings.Join(refs, " "+flag) + ttl + " --change-set " + approval.ChangeSet
	})
}
