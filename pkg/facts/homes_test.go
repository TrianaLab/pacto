package facts_test

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// homesPath is every key's home, as the dashboard's registry and its detector read it.
const homesPath = "../dashboard/frontend/src/app/data/testdata/facts-homes.json"

// homeRoute is the route families a home may name: the dashboard's hash routes.
var homeRoute = regexp.MustCompile(`^#/(?:$|[a-z-]+(?:/(?:[a-z-]+|:[a-z]+))*(?:/\*)?$)`)

// TestEveryKeyHasAHome: one figure, one place. Every key pkg/facts answers names the one screen it is counted on.
func TestEveryKeyHasAHome(t *testing.T) {
	for _, k := range facts.Keys() {
		h, ok := facts.Home(k)
		if !ok || !homeRoute.MatchString(h) {
			t.Errorf("fact %q has no home route (got %q): add it to homeOf in pkg/facts/homes.go", k, h)
		}
	}
	for _, k := range []string{"nosuch", "nosuch.part"} {
		if h, ok := facts.Home(k); ok {
			t.Errorf("Home(%q) = %q, want none", k, h)
		}
	}
	if h, _ := facts.Home("service.callers"); h != "#/services/:service" {
		t.Errorf("a key falls to its prefix's home: got %q", h)
	}
}

// TestHomesGolden keeps homesPath every key's home: PACTO_UPDATE_FACTS=1 writes it.
func TestHomesGolden(t *testing.T) {
	got, err := json.MarshalIndent(homes(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("PACTO_UPDATE_FACTS") == "1" {
		if err := os.WriteFile(homesPath, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(homesPath); err != nil || !bytes.Equal(want, got) {
		t.Fatalf("%s is not every key's home (%v): run PACTO_UPDATE_FACTS=1 go test ./pkg/facts -run TestHomesGolden", homesPath, err)
	}
}

// homes is every key's home, keyed by key, as the dashboard's registry reads it.
func homes() map[string]string {
	out := map[string]string{}
	for _, k := range facts.Keys() {
		out[k], _ = facts.Home(k) // TestEveryKeyHasAHome holds every key to one
	}
	return out
}

// TestScopeHomesGolden keeps scopeHomesPath the homes of one object's populations: PACTO_UPDATE_FACTS=1 writes it.
func TestScopeHomesGolden(t *testing.T) {
	got, err := json.MarshalIndent(facts.ScopeHomes(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	p := strings.Replace(homesPath, "facts-homes.json", "facts-scope-homes.json", 1)
	if os.Getenv("PACTO_UPDATE_FACTS") == "1" {
		if err := os.WriteFile(p, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(p); err != nil || !bytes.Equal(want, got) {
		t.Fatalf("%s is not facts.ScopeHomes (%v): run PACTO_UPDATE_FACTS=1 go test ./pkg/facts -run TestScopeHomesGolden", p, err)
	}
}
