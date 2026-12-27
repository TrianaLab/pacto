package dashboard

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// BlockPreviewOffering is the environment offering a preview's environment
// is built from.
type BlockPreviewOffering struct {
	Name          string         `json:"name,omitempty" maxLength:"253" doc:"The environment offering in your view of the fleet, pinned to its newest revision; vcluster (the starter catalog's) when neither name nor ref is set"`
	Ref           string         `json:"ref,omitempty" maxLength:"512" doc:"The offering's OCI reference, in place of name; it takes compatibility"`
	Compatibility string         `json:"compatibility,omitempty" maxLength:"128" doc:"With ref, the semver range of the offering versions the environment accepts"`
	Values        map[string]any `json:"values,omitempty" doc:"The values the environment sets on the offering's parameters, such as {\"class\": \"vcluster-small\"} for the default vcluster, which takes no target"`
}

// BlockPreviewInput is the reviewed changes a preview runs and the
// environment it runs them in.
type BlockPreviewInput struct {
	Changes    []BlockPublishInput   `json:"changes" maxItems:"64" doc:"The reviewed changes, each with its intent digest, as POST /api/block/publish/set takes them: edits of published services and new services (scratch, workload, external or golden path)"`
	Offering   *BlockPreviewOffering `json:"offering,omitempty" doc:"The environment offering the preview's environment is built from; the starter catalog's vcluster when absent"`
	TTLMinutes int                   `json:"ttlMinutes,omitempty" minimum:"15" maximum:"4320" doc:"How long the preview lives, in minutes: 15 to 4320 (72 hours), 240 when absent. At its end the promoter retires the environment"`
	ChangeSet  string                `json:"changeSet,omitempty" maxLength:"64" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]*$" doc:"The change set every preview publish names; a fresh one when absent"`
}

// BlockPreviewDiscardInput is the preview revisions a discard ends.
type BlockPreviewDiscardInput struct {
	Refs        []string `json:"refs,omitempty" maxItems:"64" doc:"The ref of each revision the preview published, oci://repo:version@digest, as its steps answered; with none, the ones that run environment now"`
	Environment string   `json:"environment,omitempty" maxLength:"253" doc:"Without refs, the preview's environment, preview-<id>: the discard ends the revisions the fleet reads running it now, and refuses NotFound when none does"`
	ChangeSet   string   `json:"changeSet,omitempty" maxLength:"64" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]*$" doc:"The change set every discard publish names; a fresh one when absent"`
}

// BlockPreviewExtendInput is the preview revisions an extend moves the end
// of, and the preview's new lifetime from now.
type BlockPreviewExtendInput struct {
	Refs      []string `json:"refs" minItems:"1" maxItems:"64" doc:"The ref of each live revision the preview published, oci://repo:version@digest, as its newest steps answered"`
	Minutes   int      `json:"minutes" minimum:"15" maximum:"4320" doc:"The preview's new lifetime from now, in minutes: 15 to 4320 (72 hours). A later end needs no person; an earlier one is a shortening a person approves before the promoter retires the environment"`
	ChangeSet string   `json:"changeSet,omitempty" maxLength:"64" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]*$" doc:"The change set every extend publish names; a fresh one when absent"`
}

// BlockPreviewExtended is what an extend wrote: the change set, the new end
// and each step.
type BlockPreviewExtended struct {
	ChangeSet string `json:"changeSet" doc:"The change set every block's audit record names"`
	block.Extended
}

type blockPreviewInput struct{ Body BlockPreviewInput }

type blockPreviewExtendInput struct{ Body BlockPreviewExtendInput }

type blockPreviewExtendOutput struct{ Body BlockPreviewExtended }

type blockPreviewOutput struct{ Body block.Preview }

type blockPreviewDiscardInput struct{ Body BlockPreviewDiscardInput }

type blockPreviewStateInput struct {
	Environment string `query:"environment" required:"true" minLength:"1" maxLength:"253" doc:"The preview's environment, preview-<id>, as POST /api/block/preview answered it"`
}

