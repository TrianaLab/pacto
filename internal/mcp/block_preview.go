package mcp

import (
	"bytes"
	"cmp"
	"context"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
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
// caller's view of the fleet, which a server with no view cannot read.
func (a blockPreviewArgs) offering(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode) (contract.EnvironmentOffering, error) {
	if strings.HasPrefix(a.Offering, contract.OCIScheme) {
		return contract.EnvironmentOffering{Ref: a.Offering, Compatibility: a.Compatibility, Values: a.Values}, nil
	}
	if b.view == nil {
		return contract.EnvironmentOffering{}, refusal.New(refusal.ArgumentInvalid, "preview.offering", "this server reads no fleet, so it cannot find "+
			cmp.Or(a.Offering, "the default preview offering "+fleet.DefaultPreviewOffering)+" by name: pass preview.offering as an oci:// reference, such as oci://<registry>/"+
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
	o, err := a.Preview.offering(ctx, req, b)
	if err != nil {
		return nil, nil, err
	}
	url := ""
	pv, err := block.RunPreview(ps, o, time.Duration(a.Preview.TTLMinutes)*time.Minute, approval.ChangeSet, time.Now(),
		func(_ int, c block.Change) (block.Plan, error) {
			ctx, err := b.withCaller(ctx, c, block.Approval{})
			if err != nil {
				return block.Plan{}, err
			}
			p, err := b.Kernel.PlanChange(ctx, c)
			if err == nil && len(p.NeedsPerson) > 0 {
				err = refusal.New(p.NeedsPerson[0], "preview", "the preview of "+p.Name+" needs a person: "+prepareDecision(p))
			}
			url = cmp.Or(url, appURL(p))
			return p, err
		}, b.publishDraft(ctx, approval))
	if err != nil {
		return nil, nil, err
	}
	ans := map[string]any{"preview": pv, "environment": pv.Environment, "draft": true, "onBehalfOf": a.OnBehalfOf}
	if url != "" {
		ans["url"] = url
	}
	r, err := jsonResult(ans)
	return r, nil, err
}

// appURL is the address the first route of plan p's contract serves, empty
// when it declares none.
func appURL(p block.Plan) string {
	c, err := contract.Parse(bytes.NewReader(p.Declarations))
	if err != nil {
		return ""
	}
	for _, cfg := range c.Configurations {
		if u := fleet.RouteURL(cfg.Values); u != "" {
			return u
		}
	}
	return ""
}

// blockDiscardPreview ends the previews of a.DiscardPreview
// (block.DiscardPreview), or extends those of a.ExtendPreview
// (block.ExtendPreview), as drafts on behalf of a.OnBehalfOf.
func blockDiscardPreview(ctx context.Context, b *BlockMode, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
	if a.OnBehalfOf == "" {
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
	var err error
	if len(a.ExtendPreview) > 0 {
		var x block.Extended
		x, err = block.ExtendPreview(a.ExtendPreview, time.Duration(a.ExtendMinutes)*time.Minute, time.Now(), plan, b.publishDraft(ctx, approval))
		ans["steps"], ans["expires"] = x.Steps, x.Expires
	} else {
		ans["steps"], err = block.DiscardPreview(a.DiscardPreview, plan, b.publishDraft(ctx, approval))
	}
	if err != nil {
		return nil, nil, err
	}
	if n := noteFrom(ctx); n != nil {
		n.changeSet = approval.ChangeSet
	}
	r, err := jsonResult(ans)
	return r, nil, err
}
