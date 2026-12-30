package mcp

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestEveryBuilderTaskIsReachable (cold test 9, B7): every builder task
// names a tool a documented pacto mcp mode serves, and the agent context
// names the task with its call, its CLI and its caveat, so an agent finds
// a route, a certificate and a temporary environment.
func TestEveryBuilderTaskIsReachable(t *testing.T) {
	full := composedModes(t, true)
	full.Bundle, full.Transport = nil, "stdio"
	servers := map[string]*mcpsdk.Server{"": mustNew("test", Authoring{}, defaultModes()), "--delivery": mustNew("test", Authoring{}, full),
		"--fleet": mustNew("test", Authoring{}, fleetExportModes(t))}
	ctxText := AgentContext(func(string) bool { return true })
	for _, task := range tasks.Build() {
		if task.Tool == "" {
			continue // a hole pkg/tasks/testdata/gaps.yaml names, held by internal/cli TestCapabilityBySurface
		}
		srv, ok := servers[task.Mode]
		if !ok {
			t.Fatalf("%s: mode %q is no documented pacto mcp mode", task.Name, task.Mode)
		}
		if !servedNames(context.Background(), srv)(task.Tool) {
			t.Errorf("%s: pacto mcp %s does not serve %s", task.Name, task.Mode, task.Tool)
		}
		for _, why := range taskSurfaceDefects(task, ctxText) {
			t.Error(why)
		}
	}
	for _, want := range []string{"route", "certificate", "temporary environment"} {
		if !strings.Contains(strings.ToLower(ctxText), want) {
			t.Errorf("the agent context names no %s", want)
		}
	}
}

// taskSurfaceDefects lists how the surfaces fail to name builder task task.
func taskSurfaceDefects(task tasks.Task, ctxText string) []string {
	var out []string
	if !isTool(task.Tool) {
		out = append(out, fmt.Sprintf("%s: %s is in no tool family", task.Name, task.Tool))
	}
	if !strings.Contains(task.MCP, task.Tool) {
		out = append(out, fmt.Sprintf("%s: its call %q does not name %s", task.Name, task.MCP, task.Tool))
	}
	if !strings.Contains(ctxText, "- "+task.Name+" (") || !strings.Contains(ctxText, task.CLI) {
		out = append(out, fmt.Sprintf("the agent context does not name %q with its CLI", task.Name))
	}
	// a task's caveat is read on every surface that names it (cold test r18 R18-2)
	if task.Caveat != "" && (!strings.Contains(ctxText, task.CaveatFor(true)) || !strings.Contains(tasks.TaskIndexCLI(), task.Caveat)) {
		out = append(out, fmt.Sprintf("%s: its caveat is missing from a surface", task.Name))
	}
	return out
}

// TestToolFamilyModesNameEveryFamily: pacto --help and pacto_capabilities
// say which pacto mcp flag serves each family, and the one restart command.
func TestToolFamilyModesNameEveryFamily(t *testing.T) {
	text := tasks.FamilyModes()
	for _, f := range tasks.Families {
		if !strings.Contains(text, f.Name+" (") {
			t.Errorf("ToolFamilyModes names no %s:\n%s", f.Name, text)
		}
	}
	for _, want := range []string{"Fleet reads (pacto mcp --fleet; pacto_fleet_clusters: pacto mcp " + tasks.ClustersMode + "; pacto_fleet_audit: pacto mcp " + tasks.AuditMode + "; pacto_impact: every pacto mcp over stdio)", "Delivery (pacto mcp --delivery)", "Registry writes (pacto mcp --publish)", tasks.RestartCommand("<registry>")} {
		if !strings.Contains(text, want) {
			t.Errorf("ToolFamilyModes lacks %q:\n%s", want, text)
		}
	}
}

// TestEveryToolIsServedByItsDocumentedMode (cold test 10, B8): every tool
// of every family, the block tools included, is listed by the server the
// flags pacto --help and pacto_capabilities name for it build, so no tool is
// reachable only by guessing.
func TestEveryToolIsServedByItsDocumentedMode(t *testing.T) {
	full := composedModes(t, true)
	full.Bundle, full.Transport = nil, "stdio"
	cat, _ := platformCatalog(t)
	servers := map[string]*mcpsdk.Server{
		"":             mustNew("test", Authoring{}, defaultModes()),
		"--fleet":      mustNew("test", Authoring{}, full),
		"--publish":    NewPublishServer("test", nil, Authoring{}),
		"--root <ref>": NewCatalogServer("test", cat),
		"<bundle-ref>": mustNew("test", Authoring{}, composedModes(t, true)),
		// stdio with a registry keeps drafts and serves the drafts tools (cold test r16 M16)
		"--registry <registry>": mustNew("test", Authoring{}, Modes{Transport: "stdio", Fleet: full.Fleet,
			Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Writes: true, Pending: unreachableDrafts(t)}}),
	}
	servers["--delivery"] = servers["--fleet"]
	servers[tasks.AuditMode], servers[tasks.ClustersMode] = servers["--fleet"], servers["--fleet"] // composedModes reads both sources
	if tasks.ModeOf("pacto_nope") != "" || callWith("t", nil, "x", "") != `t {"x":"<ask the person>"}` {
		t.Error("a tool no family lists has no mode, and a call with no arguments names only the one asked for")
	}
	text := tasks.FamilyModes()
	for _, f := range tasks.Families {
		for _, tool := range f.Tools {
			mode := tasks.ModeOf(tool)
			srv, ok := servers[mode]
			if !ok {
				t.Fatalf("%s: %q is no documented pacto mcp mode", tool, mode)
			}
			if !servedNames(context.Background(), srv)(tool) {
				t.Errorf("%s: pacto mcp %s does not serve it", tool, mode)
			}
			where := tool + ": pacto mcp " + mode
			if mode == "" {
				where = tool + ": every pacto mcp over stdio"
			}
			if mode != tasks.FamilyMode(f.Name) && !strings.Contains(text, where) {
				t.Errorf("pacto --help does not name the mode of %s:\n%s", tool, text)
			}
		}
	}
}

