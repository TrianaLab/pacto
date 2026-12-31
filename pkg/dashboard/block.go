package dashboard

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// BlockView is one building block as the block routes answer it.
type BlockView struct {
	Kind      string        `json:"kind" doc:"The block's kind, such as service, offering or golden-path"`
	Name      string        `json:"name" doc:"The name consumers know the block by"`
	Label     string        `json:"label,omitempty" doc:"For a gate block (kind policy): the gate as every sentence names it, its type's one name and its own name only when a person gave it one (facts.GateLabel)"`
	Ref       string        `json:"ref" doc:"The block's reference, repo:version@digest"`
	Origin    string        `json:"origin,omitempty" doc:"Where the block's draft came from: authored, inferred, wrapped, catalog or imported"`
	Signer    string        `json:"signer,omitempty" doc:"Who signed the block, set only when its signature verified"`
	Catalog   string        `json:"catalog,omitempty" doc:"With source catalogs: the catalog the entry is listed in"`
	Publisher string        `json:"publisher,omitempty" doc:"With source catalogs: who signed the entry, when a signature names someone"`
	Trust     string        `json:"trust,omitempty" doc:"With source catalogs: trusted when blocks.publishers trusts the entry's publisher, else the code that would hold its import"`
	Verdict   string        `json:"publisherVerdict,omitempty" doc:"With source catalogs: the publisher's own suite verdict, shown and never used"`
	Produces  []BlockOutput `json:"produces,omitempty" doc:"What the block produces"`
	Requires  []BlockNeed   `json:"requires,omitempty" doc:"What the block needs from elsewhere"`
	Setup     []string      `json:"setup,omitempty" doc:"The providers the block has setup steps for"`
	// RendersOn is where an offering's claims render, from its producers
	// file; absent for a block that ships none.
	RendersOn string `json:"rendersOn,omitempty" enum:"workload,control-plane" doc:"For an offering with a producers file: where its claims render, the consumer's cluster (workload) or the hub (control-plane)"`
	// Values is also an agent access document's identities, tools and
	// Values is also an agent access document's identities, tools and
	// namespaces, a placement's environment and target, and a platform map's
	// environments, the offerings each offers, and its ladders (block.Block.Values).
	Values map[string]any `json:"values,omitempty" doc:"The document's values: a settings declaration's in the settings history, an agent access document's, a placement's environment and target (a cluster, a namespace or an environment offering pinned by digest) in a placement listing, or a platform map's (kind ladder): its environments with the offerings each offers, and its ladders"`
}

// BlockOutput is one thing a block produces.
type BlockOutput struct {
	Kind string `json:"kind" doc:"interface, capability or connection key"`
	Name string `json:"name"`
}

// BlockNeed is one thing a block needs from elsewhere.
type BlockNeed struct {
	Kind      string `json:"kind" doc:"dependency, external or configuration"`
	Name      string `json:"name"`
	Ref       string `json:"ref,omitempty" doc:"The OCI reference of a required block"`
	Readiness string `json:"readiness,omitempty" doc:"The claim that checks an external requirement once it is set up"`
	// Environments are, for a producer an offering names, the environments
	// it makes the offering in; none for every one.
	Environments []string `json:"environments,omitempty" doc:"For a producer: the environments it makes the offering in; absent for every one"`
	Observed     string   `json:"observed,omitempty" doc:"For a producer a detection observed: the detection; Pacto never installs it"`
}

func blockViewOf(b block.Block) BlockView {
	p := b.Provenance
	v := BlockView{Kind: string(b.Kind), Name: b.Name, Ref: b.Ref.String(), Origin: string(p.Origin), Signer: p.Signer,
		Catalog: p.Catalog, Publisher: p.Publisher, Trust: p.Trust, Verdict: p.Verdict}
	for _, o := range b.Produces {
		v.Produces = append(v.Produces, BlockOutput{Kind: o.Kind, Name: o.Name})
	}
	for _, r := range b.Requires {
		v.Requires = append(v.Requires, BlockNeed{Kind: r.Kind, Name: r.Name, Ref: r.Ref, Readiness: r.Readiness, Environments: r.Environments, Observed: r.Observed})
	}
	if f, ok := b.Files[block.ProducersFile]; ok {
		bind, _ := producer.ParseBinding(f) // the kernel read the file when it resolved the block
		v.RendersOn = bind.RendersOn
	}
	v.Values = b.Values()
	if t, ok := v.Values["type"].(string); ok && b.Kind == block.KindPolicy {
		v.Label = facts.GateLabel(b.Name, t)
	}
	return v
}

type blockListInput struct {
	Kind         string `query:"kind" maxLength:"64" doc:"List only blocks of this kind; placement lists each placement's newest declaration with its values"`
	Registry     string `query:"registry" maxLength:"512" doc:"The registry whose organization index is listed, as host/path; the dashboard's when empty"`
	Source       string `query:"source" enum:"installation,catalogs" doc:"Where to list from: the organization index (installation, the default) or the catalogs the installation reads"`
	Touched      bool   `query:"touched" doc:"List the objects Pacto touches instead of blocks; a local dashboard only, since they are read with its own cluster credentials"`
	Relation     string `query:"relation" enum:"managed,adopted,wrapped,observed" doc:"With touched, list only objects of this relation"`
	Q            string `query:"q" maxLength:"253" doc:"Keep only the blocks or objects whose name holds this text, ignoring case"`
	Environment  string `query:"environment" maxLength:"253" doc:"With touched, keep only the objects of this environment"`
	Installation string `query:"installation" maxLength:"253" doc:"With touched, list the objects of this installation; another installation's objects are not read yet, which partial says"`
	Cursor       string `query:"cursor" maxLength:"4096" doc:"nextCursor of the previous page, with the same arguments"`
	PageSize     int    `query:"pageSize" minimum:"0" maximum:"500" doc:"Blocks per page (0 = 50; one page holds at most 50)"`
}

// BlockList is one page of the blocks a registry's organization index
// holds.
type BlockList struct {
	Blocks      []BlockView `json:"blocks" doc:"The blocks of this page you may see"`
	NextCursor  string      `json:"nextCursor,omitempty" doc:"The cursor of the next page; absent on the last"`
	Partial     string      `json:"partial,omitempty" doc:"Why the page may miss blocks; absent when the index was read whole"`
	AsOf        string      `json:"asOf,omitempty" doc:"With source catalogs: when the catalogs were read (RFC 3339)"`
	Limitations []string    `json:"limitations,omitempty" doc:"With source catalogs: each catalog left out and why"`
	Hidden      int         `json:"hidden" doc:"Blocks of this page your view of the fleet hides: counted, never named"`
	Pinned      bool        `json:"pinned" doc:"Always false: the index is read live, so a page can shift when it changes"`
	// Objects is the page of touched objects, with touched.
	Objects []block.TouchedObject `json:"objects,omitempty" doc:"With touched: the objects Pacto touches on this page, each with its relation"`
}

type blockListOutput struct{ Body BlockList }

type blockConnectionInput struct {
	Offering      string   `query:"offering" required:"true" minLength:"1" maxLength:"253" doc:"The offering's name in your view of the fleet"`
	Environment   string   `query:"environment" maxLength:"253" doc:"The environment whose adapter gives the connection; the default environment when absent"`
	Service       string   `query:"service" maxLength:"253" doc:"The consuming service; with configuration, the Secret answers the name its claim gets"`
	Configuration string   `query:"configuration" maxLength:"253" doc:"The service's configuration that claims the offering; with service, the Secret answers the name its claim gets and each key the variable it lands in"`
	Certificates  []string `query:"certificates" maxItems:"20" doc:"Each certificate on the claim, as name:host (comma-separated): the answer carries what each changes in the workload (pkg/prereq TLSOf), the variables the WorkloadNeedsTls prerequisite names"`
}

