package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// The form column of the cross-layer conformance table, as the dashboard's
// parameter form (SchemaForm.svelte) meets it: each row's schema, the
// values it enters and what POST /api/block/check answers them. The Vitest
// TestConformanceForm (src/app/kit/SchemaForm.svelte.test.ts) replays every
// row through the form against these answers.
const (
	conformanceDir      = "../block/testdata"
	conformanceFormFile = "frontend/src/app/kit/conformance-form.fixtures.json"
	conformanceFormRef  = "oci://reg.example/offerings/postgresql:16.1.0@sha256:pg"
)

// formFacts are the installation facts of the rows the kernel judges from
// them, not from values.
var formFacts = map[string]block.Facts{
	"offering not accepted":       {Consumable: []string{"redis"}, Read: true},
	"offering acceptance unknown": {Consumable: []string{"redis"}},
}

// formElsewhere are the rows whose form code no check answers, with where
// it is answered instead.
var formElsewhere = map[string]string{
	"unknown environment": "the plan on Review the request (internal/app TestEnvironmentNotDeclared): the check reads no environment list",
	// a form opened empty raises no error until the person types (SchemaForm's missing); the plan and pacto validate refuse
	// values {} (internal/app TestEmptyValuesJudgedAsBlockCheckJudgesThem, unified audit R9-15)
	"required parameter missing from empty values": "the plan of the edit (internal/app TestEmptyValuesJudgedAsBlockCheckJudgesThem): a form opened empty shows no error before the person types",
	// the producer form plans through the kernel and shows the refusal it answers (Producers.test.ts, #600 M15r)
	"producer package not digest pinned":           producerForm,
	"producer change on a production member":       producerForm,
	"producer not installed on a member":           producerForm,
	"producer publisher not trusted":               producerForm,
	"golden path upgrade conflict":                 goldenPathForm,
	"sensitive template file":                      goldenPathForm,
	"unbound parameter":                            offeringForm,
	"parameter wider than its field":               offeringForm,
	"privileged field tunable":                     offeringForm,
	"privileged field exposed":                     offeringForm,
	"producer resource not allowed":                offeringForm,
	"offering without producer for an environment": offeringForm,
	"offering binding needs a person":              offeringForm,
	"extension owner mismatch":                     offeringForm,
	"extension not portable":                       "the offering's portability lines name the code on each consumer that sets an extension (src/app/views/offerings/Impl.test.ts)",
	"applier overlap":                              "the Connect flow's plan of the source block (src/app/views/ops/ViewConnect.test.ts): a source has no parameter form the check reads",
	"template variable out of range":               "the server's create plan (internal/app create_service.go): Build a service starts from a golden path with no template variables form, so no form code answers it",
	"restore over a non-empty namespace":           restoreForm,
	"restore into another namespace":               restoreForm,
	"placement in a system namespace":              "the platform map's Review and publish, which plans the environment create flow's placement (src/app/views/arrives/BuildEnvironments.test.ts)",
	"over budget":                                  budgetForm,
	"leaves the free allowance":                    budgetForm,
	"producer declares no cost":                    budgetForm,
}

// budgetForm is where the budget rows' form code is answered until the
// form replays them (release C.1 phase U2).
const budgetForm = "POST /api/block/check holds it for the person as a note with the estimate (TestBudgetRowsOnTheCheck); the form's replay of the budget rows lands with U2"

// restoreForm is where the restore rows' form code is answered.
const restoreForm = "the Restore dialog's delivery plan on the service's Operations (src/app/views/entity/OpsGroup.test.ts): a restore has no parameter form the check reads"

// offeringForm is where the offering author's rows' form code is answered.
const offeringForm = "the offering's binding edit plan (src/app/views/offerings/Impl.test.ts): the check reads a consumer's values, not the offering's own schema and producers"

// goldenPathForm is where the golden-path rows' form code is answered.
const goldenPathForm = "the golden path page's plan (src/app/views/offerings/Bundled.test.ts): a golden path has no parameter form the check reads"

// producerForm is where the producer rows' form code is answered.
const producerForm = "the producer form's plan on Data sources > Producers (src/app/views/ops/Producers.test.ts): a producer has no parameter form the check reads"

// formAbsent are the n/a rows the form keeps the mistake out of, with the
// field whose control it disables in an environment's form.
var formAbsent = map[string]string{
	"contract field per environment": "engine",
}

type formRow struct {
	Name         string                    `json:"name"`
	Form         string                    `json:"form"`
	Field        string                    `json:"field,omitempty"`
	Schema       json.RawMessage           `json:"schema"`
	Values       map[string]any            `json:"values"`
	Environments map[string]map[string]any `json:"environments,omitempty"`
	Refusals     []refusal.Refusal         `json:"refusals"`
}

