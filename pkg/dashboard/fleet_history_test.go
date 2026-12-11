package dashboard

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// historyFleet has app in namespace shop and lib in ops, each at 1.0.0 and
// 1.1.0, their targets running 1.0.0.
func historyFleet(t *testing.T) *fleet.Query {
	t.Helper()
	c := &fleet.Collection{}
	for _, s := range []struct{ name, ns string }{{"app", "shop"}, {"lib", "ops"}} {
		for _, v := range []string{"1.0.0", "1.1.0"} {
			d := validDigest(fmt.Sprintf("%x", sha256.Sum256([]byte(s.name+v))))
			raw := fmt.Sprintf("pactoVersion: \"2.0\"\nservice:\n  name: %s\n  version: %s\n", s.name, v)
			c.Revisions = append(c.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
				Service: contract.Service{Name: s.name, Version: v}}, RawYAML: []byte(raw), FS: fstest.MapFS{}},
				ResolvedRef: "oci://x/" + s.name + "@" + d, Digest: d})
			if v == "1.0.0" {
				c.Targets = append(c.Targets, fleet.RawTarget{Scope: s.ns, Kind: fleet.SourceKindKubernetes, Name: s.name + "-1", Service: s.name,
					ResolvedRef: "oci://x/" + s.name + "@" + d, Digest: d})
			}
		}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return feedStart }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, c))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestFleetHistoryRead: the history and compare reads answer one service's
// revisions and their diff, and refuse what they cannot resolve.
func TestFleetHistoryRead(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(historyFleet(t))})
	var w fleet.HistoryWindow
	getJSON(t, base+"/api/fleet/history?service=app&breaking=false&since=2020-01-01T00:00:00Z&lastVisit=2020-01-01T00:00:00Z", http.StatusOK, &w)
	if w.Revisions != 2 || len(w.Running) != 1 || w.Running[0].Version != "1.0.0" || w.Anchors.Latest.Version != "1.1.0" {
		t.Fatalf("history %+v", w)
	}
	var c fleet.RevisionCompare
	getJSON(t, base+"/api/fleet/compare?service=app&a=running:&b=latest", http.StatusOK, &c)
	if c.A.Version != "1.0.0" || c.B.Version != "1.1.0" || c.Classification != "NON_BREAKING" || len(c.Changes) == 0 {
		t.Fatalf("compare %+v", c)
	}
	for path, code := range map[string]int{
		"/api/fleet/history?service=nope":                 http.StatusNotFound,
		"/api/fleet/history?service=app&cursor=x":         http.StatusUnprocessableEntity,
		"/api/fleet/compare?service=app&a=first&b=9.9.9":  http.StatusNotFound,
		"/api/fleet/compare?service=nope&a=first&b=first": http.StatusNotFound,
	} {
		if got, _ := call(t, http.MethodGet, base+path, nil); got != code {
			t.Errorf("%s: %d, want %d", path, got, code)
		}
	}
	broken := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("no fleet") }})
	for _, path := range []string{"/api/fleet/history?service=app", "/api/fleet/compare?service=app&a=first&b=latest"} {
		if got, _ := call(t, http.MethodGet, broken+path, nil); got < 500 {
			t.Errorf("%s with no fleet: %d", path, got)
		}
	}
}

// TestHistoryRestricted: both reads answer over the viewer's snapshot: a
// service the viewer may not see is not found and never named.
func TestHistoryRestricted(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(historyFleet(t)), View: shopView})
	var w fleet.HistoryWindow
	getJSON(t, base+"/api/fleet/history?service=app", http.StatusOK, &w)
	if w.Revisions != 2 {
		t.Errorf("visible service: %+v", w)
	}
	for _, path := range []string{"/api/fleet/history?service=lib", "/api/fleet/compare?service=lib&a=first&b=latest"} {
		if got, body := call(t, http.MethodGet, base+path, nil); got != http.StatusNotFound || fmt.Sprint(body["detail"]) == "" {
			t.Errorf("%s: %d %v", path, got, body)
		}
	}
}
