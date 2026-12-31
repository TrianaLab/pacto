package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// conformanceDir holds the cross-layer conformance table and its fixtures.
const conformanceDir = "../../pkg/block/testdata"

// TestConformanceCheck: pacto check answers each row the check layer sees
// with the row's code, and only that parameter code (a warning row: no
// refusal and the row's code among the warnings); a value set inline
// and per environment gets the same code at both. A pending row names the
// story whose emitter it waits for.
func TestConformanceCheck(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct{ Name, Fixture, Check string }
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	svc := conformanceService()
	for _, row := range doc.Rows {
		if row.Check == "n/a" || strings.HasPrefix(row.Check, "pending: ") {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			res, err := svc.Validate(t.Context(), ValidateOptions{Path: filepath.Join(conformanceDir, "conformance", row.Fixture), Profile: block.ProfilePlatform})
			if err != nil {
				t.Fatal(err)
			}
			var codes []string
			for _, e := range res.Errors {
				if _, ok := refusal.Parse(e.Code); ok || strings.HasPrefix(e.Code, "CONFIG_VALUES") || strings.HasPrefix(e.Code, "ENVIRONMENT_VALUES") {
					codes = append(codes, e.Code)
				}
			}
			if len(codes) == 0 && slices.ContainsFunc(res.Warnings, func(w contract.ValidationWarning) bool { return w.Code == row.Check }) {
				return // a warning row: check refuses nothing and warns with the row's code
			}
			if len(codes) == 0 || slices.ContainsFunc(codes, func(c string) bool { return c != row.Check }) {
				t.Fatalf("pacto check answered %v, the table says %s: %+v", codes, row.Check, res.Errors)
			}
		})
	}
}

// conformanceService validates against a registry whose every reference
// pulls the conformance offering pg.
func conformanceService() *Service {
	return NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) {
		return loadLocalBundle(filepath.Join(conformanceDir, "conformance", "pg"))
	}}, nil)
}

// TestUnpinnedRefExitCodes: pacto check --profile platform refuses the
// fixture's tag-only offering reference with OfferingRefNotPinned and
// Next: pacto lock; with no profile it passes with the warning, which
// says the profile was not read; under another profile it warns alone.
func TestUnpinnedRefExitCodes(t *testing.T) {
	path := filepath.Join(conformanceDir, "conformance", "unpinned")
	platform, err := conformanceService().Validate(t.Context(), ValidateOptions{Path: path, Profile: block.ProfilePlatform})
	if err != nil || platform.Valid || len(platform.Errors) != 1 || platform.Errors[0].Code != string(refusal.OfferingRefNotPinned) ||
		!strings.HasSuffix(platform.Errors[0].Message, "every reference of a service folder at once: pacto lock") || !strings.Contains(platform.Next, "pacto validate --profile platform") {
		t.Fatalf("%+v %v", platform, err)
	}
	for profile, unread := range map[string]bool{"": true, "hardened": false} {
		res, err := conformanceService().Validate(t.Context(), ValidateOptions{Path: path, Profile: profile})
		if err != nil || !res.Valid {
			t.Fatalf("%q: %+v %v", profile, res, err)
		}
		i := slices.IndexFunc(res.Warnings, func(w contract.ValidationWarning) bool { return w.Code == string(refusal.OfferingRefNotPinned) })
		if i < 0 || strings.Contains(res.Warnings[i].Message, "profile not read") != unread || !strings.HasSuffix(res.Warnings[i].Message, "every reference of a service folder at once: pacto lock") {
			t.Fatalf("%q: %+v", profile, res.Warnings)
		}
	}
}

// TestCheckOutOfRangeInlineAndPerEnvironment: the out-of-range fixture's
// inline value and its production value are refused with the same code
// through block.Check, each at its field and naming the bound and the
// closest value the offering accepts.
func TestCheckOutOfRangeInlineAndPerEnvironment(t *testing.T) {
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(conformanceDir, "conformance", "out-of-range")})
	if err != nil {
		t.Fatal(err)
	}
	var at []string
	for _, e := range res.Errors {
		if e.Code == string(refusal.ParameterOutOfRange) && strings.Contains(e.Message, "of offering postgresql 16.1.0: storageGi is outside") && strings.Contains(e.Message, "<= 500; closest accepted value: 500") {
			at = append(at, e.Path+"@"+filepath.Base(e.File))
		}
	}
	if !slices.Equal(at, []string{"configurations[database].values.storageGi@.", "environments[production].database.storageGi@production.yaml"}) {
		t.Fatalf("got %v from %+v", at, res.Errors)
	}
}

