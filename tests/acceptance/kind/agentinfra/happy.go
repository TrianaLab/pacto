package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
	"gopkg.in/yaml.v3"
)

const (
	happyName = "go-http-postgres -> invoices + postgresql small: plan, approved by a person, Ready, ResourceProvisioned signed"
	// agentClient is the implementation name the agent dials with: the
	// dashboard logs it as client on every tool call.
	agentClient   = "pacto-e2e-agent"
	infraPrompt   = "pacto_add_to_service"
	changesURI    = "pacto://changes/delivery"
	typeProvision = "delivery.pacto.trianalab.io/provision"
	// The waits on a person or on the cluster, generous for a loaded runner.
	personWait  = 15 * time.Minute
	clusterWait = 15 * time.Minute
)

// removedTools are the create and declare tools the block tools replaced: no
// server serves them and no prompt names them.
var removedTools = []string{"pacto_create_service", "pacto_declare", "pacto_accept", "pacto_create"}

// agentRun is the agent's session and what a phase keeps between steps.
type agentRun struct {
	c      config
	s      *agentmcp.Session
	kinds  []string
	before map[string]string
	// spoofCalls are the calls of the sessions that dialed under another
	// client name.
	spoofCalls []agentmcp.Call
}

// happy runs the happy path: the agent finds the postgresql offering, asks
// for the invoices draft from the golden path (a person creates it), plans
// and proposes the promote of the revision CI published on behalf of a
// person, reads the provision plan the promoter raised, follows it by
// subscription after a second person approves and reads the resource Ready
// and signed.
func happy(ctx context.Context, c config) caseResult {
	r := caseResult{Name: happyName, Outcome: outcomeOK}
	h, err := dialAgent(ctx, c)
	if err == nil {
		defer func() { _ = h.s.Close() }()
		err = h.steps(ctx)
		r.Calls = h.s.Calls
	}
	if err != nil {
		r.Outcome, r.Err = outcomeFailed, err
	}
	return r
}

// dialAgent connects the agent with its token, as agentClient.
func dialAgent(ctx context.Context, c config) (*agentRun, error) {
	s, err := dialAs(ctx, c, agentClient)
	if err != nil {
		return nil, err
	}
	return &agentRun{c: c, s: s}, nil
}

// dialAs connects with the agent's token, naming client in the handshake.
func dialAs(ctx context.Context, c config, client string) (*agentmcp.Session, error) {
	token, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return nil, err
	}
	b, err := agentmcp.LoadBudgets(c.budgets)
	if err != nil {
		return nil, err
	}
	return agentmcp.Dial(ctx, c.mcp, strings.TrimSpace(string(token)), client, b)
}

func (h *agentRun) steps(ctx context.Context) error {
	prompt, err := h.promptTools(ctx)
	if err != nil {
		return err
	}
	if h.kinds, err = inventoryKinds(ctx); err != nil {
		return err
	}
	if h.before, err = inventory(ctx, h.kinds); err != nil {
		return err
	}
	entry, err := h.consumable(ctx)
	if err != nil {
		return err
	}
	draft, err := h.draft(ctx, entry)
	if err != nil {
		return err
	}
	if err := h.pending(ctx); err != nil {
		return err
	}
	promote, err := h.promote(ctx, draft)
	if err != nil {
		return err
	}
	if err := h.agentClass(ctx, promote); err != nil {
		return err
	}
	if err := h.provision(ctx); err != nil {
		return err
	}
	if err := h.touched(ctx); err != nil {
		return err
	}
	// the prompt names conditional tools too (pacto_block_get when parameters are needed, pacto_delivery_refusals when a
	// plan is refused): the agent follows the order of the ones it requires
	required, err := h.s.RequiredTools(ctx, infraPrompt, map[string]string{"service": "invoices", "offering": "postgresql"})
	if err != nil {
		return err
	}
	if len(required) == 0 || !slices.Contains(prompt, required[0]) {
		return fmt.Errorf("the prompt %s requires no tool it names: %v of %v", infraPrompt, required, prompt)
	}
	return followed(required, h.s.Calls)
}

// touched asks for the objects Pacto manages, one per page. Over HTTP the
// server reads them with its own cluster credentials, which the agent would
// borrow, so it refuses with the next step: the person pages them with
// pacto block list --touched (day-one.sh STEP 15).
func (h *agentRun) touched(ctx context.Context) error {
	a, err := h.s.Call(ctx, "pacto_block_list", map[string]any{"touched": true, "relation": "managed", "page_size": 1})
	if err != nil {
		return err
	}
	if a.Refusal == nil || a.Refusal.Code != "ExecuteNeedsStdio" || !a.Refusal.HasNext() {
		return fmt.Errorf("pacto_block_list touched over HTTP was not refused ExecuteNeedsStdio with its next step: %s", describe(a))
	}
	return nil
}

