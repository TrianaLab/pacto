package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestRedactedChange: a wrap start's sensitive values are redacted and the
// change it came from keeps them; a change with no wrap start is itself.
func TestRedactedChange(t *testing.T) {
	plain := block.Change{Kind: block.KindService, Name: "orders"}
	if got := redactedChange(plain); got.Name != "orders" || got.Start != nil {
		t.Fatalf("%+v", got)
	}
	w := &block.WrapSource{Kind: "helm", Name: "pg", Values: map[string]any{"auth": map[string]any{"password": "hunter2"}},
		Choices: []block.WrapChoice{{Path: "auth.password", Tier: "tunable", Sensitive: true}}}
	got := redactedChange(block.Change{Kind: block.KindOffering, Start: &block.Start{Wrap: w}})
	data, _ := json.Marshal(got.Start.Wrap.Values)
	if strings.Contains(string(data), "hunter2") || w.Values["auth"].(map[string]any)["password"] != "hunter2" {
		t.Fatalf("redacted %s, source %v", data, w.Values)
	}
}
