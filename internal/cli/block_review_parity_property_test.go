package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestReviewEqualsPlanNotes (#706 B2): for generated plan notes, drawn from
// every catalog code plus one the catalog lacks, the warnings `pacto block
// plan` prints are exactly the notes the dashboard serves with warning set,
// by (code, path): the CLI and the dashboard read the one served flag.
func TestReviewEqualsPlanNotes(t *testing.T) {
	codes := []refusal.Code{"NotInTheCatalog"}
	for _, e := range refusal.Catalog() {
		codes = append(codes, e.Code)
	}
	r := rand.New(rand.NewPCG(706, 2))
	for range 200 {
		var notes []block.Note
		for i := range r.IntN(8) {
			notes = append(notes, block.Readable(block.Note{Code: codes[r.IntN(len(codes))], Path: fmt.Sprintf("configurations.b%d", i), Message: "m"}))
		}
		// the dashboard's answer: the notes as POST /api/block/plan serializes them
		raw, err := json.Marshal(notes)
		if err != nil {
			t.Fatal(err)
		}
		var served []struct {
			Code    string `json:"code"`
			Path    string `json:"path"`
			Warning bool   `json:"warning"`
		}
		if err := json.Unmarshal(raw, &served); err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, s := range served {
			if s.Warning {
				want = append(want, s.Code+" at "+s.Path)
			}
		}
		var out bytes.Buffer
		printNotes(&out, notes)
		var got []string
		for l := range strings.Lines(out.String()) {
			if rest, ok := strings.CutPrefix(l, "warning "); ok {
				line, _, _ := strings.Cut(rest, ":")
				got = append(got, line)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("CLI warnings %v, served warnings %v", got, want)
		}
	}
}