// TestOwnServersServeWhatHelpSays (unified audit V23): pacto mcp --publish
// and --root serve exactly the tools pacto --help says they serve, and the
// help never claims them for "every pacto mcp over stdio".
func TestOwnServersServeWhatHelpSays(t *testing.T) {
	cat, _ := platformCatalog(t)
	servers := map[string]*mcpsdk.Server{"--publish": NewPublishServer("test", nil, Authoring{}), "--root <ref>": NewCatalogServer("test", cat)}
	text := tasks.FamilyModes()
	for _, o := range tasks.OwnServers {
		got := slices.Sorted(maps.Keys(listTools(t, servers[o.Mode])))
		if want := slices.Sorted(slices.Values(o.Tools)); !slices.Equal(got, want) {
			t.Errorf("pacto mcp %s serves %v, help says %v", o.Mode, got, want)
		}
		if !strings.Contains(text, "pacto mcp "+o.Mode+" serves "+o.Serves) {
			t.Errorf("help does not say what pacto mcp %s serves:\n%s", o.Mode, text)
		}
	}
	if strings.Contains(text, "(every pacto mcp over stdio)") || strings.Contains(text, "(every pacto mcp over stdio;") {
		t.Errorf("help claims the servers of their own for every stdio server:\n%s", text)
	}
}

// TestCapabilitiesAnswersTasks: pacto_capabilities lists every task of
// the registry with whether this server serves its tool, and the tool families.
func TestCapabilitiesAnswersTasks(t *testing.T) {
	got := capabilitiesOf(t, Authoring{}, defaultModes())
	answered, _ := got["tasks"].([]any)
	if len(answered) != len(tasks.Tasks()) || got["toolFamilies"] != tasks.FamilyModes() {
		t.Fatalf("capabilities tasks %d, families %v", len(answered), got["toolFamilies"])
	}
	for _, raw := range answered {
		task, _ := raw.(map[string]any)
		// a delivery or fleet task is served by a server of that mode only, a task with no tool by none
		want := task["tool"] != "" && (task["mode"] == nil || task["mode"] == "")
		if task["servedHere"] != want {
			t.Errorf("%v (%v): servedHere %v, want %v", task["task"], task["tool"], task["servedHere"], want)
		}
	}
	if got["deliveryReason"] != nil {
		t.Errorf("deliveryReason %v on a server with no delivery", got["deliveryReason"])
	}
}

// TestCapabilitiesSayWhyDeliveryIsOff (cold test 9, M19): in --delivery
// mode against a cluster with no Pacto delivery, delivery is false and
// deliveryReason says the mode is on and the cluster has none.
func TestCapabilitiesSayWhyDeliveryIsOff(t *testing.T) {
	m := composedModes(t, false)
	m.Bundle = nil
	m.Delivery.Installed = func(context.Context) (bool, error) { return false, nil }
	got := capabilitiesOf(t, Authoring{}, m)
	if got["delivery"] != false || got["deliveryReason"] != deliveryAbsent || !strings.Contains(deliveryAbsent, refusal.DeliveryAbsentMessage) {
		t.Errorf("delivery %v, deliveryReason %v", got["delivery"], got["deliveryReason"])
	}
}

// TestEmptyFleetAnswersSayWhichSourcesRead (cold test 9, C27): a fleet
// answer from a server whose sources read nothing names --local, --oci
// and --k8s; one from a fleet that read something does not.
func TestEmptyFleetAnswersSayWhichSourcesRead(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		q    *fleet.Query
		hint bool
	}{"empty": {fleet.NewQuery(snap), true}, "read": {buildFleetQuery(t), false}} {
		res, err := connectFleetServer(t, c.q, nil).CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_search", Arguments: map[string]any{"text": "x"}})
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %v", name, err, res)
		}
		last, _ := res.Content[len(res.Content)-1].(*mcpsdk.TextContent)
		if got := last != nil && last.Text == EmptyFleetHint; got != c.hint {
			t.Errorf("%s: hint %v, want %v", name, got, c.hint)
		}
	}
	for _, flag := range []string{"--local", "--oci", "--k8s"} {
		if !strings.Contains(EmptyFleetHint, flag) {
			t.Errorf("the hint names no %s", flag)
		}
	}
}

// TestCapabilitiesNamesWhyDeliveryIsUnserved (unified audit V23): a server
// started with --delivery and no cluster to read answers delivery false
// with the kubeconfig's cause as deliveryReason.
func TestCapabilitiesNamesWhyDeliveryIsUnserved(t *testing.T) {
	m := defaultModes()
	m.DeliveryUnserved = "--delivery serves no delivery tools, since the kubeconfig names no cluster to read (no configuration)"
	got := capabilitiesOf(t, Authoring{}, m)
	if got["delivery"] != false || got["deliveryReason"] != m.DeliveryUnserved {
		t.Fatalf("delivery %v, reason %v", got["delivery"], got["deliveryReason"])
	}
}

// fleetExportModes is a --fleet server read with the process's own
// kubeconfig, which serves pacto_export.
func fleetExportModes(t *testing.T) Modes {
	m := fleetOnlyModes(t)
	m.Fleet.Opts.Export = func(context.Context, ExportArgs) (any, error) { return map[string]any{}, nil }
	return m
}
