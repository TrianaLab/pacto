package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// DeliveryReads runs one dashboard delivery read route (caller, inbox, ...)
// with query q as the caller and returns its body verbatim, or the route's
// refusal as the error. The command layer runs the dashboard's own route code
// in process, so an agent reads exactly what a person reads.
type DeliveryReads func(ctx context.Context, route string, q url.Values) (json.RawMessage, error)

// deliveryReadsInstructions joins deliveryInstructions when the read tools
// are served.
const deliveryReadsInstructions = "pacto_delivery_caller, pacto_delivery_inbox, pacto_delivery_status {view: environments}, " +
	"pacto_delivery_autonomy, pacto_delivery_published, pacto_delivery_refusals and pacto_delivery_trust answer what the dashboard's " +
	"delivery views show, with your own identity: who you are to delivery, what waits on you, every Stage, the path " +
	"to autonomy, the versions the Stages know, the publishes and promotes Pacto refused and which publishers each service accepts. A list answer carries asOf and " +
	"completeness. It covers the namespaces you may list Stages in and leaves out, without naming them, those outside your " +
	"permissions; unreadable names a namespace that refused the list, and owners when no fleet tells whose Stages are yours."

// deliveryRead is one read tool: the route it runs and the route's query
// parameters, with the route's own names and descriptions.
type deliveryRead struct {
	route       string
	description string
	params      map[string]property
}

// Parameter descriptions several routes share, as the routes declare them.
const (
	readDomainDoc = "With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"
	readOffsetDoc = "Where the page starts. Past the end answers the last page"
	readLimitDoc  = "How many per page; 0 means the list's default"
	readQDoc      = "Keep only what contains this text, ignoring case"
)

// page is the paging every list route but the inbox takes.
func page(more map[string]property) map[string]property {
	more["offset"] = property{Type: "integer", Description: readOffsetDoc}
	more["limit"] = property{Type: "integer", Description: readLimitDoc}
	more["q"] = property{Type: "string", Description: readQDoc}
	return more
}

// showingParams is the Showing filter Delivery's Now page takes, as Home
// and Metrics take it (dashboard.ShowingInput).
var showingParams = map[string]property{
	"scope": {Type: "string", Enum: []string{"me", "teams", "fleet"}, Description: "Keep only the Stages of the services of the person looking (me), of their teams (teams) or every Stage (fleet, the default), and the changes on them. A scope that cannot be resolved answers every Stage with a SCOPE_UNRESOLVED limitation; scope says what the answer covers"},
	"teams": {Type: "string", Description: "With scope=teams: comma-separated canonical owner keys the reader chose, used instead of the teams derived from who is signed in; never reported as membership"},
}

// withShowing is params with the Showing filter.
func withShowing(params map[string]property) map[string]property {
	maps.Copy(params, showingParams)
	return params
}