// connectionFor is what a claim of the offering in gives the workload,
// with the Secret named as the promoter names the claim of in.Configuration
// by in.Service (delivery.ResourceName), known before anything is created,
// and each key's variable as the promoter names it (delivery.EnvName). A
// service the fleet does not hold yet is named with no domain.
func connectionFor(q *fleet.Query, in *blockConnectionInput) fleet.OfferingConnection {
	c := q.OfferingConnection(in.Offering, in.Environment)
	target := cmp.Or(in.Configuration, in.Offering)
	for _, x := range in.Certificates {
		if cert, host, ok := strings.Cut(x, ":"); ok && cert != "" && host != "" {
			c.TLS = append(c.TLS, prereq.TLSOf(cert, host, target, in.Offering))
		}
	}
	if in.Service == "" || in.Configuration == "" {
		return c
	}
	domain := ""
	if s, err := q.LookupService(in.Service); err == nil {
		domain = s.Domain
	}
	c.Secret = strings.ReplaceAll(c.Secret, producer.SecretNamePlaceholder, delivery.ResourceName(domain, in.Service, in.Configuration, in.Environment))
	for i := range c.Keys {
		c.Keys[i].Env = delivery.EnvName(in.Configuration, c.Keys[i].Key)
		c.Keys[i].Example = prereq.Example(c.Keys[i].Key, in.Offering, in.Configuration)
	}
	return c
}

type blockGetInput struct {
	Ref      string `query:"ref" required:"true" maxLength:"1024" doc:"The block's reference, oci://repo:version@digest"`
	Detail   string `query:"detail" enum:"schema,input_schema,setup,code,graph,suite,install,consumers,history" doc:"The one view to answer; the summary when absent"`
	Provider string `query:"provider" maxLength:"64" doc:"With detail setup: the provider whose setup steps to answer"`
	Cluster  string `query:"cluster" maxLength:"253" doc:"With detail install: the one member to read"`
	Path     string `query:"path" maxLength:"512" doc:"With detail schema: the field to explain and the fields under it"`
	Cursor   string `query:"cursor" maxLength:"4096" doc:"With detail schema, consumers or history: the next page, as its next gave it, with the same ref, detail and path"`
	Limit    int    `query:"limit" minimum:"0" maximum:"500" doc:"With detail schema, consumers or history: the most entries per page (0 = the default)"`
}

// BlockDetail is one block: its summary, or the one view detail names.
type BlockDetail struct {
	BlockView
	Schema       map[string]any         `json:"schema,omitempty" doc:"With detail schema: the block's closed parameters, tiers included"`
	InputSchema  map[string]any         `json:"inputSchema,omitempty" doc:"With detail input_schema: the JSON Schema of the values a consumer sends, every sensitive value a Secret reference"`
	InputSlots   []schemax.Slot         `json:"inputSlots,omitempty" doc:"With detail input_schema: the fields of the input schema that name another block (a need or a use), so no reader reads the schema's keywords"`
	Provider     string                 `json:"provider,omitempty" doc:"With detail setup and a provider: the provider"`
	Steps        string                 `json:"steps,omitempty" doc:"With detail setup and a provider: its setup steps, as Markdown"`
	AgentPrompt  string                 `json:"agentPrompt,omitempty" doc:"With detail setup and a provider: the prompt that has an agent do the steps"`
	Readiness    []string               `json:"readiness,omitempty" doc:"With detail setup and a provider: the readiness claims that check the setup once done"`
	Declarations string                 `json:"declarations,omitempty" doc:"With detail code: the block's declarations as published"`
	Suite        []contract.Check       `json:"suite,omitempty" doc:"With detail suite: the block's own checks"`
	SchemaFields *block.SchemaDetail    `json:"schemaFields,omitempty" doc:"With detail schema: one page of field details from the kind's schema at the block's version"`
	Install      *block.InstallDetail   `json:"install,omitempty" doc:"With detail install, for a producer: per member, whether it holds it, what installing it takes and its cloud identity, never a credential"`
	Consumers    *block.ConsumersDetail `json:"consumers,omitempty" doc:"With detail consumers: one page of who uses any revision of the block; one outside your view is counted, never named"`
	History      *block.HistoryDetail   `json:"history,omitempty" doc:"With detail history: one page of the block's published versions with their digests, newest first"`
	// Needs and Serves are, in the summary, the sibling configurations the
	// block's schema needs and the names its interface serves: what a
	// catalog card lists for any offering, starter or user-made.
	Needs  []block.Need              `json:"needs,omitempty" doc:"In the summary: each sibling configuration the block's schema needs, by path and offering"`
	Serves []contract.InterfaceServe `json:"serves,omitempty" doc:"In the summary: each name the block's interface serves, with protocol, port, the need that routes it and the path of its allow list"`
	Rows   []string                  `json:"rows,omitempty" doc:"In the summary: what it needs and serves, in the words its card and page say (block.SummaryRows)"`
	// Cost is, in the summary, what an instance costs per environment.
	Cost map[string]producer.CostSummary `json:"cost,omitempty" doc:"In the summary: per environment (* for every environment no override names), where an instance runs, whether it fits a free tier and each class's price"`
}

type blockGetOutput struct{ Body BlockDetail }

// BlockCheckInput is the values a consumer gives one block.
type BlockCheckInput struct {
	Ref          string                    `json:"ref" minLength:"1" maxLength:"1024" doc:"The block's reference, oci://repo:version@digest"`
	Values       map[string]any            `json:"values,omitempty" doc:"The values set once"`
	Environments map[string]map[string]any `json:"environments,omitempty" doc:"Per environment, the values set there"`
}

// BlockCheck is the verdict on a consumer's values: one refusal per
// mistake, each with its code and field.
type BlockCheck struct {
	Ref      string            `json:"ref"`
	Refusals []refusal.Refusal `json:"refusals" doc:"One per mistake, each with its catalog code, its field and the closest value the block accepts; empty when the values fit"`
	Notes    []block.Note      `json:"notes,omitempty" doc:"One per field the check could not judge, such as a field closed against an installation list it did not read: never a pass"`
}

type blockCheckInput struct{ Body BlockCheckInput }

type blockCheckOutput struct{ Body BlockCheck }

// BlockTestInput names the block whose conformance suite runs: a
// published one, or the draft of a change a person planned.
type BlockTestInput struct {
	Ref          string            `json:"ref,omitempty" maxLength:"1024" doc:"The block's reference, oci://repo:version@digest; or change and intentDigest"`
	Change       *BlockChangeInput `json:"change,omitempty" doc:"With intentDigest: the change you planned with POST /api/block/plan, whose draft is tested"`
	IntentDigest string            `json:"intentDigest,omitempty" maxLength:"128" doc:"The intentDigest of the plan you reviewed: a plan that moved since fails the first check"`
	Live         bool              `json:"live,omitempty" doc:"An adapter's live leg provisions with the caller's own kube credentials, so the dashboard never runs it: true answers LiveTestNeedsLocalCredentials (run pacto block test --live on your machine)"`
}

// BlockReport is the conformance suite's verdict on one block.
type BlockReport struct {
	Ref     string             `json:"ref"`
	Verdict string             `json:"verdict" enum:"passed,failed,incomplete" doc:"failed when a check failed, incomplete when one did not run, passed only when every check ran and passed"`
	Checks  []BlockReportCheck `json:"checks"`
}

// BlockReportCheck is one suite check's verdict.
type BlockReportCheck struct {
	Check    int               `json:"check"`
	Name     string            `json:"name"`
	Verdict  string            `json:"verdict" enum:"passed,failed,not run"`
	Refusals []refusal.Refusal `json:"refusals,omitempty"`
}

type blockTestInput struct{ Body BlockTestInput }

type blockTestOutput struct{ Body BlockReport }

