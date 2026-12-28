package diff

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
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
		"apiVersion moved":        {func(i *contract.CanonicalInterface) { i.APIVersion = "catalog.pacto.trianalab.io/v2" }, Breaking},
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

func TestDiffServesRemovedIsBreaking(t *testing.T) {
	old, next := canonicalInterface(), canonicalInterface()
	old.Interface.Serves = []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317}, {Name: "ui", Protocol: "http", Port: 3000}}
	next.Interface.Serves = []contract.InterfaceServe{{Name: "ui", Protocol: "http", Port: 3000}}
	changes := diffCanonical(old, next)
	if len(changes) != 1 || changes[0].Path != "interface.serves[otlp]" || changes[0].Classification != Breaking {
		t.Fatalf("got %+v", changes)
	}
	for name, tc := range map[string]struct {
		serves []contract.InterfaceServe
		want   Classification
	}{
		"added":      {append(slices.Clone(old.Interface.Serves), contract.InterfaceServe{Name: "metrics", Protocol: "http", Port: 9090}), NonBreaking},
		"port moved": {[]contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4318}, old.Interface.Serves[1]}, PotentialBreaking},
	} {
		next.Interface.Serves = tc.serves
		if got, at := worstChange(diffCanonical(old, next)); got != tc.want {
			t.Errorf("%s: got %v at %v", name, got, at)
		}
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
	if got := diffCanonical(ref("oci://r/i@sha256:a", ""), minimalContract()); len(got) != 1 || got[0].Path != "service.implements" || got[0].Type != Removed || got[0].OldValue != "oci://r/i@sha256:a" {
		t.Errorf("implements removed: %+v", got)
	}
}

// TestDiffCanonicalInterfaceAddedOrRemoved: a whole interface block added
// or removed is one change at interface.
func TestDiffCanonicalInterfaceAddedOrRemoved(t *testing.T) {
	if got := diffCanonical(minimalContract(), canonicalInterface()); len(got) != 1 || got[0].Path != "interface" || got[0].Type != Added || got[0].NewValue != "interface" {
		t.Errorf("interface added: %+v", got)
	}
	if got := diffCanonical(canonicalInterface(), minimalContract()); len(got) != 1 || got[0].Path != "interface" || got[0].Type != Removed || got[0].OldValue != "interface" {
		t.Errorf("interface removed: %+v", got)
	}
}
