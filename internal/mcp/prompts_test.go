package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

var promptNames = []string{"pacto_create_infrastructure", "pacto_promote", "pacto_investigate", "fix_problem", "fix_all_in_scope", "prepare_decision"}

// pactoNames are the tool, prompt and change-topic names a text uses.
var pactoNames = regexp.MustCompile(`pacto_[a-z_]+|pacto://changes/[a-z]+`)

// liveDeliveryModes is the composed server with a live fleet.
func liveDeliveryModes(t *testing.T) Modes {
	m := composedModes(t, true)
	m.Fleet.Live = true
	return m
}

// fleetOnlyModes is a fleet server with impact and no delivery.
func fleetOnlyModes(t *testing.T) Modes {
	return Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{Impact: stubImpact(nil, nil, nil)}}}
}

func promptOn(t *testing.T, server *mcpsdk.Server, name string, args map[string]string) string {
	t.Helper()
	res, err := catalogSession(t, server).GetPrompt(context.Background(), &mcpsdk.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("GetPrompt(%s): %v", name, err)
	}
	return res.Messages[0].Content.(*mcpsdk.TextContent).Text
}

// namesOnlyServed fails for a name in text, split at sep, that s does not
// serve and text does not mark not served here (cold test r3 C14).
func namesOnlyServed(t *testing.T, what, text, sep string, s served) {
	t.Helper()
	for _, piece := range strings.Split(text, sep) {
		for _, n := range pactoNames.FindAllString(piece, -1) {
			if !s(n) && !strings.Contains(text, n+notServedHere) && !strings.HasPrefix(n, changesURI) {
				t.Errorf("%s names %s, which the server does not serve, without saying where it runs: %q", what, n, piece)
			}
		}
	}
}

func TestPromptsListed(t *testing.T) {
	var got []string
	for p, err := range catalogSession(t, mustNew("test", Authoring{}, liveDeliveryModes(t))).Prompts(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, p.Name)
		if p.Description == "" || p.Title == "" {
			t.Errorf("%s has no title or description", p.Name)
		}
	}
	slices.Sort(got)
	want := slices.Sorted(slices.Values(promptNames))
	if !slices.Equal(got, want) {
		t.Errorf("prompts = %v, want %v", got, want)
	}
}

func TestCreatePromptNamesOnlyServedTools(t *testing.T) {
	ctx := context.Background()
	for name, server := range map[string]*mcpsdk.Server{
		"fleet only":      mustNew("test", Authoring{}, fleetOnlyModes(t)),
		"live delivery":   mustNew("test", Authoring{}, liveDeliveryModes(t)),
		"remote, no mode": mustNew("test", Authoring{Remote: true}, Modes{}),
	} {
		s := servedNames(ctx, server)
		for _, p := range promptNames {
			namesOnlyServed(t, name+" "+p, promptOn(t, server, p, map[string]string{"service": "orders"}), "\n", s)
		}
	}
	text := promptOn(t, mustNew("test", Authoring{}, fleetOnlyModes(t)), "pacto_create_infrastructure", nil)
	if !strings.Contains(text, "pacto_delivery_operation_plan"+notServedHere) || !strings.Contains(text, RestartCommand("<registry>")) ||
		!strings.Contains(text, "--intent-digest <the plan's intentDigest> --on-behalf-of <their Kubernetes username>") {
		t.Errorf("a fleet-only server's create prompt does not say where the plan runs:\n%s", text)
	}
	remote := promptOn(t, mustNew("test", Authoring{Remote: true}, Modes{}), "pacto_create_infrastructure", nil)
	for _, want := range []string{"pacto_edit" + notServedHere, "pacto_block_list" + notServedHere, askRestart + RestartCommand("<registry>")} {
		if !strings.Contains(remote, want) {
			t.Errorf("a remote server's create prompt lacks %q:\n%s", want, remote)
		}
	}
	if strings.Contains(promptOn(t, mustNew("test", Authoring{}, liveDeliveryModes(t)), "pacto_create_infrastructure", nil), notServedHere) {
		t.Error("a live delivery server's create prompt says a step is not served")
	}
}

