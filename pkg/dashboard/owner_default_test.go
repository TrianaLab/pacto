package dashboard

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestOneServedOwnerDefault: the team a person's new object is owned by
// until they pick another is one served fact with one rule (MeAnswer.Owner,
// ownerDefault). A person record is a schema that serves a person's teams;
// one that also serves an owner is an owner default, and a second one would
// let two forms start on two teams.
func TestOneServedOwnerDefault(t *testing.T) {
	b, err := os.ReadFile(openAPIFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	var defaults []string
	for name, s := range doc.Components.Schemas {
		if _, teams := s.Properties["teams"]; teams {
			if _, owner := s.Properties["owner"]; owner {
				defaults = append(defaults, name)
			}
		}
	}
	slices.Sort(defaults)
	if !slices.Equal(defaults, []string{"MeAnswer"}) {
		t.Fatalf("the owner default is served by %v; serve it once, as MeAnswer.owner", defaults)
	}
}
