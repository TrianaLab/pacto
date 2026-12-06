package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// wiredOffering is the offering payments' database configuration names.
const wiredOffering = "reg/offerings/postgresql@sha256:3333333333333333333333333333333333333333333333333333333333333333"

// wiredOutputs is the producers file of an offering that declares its key
// and the Secret, named like the resource, it lands in.
const wiredOutputs = "outputs: {keys: [uri], secret: '{name}'}\n"

// wiredRegistry is cliRegistry whose payments, from A on, claims a database
// from the postgresql offering, whose producers file is outputs (none when
// empty), so a managed Stage takes the connection patch when it declares
// one, and whose deploy artifact holds payments' Deployment with
// containers.
type wiredRegistry struct {
	cliRegistry
	outputs    string
	containers []string
}

// Annotations names, for A, a contract of its own, which claims nothing.
func (r wiredRegistry) Annotations(ctx context.Context, ref string) (map[string]string, error) {
	if strings.HasSuffix(ref, cliA) {
		return map[string]string{delivery.ContractAnnotation: "oci://reg/pactos/payments@" + cliA}, nil
	}
	return r.cliRegistry.Annotations(ctx, ref)
}

func (r wiredRegistry) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	if ref == wiredOffering {
		fsys := fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object"}`)}}
		if r.outputs != "" {
			fsys["producers.yaml"] = &fstest.MapFile{Data: []byte(r.outputs)}
		}
		return &contract.Bundle{FS: fsys, Contract: &contract.Contract{PactoVersion: "2.6",
			Service:        contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
			Configurations: []contract.Configuration{{Name: "default", Schema: "schema.json"}}}}, nil
	}
	b := &contract.Bundle{FS: fstest.MapFS{}, Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "payments", Version: "1.0.0"}}}
	if !strings.HasSuffix(ref, cliA) {
		b.Contract.Configurations = []contract.Configuration{{Name: "db", Ref: "oci://" + wiredOffering}}
	}
	return b, nil
}

func (r wiredRegistry) Layer(context.Context, string, int64) (string, []byte, error) {
	list := make([]string, len(r.containers))
	for i, c := range r.containers {
		list[i] = "{name: " + c + ", image: i}"
	}
	doc := "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: payments}\nspec: {template: {spec: {containers: [" + strings.Join(list, ", ") + "]}}}\n"
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "deploy.yaml", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(doc))})
	_, _ = tw.Write([]byte(doc))
	_ = tw.Close()
	_ = gz.Close()
	return delivery.FluxContentMediaType, buf.Bytes(), nil
}

// wiredDeps are read deps whose payments-prod Stage Pacto manages, with the
// manifest inspector on, planning against wiredRegistry.
func wiredDeps(t *testing.T, containers ...string) deps {
	t.Helper()
	return wiredDepsWith(t, wiredOutputs, containers...)
}

// wiredDepsWith is wiredDeps whose offering's producers file is outputs.
func wiredDepsWith(t *testing.T, outputs string, containers ...string) deps {
	t.Helper()
	d := readDeps(func(f *dynamicfake.FakeDynamicClient) {
		stages := f.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		s, err := stages.Get(context.Background(), "payments-prod", metav1.GetOptions{})
		expect(t, err == nil, "stage: %v", err)
		s.SetLabels(map[string]string{delivery.ManagedLabel: delivery.ManagedBy})
		_, err = stages.Update(context.Background(), s, metav1.UpdateOptions{})
		expect(t, err == nil, "stage: %v", err)
		policy := u("v1", "ConfigMap", delivery.PolicyConfigMap, map[string]any{
			"data": map[string]any{delivery.PolicyKey: `{"agentGroups":["pacto:agents"],"manifestInspector":true}`}})
		policy.SetNamespace(delivery.PolicyNamespace)
		_, err = f.Resource(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}).Namespace(delivery.PolicyNamespace).
			Create(context.Background(), policy, metav1.CreateOptions{})
		expect(t, err == nil, "policy: %v", err)
	})
	d.newDeliveryRegistry = func(...string) app.DeliveryRegistry { return wiredRegistry{outputs: outputs, containers: containers} }
	return d
}

