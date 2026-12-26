package mcp

import (
	"cmp"
	"context"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// draftsPage is the drafts a page holds when the caller names no
// page_size: a draft summary, its accept command included, is some 900
// bytes.
const draftsPage = 15

type blockDraftsArgs struct {
	ID string `json:"id"`
	pageArgs
}

type blockWithdrawArgs struct {
	ID string `json:"id"`
}

// draftSummary is one pending draft as a listing names it; pacto_block_drafts
// with its id answers the whole draft.
type draftSummary struct {
	ID         string     `json:"id"`
	Kind       block.Kind `json:"kind"`
	Name       string     `json:"name,omitempty"`
	Author     string     `json:"author"`
	ActorClass string     `json:"actorClass"`
	// OnBehalfOf is the person an agent wrote the draft for (R14-32, RC89).
	OnBehalfOf   string    `json:"onBehalfOf,omitempty"`
	IntentDigest string    `json:"intentDigest"`
	Preview      string    `json:"preview,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
	// AcceptCommand is the command the person accepts the draft with, as
	// pacto block drafts prints it (blockdraft.AcceptCommandOf).
	AcceptCommand string `json:"acceptCommand"`
}

func summaryOf(registry string, d blockdraft.Draft, all []blockdraft.Draft) draftSummary {
	return draftSummary{ID: d.ID, Kind: d.Kind, Name: d.Name, Author: d.Author, ActorClass: d.ActorClass, OnBehalfOf: blockdraft.For(d), IntentDigest: d.IntentDigest, Preview: d.Preview,
		CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt, AcceptCommand: blockdraft.AcceptCommandOf(registry, d, all)}
}

// storeDraft stores plan p, answered as view's draft, as a pending agent
// draft and names its id, expiry and the commands that close it.
func (b *BlockMode) storeDraft(ctx context.Context, p block.Plan, view *blockPlanView) error {
	d, err := b.Pending.Put(ctx, blockdraft.Draft{Kind: p.Kind, Name: p.Name, Change: view.Change, IntentDigest: p.IntentDigest,
		Author: view.Draft.Author, AuthorSource: view.Draft.AuthorSource, ActorClass: ActorAgent})
	if err != nil {
		return err
	}
	view.Draft.ID, view.Draft.ExpiresAt = d.ID, &d.ExpiresAt
	view.Draft.Accept = "the draft is pending in " + b.Pending.Repository + " until " + d.ExpiresAt.Format(time.RFC3339) + ", unsigned and never applied: " +
		"a person reviews it and runs " + blockdraft.AcceptCommand(b.Pending.Registry, d) + ", which plans it again and signs it as them, " +
		"or withdraws it with pacto block drafts --withdraw " + d.ID + "; you withdraw it with pacto_block_withdraw"
	return nil
}

// registerBlockDrafts adds pacto_block_drafts and pacto_block_withdraw.
func registerBlockDrafts(server *mcpsdk.Server, b *BlockMode) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_drafts",
		Annotations: readOnly(true),
		Description: "List the pending agent drafts pacto_block_plan stored on this server, newest first, one page at a time: pass a page's " +
			"nextCursor as cursor for the next (15 drafts a page unless page_size says). Each draft is unsigned, " +
			"named by its author, actor class agent, waiting for a person and never applied. A draft lasts until a person publishes it " +
			"with their own signature, the author or a person withdraws it, or it expires. You see the drafts you wrote and those whose " +
			"blocks your view of the fleet holds; hidden counts the rest, never naming them. id answers one draft whole, its change included.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"id": {Type: "string", Description: "One draft's id, to read it whole"},
		}), nil),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockDraftsArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockDrafts(ctx, req, b, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_withdraw",
		Annotations: writes(false, false, true),
		Description: "Withdraw a pending draft you wrote with pacto_block_plan, so no person publishes it. Only its author withdraws a draft " +
			"here; a person withdraws any draft with pacto block drafts --withdraw. To change it instead, plan again as fix_problem leads.",
		InputSchema: inputSchema(map[string]property{
			"id": {Type: "string", Description: "The draft's id, as pacto_block_plan or pacto_block_drafts answered it"},
		}, []string{"id"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockWithdrawArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockWithdraw(ctx, req, b, a)
	})
}

// draftVisible reports whether the caller of req sees draft d: their own,
// or one whose blocks their view holds (every draft without a view).
func (b *BlockMode) draftVisible(ctx context.Context, req *mcpsdk.CallToolRequest) (func(blockdraft.Draft) bool, error) {
	user, _ := callerOf(ctx, req)
	if b.scope == nil {
		return func(blockdraft.Draft) bool { return true }, nil
	}
	scope, err := b.scope(ctx, req)
	if err != nil {
		return nil, err
	}
	return func(d blockdraft.Draft) bool { return d.Author == user || blockdraft.Outside(d.Change, scope) == "" }, nil
}

// blockDrafts is one page of the pending drafts the caller sees, or with
// a.ID that one draft whole.
func blockDrafts(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, a blockDraftsArgs) (*mcpsdk.CallToolResult, any, error) {
	visible, err := b.draftVisible(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	if a.ID != "" {
		d, err := b.Pending.Get(ctx, a.ID)
		if err == nil && !visible(d) {
			err = refusal.New(refusal.NotFound, "id", "no pending draft "+a.ID+" in your view of the fleet")
		}
		if err != nil {
			return nil, nil, err
		}
		all, _ := b.Pending.List(ctx) // a preview's command names its other drafts; an unread list names this one
		r, err := jsonResult(struct {
			blockdraft.Draft
			AcceptCommand string `json:"acceptCommand"`
		}{d, blockdraft.AcceptCommandOf(b.Pending.Registry, d, all)})
		return r, nil, err
	}
	a.PageSize = cmp.Or(a.PageSize, draftsPage)
	digest := fleet.QueryDigest(a)
	p, err := livePage(a.pageArgs, digest)
	if err != nil {
		return nil, nil, err
	}
	asOf := time.Now().UTC()
	all, err := b.Pending.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := struct {
		Drafts     []draftSummary `json:"drafts"`
		NextCursor string         `json:"nextCursor,omitempty"`
		Hidden     int            `json:"hidden,omitempty"`
		Repository string         `json:"repository"`
		AsOf       time.Time      `json:"asOf"`
		// Complete is true: the repository's tags are read whole.
		Complete bool `json:"complete"`
	}{Drafts: []draftSummary{}, Repository: b.Pending.Repository, AsOf: asOf, Complete: true}
	var seen []blockdraft.Draft
	for _, d := range all {
		if visible(d) {
			seen = append(seen, d)
		} else {
			out.Hidden++
		}
	}
	page, next := blockdraft.Page(seen, p.Cursor, p.Limit)
	for _, d := range page {
		out.Drafts = append(out.Drafts, summaryOf(b.Pending.Registry, d, seen))
	}
	if next != "" {
		out.NextCursor = fleet.EncodeCursor(next, 0, digest)
	}
	r, err := jsonResult(out)
	return r, nil, err
}

// blockWithdraw withdraws the caller's own pending draft a.ID.
func blockWithdraw(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, a blockWithdrawArgs) (*mcpsdk.CallToolResult, any, error) {
	user, source := callerOf(ctx, req)
	visible, err := b.draftVisible(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	d, err := b.Pending.Get(ctx, a.ID)
	switch {
	case err != nil:
		return nil, nil, err
	case !visible(d):
		return nil, nil, refusal.New(refusal.NotFound, "id", "no pending draft "+a.ID+" in your view of the fleet")
	}
	if err := app.MCPWriteIdentity(user, source).MayWithdraw(d); err != nil {
		return nil, nil, err // the one rule pacto block drafts --withdraw reads too (unified audit R13-35, RC89)
	}
	if err := b.Pending.Close(ctx, a.ID, blockdraft.StateWithdrawn, user, ""); err != nil {
		return nil, nil, err
	}
	r, err := jsonResult(map[string]any{"withdrawn": true, "id": a.ID})
	return r, nil, err
}
