package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// pushSource writes doc as instance tag of repo with no planner, as a
// second writer racing past the overlap check would.
func pushSource(t *testing.T, e *catEnv, repo, tag string, doc map[string]any) {
	t.Helper()
	body, _ := json.Marshal(doc)
	d, err := e.reg.Write(t.Context(), repo, publish.Blob(sourceType, body, nil))
	if err == nil {
		err = e.reg.Tag(t.Context(), repo, d, tag)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func collect(t *testing.T, src fleet.Source) *fleet.Collection {
	t.Helper()
	col, err := src.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return col
}

// TestInstalledSourcesRowsOverlapAndCost (A5, amendment 2026-11-27l): each
// instance of <registry>/pacto-sources is a row; an overlap already
// published is an ApplierOverlap finding on both rows; a cost instance
// becomes an OpenCost source unless --opencost names it, and one whose URL
// the fleet refuses is only a row.
func TestInstalledSourcesRowsOverlapAndCost(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	repo := e.registry + "/pacto-sources"
	publishSource(t, e, ctx, sourceChange(e, "argo-prod", argoProd))
	pushSource(t, e, repo, "flux-all.1", map[string]any{"type": "flux", "cluster": "eu-prod", "namespace": "*"})
	pushSource(t, e, repo, "spend.1", map[string]any{"type": "cost", "url": "https://cost.acme.io", "currency": "EUR", "clusters": []string{"eu-prod"}})
	pushSource(t, e, repo, "flagged.1", map[string]any{"type": "cost", "url": "https://flag.acme.io", "clusters": []string{"eu-prod"}})
	pushSource(t, e, repo, "odd.1", map[string]any{"type": "cost", "url": "ftp://odd.acme.io", "clusters": []string{"eu-prod"}})

	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}, OpenCost: []fleetsrc.OpenCostSpec{{Name: "flagged"}}})
	ids := make([]string, len(got))
	for i, s := range got {
		ids[i] = s.ID()
	}
	if !slices.Equal(ids, []string{"opencost:spend", sourceKindDataSources}) || got[0].Kind() != fleet.SourceKindCost {
		t.Fatalf("sources %v", ids)
	}
	col := collect(t, got[1])
	if !col.Advisory || len(col.Providers) != 5 {
		t.Fatalf("rows %+v", col.Providers)
	}
	for _, p := range col.Providers {
		overlapped := p.ID == "source:argo-prod" || p.ID == "source:flux-all"
		if overlapped != (p.Status == fleet.SourcePartial) || overlapped != (len(p.Limitations) == 1) || !strings.Contains(p.Evidence, repo) {
			t.Errorf("%s: %+v", p.ID, p)
		}
		if overlapped && (p.Limitations[0].Code != "ApplierOverlap" || !strings.Contains(p.Limitations[0].Message, "argocd argo-prod and flux flux-all")) {
			t.Errorf("%s: %+v", p.ID, p.Limitations)
		}
	}
}

// TestInstalledSourcesEmptyAndUnreadable: a registry with no data sources
// adds nothing; an unreadable one is an advisory source that says so.
func TestInstalledSourcesEmptyAndUnreadable(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	if got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}}); len(got) != 0 {
		t.Fatalf("an empty registry added %d sources", len(got))
	}
	pushSource(t, e, e.registry+"/pacto-sources", "a.1", map[string]any{"type": "kubernetes", "member": "eu-prod"})
	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry, "bad repo"}})
	if len(got) != 2 || got[0].ID() != sourceKindDataSources+"-1" || got[1].ID() != sourceKindDataSources+"-2" {
		t.Fatalf("%d sources", len(got))
	}
	col := collect(t, got[1])
	if !col.Advisory || col.State == nil || col.State.Status != fleet.SourceUnavailable || col.State.Error.Code != "SOURCES_UNREAD" || len(col.Providers) != 0 {
		t.Fatalf("%+v", col)
	}
}

// TestInstalledSourcesReadChildren (26g, KB-S14-4): a pacto-installation
// instance becomes a child source read with the token its env names, on
// behalf of the identity the detection advertises; one whose URL the fleet
// refuses is only a row.
func TestInstalledSourcesReadChildren(t *testing.T) {
	var path, auth string
	child := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.Header.Get(fleet.FederationPathHeader), r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"installation":"key-eu","completeness":"complete","services":[]}`))
	}))
	defer child.Close()
	t.Setenv("PACTO_FEDERATION_TOKEN_EU_CHILD", "fleet-read")
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	repo := e.registry + "/pacto-sources"
	token := map[string]any{"secretKeyRef": map[string]any{"name": "eu", "key": "token"}}
	pushSource(t, e, repo, "eu-child.1", map[string]any{"type": "pacto-installation", "url": child.URL, "token": token})
	pushSource(t, e, repo, "odd.1", map[string]any{"type": "pacto-installation", "url": "ftp://odd.acme.io", "token": token})
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, Installation: &detect.Installation{SnapshotKeyID: "key-root"}})
	detected := filepath.Join(t.TempDir(), "detected.json")
	if err := os.WriteFile(detected, b, 0o600); err != nil {
		t.Fatal(err)
	}
	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}, Detected: detected})
	if len(got) != 2 || got[0].ID() != "pacto-installation:eu-child" {
		t.Fatalf("%v", got)
	}
	if col := collect(t, got[0]); col.Installation == nil || col.Installation.Installation != "key-eu" || path != "key-root" || auth != "Bearer fleet-read" {
		t.Fatalf("%+v %q %q", col, path, auth)
	}
	if got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}}); collect(t, got[0]) == nil || path != "" {
		t.Fatalf("no detection, no identity on the path: %q", path)
	}
}

// TestApplierSources: the instances of every registry's pacto-sources, for
// a status row's overlaps; no registry reads none and an unreadable one is
// the error, never an empty list.
func TestApplierSources(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	if e.svc.ApplierSources(nil) != nil {
		t.Fatal("no registry reads nothing")
	}
	pushSource(t, e, e.registry+"/pacto-sources", "flux-all.1", map[string]any{"type": "flux", "cluster": "eu-prod", "namespace": "*"})
	all, err := e.svc.ApplierSources([]string{e.registry})(ctx)
	if err != nil || len(all) != 1 || all[0].Name != "flux-all" {
		t.Fatalf("%+v %v", all, err)
	}
	if _, err := e.svc.ApplierSources([]string{e.registry, "bad repo"})(ctx); err == nil {
		t.Fatal("an unreadable registry read as no sources")
	}
}
