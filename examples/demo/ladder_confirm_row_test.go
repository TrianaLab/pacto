package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestLadderConfirmRowIsTheInbox: the To do's Confirm the new environment row (todo.review ladder:<digest>) is listed for
// exactly the persons the inbox lets confirm the proposal (canConfirm, the rule deliveryLadderConfirm holds the write to).
// A second rule on the row alone (the ladder's block owner, team platform) hid it from alice, whose Confirm the demo
// allows (crawl 2026-12-31: the row and its Confirm dialog left 17 route widths).
func TestLadderConfirmRowIsTheInbox(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
	})
	listed := 0
	for name := range personas {
		d.persona = name
		var inbox struct {
			Ladder *dashboard.InboxLadder `json:"ladder"`
		}
		if code := call(t, h, "GET", "/api/delivery/inbox?limit=1", "", &inbox); code != 200 {
			t.Fatalf("%s: inbox %d", name, code)
		}
		var a facts.Answer
		if code := call(t, h, "GET", "/api/facts?keys=todo.review&rows=-1", "", &a); code != 200 || len(a.Facts) != 1 {
			t.Fatalf("%s: facts %d %+v", name, code, a)
		}
		l := inbox.Ladder
		want := l != nil && l.CanConfirm && len(l.Proposal) > 0 && l.Unread == ""
		got := slices.ContainsFunc(a.Facts[0].Rows, func(r string) bool { return strings.HasPrefix(r, "ladder:") })
		if got != want {
			t.Errorf("%s: the To do lists the ladder row %v, the inbox lets them confirm it %v", name, got, want)
		}
		if got {
			listed++
		}
	}
	if listed == 0 {
		t.Fatal("no persona is offered the demo's ladder proposal: the check holds nothing")
	}
}