// BlockWriter plans and publishes building-block changes for the person
// behind a request, through the same kernel pacto block and the
// pacto_block_* tools call. w is the subject in the viewer's view the
// change starts from (BlockChangeInput.ServiceKey), nil when the request
// names none.
type BlockWriter interface {
	// Plan is what change c would publish and the ticket that starts the
	// person's signing login for it ("" when the publish signs nothing);
	// it writes nothing.
	Plan(r *http.Request, w *DeclareWorkload, c block.Change) (block.Plan, string, error)
	// Publish writes plan p, bound to the intent digest the person
	// reviewed: a draft on their behalf (draft true) or signed by their
	// fresh login. changeSet, when set, groups the publish with the others
	// of one action in its audit record.
	Publish(r *http.Request, w *DeclareWorkload, p block.Plan, changeSet string) (ref block.Ref, draft bool, err error)
	// Test runs the conformance suite on the draft plan p would publish,
	// planned again for the person; it writes nothing.
	Test(r *http.Request, w *DeclareWorkload, p block.Plan) (block.Report, error)
	// PlanPending plans c, the change of a pending agent draft, again for
	// the person as pacto block plan plans it, whatever its kind, and the
	// ticket that starts their signing login ("" when the publish signs
	// nothing); it writes nothing.
	PlanPending(r *http.Request, c block.Change) (block.Plan, string, error)
	// PublishPending publishes the pending draft plan p for the person as
	// pacto block publish --pending does, whatever its kind, bound to the
	// draft's intent digest: a draft on their behalf (draft true) or signed
	// by their fresh login.
	PublishPending(r *http.Request, p block.Plan) (ref block.Ref, draft bool, err error)
}

// BlockAttachments is what may attach to what in the caller's view.
type BlockAttachments struct {
	Pairs []fleet.AttachPair `json:"pairs" nullable:"false"`
}

// BlockAccept is one dependency range a change accepts.
type BlockAccept struct {
	Field string `json:"field,omitempty" maxLength:"253" doc:"The dependency; empty accepts every proposed range"`
	Range string `json:"range,omitempty" maxLength:"128" doc:"The range accepted; the proposed one when empty"`
}

// BlockAcceptVulnerability is one vulnerability a service owner accepts
// until a date.
type BlockAcceptVulnerability struct {
	ID    string `json:"id" maxLength:"128" doc:"The vulnerability, such as CVE-2026-0001; an empty one is the plan's refusal"`
	Until string `json:"until,omitempty" maxLength:"10" doc:"The last day the exception covers, YYYY-MM-DD, after today and at most 30 days ahead; none on a withdrawal"`
	// Reason has no minLength: an empty reason is the plan's own refusal
	// (validation.ReasonRefusal), said in words at the reason field, never the
	// schema validator's "expected length >= 1" at the body key.
	Reason   string `json:"reason" maxLength:"500" doc:"Why the vulnerability is accepted, or why the exception is withdrawn; an empty one is the plan's refusal"`
	Withdraw bool   `json:"withdraw,omitempty" doc:"Withdraw the exception the newest published version holds for the vulnerability instead: the newest record wins"`
}

// BlockChangeInput is one change of a building block, as pacto block plan
// and pacto_block_plan take it.
type BlockChangeInput struct {
	Kind                string                    `json:"kind" maxLength:"64" doc:"The block's kind, such as service, offering or golden-path; an empty one is the plan's refusal"`
	Name                string                    `json:"name,omitempty" maxLength:"253" doc:"The block's name"`
	Action              string                    `json:"action,omitempty" enum:"create,edit,delete,retire" doc:"What the change does to the block; edit when empty. create makes a new block: a data source whose name another holds is refused with NameTaken"`
	Registry            string                    `json:"registry,omitempty" maxLength:"512" doc:"The registry the block is published under: the dashboard's (the default) or a path below it"`
	Version             string                    `json:"version,omitempty" maxLength:"64" doc:"The version published, MAJOR.MINOR.PATCH above the newest"`
	Owner               string                    `json:"owner,omitempty" maxLength:"253" doc:"The team that owns the block"`
	Start               map[string]any            `json:"start,omitempty" doc:"Where a new draft starts, exactly one of scratch, workload, inferred, wrap, golden_path, catalog, import, external, upgrade_origin, revision or adopt_live"`
	Variables           map[string]any            `json:"variables,omitempty" doc:"With start golden_path, the golden path's template variables, checked against its template/variables.schema.json"`
	Language            string                    `json:"language,omitempty" maxLength:"63" doc:"With start golden_path, the skeleton the service starts from, one of the ids the golden path's service.template.skeletons lists; its only one when empty"`
	Without             []string                  `json:"without,omitempty" maxItems:"16" doc:"With start golden_path, the offerings the golden path requests that the service leaves out, such as postgresql; one it does not request is ArgumentInvalid at without"`
	Block               string                    `json:"block,omitempty" maxLength:"1024" doc:"The reference of the block the values fill, oci://repo:version@digest"`
	Values              map[string]any            `json:"values,omitempty" doc:"The values set once"`
	ValuesYAML          string                    `json:"valuesYaml,omitempty" maxLength:"1048576" doc:"The values set once as the YAML (or JSON) text an edited Code view holds, in place of values: text Pacto cannot read, or that is no map, is ArgumentInvalid at valuesYaml"`
	Base                string                    `json:"base,omitempty" maxLength:"64" doc:"The published version a draft was made on, as its page read it: a plan of an edit whose newest published version is another notes DraftMoved and plans against the newest"`
	Environments        map[string]map[string]any `json:"environments,omitempty" doc:"Per environment, the values set there"`
	Accept              []BlockAccept             `json:"accept,omitempty" maxItems:"64" doc:"The dependency ranges accepted"`
	Overlay             map[string]any            `json:"overlay,omitempty" doc:"An overlay on the block's document"`
	Edit                map[string]any            `json:"edit,omitempty" doc:"Fields of the kind's document set by dotted path, such as a ladder's environments.<env>.offerings, an offering's adapters.<env>.ref or, for a published service, pacto_edit's fields as typed JSON (add_environments, add_configuration_refs) and attach, [{attachable, target}], which sets each attachable configuration's name at the input its target configuration takes (an empty target attaches to the service itself) or refuses AttachmentNotAccepted; its key reset lists the keys dropped back to their defaults, on a kind that reads what runs"`
	AcceptVulnerability *BlockAcceptVulnerability `json:"acceptVulnerability,omitempty" doc:"On a service with no start, the exception its owner accepts for one vulnerability in the newest published version"`
	Origin              string                    `json:"origin,omitempty" enum:"canvas" doc:"canvas for a change the dashboard's service builder drew: an environment a ladder change adds denies by default (limits.defaultDeny)"`
	Scopes              *block.ScopeQuery         `json:"scopes,omitempty" doc:"For an applier source: the clusters and namespaces the form offers its scope; the plan answers scopes, which another applier holds and the first free"`
	ServiceKey          string                    `json:"serviceKey,omitempty" maxLength:"1024" doc:"The subject in your view the change starts from, as POST /api/fleet/declare takes it: an inferred service, external:<identity>, an inferred offering's service or template:<namespace>/<name>. A shared dashboard plans and publishes only from one"`
}

// change is the kernel change in names, decoded as pacto_block_plan
// decodes its arguments.
func (in BlockChangeInput) change() (block.Change, error) {
	values, err := in.values()
	if err != nil {
		return block.Change{}, err
	}
	a := block.ChangeArgs{Kind: in.Kind, Name: in.Name, Action: in.Action, Registry: in.Registry, Version: in.Version, Owner: in.Owner,
		Language: in.Language, Variables: in.Variables, Without: in.Without, Block: in.Block, Values: values, Environments: in.Environments, Overlay: in.Overlay, Edit: in.Edit,
		Origin: in.Origin}
	if in.Start != nil {
		a.Start, _ = json.Marshal(in.Start) // a decoded JSON object always marshals
	}
	for _, r := range in.Accept {
		a.Accept = append(a.Accept, block.AcceptArg{Field: r.Field, Range: r.Range})
	}
	if v := in.AcceptVulnerability; v != nil {
		a.AcceptVulnerability = &block.AcceptVulnerability{ID: v.ID, Until: v.Until, Reason: v.Reason, Withdraw: v.Withdraw}
	}
	c, err := a.Change()
	c.Scopes = in.Scopes
	return c, err
}

