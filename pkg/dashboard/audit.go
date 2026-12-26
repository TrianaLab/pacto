package dashboard

import (
	"bytes"
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func (s *Server) registerAuditOperations(api huma.API) {
	if s.opts.Audit == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-audit",
		Method:      http.MethodGet,
		Path:        "/api/audit",
		Summary:     "The Audit log",
		Description: "Every artifact and referrer Pacto stored across the connected registries, newest first, as the registry index holds " +
			"them: filtered by sets of values per field, cursor-paged, with the facets, the daily volume and each registry's completeness. " +
			"An unreachable registry is unknown, never empty. Events naming a service outside the caller's view are counted in hidden and never named.",
		Tags:   []string{"Audit"},
		Errors: []int{http.StatusUnprocessableEntity},
	}, s.getAudit)
	huma.Register(api, huma.Operation{
		OperationID: "export-audit",
		Method:      http.MethodGet,
		Path:        "/api/audit/export",
		Summary:     "Export the Audit log",
		Description: "Exactly the events the filters select, every page, as NDJSON or CSV; each row carries its digest and signature verdict " +
			"so pacto fleet audit verify re-checks it against the registries. More than 100000 events is refused: narrow the filters.",
		Tags:   []string{"Audit"},
		Errors: []int{http.StatusUnprocessableEntity},
	}, s.exportAudit)
	if s.opts.AuditCheck != nil {
		huma.Register(api, huma.Operation{
			OperationID: "verify-audit-event",
			Method:      http.MethodPost,
			Path:        "/api/audit/verify",
			Summary:     "Verify an Audit log event again",
			Description: "Re-reads one event from its registry: whether the manifest is still there and its signature verdict now. Reads only.",
			Tags:        []string{"Audit"},
		}, s.verifyAudit)
	}
}

// AuditFilterParams are the Audit log filters, shared by the page and the
// export (exported so huma reads the embedded fields).
type AuditFilterParams struct {
	Registry    []string `query:"registry" doc:"Registry hosts, comma-separated; empty is every registry"`
	Repository  []string `query:"repository" doc:"Repositories inside the registries, comma-separated"`
	Kind        []string `query:"kind" doc:"Artifact types, comma-separated"`
	Action      []string `query:"action" doc:"Actions (io.pacto.action), comma-separated"`
	Actor       []string `query:"actor" doc:"Actors (io.pacto.actor), comma-separated"`
	Object      []string `query:"object" doc:"Services or blocks (io.pacto.object), comma-separated"`
	Verdict     []string `query:"verdict" doc:"Signature verdicts, comma-separated: verified, unsigned, invalid, untrusted, unknown or dangling for referrers whose subject is gone"`
	Environment []string `query:"environment" doc:"Environments (io.pacto.environment), comma-separated: the events about them, such as a Stage decision into one"`
	Since       string   `query:"since" doc:"RFC 3339 time, inclusive"`
	Until       string   `query:"until" doc:"RFC 3339 time, exclusive"`
	Match       string   `query:"match" doc:"Text the events contain in their digest, name@version, environment, actor, action or object"`
	Scope       string   `query:"scope" enum:"me,teams,fleet" doc:"Narrows the events to the services of the person looking (me), of their teams (teams) or keeps the whole fleet (fleet), as every scoped page reads Showing; a scope that cannot be resolved keeps the whole fleet"`
	Teams       string   `query:"teams" doc:"With scope=teams: comma-separated canonical owner keys the reader chose; never reported as membership"`
}

type auditInput struct {
	AuditFilterParams
	Limit  int    `query:"limit" minimum:"1" maximum:"1000" default:"50" doc:"Events per page"`
	Cursor string `query:"cursor" doc:"The next cursor of the previous page"`
}

type auditOutput struct {
	Body auditlog.Page
}

type auditExportInput struct {
	AuditFilterParams
	Format string `query:"format" enum:"ndjson,csv" default:"ndjson" doc:"Export format"`
}

type auditExportOutput struct {
	ContentType string `header:"Content-Type"`
	Count       int    `header:"X-Pacto-Rows" doc:"Rows in the export"`
	Body        []byte
}

type auditVerifyInput struct {
	Body struct {
		Registry   string `json:"registry" minLength:"1"`
		Repository string `json:"repository" minLength:"1"`
		Digest     string `json:"digest" minLength:"1"`
		Verdict    string `json:"verdict" doc:"The verdict the page shows, compared with the one read now"`
	}
}

type auditVerifyOutput struct {
	Body struct {
		Present bool   `json:"present" doc:"The manifest is still in its repository"`
		Verdict string `json:"verdict" enum:"verified,unsigned,invalid,untrusted,unknown" doc:"The signature verdict now"`
		Held    bool   `json:"held" doc:"The event still holds: present with the same verdict"`
		Why     string `json:"why,omitempty" doc:"Why it does not hold, in words"`
		AsOf    string `json:"asOf" doc:"When it was read"`
	}
}

func (in AuditFilterParams) filter() (auditlog.Filter, error) {
	f := auditlog.Filter{Registries: in.Registry, Repositories: in.Repository, Kinds: in.Kind, Actions: in.Action, Actors: in.Actor,
		Objects: in.Object, Verdicts: in.Verdict, Environments: in.Environment, Match: in.Match}
	var err error
	if in.Since != "" {
		if f.Since, err = time.Parse(time.RFC3339, in.Since); err != nil {
			return f, huma.Error422UnprocessableEntity("since is not an RFC 3339 time")
		}
	}
	if in.Until != "" {
		if f.Until, err = time.Parse(time.RFC3339, in.Until); err != nil {
			return f, huma.Error422UnprocessableEntity("until is not an RFC 3339 time")
		}
	}
	return f, nil
}

