package positioning

import (
	"strings"
	"testing"
)

// TestText: the plain block opens on the Tagline, keeps the spec's order
// and ends on the two doors as published URLs.
func TestText(t *testing.T) {
	got := Text()
	want := Tagline + "\n\n" + Lead + "\n\n" + SeeGateDeliverTitle + " " + SeeGateDeliver + "\n\n" + WhoBreaks + "\n\n" +
		"Try it on your laptop (no account): https://pacto.run/latest/quickstart/#step-5-of-5-find-the-affected-consumers\n" +
		"Start as a small team: https://pacto.run/latest/run-alone-or-small-team/"
	if got != want {
		t.Errorf("Text() =\n%s\nwant\n%s", got, want)
	}
}

func TestDoorURL(t *testing.T) {
	if got := Doors[0].URL(""); got != "quickstart.md#step-5-of-5-find-the-affected-consumers" {
		t.Errorf("relative door URL %q", got)
	}
	if got := Doors[1].URL(""); got != "run-alone-or-small-team.md" || strings.Contains(Doors[1].URL(DocsBase), ".md") {
		t.Errorf("door URLs %q, %q", got, Doors[1].URL(DocsBase))
	}
}