// TestConformanceForm: the fixture the form's Vitest replays is what POST
// /api/block/check answers for every row with a form code (or a disabled
// control), and every row with a form code is in it or names where it is
// answered. PACTO_UPDATE_CONFORMANCE_FORM=1 rewrites it.
func TestConformanceForm(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct{ Name, Fixture, Form string }
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	rows := []formRow{}
	for _, r := range doc.Rows {
		_, code := refusal.Parse(r.Form)
		if formElsewhere[r.Name] != "" || !code && formAbsent[r.Name] == "" {
			continue
		}
		row := formCheck(t, r.Name, r.Fixture, r.Form)
		if code && (len(row.Refusals) == 0 || slices.ContainsFunc(row.Refusals, func(x refusal.Refusal) bool { return string(x.Code) != r.Form })) {
			t.Errorf("%s: the check answered %+v, the table's form column says %s", r.Name, row.Refusals, r.Form)
		}
		rows = append(rows, row)
	}
	b, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("PACTO_UPDATE_CONFORMANCE_FORM") == "1" {
		if err := os.WriteFile(conformanceFormFile, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(conformanceFormFile); err != nil || string(want) != string(b) {
		t.Fatalf("%s is stale; run PACTO_UPDATE_CONFORMANCE_FORM=1 go test ./pkg/dashboard -run TestConformanceForm (%v)", conformanceFormFile, err)
	}
}

// formCheck is the row as POST /api/block/check answers its values.
func formCheck(t *testing.T, name, fixture, form string) formRow {
	t.Helper()
	schema := formSchema(t, fixture)
	values, envs := formArgs(t, fixture)
	var params schemax.Doc
	if err := json.Unmarshal(schema, &params); err != nil {
		t.Fatal(err)
	}
	pg := block.Block{Ref: block.ParseRef(conformanceFormRef), Kind: block.KindOffering, Name: "postgresql", Params: params}
	// an import overlay the fixture carries narrows the publisher's schema in the registry's block, as an import loads it
	if raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", fixture, "overlay.json")); fixture != "" && err == nil {
		if err := json.Unmarshal(raw, &pg.Overlay); err != nil {
			t.Fatal(err)
		}
	}
	facts := formFacts[name]
	k := block.NewKernel(block.Options{Registry: &testBlocks{blocks: []block.Block{pg}}, Facts: func(context.Context) block.Facts { return facts }})
	var got BlockCheck
	postJSON(t, mapServer(t, Options{Blocks: k})+"/api/block/check", BlockCheckInput{Ref: conformanceFormRef, Values: values, Environments: envs}, http.StatusOK, &got)
	return formRow{Name: name, Form: form, Field: formAbsent[name], Schema: schema, Values: values, Environments: envs, Refusals: got.Refusals}
}

// formSchema is the offering's parameter schema the fixture is consumed
// against: its own when it carries one, else the pg fixture's.
func formSchema(t *testing.T, fixture string) json.RawMessage {
	t.Helper()
	path := filepath.Join(conformanceDir, "conformance", fixture, "schema.json")
	if _, err := os.Stat(path); fixture == "" || err != nil {
		path = filepath.Join(conformanceDir, "conformance/pg/schema.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v any // compact, so the fixture does not carry the file's layout
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(v)
	return out
}

// formArgs are the values a fixture sets: inline, and per environment from
// its production file.
func formArgs(t *testing.T, fixture string) (map[string]any, map[string]map[string]any) {
	t.Helper()
	if fixture == "" {
		return map[string]any{"region": "eu"}, nil
	}
	dir := filepath.Join(conformanceDir, "conformance", fixture)
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Configurations []struct {
			Values map[string]any `yaml:"values"`
		} `yaml:"configurations"`
	}
	if err := contract.DecodeYAML(raw, &c); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "environments/production.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return c.Configurations[0].Values, nil
	}
	var env struct {
		Database map[string]any `yaml:"database"`
	}
	if err == nil {
		err = contract.DecodeYAML(raw, &env)
	}
	if err != nil {
		t.Fatal(err)
	}
	return c.Configurations[0].Values, map[string]map[string]any{"production": env.Database}
}

// TestBudgetRowsOnTheCheck: for each budget row POST /api/block/check, which
// a person drives, holds the row's form code for that person as a note
// carrying the estimate, and refuses nothing (mode warn).
func TestBudgetRowsOnTheCheck(t *testing.T) {
	want := map[string]string{
		"budget-over":      "8 USD a month, ceiling 0; unknown: none",
		"budget-allowance": "upstash commands: 600000 of 500000 a month",
		"budget-no-cost":   "0 USD a month, ceiling 0; unknown: postgresql/small: the adapter declares no cost; an unknown cost counts as over the ceiling",
	}
	codes := map[string]refusal.Code{"budget-over": refusal.BudgetExceeded, "budget-allowance": refusal.AllowanceExceeded, "budget-no-cost": refusal.BudgetExceeded}
	for fixture, text := range want {
		dir := filepath.Join(conformanceDir, "conformance", fixture)
		var doc struct {
			Budget block.Budget
			Claims []block.Claim
		}
		raw, err := os.ReadFile(filepath.Join(dir, "budget.yaml"))
		if err == nil {
			err = contract.DecodeYAML(raw, &doc)
		}
		producers, perr := os.ReadFile(filepath.Join(dir, "producers.yaml"))
		if err != nil || perr != nil {
			t.Fatal(err, perr)
		}
		pg := block.Block{Ref: block.ParseRef(conformanceFormRef), Kind: block.KindOffering, Name: "postgresql", Files: map[string][]byte{block.ProducersFile: producers}}
		if err := json.Unmarshal(formSchema(t, fixture), &pg.Params); err != nil {
			t.Fatal(err)
		}
		facts := block.Facts{Read: true, Trust: &block.Trust{Budget: doc.Budget}, Claims: doc.Claims}
		k := block.NewKernel(block.Options{Registry: &testBlocks{blocks: []block.Block{pg}}, Facts: func(context.Context) block.Facts { return facts }})
		values, envs := formArgs(t, fixture)
		var got BlockCheck
		postJSON(t, mapServer(t, Options{Blocks: k})+"/api/block/check", BlockCheckInput{Ref: conformanceFormRef, Values: values, Environments: envs}, http.StatusOK, &got)
		if len(got.Refusals) != 0 || len(got.Notes) != 1 || got.Notes[0].Code != codes[fixture] || !strings.Contains(got.Notes[0].Message, text) {
			t.Errorf("%s: refusals %+v, notes %+v", fixture, got.Refusals, got.Notes)
		}
	}
}
