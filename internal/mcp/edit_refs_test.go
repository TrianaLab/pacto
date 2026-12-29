package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// refRoot writes a postgresql provider under root/pg whose provisioning
// configuration takes a size from an enum, and a consumer under root/orders
// with the given pacto.yaml and extra files. It returns the consumer's
// directory.
func refRoot(t *testing.T, pacto string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pg/pacto.yaml", "pactoVersion: \"2.4\"\nservice: {name: postgresql, version: 16.1.0}\nconfigurations:\n  - {name: provisioning, schema: provisioning.json, required: false}\n")
	write("pg/provisioning.json", `{"type":"object","properties":{"size":{"enum":["small","large"]},"extra":{"type":"object"}},"required":["size"]}`)
	write("orders/pacto.yaml", pacto)
	for rel, content := range files {
		write("orders/"+rel, content)
	}
	return filepath.Join(root, "orders")
}

// realValidator is the `pacto validate` path the command layer hands the
// server; with no registry it resolves local refs only.
var realValidator = app.NewService(&testutil.MockBundleStore{}, nil).ValidationReport

const (
	orders23 = "pactoVersion: \"2.3\"\nservice: {name: orders, version: 1.0.0}\n"
	orders24 = "pactoVersion: \"2.4\"\nservice: {name: orders, version: 1.0.0}\n" +
		"configurations:\n  - name: db\n    ref: ../pg\n    required: true\n    values: {size: small}\n"
	ordersEnv = orders24 + "environments:\n  - {name: prod, file: environments/prod.yaml}\n"
)

func readContract(t *testing.T, dir string) *contract.Contract {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func readEnv(t *testing.T, dir, rel string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	v, err := contract.ParseEnvironmentValues(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// editCase is one pacto_edit call over a refRoot bundle: the changes it
// reports and what it leaves on disk.
type editCase struct {
	name    string
	pacto   string
	files   map[string]string
	input   EditInput
	changes []string
	check   func(t *testing.T, dir string)
}

// runEditCases runs each case with the real validator and checks the written
// bundle still passes pacto_check.
func runEditCases(t *testing.T, tests []editCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := refRoot(t, tt.pacto, tt.files)
			tt.input.Path = dir
			result, err := Edit(context.Background(), realValidator, EditOptions{}, tt.input)
			if err != nil {
				t.Fatalf("edit: %v", err)
			}
			if !slices.Equal(result.Changes, tt.changes) {
				t.Errorf("changes %q, want %q", result.Changes, tt.changes)
			}
			tt.check(t, dir)
			if check, err := Check(context.Background(), realValidator, dir, nil); err != nil || !check.Valid {
				t.Errorf("written bundle does not check: %+v %v", check, err)
			}
			assertNoStagingLeft(t, dir)
		})
	}
}

func TestEdit_ConfigurationRefOps(t *testing.T) {
	offering := map[string]string{"../pgo/pacto.yaml": "pactoVersion: \"2.6\"\nservice: {name: pgo, version: 1.0.0, offering: postgresql, owner: {team: platform}}\n" +
		"configurations:\n  - {name: provisioning, schema: provisioning.json, required: false}\n",
		"../pgo/provisioning.json": `{"type":"object"}`, "../pgo/producers.yaml": "outputs: {keys: [uri], secret: '{name}-app'}\n"}
	runEditCases(t, []editCase{
		{
			name:    "env raises to 2.6",
			pacto:   orders23,
			files:   offering,
			input:   EditInput{AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "../pgo", Env: map[string]string{"uri": "DB_URL"}}}},
			changes: []string{`set pactoVersion to "2.6" (was "2.3")`, `added configuration reference "db"`},
			check: func(t *testing.T, dir string) {
				if c := readContract(t, dir); c.PactoVersion != "2.6" || !reflect.DeepEqual(c.Configurations[0].Env, map[string]string{"uri": "DB_URL"}) {
					t.Errorf("contract %+v", c)
				}
			},
		},
		{
			name:    "values raise to 2.4",
			pacto:   orders23,
			input:   EditInput{AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "../pg", Required: true, Values: map[string]any{"size": "small"}}}},
			changes: []string{`set pactoVersion to "2.4" (was "2.3")`, `added configuration reference "db"`},
			check: func(t *testing.T, dir string) {
				c := readContract(t, dir)
				if c.PactoVersion != "2.4" || !reflect.DeepEqual(c.Configurations[0].Values, map[string]any{"size": "small"}) {
					t.Errorf("contract %+v", c)
				}
			},
		},
		{
			name:    "selector raises to 2.4",
			pacto:   orders23,
			input:   EditInput{AddConfigurationRefs: []ConfigurationRefInput{{Ref: "../pg", Configuration: "provisioning", Values: map[string]any{"size": "large"}}}},
			changes: []string{`set pactoVersion to "2.4" (was "2.3")`, `added configuration reference "pg"`},
			check: func(t *testing.T, dir string) {
				if cfg := readContract(t, dir).Configurations[0]; cfg.ProviderConfiguration != "provisioning" || cfg.Name != "pg" {
					t.Errorf("configuration %+v", cfg)
				}
			},
		},
		{
			name:    "remove by name",
			pacto:   orders24,
			input:   EditInput{RemoveConfigurationRefs: []string{"db"}},
			changes: []string{`removed configuration reference "db"`},
			check: func(t *testing.T, dir string) {
				if c := readContract(t, dir); len(c.Configurations) != 0 {
					t.Errorf("configurations %+v", c.Configurations)
				}
			},
		},
		{
			name:    "remove by ref keeps the others and drops its environment values",
			pacto:   ordersEnv + "  - {name: dev, file: environments/dev.yaml}\n",
			files:   map[string]string{"environments/prod.yaml": "db: {size: large}\n", "environments/dev.yaml": "{}\n"},
			input:   EditInput{RemoveConfigurationRefs: []string{"../pg"}},
			changes: []string{`removed configuration reference "db"`, `removed values for configuration "db" from environment "prod"`},
			check: func(t *testing.T, dir string) {
				if v := readEnv(t, dir, "environments/prod.yaml"); len(v) != 0 {
					t.Errorf("prod values %v", v)
				}
			},
		},
		{
			name:    "remove one of two",
			pacto:   orders24 + "  - {name: app, schema: config.json, required: false}\n",
			files:   map[string]string{"config.json": `{"type":"object"}`},
			input:   EditInput{RemoveConfigurationRefs: []string{"db"}},
			changes: []string{`removed configuration reference "db"`},
			check: func(t *testing.T, dir string) {
				if c := readContract(t, dir); len(c.Configurations) != 1 || c.Configurations[0].Name != "app" {
					t.Errorf("configurations %+v", c.Configurations)
				}
			},
		},
	})
}