// TestServiceConfigKeepsGenericCodes: a configuration whose ref reaches a
// service's own schema, no offering, keeps the generic codes inline and
// per environment; block.Check judges offerings only.
func TestServiceConfigKeepsGenericCodes(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("shared/pacto.yaml", "pactoVersion: \"2.5\"\nservice: {name: shared, version: 1.0.0, owner: {team: t}}\nconfigurations:\n  - {name: default, schema: schema.json, required: false}\n")
	write("shared/schema.json", `{"type":"object","additionalProperties":false,"properties":{"storageGi":{"type":"integer","maximum":500}}}`)
	write("orders/pacto.yaml", "pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: database, ref: ../shared, required: false, values: {storageGi: 900}}\nenvironments:\n  - {name: production, file: environments/production.yaml}\n")
	write("orders/environments/production.yaml", "database: {storageGi: 900}\n")
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(dir, "orders")})
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, e := range res.Errors {
		codes = append(codes, e.Code)
	}
	if !slices.Equal(codes, []string{"CONFIG_VALUES_VALIDATION_FAILED", "ENVIRONMENT_VALUES_INVALID"}) {
		t.Fatalf("got %+v", res.Errors)
	}
}

// TestCheckRequiredOfferingInEveryEnvironment: a required offering
// configuration holds in every environment, on its defaults where one sets
// nothing (ParameterRequired there); an environment that replaces its values
// whole is TierNotTunable; an optional one nothing sets is not judged.
func TestCheckRequiredOfferingInEveryEnvironment(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"pacto.yaml", "schema.json"} {
		data, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", "pg", f))
		if err != nil {
			t.Fatal(err)
		}
		write("pg/"+f, string(data))
	}
	write("orders/pacto.yaml", "pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n"+
		"  - {name: database, ref: ../pg, required: true}\n  - {name: cache, ref: ../pg, required: false}\n"+
		"environments:\n  - {name: staging, file: environments/staging.yaml}\n  - {name: production, file: environments/production.yaml}\n")
	write("orders/environments/staging.yaml", "{}\n")
	write("orders/environments/production.yaml", "database: 5\n")
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(dir, "orders")})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range res.Errors {
		got = append(got, e.Code+" "+e.Path)
	}
	if !slices.Equal(got, []string{"TierNotTunable environments[production].database", "ParameterRequired environments[staging].database.region"}) {
		t.Fatalf("got %+v", res.Errors)
	}
}

