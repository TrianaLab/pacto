package main

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestDemoAcceptMatchesApp: the tab's offering planner refuses what the
// app's planner refuses, with the same code and in the same order, for
// every input the app judges before it reads a registry: no version, a
// version that is no release, a source that is no contribution.
func TestDemoAcceptMatchesApp(t *testing.T) {
	k := app.NewService(&testutil.MockBundleStore{}, nil).BlockKernel()
	xbucket := demoOfferingRepository + "@" + demoXBucket.digest()
	elsewhere := "ghcr.io/acme/elsewhere@sha256:" + strings.Repeat("a", 64)
	for _, c := range []struct{ version, from, want string }{
		{"", elsewhere, "VersionRequired"},
		{"1.0", elsewhere, "VersionConflict"},
		{"1.0.0-rc.1", xbucket, "VersionConflict"},
		{"1.0.0", elsewhere, "OfferingSourceInvalid"},
	} {
		from := block.ParseRef(c.from)
		_, err := k.PlanChange(t.Context(), block.Change{Kind: block.KindOffering, Name: "xbucket", Registry: demoDeclareRegistry, Version: c.version, Owner: "team-storage",
			Start: &block.Start{Inferred: &from}})
		r, _ := refusal.As(err)
		demo := planOffering(dashboard.DeclareWorkload{Offering: "xbucket", From: c.from}, &dashboard.OfferingInput{Version: c.version, Owner: "team-storage"})
		if r == nil || string(r.Code) != c.want || code(demo.Refusal) != c.want {
			t.Errorf("%+v: app %v, demo %s", c, err, code(demo.Refusal))
		}
	}
}