func TestEdit_EnvironmentOps(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name:    "add environment creates its file and raises to 2.3",
			pacto:   "pactoVersion: \"2.0\"\nservice: {name: orders, version: 1.0.0}\n",
			input:   EditInput{AddEnvironments: []EnvironmentInput{{Name: "prod"}, {Name: "dev", File: "envs/dev.yaml"}}},
			changes: []string{`set pactoVersion to "2.3" (was "2.0")`, `added environment "prod" (environments/prod.yaml)`, `added environment "dev" (envs/dev.yaml)`},
			check: func(t *testing.T, dir string) {
				for _, rel := range []string{"environments/prod.yaml", "envs/dev.yaml"} {
					if raw, err := os.ReadFile(filepath.Join(dir, rel)); err != nil || string(raw) != "{}\n" {
						t.Errorf("%s: %q %v", rel, raw, err)
					}
				}
				if c := readContract(t, dir); c.PactoVersion != "2.3" || len(c.Environments) != 2 {
					t.Errorf("contract %+v", c)
				}
			},
		},
		{
			name:    "add environment keeps a file already on disk",
			pacto:   orders24,
			files:   map[string]string{"environments/prod.yaml": "# prod\ndb: {size: large}\n"},
			input:   EditInput{AddEnvironments: []EnvironmentInput{{Name: "prod"}}},
			changes: []string{`added environment "prod" (environments/prod.yaml)`},
			check: func(t *testing.T, dir string) {
				if raw, _ := os.ReadFile(filepath.Join(dir, "environments/prod.yaml")); string(raw) != "# prod\ndb: {size: large}\n" {
					t.Errorf("file rewritten: %q", raw)
				}
			},
		},
		{
			name:  "set values deep-merges and a null deletes",
			pacto: ordersEnv + "  - {name: dev, file: environments/dev.yaml}\n",
			files: map[string]string{"environments/prod.yaml": "db:\n  size: large\n  extra: {a: 1, b: 2}\n", "environments/dev.yaml": "{}\n"},
			input: EditInput{SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db",
				Values: map[string]any{"size": "small", "extra": map[string]any{"a": nil, "c": 3}}}}},
			changes: []string{`set values for configuration "db" in environment "prod"`},
			check: func(t *testing.T, dir string) {
				want := map[string]any{"db": map[string]any{"size": "small", "extra": map[string]any{"b": float64(2), "c": float64(3)}}}
				if v := readEnv(t, dir, "environments/prod.yaml"); !reflect.DeepEqual(v, want) {
					t.Errorf("values %v, want %v", v, want)
				}
			},
		},
		{
			name:    "nulling every key drops the configuration",
			pacto:   ordersEnv,
			files:   map[string]string{"environments/prod.yaml": "db: {size: large}\n"},
			input:   EditInput{SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db", Values: map[string]any{"size": nil}}}},
			changes: []string{`set values for configuration "db" in environment "prod"`},
			check: func(t *testing.T, dir string) {
				if v := readEnv(t, dir, "environments/prod.yaml"); len(v) != 0 {
					t.Errorf("values %v", v)
				}
			},
		},
		{
			name:  "values go to an environment the same edit adds",
			pacto: orders24,
			input: EditInput{
				AddEnvironments:      []EnvironmentInput{{Name: "prod"}},
				SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db", Values: map[string]any{"size": "large"}}},
			},
			changes: []string{`added environment "prod" (environments/prod.yaml)`, `set values for configuration "db" in environment "prod"`},
			check: func(t *testing.T, dir string) {
				if v := readEnv(t, dir, "environments/prod.yaml"); !reflect.DeepEqual(v, map[string]any{"db": map[string]any{"size": "large"}}) {
					t.Errorf("values %v", v)
				}
			},
		},
	})
}

func TestEdit_LifecycleOps(t *testing.T) {
	runEditCases(t, []editCase{
		{
			name:    "lifecycle set raises to 2.4",
			pacto:   orders23,
			input:   EditInput{Lifecycle: &LifecycleInput{Deprecated: "2026-01-01", Sunset: "2026-06-01", Successor: "oci://ghcr.io/acme/orders-v2"}},
			changes: []string{`set pactoVersion to "2.4" (was "2.3")`, "set service lifecycle to deprecated 2026-01-01, sunset 2026-06-01, successor oci://ghcr.io/acme/orders-v2"},
			check: func(t *testing.T, dir string) {
				want := &contract.InterfaceLifecycle{Deprecated: "2026-01-01", Sunset: "2026-06-01", Successor: "oci://ghcr.io/acme/orders-v2"}
				if c := readContract(t, dir); !reflect.DeepEqual(c.Service.Lifecycle, want) {
					t.Errorf("lifecycle %+v", c.Service.Lifecycle)
				}
			},
		},
		{
			name:    "lifecycle clear",
			pacto:   "pactoVersion: \"2.4\"\nservice:\n  name: orders\n  version: 1.0.0\n  lifecycle: {deprecated: \"2026-01-01\"}\n",
			input:   EditInput{Lifecycle: &LifecycleInput{Clear: true}},
			changes: []string{"removed service lifecycle"},
			check: func(t *testing.T, dir string) {
				if c := readContract(t, dir); c.Service.Lifecycle != nil || c.PactoVersion != "2.4" {
					t.Errorf("contract %+v", c)
				}
			},
		},
	})
}

// assertNoStagingLeft fails when an edit left a temp file in dir or a staged
// copy beside it.
func assertNoStagingLeft(t *testing.T, dir string) {
	t.Helper()
	for _, d := range []string{dir, filepath.Dir(dir)} {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".pacto-") {
				t.Errorf("left %s in %s", e.Name(), d)
			}
		}
	}
}

func TestEdit_ReferenceAndEnvironmentErrors(t *testing.T) {
	tests := []struct {
		name  string
		pacto string
		files map[string]string
		input EditInput
		want  string
	}{
		{"unknown remove", orders24, nil, EditInput{RemoveConfigurationRefs: []string{"cache"}}, `No configuration reference named or pointing at "cache"`},
		{"remove a local-schema configuration", orders23 + "configurations:\n  - {name: app, schema: c.json, required: false}\n", nil,
			EditInput{RemoveConfigurationRefs: []string{"app"}}, `No configuration reference named or pointing at "app"`},
		{"duplicate environment", ordersEnv, nil, EditInput{AddEnvironments: []EnvironmentInput{{Name: "prod"}}}, `Environment "prod" is already declared`},
		{"undeclared environment", orders24, nil,
			EditInput{SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db"}}}, `Environment "prod" is not declared; add it with add_environments`},
		{"undeclared configuration", ordersEnv, nil,
			EditInput{SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "cache"}}}, `Configuration "cache" is not declared`},
		{"environment file outside the bundle", orders24 + "environments:\n  - {name: prod, file: ../prod.yaml}\n", nil,
			EditInput{Version: strPtr("1.0.1")}, `Environment "prod": file "../prod.yaml" is outside the bundle`},
		{"environment file that does not read", ordersEnv, map[string]string{"environments/prod.yaml/x": ""},
			EditInput{Version: strPtr("1.0.1")}, "failed to read environments/prod.yaml"},
		{"environment file that does not parse", ordersEnv, map[string]string{"environments/prod.yaml": "- a\n"},
			EditInput{Version: strPtr("1.0.1")}, `environment "prod": cannot read environments/prod.yaml`},
		{"lifecycle with no deprecation", orders23, nil, EditInput{Lifecycle: &LifecycleInput{Sunset: "2026-06-01"}}, "INVALID_SERVICE_LIFECYCLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := refRoot(t, tt.pacto, tt.files)
			tt.input.Path = dir
			_, err := Edit(context.Background(), realValidator, EditOptions{}, tt.input)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err %v, want %q", err, tt.want)
			}
			if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != tt.pacto {
				t.Errorf("pacto.yaml changed:\n%s", raw)
			}
		})
	}
}

