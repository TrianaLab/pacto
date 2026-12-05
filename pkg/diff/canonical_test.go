package diff

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// canonicalInterface is a postgresql interface contract.
func canonicalInterface() *contract.Contract {
	c := minimalContract()
	c.Interface = &contract.CanonicalInterface{
		APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "PostgreSQL", XRD: "crossplane/xrd.yaml",
		Outputs: contract.InterfaceOutputs{Keys: []string{"host", "uri"},
			Status: []contract.InterfaceStatus{{Path: "secretName", Required: true}, {Path: "restored", Required: true, Echoes: "restore"}}},
		Conditions: []string{"Ready"},
		Creates:    []contract.InterfaceResource{{Group: "postgresql.cnpg.io"}, {Group: "", Kind: "Secret"}},
	}
	c.State = &contract.State{Type: "stateful", DataCriticality: "high"}
	c.Readiness = &contract.Readiness{Expires: "2027-12-01", Claims: []contract.ReadinessClaim{{ID: "point-in-time-recovery", Type: "document", Status: "done", Evidence: "docs/overview.md", Weight: 60}}}
	return c
}

// worstChange is the worst classification of changes, and the paths at it.
func worstChange(changes []Change) (Classification, []string) {
	worst := NonBreaking
	var at []string
	for _, c := range changes {
		switch {
		case c.Classification > worst:
			worst, at = c.Classification, []string{c.Path}
		case c.Classification == worst:
			at = append(at, c.Path)
		}
	}
	return worst, at
}

func TestDiffCanonicalOutputsConditionsAndCreates(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*contract.CanonicalInterface)
		want Classification
	}{
		"key removed":             {func(i *contract.CanonicalInterface) { i.Outputs.Keys = i.Outputs.Keys[:1] }, Breaking},
		"key added":               {func(i *contract.CanonicalInterface) { i.Outputs.Keys = append(i.Outputs.Keys, "port") }, NonBreaking},
		"required status removed": {func(i *contract.CanonicalInterface) { i.Outputs.Status = i.Outputs.Status[1:] }, Breaking},
		"optional status added": {func(i *contract.CanonicalInterface) {
			i.Outputs.Status = append(i.Outputs.Status, contract.InterfaceStatus{Path: "endpoint"})
		}, NonBreaking},
		"required status added": {func(i *contract.CanonicalInterface) {
			i.Outputs.Status = append(i.Outputs.Status, contract.InterfaceStatus{Path: "endpoint", Required: true})
		}, Breaking},
		"status turned optional": {func(i *contract.CanonicalInterface) { i.Outputs.Status[0].Required = false }, PotentialBreaking},
		"condition removed":      {func(i *contract.CanonicalInterface) { i.Conditions = nil }, Breaking},
		"creates narrowed":       {func(i *contract.CanonicalInterface) { i.Creates = i.Creates[:1] }, Breaking},
		"creates widened": {func(i *contract.CanonicalInterface) {
			i.Creates = append(i.Creates, contract.InterfaceResource{Group: "rds.aws.upbound.io"})
		}, NonBreaking},
		"kind renamed":            {func(i *contract.CanonicalInterface) { i.Kind = "Postgres" }, Breaking},
		"xrd moved in the bundle": {func(i *contract.CanonicalInterface) { i.XRD = "xrd.yaml" }, NonBreaking},
		"optional status removed": {func(i *contract.CanonicalInterface) {
			i.Outputs.Status = append(i.Outputs.Status[:0:0], contract.InterfaceStatus{Path: "restored", Required: true, Echoes: "restore"})
		}, Breaking},
	} {
		t.Run(name, func(t *testing.T) {
			old, next := canonicalInterface(), canonicalInterface()
			tc.edit(next.Interface)
			if got, at := worstChange(diffCanonical(old, next)); got != tc.want {
				t.Errorf("got %v at %v, want %v", got, at, tc.want)
			}
		})
	}
}

