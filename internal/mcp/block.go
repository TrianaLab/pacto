package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// BlockMode serves the building-block tools over one kernel: the kind is
// data the kernel reads, so no tool here knows one kind from another.
type BlockMode struct {
	Kernel *block.Kernel
	// Writes registers pacto_block_plan and pacto_block_publish; Plans
	// registers pacto_block_plan alone, for a server that writes nothing.
	Writes, Plans bool
	// Caller, when set, is ctx carrying what the kernel's planners read of
	// the caller for change c (its cluster client and signer); nil passes
	// ctx as it is.
	Caller func(ctx context.Context, c block.Change, a block.Approval) (context.Context, error)
	// Sandbox, when set, is ctx carrying the Stage namespace/name a test's
	// sandbox instance lands on, asking for class; nil starts no sandbox
	// on a Stage (over HTTP a caller would borrow the server's cluster).
	Sandbox func(ctx context.Context, namespace, name, class string) (context.Context, error)
	// Drafts answers every plan as a draft signed with the caller's
	// identity, actor class agent, that waits for a person: the server
	// applies and publishes nothing (pacto_block_plan over HTTP). The plan
	// reads the caller's view of the fleet (ViewSnapshot) and refuses a
	// block or a subject outside it.
	Drafts bool
	// Registry, on a draft server, is the installation's registry a change
	// that names none plans against: an agent on the dashboard's /mcp
	// knows no registry host. "" leaves the change as it is.
	Registry string
	// PreviewOffering, on a server with no fleet view, reads the
	// environment offering a preview names (vcluster when "") from the
	// fleet registry publishes, as pacto block preview does.
	PreviewOffering func(ctx context.Context, registry, name string) (contract.EnvironmentOffering, error)
	// Pending, on a draft server, stores every draft plan as a pending
	// agent draft (pkg/blockdraft) and serves pacto_block_drafts and
	// pacto_block_withdraw; nil stores nothing.
	Pending *draftstore.Store
	// view, when set, is the caller's view of the fleet.
	view func(ctx context.Context, req *mcpsdk.CallToolRequest) (*fleet.Query, error)
	// Live, when set, is ctx carrying the cluster a live test provisions
	// on with the server's own kube credentials, which over stdio are the
	// caller's; nil refuses a live test (LiveTestNeedsLocalCredentials):
	// over HTTP a caller would borrow the server's cluster.
	Live func(ctx context.Context) (context.Context, error)
	// scope, when set, is the bundle repositories the caller's view of the
	// fleet holds a revision of: a block from any other is hidden.
	scope func(ctx context.Context, req *mcpsdk.CallToolRequest) (map[string]bool, error)
	// allowed, when set, is the installation's allowed lists an
	// input_schema reads (block.InputSchemaFor); nil when unread.
	allowed func(ctx context.Context) *validation.AllowedLists
}

// withInstallation is b reading the allowed lists of the installation the
// fleet f's detection reads; b as it is with no fleet or detection. Only a
// detection read whole counts.
func (b *BlockMode) withInstallation(f *FleetMode) *BlockMode {
	if f == nil || f.Opts.InstallationConfig == nil {
		return b
	}
	cfg, c := f.Opts.InstallationConfig, *b
	c.allowed = func(ctx context.Context) *validation.AllowedLists {
		if d, st := cfg(ctx); d != nil && st.Status == fleet.SourceAvailable {
			return d.Allowed
		}
		return nil
	}
	return &c
}

// ViewedBlocks serves the block reads over HTTP, each block in the caller's
// view of fleet f: a block no revision in that view comes from is hidden
// (listed only as a count) and read as a missing one. It plans and
// publishes nothing.
func ViewedBlocks(k *block.Kernel, f *FleetMode) *BlockMode {
	view := func(ctx context.Context, req *mcpsdk.CallToolRequest) (*fleet.Query, error) {
		return viewQuery(ctx, req, f.Src, f.Opts.View)
	}
	return &BlockMode{Kernel: k, view: view, scope: func(ctx context.Context, req *mcpsdk.CallToolRequest) (map[string]bool, error) {
		q, err := view(ctx, req)
		if err != nil {
			return nil, err
		}
		return q.BundleRepos(), nil
	}}
}

type viewSnapshotKey struct{}

// ViewSnapshot is the caller's view of the fleet a draft plan reads
// (BlockMode.Drafts), nil outside one.
func ViewSnapshot(ctx context.Context) *fleet.FleetSnapshot {
	s, _ := ctx.Value(viewSnapshotKey{}).(*fleet.FleetSnapshot)
	return s
}

// visible refuses the block ref pins when the caller's view hides it, as a
// missing one.
func (b *BlockMode) visible(ctx context.Context, req *mcpsdk.CallToolRequest, ref string) (block.Ref, error) {
	// kind/name reads its newest published version, as pacto_block_get and
	// the CLI do (R10-31: the help's pacto block test adapter/<name>)
	r, err := b.Kernel.RefOf(ctx, b.Registry, ref)
	if err != nil {
		return block.Ref{}, err
	}
	if b.scope == nil {
		return r, nil
	}
	scope, err := b.scope(ctx, req)
	if err == nil && !b.Kernel.Visible(ctx, block.ListQuery{Visible: scope, Registry: b.Registry}, r) {
		err = blockNotFound("ref", "no block with this reference in your view of the fleet")
	}
	return r, err
}

// blockNotFound is NotFound of a block the caller named, whose next step
// lists the blocks the caller sees (cold test r12 C26): never the delivery
// read the catalog names for a delivery object.
func blockNotFound(path, message string) *refusal.Refusal {
	return refusal.New(refusal.NotFound, path, message).WithCLI("pacto block list --registry <host/path>").WithMCP(`pacto_block_list {"kind":"<kind>"}`)
}

// blockToolNames are the block tools a server with mode b registers.
func blockToolNames(b *BlockMode) []string {
	if b == nil {
		return nil
	}
	names := []string{"pacto_block_list", "pacto_block_get", "pacto_block_check", "pacto_block_test"}
	if b.Writes || b.Plans {
		names = append(names, "pacto_block_plan")
	}
	if b.Writes {
		names = append(names, "pacto_block_publish")
	}
	if b.Pending != nil {
		names = append(names, "pacto_block_drafts", "pacto_block_withdraw")
	}
	return names
}

// blockGetDetails are the views pacto_block_get answers besides its summary.
var blockGetDetails = []string{"schema", "input_schema", "setup", "code", "graph", "suite", "install", "consumers", "history"}

// blockView is a block as the block tools answer it, the one view pacto
// block prints too (app.BlockView, unified audit R6-38).
type blockView = app.BlockView

type blockListArgs struct {
	Kind         string `json:"kind"`
	Registry     string `json:"registry"`
	Touched      bool   `json:"touched"`
	Relation     string `json:"relation"`
	Q            string `json:"q"`
	Environment  string `json:"environment"`
	Installation string `json:"installation"`
	Source       string `json:"source"`
	Consumable   bool   `json:"consumable"`
	pageArgs
}

// query is the kernel listing a names at page p.
func (a blockListArgs) query(p block.Page, scope map[string]bool) block.ListQuery {
	q := block.ListQuery{Kind: block.Kind(a.Kind), Registry: a.Registry, Source: block.ListSource(a.Source), Touched: a.Touched, Relation: block.Relation(a.Relation), Q: a.Q,
		Consumable: a.Consumable, Environment: a.Environment, Installation: a.Installation, Cursor: p.Cursor, Limit: p.Limit, Visible: scope}
	return q
}

type blockGetArgs struct {
	Ref      string `json:"ref"`
	Registry string `json:"registry"`
	Detail   string `json:"detail"`
	Provider string `json:"provider"`
	Cluster  string `json:"cluster"`
	Path     string `json:"path"`
	pageArgs
}

type blockCheckArgs struct {
	Ref          string                    `json:"ref"`
	Values       map[string]any            `json:"values"`
	Environments map[string]map[string]any `json:"environments"`
}

type blockTestArgs struct {
	Ref          string         `json:"ref"`
	IntentDigest string         `json:"intent_digest"`
	Sandbox      bool           `json:"sandbox"`
	Stage        string         `json:"stage"`
	Class        string         `json:"class"`
	Live         bool           `json:"live"`
	Binding      string         `json:"binding"`
	Values       map[string]any `json:"values"`
	Namespace    string         `json:"namespace"`
}

type blockPublishArgs struct {
	IntentDigest  string   `json:"intent_digest"`
	IntentDigests []string `json:"intent_digests"`
	ResumeFrom    int      `json:"resume_from"`
	ChangeSet     string   `json:"change_set"`
	OnBehalfOf    string   `json:"on_behalf_of"`
	// Preview runs the plans in a preview instead of publishing them;
	// DiscardPreview ends the previews of these revisions and ExtendPreview
	// moves their end to ExtendMinutes from now.
	Preview        *blockPreviewArgs `json:"preview"`
	DiscardPreview []string          `json:"discard_preview"`
	ExtendPreview  []string          `json:"extend_preview"`
	ExtendMinutes  int               `json:"extend_minutes"`
	// digestArg is the argument the call named its plans by, intent_digest
	// or intent_digests, where a refusal about them points.
	digestArg string
}

// blockPlanView is a plan as pacto_block_plan answers it: the view pacto
// block plan prints with -o json (app.BlockPlanDoc) and, on a draft server
// (BlockMode.Drafts), who wrote it and who accepts it.
type blockPlanView struct {
	app.BlockPlanDoc
	Draft *blockDraft `json:"draft,omitempty"`
}