func TestEdit_DryRunWritesNothing(t *testing.T) {
	dir := refRoot(t, orders23, nil)
	result, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{
		Path:                 dir,
		DryRun:               true,
		AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "../pg", Values: map[string]any{"size": "small"}}},
		AddEnvironments:      []EnvironmentInput{{Name: "prod"}},
		SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db", Values: map[string]any{"size": "large"}}},
		Lifecycle:            &LifecycleInput{Deprecated: "2026-01-01"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`set pactoVersion to "2.4" (was "2.3")`, "set service lifecycle to deprecated 2026-01-01", `added configuration reference "db"`,
		`added environment "prod" (environments/prod.yaml)`, `set values for configuration "db" in environment "prod"`}
	if !slices.Equal(result.Changes, want) {
		t.Errorf("changes %q, want %q", result.Changes, want)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != orders23 {
		t.Errorf("pacto.yaml changed:\n%s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "environments")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("environments written: %v", err)
	}
	assertNoStagingLeft(t, dir)
}

// A dependency added beside a configuration reference is checked against the
// provider the reference resolves, as pacto_check does.
func TestEditRejectsADependencyRangeTheConfigurationRefMisses(t *testing.T) {
	dir := refRoot(t, orders24, nil)
	_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir,
		AddDependencies: []DependencyInput{{Name: "postgresql", Ref: "../pg", Compatibility: "^17.0.0"}}})
	if err == nil || !strings.Contains(err.Error(), "CONFIG_REF_VERSION_OUTSIDE_RANGE") {
		t.Fatalf("err %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != orders24 {
		t.Errorf("pacto.yaml changed:\n%s", raw)
	}
	assertNoStagingLeft(t, dir)
}

func TestEditRejectsValuesTheProviderSchemaRejects(t *testing.T) {
	t.Run("inline values", func(t *testing.T) {
		dir := refRoot(t, orders23, nil)
		_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir,
			AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "../pg", Values: map[string]any{"size": "huge"}}}})
		if err == nil || !strings.Contains(err.Error(), "CONFIG_VALUES_VALIDATION_FAILED") {
			t.Fatalf("err %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != orders23 {
			t.Errorf("pacto.yaml changed:\n%s", raw)
		}
		assertNoStagingLeft(t, dir)
	})
	t.Run("environment values", func(t *testing.T) {
		dir := refRoot(t, ordersEnv, map[string]string{"environments/prod.yaml": "db: {size: large}\n"})
		_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir,
			SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db", Values: map[string]any{"size": "huge"}}}})
		if err == nil || !strings.Contains(err.Error(), "ENVIRONMENT_VALUES_INVALID") {
			t.Fatalf("err %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "environments/prod.yaml")); string(raw) != "db: {size: large}\n" {
			t.Errorf("environment file changed: %q", raw)
		}
	})
	t.Run("an added environment whose file already holds rejected values", func(t *testing.T) {
		dir := refRoot(t, orders24, map[string]string{"environments/prod.yaml": "db: {size: huge}\n"})
		_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir, AddEnvironments: []EnvironmentInput{{Name: "prod"}}})
		if err == nil || !strings.Contains(err.Error(), "ENVIRONMENT_VALUES_INVALID") {
			t.Fatalf("err %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != orders24 {
			t.Errorf("pacto.yaml changed:\n%s", raw)
		}
	})

}

func TestEditFailsClosedOnUnresolvableRefs(t *testing.T) {
	t.Run("an unresolvable ref fails closed", func(t *testing.T) {
		unreachable := app.NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) {
			return nil, errors.New("not found")
		}}, nil).ValidationReport
		for name, validate := range map[string]Validator{"wired": unreachable, "fallback": nil} {
			dir := refRoot(t, orders23, nil)
			_, err := Edit(context.Background(), validate, EditOptions{}, EditInput{Path: dir,
				AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "oci://ghcr.io/acme/pg:16.1.0", Values: map[string]any{"size": "small"}}}})
			if err == nil || !strings.Contains(err.Error(), "CONFIG_REF_UNRESOLVED") {
				t.Errorf("%s: err %v", name, err)
			}
		}
	})
	t.Run("a 2.4 ref added without values fails closed", func(t *testing.T) {
		unreachable := app.NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) {
			return nil, errors.New("not found")
		}}, nil).ValidationReport
		pacto := "pactoVersion: \"2.4\"\nservice: {name: orders, version: 1.0.0}\nenvironments:\n  - {name: prod, file: environments/prod.yaml}\n"
		dir := refRoot(t, pacto, map[string]string{"environments/prod.yaml": "{}\n"})
		_, err := Edit(context.Background(), unreachable, EditOptions{}, EditInput{Path: dir,
			AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "oci://ghcr.io/acme/pg:1.0.0"}}})
		if err == nil || !strings.Contains(err.Error(), "CONFIG_REF_UNRESOLVED") {
			t.Fatalf("err %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != pacto {
			t.Errorf("pacto.yaml changed:\n%s", raw)
		}
	})
}

func TestEditAddEnvironmentValidatesNewFile(t *testing.T) {
	pacto := orders23 + "configurations:\n  - {name: app, schema: config.json, required: false}\n"
	files := map[string]string{"config.json": `{"type":"object","properties":{"port":{"type":"integer"}}}`}
	edit := func(port any) error {
		dir := refRoot(t, pacto, files)
		_, err := Edit(context.Background(), nil, EditOptions{}, EditInput{Path: dir,
			AddEnvironments:      []EnvironmentInput{{Name: "prod"}},
			SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "app", Values: map[string]any{"port": port}}}})
		return err
	}
	if err := edit(8080); err != nil {
		t.Errorf("valid values: %v", err)
	}
	if err := edit("eighty"); err == nil || !strings.Contains(err.Error(), "ENVIRONMENT_VALUES_INVALID") {
		t.Errorf("invalid values in a file not on disk yet: %v", err)
	}
}