// values are the values in sets, read from its valuesYaml text when it
// carries one: the server reads the text an edited Code view holds, so no
// client judges it (R15-fields). A number reads as JSON decodes it.
func (in BlockChangeInput) values() (map[string]any, error) {
	if in.ValuesYAML == "" {
		return in.Values, nil
	}
	if in.Values != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "valuesYaml", "name exactly one of values and valuesYaml")
	}
	var doc any
	if err := yaml.Unmarshal([]byte(in.ValuesYAML), &doc); err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "valuesYaml", "the edited Code view is not YAML Pacto can read ("+strings.TrimPrefix(err.Error(), "yaml: ")+"): fix that line, or discard the edit to plan the form")
	}
	b, _ := json.Marshal(doc) // a key JSON cannot hold leaves b empty, which no map decodes from
	var out map[string]any
	if json.Unmarshal(b, &out) != nil || out == nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "valuesYaml", "the edited Code view is not a map of keys: write each top-level setting as a key, or discard the edit to plan the form")
	}
	return out, nil
}

// BlockPlan is what a change would publish, written nowhere.
type BlockPlan struct {
	Kind           string              `json:"kind"`
	Name           string              `json:"name,omitempty"`
	Declarations   string              `json:"declarations,omitempty" doc:"The exact declarations the change would publish"`
	Files          map[string]string   `json:"files,omitempty" doc:"The draft's other files, by path"`
	NeedsPerson    []string            `json:"needsPerson,omitempty" doc:"The codes only a person clears"`
	NeedsPersonWhy string              `json:"needsPersonWhy,omitempty" doc:"The refusal catalog's plain words for each code in needsPerson, joined with '; ': what a page shows instead of the codes"`
	Impact         []block.Affected    `json:"impact,omitempty" doc:"The consumers the change reaches, each with why: those a rebinding moves, those of an offering a brownfield adapter retires with the canonical offering they move to, or each use a refused delete or retire counts"`
	Changed        []string            `json:"changed,omitempty" doc:"For a document kind such as settings: the dotted keys the change changes"`
	PersonKeys     []string            `json:"personKeys,omitempty" doc:"For a document kind: the changed keys only a person changes (x-pacto-tier sensitive-person)"`
	OwnedBy        string              `json:"ownedBy,omitempty" doc:"For settings: the GitOps tool that applies Pacto's release; the settings are still published to OCI and the operator applies them"`
	GitOpsPath     string              `json:"gitOpsPath,omitempty" doc:"For settings with ownedBy: how that tool reads the chart keys the operator writes from the published declaration"`
	Level          *BlockLevelChange   `json:"level,omitempty" doc:"For settings that change the profile: the write scale it moves along, what the new level adds and what stops"`
	IntentDigest   string              `json:"intentDigest,omitempty" doc:"What POST /api/block/publish takes, with the same change"`
	SignTicket     string              `json:"signTicket,omitempty" doc:"Starts the signing login once: /auth/sign?ticket=<signTicket>&return=<page>; present when the publish signs with your fresh login"`
	Render         []map[string]any    `json:"render,omitempty" doc:"The objects the draft writes at its defaults, every secret value scrubbed"`
	Refusals       []refusal.Refusal   `json:"refusals,omitempty"`
	Notes          []block.Note        `json:"notes,omitempty" doc:"What the plan found that does not stop it, each with its code and next step, such as RouteServesNoEnvironment for a route whose gateway runs in no environment the service runs in"`
	Prerequisites  []prereq.Finding    `json:"prerequisites,omitempty" doc:"For a service: what its blocks need that Pacto does not make, by the one rule GET /api/fleet/prerequisites answers for a published revision, each with its words, owning team, request and stable id; each is a note too"`
	Resolves       []prereq.Finding    `json:"resolves,omitempty" doc:"For a service: the published head's prerequisites, by the same rule over the same environments, that this plan no longer has: what the change resolves"`
	Destroys       []block.Destroyed   `json:"destroys,omitempty" doc:"For a removal of a service: each data store it deletes, the configuration of its published head that claims a stateful offering, with the offering"`
	NotPublishable string              `json:"notPublishable,omitempty" doc:"Why the caller may not publish this change, in words, from the one permission check POST /api/block/publish runs; absent when they may. A page disables its publish with it"`
	Checks         []block.Note        `json:"checks,omitempty" doc:"Each check the plan could not pass alone, once: every note, then each code in needsPerson no note explains, with the refusal catalog's words and next step. What a page lists, one line per check with its field path"`
	Grade          string              `json:"grade,omitempty" enum:"BREAKING,POTENTIAL_BREAKING,NON_BREAKING" doc:"How the declarations grade against the head of the block's repository, with the rules pacto diff applies; absent when nothing was graded"`
	Base           string              `json:"base,omitempty" doc:"For a change that edits a published block (a plan, POST /api/block/drafts/plan and an ask's preview): the declarations of the revision it was planned on, its repository head when planned, what its review diffs declarations against"`
	BaseFiles      map[string]string   `json:"baseFiles,omitempty" doc:"With base: that revision's other files, by path, for each path files names: what its review diffs files against"`
	Changes        []block.FieldChange `json:"changes,omitempty" doc:"With base: every field the change sets against that revision, by dotted path, before and after in plain text, the declarations first, then each file's fields no earlier one named. The one diff every page, dialog and review shows"`
	Joins          *BlockDraftView     `json:"joins,omitempty" doc:"For POST /api/block/drafts/ask/plan: your open draft on the same block this change joins, so the plan holds both"`
	Parts          map[string][]string `json:"parts,omitempty" doc:"For a service: each head configuration with the parts its needs name, sorted"`
	Slots          []block.EmptySlot   `json:"slots,omitempty" doc:"For a service: each required need a configuration leaves unset, with the offering it needs and the call that fills it"`
	Admits         []block.Admit       `json:"admits,omitempty" doc:"For a service: each allow-list entry the change adds to what its published head admits, with the service it admits (a sending service's label); what an ask for access on it asks"`
	Says           []string            `json:"says,omitempty" doc:"For a service: what the change does, one plain sentence each (the service it creates with its owner, each configuration it adds with the offering it claims, what each head uses, the golden path it offers): what a Review states, from the plan alone"`
	Covers         []string            `json:"covers,omitempty" doc:"For a vulnerability exception: the revisions (by version) its record covers, the one scope its review names and the Audit log records"`
	StepGates      []MapStepGate       `json:"stepGates,omitempty" doc:"For the platform map: each gate kind on each step it writes, published, only this plan adding it, or held by your open ask too"`
	After          *PlanAfter          `json:"after,omitempty" doc:"What follows the change once it is sent: its review by the team it goes to as a draft, a service's delivery, or nothing more; decided by the permission check the publish runs"`
	Scopes         *block.SourceScopes `json:"scopes,omitempty" doc:"For an applier source planned with scopes: each offered scope another applier source claims and the first one free, from the instances the plan judges ApplierOverlap against"`
}

// BlockLevelChange is a settings change of profile: from and to on the
// write scale (observe, govern, platform), what the higher level adds and
// what the lower one stops doing.
type BlockLevelChange struct {
	From  string   `json:"from"`
	To    string   `json:"to"`
	Adds  []string `json:"adds,omitempty"`
	Stops []string `json:"stops,omitempty"`
}

type blockPlanInput struct{ Body BlockChangeInput }

type blockPlanOutput struct{ Body BlockPlan }

// BlockPublishInput is the change a person reviewed and its intent digest.
type BlockPublishInput struct {
	BlockChangeInput
	IntentDigest string `json:"intentDigest" minLength:"1" maxLength:"128" doc:"The intentDigest of the plan you reviewed: a plan that moved since is refused with PlanStale"`
	ChangeSet    string `json:"changeSet,omitempty" maxLength:"64" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]*$" doc:"The change set the publish belongs to, so the audit records of one action read as one entry: 1 to 64 letters, digits, dots, dashes or underscores. In POST /api/block/publish/set it is the set's, or absent"`
}