// deliveryReadTools mirror the dashboard's delivery read routes one to one
// (TestDeliveryReadToolsMirrorRouteParams holds them to the OpenAPI document).
var deliveryReadTools = []deliveryRead{
	{route: "caller", description: "The caller as the API server names them, their actor class (human, agent, emergency access, read as \"break-glass\", or controller) and how it was decided, " +
		"when they last logged in, whether a question that names no team has nobody who may answer it and whether owner teams narrow who may answer."},
	{route: "inbox", description: "Proposals whose decision by the caller the promoter would count: the caller may update the Stage's workload and, when owner teams narrow who may answer, " +
		"is in a team the question names (emergency access also gets those that name no team), with the decision asked and the affected services; " +
		"a change whose update rights could not be checked marks the answer partial. Also the frozen Stages of the caller's services " +
		"(every frozen Stage they can read when owner teams do not narrow) and the Errored operations on them. " +
		"When the promoter proposes steps for the installation ladder, also that proposal with its asOf and completeness, and the exact pacto delivery ladder confirm " +
		"command a person runs to confirm it; canConfirm counts the caller's groups, while the promoter counts only a grant to the person's own user.",
		params: withShowing(map[string]property{
			"held":        {Type: "integer", Description: "Where the page of held changes starts"},
			"frozen":      {Type: "integer", Description: "Where the page of frozen Stages starts"},
			"errored":     {Type: "integer", Description: "Where the page of Errored changes starts"},
			"limit":       {Type: "integer", Description: "How many of each section per page; 0 means 25"},
			"q":           {Type: "string", Description: "Keep only what names this text (namespace, Stage, service or change), ignoring case"},
			"environment": {Type: "string", Description: "Keep only what waits to enter this environment: items on Stages whose spec.environment is this"},
			"except": {Type: "array", Items: "string", Description: "Leave out what waits to enter these environments (repeat the parameter); an empty value names held changes on " +
				"Stages the caller cannot read. Like environment, it never narrows byEnvironment"},
			"service": {Type: "string", Description: "Keep only the Stages of the service with exactly this name and the changes on them; it narrows byEnvironment too, " +
				"and a change on a Stage the caller cannot read is left out"},
			"domain": {Type: "string", Description: readDomainDoc},
		})},
	{route: "environments", description: "Service by environment: the digest and version each Stage runs and whether it is verified, failed, frozen, held or on auto-hold. " +
		"With service it also says, per Stage, which actions the caller may take and why, including freeze and undo, and, on a hub, which members a promote is placed on and what each did with the newest request. " +
		"Where the promoter publishes the installation ladder, each Stage also says where its environment comes from (declared, ladder, inferred-confirmed, stage-block or hand-written) " +
		"and its placement (namespace, provenance, evidence and who confirmed it), read from the Stage's annotations, which anyone who may edit the Stage can write. " +
		"The environments with no Stage are listed with the reason; those the caller may not read are only counted, and with unplacedUnreadable that count is " +
		"installation-wide, never narrowed by the filters.",
		params: page(withShowing(map[string]property{
			"environment": {Type: "string", Description: "Keep only the services with a Stage in this environment, and only those Stages"},
			"tier": {Type: "string", Enum: []string{"dev", "test", "prod"}, Description: "Keep only the services with a Stage in an environment whose name says this tier " +
				"(inferred from the name, never an order), and only those Stages"},
			"state": {Type: "string", Enum: []string{"paused", "failed", "frozen", "autohold", "waiting", "unverified", "empty", "verified"},
				Description: "Keep only the services with a Stage in this state (the one counts.byEnvironment counts it in), and only those Stages"},
			"service": {Type: "string", Description: "Keep only the Stages of the service with exactly this name; with service, each row also offers freeze and undo"},
			"domain":  {Type: "string", Description: readDomainDoc},
			"except": {Type: "array", Items: "string", Description: "Leave out the Stages in these environments (repeat the parameter), and the services left with none: " +
				"the figure's folded station lists every environment but the ones it draws"},
		}))},
	{route: "autonomy", description: "How many of the services Pacto has seen have a contract, how many promotions in each Stage's window no person asked for " +
		"or approved, each Stage's level with the next level Pacto proposes and its newest would-have decision, and the blockers with a fix " +
		"to copy. It only reads: a level moves through a proposed and approved operation.",
		params: page(withShowing(map[string]property{
			"blockers": {Type: "integer", Description: "Where the page of blockers starts; limit and q apply to it too"},
			"level": {Type: "string", Enum: []string{"observe", "advise", "auto-nonbreaking", "autonomous", "none"},
				Description: "Keep only the Stages at this level; none keeps those that report no level the ladder knows. It narrows the Stages, never byLevel or the blockers"},
			"service": {Type: "string", Description: "Keep only the Stages of the service with exactly this name; it narrows byLevel too, never the blockers or promotionsWithoutPerson"},
			"domain":  {Type: "string", Description: readDomainDoc},
		}))},
	{route: "published", description: "Per service the caller can see Stages of: the versions its Stages know, whether Flux or the registry watch verified their signature and which Stages run or verified each. " +
		"preReleases: its pre-releases, which no Stage offers.",
		params: page(withShowing(map[string]property{
			"service": {Type: "string", Description: "Keep only the versions of the service with exactly this name; it narrows counts too"},
			"domain":  {Type: "string", Description: readDomainDoc},
			"signed": {Type: "string", Enum: []string{"yes", "no", "unknown"}, Description: "yes: keep only the services whose every version is signed; " +
				"no: keep only the services with an unsigned version, and only those versions; unknown: keep only the services with no unsigned version " +
				"and a version whose signature Pacto cannot tell, and only those versions"},
		}))},
	{route: "refusals", description: "Recent publishes and promotes Pacto refused, newest first, with the check that refused each, the version bump a refused publish needs " +
		"and the namespace, Stage, digest and operation record of a refused promote (check manifests: the manifest inspector refused what the version applies). provision lists the provisions their gates refused, each with every code and next, the command that unblocks it. On a hub, the requests its members refused or whose promote their gates rejected (check member, with the member in cluster). recorded false means this cluster keeps no record of refused publishes or promotes, so an empty list there is unknown."},
	{route: "steps", description: "Each step into a Stage of a service as the dashboard evaluates it: each gate's result, the board state, what holds it, the approvals and whether you may Approve.",
		params: map[string]property{
			"service":     {Type: "string", Description: "The service"},
			"environment": {Type: "string", Description: "Only this environment"},
			"namespace":   {Type: "string", Description: "The operation's namespace"},
			"operation":   {Type: "string", Description: "Only this change's step"},
			"blocked":     {Type: "boolean", Description: "With no service: every prod step a plan refuses now"},
			"held":        {Type: "boolean", Description: "With no service: every step whose Stage is paused, failed, frozen or on auto-hold, each saying the hold first (next)"},
		}},
	{route: "trust", description: "Per service with a Stage that watches the registry and the caller can see: the installation's publisher rule or signed policy, " +
		"the identities a person pinned, the CI signers waiting for a person to confirm them and the newest verdicts, each saying which source decided. " +
		"Pins or a policy that could not be read mark the answer partial.",
		params: page(map[string]property{
			"service": {Type: "string", Description: "Keep only the service with exactly this name"},
			"domain":  {Type: "string", Description: readDomainDoc},
		})},
}

