package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// explainFleet: pay (team-pay, domain payments) runs 1.0.0 in production and
// publishes 2.0.0, running nowhere; shop accepts >=1.0.0 and cart ^3.0.0.
func explainFleet(t *testing.T) *fleet.Query {
	t.Helper()
	now := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)
	pay := func(v string) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "pay", Version: v, Domain: "payments", Owner: contract.Owner{Team: "team-pay"}}}
	}
	consumer := func(name, rng string) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service:      contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "team-" + name}},
			Dependencies: []contract.Dependency{{Name: "pay", Ref: "oci://x/pay", Required: true, Compatibility: rng}}}, FS: fstest.MapFS{}}, Digest: "sha256:" + name}
	}
	at := now.Add(-time.Hour)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: pay("1.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:pay1"},
			{Bundle: &contract.Bundle{Contract: pay("2.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:pay2"},
			consumer("shop", ">=1.0.0"), consumer("cart", "^3.0.0"),
		},
		Targets: []fleet.RawTarget{{Scope: "prod", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: fleet.StatusCompliant,
			EvidenceAt: &at, Labels: map[string]string{fleet.TargetEnvironmentLabel: "production"}}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// runExplain runs pacto fleet explain over q, a fleet that cannot be read
// when nil, and returns its output.
func runExplain(t *testing.T, q *fleet.Query, args ...string) (string, error) {
	t.Helper()
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) {
		if q == nil {
			return nil, context.Canceled
		}
		return q, nil
	}
	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs(append([]string{"fleet", "explain"}, args...))
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	err := root.Execute()
	return out.String(), err
}

const explainRelatedGolden = `service pay: Compliant
  no reasons recorded
  readiness       not declared READINESS_UNKNOWN, blocks production
  fix             declare readiness claims with their evidence in the contract (readiness.claims) and publish a new revision
  owner team-pay  domain payments  completeness complete
  consumers       2 (cart ^3.0.0 unsatisfied, shop >=1.0.0 satisfied)
  dependencies    0
  offerings       0
  environments    1 (production runs pay 1.0.0 on 1 targets)
  pendingChanges  1
    pay 2.0.0 newer than pay 1.0.0
      drill out  2 consumers; pacto impact pay@sha256:pay1 pay@sha256:pay2
      drill in   revision pay 2.0.0, unknown
  sources         1 (oci)
  attention       3
    NO_SUMMARY on pay
      drill out  2 consumers; no revision change to analyse
      drill in   revision pay 1.0.0, unknown
    MISSING_READINESS on pay 1.0.0
      drill out  2 consumers; no revision change to analyse
      drill in   revision pay 1.0.0, unknown, source oci
    MISSING_READINESS on pay 2.0.0
      drill out  2 consumers; pacto impact pay@sha256:pay1 pay@sha256:pay2
      drill in   revision pay 2.0.0, unknown, source oci
  detail          --detail full prints a page of every list; --list <name> --page-size <n> pages one, --output-format json with --cursor
`

func TestFleetExplainRelatedText(t *testing.T) {
	out, err := runExplain(t, explainFleet(t), "pay")
	if err != nil {
		t.Fatal(err)
	}
	if out != explainRelatedGolden {
		t.Errorf("fleet explain pay =\n%s\nwant\n%s", out, explainRelatedGolden)
	}
	page, err := runExplain(t, explainFleet(t), "pay", "--list", "attention", "--page-size", "1")
	if err != nil || !strings.Contains(page, "... 2 more: --list attention") {
		t.Errorf("one attention item = %v\n%s", err, page)
	}
	owner, err := runExplain(t, explainFleet(t), "team:team-pay", "--kind", "owner")
	if err != nil || !strings.Contains(owner, "owner team:team-pay") || !strings.Contains(owner, "services        1 (pay)") {
		t.Errorf("owner = %v\n%s", err, owner)
	}
	if _, err := runExplain(t, nil, "pay"); err == nil {
		t.Error("an unreadable fleet must fail")
	}
	if _, err := runExplain(t, explainFleet(t), "pay", "--detail", "most"); err == nil {
		t.Error("an unknown --detail must be refused")
	}
	if _, err := runExplain(t, explainFleet(t), "pay", "--page-size", "501"); err == nil {
		t.Error("a page size above the maximum must be refused")
	}
	if _, err := runExplain(t, explainFleet(t), "pay", "--list", "users"); err == nil {
		t.Error("a list a service does not answer must be refused")
	}
}

func TestDrillLinesSayWhatTheyCannotTell(t *testing.T) {
	if got := drillOut(fleet.Impact{Total: 0, Hidden: 2, Note: "x"}); got != "0 consumers (+2 hidden): x; no revision change to analyse" {
		t.Errorf("drill out = %q", got)
	}
	if got := drillIn(fleet.Origin{}); got != "origin unknown" {
		t.Errorf("drill in = %q", got)
	}
	if got := drillIn(fleet.Origin{Publisher: "ci", Signature: "verified"}); got != "published by ci, verified" {
		t.Errorf("drill in = %q", got)
	}
	var b bytes.Buffer
	printRelatedList(&b, "consumers", fleet.RelatedList{Total: 3, Hidden: 1, Truncated: true, Items: []fleet.RelatedItem{{Entity: fleet.EntityRef{Label: "a"}}}, Note: "unknown"})
	if b.String() != "  consumers       3 (+1 hidden) (a, ...)\n    unknown\n" {
		t.Errorf("list = %q", b.String())
	}
}

type explainPage struct {
	Related struct {
		Lists map[string]struct {
			Items []struct {
				Entity struct {
					Key string `json:"key"`
				} `json:"entity"`
			} `json:"items"`
		} `json:"lists"`
	} `json:"related"`
	NextCursor string `json:"nextCursor"`
}

func TestFleetExplainRelatedJSON(t *testing.T) {
	q := explainFleet(t)
	out, err := runExplain(t, q, "pay", "--output-format", "json", "--list", "consumers", "--page-size", "1")
	if err != nil {
		t.Fatal(err)
	}
	var first explainPage
	if err := json.Unmarshal([]byte(out), &first); err != nil || first.NextCursor == "" || first.Related.Lists["consumers"].Items[0].Entity.Key != "cart" {
		t.Fatalf("first page = %v %s", err, out)
	}
	out, err = runExplain(t, q, "pay", "--output-format", "json", "--list", "consumers", "--page-size", "1", "--cursor", first.NextCursor)
	var second explainPage
	if err != nil || json.Unmarshal([]byte(out), &second) != nil || second.NextCursor != "" || second.Related.Lists["consumers"].Items[0].Entity.Key != "shop" {
		t.Errorf("second page = %v %s", err, out)
	}
	whole, err := runExplain(t, q, "pay", "--output-format", "json")
	var m map[string]any
	if err != nil || json.Unmarshal([]byte(whole), &m) != nil || m["related"] == nil || m["meta"] == nil || m["nextCursor"] != nil {
		t.Errorf("whole = %v %s", err, whole)
	}
}

// TestExplainSignedInRestricted: explain over the signed-in person's view
// of a two-cluster fleet answers only what that view holds: the service in
// the cluster the person may not read is not found, and the related lists of
// a visible one never name it.
func TestExplainSignedInRestricted(t *testing.T) {
	h := &hostClusters{allow: func(host, ns string) bool { return host == "https://eu" && ns == "prod" }}
	d := readDeps(nil)
	d.dynamicFor = h.dynamicFor
	home := &rest.Config{Host: "https://eu"}
	d.clusterConfig = func() (*rest.Config, error) { return home, nil }
	entries := []app.K8sEntry{entry("eu-prod", "https://eu", "uid-eu"), entry("us-prod", "https://us", "uid-us")}
	d.resolveK8s = func(*app.Service, context.Context, bool, []string) []app.K8sEntry { return entries }
	views := parityViews(t, d, home, entries, authn.Person{User: "alice", Groups: []string{"team-a"}}, twoClusterQuery(t))
	q := views["dashboard mcp"]
	if _, err := q.ExplainWith("prod-us-prod", "", &fleet.RelatedQuery{}); err == nil {
		t.Error("a service in a cluster alice may not read must not be explained")
	}
	res, err := q.ExplainWith("prod-eu-prod", "", &fleet.RelatedQuery{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res.Related.Lists)
	if strings.Contains(string(raw), "us-prod") {
		t.Errorf("the related lists name the hidden cluster: %s", raw)
	}
	dash, _ := views["dashboard"].ExplainWith("prod-eu-prod", "", &fleet.RelatedQuery{})
	if again, _ := json.Marshal(dash.Related.Lists); string(again) != string(raw) {
		t.Errorf("dashboard related = %s, dashboard mcp %s", again, raw)
	}
}

func TestFleetExplainReadinessText(t *testing.T) {
	for _, tc := range []struct {
		r    *fleet.ExplainReadiness
		want string
	}{
		{nil, ""},
		{&fleet.ExplainReadiness{Declared: true, Score: 100, MinScore: 90}, "  readiness       100/90 passing\n"},
		{&fleet.ExplainReadiness{Declared: true, Score: 50, MinScore: 90, Code: "READINESS_BELOW_MINIMUM", Fix: "complete them",
			Missing: []fleet.ReadinessEvidence{{ID: "load-test"}, {ID: "runbook"}}, Blocks: []string{"prod-eu", "production"}},
			"  readiness       50/90 READINESS_BELOW_MINIMUM, blocks prod-eu, production\n  fix             complete them (load-test, runbook)\n"},
		{&fleet.ExplainReadiness{Code: "READINESS_UNKNOWN", Fix: "declare them"}, "  readiness       not declared READINESS_UNKNOWN\n  fix             declare them\n"},
	} {
		var b bytes.Buffer
		printExplainReadiness(&b, tc.r)
		if b.String() != tc.want {
			t.Errorf("readiness %+v =\n%q\nwant\n%q", tc.r, b.String(), tc.want)
		}
	}
}
