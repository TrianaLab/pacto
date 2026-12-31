package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
)

// storyRemoval is payments-api 4.2.0 with POST /v1/refunds removed, as the
// agent's 5.0.0 proposes it: the impact of the story's refused change.
func storyRemoval(t *testing.T) *impact.Result {
	t.Helper()
	dir := filepath.Join("bundles", "payments-api", "v4.2.0")
	oldC, oldFS := readBundle(t, dir)
	newFS := fstest.MapFS{}
	for _, name := range []string{"pacto.yaml", "interfaces/openapi.yaml"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		newFS[name] = &fstest.MapFile{Data: raw}
	}
	api := string(newFS["interfaces/openapi.yaml"].Data)
	start := strings.Index(api, "  /v1/refunds:\n")
	end := strings.Index(api, "  /v2/refunds:\n")
	if start < 0 || end < start {
		t.Fatal("payments-api 4.2.0 does not list POST /v1/refunds before POST /v2/refunds")
	}
	newFS["interfaces/openapi.yaml"].Data = []byte(api[:start] + api[end:])
	newC, err := contract.Parse(strings.NewReader(strings.Replace(string(newFS["pacto.yaml"].Data), "version: 4.2.0", "version: 5.0.0", 1)))
	if err != nil {
		t.Fatal(err)
	}
	return impact.Analyze(context.Background(), oldC, newC, oldFS, newFS, demoFleet(t), impact.Options{IncludeObserved: true})
}

// TestStoryFleetConsumers: removing POST /v1/refunds from payments-api is
// blocked by exactly checkout-api (^4.0) and support-portal (^4.1), which
// run in production, and ledger-sync stays unknown, never compatible.
func TestStoryFleetConsumers(t *testing.T) {
	res := storyRemoval(t)
	if res.Classification != "BREAKING" || res.Gate != impact.GateBlocked {
		t.Fatalf("classification %s gate %s: %s", res.Classification, res.Gate, res.GateReason)
	}
	var blocking []string
	verdict := map[string]string{}
	for _, c := range res.Consumers {
		verdict[c.Service] = c.CompatibilityVerdict
		if c.CompatibilityVerdict == impact.CompatibilityIncompatible && len(c.Targets) > 0 {
			blocking = append(blocking, c.Service)
		}
	}
	slices.Sort(blocking)
	if !slices.Equal(blocking, []string{"checkout-api", "support-portal"}) {
		t.Errorf("blocking consumers %v, want checkout-api and support-portal (verdicts %v)", blocking, verdict)
	}
	if verdict["ledger-sync"] != impact.CompatibilityUnknown {
		t.Errorf("ledger-sync verdict %q, want unknown", verdict["ledger-sync"])
	}
}

// TestStoryFleetCompletenessPartial: the answer is partial, and ledger-sync
// runs on the one cluster whose traffic source could not be read.
func TestStoryFleetCompletenessPartial(t *testing.T) {
	res := storyRemoval(t)
	if res.Completeness != fleet.CompletenessPartial {
		t.Errorf("completeness %s, want partial", res.Completeness)
	}
	i := slices.IndexFunc(res.Consumers, func(c impact.AffectedConsumer) bool { return c.Service == "ledger-sync" })
	if i < 0 || !slices.Contains(res.Consumers[i].Clusters, storyUSClusterID) {
		t.Fatalf("ledger-sync consumer %+v, want it on cluster %s", res.Consumers, storyUSClusterID)
	}
	q := fleet.NewQuery(demoFleet(t))
	for _, c := range q.ClusterSummaries() {
		switch c.ID {
		case storyUSClusterID:
			if c.Status != fleet.SourceUnavailable {
				t.Errorf("cluster %s status %s, want unavailable", c.Name, c.Status)
			}
		case storyEUClusterID:
			if c.Status != fleet.SourceAvailable || c.Name != "eu-central" {
				t.Errorf("cluster %s status %s, want prod-eu available", c.Name, c.Status)
			}
		}
	}
}

// TestStoryStagesLadder: payments-api and refunds-worker each climb dev,
// staging and production. Dev takes versions from the registry, each later
// Stage from the one before, dev and staging ship on their own after checks
// and production waits for a person.
func TestStoryStagesLadder(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, svc := range []string{"payments-api", "refunds-worker"} {
		upstream := ""
		for _, env := range storyLadder {
			s, err := d.Stage(t.Context(), env, svc)
			if err != nil {
				t.Fatalf("%s in %s: %v", svc, env, err)
			}
			switch {
			case s.Spec.Environment != env || s.Spec.Service.Name != svc:
				t.Errorf("%s/%s spec %+v", env, svc, s.Spec)
			case upstream == "" && s.Spec.Candidates.Registry == nil:
				t.Errorf("%s/%s takes no versions from the registry", env, svc)
			case upstream != "" && (s.Spec.Candidates.UpstreamStage == nil || *s.Spec.Candidates.UpstreamStage != delivery.StageRef{Name: svc, Namespace: upstream}):
				t.Errorf("%s/%s candidates %+v, want upstream %s", env, svc, s.Spec.Candidates, upstream)
			case s.Spec.Approval.Always != (env == story.Prod):
				t.Errorf("%s/%s approval always %v", env, svc, s.Spec.Approval.Always)
			case s.Status.Level != delivery.LevelAutonomous:
				t.Errorf("%s/%s level %s", env, svc, s.Status.Level)
			}
			upstream = env
		}
	}
}

// TestStoryOwners: every story service names its owner, and checkout-api
// names who is on call.
func TestStoryOwners(t *testing.T) {
	snap := demoFleet(t)
	for svc, team := range map[string]string{"payments-api": "payments-ops", "checkout-api": "checkout", // 2.7.2 names checkout, the one name of the team gift-cards names too (R13-08)

		"support-portal": "support-team", "ledger-sync": "ledger-team", "refunds-worker": "payments-ops"} {
		s := snap.Services[fleet.ServiceKey(svc)]
		if s == nil {
			t.Errorf("%s is not in the demo fleet", svc)
			continue
		}
		if s.Owner.Team != team {
			t.Errorf("%s owner %q, want %s", svc, s.Owner.Team, team)
		}
	}
	if s := snap.Services["checkout-api"]; s != nil && !slices.ContainsFunc(s.Owner.Contacts, func(c contract.OwnerContact) bool {
		return c.Value == "dana@acme.io" && c.Purpose == "oncall"
	}) {
		t.Errorf("checkout-api contacts %+v, want dana@acme.io on call", s.Owner.Contacts)
	}
}
