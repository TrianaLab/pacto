package cli

import (
	"encoding/json"
	"testing"
)

// TestJSONExitCarriesRefusal: a declare refused for its registry answers
// one JSON document whose exit carries the refusal: code, path, message and
// the next command.
func TestJSONExitCarriesRefusal(t *testing.T) {
	noKube(t)
	out, _, err := runRoot(t, defaultDeps(), nil, "block", "plan", "service", "--start", "workload:invoices", "--dir", t.TempDir(), "--output-format", "json")
	if err == nil {
		t.Fatal("a declare with no registry ran")
	}
	var doc struct {
		Exit struct {
			Code    int `json:"code"`
			Refusal struct {
				Code, Path, Message, CLI string
			} `json:"refusal"`
		} `json:"exit"`
	}
	if jerr := json.Unmarshal([]byte(out), &doc); jerr != nil {
		t.Fatalf("%v: %s", jerr, out)
	}
	r := doc.Exit.Refusal
	if doc.Exit.Code != 1 || r.Code != "NoRegistry" || r.Path != "--registry" || r.Message == "" || r.CLI == "" {
		t.Fatalf("%s", out)
	}
}