// registerBlockPreviewState registers the read of a preview as it runs.
func (s *Server) registerBlockPreviewState(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "block-preview-state", Method: http.MethodGet, Path: "/api/block/preview/state", Tags: []string{"Blocks"},
		Summary: "Read a preview as it runs",
		Description: "Reads a preview's environment from the fleet: who asked for it, when it ends and the seconds left, whether it is ready, the state of each box " +
			"(each service the preview runs and each offering one consumes: ready, provisioning, failed or unknown, a route with the address its host serves) and " +
			"each connection (ok true or false as the fleet saw it, null when it cannot tell). A state the fleet cannot read is unknown. Follow GET /api/live/stream.",
	}, fleetGet(s, func(_ context.Context, q *fleet.Query, in *blockPreviewStateInput) (fleet.PreviewState, error) {
		st, err := q.PreviewState(in.Environment, s.now())
		if err != nil { // the NotFound refusal and its words, as the CLI and MCP answer it (R15-fields)
			return fleet.PreviewState{}, fleetRefusal(err)
		}
		return *st, nil
	}))
}

// registerBlockPreview registers the preview routes: a preview and its
// discard publish through w, as every publish does.
func (s *Server) registerBlockPreview(api huma.API, w BlockWriter) {
	huma.Register(api, huma.Operation{
		OperationID: "block-preview", Method: http.MethodPost, Path: "/api/block/preview", Tags: []string{"Blocks"},
		Summary: "Preview reviewed service changes in an environment of their own",
		Description: "Runs reviewed edits of published services and new services in a temporary environment built from an environment offering before they publish: each change is planned again with the environment added and published, through the same path POST /api/block/publish takes, as a prerelease <version>-preview.<id>. " +
			"The promoter provisions the environment from that declaration and retires it at expires. A reviewed change whose plan moved since is refused with PlanStale. The reviewed plans stay as they were: POST /api/block/publish/set publishes them unchanged afterwards. Read the environment as fleet entity environment/<environment> and follow GET /api/live/stream.",
	}, func(ctx context.Context, in *blockPreviewInput) (*blockPreviewOutput, error) {
		return s.preview(ctx, w, in.Body)
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-preview-discard", Method: http.MethodPost, Path: "/api/block/preview/discard", Tags: []string{"Blocks"},
		Summary:     "Discard a preview",
		Description: "Publishes each preview revision again without the preview's environment, right after it, so nothing declares the environment and the promoter retires it. A person approves that retire, as every environment delete before its expires.",
	}, func(ctx context.Context, in *blockPreviewDiscardInput) (*blockPublishSetOutput, error) {
		return s.discardPreview(ctx, w, in.Body)
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-preview-extend", Method: http.MethodPost, Path: "/api/block/preview/extend", Tags: []string{"Blocks"},
		Summary: "Extend a preview",
		Description: "Publishes each preview revision again with the environment's expires moved to minutes from now, as the preview's next revision <version>-preview.<id>.<n>, which supersedes it. " +
			"The environment stays and the promoter retires it at the new expires. Extend or discard the refs the new steps answer next.",
	}, func(ctx context.Context, in *blockPreviewExtendInput) (*blockPreviewExtendOutput, error) {
		return s.extendPreview(ctx, w, in.Body)
	})
}

// preview checks every reviewed change of in still plans to its intent
// digest, then runs them in a preview (block.RunPreview) through w.
func (s *Server) preview(ctx context.Context, w BlockWriter, in BlockPreviewInput) (*blockPreviewOutput, error) {
	intents := make([]string, len(in.Changes))
	for i, c := range in.Changes {
		intents[i] = c.IntentDigest
	}
	set := cmp.Or(in.ChangeSet, block.PreviewChangeSet(intents, s.now())) // a replayed start names the same preview
	subjects, reviewed, err := s.decodeSet(ctx, in.Changes, set)
	if err != nil {
		return nil, err
	}
	if err := block.CheckPreviewable(reviewed); err != nil {
		return nil, blockError(err)
	}
	o, err := s.previewOffering(ctx, in.Offering)
	if err != nil {
		return nil, err
	}
	r := requestFrom(ctx)
	for i, p := range reviewed {
		fresh, _, err := w.Plan(r, subjects[i], p.Change)
		if err == nil && fresh.IntentDigest != p.IntentDigest {
			err = refusal.New(refusal.PlanStale, "changes["+strconv.Itoa(i)+"].intentDigest", "the change planned again differs from the plan you reviewed: plan it again")
		}
		if err != nil {
			return nil, blockError(err)
		}
	}
	pv, err := block.RunPreview(reviewed, o, time.Duration(in.TTLMinutes)*time.Minute, set, s.now(),
		func(i int, c block.Change) (block.Plan, error) {
			p, _, err := w.Plan(r, subjects[i], c)
			p.Kind, p.Change = c.Kind, c // Publish plans c again, bound to p's intent digest
			return p, err
		},
		func(i int, p block.Plan) (block.Ref, error) {
			ref, _, err := publishChecked(r, w, subjects[i], p, set)
			return ref, err
		})
	if err != nil {
		return nil, blockError(err)
	}
	return &blockPreviewOutput{Body: pv.AsAnswered()}, nil
}

