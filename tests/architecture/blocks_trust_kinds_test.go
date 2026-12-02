package architecture

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestChartPublisherKindsAreBlockKinds: the kinds the chart's
// blocks.publishers accept are exactly the kinds of block.Kinds(), so a
// value the chart admits is one the operator's trust reader admits.
func TestChartPublisherKindsAreBlockKinds(t *testing.T) {
	var schema struct {
		Properties struct {
			Blocks struct {
				Properties struct {
					Publishers struct {
						Items struct {
							Properties struct {
								Kinds struct {
									MaxItems int `json:"maxItems"`
									Items    struct {
										Enum []block.Kind `json:"enum"`
									} `json:"items"`
								} `json:"kinds"`
							} `json:"properties"`
						} `json:"items"`
					} `json:"publishers"`
				} `json:"properties"`
			} `json:"blocks"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, "integrations/kubernetes/charts/pacto-operator/values.schema.json")), &schema); err != nil {
		t.Fatal(err)
	}
	kinds := schema.Properties.Blocks.Properties.Publishers.Items.Properties.Kinds
	var want []block.Kind
	for _, s := range block.Kinds() {
		want = append(want, s.Kind)
	}
	if !slices.Equal(kinds.Items.Enum, want) || kinds.MaxItems != len(want) {
		t.Fatalf("blocks.publishers[].kinds: enum %v (maxItems %d), want block.Kinds() %v", kinds.Items.Enum, kinds.MaxItems, want)
	}
}
