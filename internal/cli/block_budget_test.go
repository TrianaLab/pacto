package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// budgetOverText is the estimate of the conformance row "over budget", the
// words internal/mcp TestBudgetEstimateTextOverMCP and pkg/dashboard
// TestBudgetRowsOnTheCheck pin for pacto_block_plan and POST /api/block/check.
const budgetOverText = "8 USD a month, ceiling 0; unknown: none"

// budgetOverRegistry resolves every ref to the offering of the "over
// budget" row: the pg schema and the fixture's producers file.
type budgetOverRegistry struct {
	parityRegistry
	b block.Block
}

func (r budgetOverRegistry) Resolve(context.Context, block.Ref) (block.Block, error) { return r.b, nil }

// budgetOverFixture is the offering and the installation facts of the
// conformance row "over budget".
func budgetOverFixture(t *testing.T) (block.Block, block.Facts) {
	t.Helper()
	dir := "../../pkg/block/testdata/conformance"
	read := func(p string) []byte {
		raw, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var doc struct {
		Budget block.Budget
		Claims []block.Claim
	}
	if err := contract.DecodeYAML(read("budget-over/budget.yaml"), &doc); err != nil {
		t.Fatal(err)
	}
	pg := parityBlock
	pg.Params = nil // parityBlock's map is shared: decode into a fresh one
	if err := json.Unmarshal(read("pg/schema.json"), &pg.Params); err != nil {
		t.Fatal(err)
	}
	pg.Name, pg.Files = "postgresql", map[string][]byte{block.ProducersFile: read("budget-over/producers.yaml")}
	facts := block.Facts{Read: true, Trust: &block.Trust{Budget: doc.Budget}, Claims: doc.Claims}
	return pg, facts
}

// TestBudgetEstimateOnPactoBlockPlan: pacto block plan holds the "over
// budget" row for the person as a BudgetExceeded note carrying the
// estimate, in text and under -o json (with the estimate itself), while a
// stdio pacto_block_plan refuses the agent with the same estimate text.
func TestBudgetEstimateOnPactoBlockPlan(t *testing.T) {
	pg, facts := budgetOverFixture(t)
	s := newBlockSurfacesOver(t, block.Options{Registry: budgetOverRegistry{b: pg}, Facts: func(context.Context) block.Facts { return facts }})
	args := []string{"block", "plan", "service/orders", "--registry", "reg.io/acme", "--block", parityRef, "--values-json", `{"region": "eu", "class": "small"}`}

	out, stderr, err := runRoot(t, s.d, nil, append(args, "-o", "json")...)
	var plan struct {
		Notes    []block.Note      `json:"notes"`
		Refusals []refusal.Refusal `json:"refusals"`
		Estimate *block.Estimate   `json:"estimate"`
	}
	if jerr := json.Unmarshal([]byte(out), &plan); jerr != nil {
		t.Fatalf("%v %v\n%s%s", err, jerr, out, stderr)
	}
	if len(plan.Refusals) != 0 || len(plan.Notes) != 1 || plan.Notes[0].Code != refusal.BudgetExceeded || !strings.Contains(plan.Notes[0].Message, budgetOverText) {
		t.Fatalf("-o json: %s", out)
	}
	if e := plan.Estimate; e == nil || e.Monthly != 8 || e.Currency != "USD" || len(e.Unknown) != 0 {
		t.Fatalf("estimate: %s", out)
	}

	if text, stderr, _ := runRoot(t, s.d, nil, args...); !strings.Contains(text, "budget: "+budgetOverText) {
		t.Fatalf("text:\n%s%s", text, stderr)
	}

	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: map[string]any{
		"kind": "service", "name": "orders", "registry": "reg.io/acme", "block": parityRef, "values": map[string]any{"region": "eu", "class": "small"}}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var agent struct {
		Refusals []refusal.Refusal `json:"refusals"`
	}
	_ = json.Unmarshal(b, &agent)
	if len(agent.Refusals) != 1 || agent.Refusals[0].Code != refusal.BudgetExceeded || !strings.Contains(agent.Refusals[0].Message, budgetOverText) {
		t.Fatalf("pacto_block_plan: %s", b)
	}
}