// paged reports whether the route pages one list by offset. The inbox pages
// three sections, one offset each, which one cursor cannot carry, so it keeps
// its section offsets and takes no cursor.
func (r deliveryRead) paged() bool {
	_, ok := r.params["offset"]
	return ok
}

// livePagingDoc ends the description of a paged delivery read tool.
const livePagingDoc = " Page with cursor and page_size: pass nextCursor with the same arguments. " +
	"Stages are read live (pinned false), so a page can shift."

// tool is the read tool of route r: a paged route also takes cursor and
// page_size, with offset and limit deprecated.
func (r deliveryRead) tool() *mcpsdk.Tool {
	t := &mcpsdk.Tool{
		Name:        "pacto_delivery_" + r.route,
		Annotations: readOnly(true),
		Description: r.description + " Read-only; runs with your own identity." + noApprove,
		InputSchema: inputSchema(r.params, nil),
	}
	if r.paged() {
		props := withPageProps(maps.Clone(r.params))
		for _, k := range []string{"offset", "limit"} {
			p := props[k]
			p.Description = deprecatedPaging + p.Description
			props[k] = p
		}
		t.Description += livePagingDoc
		t.InputSchema = inputSchema(props, nil)
	}
	return t
}

// registerDeliveryReads adds one read-only tool per delivery read route,
// each within the budget table's cap (budgeted): a paged route is read again
// at a smaller page_size, which becomes the route's limit.
func registerDeliveryReads(server *mcpsdk.Server, reads DeliveryReads) {
	for _, r := range deliveryReadTools {
		var spec budgetSpec[map[string]any]
		if r.paged() {
			spec.page = func(a map[string]any, n int) map[string]any {
				c := maps.Clone(a)
				c["page_size"] = float64(n)
				return c
			}
		}
		t := r.tool()
		withDetail(t)
		addTool(server, t, budgeted(t.Name, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a map[string]any) (*mcpsdk.CallToolResult, any, error) {
			read := reads
			if r.paged() {
				read = func(ctx context.Context, route string, q url.Values) (json.RawMessage, error) {
					return ReadDeliveryPage(ctx, reads, route, q)
				}
			}
			q := queryOf(a)
			q.Del("detail") // the wrapper's, never the route's
			body, err := read(ctx, r.route, q)
			if err != nil {
				return nil, nil, err
			}
			return textResult(string(body)), nil, nil
		}, spec))
	}
}