// BlockPublishSetInput is the changes a person reviewed, published in
// dependency order with one change set id.
type BlockPublishSetInput struct {
	Changes    []BlockPublishInput `json:"changes" minItems:"1" maxItems:"64" doc:"The reviewed changes, each with its intent digest; they publish in dependency order (ladder and placement, interface, adapter, offering, services in the order given, policy and Stage), not in the order listed"`
	ChangeSet  string              `json:"changeSet,omitempty" maxLength:"64" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]*$" doc:"The change set every block's audit record names; a fresh one when absent. A retry passes the one the first answer named"`
	ResumeFrom int                 `json:"resumeFrom,omitempty" minimum:"0" maximum:"63" doc:"The step to resume from, by its position in steps: the failed step of the previous answer; the steps before it are skipped"`
}

// BlockPublishedSet is what an ordered publish wrote, step by step.
type BlockPublishedSet struct {
	ChangeSet string              `json:"changeSet" doc:"The change set every block's audit record names"`
	Steps     []block.PublishStep `json:"steps" doc:"Every block in publish order: published, failed (the first failure stops the rest) or skipped"`
}

type blockPublishSetInput struct{ Body BlockPublishSetInput }

type blockPublishSetOutput struct{ Body BlockPublishedSet }

// BlockPublished is what a publish wrote.
type BlockPublished struct {
	Ref   string `json:"ref" doc:"What was written, oci://repo:tag"`
	Draft bool   `json:"draft" doc:"True for a draft a person accepts with their own signature; false for a version your fresh login signed"`
}

type blockPublishInput struct{ Body BlockPublishInput }

type blockPublishOutput struct{ Body BlockPublished }

// registerBlockOperations registers the block reads over the kernel: the
// same calls pacto block and the pacto_block_* tools make, each block in
// the viewer's view of the fleet.
func (s *Server) registerBlockOperations(api huma.API) {
	k := s.opts.Blocks
	if k == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "block-list", Method: http.MethodGet, Path: "/api/block/list", Tags: []string{"Blocks"},
		Summary:     "List building blocks",
		Description: "Lists the building blocks a registry's organization index holds, one page at a time, in the index's order. A shared dashboard lists only the blocks your view of the fleet holds and counts the rest as hidden. With touched, a local dashboard lists the objects Pacto touches instead.",
	}, func(ctx context.Context, in *blockListInput) (*blockListOutput, error) {
		return s.blockList(ctx, k, in)
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-get", Method: http.MethodGet, Path: "/api/block/get", Tags: []string{"Blocks"},
		Summary:     "Read one building block",
		Description: "Reads one pinned block: its kind, outputs, requirements and setup providers, or with detail one view (schema, input_schema, setup, code, graph, suite, install, consumers or history). Detail schema answers one page of the block's fields, narrowed by path; consumers one page of who uses the block; history one page of its published versions.",
	}, func(ctx context.Context, in *blockGetInput) (*blockGetOutput, error) { return s.blockGet(ctx, k, in) })
	huma.Register(api, huma.Operation{
		OperationID: "block-check", Method: http.MethodPost, Path: "/api/block/check", Tags: []string{"Blocks"},
		Summary:     "Check a block's values",
		Description: "Checks the values a consumer gives a pinned block, once and per environment, against its closed parameters: one refusal per mistake, with its code, field and closest accepted value. Writes nothing.",
	}, func(ctx context.Context, in *blockCheckInput) (*blockCheckOutput, error) {
		if _, err := s.visibleBlock(ctx, in.Body.Ref); err != nil {
			return nil, err
		}
		refused, notes := k.CheckValues(ctx, block.ParseRef(in.Body.Ref), in.Body.Values, in.Body.Environments)
		return &blockCheckOutput{Body: BlockCheck{Ref: in.Body.Ref, Refusals: append([]refusal.Refusal{}, refused...), Notes: notes}}, nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-test", Method: http.MethodPost, Path: "/api/block/test", Tags: []string{"Blocks"},
		Summary:     "Run a block's conformance suite",
		Description: "Runs the conformance suite on a pinned block, or with change and intentDigest on the draft of a change you planned (a dashboard that writes only). A check that does not run keeps the verdict incomplete, never passed.",
	}, func(ctx context.Context, in *blockTestInput) (*blockTestOutput, error) {
		rep, err := s.blockTest(ctx, k, in.Body)
		if err != nil {
			return nil, err
		}
		out := BlockReport{Ref: rep.Ref.String(), Verdict: rep.Verdict, Checks: []BlockReportCheck{}}
		for _, c := range rep.Checks {
			out.Checks = append(out.Checks, BlockReportCheck{Check: c.Check, Name: c.Name, Verdict: c.Verdict, Refusals: c.Refusals})
		}
		return &blockTestOutput{Body: out}, nil
	})
	if s.opts.Fleet != nil {
		huma.Register(api, huma.Operation{
			OperationID: "block-attachments", Method: http.MethodGet, Path: "/api/block/attachments", Tags: []string{"Blocks"},
			Summary: "What may attach to what",
			Description: "Lists every attachment the catalog in your view allows: each attachable offering (its interface declares interface.attaches) against each offering, " +
				"the service itself and an environment, judged by the rule pacto block plan applies to edit.attach, with the input it lands on, the environments " +
				"whose adapter takes it when only some do, and the target its interface recommends. A canvas offers these targets while an attachable is dragged.",
		}, fleetGet(s, func(_ context.Context, q *fleet.Query, _ *struct{}) (BlockAttachments, error) {
			return BlockAttachments{Pairs: q.Attachments()}, nil
		}))
		huma.Register(api, huma.Operation{
			OperationID: "block-connection", Method: http.MethodGet, Path: "/api/block/connection", Tags: []string{"Blocks"},
			Summary: "What a connection gives the app",
			Description: "Answers what a claim of an offering in your view gives the consuming workload in an environment, as the promoter's connection patch " +
				"injects it into the workload's containers: the Secret the offering's outputs declare and each key, the Secret key it is read from and the " +
				"environment variable the app reads it as when the service's configuration maps no other name (configurations[].env). With service and configuration, " +
				"the Secret is the name that claim gets, known before anything is created. A canvas shows it in a " +
				"connection's inspector and lays the person's names over it.",
		}, fleetGet(s, func(_ context.Context, q *fleet.Query, in *blockConnectionInput) (fleet.OfferingConnection, error) {
			return connectionFor(q, in), nil
		}))
		s.registerBlockPreviewState(api)
	}
	if s.opts.BlockWrites != nil {
		s.registerBlockWrites(api, s.opts.BlockWrites)
	}
	if s.opts.Drafts != nil {
		s.registerBlockDrafts(api, s.opts.Drafts)
	}
}

// draftMoved is the DraftMoved note of a plan whose draft was made on base
// while the newest published version is another (R15-fields): the plan is
// against the newest, and the page says so from this note. None when the
// draft names no base or the plan read no published revision.
func (s *Server) draftMoved(ctx context.Context, base string, p block.Plan) []block.Note {
	if base == "" || p.BaseDigest == "" {
		return nil
	}
	b, err := s.opts.Blocks.Base(ctx, p)
	if err != nil || b.Version == "" || b.Version == base {
		return nil
	}
	return []block.Note{{Code: refusal.DraftMoved, Path: "base", Message: "this draft was made on " + base + " and " + b.Version + " was published since, so Pacto plans it against " + b.Version}}
}

