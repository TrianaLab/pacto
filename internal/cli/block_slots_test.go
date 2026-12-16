package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPrintSlotsNamesPartsAndTheFillingCall: a service plan prints its
// parts by head and each empty slot with the call that fills it.
func TestPrintSlotsNamesPartsAndTheFillingCall(t *testing.T) {
	var w bytes.Buffer
	printSlots(&w, block.Plan{Parts: map[string][]string{"lgtm": {"backups", "grafana-db"}}, Slots: []block.EmptySlot{
		{Configuration: "lgtm", Path: "storage", Needs: "bucket", Next: &refusal.Next{AddConfigurationRefs: "bucket=oci://r/bucket@sha256:b", Set: "lgtm.storage=bucket"}},
		{Configuration: "lgtm", Path: "database", Needs: "postgresql", Next: &refusal.Next{Set: "lgtm.database=db"}},
		{Configuration: "lgtm", Path: "x", Needs: "y"},
	}})
	want := "parts of lgtm: backups, grafana-db\n" +
		"empty slot: lgtm.storage needs a bucket; add bucket=oci://r/bucket@sha256:b; set lgtm.storage=bucket\n" +
		"empty slot: lgtm.database needs a postgresql; set lgtm.database=db\n" +
		"empty slot: lgtm.x needs a y\n"
	if w.String() != want {
		t.Fatalf("%q", w.String())
	}
}

// TestPrintBlockNeedsAndServes: pacto block get prints each need and what
// the interface serves.
func TestPrintBlockNeedsAndServes(t *testing.T) {
	var w bytes.Buffer
	printBlock(&w, blockView{Kind: block.KindOffering, Name: "lgtm", Needs: []block.Need{{Path: "storage", Offering: "bucket", Required: true}},
		Serves: []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317}, {Name: "raw", Port: 9000}}})
	for _, want := range []string{"needs bucket at storage\n", "serves otlp (grpc 4317)\n", "serves raw (tcp 9000)\n"} {
		if !strings.Contains(w.String(), want) {
			t.Errorf("no %q in %q", want, w.String())
		}
	}
}
