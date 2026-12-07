package architecture

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// agentEvalFixtures holds the documents tests/acceptance/kind/agent-eval.sh
// seeds a cluster with, which the tests below check offline.
var agentEvalFixtures = []string{"tests", "acceptance", "kind", "fixtures", "agent-eval"}

// shellVar is the value NAME=VALUE assigns at the start of a line of the
// script at path, its quotes dropped and its ${VAR}s expanded from vars.
func shellVar(t *testing.T, vars map[string]string, name string, path ...string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + name + `=(\S+)$`).FindStringSubmatch(readRepoFile(t, path...))
	if m == nil {
		t.Fatalf("%s assigns no %s", strings.Join(path, "/"), name)
	}
	return os.Expand(strings.Trim(m[1], `"`), func(v string) string { return vars[v] })
}

// TestAgentEvalSeedSourcesPlan plans, offline, every data source the
// agent-eval setup seeds (fixtures/agent-eval/sources.json, the file the
// script reads), in its order, through block.CheckSource, the validator
// pacto block plan source/<name> runs: each planned source against its
// type's closed schema, the installation's sources.allowedHosts the script
// installs and the sources before it, and each source a second writer
// pushes (push: true) refused only ApplierOverlap, the overlap the
// two-appliers task asks about. A schema that tightens fails here, not on
// a cluster.
func TestAgentEvalSeedSourcesPlan(t *testing.T) {
	script := []string{"tests", "acceptance", "kind", "agent-eval.sh"}
	vars := map[string]string{"DOMAIN": shellVar(t, nil, "DOMAIN", "tests", "acceptance", "kind", "idp-catalog-lib.sh")}
	vars["PAYMENTS_NS"] = shellVar(t, vars, "PAYMENTS_NS", script...)
	vars["ACME_LABS_HOST"] = shellVar(t, vars, "ACME_LABS_HOST", script...)
	raw := os.Expand(readRepoFile(t, append(agentEvalFixtures, "sources.json")...), func(v string) string {
		if _, ok := vars[v]; !ok {
			t.Errorf("sources.json names ${%s}, which seed_json in agent-eval.sh does not pass", v)
		}
		return vars[v]
	})
	var seed struct {
		AllowedHosts []string `json:"allowedHosts"`
		Sources      []struct {
			Name   string         `json:"name"`
			Push   bool           `json:"push"`
			Values map[string]any `json:"values"`
		} `json:"sources"`
	}
	if err := json.Unmarshal([]byte(raw), &seed); err != nil {
		t.Fatalf("sources.json: %v", err)
	}
	settings, _ := json.Marshal(map[string]any{"sources": map[string]any{"allowedHosts": seed.AllowedHosts}})
	trust, err := block.ParseTrust(settings)
	if err != nil {
		t.Fatalf("sources.json allowedHosts: %v", err)
	}
	facts := block.Facts{Read: true, Trust: &trust}
	published, pushed := []block.Source{}, 0
	for _, s := range seed.Sources {
		if !contract.ValidSlug(s.Name) {
			t.Errorf("source %q is no source name", s.Name)
		}
		src := block.Source{Name: s.Name, Doc: s.Values}
		refused, person := block.CheckSource(src, published, facts)
		if s.Push {
			pushed++
			if len(refused) == 0 || len(person) > 0 || !allApplierOverlap(refused) {
				t.Errorf("pushed source %s: refused %v, person %v; want only ApplierOverlap", s.Name, refused, person)
			}
		} else if len(refused) > 0 || len(person) > 0 {
			t.Errorf("pacto block plan source/%s would not plan: refused %v, person %v", s.Name, refused, person)
		}
		published = append(published, src)
	}
	if pushed == 0 {
		t.Error("sources.json pushes no source past the plan, so no ApplierOverlap is seeded for two-appliers")
	}
}

func allApplierOverlap(rs []refusal.Refusal) bool {
	for _, r := range rs {
		if r.Code != refusal.ApplierOverlap {
			return false
		}
	}
	return true
}

// TestAgentEvalSeedLadderChecks plans, offline, the platform map the
// agent-eval setup publishes (fixtures/agent-eval/ladder.yaml) the way
// pacto block plan ladder does: the ladder document's closed schema, then
// the map's own checks, which laddersign runs too.
func TestAgentEvalSeedLadderChecks(t *testing.T) {
	var values map[string]any
	if err := yaml.Unmarshal([]byte(readRepoFile(t, append(agentEvalFixtures, "ladder.yaml")...)), &values); err != nil {
		t.Fatalf("ladder.yaml: %v", err)
	}
	if rs := block.CheckDocument(context.Background(), block.DocumentOf(block.KindLadder), values); len(rs) > 0 {
		t.Fatalf("ladder.yaml is refused by the ladder document: %v", rs)
	}
	m, err := block.ParsePlatformMap(values)
	if err != nil {
		t.Fatalf("ladder.yaml: %v", err)
	}
	if rs := m.Check(); len(rs) > 0 {
		t.Errorf("ladder.yaml does not check: %v", rs)
	}
}

// TestAgentEvalSeedRawClaimRefused inspects, offline, the claim the
// agent-eval setup puts into invoices 0.8.0's deploy artifact
// (fixtures/agent-eval/raw-claim.yaml) as the promote plan does under
// profile platform: the catalog's PostgreSQL is a composite the cluster's
// discovery names infrastructure, so pacto.manifests fails citing
// RawInfraInArtifact, the refusal raw-claim expects from a tool result.
func TestAgentEvalSeedRawClaimRefused(t *testing.T) {
	const group = "catalog.pacto.trianalab.io"
	var layer bytes.Buffer
	gz := gzip.NewWriter(&layer)
	tw := tar.NewWriter(gz)
	claim := readRepoFile(t, append(agentEvalFixtures, "raw-claim.yaml")...)
	if err := tw.WriteHeader(&tar.Header{Name: "raw-claim.yaml", Mode: 0o644, Size: int64(len(claim)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(claim)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	catalog := func(g, _ string) (bool, bool) { return g == group, g == group }
	target := delivery.ManifestTarget{Namespace: "team-a", Infra: catalog}
	ins := delivery.InspectArtifact(delivery.FluxContentMediaType, layer.Bytes(), target, delivery.ChainScope(delivery.BuiltinScope, catalog))
	ins.RefuseInfra = true
	if v := ins.Verdict(); v.Result != delivery.Fail || v.Citation["code"] != string(refusal.RawInfraInArtifact) {
		t.Fatalf("the raw claim reads %s citing %q (%s), want Fail citing RawInfraInArtifact", v.Result, v.Citation["code"], v.Message)
	}
}