// unservedBlockRoute answers a block route this dashboard does not serve
// with the refusal that says why (R15-fields): a dashboard started without a
// registry, or one with no credentials to write to it, plans and publishes no
// blocks, and says so in the catalog's code; anything else is NotFound. The
// page reads the code and words it is answered, never a bare 404 it words.
func (s *Server) unservedBlockRoute(w http.ResponseWriter, r *http.Request) {
	e := Refuse(http.StatusNotFound, refusal.NotFound, "this dashboard serves no "+r.Method+" "+r.URL.Path)
	switch {
	case s.opts.BlockWrites == nil && s.opts.BlockRegistry == "":
		e = RefuseAt(http.StatusNotFound, refusal.NoRegistry, "--registry", "this dashboard was started without a registry, so it plans and publishes no blocks: "+refusal.NameRegistry)
	case s.opts.BlockWrites == nil:
		e = RefuseAt(http.StatusNotFound, refusal.NoRegistry, "--declare-registry-config", "this dashboard has no credentials to write to its registry, so it plans and publishes no blocks: start it with --declare-registry-config")
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(e.Status)
	_ = json.NewEncoder(w).Encode(e) // ponytail: a write error has no one left to tell
}

// unservedDeliveryRoute answers every delivery route of a dashboard that
// serves no delivery (Options.Delivery unset: profile observe, the browser
// demo's observing fleets) with the DeliveryAbsent refusal, the sentence
// every surface says it in, never a bare "404 page not found" a page could
// only show as a failed load.
func unservedDeliveryRoute(w http.ResponseWriter, r *http.Request) {
	e := FromRefusal(http.StatusNotFound, refusal.DeliveryAbsent(RequestPath))
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(e.Status)
	_ = json.NewEncoder(w).Encode(e) // ponytail: a write error has no one left to tell
}

// registerBlockWrites registers the block plan and publish routes: an
// identified caller only, each a thin call to the host's writer.
func (s *Server) registerBlockWrites(api huma.API, w BlockWriter) {
	huma.Register(api, huma.Operation{
		OperationID: "block-plan", Method: http.MethodPost, Path: "/api/block/plan", Tags: []string{"Blocks"},
		Summary:     "Plan a block change",
		Description: "Plans one change of a building block and writes nothing: the exact declarations it would publish, the codes that need a person and the intent digest publish takes. A wrong value answers its parameter code at its field.",
		Responses: map[string]*huma.Response{"422": {Description: "The plan is refused: every refusal it holds, beside the draft and its intent digest",
			Content: map[string]*huma.MediaType{"application/json": {Schema: deliveryErrorSchema(api.OpenAPI().Components.Schemas)}}}},
	}, func(ctx context.Context, in *blockPlanInput) (*blockPlanOutput, error) {
		subject, c, err := s.blockChange(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		p, ticket, err := w.Plan(requestFrom(ctx), subject, c)
		out := planView(p, ticket)
		refused := mayPublish(requestFrom(ctx), w, c)
		out.NotPublishable, out.After = notPublishable(refused), s.blockPlanAfter(ctx, c, refused)
		s.planMapGates(ctx, c, &out) // a refused map plan still says what it adds on each step
		if err == nil && out.IntentDigest == "" && len(out.Refusals) == 0 {
			// a plan publish cannot take always says why (R15-fields): the page reads this refusal, never words of its own
			err = refusal.New(refusal.Unplannable, RequestPath, "Pacto planned no intent digest for this change, so nothing can publish it: plan it again")
		}
		if err != nil {
			return nil, planError(err, &out)
		}
		if s.opts.Blocks != nil {
			// ponytail: a plain plan of a block with no readable published revision shows no diff, as a new block has none
			_ = s.planBase(ctx, c, p, &out)
			out.Notes = append(out.Notes, s.draftMoved(ctx, in.Body.Base, p)...)
		}
		return &blockPlanOutput{Body: out}, nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-publish", Method: http.MethodPost, Path: "/api/block/publish", Tags: []string{"Blocks"},
		Summary:     "Publish a reviewed block change",
		Description: "Publishes the change a person planned and reviewed, bound to its intent digest: on a local dashboard as a draft on their behalf that a person accepts with their own signature, on a shared one signed by their fresh login after the same checks POST /api/fleet/declare/accept runs.",
	}, func(ctx context.Context, in *blockPublishInput) (*blockPublishOutput, error) {
		subject, c, err := s.blockChange(ctx, in.Body.BlockChangeInput)
		if err != nil {
			return nil, err
		}
		ref, draft, err := publishChecked(requestFrom(ctx), w, subject, block.Plan{Kind: c.Kind, Change: c, IntentDigest: in.Body.IntentDigest}, in.Body.ChangeSet)
		if err != nil {
			return nil, blockError(err)
		}
		return &blockPublishOutput{Body: BlockPublished{Ref: contract.OCIScheme + ref.String(), Draft: draft}}, nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "block-publish-set", Method: http.MethodPost, Path: "/api/block/publish/set", Tags: []string{"Blocks"},
		Summary:     "Publish reviewed block changes in order",
		Description: "Publishes several changes a person planned and reviewed, one by one through the same path POST /api/block/publish takes, in dependency order and under one change set id. The first failure stops the rest: the answer says what landed, and a retry with resumeFrom at the failed step resumes there. A change that does not decode refuses the whole set before anything is written.",
	}, func(ctx context.Context, in *blockPublishSetInput) (*blockPublishSetOutput, error) {
		return s.publishSet(ctx, w, in.Body)
	})
	s.registerBlockPreview(api, w)
}

// publishSet decodes every change of in first, then publishes them in
// dependency order through w, one by one, under one change set id.
func (s *Server) publishSet(ctx context.Context, w BlockWriter, in BlockPublishSetInput) (*blockPublishSetOutput, error) {
	set := cmp.Or(in.ChangeSet, block.NewChangeSet())
	subjects, plans, err := s.decodeSet(ctx, in.Changes, set)
	if err != nil {
		return nil, err
	}
	steps, err := block.PublishSet(plans, in.ResumeFrom, func(i int, p block.Plan) (block.Ref, error) {
		ref, _, err := publishChecked(requestFrom(ctx), w, subjects[i], p, set)
		return ref, err
	})
	if err != nil {
		return nil, blockError(err)
	}
	return &blockPublishSetOutput{Body: BlockPublishedSet{ChangeSet: set, Steps: steps}}, nil
}

// decodeSet decodes every reviewed change of a set under change set set,
// each with its subject and as the plan its intent digest names.
func (s *Server) decodeSet(ctx context.Context, changes []BlockPublishInput, set string) ([]*DeclareWorkload, []block.Plan, error) {
	subjects := make([]*DeclareWorkload, len(changes))
	plans := make([]block.Plan, len(changes))
	for i, item := range changes {
		if item.ChangeSet != "" && item.ChangeSet != set {
			return nil, nil, blockError(refusal.New(refusal.ArgumentInvalid, "changes["+strconv.Itoa(i)+"].changeSet", "every change of a set publishes under the set's changeSet: drop it from the change"))
		}
		subject, c, err := s.blockChange(ctx, item.BlockChangeInput)
		if err != nil {
			return nil, nil, err
		}
		subjects[i], plans[i] = subject, block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: item.IntentDigest}
	}
	return subjects, plans, nil
}

// placeholder is a <name> left in a catalog next step.
var placeholder = regexp.MustCompile(`<[a-z][a-z-]*>`)

// planChecks is each check of plan p a person reads, once (cold test 12
// C22): its notes, de-duplicated by code and path, then each code only a
// person clears that no note explains, in the refusal catalog's words.
func planChecks(p block.Plan) []block.Note {
	var out []block.Note
	seen := map[string]bool{}
	for _, n := range p.Notes {
		if k := string(n.Code) + "\x00" + n.Path; !seen[k] {
			seen[k], seen[string(n.Code)] = true, true
			out = append(out, n)
		}
	}
	for _, code := range p.NeedsPerson {
		if seen[string(code)] {
			continue
		}
		seen[string(code)] = true
		n := block.Note{Code: code, Message: string(code)}
		if e, ok := refusal.Lookup(code); ok {
			// the catalog's next step names this change; one with a placeholder left says nothing a person can run
			n.Message, n.Next = e.Meaning, strings.NewReplacer("<kind>", string(p.Kind), "<name>", p.Name).Replace(e.Next)
			if placeholder.MatchString(n.Next) {
				n.Next = ""
			}
		}
		out = append(out, n)
	}
	return out
}

// planView is plan p as the routes answer it, with the ticket that starts
// the person's signing login.
func planView(p block.Plan, ticket string) BlockPlan {
	out := BlockPlan{Kind: string(p.Kind), Name: p.Name, Declarations: string(p.Declarations), Impact: p.Impact, IntentDigest: p.IntentDigest, SignTicket: ticket, Render: p.Render, Refusals: p.Refusals, Notes: p.Notes, Prerequisites: p.Prerequisites, Resolves: p.Resolves, Destroys: p.Destroys, Grade: p.Grade(), Covers: p.Covers, Parts: p.Parts, Slots: p.Slots, Admits: p.Admits, Says: p.Says}
	documentDetail(p.Detail, &out)
	var why []string
	for _, code := range p.NeedsPerson {
		out.NeedsPerson = append(out.NeedsPerson, string(code))
		if e, ok := refusal.Lookup(code); ok && !slices.Contains(why, e.Meaning) { // two codes of one meaning say it once
			why = append(why, e.Meaning)
		}
	}
	out.NeedsPersonWhy = strings.Join(why, "; ")
	out.Checks = planChecks(p)
	for path, data := range p.Files {
		if out.Files == nil {
			out.Files = map[string]string{}
		}
		out.Files[path] = string(data)
	}
	return out
}

// blockTest runs the suite on the pinned block in names, or on the draft
// of the change in names planned again for the viewer.
func (s *Server) blockTest(ctx context.Context, k *block.Kernel, in BlockTestInput) (block.Report, error) {
	switch {
	case in.Live:
		r := block.LiveNeedsLocalCredentials()
		return block.Report{}, RefuseAt(http.StatusUnprocessableEntity, r.Code, r.Path, r.Message)
	case (in.Ref == "") == (in.IntentDigest == ""):
		return block.Report{}, RefuseAt(http.StatusUnprocessableEntity, refusal.ArgumentInvalid, "ref", "name exactly one of ref (a published block) and intentDigest (the draft of a change you planned)")
	case in.Ref != "":
		r, err := s.visibleBlock(ctx, in.Ref)
		if err != nil {
			return block.Report{}, err
		}
		return k.Test(ctx, r, block.TestOptions{}), nil
	case in.Change == nil:
		return block.Report{}, RefuseAt(http.StatusUnprocessableEntity, refusal.ArgumentInvalid, "change", "The field intentDigest tests the draft of a change: pass the change you planned with it")
	case s.opts.BlockWrites == nil:
		return block.Report{}, RefuseAt(http.StatusForbidden, refusal.NotAllowed, "intentDigest", "this dashboard plans no block changes, so it tests no draft: run pacto block test --intent")
	}
	subject, c, err := s.blockChange(ctx, *in.Change)
	if err != nil {
		return block.Report{}, err
	}
	rep, err := s.opts.BlockWrites.Test(requestFrom(ctx), subject, block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: in.IntentDigest})
	if err != nil {
		return rep, blockError(err)
	}
	return rep, nil
}