func TestEditAtomicOnFailure(t *testing.T) {
	input := func(dir string) EditInput {
		return EditInput{Path: dir, Version: strPtr("1.0.1"),
			SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "prod", Configuration: "db", Values: map[string]any{"size": "large"}}}}
	}
	assertUnchanged := func(t *testing.T, dir string) {
		t.Helper()
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != ordersEnv {
			t.Errorf("pacto.yaml changed:\n%s", raw)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "environments/prod.yaml")); string(raw) != "db: {size: small}\n" {
			t.Errorf("environment file changed: %q", raw)
		}
		assertNoStagingLeft(t, dir)
	}

	t.Run("the last file fails to write", func(t *testing.T) {
		dir := refRoot(t, ordersEnv, map[string]string{"environments/prod.yaml": "db: {size: small}\n"})
		o := osFileOps()
		o.writeFile = func(path string, data []byte, perm os.FileMode) error {
			if strings.Contains(filepath.Base(path), "pacto.yaml") && strings.HasPrefix(path, dir) {
				return errors.New("disk full")
			}
			return os.WriteFile(path, data, perm)
		}
		if _, err := o.edit(context.Background(), realValidator, EditOptions{}, input(dir)); err == nil || !strings.Contains(err.Error(), "failed to write") {
			t.Fatalf("err %v", err)
		}
		assertUnchanged(t, dir)
	})
	t.Run("a directory cannot be created", func(t *testing.T) {
		dir := refRoot(t, ordersEnv, map[string]string{"environments/prod.yaml": "db: {size: small}\n"})
		o := osFileOps()
		o.mkdirAll = func(path string, perm os.FileMode) error {
			if strings.HasPrefix(path, dir) {
				return errors.New("denied")
			}
			return os.MkdirAll(path, perm)
		}
		if _, err := o.edit(context.Background(), realValidator, EditOptions{}, input(dir)); err == nil || !strings.Contains(err.Error(), "failed to create") {
			t.Fatalf("err %v", err)
		}
		assertUnchanged(t, dir)
	})
	t.Run("the first rename fails", func(t *testing.T) {
		dir := refRoot(t, ordersEnv, map[string]string{"environments/prod.yaml": "db: {size: small}\n"})
		o := osFileOps()
		o.rename = func(string, string) error { return errors.New("busy") }
		if _, err := o.edit(context.Background(), realValidator, EditOptions{}, input(dir)); err == nil || !strings.Contains(err.Error(), "failed to write") {
			t.Fatalf("err %v", err)
		}
		assertUnchanged(t, dir)
	})
}

func TestEdit_StagingFailures(t *testing.T) {
	values := func(dir string) EditInput {
		return EditInput{Path: dir, AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "../pg", Values: map[string]any{"size": "small"}}}}
	}
	tests := map[string]func(o *fileOps){
		"temp directory": func(o *fileOps) {
			o.mkdirTemp = func(string, string) (string, error) { return "", errors.New("read-only") }
		},
		"directory": func(o *fileOps) {
			o.mkdirAll = func(string, os.FileMode) error { return errors.New("denied") }
		},
		"file": func(o *fileOps) {
			o.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
		},
	}
	for name, break_ := range tests {
		t.Run(name, func(t *testing.T) {
			dir := refRoot(t, orders23, map[string]string{"notes/readme.txt": "hi"})
			o := osFileOps()
			break_(&o)
			if _, err := o.edit(context.Background(), realValidator, EditOptions{}, values(dir)); err == nil || !strings.Contains(err.Error(), "failed to stage the edited bundle") {
				t.Fatalf("err %v", err)
			}
			if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != orders23 {
				t.Errorf("pacto.yaml changed:\n%s", raw)
			}
		})
	}
}

func TestRefValuesSuggestions(t *testing.T) {
	suggest := func(pacto string, files map[string]string) []Suggestion {
		dir := refRoot(t, pacto, files)
		check, err := Check(context.Background(), realValidator, dir, nil)
		if err != nil || !check.Valid {
			t.Fatalf("check %+v %v", check, err)
		}
		var out []Suggestion
		for _, s := range check.Suggestions {
			if s.ToolCall != nil && s.ToolCall.Params["set_environment_values"] != nil {
				out = append(out, s)
			}
		}
		return out
	}
	noValues := "pactoVersion: \"2.4\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n  - {name: db, ref: ../pg, required: true}\n"

	s := suggest(noValues, nil)
	if len(s) != 1 || s[0].ToolCall.Params["add_environments"] == nil || !strings.Contains(s[0].Message, `"db" takes its schema from ../pg`) {
		t.Errorf("no environment: %+v", s)
	}
	withEnv := noValues + "environments:\n  - {name: prod, file: environments/prod.yaml}\n"
	if s := suggest(withEnv, map[string]string{"environments/prod.yaml": "db: {size: small}\n"}); len(s) != 0 {
		t.Errorf("environment gives values: %+v", s)
	}
	if s := suggest(orders24, nil); len(s) != 0 {
		t.Errorf("inline values: %+v", s)
	}
}

// A provider whose schema needs nothing leaves an environment with no values
// valid; the suggestion then names that environment.
func TestRefValuesSuggestions_NamesTheEnvironment(t *testing.T) {
	c, err := contract.Parse(strings.NewReader("pactoVersion: \"2.4\"\nservice: {name: orders, version: 1.0.0}\n" +
		"configurations:\n  - {name: db, ref: ../pg, required: true}\nenvironments:\n  - {name: prod, file: environments/prod.yaml}\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := refValuesSuggestions(c, fstest.MapFS{"environments/prod.yaml": {Data: []byte("{}\n")}})
	if len(s) != 1 || s[0].ToolCall.Params["add_environments"] != nil ||
		s[0].ToolCall.Params["set_environment_values"].([]map[string]any)[0]["environment"] != "prod" {
		t.Errorf("with an environment: %+v", s)
	}
}

func TestEditTool_ReferenceOps(t *testing.T) {
	dir := refRoot(t, orders23, nil)
	res := callToolOn(t, mustNew("test", Authoring{Validate: realValidator}, Modes{}), "pacto_edit", map[string]any{
		"path":                   dir,
		"add_configuration_refs": `[{"name":"db","ref":"../pg","required":true,"configuration":"provisioning","values":{"size":"small"}}]`,
		"add_environments":       `[{"name":"prod"}]`,
		"set_environment_values": `[{"environment":"prod","configuration":"db","values":{"size":"large"}}]`,
		"lifecycle":              `{"deprecated":"2026-01-01"}`,
	})
	if res.IsError {
		t.Fatalf("edit: %s", resultText(t, res))
	}
	if v := readEnv(t, dir, "environments/prod.yaml"); !reflect.DeepEqual(v, map[string]any{"db": map[string]any{"size": "large"}}) {
		t.Errorf("values %v", v)
	}
	res = callToolOn(t, mustNew("test", Authoring{Validate: realValidator}, Modes{}), "pacto_edit", map[string]any{
		"path": dir, "remove_configuration_refs": `["db"]`, "lifecycle": `{"clear":true}`,
	})
	if res.IsError {
		t.Fatalf("remove: %s", resultText(t, res))
	}
	if c := readContract(t, dir); len(c.Configurations) != 0 || c.Service.Lifecycle != nil {
		t.Errorf("contract %+v", c)
	}
}

// TestEditKeepsEnvironmentFields: an environment's lifetime, expiry and owner
// survive an edit that does not touch them.
func TestEditKeepsEnvironmentFields(t *testing.T) {
	want := []contract.Environment{{Name: "pr-482", File: "environments/pr-482.yaml", Lifetime: contract.EnvironmentTemporary,
		Expires: "2026-11-20T00:00:00Z", Owner: &contract.Owner{Team: "perf", Contacts: []contract.OwnerContact{{Type: "chat", Value: "#perf"}}}}}
	runEditCases(t, []editCase{{
		name: "set values keeps the declared fields",
		pacto: orders24 + "environments:\n  - name: pr-482\n    file: environments/pr-482.yaml\n    lifetime: temporary\n" +
			"    expires: 2026-11-20T00:00:00Z\n    owner:\n      team: perf\n      contacts:\n        - {type: chat, value: \"#perf\"}\n",
		files:   map[string]string{"environments/pr-482.yaml": "{}\n"},
		input:   EditInput{SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "pr-482", Configuration: "db", Values: map[string]any{"size": "large"}}}},
		changes: []string{`set values for configuration "db" in environment "pr-482"`},
		check: func(t *testing.T, dir string) {
			if got := readContract(t, dir).Environments; !reflect.DeepEqual(got, want) {
				t.Errorf("environments %+v, want %+v", got, want)
			}
		},
	}})
}

