package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/spf13/viper"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFleetAffectedGatesParity (R15-fields): the CLI (pacto fleet affected),
// MCP (pacto_fleet_affected) and the dashboard API (/api/fleet/affected)
// serve each revision the same vulnerability gate verdicts, read from the
// caller's Stages and judged by the promotion gate's own rule; a CLI with no
// cluster says it read none.
func TestFleetAffectedGatesParity(t *testing.T) {
	d := readDeps(func(f *dynamicfake.FakeDynamicClient) {
		stages := f.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		s, err := stages.Get(context.Background(), "payments-prod", metav1.GetOptions{})
		expect(t, err == nil, "stage: %v", err)
		_ = unstructured.SetNestedField(s.Object, map[string]any{"minSeverity": "high"}, "spec", "gates", "vulnerabilities")
		_ = unstructured.SetNestedField(s.Object, "prod", "spec", "environment")
		_, err = stages.Update(context.Background(), s, metav1.UpdateOptions{})
		expect(t, err == nil, "stage: %v", err)
	})
	local := t.TempDir()
	expect(t, os.MkdirAll(filepath.Join(local, "payments"), 0o755) == nil, "mkdir")
	expect(t, os.WriteFile(filepath.Join(local, "payments", "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: payments\n  version: \"1.0.0\"\n"), 0o644) == nil, "write")

	v := viper.New()
	v.Set(outputFormatKey, "json")
	cmd := newFleetCommand(app.NewService(nil, nil), v, d, nil)
	cmd.SetArgs([]string{"affected", "openssl@*", "--local", local})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	expect(t, cmd.ExecuteContext(context.Background()) == nil, "cli: %s", out.String())
	var cli fleet.AffectedAnswer
	expect(t, json.Unmarshal(out.Bytes(), &cli) == nil && len(cli.Items) == 1, "cli: %s", out.String())

	srv := mcpReadServer(t, d, map[string]string{"fleet": "true", "local": local})
	text, isErr := callText(t, srv, "pacto_fleet_affected", map[string]any{"query": "openssl@*"})
	var mcp fleet.AffectedAnswer
	expect(t, !isErr && json.Unmarshal([]byte(text), &mcp) == nil, "mcp: %s", text)

	snap, err := app.NewService(nil, nil).Fleet(context.Background(), app.FleetOptions{LocalRoots: []string{local}})
	expect(t, err == nil, "snapshot: %v", err)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	h := dashboard.NewServer(dashboard.Options{
		Fleet:    func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil },
		Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return newDashDelivery(id, actFor(t, d), ""), nil },
	}).APIHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/affected?query="+url.QueryEscape("openssl@*"), nil))
	var route fleet.AffectedAnswer
	expect(t, rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &route) == nil, "route: %d %s", rec.Code, rec.Body.String())

	g := cli.Items[0].Gates
	expect(t, cli.GatesUnread == "" && len(g) == 1 && g[0].Environment == "prod" && g[0].Production && g[0].Result == "Unknown" && g[0].Code == "VulnerabilityUnknown" && g[0].MinSeverity == "high",
		"the payments Stage's gate judges its revision: %+v (unread %q)", g, cli.GatesUnread)
	expect(t, reflect.DeepEqual(g, mcp.Items[0].Gates) && reflect.DeepEqual(g, route.Items[0].Gates) && mcp.GatesUnread == "" && route.GatesUnread == "",
		"gates differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", g, mcp.Items[0].Gates, route.Items[0].Gates)
	var text2 bytes.Buffer
	printAffected(&text2, cli)
	expect(t, bytes.Contains(text2.Bytes(), []byte("into prod: Unknown (VulnerabilityUnknown)")), "the table names the gate: %s", text2.String())

	none := clusterAffectedGates(cmd, deps{newDynamic: func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }})
	expect(t, none.Unread == delivery.GatesUnread, "no cluster reads no gate: %+v", none)
	unread := fleet.AffectedAnswer{GatesUnread: delivery.GatesUnread, Items: []fleet.AffectedItem{{Service: "x"}}}
	var text3 bytes.Buffer
	printAffected(&text3, unread)
	expect(t, bytes.Contains(text3.Bytes(), []byte(delivery.GatesUnread)) && bytes.Contains(text3.Bytes(), []byte("x  ")), "the table says why: %s", text3.String())
}

// TestClusterAffectedGatesUnreadTrust: a cluster to read but a delivery
// trust config that cannot be read reads no gate, and says so, rather than
// judge revisions by Stages it could not verify.
func TestClusterAffectedGatesUnreadTrust(t *testing.T) {
	t.Setenv(app.TrustEnv, filepath.Join(t.TempDir(), "missing.yaml"))
	cmd := newFleetCommand(app.NewService(nil, nil), viper.New(), deps{}, nil)
	cmd.SetContext(context.Background())
	d := deps{newDynamic: func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }}
	got := clusterAffectedGates(cmd, d)
	expect(t, got.Unread == delivery.GatesUnread && got.Stages == nil, "an unreadable trust config reads no gate: %+v", got)
}
