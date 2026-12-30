package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The flow resources: the first read of each prompt's flow.
const (
	flowAttentionURI = "pacto://flows/attention"
	flowStagesURI    = "pacto://flows/stages"
	flowOfferingsURI = "pacto://flows/offerings"
)

// flowResourceDocs describe each flow resource, for its registration and the
// agent context.
var flowResourceDocs = []struct{ uri, about string }{
	{flowAttentionURI, "what needs your attention, most severe first (the start of pacto_investigate)."},
	{flowStagesURI, "the Stages you may list and what each runs (the start of pacto_promote)."},
	{flowOfferingsURI, "the offerings you may consume (the start of pacto_add_to_service)."},
}

// flowAnswer is a flow resource's answer: the first page of its read that
// fits the answer cap, the page size it took and the call that returns the
// rest.
type flowAnswer struct {
	Flow  any      `json:"flow"`
	Limit int      `json:"limit"`
	Rest  flowCall `json:"rest"`
}

type flowCall struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
}

// registerFlows adds the flow resources: attention and offerings over the
// caller's view of src when the server serves the fleet, Stages through
// reads when it serves the delivery reads.
func registerFlows(server *mcpsdk.Server, src FleetQuerySource, view FleetView, reads DeliveryReads) {
	if src != nil {
		addFlow(server, 0, flowCall{"pacto_fleet_attention", map[string]any{}}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest, limit int) (any, error) {
			q, err := flowQuery(ctx, req, src, view)
			if err != nil {
				return nil, err
			}
			return q.Attention(fleet.AttentionFilter{Limit: limit})
		})
		addFlow(server, 2, flowCall{"pacto_fleet_entities", map[string]any{"consumable": true}}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest, limit int) (any, error) {
			q, err := flowQuery(ctx, req, src, view)
			if err != nil {
				return nil, err
			}
			f := fleet.EntityFilter{Consumable: true, Limit: limit}
			f.Kinds = fleet.ListKinds(string(fleet.KindOffering), f)
			return q.Entities(f)
		})
	}
	if reads != nil {
		addFlow(server, 1, flowCall{"pacto_delivery_status", map[string]any{"view": "environments"}}, func(ctx context.Context, _ *mcpsdk.ReadResourceRequest, limit int) (any, error) {
			return reads(ctx, "environments", url.Values{"limit": {strconv.Itoa(limit)}})
		})
	}
}

// addFlow registers flow resource i of flowResourceDocs, answered by read
// at the default page size, halved until the answer fits the cap.
func addFlow(server *mcpsdk.Server, i int, rest flowCall, read func(context.Context, *mcpsdk.ReadResourceRequest, int) (any, error)) {
	doc := flowResourceDocs[i]
	server.AddResource(&mcpsdk.Resource{
		URI: doc.uri, Name: "pacto_flow_" + doc.uri[len("pacto://flows/"):], MIMEType: catalogMIMEType,
		Description: "Read-only. The first page of " + doc.about + " rest names the call that pages the whole list.",
	}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		answerCap := fleet.Budgets().Defaults.AnswerBytes
		for limit := fleet.Budgets().Defaults.PageSize; ; limit /= 2 {
			v, err := read(ctx, req, limit)
			if err != nil {
				return nil, err
			}
			b, err := json.Marshal(flowAnswer{Flow: v, Limit: limit, Rest: rest})
			if err != nil {
				return nil, fmt.Errorf("encoding %s: %w", doc.uri, err)
			}
			if len(b) <= answerCap || limit == 1 {
				return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{{URI: doc.uri, MIMEType: catalogMIMEType, Text: string(b)}}}, nil
			}
		}
	})
}

// flowQuery is the current query narrowed to the reader's view.
func flowQuery(ctx context.Context, req *mcpsdk.ReadResourceRequest, src FleetQuerySource, view FleetView) (*fleet.Query, error) {
	q, err := src(ctx)
	if err != nil || view == nil {
		return q, err
	}
	var caller *auth.TokenInfo
	if req.Extra != nil {
		caller = req.Extra.TokenInfo
	}
	return view(ctx, caller, q)
}