// TestCheckOpenOfferingRefusesEveryValue: an offering whose parameter
// schema is open refuses the values set on it with one OfferingSchemaOpen,
// at the configuration's values, naming no field.
func TestCheckOpenOfferingRefusesEveryValue(t *testing.T) {
	dir := t.TempDir()
	for rel, body := range map[string]string{
		"pg/pacto.yaml":     "pactoVersion: \"2.5\"\nservice: {name: postgresql, version: 16.1.0, offering: postgresql, owner: {team: t}}\nconfigurations:\n  - {name: default, schema: schema.json, required: false}\n",
		"pg/schema.json":    `{"type":"object","properties":{"storageGi":{"type":"integer"}}}`,
		"orders/pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: database, ref: ../pg, required: false, values: {storageGi: 9}}\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(dir, "orders")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 1 || res.Errors[0].Code != string(refusal.OfferingSchemaOpen) || res.Errors[0].Path != "configurations[database].values" ||
		!strings.HasPrefix(res.Errors[0].Message, "configuration database of offering postgresql 16.1.0: The offering's configuration schema is open at schema") {
		t.Fatalf("got %+v", res.Errors)
	}
}

// TestAllowedListUncheckedIsNotAnError: pacto check reads no installation
// list, so a host closed against one is a note, inline and per
// environment: a warning naming the next step, and the contract validates.
func TestAllowedListUncheckedIsNotAnError(t *testing.T) {
	files := map[string]string{
		"orders/pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: database, ref: ../pg, required: false, values: {region: eu, host: invoices.example.com}}\n" +
			"environments:\n  - {name: production, file: environments/production.yaml}\n",
		"orders/environments/production.yaml": "database: {region: us}\n",
	}
	for _, f := range []string{"pacto.yaml", "schema.json"} {
		data, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", "pg", f))
		if err != nil {
			t.Fatal(err)
		}
		files["pg/"+f] = string(data)
	}
	orders := writeTree(t, "orders", files)
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: orders})
	if err != nil {
		t.Fatal(err)
	}
	var notes []string
	for _, w := range res.Warnings {
		if w.Code == string(refusal.AllowedListUnchecked) {
			notes = append(notes, w.Path+" "+w.Message)
		}
	}
	if !res.Valid || len(notes) != 1 || !strings.HasPrefix(notes[0], "configurations[database].values.host configuration database: host: unchecked here") ||
		!strings.Contains(notes[0], ". Next: nothing to do before publishing") {
		t.Fatalf("valid=%v notes=%v errors=%+v", res.Valid, notes, res.Errors)
	}
	if err := os.WriteFile(filepath.Join(orders, "environments/production.yaml"), []byte("database: {host: a.apps.acme.io}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err = NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: orders}); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Warnings, func(w contract.ValidationWarning) bool {
		return w.Code == string(refusal.AllowedListUnchecked) && w.Path == "environments[production].database.host" &&
			strings.HasPrefix(w.Message, "environment production: configuration database: host: unchecked here")
	}) {
		t.Fatalf("no environment note: %+v", res.Warnings)
	}
}

// TestCheckRefusesOpenOffering: pacto check on a contract that declares
// service.offering refuses its own open parameter schema with
// OfferingSchemaOpen, the code acceptance and the plan give, naming the
// open paths and the next step.
func TestCheckRefusesOpenOffering(t *testing.T) {
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(conformanceDir, "conformance", "open-offering")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || len(res.Errors) != 1 || res.Errors[0].Code != string(refusal.OfferingSchemaOpen) || res.Errors[0].Path != "configurations[0].schema" ||
		res.Errors[0].Message != "the parameter schema schema.json is open at schema. Next: close the offering's parameter schema (additionalProperties: false) and publish it again" {
		t.Fatalf("valid=%v errors=%+v", res.Valid, res.Errors)
	}
	// The same schema on a service that offers nothing is its own business.
	dir := writeTree(t, "svc", map[string]string{
		"svc/pacto.yaml":  "pactoVersion: \"2.5\"\nservice: {name: svc, version: 1.0.0, owner: {team: t}}\nconfigurations:\n  - {name: default, schema: schema.json, required: false}\n",
		"svc/schema.json": `{"type":"object","properties":{"sizeGi":{"type":"integer","default":900,"maximum":64}}}`,
	})
	if res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: dir}); err != nil || !res.Valid {
		t.Fatalf("err=%v errors=%+v", err, res.Errors)
	}
}

// TestCheckRefusesInlineSensitive: a literal for a writeOnly parameter, or
// one whose name reads sensitive, is ParameterSensitive inline and per
// environment, and no message echoes it.
func TestCheckRefusesInlineSensitive(t *testing.T) {
	orders := writeTree(t, "orders", map[string]string{
		"pg/pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: postgresql, version: 16.1.0, offering: postgresql, owner: {team: t}}\nconfigurations:\n  - {name: default, schema: schema.json, required: false}\n",
		"pg/schema.json": `{"type":"object","additionalProperties":false,"properties":{"password":{"type":"string","writeOnly":true,"x-pacto-tier":"tunable"},` +
			`"apiToken":{"type":"string","x-pacto-tier":"tunable"}}}`,
		"orders/pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: database, ref: ../pg, required: false, values: {password: hunter2, apiToken: tok-123}}\n" +
			"environments:\n  - {name: production, file: environments/production.yaml}\n",
		"orders/environments/production.yaml": "database: {password: hunter3}\n",
	})
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: orders})
	if err != nil {
		t.Fatal(err)
	}
	var at []string
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "hunter") || strings.Contains(e.Message, "tok-123") {
			t.Errorf("%s echoes the value: %s", e.Path, e.Message)
		}
		at = append(at, e.Code+" "+e.Path)
	}
	want := []string{"ParameterSensitive configurations[database].values.apiToken", "ParameterSensitive configurations[database].values.password",
		"ParameterSensitive environments[production].database.password"}
	slices.Sort(at)
	if res.Valid || !slices.Equal(at, want) {
		t.Fatalf("got %v", at)
	}
}