// TestSetEnvironmentExpires: set_environment_expires moves a temporary
// environment's expiry (renew or expire) and keeps its other fields; an
// environment that is not declared, not temporary, or an expiry that is no
// RFC 3339 time is refused and nothing is written.
func TestSetEnvironmentExpires(t *testing.T) {
	tmp := orders24 + "environments:\n  - name: pr-482\n    file: environments/pr-482.yaml\n    lifetime: temporary\n" +
		"    expires: 2026-11-20T00:00:00Z\n    owner: {team: perf}\n  - {name: prod, file: environments/prod.yaml, lifetime: persistent}\n"
	files := map[string]string{"environments/pr-482.yaml": "{}\n", "environments/prod.yaml": "{}\n"}
	runEditCases(t, []editCase{{
		name:    "renew moves the expiry and keeps the owner",
		pacto:   tmp,
		files:   files,
		input:   EditInput{SetEnvironmentExpires: []EnvironmentExpiresInput{{Name: "pr-482", Expires: "2026-12-31T00:00:00Z"}}},
		changes: []string{`moved the expiry of environment "pr-482" to 2026-12-31T00:00:00Z`},
		check: func(t *testing.T, dir string) {
			e := readContract(t, dir).Environments[0]
			if e.Expires != "2026-12-31T00:00:00Z" || e.Owner == nil || e.Owner.Team != "perf" || e.Lifetime != contract.EnvironmentTemporary {
				t.Errorf("environment %+v", e)
			}
		},
	}})
	for name, in := range map[string]EnvironmentExpiresInput{
		"not declared":  {Name: "pr-9", Expires: "2026-12-31T00:00:00Z"},
		"not temporary": {Name: "prod", Expires: "2026-12-31T00:00:00Z"},
		"not a time":    {Name: "pr-482", Expires: "next week"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := refRoot(t, tmp, files)
			_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir, SetEnvironmentExpires: []EnvironmentExpiresInput{in}})
			if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid {
				t.Fatalf("err %v, want ArgumentInvalid", err)
			}
			if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != tmp {
				t.Errorf("pacto.yaml changed:\n%s", raw)
			}
		})
	}
}

func TestAddEnvironmentWithLifetimeRaisesTo24(t *testing.T) {
	owner := &contract.Owner{Team: "perf"}
	runEditCases(t, []editCase{{
		name:  "lifetime expires and owner raise to 2.4",
		pacto: orders23,
		input: EditInput{AddEnvironments: []EnvironmentInput{
			{Name: "pr-482", Lifetime: contract.EnvironmentTemporary, Expires: "2026-11-20T00:00:00Z", Owner: owner},
			{Name: "prod", Lifetime: contract.EnvironmentPersistent},
		}},
		changes: []string{`set pactoVersion to "2.4" (was "2.3")`, `added environment "pr-482" (environments/pr-482.yaml), temporary until 2026-11-20T00:00:00Z, owner perf`,
			`added environment "prod" (environments/prod.yaml), persistent`},
		check: func(t *testing.T, dir string) {
			want := []contract.Environment{
				{Name: "pr-482", File: "environments/pr-482.yaml", Lifetime: contract.EnvironmentTemporary, Expires: "2026-11-20T00:00:00Z", Owner: owner},
				{Name: "prod", File: "environments/prod.yaml", Lifetime: contract.EnvironmentPersistent},
			}
			if c := readContract(t, dir); c.PactoVersion != "2.4" || !reflect.DeepEqual(c.Environments, want) {
				t.Errorf("contract %s %+v", c.PactoVersion, c.Environments)
			}
		},
	}, {
		name:    "no declared field stays at 2.3",
		pacto:   "pactoVersion: \"2.0\"\nservice: {name: orders, version: 1.0.0}\n",
		input:   EditInput{AddEnvironments: []EnvironmentInput{{Name: "prod"}}},
		changes: []string{`set pactoVersion to "2.3" (was "2.0")`, `added environment "prod" (environments/prod.yaml)`},
		check: func(t *testing.T, dir string) {
			if c := readContract(t, dir); c.PactoVersion != "2.3" {
				t.Errorf("pactoVersion %s", c.PactoVersion)
			}
		},
	}})
}

func TestAddEnvironmentExpiresNeedsTemporary(t *testing.T) {
	dir := refRoot(t, orders23, nil)
	_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir,
		AddEnvironments: []EnvironmentInput{{Name: "prod", Lifetime: contract.EnvironmentPersistent, Expires: "2026-11-20T00:00:00Z"}}})
	if err == nil {
		t.Fatal("persistent with expires was accepted")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != orders23 {
		t.Errorf("pacto.yaml changed:\n%s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "environments")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("environments written: %v", err)
	}
}

// ordersTwoEnvs declares prod and pr-1, each with its own file.
const ordersTwoEnvs = ordersEnv + "  - {name: pr-1, file: environments/pr-1.yaml}\n"

func TestRemoveEnvironmentDeletesOrphanFile(t *testing.T) {
	runEditCases(t, []editCase{{
		name:    "remove deletes the file",
		pacto:   ordersTwoEnvs,
		files:   map[string]string{"environments/prod.yaml": "{}\n", "environments/pr-1.yaml": "db: {size: large}\n"},
		input:   EditInput{RemoveEnvironments: []string{"pr-1"}},
		changes: []string{`removed environment "pr-1"`, "removed environments/pr-1.yaml"},
		check: func(t *testing.T, dir string) {
			if _, err := os.Stat(filepath.Join(dir, "environments/pr-1.yaml")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("pr-1 file kept: %v", err)
			}
			if raw, _ := os.ReadFile(filepath.Join(dir, "environments/prod.yaml")); string(raw) != "{}\n" {
				t.Errorf("prod file changed: %q", raw)
			}
			if c := readContract(t, dir); len(c.Environments) != 1 || c.Environments[0].Name != "prod" {
				t.Errorf("environments %+v", c.Environments)
			}
		},
	}, {
		name:    "remove the last drops the key",
		pacto:   ordersEnv,
		files:   map[string]string{"environments/prod.yaml": "{}\n"},
		input:   EditInput{RemoveEnvironments: []string{"prod"}},
		changes: []string{`removed environment "prod"`, "removed environments/prod.yaml"},
		check: func(t *testing.T, dir string) {
			if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); strings.Contains(string(raw), "environments") {
				t.Errorf("environments key kept:\n%s", raw)
			}
		},
	}})
}

