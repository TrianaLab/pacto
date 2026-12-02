package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
	"github.com/trianalab/pacto/v4/pkg/runrecord/stats"
)

// impactRecord is a clear impact run of service from repository acme/<service>.
func impactRecord(service string) runrecord.Record {
	r := diffRecord(service)
	r.Kind, r.ID, r.Classification = runrecord.KindImpact, runrecord.ID(runrecord.KindImpact, service, "a", "b"), ""
	r.Outcome, r.Gate = runrecord.OutcomePassed, &runrecord.Gate{Verdict: runrecord.VerdictClear}
	r.Repository, r.Ref = "acme/"+service, "refs/heads/main"
	return r
}

// pathRecorder records the registry paths a read requests.
func pathRecorder(mu *sync.Mutex, paths *[]string) func(http.Handler) http.Handler {
	return func(inner http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			*paths = append(*paths, r.URL.String())
			mu.Unlock()
			inner.ServeHTTP(w, r)
		})
	}
}

func TestRepositoryRunsReadsOnlyVisibleNames(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var paths []string
	s, path := statsService(t, pathRecorder(&mu, &paths), impactRecord("payments"), impactRecord("orders"))
	mu.Lock()
	paths = nil
	mu.Unlock()
	place := func(string) (stats.Placement, bool) { return stats.Placement{}, true }
	runs, err := s.RepositoryRuns(t.Context(), path, stats.Scope{Restricted: true, Place: place, Names: []string{"orders"}})
	if err != nil || len(runs.Runs) != 1 || runs.Runs["orders"][0].State != fleet.PlanClear || runs.Runs["orders"][0].Ref != "refs/heads/main" {
		t.Fatalf("runs = %+v err = %v", runs, err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range paths {
		if strings.Contains(p, "/tags/list") || strings.Contains(p, runrecord.AnchorTag("payments")) {
			t.Errorf("read a hidden anchor: %s", p)
		}
	}
}

func TestRepositoryRunsRestrictedNoNamesReadsNothing(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var paths []string
	s, path := statsService(t, pathRecorder(&mu, &paths), impactRecord("orders"))
	mu.Lock()
	paths = nil
	mu.Unlock()
	place := func(string) (stats.Placement, bool) { return stats.Placement{}, true }
	runs, err := s.RepositoryRuns(t.Context(), path, stats.Scope{Restricted: true, Place: place})
	mu.Lock()
	defer mu.Unlock()
	if err != nil || len(runs.Runs) != 0 || len(paths) != 0 {
		t.Fatalf("runs = %+v err = %v paths %v", runs, err, paths)
	}
}

func TestRepositoryRunsNilWithoutRegistry(t *testing.T) {
	t.Parallel()
	runs, err := NewService(nil, nil).RepositoryRuns(t.Context(), "", stats.Scope{})
	if runs != nil || err != nil {
		t.Fatalf("runs = %+v err = %v", runs, err)
	}
}

func TestRepositoryRunsReadErrorIsGeneric(t *testing.T) {
	t.Parallel()
	s := NewService(nil, nil)
	s.sys.statsRepo = func(string) (*remote.Repository, error) { return nil, errors.New("secret-anchor") }
	_, err := s.RepositoryRuns(t.Context(), "reg.example/stats", stats.Scope{Restricted: true, Names: []string{"orders"}})
	if err == nil || strings.Contains(err.Error(), "secret-anchor") {
		t.Fatalf("err = %v", err)
	}
}

// namesakeFleet holds shop/pay, running in shop, and vault/pay, running in
// vault: one bare name, two services.
func namesakeFleet(t *testing.T) *fleet.Query {
	t.Helper()
	var col fleet.Collection
	for _, ns := range []string{"shop", "vault"} {
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "pay", Version: "1.0.0", Owner: contract.Owner{Team: ns}}}
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:" + ns, Domain: ns})
		col.Targets = append(col.Targets, fleet.RawTarget{Scope: ns, Kind: fleet.SourceKindKubernetes, Name: "pay", Service: "pay", Domain: ns, Compliance: fleet.StatusCompliant})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return statsClock }}, fleet.NewMemorySource("k8s", "kubernetes", &col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// A hidden service and a visible one share a bare name: the records of that
// name never land on the visible one.
func TestRepositoryRunsHiddenNamesakeNeverLands(t *testing.T) {
	t.Parallel()
	s, path := statsService(t, nil, impactRecord("pay"))
	full := namesakeFleet(t)
	view := full.Restrict(func(_, ns string) bool { return ns == "shop" }, nil)
	runs, err := s.RepositoryRuns(t.Context(), path, stats.Scope{Restricted: true, Place: stats.FleetPlacement(full, view), Names: stats.VisibleNames(view)})
	if err != nil || len(runs.Runs) != 0 {
		t.Fatalf("runs = %+v err = %v", runs, err)
	}
}
