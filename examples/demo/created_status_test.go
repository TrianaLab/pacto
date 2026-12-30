package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
// retires cleanly, and the version leaves the fleet the tab reads. The Audit
// log records each at the time the person made it, also when boot.js replays
// the write later (atWrite), and the retire of the only version as removed,
// the word the Remove service dialog uses (cold test 5 M10).
func TestCreatedServiceRetires(t *testing.T) {
	h, w := reachDemo(t)
	c := newDemoCreator(func(*http.Request) string { return story.Alice.User })
	c.tab = newTab(w.fold, w, w.delivery, func(err error) { t.Error(err) })
	text := "pactoVersion: \"2.6\"\nservice:\n  name: refund-notifier\n  version: 0.1.0\n  owner:\n    team: payments\n"
	made := time.Now().Add(time.Hour).Truncate(time.Second)
	var err error
	atWrite(made.UnixMilli(), func() { err = c.fold("refund-notifier", text, story.Alice.User) })
	if err != nil {
		t.Fatal(err)
	}
	retire := block.Change{Kind: block.KindService, Name: "refund-notifier", Action: block.ActionRetire, Version: "0.1.0"}
	// through the writer, as the dashboard's publish runs it: the retire and its one Audit log record (R10-09)
	atWrite(made.Add(2*time.Minute).UnixMilli(), func() {
		_, _, err = demoBlockWriter{tab: c.tab}.personPublish(story.Alice.User, block.Plan{Name: retire.Name, Change: retire})
	})
	if err != nil {
		t.Fatalf("retire: %v", err)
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
	at := map[string]time.Time{}
	for _, e := range pg.Events {
		at[e.Action] = e.Time
	}
	if !at["published"].Equal(made) || !at["removed"].Equal(made.Add(2*time.Minute)) {
		t.Fatalf("the Audit log of refund-notifier = %v, want published at %s and removed two minutes later", at, made)
	}
	// the retired service's history stays in the team it belonged to, and in no other team (auditScopeWithin)
	for teams, want := range map[string]int{"team:payments": 2, "team:platform": 0} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audit?object=refund-notifier&scope=teams&teams="+teams, nil))
		var p auditlog.Page
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Total != want {
			t.Fatalf("the Audit log of refund-notifier under %s = %d %s, want %d events", teams, rec.Code, rec.Body, want)
		}
	}
	if gone, _ := c.tab.onRetire(block.Change{Kind: block.KindService, Name: "payments", Action: block.ActionRetire, Version: "2.1.0"}, story.Alice.User); gone {
		t.Fatal("a version the story's own fleet holds left it")
	}
}
