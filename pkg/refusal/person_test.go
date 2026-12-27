package refusal

import (
	"strings"
	"testing"
)

// TestPersonsAreCatalogCodes: every code a person reads in words of its own
// is a catalog refusal, served in catalog order with its cause and step, and
// pacto://refusals (MCP) carries the same words (R15-fields).
func TestPersonsAreCatalogCodes(t *testing.T) {
	ps := Persons()
	if len(ps) != len(persons) {
		t.Fatalf("served %d of %d", len(ps), len(persons))
	}
	codes := MeaningsDocument()["codes"].([]map[string]any)
	for _, p := range ps {
		e, ok := Lookup(p.Code)
		if !ok || e.Family == FamilyInfo || p.Cause == "" || p.Step == "" || strings.Contains(p.Cause+p.Step, "pacto ") {
			t.Errorf("%+v", p)
		}
		for _, c := range codes {
			if c["code"] == p.Code && (c["cause"] != p.Cause || c["step"] != p.Step) {
				t.Errorf("MCP words of %s: %v", p.Code, c)
			}
		}
	}
	if _, ok := PersonOf(ArgumentInvalid); ok {
		t.Error("a code with no words of its own reads its message")
	}
}
