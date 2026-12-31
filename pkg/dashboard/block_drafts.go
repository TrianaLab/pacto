package dashboard

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// BlockDrafts is the pending agent drafts the dashboard's /mcp stores
// (pkg/blockdraft/registry).
type BlockDrafts interface {
	List(ctx context.Context) ([]blockdraft.Draft, error)
	Get(ctx context.Context, id string) (blockdraft.Draft, error)
	Close(ctx context.Context, id, state, by, ref string) error
}

// BlockAsker is a drafts store that also keeps a person's ask: a change they
// may not publish themselves, pending for a person who may
// (pkg/blockdraft/registry's Put, the one pacto_block_plan stores an agent's
// draft with).
type BlockAsker interface {
	Put(ctx context.Context, d blockdraft.Draft) (blockdraft.Draft, error)
}

type blockAskOutput struct{ Body BlockDraftView }

// BlockDraftReplacer is a drafts store that replaces a pending draft in
// place, keeping its id (cold test 14 B2): a person's next change joins
// their open draft, and the draft stays one stored object whose id is
// created once.
type BlockDraftReplacer interface {
	Replace(ctx context.Context, id string, d blockdraft.Draft) (blockdraft.Draft, error)
}

// BlockPermissions is a block writer that says who may publish a change:
// the one permission check (cold test 12 B8) a draft's publish enforces and
// its listing reads, so the page disables what the server refuses.
type BlockPermissions interface {
	// MayPublish refuses, NotAllowed with why in words, a person who may not
	// publish change c; nil when they may.
	MayPublish(r *http.Request, c block.Change) error
}

// mayPublish is the one permission check of every publish (cold test 12 B8):
// a draft's, the plain publish of a service, an offering or any other kind,
// a set and a preview all ask it before they write.
func mayPublish(r *http.Request, w any, c block.Change) error {
	if p, ok := w.(BlockPermissions); ok {
		return p.MayPublish(r, c)
	}
	return nil
}