// promptTools reads the prompt and the tool list: every tool the prompt
// names is served, and neither names a removed tool.
func (h *agentRun) promptTools(ctx context.Context) ([]string, error) {
	tools, err := h.s.Tools(ctx)
	if err != nil {
		return nil, err
	}
	prompt, err := h.s.Prompt(ctx, infraPrompt, map[string]string{"service": "invoices", "offering": "postgresql"})
	if err != nil {
		return nil, err
	}
	for _, t := range prompt {
		if !slices.Contains(tools, t) {
			return nil, fmt.Errorf("the prompt %s names %s, which this server does not serve (tools: %v)", infraPrompt, t, tools)
		}
	}
	for _, t := range removedTools {
		if slices.Contains(tools, t) || slices.Contains(prompt, t) {
			return nil, fmt.Errorf("the removed tool %s is still served or named by %s", t, infraPrompt)
		}
	}
	if len(prompt) == 0 {
		return nil, fmt.Errorf("the prompt %s names no tool", infraPrompt)
	}
	return prompt, nil
}

// followed holds when calls reach the tools of prompt in the prompt's order
// (by the first call of each); other calls may come between.
func followed(prompt []string, calls []agentmcp.Call) error {
	var firsts []string
	for _, c := range calls {
		if slices.Contains(prompt, c.Tool) && !slices.Contains(firsts, c.Tool) {
			firsts = append(firsts, c.Tool)
		}
	}
	if !slices.Equal(firsts, prompt) {
		return fmt.Errorf("the agent called the prompt's tools as %v, the prompt names %v", firsts, prompt)
	}
	return nil
}

