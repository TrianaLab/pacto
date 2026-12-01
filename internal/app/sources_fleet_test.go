package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/fleetsrc"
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