// TestConnectionContainerParity: a promote on a managed Stage whose version
// renders a workload of several containers, none named like the service,
// is refused with ConnectionContainerAmbiguous the same on the CLI, over MCP
// and over the dashboard API; one container of any name passes on all
// three, and one whose containers Pacto cannot read holds Unknown with
// ConnectionContainersUnread on all three. The catalog says what to do next.
func TestConnectionContainerParity(t *testing.T) {
	c, m, r := planVerdicts(t, wiredDeps(t, "app", "proxy"), delivery.GateManifests)
	expect(t, c.Result == delivery.Fail && c.Citation["code"] == string(refusal.ConnectionContainerAmbiguous) &&
		strings.Contains(c.Message, "Deployment payments has containers app, proxy and none is named payments") &&
		strings.Contains(c.Message, "rename that container to payments"), "cli verdict: %+v", c)
	expect(t, reflect.DeepEqual(c, m) && reflect.DeepEqual(c, r), "verdicts differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", c, m, r)
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{c}}})
	expect(t, strings.Contains(b.String(), "code:      ConnectionContainerAmbiguous\n"), "cli lines:\n%s", b.String())
	e, ok := refusal.Lookup(refusal.ConnectionContainerAmbiguous)
	expect(t, ok && e.Family == refusal.FamilyApply && c.Citation["next"] == e.Next && e.MCP != "", "catalog: %+v", e)
	// A workload Pacto reads no container of is Unknown with
	// ConnectionContainersUnread, naming it and why, on all three.
	c, m, r = planVerdicts(t, wiredDeps(t), delivery.GateManifests)
	expect(t, c.Result == delivery.Unknown && c.Citation["code"] == string(refusal.ConnectionContainersUnread) &&
		strings.Contains(c.Citation["unread"], "Pacto cannot read the containers of Deployment payments, so it cannot tell which one "+
			"takes the connection Secrets: it lists no container"), "unread cli verdict: %+v", c)
	expect(t, reflect.DeepEqual(c, m) && reflect.DeepEqual(c, r), "unread verdicts differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", c, m, r)
	c, m, r = planVerdicts(t, wiredDeps(t, "app"), delivery.GateManifests)
	expect(t, c.Result == delivery.Pass && reflect.DeepEqual(c, m) && reflect.DeepEqual(c, r), "one container:\ncli:   %+v\nmcp:   %+v\nroute: %+v", c, m, r)
}

// provisionOf is the provision preview of a plan answer.
func provisionOf(t *testing.T, surface, body string) *delivery.ProvisionPlan {
	t.Helper()
	var p delivery.PlanAnswer
	expect(t, json.Unmarshal([]byte(body), &p) == nil, "%s: not a plan: %s", surface, body)
	return p.Provision
}

// TestConnectionOutputsUndeclaredParity: a promote whose version claims a
// database from an offering that declares no outputs wires no connection
// and its provision preview notes ConnectionOutputsUndeclared the same on
// the CLI, over MCP and over the dashboard API; declared outputs carry the
// Secret they name instead.
func TestConnectionOutputsUndeclaredParity(t *testing.T) {
	cli, mcp, route := planAnswers(t, wiredDepsWith(t, "", "app"))
	c, m, r := provisionOf(t, "cli", cli), provisionOf(t, "mcp", mcp), provisionOf(t, "route", route)
	expect(t, c != nil && len(c.Notes) == 1 && c.Notes[0].Code == string(refusal.ConnectionOutputsUndeclared) && c.Changes[0].Connection == nil &&
		strings.Contains(c.Notes[0].Message, "offering postgresql, which gives the workload no keys"), "cli provision: %+v", c)
	expect(t, reflect.DeepEqual(c, m) && reflect.DeepEqual(c, r), "provisions differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", c, m, r)
	v, _, _ := planVerdicts(t, wiredDepsWith(t, "", "app"), delivery.GateManifests)
	expect(t, v.Result == delivery.Pass, "no connection to wire passes: %+v", v)
	var b strings.Builder
	printPlanProvision(&b, c)
	expect(t, strings.Contains(b.String(), "provision: note: ConnectionOutputsUndeclared: configuration db names offering postgresql") &&
		!strings.Contains(b.String(), "provision: wire:"), "cli lines:\n%s", b.String())
	cli, mcp, route = planAnswers(t, wiredDeps(t, "app"))
	c, m, r = provisionOf(t, "cli", cli), provisionOf(t, "mcp", mcp), provisionOf(t, "route", route)
	expect(t, c != nil && len(c.Notes) == 0 && c.Changes[0].Connection != nil && c.Changes[0].Connection.Secret == c.Changes[0].Name &&
		reflect.DeepEqual(c, m) && reflect.DeepEqual(c, r), "declared outputs:\ncli:   %+v\nmcp:   %+v\nroute: %+v", c, m, r)
}