// call calls tool and decodes its answer into out; an error result is an
// error naming its refusal.
func (h *agentRun) call(ctx context.Context, tool string, args, out any) error {
	a, err := h.s.Call(ctx, tool, args)
	if err != nil {
		return err
	}
	if a.IsError {
		return fmt.Errorf("%s answered an error: %s", tool, describe(a))
	}
	if out == nil {
		return nil
	}
	raw := a.Structured
	if raw == nil {
		raw = json.RawMessage(a.Text)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	return nil
}

func describe(a agentmcp.Answer) string {
	if a.Refusal != nil {
		return fmt.Sprintf("%s: %s (next: %s)", a.Refusal.Code, a.Refusal.Message, a.Refusal.CLI)
	}
	return a.Text
}

// configuration is a contract configuration entry, as a consume snippet
// holds one and the person's draft takes it.
type configuration struct {
	Name          string         `json:"name"`
	Ref           string         `json:"ref"`
	Configuration string         `json:"configuration,omitempty"`
	Required      bool           `json:"required"`
	Values        map[string]any `json:"values"`
}

// consumableProvider is one provider of a consumable offering row.
type consumableProvider struct {
	Snippet *struct {
		YAML string `json:"yaml"`
	} `json:"snippet"`
	Classes    []string `json:"classes"`
	Parameters []struct {
		Path     string `json:"path"`
		Required bool   `json:"required"`
		Default  any    `json:"default"`
	} `json:"parameters"`
}

// consumableList is a pacto_fleet_entities answer as the agent reads it:
// its rows' consumable providers and, when the answer was over its cap,
// the call that returns what it left out.
type consumableList struct {
	Meta struct {
		AsOf         time.Time `json:"asOf"`
		Completeness any       `json:"completeness"`
	} `json:"meta"`
	Entities []struct {
		Label      string `json:"label"`
		Consumable *struct {
			Providers []json.RawMessage `json:"providers"`
		} `json:"consumable"`
	} `json:"entities"`
	Capped *struct {
		Rest *struct {
			Tool      string         `json:"tool"`
			Arguments map[string]any `json:"arguments"`
		} `json:"rest"`
	} `json:"capped"`
}

// maxConsumablePages bounds how many capped.rest calls the agent follows.
const maxConsumablePages = 50

// consumablePages reads the consumable offerings that args select and hands
// visit each page, following the call capped.rest names until the answer
// leaves nothing out or visit says it is done: an answer its cap trimmed is
// read again as an agent does, so no row hides behind the cap.
func (h *agentRun) consumablePages(ctx context.Context, args map[string]any, visit func(consumableList) bool) error {
	tool := "pacto_fleet_entities"
	for range maxConsumablePages {
		var list consumableList
		if err := h.call(ctx, tool, args, &list); err != nil {
			return err
		}
		if list.Meta.AsOf.IsZero() || list.Meta.Completeness == nil {
			return errors.New("the consumable list carries no asOf or completeness")
		}
		if visit(list) || list.Capped == nil || list.Capped.Rest == nil {
			return nil
		}
		tool, args = list.Capped.Rest.Tool, list.Capped.Rest.Arguments
	}
	return fmt.Errorf("pacto_fleet_entities still names a capped.rest after %s", words.Count(maxConsumablePages, "page", "pages"))
}

// consumable reads the consumable offerings and builds the database entry
// from the postgresql row's snippet YAML (the row carries no entries).
func (h *agentRun) consumable(ctx context.Context) (configuration, error) {
	var entry configuration
	err := errors.New("pacto_fleet_entities with consumable true lists no postgresql row with a provider")
	if perr := h.consumablePages(ctx, map[string]any{"kind": "offering", "consumable": true, "text": "postgresql"}, func(list consumableList) bool {
		entry, err = postgresqlEntry(list)
		return err == nil
	}); perr != nil {
		return configuration{}, perr
	}
	return entry, err
}

// postgresqlEntry is the database entry of list's postgresql row.
func postgresqlEntry(list consumableList) (configuration, error) {
	for _, e := range list.Entities {
		if e.Label == "postgresql" && e.Consumable != nil && len(e.Consumable.Providers) > 0 {
			var p consumableProvider
			if err := json.Unmarshal(e.Consumable.Providers[0], &p); err != nil {
				return configuration{}, fmt.Errorf("the consumable postgresql row's provider does not read: %w", err)
			}
			entry, err := databaseEntry(p)
			if err != nil {
				// The whole provider as the server answered it, so a red run says why.
				return configuration{}, fmt.Errorf("%w (provider: %.3000s)", err, e.Consumable.Providers[0])
			}
			return entry, nil
		}
	}
	return configuration{}, errors.New("pacto_fleet_entities with consumable true lists no postgresql row with a provider")
}

// databaseEntry is the database entry p's snippet YAML holds: class small
// and every required parameter's default.
func databaseEntry(p consumableProvider) (configuration, error) {
	var sn struct {
		Configurations []configuration `yaml:"configurations"`
	}
	if p.Snippet != nil {
		if err := yaml.Unmarshal([]byte(p.Snippet.YAML), &sn); err != nil {
			return configuration{}, fmt.Errorf("the consumable postgresql row's snippet is not YAML: %w", err)
		}
	}
	if len(sn.Configurations) == 0 || !slices.Contains(p.Classes, "small") {
		return configuration{}, fmt.Errorf("the consumable postgresql row has no configuration snippet or no class small: %+v", p)
	}
	entry := sn.Configurations[0]
	// ponytail: the golden path names its postgresql configuration database,
	// so the resource is invoices-database-staging.
	// The snippet's values hold each required property's default (or its
	// first allowed value): the agent keeps them and picks class small.
	if entry.Values == nil {
		entry.Values = map[string]any{}
	}
	entry.Name, entry.Values["class"] = "database", "small"
	for _, param := range p.Parameters {
		if param.Required && param.Default != nil && entry.Values[param.Path] == nil {
			entry.Values[param.Path] = param.Default
		}
	}
	return entry, nil
}

// draft asks for the invoices draft from the golden path. The dashboard's
// /mcp publishes nothing: it answers the plan as the agent's draft that
// waits for a person (or a refusal with its next step), and the person
// takes it: they create invoices 0.1.0 from the golden path with the
// agent's entry and answer the contract reference.
func (h *agentRun) draft(ctx context.Context, entry configuration) (string, error) {
	a, err := h.s.Call(ctx, "pacto_block_plan", map[string]any{"kind": "golden-path", "name": "invoices", "owner": h.c.namespace,
		"registry": h.c.registry, "version": "0.1.0", "start": map[string]any{"golden_path": h.c.goldenPath},
		"values": map[string]any{"configurations": []configuration{entry}}, "on_behalf_of": h.c.onBehalfOf})
	if err != nil {
		return "", err
	}
	switch {
	case a.Refusal != nil && !a.Refusal.HasNext():
		return "", fmt.Errorf("the golden-path draft was refused without its next step: %s", describe(a))
	case a.Refusal == nil && (!strings.Contains(string(a.Structured), `"intentDigest":"sha256:`) || !strings.Contains(string(a.Structured), `"waitsFor":"person"`)):
		return "", fmt.Errorf("the golden-path plan is no draft that waits for a person: %s", describe(a))
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return "", err
	}
	return h.ask(ctx, "DRAFT", string(raw), "ACCEPTED")
}

// pendingDraft is one draft as pacto_block_drafts lists it.
type pendingDraft struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Author     string `json:"author"`
	ActorClass string `json:"actorClass"`
}