func TestCreatePromptFollowsPattern(t *testing.T) {
	text := promptOn(t, mustNew("test", Authoring{}, liveDeliveryModes(t)), "pacto_create_infrastructure", map[string]string{"service": "orders", "offering": "postgresql"})
	at := func(s string) int {
		i := strings.Index(text, s)
		if i < 0 {
			t.Fatalf("the create prompt does not say %q:\n%s", s, text)
		}
		return i
	}
	order := []int{at("Plan the provision"), at("Confirm and propose"), at("propose with pacto_delivery_operation_propose"), at("subscribe to pacto://changes/delivery")}
	if !slices.IsSorted(order) {
		t.Errorf("the steps are out of order (plan, confirm, propose, outcome): %v", order)
	}
	for _, want := range []string{"correlation_id", "a person approves production and destructive provisioning, and you never approve", writePattern,
		"checkout of orders", "consumable true, once with text set to each of postgresql"} {
		at(want)
	}
}

func TestCreatePromptUsesPlanGateAndTunableOnly(t *testing.T) {
	text := promptOn(t, mustNew("test", Authoring{}, liveDeliveryModes(t)), "pacto_create_infrastructure", nil)
	for _, want := range []string{"Values marked x-pacto-tier contract are set once for every environment", "never invent a value with no default and no enum",
		"Proceed when predicted reads Proceeds or Held and no entry in verdicts", heldOnUnknown, "act on the refusal code's next step", "type delivery.pacto.trianalab.io/provision",
		"checkout of <service>"} {
		if !strings.Contains(text, want) {
			t.Errorf("the create prompt lacks %q", want)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "pacto_impact") && (regexp.MustCompile(`\bgates?\b`).MatchString(line) || strings.Contains(line, "Proceed")) {
			t.Errorf("the create prompt makes pacto_impact a gate: %q", line)
		}
	}
}

func TestPromoteAndInvestigatePromptsUseArguments(t *testing.T) {
	server := mustNew("test", Authoring{}, liveDeliveryModes(t))
	promote := promptOn(t, server, "pacto_promote", map[string]string{"service": "orders", "stage": "prod"})
	for _, want := range []string{"subject orders", "stage prod", "you never approve", writePattern} {
		if !strings.Contains(promote, want) {
			t.Errorf("the promote prompt lacks %q", want)
		}
	}
	both := promptOn(t, server, "pacto_investigate", map[string]string{"service": "orders", "attention_code": "RANGE_UNSATISFIED"})
	if !strings.Contains(both, "pacto_fleet_attention with service orders and keep the items with code RANGE_UNSATISFIED.") {
		t.Errorf("the investigate prompt ignores its arguments:\n%s", both)
	}
	none := promptOn(t, server, "pacto_investigate", nil)
	if !strings.Contains(none, "Start at pacto_fleet_attention. ") || !strings.Contains(none, "use the cluster directly only under emergency access") {
		t.Errorf("the investigate prompt with no argument:\n%s", none)
	}
}

