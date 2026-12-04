package main

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"gopkg.in/yaml.v3"
)

// TestDemoSettingsHistory: the tab lists three settings declarations newest
// first, each a document the settings schema accepts, and the kind's input
// schema resolves from the bare kind the Settings page asks for.
func TestDemoSettingsHistory(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	page, err := k.List(context.Background(), block.ListQuery{Kind: block.KindSettings})
	if err != nil || len(page.Blocks) != 3 || page.Blocks[0].Ref.Version != "settings-3" || page.Blocks[2].Ref.Version != "settings-1" {
		t.Fatalf("history = %+v, %v", page.Blocks, err)
	}
	for _, b := range page.Blocks {
		var v map[string]any
		if err := yaml.Unmarshal(b.Files["settings.yaml"], &v); err != nil {
			t.Fatal(err)
		}
		if r := block.CheckDocument(context.Background(), block.DocumentOf(block.KindSettings), v); len(r) > 0 {
			t.Errorf("%s refused: %+v", b.Ref.Version, r)
		}
	}
	if _, _, err := k.Get(context.Background(), block.ParseRef("settings")); err != nil {
		t.Errorf("settings kind document: %v", err)
	}
}