// documentDetail copies what a document kind's plan detail says (the keys
// it changes, those only a person changes, who owns the release, the level
// it moves to) onto out.
// The detail is the planner's own type, read by its JSON shape.
func documentDetail(detail any, out *BlockPlan) {
	var d struct {
		Changed     []string            `json:"changed"`
		NeedsPerson []string            `json:"needsPerson"`
		OwnedBy     string              `json:"ownedBy"`
		GitOpsPath  string              `json:"gitOpsPath"`
		Level       *BlockLevelChange   `json:"level"`
		Scopes      *block.SourceScopes `json:"scopes"`
	}
	if raw, err := json.Marshal(detail); err == nil && json.Unmarshal(raw, &d) == nil {
		out.Changed, out.PersonKeys, out.OwnedBy, out.GitOpsPath, out.Level, out.Scopes = d.Changed, d.NeedsPerson, d.OwnedBy, d.GitOpsPath, d.Level, d.Scopes
	}
}

// blockChange is the subject in names in the viewer's view (nil when it
// names none) and the change, for a caller the write can name.
func (s *Server) blockChange(ctx context.Context, in BlockChangeInput) (*DeclareWorkload, block.Change, error) {
	if err := s.declareIdentity(ctx); err != nil {
		return nil, block.Change{}, err
	}
	c, err := in.change()
	if err != nil {
		return nil, c, blockError(err)
	}
	if in.ServiceKey == "" {
		return nil, c, nil
	}
	w, err := s.declareWorkload(ctx, in.ServiceKey)
	return &w, c, err
}

// blockScope is what the viewer may see of the blocks: nil sees every
// block (a local dashboard), else the bundle repositories the viewer's
// view of the fleet holds a revision of (fleet.Query.BundleRepos).
func (s *Server) blockScope(ctx context.Context) (map[string]bool, error) {
	if s.opts.View == nil {
		return nil, nil
	}
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	return q.BundleRepos(), nil
}

// visibleBlock refuses a block the viewer may not see (block.Kernel.Visible)
// as a missing one, saying when the view is partial and why.
func (s *Server) visibleBlock(ctx context.Context, ref string) (block.Ref, error) {
	r := block.ParseRef(ref)
	if s.opts.View == nil {
		return r, nil
	}
	q, err := s.fleetQuery(ctx)
	switch {
	case err != nil:
		return r, err
	case !s.opts.Blocks.Visible(ctx, block.ListQuery{Visible: q.BundleRepos(), Registry: s.opts.BlockRegistry}, r):
		return r, huma.Error404NotFound("no block with this reference in your view" + q.PartialViewNote())
	}
	return r, nil
}

func (s *Server) blockList(ctx context.Context, k *block.Kernel, in *blockListInput) (*blockListOutput, error) {
	scope, err := s.blockScope(ctx)
	if err != nil {
		return nil, err
	}
	digest := fleet.QueryDigest(map[string]any{"kind": in.Kind, "registry": in.Registry, "touched": in.Touched, "relation": in.Relation, "q": in.Q, "source": in.Source,
		"environment": in.Environment, "installation": in.Installation})
	q := block.ListQuery{Kind: block.Kind(in.Kind), Registry: in.Registry, Source: block.ListSource(in.Source), Touched: in.Touched, Relation: block.Relation(in.Relation), Q: in.Q,
		Environment: in.Environment, Installation: in.Installation, Visible: scope}
	if q.Cursor, q.Limit, err = livePage(in.Cursor, in.PageSize, digest); err != nil {
		return nil, err
	}
	if q.Touched {
		return s.blockTouched(ctx, k, q, scope != nil, digest)
	}
	if q.Relation != "" {
		return nil, RefuseAt(http.StatusUnprocessableEntity, refusal.ArgumentInvalid, "relation", "relation filters the objects Pacto touches: add touched")
	}
	page, err := k.List(ctx, q)
	if err != nil {
		return nil, blockError(err)
	}
	out := BlockList{Blocks: []BlockView{}, Partial: page.Partial, AsOf: page.AsOf, Limitations: page.Limitations, Hidden: page.Hidden}
	for _, b := range page.Blocks {
		out.Blocks = append(out.Blocks, blockViewOf(b))
	}
	if page.Next != "" {
		out.NextCursor = fleet.EncodeCursor(page.Next, 0, digest)
	}
	return &blockListOutput{Body: out}, nil
}

// livePage is the kernel position cursor carries for the arguments digest
// names, and the page size asked, as a live listing pages.
func livePage(cursor string, pageSize int, digest string) (string, int, error) {
	limit, err := fleet.PageSize(pageSize)
	pos := ""
	if err == nil && cursor != "" {
		if pos, err = fleet.CursorSnapshot(cursor); err == nil {
			_, err = fleet.DecodeCursor(cursor, pos, digest)
		}
	}
	if err != nil {
		return "", 0, huma.Error422UnprocessableEntity(err.Error(), err)
	}
	return pos, limit, nil
}

