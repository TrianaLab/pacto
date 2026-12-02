//go:build integration

package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
)

// TestFleetEntityShowsEnvironmentTargets: pacto fleet entity offering
// environment-cloud over a local fleet and the operator's detection shows
// each target with its state, code and next step, and when the
// ProviderConfigs it rests on were read and whether every target was judged.
func TestFleetEntityShowsEnvironmentTargets(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "environment-cloud")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "pacto.yaml"), `pactoVersion: "2.5"
service:
  name: environment-cloud
  version: 1.0.0
  offering: environment-cloud
  owner:
    team: team-platform
configurations:
  - {name: default, schema: schema.json, required: true}
capabilities:
  - {type: extension, ref: pacto.trianalab.io/cluster}
`)
	writeFile(t, filepath.Join(dir, "schema.json"), `{"type":"object","additionalProperties":false,"required":["target"],"properties":{
"target":{"type":"string","enum":["prod-eu","dev-eu"],"x-pacto-provider-config":{"apiVersion":"aws.upbound.io/v1beta1","kind":"ProviderConfig"}}}}`)
	asOf := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	data, err := detect.Encode(detect.Result{AsOf: asOf, Cluster: "hub-uid", Installation: &detect.Installation{Profile: []string{"idp"},
		ProviderConfigs:     []envoffering.ProviderConfigRow{{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: "dev-eu", Source: "IRSA"}},
		ProviderConfigKinds: []string{"aws.upbound.io/v1beta1/ProviderConfig"}}})
	if err != nil {
		t.Fatal(err)
	}
	detected := filepath.Join(t.TempDir(), "detected.json")
	writeFile(t, detected, string(data))

	out, err := runCommand(t, nil, "fleet", "entity", "offering", "environment-cloud", "--local", root, "--detected", detected, "--output-format", "json")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var d struct {
		Meta struct {
			AsOf string `json:"asOf"`
		} `json:"meta"`
		Offering struct {
			Targets struct {
				Items []struct {
					Name, State, Code, Next, ProviderConfig string
				} `json:"items"`
				AsOf         time.Time `json:"asOf"`
				Completeness string    `json:"completeness"`
			} `json:"targets"`
		} `json:"offering"`
	}
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ts := d.Offering.Targets
	if len(ts.Items) != 2 || !ts.AsOf.Equal(asOf) || ts.Completeness != "complete" || d.Meta.AsOf == "" {
		t.Fatalf("targets = %+v, meta asOf %q\n%s", ts, d.Meta.AsOf, out)
	}
	prod, dev := ts.Items[0], ts.Items[1]
	if prod.Name != "prod-eu" || prod.State != "unavailable" || prod.Code != "ProviderConfigMissing" ||
		prod.Next != "ask a platform admin to create ProviderConfig 'prod-eu' with federated identity" ||
		prod.ProviderConfig != "aws.upbound.io/v1beta1/ProviderConfig/prod-eu" {
		t.Errorf("prod-eu = %+v", prod)
	}
	if dev.Name != "dev-eu" || dev.State != "available" || dev.Code != "" {
		t.Errorf("dev-eu = %+v", dev)
	}
}

// TestStarterVClusterPassesInterfaceCheck: the starter catalog's vcluster
// offering, which produces a cluster, passes the interface check its
// acceptance runs (pacto validate, the check pacto block check shares), and
// the same bundle without its interface files is refused with
// ClusterInterfaceMissing.
func TestStarterVClusterPassesInterfaceCheck(t *testing.T) {
	const dir = "../../catalog/starter/offerings/vcluster"
	if out, err := runCommand(t, nil, "validate", dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	bare := t.TempDir()
	if err := os.CopyFS(bare, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(bare, "cluster")); err != nil {
		t.Fatal(err)
	}
	if out, err := runCommand(t, nil, "validate", bare); err == nil || !strings.Contains(out, "ClusterInterfaceMissing") {
		t.Fatalf("a bundle with no interface files: %v\n%s", err, out)
	}
}
