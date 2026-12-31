package mcp

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// auditInstructions describe pacto_fleet_audit; they are part of the fleet
// text only when the tool is registered.
const auditInstructions = "pacto_fleet_audit reads the Audit log: every artifact and referrer Pacto stored across the connected " +
	"registries (contracts, blocks, settings, signatures, decisions, holds, promotions, evidence), newest first, with each event's " +
	"digest, actor and signature verdict. Cite asOf, completeness and each registry's state: a registry in state unknown was not " +
	"read, so its events are missing, never none. Page with cursor; hidden counts events about services you may not see."

// maxAuditTool bounds one pacto_fleet_audit page, inside the tool output budget.
const maxAuditTool = 200

type fleetAuditArgs struct {
	Registry   string `json:"registry"`
	Repository string `json:"repository"`
	Kind       string `json:"kind"`
	Action     string `json:"action"`
	Actor      string `json:"actor"`
	Object     string `json:"object"`
	Verdict    string `json:"verdict"`
	Env        string `json:"env"`
	Did        string `json:"did"`
	Since      string `json:"since"`
	Until      string `json:"until"`
	Match      string `json:"match"`
	Limit      int    `json:"limit"`
	PageSize   int    `json:"page_size"`
	Cursor     string `json:"cursor"`
}

func fleetAuditTool() *mcpsdk.Tool {
	list := func(what string) property {
		return property{Type: "string", Description: "Comma-separated " + what + "; empty is every value"}
	}
	return &mcpsdk.Tool{
		Name: "pacto_fleet_audit",
		Description: "Read the Audit log: artifacts and referrers across every connected registry, filtered, newest first. Read-only. " +
			"Every answer carries asOf, completeness, each registry's state, facets and hidden. " +
			"An outsidePlan action (attempted, applied, not recorded or delayed) is a change made outside a plan, with the environment and cluster it was seen on. " +
			"Page with page_size: pass nextCursor, with the same arguments, for the next page.",
		Annotations: readOnly(true),
		InputSchema: inputSchema(map[string]property{
			"registry":   list("registry hosts"),
			"repository": list("repositories inside the registries"),
			"kind":       list("artifact types"),
			"action":     list("actions, such as published, approved or promoted"),
			"actor":      list("actors, such as a person, an agent on behalf of a person, or a CI identity"),
			"object":     list("services or blocks"),
			"verdict":    list("signature verdicts: verified, unsigned, invalid, untrusted, unknown or dangling for referrers whose subject is gone"),
			"env":        list("environments: the events about them, such as a Stage decision into one"),
			"did":        {Type: "string", Description: "Comma-separated verbs, as in who approved"},
			"since":      {Type: "string", Description: "RFC 3339 time, inclusive"},
			"until":      {Type: "string", Description: "RFC 3339 time, exclusive"},
			"match":      {Type: "string", Description: "A digest, or name@version, the events contain"},
			"page_size":  {Type: "integer", Description: fmt.Sprintf("Events per page (default %d, at most %d)", auditlog.DefaultLimit, maxAuditTool)},
			"limit":      {Type: "integer", Description: deprecatedPaging + "Events per page"},
			"cursor":     {Type: "string", Description: "The next cursor of the previous page"},
		}, nil),
	}
}

// fleetAuditHandler answers pacto_fleet_audit over rd, hiding the events of
// services outside the caller's view.
func fleetAuditHandler(src FleetQuerySource, view FleetView, rd *auditlog.Reader) mcpsdk.ToolHandlerFor[fleetAuditArgs, any] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, a fleetAuditArgs) (*mcpsdk.CallToolResult, any, error) {
		f, err := a.filter()
		if err != nil {
			return nil, nil, err
		}
		var visible func(string) bool
		if view != nil {
			full, err := src(ctx)
			if err != nil {
				return nil, nil, err
			}
			viewed, err := viewQuery(ctx, req, src, view)
			if err != nil {
				return nil, nil, err
			}
			known, seen := auditNames(full), auditNames(viewed)
			visible = func(o string) bool { return !known[o] || seen[o] }
		}
		p, err := rd.Read(f, visible)
		if err != nil {
			return nil, nil, err
		}
		// nextCursor is the page's next under the name every paged tool uses;
		// the shadowing Next drops the embedded "next" so the cursor is reported once.
		r, err := jsonResult(struct {
			auditlog.Page
			Next       string `json:"next,omitempty"`
			NextCursor string `json:"nextCursor,omitempty"`
		}{Page: p, NextCursor: p.Next})
		return r, nil, err
	}
}

func auditNames(q *fleet.Query) map[string]bool {
	out := map[string]bool{}
	for _, s := range q.SnapshotForSerialization().Services {
		out[s.Name] = true
	}
	return out
}

func (a fleetAuditArgs) filter() (auditlog.Filter, error) {
	split := func(s string) []string {
		var out []string
		for v := range strings.SplitSeq(s, ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	f := auditlog.Filter{Registries: split(a.Registry), Repositories: split(a.Repository), Kinds: split(a.Kind), Actions: split(a.Action),
		Actors: split(a.Actor), Objects: split(a.Object), Verdicts: split(a.Verdict), Environments: split(a.Env), Verbs: split(a.Did), Match: a.Match, Limit: max(0, min(cmp.Or(a.PageSize, a.Limit), maxAuditTool)), Cursor: a.Cursor}
	if err := auditlog.CheckVerbs(f.Verbs); err != nil {
		return f, err
	}
	for _, t := range []struct {
		name, v string
		to      *time.Time
	}{{"since", a.Since, &f.Since}, {"until", a.Until, &f.Until}} {
		if t.v == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, t.v)
		if err != nil {
			return f, fmt.Errorf("the argument %s is not an RFC 3339 time", t.name)
		}
		*t.to = at
	}
	return f, nil
}