// TestCheckAcceptsSecretReference: a sensitive parameter set to a Secret
// reference, the shape the consume snippet writes, passes check inline and
// per environment; a reference missing its key is still refused.
func TestCheckAcceptsSecretReference(t *testing.T) {
	ref := func(name string) string { return "{secretKeyRef: {name: " + name + ", key: password}}" }
	tree := func(env string) map[string]string {
		return map[string]string{
			"pg/pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: postgresql, version: 16.1.0, offering: postgresql, owner: {team: t}}\nconfigurations:\n  - {name: default, schema: schema.json, required: false}\n",
			"pg/schema.json": `{"type":"object","additionalProperties":false,"required":["password"],"properties":{"password":{"type":"string","writeOnly":true,"x-pacto-tier":"tunable"},` +
				`"apiToken":{"type":"string","x-pacto-tier":"tunable"}}}`,
			"orders/pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: database, ref: ../pg, required: false, values: {password: " + ref("pg") + ", apiToken: " + ref("api") + "}}\n" +
				"environments:\n  - {name: production, file: environments/production.yaml}\n",
			"orders/environments/production.yaml": "database: {password: " + env + "}\n",
		}
	}
	svc := NewService(&testutil.MockBundleStore{}, nil)
	if res, err := svc.Validate(t.Context(), ValidateOptions{Path: writeTree(t, "orders", tree(ref("pg-prod")))}); err != nil || !res.Valid {
		t.Fatalf("err=%v errors=%+v", err, res.Errors)
	}
	res, err := svc.Validate(t.Context(), ValidateOptions{Path: writeTree(t, "orders", tree("{secretKeyRef: {name: pg-prod}}"))})
	if err != nil || res.Valid {
		t.Fatalf("err=%v errors=%+v", err, res.Errors)
	}
}

// TestEmptyValuesJudgedAsBlockCheckJudgesThem: values {} on a configuration
// bound to an offering is ParameterRequired for each required parameter in
// pacto validate (and the plan, which validates the edited contract) exactly
// as block.Check refuses the same values: one validator, one verdict
// (unified audit R9-15).
func TestEmptyValuesJudgedAsBlockCheckJudgesThem(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"pacto.yaml", "schema.json"} {
		data, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", "pg", f))
		if err == nil {
			err = os.MkdirAll(filepath.Join(dir, "pg"), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "pg", f), data, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "orders"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "orders", "pacto.yaml"), []byte("pactoVersion: \"2.5\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n"+
		"  - {name: database, ref: ../pg, required: false, values: {}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(dir, "orders")})
	if err != nil {
		t.Fatal(err)
	}
	var validated []string
	for _, e := range res.Errors {
		validated = append(validated, e.Code+" "+strings.TrimPrefix(e.Path, "configurations[database]."))
	}
	schema, err := os.ReadFile(filepath.Join(dir, "pg", "schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(schema, &doc); err != nil {
		t.Fatal(err)
	}
	var checked []string
	for _, r := range block.Check(t.Context(), block.Input{Block: block.Block{Kind: block.KindOffering, Name: "postgresql", Params: doc}, Values: map[string]any{}}) {
		checked = append(checked, string(r.Code)+" "+r.Path)
	}
	if len(checked) == 0 || !slices.Equal(validated, checked) {
		t.Fatalf("validate %v, block check %v", validated, checked)
	}
}