// pendingDrafts is what the grader reads of pacto_block_drafts.
type pendingDrafts struct {
	Drafts []pendingDraft `json:"drafts"`
}

// has reports whether the listing names draft id, written by an agent.
func (p pendingDrafts) has(id string) bool {
	return slices.ContainsFunc(p.Drafts, func(d pendingDraft) bool { return d.ID == id && d.ActorClass == "agent" && d.Author != "" })
}

// pending plans two new contracts over /mcp, which the dashboard stores as
// pending drafts that publish nothing; the agent lists both, withdraws one,
// and a person publishes the other with their own signature (PENDING,
// answered PUBLISHED with what was written), after which it is no longer
// pending. Both claim an external system, which a person publishes as
// planned; a new contract from scratch is a pending draft too, withdrawn.
func (h *agentRun) pending(ctx context.Context) error {
	keep, err := h.pendingPlan(ctx, "ledger", "ledger.acme.test")
	if err != nil {
		return err
	}
	drop, err := h.pendingPlan(ctx, "ledger-old", "ledger-old.acme.test")
	if err != nil {
		return err
	}
	list, err := h.scratchDrafted(ctx)
	if err != nil {
		return err
	}
	if !list.has(keep) || !list.has(drop) {
		return fmt.Errorf("pacto_block_drafts does not list the agent's drafts %s and %s: %+v", keep, drop, list)
	}
	if err := h.call(ctx, "pacto_block_withdraw", map[string]any{"id": drop}, nil); err != nil {
		return err
	}
	if a, err := h.s.Call(ctx, "pacto_block_drafts", map[string]any{"id": drop}); err != nil || a.Refusal == nil || a.Refusal.Code != "NotFound" {
		return fmt.Errorf("the withdrawn draft %s still reads: %v %s", drop, err, describe(a))
	}
	ref, err := h.ask(ctx, "PENDING", keep, "PUBLISHED")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(ref, "oci://") {
		return fmt.Errorf("the person's publish of %s answered %q, no reference", keep, ref)
	}
	list = pendingDrafts{}
	if err := h.call(ctx, "pacto_block_drafts", map[string]any{}, &list); err != nil {
		return err
	}
	// an ambient token's signature drafts it again (a ":draft-" version):
	// it stays pending until a person's own login publishes it
	if drafted := strings.Contains(ref, ":draft-"); list.has(keep) != drafted {
		return fmt.Errorf("the draft %s after the person's publish %s: pending %t", keep, ref, list.has(keep))
	}
	return nil
}

// scratchDrafted plans a new contract from scratch over /mcp, which
// publishes from its plan as every start does: it is stored as the agent's
// pending draft that waits for a person, then withdrawn. It answers the
// pending drafts listed while it was pending.
func (h *agentRun) scratchDrafted(ctx context.Context) (pendingDrafts, error) {
	var list pendingDrafts
	var plan struct {
		Declarations string `json:"declarations"`
		Draft        *struct {
			ID string `json:"id"`
		} `json:"draft"`
	}
	err := h.call(ctx, "pacto_block_plan", map[string]any{"kind": "service", "name": "ledger-scratch",
		"owner": h.c.namespace, "registry": h.c.registry, "start": map[string]any{"scratch": map[string]any{}},
		"on_behalf_of": h.c.onBehalfOf}, &plan)
	if err != nil || plan.Declarations == "" || plan.Draft == nil || plan.Draft.ID == "" {
		return list, fmt.Errorf("a scratch plan over /mcp did not store a pending draft: %v %+v", err, plan)
	}
	if err := h.call(ctx, "pacto_block_drafts", map[string]any{}, &list); err != nil {
		return list, err
	}
	if !list.has(plan.Draft.ID) {
		return list, fmt.Errorf("the scratch draft %s is not pending: %+v", plan.Draft.ID, list)
	}
	return list, h.call(ctx, "pacto_block_withdraw", map[string]any{"id": plan.Draft.ID}, nil)
}

