package main

import (
	"regexp"
	"strings"
	"testing"
)

// TestMetricsStepQuotesNoFigure: the delivery tour's Metrics step names what the
// tiles count and quotes none of their figures, since the tiles follow the
// reader's Showing filter and window and a number in the sentence would drift
// from the page.
func TestMetricsStepQuotesNoFigure(t *testing.T) {
	for _, s := range tourSteps(t, "DELIVERY_TOUR") {
		if s.hash != "#/metrics" {
			continue
		}
		if n := regexp.MustCompile(`\d+`).FindString(s.text); n != "" {
			t.Errorf("the Metrics step quotes %s: %q", n, s.text)
		}
		if !strings.Contains(s.text, "breaking changes caught") {
			t.Errorf("the Metrics step does not name what the first tile counts: %q", s.text)
		}
		return
	}
	t.Fatal("no Metrics step in DELIVERY_TOUR")
}

// TestTourMetricsOpensRepositoryLens: right after the Metrics step, the delivery
// tour lights the Repositories fold on Home, which says whose CI runs Pacto.
func TestTourMetricsOpensRepositoryLens(t *testing.T) {
	steps := tourSteps(t, "DELIVERY_TOUR")
	for i, s := range steps[:len(steps)-1] {
		if s.hash != "#/metrics" {
			continue
		}
		next := steps[i+1]
		if next.hash != "#/" || !strings.Contains(next.target, `data-tour="repositories"`) {
			t.Fatalf("the step after Metrics opens %q and lights %s, want the Repositories fold", next.hash, next.target)
		}
		return
	}
	t.Fatal("no Metrics step in DELIVERY_TOUR")
}
