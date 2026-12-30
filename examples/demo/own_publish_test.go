package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// ownPublishFixture is where TestOwnPublishIsSignedAsTheSession writes the server
// answers the builder's stale-base test (data/builder/staleBase.server.test.ts)
// reads who published a version from: the session of the person who published it
// and the reads publishedVersion makes of that version.
const ownPublishFixture = "../../pkg/dashboard/frontend/src/app/data/builder/testdata/own-publish.json"

// ownPublishService is the service the person edits from the builder.
const ownPublishService = "payments-webhooks"

// TestOwnPublishIsSignedAsTheSession is RC46: who published a version is the
// server's record of it. On every demo and scale fixture, booted as the tab
// boots it, the signed-in person publishes the next version of a service through
// the one write path; the revision the server then serves lists, among its
// verified signers, exactly the identity the session says a signature by that
// person names (session.signsAs), so the builder reads the person's own publish
// as theirs from the server alone, whatever the browser remembers. The default
// fixture's answers are the frontend's fixture (PACTO_UPDATE_GOLDEN=1 writes it).
func TestOwnPublishIsSignedAsTheSession(t *testing.T) {
	for _, f := range demoFixtures() {
		t.Run(f.name, func(t *testing.T) {
			b := bootFixture(t, f)
			h := b.Handler
			// the person the tab opens as (boot.js) and a service of that person's team: the small fleet is the platform
			// team's, and opens as pat
			person, ownPublishService, team := story.Alice.Name, ownPublishService, "payments"
			if f.in.Fleet == smallFleetParam {
				person, ownPublishService, team = story.Pat.Name, smallServices[0].name, smallTeam()
			}
			if err := b.Delivery.SetPersona(person, false); err != nil {
				t.Fatal(err)
			}
			var session struct {
				SignsAs string `json:"signsAs"`
			}
			rawSession := getRaw(t, h, "/api/session", &session)
			if session.SignsAs == "" {
				t.Fatal("the signed-in session names no identity its signature names (signsAs)")
			}
			v := publishChange(t, h, dashboard.BlockChangeInput{Kind: "service", Name: ownPublishService, Edit: map[string]any{"add_environments": []any{map[string]any{
				"name": "pr-own", "noFile": true, "lifetime": "temporary", "expires": "2099-01-01T00:00:00Z", "owner": map[string]any{"team": team}}}}})
			// the reads publishedVersion makes (data/builder/drafts.ts): the service by name, its history at the version,
			// the revision it jumped to
			entities := "/api/fleet/entities?name=" + ownPublishService + "&kinds=service&limit=50"
			var ents struct {
				Entities []struct{ Key, Label string } `json:"entities"`
			}
			rawEnts := getRaw(t, h, entities, &ents)
			i := slices.IndexFunc(ents.Entities, func(e struct{ Key, Label string }) bool { return e.Label == ownPublishService })
			if i < 0 {
				t.Fatalf("%s: no service %s", entities, ownPublishService)
			}
			history := "/api/fleet/history?service=" + url.QueryEscape(ents.Entities[i].Key) + "&jump=" + url.QueryEscape(v)
			var hist fleet.HistoryWindow
			rawHist := getRaw(t, h, history, &hist)
			if hist.Jumped == nil || hist.Jumped.Version != v {
				t.Fatalf("%s: jumped to %+v, want version %s", history, hist.Jumped, v)
			}
			revision := "/api/fleet/entities/revision?key=" + url.QueryEscape(string(hist.Jumped.Key))
			var rev struct {
				Revision struct {
					Provenance struct {
						Bundle struct {
							Signers []struct{ Subject string } `json:"signers"`
						} `json:"bundle"`
					} `json:"provenance"`
				} `json:"revision"`
			}
			rawRev := getRaw(t, h, revision, &rev)
			var signers []string
			for _, s := range rev.Revision.Provenance.Bundle.Signers {
				signers = append(signers, s.Subject)
			}
			if !slices.Contains(signers, session.SignsAs) {
				t.Fatalf("%s %s was published by the session (signsAs %q); the server lists its signers as %q", ownPublishService, v, session.SignsAs, signers)
			}
			if f.name != "default" {
				return
			}
			fx := map[string]any{"service": ownPublishService, "version": v, "session": rawSession,
				"http": map[string]json.RawMessage{entities: rawEnts, history: rawHist, revision: rawRev}}
			got, committed, ok := committedFixture(t, ownPublishFixture, fx, "TestOwnPublishIsSignedAsTheSession")
			if ok && ownPublishFacts(t, got) != ownPublishFacts(t, committed) {
				t.Fatalf("%s is stale: run PACTO_UPDATE_GOLDEN=1 go test -run TestOwnPublishIsSignedAsTheSession ./examples/demo\nnow %s\ncommitted %s",
					ownPublishFixture, ownPublishFacts(t, got), ownPublishFacts(t, committed))
			}
		})
	}
}

// ownPublishFacts is what the frontend's test reads of a fixture: the version, who the session signs as, the reads and the
// signers the revision read lists.
func ownPublishFacts(t *testing.T, b []byte) string {
	t.Helper()
	var fx struct {
		Version string
		Session struct {
			SignsAs string `json:"signsAs"`
		}
		HTTP map[string]json.RawMessage `json:"http"`
	}
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	out := fx.Version + " " + fx.Session.SignsAs
	for _, k := range slices.Sorted(maps.Keys(fx.HTTP)) {
		var rev struct {
			Revision struct {
				Provenance struct {
					Bundle struct {
						Signers []struct{ Subject string } `json:"signers"`
					} `json:"bundle"`
				} `json:"provenance"`
			} `json:"revision"`
		}
		_ = json.Unmarshal(fx.HTTP[k], &rev)
		out += " " + k
		for _, s := range rev.Revision.Provenance.Bundle.Signers {
			out += " signer:" + s.Subject
		}
	}
	return out
}

// getRaw reads path through h into out and answers its body as read.
func getRaw(t *testing.T, h http.Handler, path string, out any) json.RawMessage {
	t.Helper()
	var raw json.RawMessage
	getJSON(t, h, path, &raw)
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
	return raw
}
