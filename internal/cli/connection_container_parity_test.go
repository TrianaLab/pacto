package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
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

// wiredRegistry is cliRegistry whose payments claims a database from the
// postgresql offering, so a managed Stage takes the connection patch, and
// whose deploy artifact holds payments' Deployment with containers.
type wiredRegistry struct {
	cliRegistry
	containers []string
}

func (r wiredRegistry) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	if ref == wiredOffering {
		return &contract.Bundle{FS: fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object"}`)}}, Contract: &contract.Contract{PactoVersion: "2.6",
			Service:        contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
			Configurations: []contract.Configuration{{Name: "default", Schema: "schema.json"}}}}, nil
	}
	return &contract.Bundle{FS: fstest.MapFS{}, Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "payments", Version: "1.0.0"},
		Configurations: []contract.Configuration{{Name: "db", Ref: "oci://" + wiredOffering}}}}, nil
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
	d.newDeliveryRegistry = func(...string) app.DeliveryRegistry { return wiredRegistry{containers: containers} }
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