// auditVisible says which objects the caller may see events of: nil for a
// caller who sees the whole fleet, otherwise the services in their view, and
// the platform's own objects (a name the fleet does not know: a block,
// settings, a catalog, a source) only when their view hides no service.
// Everything else is counted in hidden.
// ponytail: a view that hides nothing stands in for the right to read platform
// settings; switch to that right's own access review once settings carry one.
func (s *Server) auditVisible(ctx context.Context) (func(string) bool, error) {
	if s.opts.Fleet == nil || (s.opts.View == nil && s.authSummary(ctx).Mode != "open") {
		return nil, nil
	}
	full, view, err := s.fleetQueries(ctx)
	if err != nil {
		return nil, err
	}
	known, seen := serviceNames(full), serviceNames(view)
	platform := len(seen) >= len(known)
	return func(o string) bool {
		if !known[o] {
			return platform
		}
		return seen[o]
	}, nil
}

func serviceNames(q *fleet.Query) map[string]bool {
	out := map[string]bool{}
	for _, sv := range q.SnapshotForSerialization().Services {
		out[sv.Name] = true
	}
	return out
}

// auditScope narrows f to the services the Showing filter's scope holds
// (unified audit round 1, U37: the Audit log reads the one scope every page
// reads): with no scope, no fleet or a scope that cannot be resolved, f is
// left as it is. R9-01 (RC12, fact audit.events): a scope keeps the events of
// its services only, the very set a team's or domain's Audit section counts
// (auditScopeWithin), so the Audit log under "payments" and the payments page
// say one number. The platform's own objects (gates, placements, settings,
// sources) belong to no team: the whole-fleet log (no scope) holds them.
func (s *Server) auditScope(ctx context.Context, in AuditFilterParams, f *auditlog.Filter) error {
	if in.Scope == "" || s.opts.Fleet == nil {
		return nil
	}
	_, view, err := s.fleetQueries(ctx)
	if err != nil {
		return err
	}
	aud, _, _, err := s.scopeOf(ctx, view, in.Scope, in.Teams)
	if err != nil || aud == nil {
		return err
	}
	f.Within = auditScopeWithin(view, view.AudienceHas(aud))
	return nil
}

// auditScopeWithin is the one rule for which events a scope holds: those
// whose object is a service keep keeps. A golden path's template is no
// service of the team (the team page leaves it out too): its events are the
// golden path's.
func auditScopeWithin(view *fleet.Query, keep func(fleet.ServiceKey) bool) func(string) bool {
	names := map[string]bool{}
	for k, sv := range view.SnapshotForSerialization().Services {
		if keep(k) && !sv.Template {
			names[sv.Name] = true
		}
	}
	return func(o string) bool { return names[o] }
}

func (s *Server) getAudit(ctx context.Context, in *auditInput) (*auditOutput, error) {
	f, err := in.filter()
	if err != nil {
		return nil, err
	}
	if err := s.auditScope(ctx, in.AuditFilterParams, &f); err != nil {
		return nil, err
	}
	f.Limit, f.Cursor = in.Limit, in.Cursor
	visible, err := s.auditVisible(ctx)
	if err != nil {
		return nil, err
	}
	p, err := s.opts.Audit.Read(f, visible)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	return &auditOutput{Body: p}, nil
}

func (s *Server) exportAudit(ctx context.Context, in *auditExportInput) (*auditExportOutput, error) {
	f, err := in.filter()
	if err != nil {
		return nil, err
	}
	if err := s.auditScope(ctx, in.AuditFilterParams, &f); err != nil {
		return nil, err
	}
	visible, err := s.auditVisible(ctx)
	if err != nil {
		return nil, err
	}
	events, _, err := s.opts.Audit.Collect(f, visible)
	if err != nil { // only ErrExportTooLarge
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	var b bytes.Buffer
	_ = auditlog.Write(&b, in.Format, events) // a buffer never fails, and the enum admits only the two formats
	ct := "application/x-ndjson"
	if in.Format == auditlog.FormatCSV {
		ct = "text/csv; charset=utf-8"
	}
	return &auditExportOutput{ContentType: ct, Count: len(events), Body: b.Bytes()}, nil
}

func (s *Server) verifyAudit(ctx context.Context, in *auditVerifyInput) (*auditVerifyOutput, error) {
	e := auditlog.Event{Registry: in.Body.Registry, Repository: in.Body.Repository, Digest: in.Body.Digest, Verdict: in.Body.Verdict}
	present, verdict, err := s.opts.AuditCheck(ctx, e)
	out := &auditVerifyOutput{}
	out.Body.Present, out.Body.Verdict, out.Body.AsOf = present, verdict, s.now().UTC().Format(time.RFC3339)
	if err != nil || verdict == "" {
		out.Body.Verdict = auditlog.VerdictUnknown
	}
	if f := auditlog.Verify(ctx, []auditlog.Event{e}, func(context.Context, auditlog.Event) (bool, string, error) { return present, verdict, err }); len(f) > 0 {
		out.Body.Why = f[0].Why
	} else {
		out.Body.Held = true
	}
	return out, nil
}
