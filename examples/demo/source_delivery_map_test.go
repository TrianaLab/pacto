package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"gopkg.in/yaml.v3"
)

// TestPublishedMapBecomesStages is J2 under the dashboard: a person publishes
// the platform map with staging between test and prod on main, and every
// read after it (Delivery, payments-service's page and its Stage) reads
// main as test, staging, prod, its checks still on the step into prod.
func TestPublishedMapBecomesStages(t *testing.T) {
	src, _ := demoNarrativeFleet(t)
	tab := &tabPublished{}
	d, h := demoServerWith(t, func(o *dashboard.Options) { o.Blocks = demoTabKernel(nil, nil, tab) })
	tab.onMap = d.applyMap
	d.orgDelivery(time.Now())
	d.flagship(src, time.Now())

	before := mainLadder(t, h, "")
	if before.Name != "main" || !slices.Equal(before.Stations, []string{story.Test, story.Prod}) {
		t.Fatalf("before the publish main is %q %v", before.Name, before.Stations)
	}
	var v map[string]any
	if err := yaml.Unmarshal([]byte(strings.Replace(demoPlatformMapDoc, "path: [test, prod]\n  gates:\n    test>prod:", "path: [test, staging, prod]\n  gates:\n    staging>prod:", 1)), &v); err != nil {
		t.Fatal(err)
	}
	decl, _ := yaml.Marshal(v)
	tab.publish(block.Plan{Name: "platform-map", Change: block.Change{Kind: block.KindLadder, Name: "platform-map"}, Declarations: decl}, story.Alice.User)

	var list struct{ Blocks []struct{ Name, Ref string } }
	call(t, h, "GET", "/api/block/list?kind=ladder", "", &list)
	if len(list.Blocks) == 0 || !strings.Contains(list.Blocks[0].Ref, "ladder-5") {
		t.Fatalf("the newest platform map is not listed first: %+v", list.Blocks)
	}
	for _, svc := range []string{"", "payments-service"} {
		l := mainLadder(t, h, svc)
		if l.Name != "main" || !slices.Equal(l.Stations, []string{story.Test, "staging", story.Prod}) {
			t.Fatalf("%q: after the publish main is %q %v", svc, l.Name, l.Stations)
		}
		into := l.Segments[1]
		if platform, added := checksOf(into); platform != 6 || added != 1 {
			t.Errorf("%q: staging > prod counts %d +%d, want 6 +1: %+v", svc, platform, added, into.Gates)
		}
	}
	if st := d.stage("staging", "payments-service"); st == nil || st.Spec.Candidates.UpstreamStage.Namespace != story.Test {
		t.Fatalf("payments-service in staging: %+v", st)
	}
	if u := d.stage(story.Prod, "payments-service").Spec.Candidates.UpstreamStage; u.Namespace != "staging" {
		t.Errorf("payments-service in prod takes versions from %s, want staging", u.Namespace)
	}
}

// checksOf counts seg's release checks as the dashboard does (splitChecks):
// the platform's and those services added; soak and verify judge a release
// after it lands and count as neither.
func checksOf(seg dashboard.LadderSegment) (platform, added int) {
	for _, g := range seg.Gates {
		switch {
		case g.Type == dashboard.GateTypeSoak || g.Type == dashboard.GateTypeVerify:
		case g.Platform:
			platform++
		default:
			added++
		}
	}
	return platform, added
}

// mainLadder is the ladder named main the environments read answers,
// narrowed to svc when it names one.
func mainLadder(t *testing.T, h http.Handler, svc string) dashboard.DeliveryLadder {
	t.Helper()
	var out struct{ Ladders []dashboard.DeliveryLadder }
	path := "/api/delivery/environments"
	if svc != "" {
		path += "?service=" + svc
	}
	if code := call(t, h, "GET", path, "", &out); code != 200 {
		t.Fatalf("%s: %d", path, code)
	}
	for _, l := range out.Ladders {
		if l.Name == "main" {
			return l
		}
	}
	t.Fatalf("%s: no ladder named main in %+v", path, out.Ladders)
	return dashboard.DeliveryLadder{}
}
