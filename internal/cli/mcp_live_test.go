package cli

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
)

// subscribes reports whether a server over m declares resource subscriptions.
func subscribes(t *testing.T, m *pactomcp.FleetMode) bool {
	t.Helper()
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Fleet: m})
	if err != nil {
		t.Fatal(err)
	}
	r := sessionOn(t, server).InitializeResult().Capabilities.Resources
	return r != nil && r.Subscribe
}

// TestMCPSubscribeOnlyOverLiveSources: pacto mcp --fleet over local folders
// alone declares no subscription; over a cluster it does, refreshing at the
// dashboard's interval.
func TestMCPSubscribeOnlyOverLiveSources(t *testing.T) {
	f := newIndexFixture(t)
	static := indexFleetMode(t, f, defaultDeps(), "stdio", nil)
	if static.Live || subscribes(t, static) {
		t.Error("a static stdio server declares subscribe")
	}
	d := defaultDeps()
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{}, nil }
	d.resolveK8s = ambientEntries(&d)
	c := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) { return c, nil }
	live := indexFleetMode(t, f, d, "stdio", map[string]string{"k8s": "true"})
	if !live.Live || live.Refresh != fleetRefreshInterval || !subscribes(t, live) {
		t.Errorf("a cluster server: live %v refresh %v", live.Live, live.Refresh)
	}
	for _, o := range []app.FleetOptions{{K8sContexts: []string{"a"}}, {EvidenceURLs: []string{"u"}}, {MiraURLs: []string{"u"}}, {OCIRefs: []string{"r"}}} {
		if !liveFleet(o) {
			t.Errorf("%+v is not live", o)
		}
	}
}