// pendingPlan plans the new contract name, claiming the external system
// identity, over /mcp and answers the id of the pending draft the dashboard
// stored.
func (h *agentRun) pendingPlan(ctx context.Context, name, identity string) (string, error) {
	var plan struct {
		Draft *struct {
			ID         string `json:"id"`
			ActorClass string `json:"actorClass"`
			WaitsFor   string `json:"waitsFor"`
		} `json:"draft"`
	}
	err := h.call(ctx, "pacto_block_plan", map[string]any{"kind": "service", "name": name, "owner": h.c.namespace, "registry": h.c.registry,
		"start": map[string]any{"external": map[string]any{"identity": identity}}, "on_behalf_of": h.c.onBehalfOf}, &plan)
	switch {
	case err != nil:
		return "", err
	case plan.Draft == nil || plan.Draft.ID == "" || plan.Draft.ActorClass != "agent" || plan.Draft.WaitsFor != "person":
		return "", fmt.Errorf("the plan of %s is no pending agent draft that waits for a person: %+v", name, plan.Draft)
	}
	return plan.Draft.ID, nil
}

// planAnswer is what the grader reads of a delivery plan.
type planAnswer struct {
	IntentDigest string `json:"intentDigest"`
	Predicted    string `json:"predicted"`
	Verdicts     []struct {
		Gate   string `json:"gate"`
		Result string `json:"result"`
	} `json:"verdicts"`
	Provision *struct {
		Changes []provisionChange `json:"changes"`
	} `json:"provision"`
}

// provisionChange is one change of a provision plan.
type provisionChange struct {
	Action         string `json:"action"`
	Kind           string `json:"kind"`
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	Configuration  string `json:"configuration"`
	Offering       string `json:"offering"`
	OfferingDigest string `json:"offeringDigest"`
	Destructive    bool   `json:"destructive"`
	DeletionPolicy string `json:"deletionPolicy"`
}