// blockTouched is one page of the objects Pacto touches. A shared
// dashboard lists none: they are read with its own cluster credentials,
// which a viewer would borrow.
func (s *Server) blockTouched(ctx context.Context, k *block.Kernel, q block.ListQuery, shared bool, digest string) (*blockListOutput, error) {
	if shared {
		return nil, RefuseAt(http.StatusForbidden, refusal.ExecuteNeedsStdio, "touched", "a shared dashboard lists no touched objects, since it reads them with its own cluster credentials: "+
			"list them with pacto block list --touched on your machine")
	}
	page, err := k.Touched(ctx, q)
	if err != nil {
		return nil, blockError(err)
	}
	out := BlockList{Blocks: []BlockView{}, Objects: append([]block.TouchedObject{}, page.Objects...), Partial: page.Partial}
	if page.Next != "" {
		out.NextCursor = fleet.EncodeCursor(page.Next, 0, digest)
	}
	return &blockListOutput{Body: out}, nil
}

// narrowsItsDetail says each narrowing in names goes with its detail:
// cluster with install, path with schema, cursor and limit with schema,
// consumers and history.
func (in *blockGetInput) narrowsItsDetail() bool {
	paged := in.Detail == "schema" || in.Detail == "consumers" || in.Detail == "history"
	return (in.Cluster == "" || in.Detail == "install") && (in.Path == "" || in.Detail == "schema") && (in.Cursor == "" && in.Limit == 0 || paged)
}

func (s *Server) blockGet(ctx context.Context, k *block.Kernel, in *blockGetInput) (*blockGetOutput, error) {
	r, err := s.visibleBlock(ctx, in.Ref)
	if err != nil {
		return nil, err
	}
	if !in.narrowsItsDetail() {
		return nil, Refuse(http.StatusUnprocessableEntity, refusal.ArgumentInvalid, "cluster narrows detail install, path detail schema; cursor and limit page detail schema, consumers and history")
	}
	b, idx, err := k.Get(ctx, r)
	if err != nil {
		return nil, blockError(err)
	}
	out := BlockDetail{BlockView: blockViewOf(b)}
	switch in.Detail {
	case "consumers", "history":
		if err := s.readPaged(ctx, k, r, in, &out); err != nil {
			return nil, blockError(err)
		}
	case "schema", "install":
		if err := readDetail(ctx, k, r, b, in, &out); err != nil {
			return nil, blockError(err)
		}
	case "input_schema":
		_ = json.Unmarshal(block.InputSchema(b), &out.InputSchema) // InputSchema is a JSON object
		out.InputSlots = schemax.Slots(out.InputSchema)
	case "setup":
		if err := readSetup(b, idx.Providers, in.Provider, &out); err != nil {
			return nil, err
		}
	case "code":
		out.Declarations = block.RedactSecrets(string(b.Declarations())) // a block published before the scan renders no secret
	case "suite":
		out.Suite = b.Suite
	case "":
		out.Setup = idx.Providers
		sum := k.Summary(ctx, b)
		out.Needs, out.Serves, out.Rows, out.Cost = sum.Needs, sum.Serves, sum.Rows, sum.Cost
	}
	return &blockGetOutput{Body: out}, nil
}

// readSetup fills out with the providers the block has setup steps for and,
// asked for one, its steps.
func readSetup(b block.Block, providers []string, provider string, out *BlockDetail) error {
	out.Setup = providers
	if provider == "" {
		return nil
	}
	if !slices.Contains(providers, provider) {
		return Refuse(http.StatusUnprocessableEntity, refusal.ArgumentInvalid, "the block has no setup steps for "+provider+"; it has them for: "+strings.Join(providers, ", "))
	}
	// the kernel's one setup loader, the same text pacto block get --setup and the MCP block tools print
	doc, err := block.Setup(b, provider)
	if err != nil {
		return blockError(err)
	}
	out.Provider, out.Steps, out.AgentPrompt, out.Readiness = doc.Provider, block.RedactSecrets(doc.Steps), doc.AgentPrompt, doc.Readiness
	return nil
}

// readDetail fills out with the field details (detail schema, beside the
// block's parameters) or the install detail (detail install) of the block
// r pins.
func readDetail(ctx context.Context, k *block.Kernel, r block.Ref, b block.Block, in *blockGetInput, out *BlockDetail) error {
	if in.Detail == "install" {
		d, err := k.Install(ctx, r, in.Cluster, nowOf(ctx))
		out.Install = &d
		return err
	}
	digest := fleet.QueryDigest(map[string]string{"ref": in.Ref, "path": in.Path}) // a cursor pages only the ref and path it came from
	pos, limit, err := livePage(in.Cursor, in.Limit, digest)
	if err != nil {
		return err
	}
	d, err := k.SchemaDetail(ctx, r, in.Path, block.Page{Cursor: pos, Limit: limit}, nowOf(ctx))
	if d.Next != "" {
		d.Next = fleet.EncodeCursor(d.Next, 0, digest)
	}
	out.Schema, out.SchemaFields = b.Params, &d
	return err
}

// readPaged fills out with one page of the consumers or the history of
// the block r pins. On a shared dashboard a consumer outside the viewer's
// view is counted, never named: the uses are read with its credentials.
func (s *Server) readPaged(ctx context.Context, k *block.Kernel, r block.Ref, in *blockGetInput, out *BlockDetail) error {
	// a cursor pages only the ref and detail it came from ("detail" is a paging key to QueryDigest)
	digest := fleet.QueryDigest(map[string]string{"ref": in.Ref, "view": in.Detail})
	pos, limit, err := livePage(in.Cursor, in.Limit, digest)
	if err != nil {
		return err
	}
	p := block.Page{Cursor: pos, Limit: limit}
	if in.Detail == "history" {
		h, err := k.History(ctx, r, p, s.now())
		if h.Next != "" {
			h.Next = fleet.EncodeCursor(h.Next, 0, digest)
		}
		out.History = &h
		return err
	}
	scope, err := s.blockScope(ctx)
	if err != nil {
		return err
	}
	var visible func(block.Use) bool
	if scope != nil {
		visible = block.UseIn(scope)
	}
	c, err := k.Consumers(ctx, r, p, visible, s.now())
	if c.Next != "" {
		c.Next = fleet.EncodeCursor(c.Next, 0, digest)
	}
	out.Consumers = &c
	return err
}

// deliveryErrorSchema is DeliveryError's schema in reg. A refusal of the
// request before any plan carries no plan, so the embedded plan's kind is
// not required there.
func deliveryErrorSchema(reg huma.Registry) *huma.Schema {
	ref := reg.Schema(reflect.TypeFor[DeliveryError](), true, "DeliveryError")
	s := reg.SchemaFromRef(ref.Ref)
	s.Required = slices.DeleteFunc(s.Required, func(f string) bool { return f == "kind" })
	return ref
}

// planError is a refused plan's error carrying every refusal the plan
// holds, as the CLI and MCP answer them.
func planError(err error, plan *BlockPlan) error {
	err = blockError(err)
	var de *DeliveryError
	if errors.As(err, &de) && len(plan.Refusals) > 0 {
		de.Refusals, de.BlockPlan = plan.Refusals, plan
	}
	return err
}

// blockError is a kernel refusal as the API's refusal at its field, any
// other error a 503: the registry could not be read.
func blockError(err error) error {
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	if r, ok := refusal.As(err); ok {
		status := map[refusal.Code]int{refusal.RegistryUnreadable: http.StatusServiceUnavailable, refusal.NotFound: http.StatusNotFound,
			refusal.NotAllowed: http.StatusForbidden}[r.Code]
		if status == 0 {
			status = http.StatusUnprocessableEntity
		}
		return FromRefusal(status, r)
	}
	return huma.Error503ServiceUnavailable("the registry could not be read", err)
}

// servedAll is rs as the API serves them (refusal.Refusal.Served).
func servedAll(rs []refusal.Refusal) []refusal.Refusal {
	out := make([]refusal.Refusal, len(rs))
	for i, r := range rs {
		out[i] = r.Served()
	}
	return out
}