// liveContent is what a delivery cursor names in place of a snapshot:
// delivery reads Stages live, so its cursor pins none.
const liveContent = "live"

// ReadDeliveryPage runs a paged delivery read route with q as reads does.
// cursor and page_size in q page it and never reach the route: page_size
// becomes the route's limit and the cursor its offset, and the answer gains
// pinned false and, when the list continues, the nextCursor of the next
// page. Without either the answer is the route's as it is.
func ReadDeliveryPage(ctx context.Context, reads DeliveryReads, route string, q url.Values) (json.RawMessage, error) {
	cur, size := q.Get("cursor"), q.Get("page_size")
	for _, k := range []string{"cursor", "page_size", "detail"} {
		q.Del(k)
	}
	digest := fleet.QueryDigest(q)
	if cur != "" && q.Get("offset") != "" {
		return nil, refusal.New(refusal.ArgumentInvalid, "offset", "pass either cursor or offset; the cursor carries its own offset")
	}
	if cur == "" && size == "" {
		return reads(ctx, route, q) // offset and limit alone: the route's answer as it is
	}
	n, _ := strconv.Atoi(size) // ponytail: the schema holds page_size to an integer
	limit, err := fleet.PageSize(n)
	if err != nil {
		return nil, err
	}
	q.Set("limit", strconv.Itoa(limit))
	if cur != "" {
		off, err := fleet.DecodeCursor(cur, liveContent, digest)
		if err != nil {
			return nil, err
		}
		q.Set("offset", strconv.Itoa(off))
	}
	body, err := reads(ctx, route, q)
	if err != nil {
		return nil, err
	}
	return withLiveCursor(body, digest), nil
}

// withLiveCursor is a delivery list answer with pinned false and, when its
// page has a next offset, the nextCursor that reads it. A body that is no
// JSON object stays as it is.
func withLiveCursor(body json.RawMessage, digest string) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil || m == nil {
		return body
	}
	var p struct {
		NextOffset *int `json:"nextOffset"`
	}
	_ = json.Unmarshal(m["page"], &p)
	m["pinned"] = json.RawMessage("false")
	if p.NextOffset != nil {
		c, _ := json.Marshal(fleet.EncodeCursor(liveContent, *p.NextOffset, digest))
		m["nextCursor"] = c
	}
	out, _ := json.Marshal(m)
	return out
}

// queryOf is the route query the validated arguments a stand for: a number
// as the integer it is, a list as a repeated parameter, null as absent.
func queryOf(a map[string]any) url.Values {
	q := url.Values{}
	for k, v := range a {
		switch v := v.(type) {
		case string:
			q.Set(k, v)
		case float64:
			q.Set(k, strconv.FormatFloat(v, 'f', -1, 64))
		case bool:
			q.Set(k, strconv.FormatBool(v))
		case []any:
			for _, e := range v {
				q.Add(k, fmt.Sprint(e))
			}
		}
	}
	return q
}

// DeliveryReadParam is one query parameter of a delivery read route: its
// name, JSON type (string, integer, boolean or array of strings), allowed values and
// description, as the route declares them.
type DeliveryReadParam struct {
	Name, Type, Description string
	Enum                    []string
}

// DeliveryReadPaged reports whether a delivery read route pages one list,
// so `pacto delivery <route>` takes --cursor and --page-size and reads it
// with ReadDeliveryPage.
func DeliveryReadPaged(route string) bool {
	i := slices.IndexFunc(deliveryReadTools, func(r deliveryRead) bool { return r.route == route })
	return i >= 0 && deliveryReadTools[i].paged()
}

// DeliveryReadParams are the query parameters of a delivery read route,
// sorted by name, so `pacto delivery <route>` takes the same ones the tool
// and the dashboard do. ok is false for a route that is not a read tool.
func DeliveryReadParams(route string) (params []DeliveryReadParam, description string, ok bool) {
	for _, r := range deliveryReadTools {
		if r.route != route {
			continue
		}
		for name, p := range r.params {
			params = append(params, DeliveryReadParam{Name: name, Type: p.Type, Description: p.Description, Enum: p.Enum})
		}
		slices.SortFunc(params, func(a, b DeliveryReadParam) int { return strings.Compare(a.Name, b.Name) })
		return params, r.description, true
	}
	return nil, "", false
}