// blockDraft is a plan as a draft server answers it: written by the caller
// as an agent, never applied by itself, waiting for a person.
type blockDraft struct {
	// Author is the caller, as the server knows them (AuthorSource:
	// reviewed by the apiserver, a verified token subject or local).
	Author       string `json:"author"`
	AuthorSource string `json:"authorSource"`
	ActorClass   string `json:"actorClass"`
	WaitsFor     string `json:"waitsFor"`
	// Accept is what the person runs to accept it.
	Accept string `json:"accept"`
	// ID and ExpiresAt name the pending draft a server stored
	// (BlockMode.Pending), absent on one that stores none.
	ID        string     `json:"id,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// draftOf is plan p, planned by the caller of req, as a draft that waits
// for a person.
func draftOf(ctx context.Context, req *mcpsdk.CallToolRequest, p block.Plan) *blockDraft {
	author, source := callerOf(ctx, req)
	return &blockDraft{Author: author, AuthorSource: source, ActorClass: ActorAgent, WaitsFor: "person",
		Accept: "a person saves this answer as plan.json and runs pacto block publish --plan plan.json, or publishes the same change " +
			"with intentDigest " + p.IntentDigest + " in the dashboard (POST /api/block/publish); the engine plans it again and refuses a plan that moved"}
}

// blockPlans are the plans pacto_block_plan answered, by caller and intent
// digest, so pacto_block_publish takes the digest alone.
// ponytail: the last maxBlockPlans plans in memory; a plan older than that,
// or from before a restart, is planned again.
type blockPlans struct {
	mu    sync.Mutex
	keys  []string
	plans map[string]block.Plan
	// views are the answers pacto_block_plan cut to its cap, whole, so
	// pacto_block_plan with intent_digest answers them again.
	views map[string]map[string]any
}

const maxBlockPlans = 64

func (s *blockPlans) put(caller string, p block.Plan) {
	s.keep(caller+"\x00"+p.IntentDigest, func(k string) { s.plans[k] = p })
}

func (s *blockPlans) putView(caller, digest string, view map[string]any) {
	s.keep(caller+"\x00"+digest, func(k string) {
		if s.views == nil {
			s.views = map[string]map[string]any{}
		}
		s.views[k] = view
	})
}

// keep sets key k with set, dropping the oldest key past maxBlockPlans.
func (s *blockPlans) keep(k string, set func(string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, plan := s.plans[k]
	if _, view := s.views[k]; !plan && !view {
		s.keys = append(s.keys, k)
	}
	set(k)
	if len(s.keys) > maxBlockPlans {
		delete(s.plans, s.keys[0])
		delete(s.views, s.keys[0])
		s.keys = s.keys[1:]
	}
}

func (s *blockPlans) view(caller, digest string) (map[string]any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.views[caller+"\x00"+digest]
	return v, ok
}

func (s *blockPlans) get(caller, digest string) (block.Plan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[caller+"\x00"+digest]
	return p, ok
}

// registerBlockTools adds the block tools: the reads always, plan and
// publish when b writes.
func registerBlockTools(server *mcpsdk.Server, b *BlockMode, plans *blockPlans) {
	listTool := &mcpsdk.Tool{
		Name:        "pacto_block_list",
		Annotations: readOnly(true),
		Description: "List the building blocks a registry's organization index holds (services, offerings, golden paths and every kind " +
			"a story registers), one page at a time. " + block.ListPaging + " The cursor is the page's nextCursor and pinned is false. partial says why a page may miss blocks. touched lists instead the " +
			"objects Pacto touches, by relation: managed (Pacto wrote them), adopted or wrapped (ownership moved to Pacto) and observed (Pacto only reads them), " +
			"read with this server's own cluster credentials, so only a stdio server lists them. source catalogs lists " +
			"instead the offerings and golden paths of the catalogs the installation reads, each with its catalog, publisher, trust " +
			"(trusted, or the code that would hold its import: a catalog never vouches for a block) and publisherVerdict (shown, never " +
			"used); limitations names each catalog left out and why, and asOf says when they were read. Import an entry with " +
			"pacto_block_plan start {import: \"<catalog>/<name>\"}.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"kind":         {Type: "string", Description: "List only blocks of this kind, one of: " + strings.Join(block.KindNames(), ", ")},
			"registry":     {Type: "string", Description: registryProp},
			"touched":      {Type: "boolean", Description: "List the objects Pacto touches instead of blocks"},
			"relation":     {Type: "string", Enum: []string{"managed", "adopted", "wrapped", "observed"}, Description: "With touched, list only objects of this relation"},
			"q":            {Type: "string", Description: "Keep only the blocks or objects whose name holds this text, ignoring case"},
			"environment":  {Type: "string", Description: "With touched, keep only the objects of this environment"},
			"installation": {Type: "string", Description: "With touched, list the objects of this installation; another installation's objects are not read yet, which the answer says in partial"},
			"source":       {Type: "string", Enum: []string{string(block.SourceInstallation), string(block.SourceCatalogs)}, Description: "Where to list from: the organization index (installation, the default) or the catalogs the installation reads"},
			"consumable":   {Type: "boolean", Description: "List only the offerings you may consume (implies kind offering)"},
		}), nil),
	}
	addTool(server, listTool, budgeted(listTool.Name, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockListArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockList(ctx, req, b, a)
	}, pagedSpec[blockListArgs]()))
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_get",
		Annotations: readOnly(true),
		Description: "Read one published block: its kind, parameters and their input schema, outputs, requirements, setup providers, needs (each sibling " +
			"configuration its schema needs, by path and offering) and serves (each name its interface serves, with protocol, port, the need " +
			"that routes it and the path of its allow list). " +
			"The bare name of a whole-document kind (" + block.WholeDocumentKindList() + ") reads that kind's schema, with no registry. ref is its pinned reference (the ref field " +
			"pacto_block_list answers) or <kind>/<name>, such as offering/postgresql, looked up in registry's organization index as pacto block get does. " +
			"detail answers one view instead: schema (its fields, one page at a time in the schema's order, each with its type, bounds, default, " +
			"deprecation, the field it binds to and its reference page; path narrows the page to one field and the fields under it, and a page's " +
			"nextCursor passed as cursor with the same ref and path reads the next), input_schema (the JSON Schema of the values a consumer " +
			"sends, every sensitive value a Secret reference), setup (the providers, or with provider that provider's steps), " +
			"code (its declarations as published), graph (what it produces and requires; for a platform map, ref#<block path> such as " +
			"#environments.staging.offerings.postgresql answers what the platform map says there), suite (its own checks) or, for a producer, " +
			"install: per member (cluster narrows to one) whether it holds the producer, what installing it takes at this installation's " +
			"level and the cloud identity it runs under with the generated least-privilege policy, consumers (one page of who uses any " +
			"revision of the block, each with the revision it was made from and behind when that is older than the one read; over HTTP a " +
			"consumer outside your view is counted in hidden, never named; partial means unknown, never unused) or history (one page of " +
			"its published versions with their digests, newest first from the block read, and head, the newest digest). It never returns a credential; at the " +
			"platform level the producer installer installs a producer once it is published. schema also answers schemaFields, one page " +
			"of field details (type, enum, bounds, default, description, deprecation, reference) from the kind's schema at the block's version, " +
			"in field order; schemaFields.next is the nextCursor: pass it as cursor, with the same ref and path, for the next page; page_size sets the fields per page.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"ref":      {Type: "string", Description: "The block's reference, oci://repo:version@digest (optionally #<block path> with detail graph), or <kind>/<name> in registry"},
			"registry": {Type: "string", Description: "With a <kind>/<name> ref: " + strings.ToLower(registryProp[:1]) + registryProp[1:]},
			"detail":   {Type: "string", Enum: blockGetDetails, Description: "The one view to answer; the summary when absent"},
			"provider": {Type: "string", Description: "With detail setup: the provider whose setup steps to answer"},
			"cluster":  {Type: "string", Description: "With detail install: the one member to read"},
			"path":     {Type: "string", Description: "With detail schema: the field to explain and the fields under it"},
		}), []string{"ref"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockGetArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockGet(ctx, req, b, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_check",
		Annotations: readOnly(true),
		Description: "Check the values a consumer gives a published block, once and per environment, against its closed parameters: " +
			"each mistake answers its own code at its field (values.<key> or environments[<env>].values.<key>) and the closest value " +
			"the block accepts. Writes nothing.",
		InputSchema: inputSchema(map[string]property{
			"ref":          {Type: "string", Description: "The block's reference, oci://repo:version@digest"},
			"values":       {Type: "object", Description: "The values set once, as one JSON object"},
			"environments": {Type: "object", Description: "Per environment, the values set there: {<environment>: {<key>: <value>}}"},
		}, []string{"ref"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockCheckArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockCheck(ctx, req, b, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_test",
		Annotations: readOnly(true),
		Description: "Run a block's conformance suite: identity and signature, a closed and bounded parameter space, tiers, " +
			"defaults, sensitive values, outputs, requirements and composition. A check that does not run keeps the verdict incomplete, " +
			"never passed. Name a published block by ref, or the draft of a plan you made with pacto_block_plan by its intent_digest. " +
			"sandbox also starts a test instance of a published offering on the Stage the stage argument names, which expires on its own: the answer's " +
			"Sandbox.Operation names the provision Operation, read with pacto_delivery_get. An agent starts one only when every producer " +
			"declares cost: none; any other sandbox is for a person to start.",
		InputSchema: inputSchema(map[string]property{
			"ref":           {Type: "string", Description: "The block's reference, oci://repo:version@digest; or intent_digest"},
			"intent_digest": {Type: "string", Description: "The intentDigest of a plan you made with pacto_block_plan, to test its draft; or ref"},
			"sandbox":       {Type: "boolean", Description: "Also start a test instance of the offering on stage, which expires on its own"},
			"stage":         {Type: "string", Description: "With sandbox, the Stage <namespace>/<name> the test instance runs on; never a production one"},
			"class":         {Type: "string", Description: "With sandbox, the class the test instance asks for; needed when the offering declares no default class"},
			"live":          {Type: "boolean", Description: "Run a published adapter's live leg with this server's kube credentials (stdio only; HTTP answers LiveTestNeedsLocalCredentials)"},
			"binding":       {Type: "string", Description: "With live, the binding <offering>@<environment> whose platform values it provisions with"},
			"values":        {Type: "object", Description: "With live, the platform values to provision with instead of a binding"},
			"namespace":     {Type: "string", Description: "With live, the namespace a namespaced composite lands in"},
		}, nil),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockTestArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockTest(ctx, req, b, plans, a)
	})
	if b.Writes || b.Plans {
		registerBlockPlan(server, b, plans)
	}
	if b.Writes {
		registerBlockPublish(server, b, plans)
	}
	if b.Pending != nil {
		registerBlockDrafts(server, b)
	}
}

// registerBlockPlan adds pacto_block_plan.
func registerBlockPlan(server *mcpsdk.Server, b *BlockMode, plans *blockPlans) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_plan",
		Annotations: planAnnotations(b),
		Description: "Plan one change of a building block and write nothing: the exact declarations it would publish, the codes that need " +
			"a person and the intent digest pacto_block_publish takes. start says where a new draft comes from (" + block.StartKeys + "); " +
			"values, environments and accept edit a block, checked against the block they fill (block); edit sets fields of a document kind by " +
			"path, such as a ladder's environments.<env>.offerings; with kind service and no start it plans a new revision of a published service with " +
			"pacto_edit's fields, its checks, impact and version bump, from the newest version (start revision {digest} pins another). " +
			"action is edit (the default), delete or retire. Values are typed JSON, never key=value. " +
			"The answer's render is the objects the draft writes at its defaults, every secret value scrubbed. " +
			"To change one service as the dashboard's service builder does, read it with pacto_fleet_get {service: \"payments-webhooks\"}, then plan kind service " +
			"with edit add_configuration_refs (use an offering), edit.attach [{attachable, target}] (inside edit, never beside it) (put one configuration on another), add_dependencies " +
			"(call a service), or remove_configuration_refs and remove_dependencies (detach). " +
			"Example over the starter catalog (each <offering> ref is the ref pacto_block_list answers; " +
			"ask the person for storageLocation and hosts): a database, a nightly backup on it and a route through the shared gateway edge-gateway is edit " +
			block.ServiceEditNoTLSExample + ". " + block.RuleExampleTiers + " " + block.RuleSharedTLS + " " +
			block.RuleBackup + " " + block.RuleAttach + " " + block.RuleGateway + " " + block.RuleFieldOwners + " " +
			"For infrastructure from an offering, follow the pacto_create_infrastructure prompt. " + block.RuleImpact + draftsNote(b),
		InputSchema: inputSchema(map[string]property{
			"kind":         {Type: "string", Description: "The block's kind, one of: " + kindsDoc(b)},
			"name":         {Type: "string", Description: "The block's name; with kind service and no start, the service's repository under registry (orders reads <registry>/orders) or its full oci://host/path"},
			"action":       {Type: "string", Enum: []string{string(block.ActionCreate), string(block.ActionEdit), string(block.ActionDelete), string(block.ActionRetire)}, Description: "What the change does to the block"},
			"registry":     {Type: "string", Description: registryProp},
			"version":      {Type: "string", Description: "The version a person publishes, MAJOR.MINOR.PATCH above the newest"},
			"owner":        {Type: "string", Description: "The team that owns the block"},
			"start":        {Type: "object", Description: "Where the draft starts, exactly one of " + block.StartKeys},
			"variables":    {Type: "object", Description: "With start golden_path, the golden path's template variables as one JSON object, checked against its template/variables.schema.json (a value outside one is ParameterOutOfRange); pacto_block_get answers the path's variables as its input schema"},
			"language":     {Type: "string", Description: "With start golden_path, the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists (pacto_fleet_get answers them); default its only one"},
			"without":      {Type: "array", Items: "string", Description: "With start golden_path, offerings it requests to leave out, such as [postgresql]"},
			"block":        {Type: "string", Description: "The reference of the block the values fill, oci://repo:version@digest"},
			"values":       {Type: "object", Description: "The values set once, as one JSON object"},
			"environments": {Type: "object", Description: "Per environment, the values set there: {<environment>: {<key>: <value>}}"},
			"accept":       {Type: "array", Items: "object", Description: "The dependency ranges accepted: [{field, range}]; an empty field accepts every proposed range"},
			"overlay":      {Type: "object", Description: "An overlay on the block's document"},
			"edit": {Type: "object", Description: "Fields of the kind's document set by dotted path, {<path>: <value>}; a ladder takes " +
				strings.Join(block.LadderEditPaths, ", ") + "; an offering's binding, with no start, takes " + strings.Join(block.OfferingEditPaths, ", ") +
				" (implements names the interface a new offering copies its core from; null drops a key); a published service, with no start or a revision start, " +
				"takes pacto_edit's fields and attach, which pacto_edit lacks, each as typed JSON (an array or an object, never a JSON string): " + strings.Join(block.ServiceEditPaths, ", ") +
				" (version defaults to the bump the change needs; a contract it references is oci://; attach is [{attachable, target}], each a configuration of the service, " +
				"and sets the attachable's name at the input its target takes, an empty target attaching it to the service itself, or refuses AttachmentNotAccepted). With no start a published service also takes " + strings.Join(block.ServiceLifecyclePaths, ", ") +
				", a published offering " + strings.Join(block.ContractEditPaths, ", ") + ", a published golden path " + strings.Join(block.GoldenPathEditPaths, ", ") +
				" and a published interface or adapter " + strings.Join(block.ContractEditPaths, ", ") + " (an adapter drafted from an inferred offering also takes implements)" +
				" (null drops a path or the dependency; on a golden path {ref, compatibility} adds the offering it bundles), drafting its next version from the newest; these dotted paths never mix with pacto_edit's fields." +
				" Its key reset lists the keys dropped back to their defaults, on a kind that reads what runs (settings)"},
			"on_behalf_of": {Type: "string", Description: onBehalfOfProp},
			"origin":       {Type: "string", Enum: []string{block.OriginCanvas}, Description: "canvas for a change a canvas drew: an environment it adds denies by default"},
			"detail":       detailProp(),
			"intent_digest": {Type: "string", Description: "The intentDigest of a plan this tool answered you cut to its cap (capped): " +
				"answers it again, planning nothing; with detail full, what the cut left out"},
			"accept_vulnerability": {Type: "object", Description: "On a service with no start, the exception its owner accepts for one vulnerability in the newest published version: " +
				"{id, until, reason}, until a YYYY-MM-DD date after today and at most 30 days ahead, reason 1 to 500 characters. pacto.vulnerabilities reads it once a person who owns the service signs it; your publish writes a draft. " +
				"The newest record per id wins: a new until supersedes the exception, and {id, reason, withdraw: true} withdraws it (refused ExceptionNotFound when none is in force)"},
		}, []string{"kind"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a block.ChangeArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockPlan(ctx, req, b, plans, a)
	})
}

// kindsDoc is the kinds b's kernel plans, each with its purpose.
func kindsDoc(b *BlockMode) string {
	specs := b.Kernel.PlannableKinds()
	parts := make([]string, len(specs))
	for i, s := range specs {
		parts[i] = string(s.Kind) + " (" + s.Purpose + ")"
	}
	return strings.Join(parts, "; ")
}

// kindView is one kind pacto_block_plan plans and what a block of it is.
type kindView struct {
	Kind    block.Kind `json:"kind"`
	Purpose string     `json:"purpose"`
}

// plannableKinds is what a first page of pacto_block_list says the server
// plans: every kind with its purpose, none on a server that plans nothing.
func plannableKinds(b *BlockMode, a blockListArgs) []kindView {
	if a.Cursor != "" || a.Kind != "" || !b.Writes && !b.Plans {
		return nil // said once, on the first page of an unfiltered listing (unified audit U53)
	}
	var out []kindView
	for _, s := range b.Kernel.PlannableKinds() {
		out = append(out, kindView{s.Kind, s.Purpose})
	}
	return out
}

// planAnnotations are pacto_block_plan's hints: a write on a server that
// stores its drafts (BlockMode.Pending), read-only elsewhere.
func planAnnotations(b *BlockMode) *mcpsdk.ToolAnnotations {
	if b.Pending != nil {
		return writes(false, false, true)
	}
	return readOnly(true)
}

// draftsNote is what pacto_block_plan says of its answer on a server that
// answers drafts (BlockMode.Drafts), "" elsewhere.
func draftsNote(b *BlockMode) string {
	if !b.Drafts {
		return ""
	}
	return " On this server every kind plans against what the registry publishes, read in your view of the fleet, and every plan is a " +
		"draft: draft names you as its author, actor class agent, and the plan waits for a person. Nothing here applies or publishes it, " +
		"and nothing here approves: a person accepts it in the dashboard or runs draft.accept. A start that reads a folder is planned over stdio." + pendingNote(b)
}

// pendingNote is what pacto_block_plan says of the drafts a server stores.
func pendingNote(b *BlockMode) string {
	if b.Pending == nil {
		return ""
	}
	return " This server stores each draft as pending in the registry, unsigned, until a person publishes it with their own signature, " +
		"it is withdrawn or it expires (draft.expiresAt): draft.id names it; pacto_block_drafts lists the pending drafts and pacto_block_withdraw withdraws yours."
}

// onBehalfOfProp is the on_behalf_of every block tool takes
// (block.RuleOnBehalfOf), as pacto publish --on-behalf-of takes it.
var onBehalfOfProp = "T" + block.RuleOnBehalfOf[1:]

// registryProp is the registry a block tool reads when a call names none.
const registryProp = "The registry the block is published to, as host/path, such as ghcr.io/acme; default the registry pacto_capabilities " +
	"reports (registry). When it reports none, ask the person for it"

// registerBlockPublish adds pacto_block_publish.
func registerBlockPublish(server *mcpsdk.Server, b *BlockMode, plans *blockPlans) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_block_publish",
		Annotations: writes(false, false, true),
		Description: "Publish the plan pacto_block_plan answered, by its intent digest. Every MCP caller is an agent, so it writes a draft " +
			"a person accepts, on behalf of the person you name; acceptCommand, when the draft has one, is the exact command that person runs. " +
			block.RuleTwoPeople + " A publish never follows an edit by reference. " + block.RuleDeliver + " For infrastructure, follow the pacto_create_infrastructure prompt. " +
			"A plan needing a person publishes nothing (a kept pending draft: written true); " +
			"the answer is the decision to prepare for them; once approved, plan again. " +
			"Without a signer an agent may use here, publish, preview, extend and discard refuse SignerUnavailable and write nothing (planning never does): " +
			"the refusal's cli is the exact command the person runs, over the plans the answer carries; what it would have created sits under wouldCreate. " +
			"intent_digests publishes several in dependency order under one change_set; the first failure stops the rest, and resume_from at the failed step retries from there. " +
			"preview tries plans in a temporary environment before they publish (pacto block preview on the CLI); add_environments with " +
			"lifetime temporary and an offering declares one in the contract instead. " + block.RulePreview + " Publishing the change still takes a person.",
		InputSchema: inputSchema(map[string]property{
			"intent_digest":  {Type: "string", Description: "The intentDigest of the plan pacto_block_plan answered"},
			"intent_digests": {Type: "array", Items: "string", Description: "Several intentDigests, published in dependency order"},
			"resume_from":    {Type: "integer", Description: "With intent_digests, the step to resume from"},
			"change_set":     {Type: "string", Description: "The change set id the audit records name", Pattern: "^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"},
			"on_behalf_of":   {Type: "string", Description: onBehalfOfProp + ". Every publish, preview, extend and discard writes a draft for this person"},
			"preview": {Type: "object", Description: "Run the plans (edits of published services and new services) in a temporary environment instead of publishing them: " +
				"{offering (name, default vcluster, or ref with compatibility), values (the offering's parameters: pacto_block_get detail input_schema), ttl_minutes (15-4320, default 240)}. " +
				block.RulePreviewValues + " " +
				"Answers the environment and a route's url; read its state with pacto_fleet_get environment"},
			"discard_preview": {Type: "array", Items: "string", Description: "End a preview: the refs its steps answered"},
			"extend_preview":  {Type: "array", Items: "string", Description: "Extend a preview to extend_minutes (15-4320) from now: the refs its newest steps answered"},
			"extend_minutes":  {Type: "integer", Description: "With extend_preview, the preview's new lifetime in minutes"},
		}, []string{"on_behalf_of"}),
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
		return blockPublish(ctx, req, b, plans, a)
	})
}

// blockList is one page of the registry's blocks; its cursor carries the
// kernel's own position in the listing and the digest of the arguments.
// ponytail: the position rides in the cursor's snapshot field, since a live
// listing pins no snapshot.
func blockList(ctx context.Context, req *mcpsdk.CallToolRequest, bm *BlockMode, a blockListArgs) (*mcpsdk.CallToolResult, any, error) {
	a.Registry = cmp.Or(a.Registry, bm.Registry) // as pacto_block_plan does
	var scope map[string]bool
	if bm.scope != nil {
		var err error
		if scope, err = bm.scope(ctx, req); err != nil {
			return nil, nil, err
		}
	}
	digest := fleet.QueryDigest(a)
	p, err := livePage(a.pageArgs, digest)
	if err != nil {
		return nil, nil, err
	}
	if a.Touched {
		return blockTouched(ctx, bm, a.query(p, scope), scope != nil, digest)
	}
	if a.Relation != "" {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "relation", "relation filters the objects Pacto touches: add touched")
	}
	q := a.query(p, scope)
	page, err := bm.Kernel.List(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	out := struct {
		Blocks      []blockView `json:"blocks"`
		NextCursor  string      `json:"nextCursor,omitempty"`
		Partial     string      `json:"partial,omitempty"`
		AsOf        string      `json:"asOf,omitempty"`
		Limitations []string    `json:"limitations,omitempty"`
		Pinned      bool        `json:"pinned"`
		// Hidden counts the blocks of this page the caller's view hides,
		// never naming them; HiddenReason says why.
		Hidden       int    `json:"hidden"`
		HiddenReason string `json:"hiddenReason,omitempty"`
		// PlannableKinds, on a first page, are the kinds pacto_block_plan
		// plans here, each with its purpose.
		PlannableKinds []kindView `json:"plannableKinds,omitempty"`
		// TotalKnown is false: a live index says no total, so the answer
		// names none, never a null (unified audit V23). Its presence makes
		// the answer a list page budgeted can shrink.
		TotalKnown bool `json:"totalKnown"`
		// Pending, when q searches, are the pending drafts whose name holds
		// it, each waiting for a person (unified audit R8-32).
		Pending []draftSummary `json:"pending,omitempty"`
	}{Blocks: []blockView{}, Partial: page.Partial, AsOf: page.AsOf, Limitations: page.Limitations, Hidden: page.Hidden,
		PlannableKinds: plannableKinds(bm, a)}
	for _, b := range page.Blocks {
		out.Blocks = append(out.Blocks, app.BlockRow(b))
	}
	if page.Next != "" {
		out.NextCursor = fleet.EncodeCursor(page.Next, 0, digest)
	}
	if out.Hidden > 0 {
		out.HiddenReason = hiddenReason
	}
	if bm.Pending != nil && a.Q != "" && a.Cursor == "" {
		out.Pending = pendingMatching(ctx, req, bm, a.Q)
	}
	r, err := jsonResult(out)
	return r, nil, err
}

// pendingMatching is the pending drafts whose name holds q that pacto_block_drafts shows this caller, never another's
// hidden one; none when they cannot be read.
func pendingMatching(ctx context.Context, req *mcpsdk.CallToolRequest, bm *BlockMode, q string) (out []draftSummary) {
	ds, err := bm.Pending.List(ctx)
	visible, verr := bm.draftVisible(ctx, req)
	if err == nil && verr == nil {
		for _, d := range blockdraft.Matching(ds, q) {
			if visible(d) {
				out = append(out, summaryOf(bm.Pending.Registry, d, ds))
			}
		}
	}
	return out
}

// hiddenReason is why a page hides blocks from a caller with a view.
var hiddenReason = func() string {
	kinds := make([]string, len(block.CatalogKinds))
	for i, k := range block.CatalogKinds {
		kinds[i] = string(k)
	}
	return "your view of the fleet holds no revision of the services they come from, and they are of no kind " +
		"the platform offers every reader (" + strings.Join(kinds, ", ") + "): a person who reads the whole fleet lists them"
}()

// livePage is the page a live listing's call asks for: its size, and the
// kernel's own position its cursor carries for the arguments digest names.
// ponytail: the position rides in the cursor's snapshot field, since a live
// listing pins no snapshot.
func livePage(a pageArgs, digest string) (block.Page, error) {
	var p block.Page
	var err error
	if p.Limit, err = fleet.PageSize(a.PageSize); err != nil || a.Cursor == "" {
		return p, err
	}
	if p.Cursor, err = fleet.CursorSnapshot(a.Cursor); err == nil {
		_, err = fleet.DecodeCursor(a.Cursor, p.Cursor, digest)
	}
	return p, err
}

// blockTouched is one page of the objects Pacto touches. A server whose
// callers' views narrow the blocks (over HTTP) lists none: the inventory
// reads with this server's own cluster credentials, which a caller would
// borrow.
func blockTouched(ctx context.Context, bm *BlockMode, q block.ListQuery, viewed bool, digest string) (*mcpsdk.CallToolResult, any, error) {
	if viewed {
		return nil, nil, touchedOverHTTP(q.Environment)
	}
	page, err := bm.Kernel.Touched(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	out := struct {
		Objects    []block.TouchedObject `json:"objects"`
		NextCursor string                `json:"nextCursor,omitempty"`
		Partial    string                `json:"partial,omitempty"`
		Pinned     bool                  `json:"pinned"`
		// TotalKnown is false: a live inventory says no total.
		TotalKnown bool `json:"totalKnown"`
	}{Objects: append([]block.TouchedObject{}, page.Objects...), Partial: page.Partial}
	if page.Next != "" {
		out.NextCursor = fleet.EncodeCursor(page.Next, 0, digest)
	}
	r, err := jsonResult(out)
	return r, nil, err
}

// touchedOverHTTP refuses listing the objects Pacto touches over HTTP and
// points at what this server answers with the caller's own credentials:
// the delivery board, which lists what Pacto manages through each
// environment's Stages, narrowed to environment when the call names one.
func touchedOverHTTP(environment string) *refusal.Refusal {
	env := cmp.Or(environment, "<environment>")
	return refusal.New(refusal.ExecuteNeedsStdio, "touched", "over HTTP the objects Pacto touches are not listed, since they are read with "+
		"this server's cluster credentials. What Pacto manages through delivery is on the delivery board, read with yours: "+
		"pacto_delivery_environments lists each Stage in "+env+" and what it runs, and pacto_delivery_status a service's Stages with the applier "+
		"that applies each; every object Pacto touches is listed by pacto mcp --transport stdio beside you, or pacto block list --touched on your machine").
		WithMCP(`pacto_delivery_environments {"environment":"` + env + `"}`).
		WithCLI("pacto delivery environments --environment " + env)
}

// blockGet is the block a.ref pins, as its summary or the one view detail
// names.
func blockGet(ctx context.Context, req *mcpsdk.CallToolRequest, bm *BlockMode, a blockGetArgs) (*mcpsdk.CallToolResult, any, error) {
	pinned, focus, _ := strings.Cut(a.Ref, "#")
	if focus != "" && a.Detail != "graph" {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "detail", "a ref with a #focus is read with detail graph")
	}
	named, err := bm.Kernel.RefOf(ctx, cmp.Or(a.Registry, bm.Registry), pinned)
	if err != nil {
		return nil, nil, err
	}
	r, err := bm.visible(ctx, req, named.String())
	if err != nil {
		return nil, nil, err
	}
	if a.Cluster != "" && a.Detail != "install" || a.Path != "" && a.Detail != "schema" || (a.Cursor != "" || a.PageSize != 0) && !pagedDetail(a.Detail) {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "detail", "cluster narrows detail install, path detail schema; cursor and page_size page detail schema, consumers and history")
	}
	b, idx, err := bm.Kernel.Get(ctx, r)
	if err != nil {
		return nil, nil, err
	}
	out, err := blockDetail(ctx, bm, req, r, b, idx, a, focus)
	if err != nil {
		return nil, nil, err
	}
	res, err := jsonResult(out)
	return res, nil, err
}

// blockDetail is the one view a.detail names of block b, read at r: its
// summary when a names none; with detail graph, focus (a #<block path>)
// answers what the block says there.
func blockDetail(ctx context.Context, bm *BlockMode, req *mcpsdk.CallToolRequest, r block.Ref, b block.Block, idx block.SetupIndex, a blockGetArgs, focus string) (any, error) {
	ref := b.Ref.String()
	switch a.Detail {
	case "schema":
		digest := fleet.QueryDigest(a) // a cursor pages only the ref and path it came from
		p, err := livePage(a.pageArgs, digest)
		if err != nil {
			return nil, err
		}
		page, err := bm.Kernel.SchemaDetail(ctx, r, a.Path, p, time.Now())
		if page.Next != "" {
			page.Next = fleet.EncodeCursor(page.Next, 0, digest)
		}
		return map[string]any{"ref": ref, "schema": b.Params, "schemaFields": page}, err
	case "install":
		in, err := bm.Kernel.Install(ctx, r, a.Cluster, time.Now())
		return map[string]any{"ref": ref, "install": in}, err
	case "consumers", "history":
		return blockPaged(ctx, bm, req, r, a)
	case "input_schema":
		var lists *validation.AllowedLists
		if bm.allowed != nil {
			lists = bm.allowed(ctx)
		}
		return map[string]any{"ref": ref, "inputSchema": json.RawMessage(block.InputSchemaFor(b, lists))}, nil
	case "setup":
		return blockSetup(b, idx, a.Provider)
	case "code":
		return map[string]any{"ref": ref, "declarations": block.RedactSecrets(string(b.Files["pacto.yaml"]))}, nil
	case "graph":
		if focus != "" {
			card, rf := block.FocusOf(b, focus)
			if rf != nil {
				return nil, rf
			}
			return map[string]any{"ref": ref, "focus": focus, "card": card}, nil
		}
		return map[string]any{"ref": ref, "produces": b.Produces, "requires": b.Requires}, nil
	case "suite":
		return map[string]any{"ref": ref, "suite": b.Suite}, nil
	}
	v := app.BlockDetail(b, idx.Providers)
	v.Needs, v.Serves = bm.Kernel.NeedsAndServes(ctx, b)
	return v, nil
}

// pagedDetail says detail d pages with cursor and page_size.
func pagedDetail(d string) bool { return d == "schema" || d == "consumers" || d == "history" }

// blockPaged is one page of the consumers or the history of the block r
// pins. Over HTTP a consumer outside the caller's view is counted, never
// named: the uses are read with this server's credentials.
func blockPaged(ctx context.Context, bm *BlockMode, req *mcpsdk.CallToolRequest, r block.Ref, a blockGetArgs) (any, error) {
	// a cursor pages only the ref and detail it came from ("detail" is a paging key to QueryDigest)
	digest := fleet.QueryDigest(map[string]string{"ref": a.Ref, "view": a.Detail})
	p, err := livePage(a.pageArgs, digest)
	if err != nil {
		return nil, err
	}
	if a.Detail == "history" {
		h, err := bm.Kernel.History(ctx, r, p, time.Now())
		if h.Next != "" {
			h.Next = fleet.EncodeCursor(h.Next, 0, digest)
		}
		return map[string]any{"ref": r.String(), "history": h}, err
	}
	var visible func(block.Use) bool
	if bm.scope != nil {
		scope, err := bm.scope(ctx, req)
		if err != nil {
			return nil, err
		}
		visible = block.UseIn(scope)
	}
	c, err := bm.Kernel.Consumers(ctx, r, p, visible, time.Now())
	if c.Next != "" {
		c.Next = fleet.EncodeCursor(c.Next, 0, digest)
	}
	return map[string]any{"ref": r.String(), "consumers": c}, err
}

// blockSetup is a block's setup providers, or with provider that
// provider's steps.
func blockSetup(b block.Block, idx block.SetupIndex, provider string) (any, error) {
	if provider == "" {
		return map[string]any{"ref": b.Ref.String(), "providers": idx.Providers}, nil
	}
	if !slices.Contains(idx.Providers, provider) {
		return nil, refusal.New(refusal.ArgumentInvalid, "provider", "the block has no setup steps for "+provider+"; it has them for: "+strings.Join(idx.Providers, ", "))
	}
	return map[string]any{"ref": b.Ref.String(), "provider": provider, "steps": block.RedactSecrets(string(b.Files["docs/setup/"+provider+".md"]))}, nil
}

// blockTest runs the suite on the block a.ref pins or on the draft of the
// caller's plan a.intent_digest names, and starts the sandbox a asks for,
// always as an agent.
func blockTest(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, plans *blockPlans, a blockTestArgs) (*mcpsdk.CallToolResult, any, error) {
	opts := block.TestOptions{Sandbox: a.Sandbox, Approval: block.Approval{Agent: true}}
	var p block.Plan
	var err error
	switch {
	case (a.Ref == "") == (a.IntentDigest == ""):
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "ref", "name exactly one of ref (a published block) and intent_digest (the draft of a plan you made)")
	case a.IntentDigest != "":
		user, _ := callerOf(ctx, req)
		var ok bool
		if p, ok = plans.get(user, a.IntentDigest); !ok {
			return nil, nil, refusal.New(refusal.IntentRequired, "intent_digest", "no plan of yours has this intent digest here: plan the change with pacto_block_plan and pass its intentDigest")
		}
		if ctx, err = b.withCaller(ctx, p.Change, opts.Approval); err != nil {
			return nil, nil, err
		}
	}
	if ctx, err = b.sandboxOn(ctx, a); err != nil {
		return nil, nil, err
	}
	if ctx, opts.Live, err = b.liveOn(ctx, a); err != nil {
		return nil, nil, err
	}
	var rep block.Report
	if a.IntentDigest != "" {
		rep = b.Kernel.TestPlan(ctx, p, opts)
	} else {
		ref, err := b.visible(ctx, req, a.Ref)
		if err != nil {
			return nil, nil, err
		}
		rep = b.Kernel.Test(ctx, ref, opts)
	}
	r, err := jsonResult(rep)
	return r, nil, err
}

// liveOn is ctx with the cluster a's live test provisions on, and the live
// test it asks: binding, values and namespace go only with live, and a
// server with no cluster of the caller's own refuses one.
func (b *BlockMode) liveOn(ctx context.Context, a blockTestArgs) (context.Context, *block.LiveTest, error) {
	switch {
	case !a.Live && (a.Binding != "" || a.Values != nil || a.Namespace != ""):
		return ctx, nil, refusal.New(refusal.ArgumentInvalid, "live", "binding, values and namespace say how a live test provisions: add live")
	case !a.Live:
		return ctx, nil, nil
	case b.Live == nil:
		return ctx, nil, block.LiveNeedsLocalCredentials()
	case a.Binding != "" && a.Values != nil:
		return ctx, nil, refusal.New(refusal.ArgumentInvalid, "binding", "a live test takes its platform values from binding or values, not both")
	}
	ctx, err := b.Live(ctx)
	return ctx, &block.LiveTest{Binding: a.Binding, Values: a.Values, Namespace: a.Namespace}, err
}

// sandboxOn is ctx with the Stage a's sandbox lands on; stage and class
// go only with sandbox, and a server that starts no sandbox on a Stage
// refuses one.
func (b *BlockMode) sandboxOn(ctx context.Context, a blockTestArgs) (context.Context, error) {
	ns, name, ok := strings.Cut(a.Stage, "/")
	switch {
	case !a.Sandbox && (a.Stage != "" || a.Class != ""):
		return ctx, refusal.New(refusal.ArgumentInvalid, "sandbox", "stage and class say where and how a sandbox runs: add sandbox")
	case !a.Sandbox:
		return ctx, nil
	case !ok || ns == "" || name == "" || strings.Contains(name, "/"):
		return ctx, refusal.New(refusal.ArgumentInvalid, "stage", "name the Stage the sandbox runs on as <namespace>/<name>")
	case b.Sandbox == nil:
		return ctx, refusal.New(refusal.ExecuteNeedsStdio, "sandbox", "this server starts no sandbox, since it would propose it with its own cluster credentials: "+
			"start it with pacto mcp --transport stdio beside you, or with pacto block test --sandbox on your machine")
	}
	return b.Sandbox(ctx, ns, name, a.Class)
}

// blockCheck is block.Check over the values a gives the block a.ref pins.
func blockCheck(ctx context.Context, req *mcpsdk.CallToolRequest, bm *BlockMode, a blockCheckArgs) (*mcpsdk.CallToolResult, any, error) {
	ref, err := bm.visible(ctx, req, a.Ref)
	if err != nil {
		return nil, nil, err
	}
	refused, notes := bm.Kernel.CheckValues(ctx, ref, a.Values, a.Environments)
	notes = block.ForMCP(notes)
	if len(refused) > 0 {
		return refusalResult(&refused[0], map[string]any{"refusals": refused, "notes": notes}), nil, nil
	}
	r, err := jsonResult(map[string]any{"ref": a.Ref, "refusals": []refusal.Refusal{}, "notes": notes})
	return r, nil, err
}

// blockPlan plans a's change through the kernel and keeps the plan for
// pacto_block_publish.
func blockPlan(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, plans *blockPlans, a block.ChangeArgs) (*mcpsdk.CallToolResult, any, error) {
	user, _ := callerOf(ctx, req)
	if digest, _ := callArgs(req)["intent_digest"].(string); digest != "" {
		return planAgain(req, plans, user, digest)
	}
	c, err := a.Change()
	if err != nil {
		return nil, nil, planRefusal(err, req)
	}
	c.Registry = cmp.Or(c.Registry, b.Registry)
	if ctx, err = b.planCaller(ctx, req, c); err != nil {
		return nil, nil, planRefusal(err, req)
	}
	p, err := b.Kernel.PlanChange(ctx, c)
	view := blockPlanView{BlockPlanDoc: app.BlockPlanView(p, app.BlockCallerOf(ctx).Seen)}
	view.Notes = block.ForMCP(view.Notes) // MCP forms on an MCP call (unified audit R9-32)
	for i := range view.Next {
		// the agent's step over MCP is the tool call beside it, never the
		// CLI agent's command (unified audit R13-36, RC19)
		view.Next[i].Agent = ""
	}
	if err != nil {
		view.Next = nil // a refused plan's next step is its refusal's
	}
	if b.Drafts && err == nil && p.IntentDigest != "" {
		if err := b.asDraft(ctx, req, p, &view); err != nil {
			return nil, nil, err
		}
	}
	data, _ := json.Marshal(view) //nolint:errchkjson // a plan view always marshals
	m, _ := decodeAnswer(textResult(string(data)))
	answer := func(m map[string]any) *mcpsdk.CallToolResult {
		r, _ := jsonResult(m) //nolint:errcheck // decoded JSON always re-encodes
		return r
	}
	var refused *refusal.Refusal
	if err != nil {
		var ok bool
		if refused, ok = refusal.As(err); !ok {
			return nil, nil, err
		}
		refused = callerNext(refused, callArgs(req), p.Refusals...)
		answer = func(m map[string]any) *mcpsdk.CallToolResult { return refusalResult(refused, m) }
	} else if p.IntentDigest != "" {
		plans.put(user, p)
	}
	var keep func(map[string]any) *restCall // a plan with no intent digest is kept nowhere
	switch {
	case refused != nil:
		// A refused plan carries no intent digest (cold test r13 B2): the
		// same call with detail full answers it whole.
		keep = func(map[string]any) *restCall {
			return &restCall{Tool: "pacto_block_plan", Arguments: rest(callArgs(req), map[string]any{"detail": detailFull}).Arguments}
		}
	case p.IntentDigest != "":
		keep = func(whole map[string]any) *restCall {
			plans.putView(user, p.IntentDigest, whole)
			return &restCall{Tool: "pacto_block_plan", Arguments: map[string]any{"kind": a.Kind, "intent_digest": p.IntentDigest, "detail": detailFull}}
		}
	}
	return planWithin(req, m, answer, keep), nil, nil
}

// planCaller is ctx carrying the caller of a plan of c: refused when a
// drafts session's view of the fleet hides c.
func (b *BlockMode) planCaller(ctx context.Context, req *mcpsdk.CallToolRequest, c block.Change) (context.Context, error) {
	if b.Drafts {
		var err error
		if ctx, err = b.inView(ctx, req, c); err != nil {
			return ctx, err
		}
	}
	return b.withCaller(ctx, c, block.Approval{})
}

// planRefusal is err, a pacto_block_plan refusal, as callerNext words it;
// any other error as it is.
func planRefusal(err error, req *mcpsdk.CallToolRequest) error {
	if r, ok := refusal.As(err); ok {
		return callerNext(r, callArgs(req))
	}
	return err
}

// planArgs are the pacto_block_plan arguments a refusal's CLI flag path
// names under their own name.
var planArgs = []string{"kind", "name", "action", "registry", "version", "owner", "start", "language", "block", "values", "edit", "on_behalf_of", "origin"}

// callerNext is r, a pacto_block_plan refusal, at the argument its CLI flag
// path names, with a pacto_block_plan next step built from the caller's own
// arguments plus that argument when they lack it, never a template that
// ignores them (flow audit B16).
func callerNext(r *refusal.Refusal, args map[string]any, also ...refusal.Refusal) *refusal.Refusal {
	c := *r
	arg := strings.ReplaceAll(strings.TrimPrefix(c.Path, "--"), "-", "_")
	if !strings.HasPrefix(c.Path, "--") || !slices.Contains(planArgs, arg) {
		arg = ""
	} else {
		c.Path = arg
	}
	if c.Corrected {
		return &c // the kernel built the one corrected call, CLI and MCP alike (block.CallOf)
	}
	if fieldCodes[c.Code] && !strings.HasPrefix(c.MCP, "pacto_block_plan {") {
		return correctedCall(&c, args, also)
	}
	if !strings.HasPrefix(c.MCP, "pacto_block_plan ") || c.Subject != "" && c.Subject != args["name"] || otherKind(c.MCP, args) {
		return &c // a next step about another block, such as the gateway a route goes through, is its own call
	}
	call := maps.Clone(args)
	if _, ok := call[arg]; arg != "" && !ok {
		call[arg] = "<" + arg + ">"
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // <owner> reads as itself
	_ = enc.Encode(call)     //nolint:errchkjson // decoded JSON always re-encodes
	c.MCP = "pacto_block_plan " + strings.TrimSpace(b.String())
	return &c
}

// otherKind reports whether next, a pacto_block_plan call, plans another
// kind than the caller's call: the service an environment needs declared
// first is its own call, never the refused one again (unified audit R4-37).
func otherKind(next string, args map[string]any) bool {
	var call map[string]any
	_ = json.Unmarshal([]byte(strings.TrimPrefix(next, "pacto_block_plan ")), &call) //nolint:errcheck // a bare tool name holds no call
	kind, _ := call["kind"].(string)
	return kind != "" && kind != args["kind"]
}

// fieldCodes are the refusals about one field of the call, whose catalog
// next step names no call ("the same tool with a valid argument",
// pacto_check): their next step is the caller's own call with that field
// marked, never the refused call again (unified audit U20).
var fieldCodes = map[refusal.Code]bool{refusal.ArgumentInvalid: true, refusal.ParameterRequired: true}

// correctedCall is r with its next step the caller's call args with the
// field r's path names marked, and every other field of the same code in
// also (the plan's other refusals) marked too, so one answer names every
// missing value (unified audit U20): a field the call left out reads
// "<field>", one it gave reads "<a valid field>". A field under no
// argument of the call is a key of edit, as edit sets fields by path.
func correctedCall(r *refusal.Refusal, args map[string]any, also []refusal.Refusal) *refusal.Refusal {
	c := *r
	call := deepClone(args)
	var more []string
	for i, f := range append([]refusal.Refusal{*r}, also...) {
		if f.Code != r.Code || f.Path == "" || i > 0 && f.Path == r.Path {
			continue
		}
		if markField(call, f.Path) && i > 0 {
			more = append(more, f.Path)
		}
	}
	if len(more) > 0 {
		c.Message += "; also " + strings.Join(more, ", ")
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // <field> reads as itself
	_ = enc.Encode(call)     //nolint:errchkjson // decoded JSON always re-encodes
	c.MCP = "pacto_block_plan " + strings.TrimSpace(b.String())
	return &c
}

// markField sets the field path names in call to its placeholder; false
// when path names a whole tool (no field).
func markField(call map[string]any, path string) bool {
	if strings.HasPrefix(path, "pacto_") {
		return false
	}
	segs := strings.Split(path, ".")
	m := call
	if _, top := call[segs[0]]; !top && !slices.Contains(planArgs, segs[0]) {
		edit, _ := call["edit"].(map[string]any)
		if edit == nil {
			edit = map[string]any{}
			call["edit"] = edit
		}
		m, segs = edit, []string{path}
	}
	for len(segs) > 1 {
		if whole := strings.Join(segs, "."); m[whole] != nil {
			segs = []string{whole} // a key that holds the rest of the path whole, as edit's
			break
		}
		next, ok := m[segs[0]].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[segs[0]] = next
		}
		m, segs = next, segs[1:]
	}
	last := segs[len(segs)-1]
	if _, given := m[last]; given {
		m[last] = "<a valid " + path + ">"
	} else {
		m[last] = "<" + path + ">"
	}
	return true
}

// deepClone is a copy of m whose nested mappings are copies too.
func deepClone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			v = deepClone(sub)
		}
		out[k] = v
	}
	return out
}

// asDraft makes view the draft of plan p a draft server
// answers: stored when b stores drafts.
func (b *BlockMode) asDraft(ctx context.Context, req *mcpsdk.CallToolRequest, p block.Plan, view *blockPlanView) error {
	view.Draft = draftOf(ctx, req, p)
	if b.Pending != nil {
		return b.storeDraft(ctx, p, view)
	}
	return nil
}

// planAgain answers again, planning nothing, the plan of the caller's that
// pacto_block_plan answered cut to its cap under intent digest digest.
func planAgain(req *mcpsdk.CallToolRequest, plans *blockPlans, user, digest string) (*mcpsdk.CallToolResult, any, error) {
	whole, ok := plans.view(user, digest)
	if !ok {
		return nil, nil, refusal.New(refusal.IntentRequired, "intent_digest", "no plan of yours that pacto_block_plan cut to its cap has this intent digest here: plan the change again")
	}
	m := maps.Clone(whole)
	answer := func(m map[string]any) *mcpsdk.CallToolResult {
		r, _ := jsonResult(m) //nolint:errcheck // decoded JSON always re-encodes
		return r
	}
	return planWithin(req, m, answer, func(map[string]any) *restCall {
		return &restCall{Tool: "pacto_block_plan", Arguments: rest(callArgs(req), map[string]any{"detail": detailFull}).Arguments}
	}), nil, nil
}

// planWithin is plan answer m as answer builds it, within pacto_block_plan's
// cap from the budget table (detail full raises it). Over the cap the
// draft's files go first, the bulk of a wrapped draft, while its
// declarations, render, change, refusals and intent digest still say what a
// person approves; then whatever fitAnswer must leave out. capped says how
// large the answer was, what it left out and, below detail full, the call
// keep answers with the answer kept whole, none when keep is nil.
func planWithin(req *mcpsdk.CallToolRequest, m map[string]any, answer func(map[string]any) *mcpsdk.CallToolResult, keep func(map[string]any) *restCall) *mcpsdk.CallToolResult {
	full := callArgs(req)["detail"] == detailFull
	limit := fleet.Budgets().Defaults.AnswerBytes
	if full {
		limit = fleet.Budgets().Defaults.FullAnswerBytes
	}
	res := answer(m)
	if answerBytes(res) <= limit {
		return res
	}
	whole := maps.Clone(m)
	c := capped{Bytes: answerBytes(res), Cap: limit, Omitted: map[string]int{}}
	if files, ok := m["files"].(map[string]any); ok {
		delete(m, "files")
		c.Omitted["files"] = len(files)
		res = answer(m)
	}
	if answerBytes(res) > limit-cappedReserve(c.Omitted) {
		// ponytail: measured as a JSON answer (text and structure), which
		// over-counts a refusal's short text: it only leaves out more.
		probe, _ := jsonResult(m) //nolint:errcheck // decoded JSON always re-encodes
		fitted, more := fitAnswer(probe, limit, "")
		maps.Copy(c.Omitted, more)
		m, _ = decodeAnswer(fitted)
	}
	if !full && keep != nil {
		c.Rest = keep(whole)
	}
	m["capped"] = c
	return answer(m)
}

// blockPublish writes, as a draft for a.on_behalf_of, the plan the caller
// planned under a.intent_digest; a plan that needs a person writes nothing
// and answers the decision to prepare.
func blockPublish(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, plans *blockPlans, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
	if len(a.DiscardPreview)+len(a.ExtendPreview) > 0 {
		return blockDiscardPreview(ctx, b, a)
	}
	a.digestArg = "intent_digests"
	if a.Preview != nil && a.IntentDigest != "" {
		a.IntentDigests, a.IntentDigest, a.digestArg = []string{a.IntentDigest}, "", "intent_digest"
	}
	if (a.IntentDigest == "") == (len(a.IntentDigests) == 0) {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "intent_digest", "name exactly one of intent_digest (one plan) and intent_digests (several, published in order)")
	}
	if n := noteFrom(ctx); n != nil {
		n.changeSet = a.ChangeSet
	}
	if len(a.IntentDigests) > 0 {
		return blockPublishSet(ctx, req, b, plans, a)
	}
	user, _ := callerOf(ctx, req)
	p, ok := plans.get(user, a.IntentDigest)
	switch {
	case !ok:
		return nil, nil, refusal.New(refusal.IntentRequired, "intent_digest", "no plan of yours has this intent digest here: plan the change with pacto_block_plan and pass its intentDigest")
	case !refusal.PersonNamed(a.OnBehalfOf):
		// before a hold: a held plan is kept as a draft for the person too (R14-32, RC89)
		return refusalResult(onBehalfOfRequired(), nil), nil, nil
	case len(p.NeedsPerson) > 0:
		r, err := b.heldAnswer(ctx, req, p, false, a.OnBehalfOf)
		return r, nil, err
	}
	approval := block.Approval{Agent: true, OnBehalfOf: a.OnBehalfOf, ChangeSet: a.ChangeSet}
	ctx, err := b.withCaller(ctx, p.Change, approval)
	if err != nil {
		return nil, nil, err
	}
	ref, err := b.Kernel.Publish(ctx, p, approval)
	if held := (*block.HeldForPerson)(nil); errors.As(err, &held) {
		// the fresh plan needs a person the stored one did not name: held as the CLI holds it (R9-14)
		r, err := b.heldAnswer(ctx, req, held.Plan, false, a.OnBehalfOf)
		return r, nil, err
	}
	if r, ok := unsignedAgent(err, p); ok {
		// The person publishes the plan this answer carries (flow audit B14).
		doc := app.BlockPlanDoc{Kind: p.Kind, Name: p.Name, Change: p.Change, IntentDigest: p.IntentDigest}
		return refusalResult(r, map[string]any{"written": false, "plan": doc}), nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	ans := publishedAnswer(ctx, ref, p.Change.Name, a.OnBehalfOf)
	if ans["checkout"] == nil {
		b.acceptAnswer(ctx, req, ans, []block.Plan{p}, func(files string) string { return "pacto block publish " + files })
	}
	r, err := jsonResult(ans)
	return r, nil, err
}

// acceptAnswer adds to ans, the answer of a write that drafted plans ps in
// the registry, the one command the person runs to accept them
// (acceptCommand) and what follows (next), so every draft-writing answer
// says how it is accepted (cold test r15 C20): the engine's own command
// when it named one, else, on a server that keeps pending drafts, each
// plan kept as one (pacto block drafts lists it) and published with
// pacto block publish --pending, else person over the plans the answer
// carries, saved as plan-<i+1>.json.
func (b *BlockMode) acceptAnswer(ctx context.Context, req *mcpsdk.CallToolRequest, ans map[string]any, ps []block.Plan, person func(files string) string) {
	cmd, _ := ans["acceptCommand"].(string)
	onBehalfOf, _ := ans["onBehalfOf"].(string) // every draft-writing answer names the person it is for
	if cmd == "" && b.Pending != nil && !b.Drafts {
		var cmds []string
		var kept []map[string]any
		for _, p := range ps {
			k, err := b.keepPending(ctx, req, p, onBehalfOf)
			if err != nil {
				cmds = nil
				ans["pendingUnstored"] = "the drafts were not kept as pending drafts (" + err.Error() + "), so pacto block drafts does not list them"
				break
			}
			cmds, kept = append(cmds, k["publish"].(string)), append(kept, k)
		}
		if cmds != nil {
			cmd, ans["pending"] = strings.Join(cmds, " && "), kept
		}
	}
	if cmd == "" {
		cmd = "save plans[i] of this answer as plan-<i+1>.json, then run " + person(planFlags(len(ps)))
		ans["plans"] = planDocs(ps)
	}
	ans["acceptCommand"] = cmd
	ans["next"] = "nothing is published until the person runs acceptCommand, signed as them. " + block.RuleDeliver
}

// publishedAnswer is what an agent's publish of ref wrote: a draft outside a
// checkout, a checkout's folder or a draft in the registry.
func publishedAnswer(ctx context.Context, ref block.Ref, name, onBehalfOf string) map[string]any {
	if dir, ok := app.CheckoutDraftOf(ref); ok {
		// An agent never writes a checkout: its edit waits as a draft outside it (cold test r13 B2).
		return map[string]any{"written": true, "draft": true, "draftDir": dir, "checkout": name, "onBehalfOf": onBehalfOf,
			"next": app.CheckoutDraftNext(dir)}
	}
	if dir, ok := app.CheckoutDir(ref.Repo); ok {
		// A checkout edit wrote its folder (cold test r12 B7): the person pushes it.
		return map[string]any{"written": true, "checkout": dir, "version": ref.Version, "onBehalfOf": onBehalfOf,
			"next": "the person runs pacto publish " + dir + ", which signs and pushes the checkout"}
	}
	ans := map[string]any{"written": true, "draft": true, "ref": "oci://" + ref.String(), "onBehalfOf": onBehalfOf}
	if cmd := acceptCommand(ctx); cmd != "" {
		ans["acceptCommand"] = cmd
	}
	return ans
}

// acceptCommand is the exact command a person runs to accept the draft the
// engine just wrote under ctx's caller, a declaration's or an acceptance's;
// "" when the engine names none.
func acceptCommand(ctx context.Context) string {
	s := app.BlockCallerOf(ctx).Seen
	switch {
	case s == nil:
		return ""
	case s.Declared != nil:
		return s.Declared.Plan.AcceptCLI
	case s.Accepted != nil:
		return s.Accepted.AcceptCLI
	}
	return ""
}

// blockPublishSet publishes the plans a.IntentDigests name one by one, in
// dependency order (block.PublishSet), as drafts under one change set: every
// plan is read first, and an unknown one, or one that needs a person,
// writes nothing.
func blockPublishSet(ctx context.Context, req *mcpsdk.CallToolRequest, b *BlockMode, plans *blockPlans, a blockPublishArgs) (*mcpsdk.CallToolResult, any, error) {
	if !refusal.PersonNamed(a.OnBehalfOf) {
		return refusalResult(onBehalfOfRequired(), nil), nil, nil
	}
	set := cmp.Or(a.ChangeSet, block.NewChangeSet()) // the schema's pattern checked a.ChangeSet
	ps, held, err := b.reviewedPlans(ctx, req, plans, a.IntentDigests, a.Preview != nil, a.OnBehalfOf)
	if held != nil || err != nil {
		return held, nil, err
	}
	approval := block.Approval{Agent: true, OnBehalfOf: a.OnBehalfOf, ChangeSet: set}
	if n := noteFrom(ctx); n != nil {
		n.changeSet = set
	}
	if a.Preview != nil {
		return blockPreview(ctx, req, b, ps, a, approval)
	}
	var failed error
	steps, err := block.PublishSet(ps, a.ResumeFrom, firstFailure(b.publishDraft(ctx, approval), &failed))
	if err != nil {
		return nil, nil, err
	}
	ans := map[string]any{"changeSet": set, "steps": block.Drafted(steps), "draft": true, "onBehalfOf": a.OnBehalfOf}
	person := func(files string) string { return "pacto block publish " + files + " --change-set " + set }
	if failed == nil {
		b.acceptAnswer(ctx, req, ans, ps, person)
	}
	return setResult(ans, failed, a.digestArg, ps, person)
}

// firstFailure is publish recording in *failed the first error a step of a
// set answered.
func firstFailure(publish func(int, block.Plan) (block.Ref, error), failed *error) func(int, block.Plan) (block.Ref, error) {
	return func(i int, p block.Plan) (block.Ref, error) {
		r, err := publish(i, p)
		if *failed == nil {
			*failed = err
		}
		return r, err
	}
}

// setResult answers ans, what an ordered publish, a preview, an extend or
// a discard wrote, by the one rule a single publish answers by: a step that
// failed makes the call an error, its refusal with ans beside it. A step
// refused because this server holds no signer an agent may use names the
// command a person runs for the whole call (person, given the --plan flags
// of the reviewed plans, which the answer carries to save) and the reviewed
// intent digests, which a preview's derived steps do not carry (cold test
// r11 B6).
func setResult(ans map[string]any, stepErr error, path string, reviewed []block.Plan, person func(files string) string) (*mcpsdk.CallToolResult, any, error) {
	if stepErr == nil {
		r, err := jsonResult(ans)
		return r, nil, err
	}
	r, ok := refusal.Of(stepErr)
	if !ok {
		r = failed("pacto_block_publish", stepErr.Error())
	}
	if r.Code == refusal.SignerUnavailable {
		r = unsignedSet(path, reviewed, person)
	}
	if !wroteAny(ans) {
		steps, ok := ans["steps"]
		delete(ans, "steps")
		ans = map[string]any{"written": false, "wouldCreate": ans}
		if ok {
			ans["steps"] = steps // how each step ended is no draft value
		}
	}
	if len(reviewed) > 0 {
		ans["plans"] = planDocs(reviewed)
	}
	return refusalResult(r, ans), nil, nil
}

// wroteAny reports whether a step of ans, a refused set's answer, wrote
// anything. One that wrote nothing keeps what it would have created under
// wouldCreate (cold test r14 C22), so no draft, environment, expiry or URL
// reads as live.
func wroteAny(ans map[string]any) bool {
	steps, _ := ans["steps"].([]block.PublishStep)
	if pv, ok := ans["preview"].(block.Preview); ok {
		steps = pv.Steps
	}
	return slices.ContainsFunc(steps, func(s block.PublishStep) bool {
		return s.Status == block.StepDrafted || s.Status == block.StepPublished
	})
}

// unsignedSet is the refusal of a set no step of which could be signed
// here, refused at path, the argument the call named them by: nothing was
// written, and a person runs person over the reviewed plans saved as
// plan-1.json and on.
func unsignedSet(path string, reviewed []block.Plan, person func(files string) string) *refusal.Refusal {
	digests := make([]string, len(reviewed))
	for i, p := range reviewed {
		digests[i] = p.IntentDigest
	}
	const why = "nothing was written: this server holds no signer an agent may use, so "
	if len(reviewed) == 0 { // an extend or a discard names revisions, not plans
		out := refusal.New(refusal.SignerUnavailable, path, why+"the change to these preview revisions waits for a person, who runs it signed as them").WithCLI(person(""))
		out.MCP = ""
		return out
	}
	out := refusal.New(refusal.SignerUnavailable, path, why+"the reviewed plans "+
		"(intent "+strings.Join(digests, ", ")+") wait for a person, who runs them signed as them. Their intent digests are unchanged; "+
		"a preview plans each change again with its environment added, so its own steps carry digests of their own").
		WithCLI("save plans[i] of this answer as plan-<i+1>.json, then run " + person(planFlags(len(reviewed))))
	out.MCP = "" // no tool of this server signs for a person
	return out
}

// planDocs are plans as pacto block plan -o json prints them, the files a
// person saves for --plan.
func planDocs(ps []block.Plan) []app.BlockPlanDoc {
	docs := make([]app.BlockPlanDoc, len(ps))
	for i, p := range ps {
		docs[i] = app.BlockPlanDoc{Kind: p.Kind, Name: p.Name, Change: p.Change, IntentDigest: p.IntentDigest}
	}
	return docs
}

// reviewedPlans are the plans digests name, every one read first: an
// unknown one is refused, and one that needs a person answers the decision
// to prepare (held) and nothing is written.
func (b *BlockMode) reviewedPlans(ctx context.Context, req *mcpsdk.CallToolRequest, plans *blockPlans, digests []string, preview bool, onBehalfOf string) ([]block.Plan, *mcpsdk.CallToolResult, error) {
	user, _ := callerOf(ctx, req)
	ps := make([]block.Plan, len(digests))
	for i, d := range digests {
		p, ok := plans.get(user, d)
		switch {
		case !ok:
			return nil, nil, refusal.New(refusal.IntentRequired, "intent_digests["+strconv.Itoa(i)+"]", "no plan of yours has intent digest "+d+" here: plan the change with pacto_block_plan and pass its intentDigest")
		case len(p.NeedsPerson) > 0:
			r, err := b.heldAnswer(ctx, req, p, preview, onBehalfOf)
			return nil, r, err
		}
		ps[i] = p
	}
	return ps, nil, nil
}

// publishDraft publishes each plan of a set as a draft under approval.
func (b *BlockMode) publishDraft(ctx context.Context, approval block.Approval) func(int, block.Plan) (block.Ref, error) {
	return func(_ int, p block.Plan) (block.Ref, error) {
		ctx, err := b.withCaller(ctx, p.Change, approval)
		if err != nil {
			return block.Ref{}, err
		}
		ref, err := b.Kernel.Publish(ctx, p, approval)
		if r, ok := unsignedAgent(err, p); ok {
			return ref, r
		}
		return ref, err
	}
}

// unsignedAgent is err, a publish the engine refused because an agent holds
// no signer here (BlockSignatureUnverified at --sign-key), as a refusal of
// its own: nothing was written, and a person publishes plan p with the
// command it names (flow audit B14).
func unsignedAgent(err error, p block.Plan) (*refusal.Refusal, bool) {
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.BlockSignatureUnverified || r.Path != "--sign-key" {
		return nil, false
	}
	out := refusal.New(refusal.SignerUnavailable, "intent_digest", "nothing was written: this server holds no signer an agent may use, so the "+
		string(p.Kind)+" change "+p.Name+" (intent "+p.IntentDigest+") waits for a person, who publishes it signed as them").
		WithCLI("save the plan (kind, name, change and intentDigest) as plan.json, then run pacto block publish --plan plan.json")
	out.MCP = "" // no tool of this server signs for a person
	return out, true
}

// prepareDecision is the text an agent hands the person a plan needs: what
// the change is, the codes that need them and the command they run. It
// never performs the step.
func prepareDecision(p block.Plan, preview bool, n refusal.Next) string {
	codes := make([]string, len(p.NeedsPerson))
	for i, c := range p.NeedsPerson {
		codes[i] = string(c)
	}
	// the one command a person publishes a held plan with, never a name and
	// --intent alone, which plans a different change (unified audit R5-35);
	// a pending draft that holds the plan names its own command, the one
	// pending.publish names (R8-32)
	run := n.PublishCommand()
	if n.Pending == "" {
		run += " over plans[0] of this answer saved as plan.json"
	}
	if preview && n.Pending == "" { // the person tries what the agent asked to try (cold test r14)
		run = "pacto block preview --plan plan.json over plans[0] of this answer saved as plan.json"
	}
	return "Prepare this decision for a person; do not perform it. The " + string(p.Kind) + " change " + p.Name + " (intent " + p.IntentDigest +
		") needs a person for: " + strings.Join(codes, ", ") + ". Show them the plan's declarations and ask them to run " + run + "."
}

// heldAnswer is the answer to a publish or preview of plan p that needs a
// person: nothing is published, and the person's decision is prepared with
// the plan they run it over. On a server that stores pending drafts the
// plan is also kept as one (cold test r14), so the held write outlives the
// agent's session, as a dashboard proposal does: the person publishes it
// with pacto block publish --pending. A drafts server found the draft its
// plan answer stored. The answer says written true whenever a pending draft
// holds the plan (unified audit R8-32: it said written false beside the
// draft pacto_block_drafts lists), and prepareDecision names the same
// command pending.publish does.
func (b *BlockMode) heldAnswer(ctx context.Context, req *mcpsdk.CallToolRequest, p block.Plan, preview bool, onBehalfOf string) (*mcpsdk.CallToolResult, error) {
	ans := map[string]any{"written": false, "published": false, "needsPerson": p.NeedsPerson, "plans": planDocs([]block.Plan{p})}
	var n refusal.Next
	switch {
	case b.Pending != nil && !b.Drafts:
		if kept, err := b.keepPending(ctx, req, p, onBehalfOf); err != nil {
			ans["pendingUnstored"] = "the plan was not kept as a pending draft (" + err.Error() + "): it lasts as long as this session"
		} else {
			ans["pending"], n.Pending = kept, kept["publish"].(string)
		}
	case b.Pending != nil: // a drafts server stored the plan when it answered it
		if kept := b.storedPending(ctx, req, p); kept != nil {
			ans["pending"], n.Pending = kept, kept["publish"].(string)
		}
	}
	ans["written"] = n.Written()
	if n.Written() {
		ans["writes"] = "a pending draft (pacto_block_drafts lists it); nothing is published until a person runs pending.publish"
	}
	ans["prepareDecision"] = prepareDecision(p, preview, n)
	return jsonResult(ans)
}

// storedPending is the pending draft of the caller that holds plan p, as
// keepPending names one, nil when the store lists none (or cannot be read).
func (b *BlockMode) storedPending(ctx context.Context, req *mcpsdk.CallToolRequest, p block.Plan) map[string]any {
	all, _ := b.Pending.List(ctx) // an unread store names no draft
	author, _ := callerOf(ctx, req)
	for _, d := range all {
		if d.IntentDigest == p.IntentDigest && d.Author == author {
			return b.keptOf(d)
		}
	}
	return nil
}

// keptOf is pending draft d as an answer names it: its id, repository,
// expiry and the command that publishes it.
func (b *BlockMode) keptOf(d blockdraft.Draft) map[string]any {
	return map[string]any{"id": d.ID, "repository": b.Pending.Repository, "expiresAt": d.ExpiresAt,
		"publish": blockdraft.AcceptCommand(b.Pending.Registry, d)}
}

// keepPending keeps plan p as a pending draft of the caller, the record
// pacto block drafts lists and pacto block publish --pending publishes.
func (b *BlockMode) keepPending(ctx context.Context, req *mcpsdk.CallToolRequest, p block.Plan, onBehalfOf string) (map[string]any, error) {
	d, err := b.putPending(ctx, req, p, "", "", onBehalfOf)
	if err != nil {
		return nil, err
	}
	return b.keptOf(d), nil
}

// putPending stores plan p as a pending draft of the caller, a reviewed
// plan of the preview whose environment is preview ("" for none) started
// with flags (blockdraft.PreviewFlags), written for the person onBehalfOf.
func (b *BlockMode) putPending(ctx context.Context, req *mcpsdk.CallToolRequest, p block.Plan, preview, flags, onBehalfOf string) (blockdraft.Draft, error) {
	author, source := callerOf(ctx, req)
	return b.Pending.Put(ctx, blockdraft.Draft{Kind: p.Kind, Name: p.Name, Change: p.Change, IntentDigest: p.IntentDigest,
		Author: author, AuthorSource: source, ActorClass: ActorAgent, OnBehalfOf: onBehalfOf, Preview: preview, PreviewFlags: flags})
}

// inView is ctx carrying the caller's view of the fleet (ViewSnapshot),
// refusing change c, as a missing block, when a block it pins or the
// published block it changes with no start lies outside that view. A pinned
// block of a catalog kind under the installation's registry is in it, as
// pacto_block_list lists it. An installation's own documents (a ladder, a
// gate, settings) are no one's block, so every caller plans them.
func (b *BlockMode) inView(ctx context.Context, req *mcpsdk.CallToolRequest, c block.Change) (context.Context, error) {
	if b.view == nil {
		return ctx, nil
	}
	q, err := b.view(ctx, req)
	if err != nil {
		return ctx, err
	}
	scope := q.BundleRepos()
	lq := block.ListQuery{Visible: scope, Registry: b.Registry}
	for _, r := range blockdraft.PinnedRefs(c) {
		if b.Kernel.Visible(ctx, lq, r) {
			scope[r.Repo] = true
		}
	}
	switch blockdraft.Outside(c, scope) {
	case "block":
		return ctx, blockNotFound("block", "no block with this reference in your view of the fleet"+q.PartialViewNote())
	case "name":
		return ctx, blockNotFound("name", "no "+string(c.Kind)+" "+c.Name+" in your view of the fleet"+q.PartialViewNote())
	}
	return context.WithValue(ctx, viewSnapshotKey{}, q.Snapshot()), nil
}

// withCaller is ctx with what the planners read of the caller for c.
func (b *BlockMode) withCaller(ctx context.Context, c block.Change, a block.Approval) (context.Context, error) {
	if b.Caller == nil {
		return ctx, nil
	}
	return b.Caller(ctx, c, a)
}

// onBehalfOfRequired refuses a draft that names nobody it is written for,
// as the kernel's publish refuses it on every surface.
func onBehalfOfRequired() *refusal.Refusal { return block.OnBehalfOfRequired() }