func TestDiffCanonicalGuaranteesWeakened(t *testing.T) {
	old, next := canonicalInterface(), canonicalInterface()
	next.Readiness.Claims = nil
	next.State.DataCriticality = "medium"
	r := Compare(t.Context(), old, next, nil, nil)
	if got, at := worstChange(r.Changes); got != Breaking || len(at) != 2 {
		t.Fatalf("got %v at %v", got, at)
	}
	// The same edits on a plain offering keep their usual grades.
	old.Interface, next.Interface = nil, nil
	if got, at := worstChange(Compare(t.Context(), old, next, nil, nil).Changes); got == Breaking {
		t.Fatalf("a plain offering got %v at %v", got, at)
	}
}

func TestDiffRestoreRemovedBreaks(t *testing.T) {
	schema := func(restores string) fstest.MapFS {
		return fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object","additionalProperties":false,"x-pacto-restore":[` + restores + `],"properties":{}}`)}}
	}
	if got := worstConfig(t, "postgresql", "postgresql", schema(`"pointInTime","snapshot"`), schema(`"snapshot"`)); got != Breaking {
		t.Errorf("a restore removed: got %v", got)
	}
	if got := worstConfig(t, "postgresql", "postgresql", schema(`"snapshot"`), schema(`"pointInTime","snapshot"`)); got == Breaking {
		t.Errorf("a restore added: got %v", got)
	}
}

func TestDiffImplements(t *testing.T) {
	ref := func(r, adapter string) *contract.Contract {
		c := minimalContract()
		c.Service.Implements = &contract.Implements{Ref: r, Adapter: adapter}
		return c
	}
	if got, at := worstChange(diffCanonical(ref("oci://r/interfaces/postgresql@sha256:a", ""), ref("oci://r/interfaces/postgresql@sha256:b", ""))); got != NonBreaking {
		t.Errorf("a new interface digest: %v at %v", got, at)
	}
	if got, at := worstChange(diffCanonical(ref("oci://r/i@sha256:a", "awsRds"), ref("oci://r/i@sha256:a", "rds"))); got != Breaking {
		t.Errorf("an adapter key renamed: %v at %v", got, at)
	}
	if got, at := worstChange(diffCanonical(minimalContract(), ref("oci://r/i@sha256:a", ""))); got != NonBreaking {
		t.Errorf("implements added: %v at %v", got, at)
	}
}

// TestDiffPostgresqlVendoredCoreIsMinor: the starter postgresql offering
// 1.0.0 moving to 1.1.0, which implements the postgresql interface and
// vendors its core (the 1.0.0 schema plus the reserved extensions
// property), needs no more than a minor version: 1.1.0 is enough.
func TestDiffPostgresqlVendoredCoreIsMinor(t *testing.T) {
	const dir = "../../catalog/starter/offerings/postgresql/"
	raw, err := os.ReadFile(dir + "pacto.yaml")
	if err != nil {
		t.Fatal(err)
	}
	old, err := contract.Parse(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(dir + "configuration/provisioning.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var core map[string]any
	if err := json.Unmarshal(schema, &core); err != nil {
		t.Fatal(err)
	}
	core["properties"].(map[string]any)["extensions"] = map[string]any{"type": "object"}
	vendored, _ := json.Marshal(core)
	next, _ := contract.Parse(strings.NewReader(string(raw)))
	next.Service.Version = "1.1.0"
	next.Service.Implements = &contract.Implements{Ref: "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:" + strings.Repeat("a", 64)}
	path := "configuration/provisioning.schema.json"
	r := Compare(t.Context(), old, next, fstest.MapFS{path: {Data: schema}}, fstest.MapFS{path: {Data: vendored}})
	if need := RequiredBump(r.Classification, "1.0.0"); need == BumpMajor || CheckBump("1.0.0", "1.1.0", need) != nil {
		t.Fatalf("needs %s: %+v", need, r.Changes)
	}
}