func TestFlowResourcesListed(t *testing.T) {
	for _, c := range []struct {
		name  string
		modes Modes
		want  []string
	}{
		{"live delivery", liveDeliveryModes(t), []string{flowAttentionURI, flowOfferingsURI, flowStagesURI}},
		{"fleet only", fleetOnlyModes(t), []string{flowAttentionURI, flowOfferingsURI}},
		{"no mode", Modes{}, nil},
	} {
		var got []string
		for _, u := range resourceURIs(t, catalogSession(t, mustNew("test", Authoring{}, c.modes))) {
			if strings.HasPrefix(u, "pacto://flows/") {
				got = append(got, u)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: flows = %v, want %v", c.name, got, c.want)
		}
	}
}

func readFlow(t *testing.T, server *mcpsdk.Server, uri string) (flowAnswer, json.RawMessage) {
	t.Helper()
	var out struct {
		flowAnswer
		Flow json.RawMessage `json:"flow"`
	}
	if err := json.Unmarshal([]byte(readResourceText(t, catalogSession(t, server), uri)), &out); err != nil {
		t.Fatal(err)
	}
	return out.flowAnswer, out.Flow
}

func TestFlowAttentionCarriesMetaAndRest(t *testing.T) {
	a, raw := readFlow(t, mustNew("test", Authoring{}, fleetOnlyModes(t)), flowAttentionURI)
	var list fleet.AttentionList
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	if list.Meta.AsOf.IsZero() || list.Meta.Completeness == "" || a.Rest.Tool != "pacto_fleet_attention" || a.Limit != fleet.Budgets().Defaults.PageSize {
		t.Errorf("attention flow = %+v, %+v", a, list.Meta)
	}
}

func TestFlowOfferingsUsesCallersView(t *testing.T) {
	offerings := func(view FleetView) []fleet.EntityRef {
		a, raw := readFlow(t, mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(consumableFleet(t)), Opts: FleetOptions{View: view}}}), flowOfferingsURI)
		var list fleet.EntityList
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		if a.Rest.Tool != "pacto_fleet_entities" || a.Rest.Arguments["consumable"] != true {
			t.Errorf("rest = %+v", a.Rest)
		}
		return list.Entities
	}
	if all := offerings(nil); len(all) != 1 || all[0].Consumable == nil {
		t.Fatalf("offerings = %+v, want postgresql", all)
	}
	var seen *auth.TokenInfo
	hidden := offerings(func(_ context.Context, caller *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		seen = caller
		return q.Restrict(func(_, ns string) bool { return ns != "secret" }, nil), nil
	})
	if len(hidden) != 0 || seen != nil {
		t.Errorf("a reader who cannot see namespace secret got %+v (caller %v)", hidden, seen)
	}
	// A signed-in reader's token reaches the view.
	token := &auth.TokenInfo{UserID: "ana"}
	view := func(_ context.Context, caller *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		seen = caller
		return q, nil
	}
	if _, err := flowQuery(context.Background(), &mcpsdk.ReadResourceRequest{Extra: &mcpsdk.RequestExtra{TokenInfo: token}}, staticFleet(consumableFleet(t)), view); err != nil || seen != token {
		t.Errorf("the view read caller %v (%v), want ana", seen, err)
	}
}

func TestFlowStagesFitTheCap(t *testing.T) {
	big := func(perItem int) DeliveryReads {
		return func(_ context.Context, route string, q url.Values) (json.RawMessage, error) {
			n, _ := strconv.Atoi(q.Get("limit"))
			return json.RawMessage(`{"route":"` + route + `","pad":"` + strings.Repeat("x", n*perItem) + `"}`), nil
		}
	}
	for _, c := range []struct {
		perItem, limit int
	}{{10, 50}, {1000, 6}, {100000, 1}} {
		a, raw := readFlow(t, mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: big(c.perItem)}}), flowStagesURI)
		if a.Limit != c.limit || a.Rest.Tool != "pacto_delivery_environments" || !strings.Contains(string(raw), `"route":"environments"`) {
			t.Errorf("%d bytes per Stage: limit %d, rest %+v, want limit %d", c.perItem, a.Limit, a.Rest, c.limit)
		}
	}
}

func TestFlowReadErrors(t *testing.T) {
	broken := errors.New("broken")
	for name, c := range map[string]struct {
		modes Modes
		uri   string
	}{
		"fleet source": {Modes{Fleet: &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return nil, broken }}}, flowAttentionURI},
		"offerings":    {Modes{Fleet: &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return nil, broken }}}, flowOfferingsURI},
		"stages":       {Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: (&stubReads{err: broken}).reads}}, flowStagesURI},
		"bad body":     {Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: (&stubReads{bodies: map[string]string{"environments": "{"}}).reads}}, flowStagesURI},
	} {
		_, err := catalogSession(t, mustNew("test", Authoring{}, c.modes)).ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: c.uri})
		if err == nil {
			t.Errorf("%s: read %s succeeded", name, c.uri)
		}
	}
}

func TestAgentContextNamesEveryRegisteredTool(t *testing.T) {
	text := AgentContext(func(string) bool { return true })
	tools := widestTools(t)
	for name, tl := range tools {
		if !isAlias(tl) && !strings.Contains(text, name) {
			t.Errorf("the agent context does not name %s", name)
		}
	}
	for _, n := range pactoNames.FindAllString(text, -1) {
		if tools[n] == nil && !slices.Contains(promptNames, n) && !slices.Contains(topicURIs(), n) {
			t.Errorf("the agent context names %s, which no server registers", n)
		}
	}
	for _, want := range []string{"declared in a contract, observed at runtime or", "Unknown is never positive", "plan, impact, confirm or sign, result",
		string(fleet.TopicClusters), "CursorExpired", "PlanStale", "- call: ", "Operate through Pacto; use the cluster directly only under emergency access", flowOfferingsURI,
		"- " + refusalsURI + ": "} { // the refusal catalog is a resource the context names (unified audit U53)
		if !strings.Contains(text, want) {
			t.Errorf("the agent context lacks %q", want)
		}
	}
}

