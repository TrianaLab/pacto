package main

import (
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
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