// previewOffering is the offering in names: its ref as given, else the one
// named (vcluster when none) in the viewer's view of the fleet.
func (s *Server) previewOffering(ctx context.Context, in *BlockPreviewOffering) (contract.EnvironmentOffering, error) {
	if in == nil {
		in = &BlockPreviewOffering{}
	}
	o := contract.EnvironmentOffering{Ref: in.Ref, Compatibility: in.Compatibility}
	if in.Ref == "" {
		q, err := s.fleetQuery(ctx)
		if err != nil {
			return o, err
		}
		if o, err = q.PreviewOffering(in.Name); err != nil {
			return o, blockError(err)
		}
	}
	o.Values = in.Values
	return o, nil
}

// discardPreview ends the previews of in.Refs (block.DiscardPreview)
// through w.
func (s *Server) discardPreview(ctx context.Context, w BlockWriter, in BlockPreviewDiscardInput) (*blockPublishSetOutput, error) {
	if err := s.declareIdentity(ctx); err != nil {
		return nil, err
	}
	refs, err := s.previewRefs(ctx, in.Refs, in.Environment)
	if err != nil {
		return nil, err
	}
	set := cmp.Or(in.ChangeSet, block.NewChangeSet())
	plan, publish := previewWriter(requestFrom(ctx), w, set)
	steps, err := block.DiscardPreview(refs, plan, publish)
	if err != nil {
		return nil, blockError(err)
	}
	return &blockPublishSetOutput{Body: BlockPublishedSet{ChangeSet: set, Steps: steps}}, nil
}

// previewRefs is refs, else the revisions the fleet reads running env now
// (R15-fields): the server, never the page, says that none runs it.
func (s *Server) previewRefs(ctx context.Context, refs []string, env string) ([]string, error) {
	if len(refs) > 0 {
		return refs, nil
	}
	if env == "" {
		return nil, RefuseAt(http.StatusUnprocessableEntity, refusal.ArgumentInvalid, "refs", "name the preview's refs or its environment")
	}
	q, err := s.fleetQueryIf(ctx)
	if err != nil {
		return nil, err
	}
	st := &fleet.PreviewState{} // a dashboard that reads no fleet reads no revision running env
	if q != nil {
		st, err = q.PreviewState(env, s.now())
	}
	if err == nil && len(st.Refs) == 0 {
		err = refusal.New(refusal.NotFound, "environment", "Pacto reads no revision that runs "+env+" now: it has ended or was discarded")
	}
	if err != nil {
		return nil, fleetRefusal(err)
	}
	return st.Refs, nil
}

// extendPreview moves the end of the previews of in.Refs
// (block.ExtendPreview) through w.
func (s *Server) extendPreview(ctx context.Context, w BlockWriter, in BlockPreviewExtendInput) (*blockPreviewExtendOutput, error) {
	if err := s.declareIdentity(ctx); err != nil {
		return nil, err
	}
	set := cmp.Or(in.ChangeSet, block.NewChangeSet())
	plan, publish := previewWriter(requestFrom(ctx), w, set)
	x, err := block.ExtendPreview(in.Refs, time.Duration(in.Minutes)*time.Minute, s.now(), plan, publish)
	if err != nil {
		return nil, blockError(err)
	}
	return &blockPreviewExtendOutput{Body: BlockPreviewExtended{ChangeSet: set, Extended: x}}, nil
}

// previewWriter plans and publishes a preview revision's discard or extend
// through w under change set set, as request r.
func previewWriter(r *http.Request, w BlockWriter, set string) (func(block.Change) (block.Plan, error), func(int, block.Plan) (block.Ref, error)) {
	return func(c block.Change) (block.Plan, error) {
			p, _, err := w.Plan(r, nil, c)
			p.Kind, p.Change = c.Kind, c
			return p, err
		}, func(_ int, p block.Plan) (block.Ref, error) {
			ref, _, err := publishChecked(r, w, nil, p, set)
			return ref, err
		}
}
