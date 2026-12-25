package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// knownFact reports a pacto_fleet_facts answer holds a known fact.
func knownFact(text string) bool { return strings.Contains(text, `"known":true`) }

// TestFleetFactsReadLiveOnEveryMCP (RC10 RC06 RC46, item 18): pacto_fleet_facts
// answers the live facts (Stages, decisions, To do) on every MCP server that
// reads delivery, from the readers the dashboard's GET /api/facts runs, where it
// answered them unknown: the dashboard's /mcp for an agent, and stdio
// `pacto mcp --fleet --delivery` for the kubeconfig user.
func TestFleetFactsReadLiveOnEveryMCP(t *testing.T) {
	// the dashboard's /mcp reads its drafts store too, narrowed to the caller's view as on the dashboard
	dw := newDashMCPWorld(t, nil)
	_, store := draftsRegistry(t, nil)
	pgDraft(t, store, "someone")
	dw.id.drafts = store
	dash := dw.mcp(t)
	text, isErr := remoteCall(t, dash, "agent", "pacto_fleet_facts", `{"keys":["delivery.stages","todo.decide","drafts.pending"]}`)
	expect(t, !isErr && knownFact(text) && !strings.Contains(text, `"known":false`), "the dashboard's /mcp answers the live facts: %s", text)

	// the remote `pacto mcp --fleet --delivery`: each caller's own live readers
	w := newRemoteWorldWith(t, func(cmd *cobra.Command) {
		cmd.SetContext(context.Background())
		_ = cmd.Flags().Set("fleet", "true")
		_ = cmd.Flags().Set("local", t.TempDir())
	})
	var rr struct {
		Content []struct{ Text string }
		IsError bool
	}
	rpcResult(t, w.h, "good", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pacto_fleet_facts","arguments":{"keys":["delivery.stages"]}}}`, &rr)
	expect(t, !rr.IsError && len(rr.Content) > 0 && knownFact(rr.Content[0].Text), "the remote server answers the live facts: %+v", rr)

	d := deliveryDeps("alice", nil)
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(context.Background())
	_ = cmd.Flags().Set("delivery", "true")
	_ = cmd.Flags().Set("fleet", "true")
	_ = cmd.Flags().Set("local", t.TempDir())
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	expect(t, err == nil, "stdio server: %v", err)
	_, res := callTool(t, server, "pacto_fleet_facts", map[string]any{"keys": []string{"delivery.stages"}})
	sc, _ := res.StructuredContent.(map[string]any)
	expect(t, !res.IsError && sc != nil, "stdio facts: %+v", res)
	f := sc["facts"].([]any)[0].(map[string]any)
	expect(t, f["known"] == true, "stdio answers the live facts: %+v", f)
}

// TestClusterFactsLive: `pacto fleet facts` reads the live facts over the
// kubeconfig's cluster with the dashboard's readers; no cluster to read reads
// none (unknown), and a delivery client it cannot build is the command's error.
func TestClusterFactsLive(t *testing.T) {
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	cmd := &cobra.Command{}
	cmd.Flags().String("delivery-trust", "", "")
	cmd.Flags().String("namespace", "", "")
	cmd.SetContext(context.Background())
	if l, err := clusterFactsLive(deliveryDeps("alice", errors.New("no kubeconfig")))(cmd, q); l != nil || err != nil {
		t.Fatalf("no cluster read live facts: %v %v", l, err)
	}
	d := deliveryDeps("alice", nil)
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{Host: "https://k"}, nil }
	l, err := clusterFactsLive(d)(cmd, q)
	if err != nil || l == nil || l.Stages == nil {
		t.Fatalf("a cluster's live facts: %+v %v", l, err)
	}
	if _, err := l.Stages(); err != nil {
		t.Fatalf("the cluster's Stages: %v", err)
	}
	_ = cmd.Flags().Set("delivery-trust", "/nonexistent/trust.yaml")
	if _, err := clusterFactsLive(d)(cmd, q); err == nil {
		t.Fatal("an unreadable trust config read live facts")
	}
}
