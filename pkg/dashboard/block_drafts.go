package dashboard

import (
	"cmp"
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// BlockDrafts is the pending drafts the dashboard's /mcp and its people
// store (pkg/blockdraft/registry).
type BlockDrafts interface {
	Put(ctx context.Context, d blockdraft.Draft) (blockdraft.Draft, error)
	List(ctx context.Context) ([]blockdraft.Draft, error)
	Get(ctx context.Context, id string) (blockdraft.Draft, error)
	Close(ctx context.Context, id, state, by, ref string) error
}

// BlockDraftView is one pending agent draft.
type BlockDraftView struct {
	ID           string    `json:"id" doc:"The draft's id"`
	Kind         string    `json:"kind" doc:"The block's kind"`
	Name         string    `json:"name,omitempty" doc:"The block's name"`
	Author       string    `json:"author" doc:"Who planned the draft, as the server knew them"`
	AuthorSource string    `json:"authorSource" enum:"reviewed,token,local" doc:"How the server knew the author: reviewed by the apiserver, a verified token subject or the local user"`
	ActorClass   string    `json:"actorClass" enum:"agent,person" doc:"agent or person: an agent's draft over /mcp, or a person's on any service (Ask for access); either is unsigned and never applied"`
	IntentDigest string    `json:"intentDigest" doc:"The plan's intent digest: publishing plans the change again and refuses one that moved"`
	CreatedAt    time.Time `json:"createdAt"`
	ExpiresAt    time.Time `json:"expiresAt" doc:"After it the draft is no longer pending"`
}

// BlockDraftList is one page of the pending drafts the viewer sees.
type BlockDraftList struct {
	Drafts     []BlockDraftView `json:"drafts" doc:"The drafts of this page, newest first"`
	NextCursor string           `json:"nextCursor,omitempty" doc:"The cursor of the next page; absent on the last"`
	Hidden     int              `json:"hidden" doc:"Drafts whose blocks your view of the fleet hides: counted, never named"`
	AsOf       time.Time        `json:"asOf" doc:"When the drafts repository was read"`
}

type blockDraftsInput struct {
	Cursor   string `query:"cursor" maxLength:"4096" doc:"nextCursor of the previous page"`
	PageSize int    `query:"pageSize" minimum:"0" maximum:"500" doc:"Drafts per page (0 = 50)"`
}

type blockDraftsOutput struct{ Body BlockDraftList }

// BlockDraftInput names one pending draft, and optionally the subject in
// your view its change starts from.
type BlockDraftInput struct {
	ID         string `json:"id" minLength:"1" maxLength:"128" doc:"The draft's id"`
	ServiceKey string `json:"serviceKey,omitempty" maxLength:"1024" doc:"The subject in your view the change starts from, as POST /api/block/publish takes it. A shared dashboard needs it for a service, offering or golden path draft; without it any other kind is published as pacto block publish --pending publishes it, by a person who may update pactos in the installation namespace"`
}

type blockDraftInput struct{ Body BlockDraftInput }

// BlockDraftWithdrawInput names the pending draft to withdraw.
type BlockDraftWithdrawInput struct {
	ID string `json:"id" minLength:"1" maxLength:"128" doc:"The draft's id"`
}

type blockDraftWithdrawInput struct{ Body BlockDraftWithdrawInput }

// BlockDraftClosed is a draft that left the pending list.
type BlockDraftClosed struct {
	ID    string `json:"id"`
	State string `json:"state" enum:"published,withdrawn"`
	Ref   string `json:"ref,omitempty" doc:"For a publish: what was written"`
	Draft bool   `json:"draft,omitempty" doc:"For a publish: true when the dashboard wrote a draft on your behalf that you accept with your own signature"`
}

type blockDraftClosedOutput struct{ Body BlockDraftClosed }

type blockDraftCreateInput struct{ Body BlockChangeInput }

type blockDraftCreatedOutput struct{ Body BlockDraftView }

func draftView(d blockdraft.Draft) BlockDraftView {
	return BlockDraftView{ID: d.ID, Kind: string(d.Kind), Name: d.Name, Author: d.Author, AuthorSource: d.AuthorSource, ActorClass: d.ActorClass,
		IntentDigest: d.IntentDigest, CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt}
}

// registerBlockDrafts registers the pending drafts routes: list and
// withdraw, and publish on a dashboard that writes.
func (s *Server) registerBlockDrafts(api huma.API, st BlockDrafts) {
	huma.Register(api, huma.Operation{
		OperationID: "block-drafts", Method: http.MethodGet, Path: "/api/block/drafts", Tags: []string{"Blocks"},
		Summary:     "List pending agent drafts",
		Description: "Lists the drafts agents planned over /mcp that wait for a person, newest first: each unsigned, named by its author, never applied. A shared dashboard lists only the drafts whose blocks your view of the fleet holds and counts the rest as hidden.",
	}, func(ctx context.Context, in *blockDraftsInput) (*blockDraftsOutput, error) {
		return s.blockDrafts(ctx, st, in)
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-draft-withdraw", Method: http.MethodPost, Path: "/api/block/drafts/withdraw", Tags: []string{"Blocks"},
		Summary:     "Withdraw a pending agent draft",
		Description: "Withdraws a pending draft in your view, so nobody publishes it.",
	}, func(ctx context.Context, in *blockDraftWithdrawInput) (*blockDraftClosedOutput, error) {
		d, err := s.visibleDraft(ctx, st, in.Body.ID)
		if err == nil {
			err = st.Close(ctx, d.ID, blockdraft.StateWithdrawn, s.draftPerson(ctx), "")
		}
		if err != nil {
			return nil, blockError(err)
		}
		return &blockDraftClosedOutput{Body: BlockDraftClosed{ID: d.ID, State: blockdraft.StateWithdrawn}}, nil
	})
	if w := s.opts.BlockWrites; w != nil {
		huma.Register(api, huma.Operation{
			OperationID: "block-draft-create", Method: http.MethodPost, Path: "/api/block/drafts", Tags: []string{"Blocks"},
			Summary:     "Store a draft on any service for its owner",
			Description: "Plans the change for you, as POST /api/block/drafts/plan plans a pending draft, and stores it as a pending draft by you, actor class person, on any service, such as Ask for access adding your service to another's allow list. It writes no block: the owner sees it among the pending drafts and publishes it with a fresh sign-in. A caller nobody identified is refused.",
		}, func(ctx context.Context, in *blockDraftCreateInput) (*blockDraftCreatedOutput, error) {
			return s.createDraft(ctx, st, w, in.Body)
		})
		huma.Register(api, huma.Operation{
			OperationID: "block-draft-plan", Method: http.MethodPost, Path: "/api/block/drafts/plan", Tags: []string{"Blocks"},
			Summary:     "Plan a pending agent draft for you",
			Description: "Plans the change of a pending draft in your view again, as pacto block plan plans it for you, whatever its kind, and writes nothing: the plan you review and, on a shared dashboard, the ticket that starts your signing login (/auth/sign?ticket=<signTicket>&return=<page>) before POST /api/block/drafts/publish.",
		}, func(ctx context.Context, in *blockDraftWithdrawInput) (*blockPlanOutput, error) {
			d, err := s.visibleDraft(ctx, st, in.Body.ID)
			if err != nil {
				return nil, blockError(err)
			}
			p, ticket, err := w.PlanPending(requestFrom(ctx), d.Change)
			out := planView(p, ticket)
			if err != nil {
				return nil, planError(err, &out)
			}
			return &blockPlanOutput{Body: out}, nil
		})
		huma.Register(api, huma.Operation{
			OperationID: "block-draft-publish", Method: http.MethodPost, Path: "/api/block/drafts/publish", Tags: []string{"Blocks"},
			Summary:     "Publish a pending agent draft",
			Description: "Publishes a pending draft in your view through the path pacto block publish --pending takes, bound to the draft's intent digest: the change is planned again and refused when it moved. On a shared dashboard it is signed by your fresh login, started from POST /api/block/drafts/plan; a service, offering or golden path draft is published only from its subject (serviceKey), and any other kind only by a person who may update pactos in the installation namespace. Once written, the draft leaves the pending list.",
		}, func(ctx context.Context, in *blockDraftInput) (*blockDraftClosedOutput, error) {
			return s.publishDraft(ctx, st, w, in.Body)
		})
	}
}

// createDraft plans change in for the signed-in person and stores it as
// their pending draft; a refused plan stores nothing.
func (s *Server) createDraft(ctx context.Context, st BlockDrafts, w BlockWriter, in BlockChangeInput) (*blockDraftCreatedOutput, error) {
	_, c, err := s.blockChange(ctx, in)
	if err != nil {
		return nil, err
	}
	p, _, err := w.PlanPending(requestFrom(ctx), c)
	if err != nil {
		out := planView(p, "")
		return nil, planError(err, &out)
	}
	d, err := st.Put(ctx, blockdraft.Draft{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: p.IntentDigest,
		Author: s.draftPerson(ctx), AuthorSource: s.draftAuthorSource(ctx), ActorClass: blockdraft.ActorPerson})
	if err != nil {
		return nil, blockError(err)
	}
	return &blockDraftCreatedOutput{Body: draftView(d)}, nil
}

// draftAuthorSource is how the dashboard knows the person behind a
// drafts request: a verified token subject, a signed-in person or the
// local user.
func (s *Server) draftAuthorSource(ctx context.Context) string {
	switch a := s.authState(ctx); {
	case a.Method == "token":
		return "token"
	case a.SignedIn:
		return "reviewed"
	}
	return "local"
}

// draftPerson names the person behind a drafts request.
func (s *Server) draftPerson(ctx context.Context) string {
	return cmp.Or(s.authState(ctx).User, "local")
}

// draftVisible reports whether the viewer sees draft d: every draft
// without a view, else one whose blocks their view holds.
func (s *Server) draftVisible(ctx context.Context) (func(blockdraft.Draft) bool, error) {
	if err := s.declareIdentity(ctx); err != nil {
		return nil, err
	}
	scope, err := s.blockScope(ctx)
	if err != nil {
		return nil, err
	}
	return func(d blockdraft.Draft) bool { return scope == nil || blockdraft.Outside(d.Change, scope) == "" }, nil
}

// visibleDraft is the pending draft id, refused as a missing one when the
// viewer's view hides it.
func (s *Server) visibleDraft(ctx context.Context, st BlockDrafts, id string) (blockdraft.Draft, error) {
	visible, err := s.draftVisible(ctx)
	if err != nil {
		return blockdraft.Draft{}, err
	}
	d, err := st.Get(ctx, id)
	if err == nil && !visible(d) {
		err = blockdraft.NotPending(id)
	}
	return d, err
}

func (s *Server) blockDrafts(ctx context.Context, st BlockDrafts, in *blockDraftsInput) (*blockDraftsOutput, error) {
	visible, err := s.draftVisible(ctx)
	if err != nil {
		return nil, err
	}
	digest := fleet.QueryDigest(map[string]any{})
	after := ""
	if in.Cursor != "" {
		if after, err = fleet.CursorSnapshot(in.Cursor); err == nil {
			_, err = fleet.DecodeCursor(in.Cursor, after, digest)
		}
		if err != nil {
			return nil, blockError(err)
		}
	}
	limit, _ := fleet.PageSize(in.PageSize) // the schema bounds it
	asOf := time.Now().UTC()
	all, err := st.List(ctx)
	if err != nil {
		return nil, blockError(err)
	}
	out := BlockDraftList{Drafts: []BlockDraftView{}, AsOf: asOf}
	var seen []blockdraft.Draft
	for _, d := range all {
		if visible(d) {
			seen = append(seen, d)
		} else {
			out.Hidden++
		}
	}
	page, next := blockdraft.Page(seen, after, limit)
	for _, d := range page {
		out.Drafts = append(out.Drafts, draftView(d))
	}
	if next != "" {
		out.NextCursor = fleet.EncodeCursor(next, 0, digest)
	}
	return &blockDraftsOutput{Body: out}, nil
}

// publishDraft publishes the pending draft in names through w, as POST
// /api/block/publish publishes a reviewed change, then closes it as
// published by the person.
func (s *Server) publishDraft(ctx context.Context, st BlockDrafts, w BlockWriter, in BlockDraftInput) (*blockDraftClosedOutput, error) {
	d, err := s.visibleDraft(ctx, st, in.ID)
	if err != nil {
		return nil, blockError(err)
	}
	p := block.Plan{Kind: d.Kind, Name: d.Name, Change: d.Change, IntentDigest: d.IntentDigest}
	var ref block.Ref
	var draft bool
	if in.ServiceKey == "" {
		ref, draft, err = w.PublishPending(requestFrom(ctx), p)
	} else {
		var sw DeclareWorkload
		if sw, err = s.declareWorkload(ctx, in.ServiceKey); err != nil {
			return nil, err
		}
		ref, draft, err = w.Publish(requestFrom(ctx), &sw, p, "")
	}
	if err != nil {
		return nil, blockError(err)
	}
	written := contract.OCIScheme + ref.String()
	if err := st.Close(ctx, d.ID, blockdraft.StatePublished, s.draftPerson(ctx), written); err != nil {
		return nil, blockError(err)
	}
	return &blockDraftClosedOutput{Body: BlockDraftClosed{ID: d.ID, State: blockdraft.StatePublished, Ref: written, Draft: draft}}, nil
}
