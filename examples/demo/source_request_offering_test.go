package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoRequestOfferingResolves (R1/B1): a request for an offering, the
// edit the dashboard writes from the offering's own consume snippet (its
// dependency and its configuration), folds a revision whose offering use
// resolves: no unresolved dependency, and the use answers by its
// configuration name, Ready once the demo's adapter takes its turn.
func TestDemoRequestOfferingResolves(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	// the adapter's turn at once, as readyIn runs it once the promoter delivers the revision
	tab := &tabPublished{taken: w.delivery.versionsOf, onRevision: f.publish, onRequest: func(rev fleet.RawRevision, c block.Change) {
		f.ready = requestTurn(f.ready, requestReady(f.cur.Load(), rev, c, demoNow()))
		if err := f.fold(); err != nil {
			t.Fatal(err)
		}
	}}
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	wr := demoBlockWriter{k: k, who: func(*http.Request) string { return story.Alice.User }, tab: tab}
	for _, offering := range []string{"certificate", "backup", "cache"} {
		requestOffering(t, wr, f.cur.Load(), offering)
	}
	q := f.cur.Load()
	d, err := q.EntityDetail(fleet.KindService, "payments-webhooks")
	if err != nil || d.Service == nil {
		t.Fatal(err)
	}
	for _, u := range d.Service.UnresolvedDependencies.Items {
		t.Errorf("payments-webhooks reads an offering as an unresolved service: %+v", u)
	}
	named, secrets := map[string]bool{}, map[string]string{}
	for _, u := range d.Service.ConsumedOfferings.Items {
		for _, rq := range u.Requested {
			named[rq.Entry] = len(u.Provisioning) > 0
			for _, st := range u.Provisioning {
				named[rq.Entry] = named[rq.Entry] && st.Phase == "Ready"
				secrets[rq.Entry] = st.Secret
			}
		}
	}
	for _, n := range []string{"certificate-use", "backup-use", "cache-use"} {
		if !named[n] {
			t.Errorf("no offering use answers by its configuration name %s Ready: %+v", n, d.Service.ConsumedOfferings.Items)
		}
	}
	// the Secret is the one each offering declares for the claim: a cache's, and none for a backup
	if c := secrets["cache-use"]; !strings.HasPrefix(c, "payments-webhooks-cache-use") || !strings.HasSuffix(c, "-valkey-auth") || secrets["backup-use"] != "" {
		t.Errorf("secrets %v, want the offering's own", secrets)
	}
}

// requestOffering publishes, through wr, the request for offering the
// dashboard writes from its consume snippet in q, as configuration
// <offering>-use of payments-webhooks.
func requestOffering(t *testing.T, wr demoBlockWriter, q *fleet.Query, offering string) {
	t.Helper()
	d, err := q.EntityDetail(fleet.KindOffering, offering)
	if err != nil || d.Offering == nil || len(d.Offering.Providers.Items) == 0 || d.Offering.Providers.Items[0].Consume == nil {
		t.Fatalf("%s: no consume snippet: %v", offering, err)
	}
	e := d.Offering.Providers.Items[0].Consume.Entries
	set := map[string]any{}
	if e.Dependency != nil {
		set["add_dependencies"] = []any{map[string]any{"name": e.Dependency.Name, "ref": e.Dependency.Ref, "required": true, "compatibility": e.Dependency.Compatibility}}
	}
	var cfgs []any
	for _, c := range e.Configurations {
		cfgs = append(cfgs, map[string]any{"name": offering + "-use", "ref": c.Ref, "required": true})
	}
	set["add_configuration_refs"] = cfgs
	c := block.Change{Kind: block.KindService, Name: "payments-webhooks", Edit: &block.Edit{Set: set}}
	p, _, err := wr.Plan(nil, nil, c)
	if err != nil {
		t.Fatalf("%s: %v", offering, err)
	}
	p.Change = c
	if _, _, err := wr.Publish(nil, nil, p, ""); err != nil {
		t.Fatalf("%s: %v", offering, err)
	}
}

// TestDemoRequestOfferingResolvesLater: a request made minutes after the
// demo loaded is reported at the demo's clock, so its reports still speak
// for its revision.
func TestDemoRequestOfferingResolvesLater(t *testing.T) {
	clock := demoClock
	demoClock = time.Now().Add(-10 * time.Minute).UTC().Truncate(time.Second)
	t.Cleanup(func() { demoClock = clock })
	TestDemoRequestOfferingResolves(t)
}