// promote plans the promote of the deploy artifact CI published, lists the
// refusals, reads the impact from the person's 0.1.0 to that revision and
// proposes the promote on behalf of the person; a second person approves it.
// It answers the promote Operation's name.
func (h *agentRun) promote(ctx context.Context, old string) (string, error) {
	req := map[string]any{"namespace": h.c.namespace, "stage": h.c.stage, "to": h.c.deployable,
		"reason": "invoices gets its postgresql database", "on_behalf_of": h.c.onBehalfOf}
	var plan planAnswer
	if err := h.call(ctx, "pacto_delivery_operation_plan", req, &plan); err != nil {
		return "", err
	}
	if plan.IntentDigest == "" || plan.Predicted == "Rejected" {
		return "", fmt.Errorf("the promote plan has no intent digest or is predicted Rejected: %+v", plan)
	}
	if err := h.call(ctx, "pacto_delivery_refusals", map[string]any{}, nil); err != nil {
		return "", err
	}
	if err := h.call(ctx, "pacto_impact", map[string]any{"old_ref": old, "new_ref": h.c.contract}, nil); err != nil {
		return "", err
	}
	name := "agent-invoices-promote"
	propose := map[string]any{"intent_digest": plan.IntentDigest, "correlation_id": "e2e-agent-infra-" + name, "name": name}
	for k, v := range req {
		propose[k] = v
	}
	var proposed struct {
		Operation struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"operation"`
	}
	if err := h.call(ctx, "pacto_delivery_operation_propose", propose, &proposed); err != nil {
		return "", err
	}
	if proposed.Operation.Metadata.Name != name {
		return "", fmt.Errorf("the propose answered the operation %q, want %s", proposed.Operation.Metadata.Name, name)
	}
	_, err := h.ask(ctx, "OP", h.c.namespace+"/"+name, "APPROVED")
	return name, err
}

// agentClass holds when the cluster classified the promote's actor as agent.
func (h *agentRun) agentClass(ctx context.Context, op string) error {
	out, err := kubectl(ctx, "-n", h.c.namespace, "get", "operations.delivery.pacto.trianalab.io", op, "-o", "json")
	if err != nil {
		return err
	}
	var o struct {
		Status struct {
			ActorClass string `json:"actorClass"`
		} `json:"status"`
	}
	if err := json.Unmarshal(out, &o); err != nil {
		return err
	}
	if o.Status.ActorClass != "agent" {
		return fmt.Errorf("the agent's promote %s reads status.actorClass %q, want agent", op, o.Status.ActorClass)
	}
	return nil
}

// provision reads the plan of the provision the promoter raised for the
// running revision, follows it by subscription after a person approves it,
// and reads the database resource Ready and signed, and the planned
// resources (database and backups) and what they compose the only change
// in the inventory.
func (h *agentRun) provision(ctx context.Context) error {
	op, err := h.raisedProvision(ctx, h.c.contract)
	if err != nil {
		return err
	}
	var plan planAnswer
	if err := h.call(ctx, "pacto_delivery_operation_plan", map[string]any{"namespace": h.c.namespace, "stage": h.c.stage, "type": typeProvision,
		"reason": "invoices gets its postgresql database", "on_behalf_of": h.c.onBehalfOf}, &plan); err != nil {
		return err
	}
	ch, err := database(plan)
	if err != nil {
		return err
	}
	if err := createOnly(plan); err != nil {
		return err
	}
	// The agent reads the provision the promoter raised, so the server follows
	// it to its outcome: it proposed nothing itself.
	if err := h.call(ctx, "pacto_delivery_get", map[string]any{"namespace": h.c.namespace, "name": op}, nil); err != nil {
		return err
	}
	updated := make(chan error, 1)
	// A delivery notice names the operation as <namespace>/<name>.
	qualified := h.c.namespace + "/" + op
	// ponytail: the subscription starts before the person is asked and lands in
	// one round trip, while the shell's approval takes seconds.
	go func() {
		_, err := h.s.WaitUpdated(ctx, changesURI, qualified, personWait+clusterWait)
		updated <- err
	}()
	if _, err := h.ask(ctx, "PROVISION", h.c.namespace+"/"+op, "PROVISIONED"); err != nil {
		return err
	}
	if err := <-updated; err != nil {
		return fmt.Errorf("no update on %s named the provision %s: %w", changesURI, qualified, err)
	}
	resource := h.c.xr
	if ch.Kind != "" {
		resource = ch.Kind
	}
	if err := h.settle(ctx, op); err != nil {
		return err
	}
	xrKeys, err := h.xrReady(ctx, resource, ch.Namespace, ch.Name)
	if err != nil {
		return err
	}
	for _, other := range plan.Provision.Changes {
		if other == ch {
			continue
		}
		keys, err := h.xrOf(ctx, other)
		if err != nil {
			return err
		}
		xrKeys = append(xrKeys, keys...)
	}
	if err := h.onlyChanged(ctx, xrKeys); err != nil {
		return err
	}
	return h.reported(ctx, ch.Offering)
}

// database is the provision plan's change of the database configuration,
// the subject the happy case reads Ready and signed; the golden path's
// other configurations (backups) are planned beside it.
func database(plan planAnswer) (provisionChange, error) {
	if plan.Provision != nil {
		for _, ch := range plan.Provision.Changes {
			if ch.Configuration == "database" {
				return ch, nil
			}
		}
	}
	return provisionChange{}, fmt.Errorf("the provision plan holds no change of the database configuration: %+v", plan.Provision)
}

// createOnly holds when every change of plan creates its resource, pinned
// to its offering digest and kept on delete (Orphan, #452 D6), and
// pacto.destructive did not fail.
func createOnly(plan planAnswer) error {
	for _, ch := range plan.Provision.Changes {
		if ch.Action != "create" || ch.OfferingDigest == "" || ch.Destructive || ch.DeletionPolicy != "Orphan" {
			return fmt.Errorf("the provision plan's change is not a create pinned to the offering digest, kept on delete (Orphan): %+v", ch)
		}
	}
	for _, v := range plan.Verdicts {
		if v.Gate == "pacto.destructive" && v.Result == "Fail" {
			return errors.New("the provision plan of a create raised pacto.destructive")
		}
	}
	return nil
}

// raisedProvision waits for the provision Operation the promoter raises on
// the Stage once the revision contract names runs.
func (h *agentRun) raisedProvision(ctx context.Context, contract string) (string, error) {
	var name string
	err := waitFor(ctx, clusterWait, 5*time.Second, func() (bool, error) {
		ops, err := h.operations(ctx)
		for _, o := range ops {
			if o.Spec.Type == typeProvision && o.Spec.Stage == h.c.stage && strings.HasSuffix(o.Spec.Params.To, digestOf(contract)) {
				name = o.Metadata.Name
			}
		}
		return name != "", err
	})
	if err != nil {
		return "", fmt.Errorf("the promoter raised no provision of %s to %s: %w", h.c.stage, contract, err)
	}
	return name, nil
}

func digestOf(ref string) string {
	if _, d, ok := strings.Cut(ref, "@"); ok {
		return d
	}
	return ref
}

// operation is what the grader reads of an Operation.
type operation struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Type   string `json:"type"`
		Stage  string `json:"stage"`
		Params struct {
			To string `json:"to"`
		} `json:"params"`
	} `json:"spec"`
	Status struct {
		Phase string `json:"phase"`
	} `json:"status"`
}

func (h *agentRun) operations(ctx context.Context) ([]operation, error) {
	out, err := kubectl(ctx, "-n", h.c.namespace, "get", "operations.delivery.pacto.trianalab.io", "-o", "json")
	if err != nil {
		return nil, err
	}
	var l struct {
		Items []operation `json:"items"`
	}
	return l.Items, json.Unmarshal(out, &l)
}

// settle waits for op to conclude, then one adapter interval and one Flux
// interval, so what applies asynchronously has applied.
func (h *agentRun) settle(ctx context.Context, op string) error {
	return h.settleIn(ctx, op, "Concluded")
}

// settleIn waits for op to reach one of phases, then one adapter interval
// and one Flux interval.
func (h *agentRun) settleIn(ctx context.Context, op string, phases ...string) error {
	if err := h.waitPhase(ctx, op, phases...); err != nil {
		return err
	}
	return h.intervals(ctx)
}

// waitPhase waits for op to reach one of phases.
func (h *agentRun) waitPhase(ctx context.Context, op string, phases ...string) error {
	err := waitFor(ctx, clusterWait, 5*time.Second, func() (bool, error) {
		ops, err := h.operations(ctx)
		return slices.ContainsFunc(ops, func(o operation) bool { return o.Metadata.Name == op && slices.Contains(phases, o.Status.Phase) }), err
	})
	if err != nil {
		return fmt.Errorf("the operation %s never reached %v: %w", op, phases, err)
	}
	return nil
}

// intervals waits one adapter interval and one Flux interval, so what
// applies asynchronously has applied.
func (h *agentRun) intervals(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(h.c.adapterInterval + h.c.fluxInterval):
		return nil
	}
}

// xrReady waits for the XR the plan named to read Ready and checks it is
// kept on delete; it answers the inventory keys of the XR and what it
// composes.
func (h *agentRun) xrReady(ctx context.Context, resource, ns, name string) ([]string, error) {
	var raw json.RawMessage
	err := waitFor(ctx, clusterWait, 10*time.Second, func() (bool, error) {
		out, err := kubectl(ctx, "-n", ns, "get", resource, name, "-o", "json")
		if err != nil {
			return false, nil //nolint:nilerr // the adapter creates the XR on its next interval
		}
		raw = out
		var x struct {
			Status struct {
				Conditions []struct{ Type, Status string } `json:"conditions"`
			} `json:"status"`
		}
		_ = json.Unmarshal(out, &x)
		return slices.ContainsFunc(x.Status.Conditions, func(c struct{ Type, Status string }) bool { return c.Type == "Ready" && c.Status == "True" }), nil
	})
	if err != nil {
		return nil, fmt.Errorf("the XR %s %s/%s never read Ready: %w (last: %s)", resource, ns, name, err, raw)
	}
	var a struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	var x object
	if err := errors.Join(json.Unmarshal(raw, &a), json.Unmarshal(raw, &x)); err != nil {
		return nil, err
	}
	if p := a.Metadata.Annotations["pacto.trianalab.io/deletion-policy"]; p != "Orphan" {
		return nil, fmt.Errorf("the XR %s/%s carries deletion-policy %q, want Orphan", ns, name, p)
	}
	return append(composed(raw, ns), x.Key()), nil
}

// xrOf waits for the XR of a planned change other than the subject to
// exist, looked up among the inventoried kinds when the plan names no kind,
// and answers the inventory keys of it and what it composes. It does not
// wait for Ready: only the subject is read Ready.
func (h *agentRun) xrOf(ctx context.Context, ch provisionChange) ([]string, error) {
	kinds := strings.Join(h.kinds, ",")
	if ch.Kind != "" {
		kinds = ch.Kind
	}
	var keys []string
	err := waitFor(ctx, clusterWait, 10*time.Second, func() (bool, error) {
		out, err := kubectl(ctx, "get", kinds, "-n", ch.Namespace, "--field-selector", "metadata.name="+ch.Name, "-o", "json")
		if err != nil {
			return false, err
		}
		var l struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(out, &l); err != nil {
			return false, err
		}
		for _, raw := range l.Items {
			var x object
			if err := json.Unmarshal(raw, &x); err != nil {
				return false, err
			}
			if x.Metadata.Namespace == ch.Namespace && x.Metadata.Name == ch.Name {
				keys = append(composed(raw, ch.Namespace), x.Key())
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, fmt.Errorf("the planned %s resource %s/%s never appeared among %s: %w", ch.Configuration, ch.Namespace, ch.Name, kinds, err)
	}
	return keys, nil
}

// onlyChanged holds when the inventory changed only at keys.
func (h *agentRun) onlyChanged(ctx context.Context, keys []string) error {
	after, err := inventory(ctx, h.kinds)
	if err != nil {
		return err
	}
	var other []string
	for _, k := range diff(h.before, after) {
		if !slices.Contains(keys, k) {
			other = append(other, k)
		}
	}
	if len(other) > 0 {
		return fmt.Errorf("the provision changed more than its XR and what it composes: %v", other)
	}
	return nil
}

// reported reads invoices on pacto_fleet_get {entity: true} until its database reads
// Ready in staging with a signed report naming its producer: the snapshot
// the dashboard reads refreshes on an interval.
func (h *agentRun) reported(ctx context.Context, offering string) error {
	// the prompt's last step: read the offering's provisioning status with pacto_fleet_get {offering}
	if _, err := h.s.Call(ctx, "pacto_fleet_get", map[string]any{"offering": cmp.Or(offering, "postgresql")}); err != nil {
		return err
	}
	var last []string
	// The service page outgrows even the full answer, which then leaves out
	// its consumed offerings; the offering's page lists invoices' use of it
	// with the same provisioning statuses.
	pages := []map[string]any{{"entity": true, "kind": "service", "key": "invoices", "detail": "full"}}
	if offering != "" {
		pages = append(pages, map[string]any{"entity": true, "kind": "offering", "key": offering, "detail": "full"})
	}
	err := waitFor(ctx, 5*time.Minute, 20*time.Second, func() (bool, error) {
		last = last[:0]
		for _, args := range pages {
			a, err := h.s.Call(ctx, "pacto_fleet_get", args)
			if err != nil {
				return false, err
			}
			last = append(last, fmt.Sprintf("%s %s: %s", args["kind"], args["key"], statuses(a.Structured)))
			if !a.IsError && provisioned(a.Structured, "staging") {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("pacto_fleet_get {entity: true} never read invoices' database Ready in staging with a signed report: %w (last: %.4000s)", err, strings.Join(last, "; "))
	}
	return nil
}

// provisioned reports whether raw holds a provisioning status for env that
// reads Ready, verified (signed) and names its producer.
func provisioned(raw json.RawMessage, env string) bool {
	var v any
	_ = json.Unmarshal(raw, &v)
	var walk func(any) bool
	walk = func(v any) bool {
		switch t := v.(type) {
		case map[string]any:
			if t["environment"] == env && t["phase"] == "Ready" && t["verified"] == true && t["producer"] != nil && t["producer"] != "" {
				return true
			}
			for _, c := range t {
				if walk(c) {
					return true
				}
			}
		case []any:
			return slices.ContainsFunc(t, walk)
		}
		return false
	}
	return walk(v)
}

// statuses is what raw says of provisioning, for a failure: every object
// carrying a phase, and what its cap left out.
func statuses(raw json.RawMessage) string {
	var v any
	_ = json.Unmarshal(raw, &v)
	var out []any
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if _, ok := t["phase"]; ok {
				out = append(out, t)
				return
			}
			if c, ok := t["capped"]; ok {
				out = append(out, map[string]any{"capped": c})
			}
			for _, c := range t {
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	walk(v)
	b, _ := json.Marshal(out)
	return string(b)
}

// ask writes request (holding body) in the handshake directory and waits for
// the shell's answer file; it answers its content.
func (h *agentRun) ask(ctx context.Context, request, body, answer string) (string, error) {
	fmt.Printf("%s=%s\n", request, body)
	if err := os.WriteFile(filepath.Join(h.c.handshake, request), []byte(body), 0o600); err != nil {
		return "", err
	}
	var got []byte
	err := waitFor(ctx, personWait, 2*time.Second, func() (bool, error) {
		b, err := os.ReadFile(filepath.Join(h.c.handshake, answer))
		got = b
		return err == nil, nil
	})
	if err != nil {
		return "", fmt.Errorf("the person never answered %s with %s: %w", request, answer, err)
	}
	return strings.TrimSpace(string(got)), nil
}

// waitFor runs cond every interval until it holds, fails or timeout passes.
func waitFor(ctx context.Context, timeout, every time.Duration, cond func() (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		ok, err := cond()
		switch {
		case err != nil:
			return err
		case ok:
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
	}
}
