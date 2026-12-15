package main

import (
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestCreatedServiceContractIsValid (cold test 3, C3): a service a person
// creates passed the publish check, so its page says its contract is valid,
// never "unknown".
func TestCreatedServiceContractIsValid(t *testing.T) {
	_, w := reachDemo(t)
	c := newDemoCreator(func(*http.Request) string { return story.Alice.User })
	c.tab = newTab(w.fold, w, w.delivery, func(err error) { t.Error(err) })
	text := "pactoVersion: \"2.6\"\nservice:\n  name: refund-notifier\n  version: 0.1.0\n  owner:\n    team: payments\n"
	if err := c.fold("refund-notifier", text, story.Alice.User); err != nil {
		t.Fatal(err)
	}
	q := w.fold.cur.Load()
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Name: "refund-notifier", Limit: 5})
	if err != nil || len(l.Entities) == 0 {
		t.Fatalf("the created service is not in the fleet: %v", err)
	}
	st := q.StatusOf(fleet.KindService, l.Entities[0].Key)
	for _, p := range st.Parts {
		if p.Name == fleet.PartContract && p.State != fleet.PartOK {
			t.Fatalf("contract part = %+v", p)
		}
	}
}

// TestCreatedServiceRetires: a service a person created and nobody uses
// retires cleanly, and the version leaves the fleet the tab reads.
func TestCreatedServiceRetires(t *testing.T) {
	_, w := reachDemo(t)
	c := newDemoCreator(func(*http.Request) string { return story.Alice.User })
	c.tab = newTab(w.fold, w, w.delivery, func(err error) { t.Error(err) })
	text := "pactoVersion: \"2.6\"\nservice:\n  name: refund-notifier\n  version: 0.1.0\n  owner:\n    team: payments\n"
	if err := c.fold("refund-notifier", text, story.Alice.User); err != nil {
		t.Fatal(err)
	}
	retire := block.Change{Kind: block.KindService, Name: "refund-notifier", Action: block.ActionRetire, Version: "0.1.0"}
	if gone, err := c.tab.onRetire(retire, story.Alice.User); !gone || err != nil {
		t.Fatalf("retire: gone=%v %v", gone, err)
	}
	l, err := w.fold.cur.Load().Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Name: "refund-notifier", Limit: 5})
	if err != nil || len(l.Entities) != 0 {
		t.Fatalf("the retired service is still in the fleet: %+v %v", l.Entities, err)
	}
	// the Audit log keeps both: the publish and the retire after it
	pg, err := w.audit.reader.Read(auditlog.Filter{Objects: []string{"refund-notifier"}, Limit: 5}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var acts []string
	for _, e := range pg.Events {
		acts = append(acts, e.Action)
	}
	if !slices.Contains(acts, "retired") || !slices.Contains(acts, "published") {
		t.Fatalf("the Audit log of refund-notifier = %v, want published and retired", acts)
	}
	if gone, _ := c.tab.onRetire(block.Change{Kind: block.KindService, Name: "payments", Action: block.ActionRetire, Version: "2.1.0"}, story.Alice.User); gone {
		t.Fatal("a version the story's own fleet holds left it")
	}
}