func TestRemoveEnvironmentKeepsSharedFile(t *testing.T) {
	runEditCases(t, []editCase{{
		name:    "a file another environment names stays",
		pacto:   ordersEnv + "  - {name: pr-1, file: environments/prod.yaml}\n",
		files:   map[string]string{"environments/prod.yaml": "{}\n"},
		input:   EditInput{RemoveEnvironments: []string{"pr-1"}},
		changes: []string{`removed environment "pr-1"`, `kept environments/prod.yaml: environment "prod" still names it`},
		check: func(t *testing.T, dir string) {
			if raw, _ := os.ReadFile(filepath.Join(dir, "environments/prod.yaml")); string(raw) != "{}\n" {
				t.Errorf("shared file changed: %q", raw)
			}
		},
	}, {
		name:    "a file outside the bundle is never removed",
		pacto:   ordersEnv + "  - {name: pr-1, file: ../pr-1.yaml}\n",
		files:   map[string]string{"environments/prod.yaml": "{}\n", "../pr-1.yaml": "{}\n"},
		input:   EditInput{RemoveEnvironments: []string{"pr-1"}},
		changes: []string{`removed environment "pr-1"`, "kept ../pr-1.yaml: it is not a clean path to an environment file inside the bundle"},
		check: func(t *testing.T, dir string) {
			if _, err := os.Stat(filepath.Join(dir, "../pr-1.yaml")); err != nil {
				t.Errorf("outside file removed: %v", err)
			}
		},
	}, {
		name:    "a path that resolves to pacto.yaml never deletes the contract just written",
		pacto:   ordersEnv + "  - {name: pr-1, file: environments/../pacto.yaml}\n",
		files:   map[string]string{"environments/prod.yaml": "{}\n"},
		input:   EditInput{RemoveEnvironments: []string{"pr-1"}},
		changes: []string{`removed environment "pr-1"`, "kept environments/../pacto.yaml: it is not a clean path to an environment file inside the bundle"},
		check: func(t *testing.T, dir string) {
			if c := readContract(t, dir); len(c.Environments) != 1 || c.Environments[0].Name != "prod" {
				t.Errorf("pacto.yaml lost or wrong: %+v", c.Environments)
			}
		},
	}, {
		name:    "an unclean spelling of a file another environment names stays",
		pacto:   ordersEnv + "  - {name: pr-1, file: ./environments/prod.yaml}\n",
		files:   map[string]string{"environments/prod.yaml": "{}\n"},
		input:   EditInput{RemoveEnvironments: []string{"pr-1"}},
		changes: []string{`removed environment "pr-1"`, "kept ./environments/prod.yaml: it is not a clean path to an environment file inside the bundle"},
		check: func(t *testing.T, dir string) {
			if _, err := os.Stat(filepath.Join(dir, "environments/prod.yaml")); err != nil {
				t.Errorf("prod's file removed: %v", err)
			}
		},
	}, {
		name:    "pacto.yaml itself is never removed",
		pacto:   ordersEnv + "  - {name: pr-1, file: pacto.yaml}\n",
		files:   map[string]string{"environments/prod.yaml": "{}\n"},
		input:   EditInput{RemoveEnvironments: []string{"pr-1"}},
		changes: []string{`removed environment "pr-1"`, "kept pacto.yaml: it is not a clean path to an environment file inside the bundle"},
		check: func(t *testing.T, dir string) {
			if c := readContract(t, dir); len(c.Environments) != 1 {
				t.Errorf("pacto.yaml lost or wrong: %+v", c.Environments)
			}
		},
	}})
}

func TestRemoveUndeclaredEnvironmentFails(t *testing.T) {
	dir := refRoot(t, ordersTwoEnvs, map[string]string{"environments/prod.yaml": "{}\n", "environments/pr-1.yaml": "{}\n"})
	_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir, RemoveEnvironments: []string{"staging"}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Message != `Environment "staging" is not declared; declared: prod, pr-1.` {
		t.Fatalf("err %v", err)
	}
	dir = refRoot(t, orders24, nil)
	if _, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir, RemoveEnvironments: []string{"prod"}}); !strings.HasSuffix(fmt.Sprint(err), `Environment "prod" is not declared; declared: none.`) {
		t.Fatalf("err %v", err)
	}
}

func TestRemoveAndAddSameEnvironment(t *testing.T) {
	runEditCases(t, []editCase{{
		name:    "re-adding keeps the file",
		pacto:   ordersEnv,
		files:   map[string]string{"environments/prod.yaml": "db: {size: large}\n"},
		input:   EditInput{RemoveEnvironments: []string{"prod"}, AddEnvironments: []EnvironmentInput{{Name: "prod", Lifetime: contract.EnvironmentPersistent}}},
		changes: []string{`removed environment "prod"`, `added environment "prod" (environments/prod.yaml), persistent`},
		check: func(t *testing.T, dir string) {
			if raw, _ := os.ReadFile(filepath.Join(dir, "environments/prod.yaml")); string(raw) != "db: {size: large}\n" {
				t.Errorf("file changed: %q", raw)
			}
			if c := readContract(t, dir); len(c.Environments) != 1 || c.Environments[0].Lifetime != contract.EnvironmentPersistent {
				t.Errorf("environments %+v", c.Environments)
			}
		},
	}})
}