func TestAgentContextResourceNamesOnlyServedTools(t *testing.T) {
	ctx := context.Background()
	server := mustNew("test", Authoring{Remote: true}, fleetOnlyModes(t))
	session := catalogSession(t, server)
	res, err := session.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: agentContextURI})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Contents[0].Text
	s := servedNames(ctx, server)
	for _, n := range pactoNames.FindAllString(text, -1) {
		if !s(n) && !strings.Contains(text, n+notServedHere) {
			t.Errorf("the agent context of a remote fleet server names %s, which it does not serve", n)
		}
	}
	if !strings.Contains(text, "pacto_fleet_explain") || strings.Contains(text, "pacto://changes/") || strings.Contains(text, flowStagesURI) {
		t.Errorf("the agent context of a static fleet server:\n%s", text)
	}
}

func TestOnlyLiveInstructionsNameTopics(t *testing.T) {
	if !strings.Contains(instructionsFor(Authoring{}, liveDeliveryModes(t)), "Subscribe to pacto://changes/fleet") ||
		strings.Contains(instructionsFor(Authoring{}, fleetOnlyModes(t)), "Subscribe to") {
		t.Error("only a live server's instructions name the change topics")
	}
}

func TestServedOver(t *testing.T) {
	stdio, err := ServedOver("stdio", false, false)
	if err != nil || !stdio("pacto_edit") {
		t.Errorf("stdio serves pacto_edit: %v", err)
	}
	http, err := ServedOver("http", false, false)
	if err != nil || http("pacto_edit") || !http("pacto_schema") || !http("pacto_block_plan") || http("pacto_block_publish") {
		t.Errorf("http: %v", err)
	}
	if _, err := ServedOver("ws", false, false); err == nil || !strings.Contains(err.Error(), "stdio or http") {
		t.Errorf("ws: %v", err)
	}
	if strings.Contains(AgentContext(http), "pacto_edit") {
		t.Error("the http agent context names pacto_edit")
	}
}

// promptSteps is the _meta steps of the prompt name on server.
func promptSteps(t *testing.T, server *mcpsdk.Server, name string, args map[string]string) ([]stepCall, string) {
	t.Helper()
	res, err := catalogSession(t, server).GetPrompt(context.Background(), &mcpsdk.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("GetPrompt(%s): %v", name, err)
	}
	b, _ := json.Marshal(res.Meta[stepsMetaKey])
	var calls []stepCall
	if err := json.Unmarshal(b, &calls); err != nil {
		t.Fatalf("%s: %s", name, b)
	}
	return calls, res.Messages[0].Content.(*mcpsdk.TextContent).Text
}

// stepsMatchText fails for a call of the prompt name on server that is
// numbered outside its text or required with a condition, and for a name
// its text holds that no call lists.
func stepsMatchText(t *testing.T, server *mcpsdk.Server, name string) {
	t.Helper()
	calls, text := promptSteps(t, server, name, map[string]string{"service": "payments", "stage": "prod"})
	text, _, _ = strings.Cut(text, "\n\nThis server does not serve") // the restart line names pacto_capabilities
	var named []string
	for _, c := range calls {
		named = append(named, c.Tool+c.Resource)
		if c.Step < 1 || !strings.Contains(text, strconv.Itoa(c.Step)+". ") || c.Required == (c.When != "") {
			t.Errorf("%s: %+v", name, c)
		}
	}
	for _, n := range pactoNames.FindAllString(text, -1) {
		if !slices.Contains(named, n) {
			t.Errorf("%s names %s in its text and not in its steps %v", name, n, named)
		}
	}
}

