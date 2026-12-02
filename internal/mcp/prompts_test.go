package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/fleet"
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
// serve in a piece that does not say where it runs (pacto mcp ...).
func namesOnlyServed(t *testing.T, what, text, sep string, s served) {
	t.Helper()
	for _, piece := range strings.Split(text, sep) {
		for _, n := range pactoNames.FindAllString(piece, -1) {
			if !s(n) && !strings.Contains(piece, "pacto mcp") {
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
	if !strings.Contains(text, "does not serve pacto_delivery_operation_plan: connect to the dashboard /mcp or start pacto mcp --delivery") {
		t.Errorf("a fleet-only server's create prompt does not say where the plan runs:\n%s", text)
	}
	remote := promptOn(t, mustNew("test", Authoring{Remote: true}, Modes{}), "pacto_create_infrastructure", nil)
	for _, want := range []string{"pacto_edit: start pacto mcp --transport stdio", "pacto_fleet_entities: start pacto mcp --fleet", "pacto://changes/delivery: connect to the dashboard"} {
		if !strings.Contains(remote, want) {
			t.Errorf("a remote server's create prompt lacks %q:\n%s", want, remote)
		}
	}
	if strings.Contains(promptOn(t, mustNew("test", Authoring{}, liveDeliveryModes(t)), "pacto_create_infrastructure", nil), "does not serve") {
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
	order := []int{at("Plan the provision"), at("call pacto_impact"), at("Confirm:"), at("Propose with pacto_delivery_operation_propose"), at("subscribe to pacto://changes/delivery")}
	if !slices.IsSorted(order) {
		t.Errorf("the steps are out of order (plan, impact, confirm, propose, outcome): %v", order)
	}
	for _, want := range []string{"correlation_id", "A person approves production and destructive provisioning; you never approve", writePattern,
		"the contract of orders", "consumable true and text postgresql"} {
		at(want)
	}
}

func TestCreatePromptUsesPlanGateAndTunableOnly(t *testing.T) {
	text := promptOn(t, mustNew("test", Authoring{}, liveDeliveryModes(t)), "pacto_create_infrastructure", nil)
	for _, want := range []string{"Set only the parameters the offering schema marks x-pacto-tier: tunable", "contract-tier values come from the offering and you never set them",
		"Proceed only when predicted reads Proceeds or Held and every entry in verdicts", "act on the refusal code's next step", "type delivery.pacto.trianalab.io/provision",
		"the contract of <service>"} {
		if !strings.Contains(text, want) {
			t.Errorf("the create prompt lacks %q", want)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "pacto_impact") && (strings.Contains(line, "gate") || strings.Contains(line, "Proceed")) {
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
	if !strings.Contains(none, "Start at pacto_fleet_attention. ") || !strings.Contains(none, "use the cluster directly only for break-glass") {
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
		string(fleet.TopicClusters), "CursorExpired", "PlanStale", "- call: ", "Operate through Pacto; use the cluster directly only for break-glass", flowOfferingsURI} {
		if !strings.Contains(text, want) {
			t.Errorf("the agent context lacks %q", want)
		}
	}
}

// TestMCPReferenceNamesEveryTool: the hand-written MCP reference names every
// tool, prompt and resource the widest servers register, and every pacto_
// name it uses is registered, a family prefix (pacto_fleet_*), a prompt or a
// row of its removed-tools table.
func TestMCPReferenceNamesEveryTool(t *testing.T) {
	b, err := os.ReadFile("../../docs/mcp-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	tools := widestTools(t)
	names := slices.Concat(slices.Collect(maps.Keys(tools)), promptNames, topicURIs(), []string{agentContextURI, refusalsURI,
		catalogURI, catalogClosureURI, flowAttentionURI, flowStagesURI, flowOfferingsURI})
	for _, name := range names {
		if !strings.Contains(text, "`"+name) {
			t.Errorf("docs/mcp-reference.md does not name %s", name)
		}
	}
	removed := text[strings.Index(text, "## Tool names, aliases and removed tools"):]
	removed = removed[:strings.Index(removed, "\n## ")+1]
	for _, n := range regexp.MustCompile(`pacto_[a-z_]+`).FindAllString(text, -1) {
		family := strings.HasSuffix(n, "_") && slices.ContainsFunc(slices.Collect(maps.Keys(tools)), func(k string) bool { return strings.HasPrefix(k, n) })
		if tools[n] == nil && !family && !slices.Contains(promptNames, n) && !strings.Contains(removed, "| `"+n+"` |") {
			t.Errorf("docs/mcp-reference.md names %s, which no server registers", n)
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
		if !s(n) {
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
	stdio, err := ServedOver("stdio")
	if err != nil || !stdio("pacto_edit") {
		t.Errorf("stdio serves pacto_edit: %v", err)
	}
	http, err := ServedOver("http")
	if err != nil || http("pacto_edit") || !http("pacto_schema") || !http("pacto_block_plan") || http("pacto_block_publish") {
		t.Errorf("http: %v", err)
	}
	if _, err := ServedOver("ws"); err == nil || !strings.Contains(err.Error(), "stdio or http") {
		t.Errorf("ws: %v", err)
	}
	if strings.Contains(AgentContext(http), "pacto_edit") {
		t.Error("the http agent context names pacto_edit")
	}
}
