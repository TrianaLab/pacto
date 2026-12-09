package cli

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
)

// TestPlatformKindsNeedPlatformRole: a person with service rights only
// publishes no platform kind from a shared dashboard. The only platform
// kinds a shared dashboard plans are a golden path a catalog holds (update
// pactos in the installation namespace) and an inferred offering (update
// on the object its cluster advertised it from, else the owner policy's
// default approvers); any other platform kind is planned in a terminal,
// where the person's own registry and cluster credentials decide (sec-c A2).
func TestPlatformKindsNeedPlatformRole(t *testing.T) {
	var platform []string
	for _, key := range slices.Sorted(maps.Keys(subjectStarts)) {
		if !strings.HasPrefix(key, string(block.KindService)+"/") {
			platform = append(platform, key)
		}
	}
	if !slices.Equal(platform, []string{"golden-path/inferred", "offering/inferred"}) {
		t.Fatalf("a shared dashboard plans the platform starts %v: gate each new one on a platform right and add it here", platform)
	}
	for _, spec := range block.Kinds() {
		if spec.Kind == block.KindService {
			continue
		}
		name := "web"
		c := block.Change{Kind: spec.Kind, Start: &block.Start{Workload: &name}}
		if err := sameSubject(dashboard.DeclareWorkload{Key: "web", Name: "web"}, &c); err == nil {
			t.Errorf("%s from a workload: a shared dashboard planned it", spec.Kind)
		}
	}
	serviceRights := func(_, verb string) (bool, error) { return verb != "update", nil }
	// A golden path: no update pactos, no plan, no publish.
	h := newDeclareHost(t, false, true)
	h.allow = serviceRights
	tw := springTemplate(true)
	if _, err := h.d.Plan(h.req(), tw, dashboard.DeclareInput{ServiceKey: tw.Key}); !forbidden(err, "NotAllowed") {
		t.Errorf("golden path planned for a person with service rights: %v", err)
	}
	if h.d.MayDeclareTemplate(h.req().Context()) {
		t.Error("golden path offered to a person with service rights")
	}
	// An offering a cluster advertised: no update on its source, no publish.
	oh, w := offeringHost(t, false)
	oh.allow = serviceRights
	out := oh.accept(t, w, dashboard.DeclareAcceptInput{IntentDigest: "x", Mode: "sign", OfferingAcceptance: oh.storage()})
	if out.Refusal == nil || out.Refusal.Code != "NotAllowed" || len(oh.repoTags(t, "offerings/xbucket")) != 0 {
		t.Errorf("offering accepted by a person with service rights: %+v", out)
	}
}