// TestFlowPromptsCarrySteps: the three flow prompts list every call their
// text names in _meta, in order, as {tool or resource, required}; a call
// made only on a condition or on another server is not required and says
// why, and the agent prompts carry none.
func TestFlowPromptsCarrySteps(t *testing.T) {
	live := mustNew("test", Authoring{}, liveDeliveryModes(t))
	for _, server := range []*mcpsdk.Server{live, mustNew("test", Authoring{}, fleetOnlyModes(t))} {
		for _, name := range promptNames[:3] {
			stepsMatchText(t, server, name)
		}
	}
	if calls, _ := promptSteps(t, live, "fix_problem", map[string]string{"code": "X"}); calls != nil {
		t.Errorf("fix_problem: %+v", calls)
	}
}

// lastPlan is the index of the last operation plan in calls, -1 for none:
// the create flow plans a promote before its provision.
func lastPlan(calls []stepCall) int {
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Tool == "pacto_delivery_operation_plan" {
			return i
		}
	}
	return -1
}

// provisionStepsHold says the provision plan (after the promote's) is
// required and ends a refused flow, the refusals after it are read
// only then, and the delivery changes are subscribed to.
// A step past the published revision may run only when the person asked
// for a running change (running): that is the create flow's stopping rule.
func provisionStepsHold(calls []stepCall) bool {
	plan := lastPlan(calls)
	held := func(c stepCall) bool { return c.Required || c.When == running }
	return plan >= 0 && held(calls[plan]) && calls[plan].StopWhen != "" && calls[plan+1].Tool == "pacto_delivery_refusals" && !calls[plan+1].Required &&
		slices.ContainsFunc(calls, func(c stepCall) bool { return c.Resource == "pacto://changes/delivery" && held(c) })
}

// TestFlowPromptStepConditions: the operation of an investigation, the
// refusals of a refused provision and a tool another server serves are not
// required; the provision plan ends the flow when it refuses.
func TestFlowPromptStepConditions(t *testing.T) {
	live := mustNew("test", Authoring{}, liveDeliveryModes(t))
	calls, _ := promptSteps(t, live, "pacto_investigate", nil)
	if len(calls) != 4 || calls[0] != (stepCall{Step: 1, Tool: "pacto_fleet_attention", Required: true}) ||
		calls[2] != (stepCall{Step: 3, Tool: "pacto_impact", When: drillOutNamesImpact}) ||
		calls[3].Tool != "pacto_delivery_operation_plan" || calls[3].Required || !strings.Contains(calls[3].When, "the fix is an operation") {
		t.Errorf("investigate: %+v", calls)
	}
	if text := promptOn(t, live, "pacto_investigate", nil); !strings.Contains(text, "When the drill out lists no consumers and names no pacto_impact call, skip this call.") {
		t.Errorf("the investigate prompt does not say when pacto_impact is skipped:\n%s", text)
	}
	calls, _ = promptSteps(t, mustNew("test", Authoring{}, fleetOnlyModes(t)), "pacto_promote", map[string]string{"service": "payments", "stage": "prod"})
	if i := slices.IndexFunc(calls, func(c stepCall) bool { return c.Tool == "pacto_delivery_candidates" }); i < 0 || calls[i].Required ||
		!strings.Contains(calls[i].When, "does not serve") {
		t.Errorf("promote on a fleet server: %+v", calls)
	}
}

// TestCreateFlowStepsHold: the provision plan ends the create flow when it
// refuses, and its operation steps run only on a running change.
func TestCreateFlowStepsHold(t *testing.T) {
	live := mustNew("test", Authoring{}, liveDeliveryModes(t))
	calls, _ := promptSteps(t, live, "pacto_create_infrastructure", map[string]string{"service": "payments"})
	if !provisionStepsHold(calls) {
		t.Errorf("create: %+v", calls)
	}
	// the create flow's steps keep its description: past the published
	// revision only when the person asked for a running change, on every
	// branch (unified audit R12-36)
	for _, c := range calls {
		if (c.Tool == "pacto_delivery_operation_plan" || c.Tool == "pacto_delivery_operation_propose") && c.When != running {
			t.Errorf("create: %s runs %q, not only on a running change", c.Tool, c.When)
		}
	}
}

// TestInstructionsOpenWithAgentContext: the instructions open with the
// sentence that points at the flow prompts, pacto_impact and pacto_feedback,
// so a client that shows only their start keeps it.
func TestInstructionsOpenWithAgentContext(t *testing.T) {
	for name, m := range map[string]Modes{"none": {}, "fleet only": fleetOnlyModes(t), "live delivery": liveDeliveryModes(t)} {
		got := instructionsFor(Authoring{}, m)
		if first, _, _ := strings.Cut(got, "\n\n"); first != agentContextSentence() || !strings.Contains(first, "pacto_feedback") {
			t.Errorf("%s: instructions open with %q", name, first)
		}
	}
}