// notPublishable is the permission check's answer in words, "" when the
// caller may publish: what a draft's listing and a plan both say.
func notPublishable(err error) string {
	if r, ok := refusal.As(err); ok {
		return r.Message
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// publishChecked publishes p through w once the permission check lets the
// caller: the one publish path the routes take.
func publishChecked(r *http.Request, w BlockWriter, subject *DeclareWorkload, p block.Plan, set string) (block.Ref, bool, error) {
	if err := mayPublish(r, w, p.Change); err != nil {
		return block.Ref{}, false, err
	}
	return w.Publish(r, subject, p, set)
}

// BlockDraftView is one pending agent draft.
type BlockDraftView struct {
	ID             string         `json:"id" doc:"The draft's id"`
	Kind           string         `json:"kind" doc:"The kind of object the draft makes: service for a new service started from a golden path (the kernel plans it as kind golden-path, start golden_path)"`
	Origin         string         `json:"origin,omitempty" doc:"For a new service started from a golden path: the golden path's name"`
	Name           string         `json:"name,omitempty" doc:"The block's name"`
	Author         string         `json:"author" doc:"Who planned the draft, as the server knew them"`
	AuthorSource   string         `json:"authorSource" enum:"reviewed,token,local" doc:"How the server knew the author: reviewed by the apiserver, a verified token subject or the local user"`
	ActorClass     string         `json:"actorClass" doc:"agent for an agent's draft, person for a person's ask (POST /api/block/drafts/ask); unsigned and never applied either way"`
	OnBehalfOf     string         `json:"onBehalfOf,omitempty" doc:"For an agent's draft: the person the agent wrote it for, as it named them (asserted, never verified). Every list names the draft under them, never under the agent alone"`
	IntentDigest   string         `json:"intentDigest" doc:"The plan's intent digest: publishing plans the change again and refuses one that moved"`
	BaseDigest     string         `json:"baseDigest,omitempty" doc:"The head of the block's repository the draft was planned on, absent for a new block: its review diffs against this revision, and a draft whose block moved since is refused as stale"`
	Fields         []string       `json:"fields,omitempty" doc:"The fields the draft changes, by dotted path, sorted: what its title says it changes"`
	Set            map[string]any `json:"set,omitempty" doc:"The values the draft sets, by dotted path: what a page reopening the change starts from, so its dialog shows the pending values"`
	NotPublishable string         `json:"notPublishable,omitempty" doc:"Why you may not publish this draft, in words: you planned it yourself, or you may not publish this block. Absent when you may, or when this dashboard publishes nothing"`
	Owner          string         `json:"owner,omitempty" doc:"The team that owns the object the draft changes: the owner the change names, else the published service's team, else platform for every platform kind. Absent for a service Pacto reads no owner of. Every Review and publish and Withdraw asks the one permission check of this owner"`
	Joined         string         `json:"joined,omitempty" doc:"On an ask: the id of your open draft on the same block this change joined, which now holds both changes (the same id on a store that replaces a draft in place; else that draft is closed and this one holds both)"`
	CreatedAt      time.Time      `json:"createdAt"`
	ExpiresAt      time.Time      `json:"expiresAt" doc:"After it the draft is no longer pending"`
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

func draftView(d blockdraft.Draft) BlockDraftView {
	c := d.Change
	c.Kind = d.Kind
	kind, origin := objectOf(c)
	return BlockDraftView{ID: d.ID, Kind: string(kind), Origin: origin, Name: d.Name, Author: d.Author, AuthorSource: d.AuthorSource, ActorClass: d.ActorClass, OnBehalfOf: blockdraft.For(d),
		IntentDigest: d.IntentDigest, BaseDigest: d.BaseDigest, Fields: changedFields(d.Change), Set: setOf(d.Change), CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt,
		Owner: draftOwner(c, kind)}
}

// draftOwner is the team that reviews and publishes change c of kind: for a
// service (a new one from a golden path included) the owner the change names,
// a published service's read from the fleet first (draftOwnerOf), "" until
// then; for every platform kind team platform, whatever team the change names
// as the block's own owner (an offering team storage runs is still published
// by the platform, cold test 12 B8), so the owner a Review and publish asks
// the permission of is the team the publish check lets publish it.
//
// A service change that offers the service to teams (its template: a golden
// path new services start from) is a platform object too, whoever owns the
// service: Combine's Review asks team platform to publish it, so its next
// step is that team's Review, never "done" beside a Publish the reader may
// not press.
func draftOwner(c block.Change, kind block.Kind) string {
	if kind != block.KindService || offersToTeams(c) {
		return "platform"
	}
	return contract.TeamName(c.Owner)
}

// offersToTeams is whether service change c sets its template: offered to
// teams as a golden path.
func offersToTeams(c block.Change) bool {
	if c.Edit == nil {
		return false
	}
	_, ok := c.Edit.Set["template"]
	return ok
}

// draftOwnerOf is draftOwner with a published service's declared owner
// (owners, serviceOwners) first, so the owner a caller names never reroutes
// an edit of a service to another team's Review.
func draftOwnerOf(c block.Change, owners map[string]string) string {
	kind, _ := objectOf(c)
	if o := owners[c.Name]; kind == block.KindService && o != "" && !offersToTeams(c) {
		return contract.TeamName(o)
	}
	return draftOwner(c, kind)
}

// mayDraft refuses the caller verb on draft change c by the one rule
// (facts.MayOf), on the owner read from the fleet (draftOwnerOf): an ask
// (verb edit) from anyone but a view-only person, who may only ask for
// access; a withdraw (verb remove) from the draft's author, a caller who
// may change what the owner owns or, on a block whose owner Pacto does not
// read, any person who is not view-only.
func (s *Server) mayDraft(ctx context.Context, c block.Change, verb, author string) error {
	if author != "" && author == s.draftPerson(ctx) {
		return nil
	}
	owner := draftOwnerOf(c, s.serviceOwners(ctx))
	if caller := s.factCaller(ctx); caller != nil {
		may := facts.MayOf(*caller, owner, verb)
		switch {
		case may.Allowed, verb == "edit" && may.Ask != "access-request", may.Why == "noowner" && !caller.Agent:
			return nil
		}
	}
	return refusal.New(refusal.NotAllowed, "draft", "you may not "+verb+" a draft of "+string(c.Kind)+" "+c.Name+": "+cmp.Or(owner, "its owner")+" reviews it")
}

// kindOwners is draftOwner's answer for a change of each registered block
// kind that names no owner of its own: the one owner-by-kind rule, served on
// the session so the dashboard keeps no kind list of its own.
var kindOwners = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, k := range block.Kinds() {
		out[string(k.Kind)] = draftOwner(block.Change{}, k.Kind)
	}
	return out
})

// setOf is the values change c sets by dotted path, nil when it sets none.
func setOf(c block.Change) map[string]any {
	if c.Edit == nil || len(c.Edit.Set) == 0 {
		return nil
	}
	return c.Edit.Set
}

// changedFields are the dotted paths change c sets or resets, sorted, then
// the values and per-environment values it fills.
func changedFields(c block.Change) []string {
	e := c.Edit
	if e == nil {
		return nil
	}
	out := slices.Concat(slices.Collect(maps.Keys(e.Set)), e.Reset)
	for k := range e.Values {
		out = append(out, "values."+k)
	}
	for env, vs := range e.Environments {
		for k := range vs {
			out = append(out, "environments."+env+"."+k)
		}
	}
	for _, a := range e.Accept {
		out = append(out, a.Field)
	}
	slices.Sort(out)
	return slices.Compact(out)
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
			c := d.Change
			c.Kind = d.Kind
			err = s.mayDraft(ctx, c, "remove", d.Author)
		}
		if err == nil {
			err = st.Close(ctx, d.ID, blockdraft.StateWithdrawn, s.draftPerson(ctx), "")
		}
		if err != nil {
			return nil, blockError(err)
		}
		return &blockDraftClosedOutput{Body: BlockDraftClosed{ID: d.ID, State: blockdraft.StateWithdrawn}}, nil
	})
	if a, ok := st.(BlockAsker); ok && s.opts.Blocks != nil {
		huma.Register(api, huma.Operation{
			OperationID: "block-draft-ask", Method: http.MethodPost, Path: "/api/block/drafts/ask", Tags: []string{"Blocks"},
			Summary:     "Ask for a change you may not publish",
			Description: "Plans one change of a building block, as POST /api/block/plan takes it, and keeps it as a pending draft named by you: it waits in the Review group of a person who may publish it, as an agent's draft planned with pacto_block_plan does. It writes nothing else. A change your view of the fleet does not hold is refused.",
		}, func(ctx context.Context, in *blockPlanInput) (*blockAskOutput, error) {
			return s.askDraft(ctx, st, a, in.Body)
		})
		huma.Register(api, huma.Operation{
			OperationID: "block-draft-ask-plan", Method: http.MethodPost, Path: "/api/block/drafts/ask/plan", Tags: []string{"Blocks"},
			Summary:     "Plan a change as your ask would store it",
			Description: "Plans one change of a building block exactly as POST /api/block/drafts/ask would store it, and writes nothing: on top of your open draft on the same block when you hold one (joins names it), so the plan holds every change the draft will hold. base and baseFiles are the published revision it changes, what its review diffs against field by field.",
		}, func(ctx context.Context, in *blockPlanInput) (*blockPlanOutput, error) {
			c, p, open, err := s.askPlan(ctx, st, in.Body)
			if err != nil {
				return nil, err
			}
			out := planView(p, "")
			out.After = s.askPlanAfter(ctx, c)
			if open != nil {
				v := draftView(*open)
				out.Joins = &v
			}
			if err := s.draftBase(ctx, blockdraft.Draft{Kind: p.Kind, Change: c, BaseDigest: p.BaseDigest}, p, &out); err != nil {
				return nil, planError(err, &out)
			}
			return &blockPlanOutput{Body: out}, nil
		})
	}
	if w := s.opts.BlockWrites; w != nil {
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
			out.After = s.blockPlanAfter(ctx, d.Change, s.mayPublishDraft(ctx, d))
			if err == nil {
				err = s.draftBase(ctx, d, p, &out)
			}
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

// askDraft plans the change in, refused as a missing one when the viewer's
// view hides it, and stores it as a pending draft named by the caller. The
// one draft rule (cold test 12 B4): a person holds at most one open draft
// per block, and a new change is planned on top of it and replaces it,
// holding both. A change that cannot join it, or a draft whose block moved
// since it was planned, is refused: add to it or withdraw it.
func (s *Server) askDraft(ctx context.Context, list BlockDrafts, st BlockAsker, in BlockChangeInput) (*blockAskOutput, error) {
	c, p, open, err := s.askPlan(ctx, list, in)
	if err != nil {
		return nil, err
	}
	src, class := s.draftAuthor(ctx)
	d := blockdraft.Draft{Kind: p.Kind, Name: p.Name, Change: c, IntentDigest: p.IntentDigest, BaseDigest: p.BaseDigest, Author: s.draftPerson(ctx), AuthorSource: src, ActorClass: class}
	if r, ok := st.(BlockDraftReplacer); ok && open != nil {
		if d, err = r.Replace(ctx, open.ID, d); err != nil {
			return nil, blockError(err)
		}
		out := draftView(d)
		out.Joined = open.ID
		return &blockAskOutput{Body: out}, nil
	}
	if d, err = st.Put(ctx, d); err != nil {
		return nil, blockError(err)
	}
	out := draftView(d)
	if open != nil {
		if err := list.Close(ctx, open.ID, blockdraft.StateWithdrawn, d.Author, "joined into "+d.ID); err != nil {
			return nil, blockError(err)
		}
		out.Joined = open.ID
	}
	return &blockAskOutput{Body: out}, nil
}

// askPlan is change in planned as an ask stores it, the one rule the ask
// and its preview share (cold test 14 B1): on top of the caller's open
// draft on the same block (open, nil when they hold none), so what the
// preview shows is what the draft will hold. It answers the joined change
// and its plan, or the route's error.
func (s *Server) askPlan(ctx context.Context, list BlockDrafts, in BlockChangeInput) (block.Change, block.Plan, *blockdraft.Draft, error) {
	_, c, err := s.blockChange(ctx, in)
	if err != nil {
		return c, block.Plan{}, nil, err
	}
	c.Registry = cmp.Or(c.Registry, s.opts.BlockRegistry) // planned where the review plans it, so the draft records its base
	visible, err := s.draftVisible(ctx)
	if err != nil {
		return c, block.Plan{}, nil, err
	}
	if !visible(blockdraft.Draft{Change: c}) {
		return c, block.Plan{}, nil, blockError(refusal.New(refusal.NotAllowed, "name", "your view of the fleet does not hold "+string(c.Kind)+" "+c.Name))
	}
	if err := s.mayDraft(ctx, c, "edit", ""); err != nil {
		return c, block.Plan{}, nil, blockError(err)
	}
	all, err := list.List(ctx)
	if err != nil {
		return c, block.Plan{}, nil, blockError(err)
	}
	open := blockdraft.Open(all, s.draftPerson(ctx), c.Kind, c.Name)
	if open != nil {
		joined, ok := blockdraft.Join(open.Change, c)
		if !ok {
			return c, block.Plan{}, open, blockError(draftConflict("this change cannot join it"))
		}
		c = joined
	}
	p, err := s.opts.Blocks.PlanChange(ctx, c)
	if err != nil {
		out := planView(p, "")
		return c, p, open, planError(err, &out)
	}
	if open != nil && open.BaseDigest != p.BaseDigest {
		return c, p, open, blockError(draftConflict("the " + string(c.Kind) + " was published again since it was planned"))
	}
	return c, p, open, nil
}

// draftAuthor is how the caller of a draft ask is known (local when no one
// signed in) and whether they are a person or an agent.
func (s *Server) draftAuthor(ctx context.Context) (src, class string) {
	st0 := s.authState(ctx)
	src, class = "reviewed", "person"
	if st0.User == "" {
		src = "local"
	}
	if s.agentCaller(ctx, st0) {
		class = "agent"
	}
	return src, class
}

// draftBase sets out's base, the declarations the review of draft d diffs
// against (cold test 12 B5): the revision d was planned on, which plan p of
// it read again. A draft whose block was published again since is stale,
// and an edit of a published block whose base cannot be read is refused
// rather than compared with an empty document.
func (s *Server) draftBase(ctx context.Context, d blockdraft.Draft, p block.Plan, out *BlockPlan) error {
	if d.BaseDigest != "" && p.BaseDigest != d.BaseDigest {
		return refusal.New(refusal.PlanStale, "draft", "the "+string(d.Kind)+" was published again since this draft was planned, so it would undo that publish: withdraw it and plan the change again")
	}
	return s.planBase(ctx, d.Change, p, out)
}

// planBase sets out's base and its field changes against it (cold test 15
// B2): the revision plan p of change c read as its head, the one source the
// plan itself was made on, so a plain plan, an ask's preview and a draft's
// review show one diff. A change that starts a block has no base, so every
// field its declarations set is new, and so is one planned on no published
// revision; one that removes a block, or changes an
// installation's own document, says what it changes otherwise (changed).
func (s *Server) planBase(ctx context.Context, c block.Change, p block.Plan, out *BlockPlan) error {
	if c.Action != "" && c.Action != block.ActionEdit && c.Action != block.ActionCreate {
		return nil
	}
	// audit r3 W02 (RC46): a whole document (the platform map, a gate, settings) diffs against its
	// published document too, so a draft that adds an environment or a gate never reads "changes nothing"
	if slices.Contains(block.WholeDocumentKinds, p.Kind) {
		out.Base = s.wholeBase(ctx, p.Kind, cmp.Or(p.Name, c.Name))
		out.Changes = block.FieldChanges(string(p.Kind), []byte(out.Base), []byte(out.Declarations))
		return nil
	}
	// a new block, started or planned on no published revision (audit r2 V05, RC47: a plan with no
	// published base is a create): every field its declarations set is new
	if c.Start != nil || p.BaseDigest == "" {
		out.Changes = block.FieldChanges("declarations", nil, []byte(out.Declarations))
		return nil
	}
	b, err := s.opts.Blocks.Base(ctx, p)
	if err != nil {
		return refusal.New(refusal.NotPublished, "draft", "Pacto cannot read the published revision this change edits, so it cannot show what it changes: "+err.Error())
	}
	out.Base = block.RedactSecrets(string(b.Declarations()))
	out.Changes = block.FieldChanges("declarations", []byte(out.Base), []byte(out.Declarations))
	for _, path := range slices.Sorted(maps.Keys(out.Files)) {
		if out.BaseFiles == nil {
			out.BaseFiles = map[string]string{}
		}
		out.BaseFiles[path] = block.RedactSecrets(string(b.Files[path]))
		for _, f := range block.FieldChanges(path, []byte(out.BaseFiles[path]), []byte(out.Files[path])) {
			if !slices.ContainsFunc(out.Changes, func(x block.FieldChange) bool { return x.Key == f.Key }) {
				out.Changes = append(out.Changes, f) // the declarations' own file says each field once
			}
		}
	}
	return nil
}

// wholeBase is the published document of whole-document kind k named name,
// redacted, "" when none is published (every field the draft sets is new).
// ponytail: one page of the kind (the kernel's most), newest first; a
// document past it diffs as new.
func (s *Server) wholeBase(ctx context.Context, k block.Kind, name string) string {
	if s.opts.Blocks == nil {
		return ""
	}
	l, err := s.opts.Blocks.List(ctx, block.ListQuery{Kind: k, State: block.StateBuilt, Limit: 100})
	if err != nil {
		return ""
	}
	for _, b := range l.Blocks {
		if b.Name == name {
			return block.RedactSecrets(string(b.Declarations()))
		}
	}
	return ""
}

// mayPublishDraft refuses a person who may not publish draft d, the one
// check its listing and its publish read: its own author, who asked because
// someone else decides (two people, cold test 12 B8), or a person the writer
// says may not publish its block.
func (s *Server) mayPublishDraft(ctx context.Context, d blockdraft.Draft) error {
	if who := s.draftPerson(ctx); d.ActorClass == "person" && who == d.Author {
		return refusal.New(refusal.NotAllowed, "draft", "you planned this draft yourself: a person who may publish "+string(d.Kind)+" "+d.Name+" reviews and publishes it")
	}
	return mayPublish(requestFrom(ctx), s.opts.BlockWrites, d.Change)
}

// draftConflict is the refusal of a change that may not join the person's
// open draft on the same block, and why: named by what it is, never by its
// id, which people never see (cold test 14 B2).
func draftConflict(why string) error {
	return refusal.New(refusal.PlanStale, "draft", "conflicts with your open draft on it: "+why+". Add to it or withdraw it")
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
	asOf := s.now().UTC()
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
	var owners map[string]string
	for _, d := range page {
		v := draftView(d)
		if v.Kind == string(block.KindService) {
			if owners == nil {
				owners = s.serviceOwners(ctx)
			}
			c := d.Change
			c.Kind = d.Kind
			v.Owner = draftOwnerOf(c, owners)
		}
		if s.opts.BlockWrites != nil {
			v.NotPublishable = notPublishable(s.mayPublishDraft(ctx, d))
		}
		out.Drafts = append(out.Drafts, v)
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
	if err == nil {
		err = s.mayPublishDraft(ctx, d)
	}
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
		ref, draft, err = publishChecked(requestFrom(ctx), w, &sw, p, "")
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