func TestRemoveEnvironmentDryRunWritesNothing(t *testing.T) {
	dir := refRoot(t, ordersTwoEnvs, map[string]string{"environments/prod.yaml": "{}\n", "environments/pr-1.yaml": "{}\n"})
	result, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir, DryRun: true, RemoveEnvironments: []string{"pr-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`removed environment "pr-1"`, "removed environments/pr-1.yaml"}; !slices.Equal(result.Changes, want) {
		t.Errorf("changes %q, want %q", result.Changes, want)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != ordersTwoEnvs {
		t.Errorf("pacto.yaml changed:\n%s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "environments/pr-1.yaml")); err != nil {
		t.Errorf("pr-1 file removed: %v", err)
	}
	assertNoStagingLeft(t, dir)
}

func TestWriteFilesRemovesNilEntries(t *testing.T) {
	setup := func(t *testing.T) string {
		dir := t.TempDir()
		writeTestFile(t, dir, "pacto.yaml", "old")
		writeTestFile(t, dir, "gone.yaml", "x")
		return dir
	}
	t.Run("removed after the renames, a missing file is fine", func(t *testing.T) {
		dir := setup(t)
		if err := osFileOps().writeFiles(dir, map[string][]byte{"pacto.yaml": []byte("new"), "gone.yaml": nil, "never.yaml": nil}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "gone.yaml")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("gone.yaml kept: %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != "new" {
			t.Errorf("pacto.yaml %q", raw)
		}
	})
	t.Run("a remove failure is reported", func(t *testing.T) {
		dir := setup(t)
		o := osFileOps()
		o.remove = func(string) error { return errors.New("busy") }
		err := o.writeFiles(dir, map[string][]byte{"pacto.yaml": []byte("new"), "gone.yaml": nil})
		if err == nil || !strings.Contains(err.Error(), "failed to remove") || !strings.Contains(err.Error(), "gone.yaml") {
			t.Fatalf("err %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != "new" {
			t.Errorf("pacto.yaml %q: the renames come first", raw)
		}
	})
}

func TestBundleFSForValidationDropsNilEntries(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "environments/pr-1.yaml", "{}\n")
	c, err := contract.Parse(strings.NewReader(orders23))
	if err != nil {
		t.Fatal(err)
	}
	m := osFileOps().buildBundleFSForValidation(dir, []byte(orders23), c, map[string][]byte{"environments/pr-1.yaml": nil})
	if _, ok := m["environments/pr-1.yaml"]; ok {
		t.Error("a removed file is in the validation bundle")
	}
}

func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEditToolRemoveEnvironments(t *testing.T) {
	dir := refRoot(t, ordersTwoEnvs, map[string]string{"environments/prod.yaml": "{}\n", "environments/pr-1.yaml": "{}\n"})
	res := callToolOn(t, mustNew("test", Authoring{Validate: realValidator}, Modes{}), "pacto_edit", map[string]any{
		"path": dir, "remove_environments": `["pr-1"]`,
		"add_environments": `[{"name":"pr-2","lifetime":"temporary","expires":"2026-11-20T00:00:00Z","owner":{"team":"perf"}}]`,
	})
	if res.IsError {
		t.Fatalf("edit: %s", resultText(t, res))
	}
	c := readContract(t, dir)
	if len(c.Environments) != 2 || c.Environments[1].Name != "pr-2" || c.Environments[1].Owner.Team != "perf" {
		t.Errorf("environments %+v", c.Environments)
	}
	if _, err := os.Stat(filepath.Join(dir, "environments/pr-1.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("pr-1 file kept: %v", err)
	}
}

// TestEditAddsFilelessEnvironmentRaisesTo26: noFile declares an environment
// with no file key and creates no file, raising to 2.6; removing it later
// deletes nothing.
func TestEditAddsFilelessEnvironmentRaisesTo26(t *testing.T) {
	noEnvDir := func(t *testing.T, dir string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(dir, "environments")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("environments written: %v", err)
		}
	}
	runEditCases(t, []editCase{{
		name:  "noFile raises to 2.6",
		pacto: orders23,
		input: EditInput{AddEnvironments: []EnvironmentInput{{Name: "pr-412", NoFile: true, Lifetime: contract.EnvironmentTemporary, Expires: "2026-12-01T00:00:00Z"}}},
		changes: []string{`set pactoVersion to "2.6" (was "2.3")`,
			`added environment "pr-412" (no values file), temporary until 2026-12-01T00:00:00Z`},
		check: func(t *testing.T, dir string) {
			raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
			if c := readContract(t, dir); c.PactoVersion != "2.6" || len(c.Environments) != 1 || c.Environments[0].File != "" || strings.Contains(string(raw), "file") {
				t.Errorf("contract:\n%s", raw)
			}
			noEnvDir(t, dir)
		},
	}, {
		name:    "removing a file-less environment deletes nothing",
		pacto:   strings.Replace(orders24, `"2.4"`, `"2.6"`, 1) + "environments:\n  - {name: pr-412}\n",
		input:   EditInput{RemoveEnvironments: []string{"pr-412"}},
		changes: []string{`removed environment "pr-412"`},
		check:   noEnvDir,
	}})
}

// TestEditNoFileWithFileRefused: noFile with a file, or with values for the
// same environment, is refused and writes nothing.
func TestEditNoFileWithFileRefused(t *testing.T) {
	for _, tc := range []struct {
		name, pacto string
		input       EditInput
		want        string
	}{
		{"noFile and file", orders23, EditInput{AddEnvironments: []EnvironmentInput{{Name: "pr", NoFile: true, File: "e.yaml"}}},
			`Environment "pr": give file or noFile, not both`},
		{"noFile and values", orders24, EditInput{AddEnvironments: []EnvironmentInput{{Name: "pr", NoFile: true}},
			SetEnvironmentValues: []EnvironmentValuesInput{{Environment: "pr", Configuration: "db", Values: map[string]any{"size": "large"}}}},
			`Environment "pr" declares no values file, so it takes no values; give it a file to set values`},
	} {
		dir := refRoot(t, tc.pacto, nil)
		tc.input.Path = dir
		if _, err := Edit(context.Background(), realValidator, EditOptions{}, tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v", tc.name, err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(raw) != tc.pacto {
			t.Errorf("%s: pacto.yaml changed:\n%s", tc.name, raw)
		}
	}
}

// TestEditAddEnvironmentsWithOffering: an environment with an offering is
// written with it and raises to 2.6; one without keeps the 2.4 behaviour.
func TestEditAddEnvironmentsWithOffering(t *testing.T) {
	offering := &contract.EnvironmentOffering{Ref: "../vc", Compatibility: "^1.0.0", Values: map[string]any{"target": "in-cluster"}}
	vc := map[string]string{
		"../vc/pacto.yaml": "pactoVersion: \"2.6\"\nservice: {name: environment-vcluster, version: 1.0.0, offering: environment-vcluster}\n" +
			"capabilities:\n  - {type: extension, ref: pacto.trianalab.io/cluster}\nconfigurations:\n  - {name: environment, schema: schema.json, required: false}\n",
		"../vc/schema.json": `{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string","enum":["in-cluster"]}}}`,
	}
	runEditCases(t, []editCase{{
		name:  "offering raises to 2.6",
		pacto: orders23,
		files: vc,
		input: EditInput{AddEnvironments: []EnvironmentInput{{Name: "pr-482", NoFile: true, Lifetime: contract.EnvironmentTemporary, Expires: "2026-12-01T00:00:00Z", Offering: offering}}},
		changes: []string{`set pactoVersion to "2.6" (was "2.3")`,
			`added environment "pr-482" (no values file), temporary until 2026-12-01T00:00:00Z, offering ../vc ^1.0.0`},
		check: func(t *testing.T, dir string) {
			c := readContract(t, dir)
			if o := c.Environments[0].Offering; c.PactoVersion != "2.6" || o == nil || o.Ref != offering.Ref || o.Compatibility != "^1.0.0" || o.Values["target"] != "in-cluster" {
				t.Errorf("contract %+v", c.Environments)
			}
		},
	}, {
		name:    "no offering stays below 2.6",
		pacto:   orders23,
		input:   EditInput{AddEnvironments: []EnvironmentInput{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary}}},
		changes: []string{`set pactoVersion to "2.4" (was "2.3")`, `added environment "pr-482" (environments/pr-482.yaml), temporary`},
		check: func(t *testing.T, dir string) {
			if c := readContract(t, dir); c.Environments[0].Offering != nil {
				t.Errorf("offering written: %+v", c.Environments)
			}
		},
	}})
}

// TestEditTakesJSONValuesOrStrings (cold test r12 C24): a JSON argument of
// pacto_edit takes the array or object itself, the shape pacto_block_plan's
// edit takes, or a string that holds it, and both edit alike; its schema
// declares both.
func TestEditTakesJSONValuesOrStrings(t *testing.T) {
	server := mustNew("test", Authoring{Validate: realValidator}, Modes{})
	var got []string
	for _, refs := range []any{
		[]any{map[string]any{"name": "db", "ref": "../pg", "configuration": "provisioning", "values": map[string]any{"size": "small"}}},
		`[{"name":"db","ref":"../pg","configuration":"provisioning","values":{"size":"small"}}]`,
	} {
		dir := refRoot(t, orders23, nil)
		res := callToolOn(t, server, "pacto_edit", map[string]any{"path": dir, "add_configuration_refs": refs, "lifecycle": map[string]any{"deprecated": "2026-01-01"}})
		if res.IsError {
			t.Fatalf("%T: %s", refs, resultText(t, res))
		}
		raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
		got = append(got, string(raw))
	}
	if got[0] != got[1] || !strings.Contains(got[0], "name: db") {
		t.Fatalf("the array and the string edit differently:\n%s\n---\n%s", got[0], got[1])
	}
	schema, _ := json.Marshal(listTools(t, server)["pacto_edit"].InputSchema)
	for _, want := range []string{`"add_configuration_refs":{"description":"JSON array`, `"type":["array","string","null"]`, `"type":["object","string","null"]`} {
		if !strings.Contains(string(schema), want) {
			t.Errorf("the schema lacks %s", want)
		}
	}
	if kind := jsonKind(property{Type: "boolean", Description: "JSON array"}); kind != "" {
		t.Fatal(kind)
	}
}

// TestEditRefusesABareOfferingName (cold test r12 C25): pacto_edit reads a
// reference with no scheme as a folder beside the service only when one is
// there; a bare offering name is refused with the offering listing as its
// next step and no staging folder in the message, and a dependency may
// still name an unpublished service.
func TestEditRefusesABareOfferingName(t *testing.T) {
	dir := refRoot(t, orders23, nil)
	server := mustNew("test", Authoring{Validate: realValidator}, Modes{})
	res := callToolOn(t, server, "pacto_edit", map[string]any{"path": dir, "add_configuration_refs": []any{map[string]any{"name": "db", "ref": "postgresql"}}})
	r := structuredRefusal(t, res)
	if !res.IsError || r == nil || r.Path != "add_configuration_refs[0].ref" || !strings.HasPrefix(r.MCP, "pacto_block_list") || !strings.HasSuffix(r.MCP, `{"kind":"offering"}`) || strings.Contains(contentText(res), ".pacto-edit") {
		t.Fatalf("%+v\n%s", r, contentText(res))
	}
	if err := missingLocalRef(dir, EditInput{AddEnvironments: []EnvironmentInput{{Name: "x", Offering: &contract.EnvironmentOffering{Ref: "vcluster"}}}}); err == nil {
		t.Fatal("a bare environment offering read as a folder")
	}
	if err := missingLocalRef(dir, EditInput{AddConfigurationRefs: []ConfigurationRefInput{{Ref: "../pg"}}}); err != nil {
		t.Fatal(err)
	}
}

// TestDuplicateAddedNameRefusesTheAddedEntry (unified audit R5-35, RC18):
// an edit that adds a configuration under a name the contract declares is
// refused at the entry it adds, with the first free name as the closest
// value, so the corrected call renames the caller's entry; the next step
// never points at validating the contract.
func TestDuplicateAddedNameRefusesTheAddedEntry(t *testing.T) {
	dir := refRoot(t, orders24, nil)
	_, err := Edit(context.Background(), realValidator, EditOptions{}, EditInput{Path: dir,
		AddConfigurationRefs: []ConfigurationRefInput{{Name: "db", Ref: "../pg", Values: map[string]any{"size": "large"}}}})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ArgumentInvalid || r.Path != "add_configuration_refs[0].name" || r.Closest != "db-2" || strings.Contains(r.CLI, "pacto validate") {
		t.Fatalf("%v %+v", err, r)
	}
}

// TestDuplicateAddedNamesEveryAddedKind: a duplicate name corrects the added
// entry for every kind pacto_edit adds (configuration, policy, dependency,
// interface), each at its own input list, and a name no added entry carries
// keeps the validation refusal.
func TestDuplicateAddedNamesEveryAddedKind(t *testing.T) {
	c := &contract.Contract{
		Configurations: []contract.Configuration{{Name: "cfg"}},
		Policies:       []contract.Policy{{Name: "pol"}},
		Dependencies:   []contract.Dependency{{Name: "dep"}},
		Interfaces:     []contract.Interface{{Name: "api"}, {Name: "api-2"}},
	}
	in := EditInput{
		AddConfigurationRefs: []ConfigurationRefInput{{Name: "cfg"}},
		AddPolicyRefs:        []PolicyRefInput{{Name: "x"}, {Name: "pol"}},
		AddDependencies:      []DependencyInput{{Name: "dep"}},
		AddInterfaces:        []InterfaceInput{{Name: "api"}},
	}
	dup := func(code, kind, name string) error {
		return refusal.New(refusal.ContractInvalid, "x", fmt.Sprintf("edited contract fails validation: %s: %s name %q is already declared", code, kind, name))
	}
	for _, tc := range []struct{ code, kind, name, path, closest string }{
		{"DUPLICATE_CONFIGURATION_NAME", "configuration", "cfg", "add_configuration_refs[0].name", "cfg-2"},
		{"DUPLICATE_POLICY_NAME", "policy", "pol", "add_policy_refs[1].name", "pol-2"},
		{"DUPLICATE_DEPENDENCY_NAME", "dependency", "dep", "add_dependencies[0].name", "dep-2"},
		{"DUPLICATE_INTERFACE_NAME", "interface", "api", "add_interfaces[0].name", "api-3"},
	} {
		r, ok := refusal.As(duplicateAdded(dup(tc.code, tc.kind, tc.name), in, c))
		if !ok || r.Code != refusal.ArgumentInvalid || r.Path != tc.path || r.Closest != tc.closest {
			t.Errorf("%s: %+v", tc.code, r)
		}
	}
	orig := dup("DUPLICATE_DEPENDENCY_NAME", "dependency", "other")
	if got := duplicateAdded(orig, in, c); got != orig {
		t.Fatalf("a name no added entry carries: %v", got)
	}
}