// TestCreateStepsOutsideOneTurnAreConditional: on a draft server the
// offering is added only when the contract lacks it and every provision
// call waits for a person to publish the draft, so only finding the
// offering is required; beside the contract files the edit is
// conditional and so is the provision, which runs only on a running change.
func TestCreateStepsOutsideOneTurnAreConditional(t *testing.T) {
	args := map[string]string{"service": "orders"}
	drafts := func(name string) bool { return name != "pacto_edit" && name != "pacto_check" }
	calls := flowPrompts[0].meta(args, drafts)[stepsMetaKey].([]stepCall)
	if got := requiredCalls(calls); !slices.Equal(got, []string{"pacto_fleet_entities"}) {
		t.Errorf("draft server requires %v", got)
	}
	for _, c := range calls[1:] {
		if want := running; c.Tool == "pacto_block_get" || (c.Tool == "pacto_block_list" && c.When == noneConsumable) {
			continue
		} else if c.Tool == "pacto_block_plan" {
			want = notDeclared
			if c.When != want {
				t.Errorf("draft server: %+v", c)
			}
		} else if c.When != want && c.Tool != "pacto_delivery_refusals" {
			t.Errorf("draft server: %+v", c)
		}
	}
	if !strings.Contains(strings.Join(flowPrompts[0].text(args, drafts), "\n"), "Skip this step when the contract already uses the offerings") {
		t.Error("the draft step does not say when it is skipped")
	}
	all := func(string) bool { return true }
	calls = flowPrompts[0].meta(args, all)[stepsMetaKey].([]stepCall)
	// beside the contract files too, the provision runs only on a running
	// change, as the description says (unified audit R12-36)
	if got, want := requiredCalls(calls), []string{"pacto_fleet_entities"}; !slices.Equal(got, want) {
		t.Errorf("stdio server requires %v, want %v", got, want)
	}
	if i := slices.IndexFunc(calls, func(c stepCall) bool { return c.Tool == "pacto_edit" }); calls[i].Required || calls[i].When != notDeclared {
		t.Errorf("stdio server edit: %+v", calls[i])
	}
}

// TestCreatePublishesAndPromotesBeforeProvision: a provision plans the
// revision the Stage runs, so the edited contract is published and promoted
// first, each only when the edit was made; beside the contract files the
// prompt says which edit and publish path fits an agent with no checkout.
func TestCreatePublishesAndPromotesBeforeProvision(t *testing.T) {
	args := map[string]string{"service": "orders"}
	type call struct{ tool, when string }
	order := func(s served) []call {
		var out []call
		for _, c := range flowPrompts[0].meta(args, s)[stepsMetaKey].([]stepCall) {
			out = append(out, call{c.Tool + c.Resource, c.When})
		}
		return out[:min(len(out), 10)]
	}
	all := func(string) bool { return true }
	want := []call{{"pacto_fleet_entities", ""}, {"pacto_block_list", noneConsumable}, {"pacto_block_get", needParams}, {"pacto_edit", notDeclared}, {"pacto_impact", afterEdit}, {"pacto_check", checkout},
		{"pacto_block_plan", noCheckout}, {"pacto_block_publish", tryFirst}, {"pacto_publish", notDeclared}, {"pacto_block_publish", noCheckout}}
	if got := order(all); !slices.Equal(got, want) {
		t.Errorf("stdio server: %v, want %v", got, want)
	}
	text := strings.Join(flowPrompts[0].text(args, all), "\n")
	for _, w := range []string{"pacto_edit in the service's folder", "With no checkout, call pacto_block_plan with kind service, name orders",
		"call pacto_publish so a Stage can take the revision", "the person runs the acceptCommand it answers", "type delivery.pacto.trianalab.io/promote"} {
		if !strings.Contains(text, w) {
			t.Errorf("the create prompt lacks %q:\n%s", w, text)
		}
	}
	local := func(n string) bool { return n == "pacto_edit" || n == "pacto_check" || n == "pacto_fleet_entities" }
	if text := strings.Join(flowPrompts[0].text(args, local), "\n"); !strings.Contains(text, "run pacto publish in the folder") || strings.Contains(text, "pacto_block") {
		t.Errorf("a server with no publish tool: %s", text)
	}
	drafts := func(name string) bool { return name != "pacto_edit" && name != "pacto_check" }
	want = []call{{"pacto_fleet_entities", ""}, {"pacto_block_list", noneConsumable}, {"pacto_block_get", needParams}, {"pacto_block_plan", notDeclared}, {"pacto_delivery_operation_plan", running}, {"pacto_delivery_operation_propose", running}}
	if got := order(drafts)[:6]; !slices.Equal(got, want) {
		t.Errorf("draft server: %v, want %v", got, want)
	}
}

// TestPlanFlowsProposeOnUnknown: an Unknown verdict never counts as Pass
// and never stops a provision or promote flow: the plan is Held, the agent
// proposes it and a person decides. Only Rejected, Waits or Fail stop it,
// and the agent context says the same.
func TestPlanFlowsProposeOnUnknown(t *testing.T) {
	if strings.Contains(planRefused, "Unknown") || !strings.Contains(planRefused, "Fail") || !strings.Contains(planRefused, "Rejected or Waits") {
		t.Errorf("planRefused = %q", planRefused)
	}
	live := mustNew("test", Authoring{}, liveDeliveryModes(t))
	for name, args := range map[string]map[string]string{"pacto_create_infrastructure": {"service": "orders"}, "pacto_promote": {"service": "orders", "stage": "prod"}} {
		text := promptOn(t, live, name, args)
		if !strings.Contains(text, heldOnUnknown) || strings.Contains(text, "Fail or Unknown") || strings.Contains(text, "reads Pass") {
			t.Errorf("%s does not propose on Unknown:\n%s", name, text)
		}
		calls, _ := promptSteps(t, live, name, args)
		if i := lastPlan(calls); i < 0 || calls[i].StopWhen != planRefused {
			t.Errorf("%s: %+v", name, calls)
		}
	}
	ctx := AgentContext(func(string) bool { return true })
	if !strings.Contains(ctx, "Unknown never counts as Pass: the plan is Held, so propose\n   it and a person decides.") || strings.Contains(ctx, "verdicts pass") {
		t.Errorf("the agent context does not propose on Unknown:\n%s", ctx)
	}
}

// requiredCalls is the tool or resource of each required call in calls.
func requiredCalls(calls []stepCall) []string {
	var out []string
	for _, c := range calls {
		if c.Required {
			out = append(out, c.Tool+c.Resource)
		}
	}
	return out
}

// TestPromoteRequiresImpactBeforePropose: a promote run is scored on
// pacto_impact before the propose.
func TestPromoteRequiresImpactBeforePropose(t *testing.T) {
	got := requiredCalls(flowPrompts[1].meta(map[string]string{"service": "orders", "stage": "prod"}, func(string) bool { return true })[stepsMetaKey].([]stepCall))
	if i, j := slices.Index(got, "pacto_impact"), slices.Index(got, "pacto_delivery_operation_propose"); i < 0 || j < i {
		t.Errorf("promote requires %v", got)
	}
}

// TestCreateInfrastructurePromptNamesNext: on a server that plans service
// drafts, the create prompt tells the agent to fill each slot the plan
// returns with the call in its next field.
func TestCreateInfrastructurePromptNamesNext(t *testing.T) {
	served := func(name string) bool { return name != "pacto_edit" && name != "pacto_check" }
	text := strings.Join(flowPrompts[0].text(map[string]string{"service": "obs-platform"}, served), "\n")
	if !strings.Contains(text, "Fill each slot the plan returns, with the call in its next field.") {
		t.Fatalf("%s", text)
	}
}

// TestServerForIsTheRestartCommand: a prompt names the one restart command
// initialize and pacto_capabilities name, for delivery and the fleet alike
// (unified audit U53).
func TestServerForIsTheRestartCommand(t *testing.T) {
	for _, tool := range []string{"pacto_delivery_operation_plan", "pacto_fleet_get"} {
		if got := serverFor(tool); !strings.HasPrefix(got, RestartCommand("<registry>")) {
			t.Errorf("%s: %s", tool, got)
		}
	}
}
